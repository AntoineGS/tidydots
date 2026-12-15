// Package arch reads the installed package inventory from pacman.
package arch

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

// Package describes an installed package and its raw, versioned relationships.
type Package struct {
	Name     string
	Explicit bool
	Foreign  bool // Name absent from enabled sync catalogs; not necessarily from the AUR.
	Depends  []string
	Provides []string
}

const packageName = `[a-zA-Z0-9@_+][a-zA-Z0-9@_+.-]*`

var (
	validName     = regexp.MustCompile(`^` + packageName + `$`)
	validRelation = regexp.MustCompile(`^` + packageName + `(:` + packageName + `)?((>=?|<=?|=)[^<>=]+)?$`)
)

// Discover returns all installed packages sorted by name, using only local
// pacman databases. Catalogs are read as-is, never refreshed.
func Discover(ctx context.Context) ([]Package, error) {
	info, err := pacman(ctx, "-Qi")
	if err != nil {
		return nil, err
	}
	// Compare against a positive list: -Qqm can exit nonzero for no matches.
	catalog, err := pacman(ctx, "-Slq")
	if err != nil {
		return nil, err
	}
	return inventory(info, catalog)
}

func pacman(ctx context.Context, query string) (string, error) {
	cmd := exec.CommandContext(ctx, "pacman", query)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	// pacman may warn about an unavailable database yet exit successfully.
	if diagnostic := strings.TrimSpace(stderr.String()); diagnostic != "" {
		return "", fmt.Errorf("pacman %s: %s", query, diagnostic)
	}
	if err != nil {
		return "", fmt.Errorf("pacman %s: %w", query, err)
	}
	return string(out), nil
}

func inventory(info, catalog string) ([]Package, error) {
	if strings.TrimSpace(info) == "" {
		return nil, errors.New("pacman -Qi: empty inventory")
	}
	available := make(map[string]bool)
	for line := range strings.Lines(catalog) {
		name := strings.TrimSpace(line)
		if !validName.MatchString(name) {
			return nil, fmt.Errorf("pacman -Slq: invalid package name %q", name)
		}
		available[name] = true
	}
	if len(available) == 0 {
		return nil, errors.New("pacman -Slq: empty sync catalog")
	}

	var packages []Package
	seen := make(map[string]bool)
	for record := range strings.SplitSeq(strings.Trim(info, "\n"), "\n\n") {
		pkg, err := parsePackage(record)
		if err != nil {
			return nil, fmt.Errorf("pacman -Qi: record %d: %w", len(packages)+1, err)
		}
		if seen[pkg.Name] {
			return nil, fmt.Errorf("pacman -Qi: duplicate package %q", pkg.Name)
		}
		seen[pkg.Name] = true
		pkg.Foreign = !available[pkg.Name]
		packages = append(packages, pkg)
	}
	slices.SortFunc(packages, func(a, b Package) int { return strings.Compare(a.Name, b.Name) })
	return packages, nil
}

func parsePackage(record string) (Package, error) {
	fields := make(map[string]string)
	var key string
	for line := range strings.Lines(record) {
		// Check indentation before colons: wrapped versions can include epochs.
		if line[0] == ' ' || line[0] == '	' {
			if key == "" {
				return Package{}, errors.New("continuation without a field")
			}
			fields[key] += " " + strings.TrimSpace(line)
			continue
		}
		label, value, ok := strings.Cut(line, ":")
		key = strings.TrimSpace(label)
		if _, duplicate := fields[key]; !ok || key == "" || duplicate {
			return Package{}, fmt.Errorf("malformed or duplicate field %q", key)
		}
		fields[key] = strings.TrimSpace(value)
	}

	pkg := Package{Name: fields["Name"]}
	if !validName.MatchString(pkg.Name) {
		return Package{}, fmt.Errorf("invalid package name %q", pkg.Name)
	}
	switch fields["Install Reason"] {
	case "Explicitly installed":
		pkg.Explicit = true
	case "Installed as a dependency for another package":
	default:
		return Package{}, fmt.Errorf("%s: invalid install reason", pkg.Name)
	}
	var err error
	pkg.Depends, err = relations(fields["Depends On"])
	if err != nil {
		return Package{}, fmt.Errorf("%s: Depends On: %w", pkg.Name, err)
	}
	pkg.Provides, err = relations(fields["Provides"])
	if err != nil {
		return Package{}, fmt.Errorf("%s: Provides: %w", pkg.Name, err)
	}
	return pkg, nil
}

func relations(value string) ([]string, error) {
	if value == "None" {
		return nil, nil
	}
	items := strings.Fields(value)
	if len(items) == 0 {
		return nil, errors.New("missing value")
	}
	for _, item := range items {
		if item == "None" || !validRelation.MatchString(item) {
			return nil, fmt.Errorf("invalid relation %q", item)
		}
	}
	return items, nil
}
