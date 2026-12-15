package audit

import (
	"fmt"
	"strings"

	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/packages"
	"github.com/AntoineGS/tidydots/internal/platform"
	tmpl "github.com/AntoineGS/tidydots/internal/template"
	"github.com/AntoineGS/tidydots/internal/workspace"
)

func archManager(m packages.PackageManager) bool {
	return m == packages.Pacman || m == packages.Paru || m == packages.Yay
}

// Matches is deliberately strict: a typo must not make an audit appear clean.
func Matches(engine config.PathRenderer, when string) (bool, error) {
	if strings.TrimSpace(when) == "" {
		return true, nil
	}
	value, err := engine.RenderString("when", when)
	if err != nil {
		return false, fmt.Errorf("cannot evaluate when condition: %w", err)
	}
	switch strings.TrimSpace(value) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("when did not render true or false")
	}
}

// Select follows install's owner-specific plan, not display names or all
// manager aliases. A setup command is never interpreted as a declaration.
func Select(w *workspace.Workspace, plat *platform.Platform, available []packages.PackageManager) (Declarations, error) {
	engine := tmpl.NewEngine(tmpl.NewContextFromPlatform(plat))
	d := Declarations{Rules: make(map[string]Rule)}
	for _, repo := range w.Repositories {
		if err := d.selectRules(repo, engine); err != nil {
			return Declarations{}, err
		}
		cfg := &packages.Config{DefaultManager: packages.PackageManager(repo.Config.DefaultManager)}
		for _, m := range repo.Config.ManagerPriority {
			cfg.ManagerPriority = append(cfg.ManagerPriority, packages.PackageManager(m))
		}
		for _, app := range repo.Config.Applications {
			if !app.HasPackage() {
				continue
			}
			active, err := Matches(engine, app.When)
			if err != nil {
				return Declarations{}, fmt.Errorf("%s app %q: %w", repo.Role, app.Name, err)
			}
			if !active {
				continue
			}
			pkg := packages.FromApplication(app)
			plan := packages.PlanInstallation(*pkg, cfg, plat.OS, available)
			if plan.Method == packages.MethodNone {
				d.Warnings = append(d.Warnings, fmt.Sprintf("%s: no available manager for %s", repo.Role, app.Name))
				continue
			}
			if plan.Method == string(packages.Installer) && pkg.Managers[packages.Installer].Installer.Command[plat.OS] == "" {
				continue
			}
			add := func(m packages.PackageManager, n string) {
				if archManager(m) {
					d.Targets = append(d.Targets, Target{Name: n, Manager: string(m), Owner: string(repo.Role), App: app.Name})
				}
			}
			m := packages.PackageManager(plan.Method)
			add(m, pkg.Managers[m].PackageName)
			for _, dep := range plan.Dependencies {
				add(dep.Manager, dep.Name)
			}
		}
	}
	return d, nil
}

func (d *Declarations) selectRules(repo *workspace.Repository, engine config.PathRenderer) error {
	for _, r := range repo.Config.Audit.Packages {
		active, err := Matches(engine, r.When)
		if err != nil {
			return fmt.Errorf("%s audit rule %q: %w", repo.Role, r.Name, err)
		}
		if !active {
			continue
		}
		if _, ok := d.Rules[r.Name]; ok {
			return fmt.Errorf("multiple active audit rules for %q: narrow their when conditions", r.Name)
		}
		d.Rules[r.Name] = Rule{Action: r.Action, Reason: r.Reason, Owner: string(repo.Role), When: r.When}
	}
	return nil
}
