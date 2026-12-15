// Package audit compares an inventory with selected declarations without
// installing packages, probing application binaries or running setup checks.
package audit

import (
	"fmt"
	"slices"
	"strings"
)

// Coverage states and the non-repository package source.
const (
	Managed     = "managed"
	Dependency  = "dependency"
	Baseline    = "baseline"
	Ignored     = "ignored"
	Deferred    = "deferred"
	Unexplained = "unexplained"
	Foreign     = "foreign"
)

// Package is a provider's installed package, including required edges only.
type Package struct {
	Name              string
	Explicit, Foreign bool
	Depends, Provides []string
}

// Target is one selected main package or explicit install prerequisite.
type Target struct {
	Name    string `json:"name"`
	Owner   string `json:"owner"`
	App     string `json:"application"`
	Manager string `json:"manager"`
}

// Rule is the single active decision for a package, with its repository.
type Rule struct{ Action, Owner, Reason, When string }

// Declarations contains only targets and rules matching this platform.
type Declarations struct {
	Targets  []Target
	Rules    map[string]Rule
	Warnings []string
}

// Row describes exactly one explicitly installed package.
type Row struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Source string `json:"source"`
	Owner  string `json:"owner,omitempty"`
	Via    string `json:"via,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Report partitions all explicit packages; missing targets are separate.
type Report struct {
	Installed int            `json:"installed"`
	Explicit  int            `json:"explicit"`
	Counts    map[string]int `json:"counts"`
	Packages  []Row          `json:"packages"`
	Missing   []Target       `json:"missing"`
	Warnings  []string       `json:"warnings"`
}

func packageName(spec string) string {
	if i := strings.IndexAny(spec, "<>="); i >= 0 {
		spec = spec[:i]
	}
	if _, n, ok := strings.Cut(spec, "/"); ok {
		return n
	}
	return spec
}

type graph struct {
	installed map[string]Package
	provides  map[string]string
	covered   map[string]Row
	queue     []string
	warnings  []string
}

func (g *graph) resolve(spec string) string {
	name := packageName(spec)
	if _, ok := g.installed[name]; ok {
		return name
	}
	provider, ok := g.provides[name]
	if ok && provider == "" {
		g.warnings = append(g.warnings, "multiple installed providers for "+name+"; not attributed")
	}
	return provider
}

func (g *graph) add(p Package) error {
	if _, ok := g.installed[p.Name]; ok || p.Name == "" {
		return fmt.Errorf("invalid or duplicate inventory name %q", p.Name)
	}
	g.installed[p.Name] = p
	for _, spec := range p.Provides {
		n := packageName(spec)
		if prev, ok := g.provides[n]; ok && prev != p.Name {
			g.provides[n] = ""
		} else {
			g.provides[n] = p.Name
		}
	}
	return nil
}

func (g *graph) cover(name string, r Row) {
	if _, ok := g.covered[name]; ok {
		return
	}
	g.covered[name] = r
	g.queue = append(g.queue, name)
}

func (g *graph) walk() {
	for i := 0; i < len(g.queue); i++ {
		parent := g.queue[i]
		for _, spec := range g.installed[parent].Depends {
			if n := g.resolve(spec); n != "" {
				g.cover(n, Row{State: Dependency, Via: parent, Owner: g.covered[parent].Owner})
			}
		}
	}
}

func (g *graph) row(p Package, rule Rule) Row {
	r, ok := g.covered[p.Name]
	if !ok {
		r.State = Unexplained
	}
	if rule.Action != "" && r.State != Managed {
		r = Row{State: map[string]string{"ignore": Ignored, "defer": Deferred, Baseline: Baseline}[rule.Action], Owner: rule.Owner, Reason: rule.Reason}
	}
	r.Name = p.Name
	r.Source = "native"
	if p.Foreign {
		r.Source = Foreign
	}
	return r
}

// Classify prefers exact names over unique providers. Only installation targets
// and baseline rules seed the walk, never ignored or deferred packages.
func Classify(inv []Package, d Declarations) (Report, error) {
	r := Report{Installed: len(inv), Counts: map[string]int{Managed: 0, Dependency: 0, Baseline: 0, Ignored: 0, Deferred: 0, Unexplained: 0}, Packages: []Row{}, Missing: []Target{}}
	g := graph{installed: map[string]Package{}, provides: map[string]string{}, covered: map[string]Row{}, warnings: append([]string{}, d.Warnings...)}
	for _, p := range inv {
		if err := g.add(p); err != nil {
			return Report{}, err
		}
	}
	for _, target := range d.Targets {
		n := g.resolve(target.Name)
		if n == "" {
			r.Missing = append(r.Missing, target)
			continue
		}
		g.cover(n, Row{State: Managed, Owner: target.Owner, Via: target.Name, Reason: target.App})
	}
	for _, p := range inv {
		if rule := d.Rules[p.Name]; rule.Action == Baseline {
			g.cover(p.Name, Row{State: Baseline, Owner: rule.Owner})
		}
	}
	g.walk()
	for _, p := range inv {
		if !p.Explicit {
			continue
		}
		row := g.row(p, d.Rules[p.Name])
		r.Packages = append(r.Packages, row)
		r.Counts[row.State]++
	}
	slices.SortFunc(r.Packages, func(a, b Row) int { return strings.Compare(a.Name, b.Name) })
	r.Explicit = len(r.Packages)
	slices.Sort(g.warnings)
	r.Warnings = slices.Compact(g.warnings)
	return r, nil
}
