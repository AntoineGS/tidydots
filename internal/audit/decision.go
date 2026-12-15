package audit

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/packages"
	"github.com/AntoineGS/tidydots/internal/platform"
	tmpl "github.com/AntoineGS/tidydots/internal/template"
	"github.com/AntoineGS/tidydots/internal/workspace"
)

// Session shares one read-only inventory between reports and reviewed edits.
type Session struct {
	Workspace *workspace.Workspace
	Platform  *platform.Platform
	Managers  []packages.PackageManager
	Inventory []Package
}

// Decision identifies an inventory row, not an arbitrary install command.
type Decision struct {
	Name, Action, Owner, Reason, When, Manager string
	ReasonSet                                  bool // An explicitly empty reason clears the existing rationale.
}

// Report recomputes coverage after a journaled manifest change.
func (s *Session) Report() (Report, error) {
	d, err := Select(s.Workspace, s.Platform, s.Managers)
	if err != nil {
		return Report{}, err
	}
	return Classify(s.Inventory, d)
}

const clearAction = "clear"

var validName = regexp.MustCompile(`^[a-zA-Z0-9_@+][a-zA-Z0-9_@+.-]*$`)

func (req *Decision) inheritRule(rule Rule) {
	req.When = rule.When
	if req.Action != clearAction && !req.ReasonSet && req.Reason == "" {
		req.Reason = rule.Reason
	}
}

func (s *Session) prepare(req *Decision) (Row, error) {
	if !validName.MatchString(req.Name) {
		return Row{}, fmt.Errorf("invalid package name %q", req.Name)
	}
	if req.Owner == "" {
		return Row{}, fmt.Errorf("choose an explicit repository with --owner public or --owner private")
	}
	if err := s.Workspace.ValidateFresh(); err != nil {
		return Row{}, err
	}
	_, err := s.Workspace.Repository(workspace.Role(req.Owner))
	if err != nil {
		return Row{}, err
	}
	d, err := Select(s.Workspace, s.Platform, s.Managers)
	if err != nil {
		return Row{}, err
	}
	report, err := Classify(s.Inventory, d)
	if err != nil {
		return Row{}, err
	}
	idx := slices.IndexFunc(report.Packages, func(r Row) bool { return r.Name == req.Name })
	if idx < 0 {
		return Row{}, fmt.Errorf("%q is not an explicit package in the current inventory", req.Name)
	}
	row := report.Packages[idx]
	if rule, exists := d.Rules[req.Name]; exists {
		if req.Owner != rule.Owner || req.When != "" || req.Action == "manage" {
			return Row{}, fmt.Errorf("edit the active %s rule in place or clear it first", rule.Owner)
		}
		req.inheritRule(rule)
	} else {
		if row.State != Unexplained || req.Action == clearAction {
			return Row{}, fmt.Errorf("no editable finding for %q (%s)", req.Name, row.State)
		}
		if err := s.newScope(req); err != nil {
			return Row{}, err
		}
	}
	return row, nil
}

func (s *Session) newScope(req *Decision) error {
	if req.When == "" {
		if s.Platform.Hostname == "" {
			return fmt.Errorf("missing hostname: supply an explicit --when")
		}
		req.When = fmt.Sprintf(`{{ and (eq .OS %q) (eq .Distro %q) (eq .Hostname %s) }}`, s.Platform.OS, s.Platform.Distro, strconv.Quote(s.Platform.Hostname))
	}
	active, err := Matches(tmpl.NewEngine(tmpl.NewContextFromPlatform(s.Platform)), req.When)
	if err != nil {
		return err
	}
	if !active {
		return fmt.Errorf("new condition must match this machine")
	}
	return nil
}

// Decide validates and optionally persists one change. It never installs.
func (s *Session) Decide(ctx context.Context, req Decision, dryRun bool) (string, error) {
	if req.When != "" && strings.TrimSpace(req.When) == "" {
		return "", fmt.Errorf("--when cannot contain only whitespace")
	}
	if strings.IndexFunc(req.Reason, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("invalid control character in reason")
	}
	row, err := s.prepare(&req)
	if err != nil {
		return "", err
	}
	if req.Action == "manage" {
		return s.manage(ctx, req, row, dryRun)
	}
	if req.Manager != "" {
		return "", fmt.Errorf("--manager is only valid for manage")
	}
	if req.Action == clearAction && req.Reason != "" {
		return "", fmt.Errorf("clear does not accept a reason")
	}
	repo, err := s.Workspace.Repository(workspace.Role(req.Owner))
	if err != nil {
		return "", err
	}
	rules := slices.Clone(repo.Config.Audit.Packages)
	idx := slices.IndexFunc(rules, func(r config.PackageRule) bool { return r.Name == req.Name && r.When == req.When })
	rule := config.PackageRule{Name: req.Name, Action: req.Action, When: req.When, Reason: req.Reason}
	switch {
	case req.Action == clearAction:
		if idx < 0 {
			return "", fmt.Errorf("no matching decision")
		}
		rules = slices.Delete(rules, idx, idx+1)
	case idx >= 0:
		rules[idx] = rule
	default:
		rules = append(rules, rule)
	}
	if err := s.Workspace.SavePackageRules(ctx, repo.Role, rules, dryRun); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s %s in %s tidydots.yaml (when %q, reason %q)", req.Action, req.Name, req.Owner, req.When, req.Reason), nil
}

func (s *Session) manage(ctx context.Context, req Decision, row Row, dryRun bool) (string, error) {
	manager := packages.PackageManager(req.Manager)
	if manager == "" {
		manager = packages.Pacman
		if row.Source == Foreign {
			manager = packages.Paru
			if !slices.Contains(s.Managers, manager) {
				manager = packages.Yay
			}
		}
	}
	if !archManager(manager) || !slices.Contains(s.Managers, manager) {
		return "", fmt.Errorf("select an available Arch manager with --manager")
	}
	if row.Source == Foreign && manager == packages.Pacman {
		return "", fmt.Errorf("foreign package is absent from the pacman catalogs")
	}
	for _, repo := range s.Workspace.Repositories {
		for _, app := range repo.Config.Applications {
			if strings.EqualFold(app.Name, req.Name) {
				return "", fmt.Errorf("application %q already exists; review its configuration instead of creating a duplicate", req.Name)
			}
		}
	}
	app := config.Application{Name: req.Name, Description: req.Reason, When: req.When, Package: &config.EntryPackage{Managers: map[string]config.ManagerValue{string(manager): {PackageName: req.Name}}}}
	if err := s.Workspace.AddApplication(ctx, workspace.Role(req.Owner), app, dryRun); err != nil {
		return "", err
	}
	return fmt.Sprintf("manage %s via %s in %s tidydots.yaml (when %q, description %q)", req.Name, manager, req.Owner, req.When, req.Reason), nil
}
