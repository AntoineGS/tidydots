package audit

import (
	"testing"

	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/packages"
	"github.com/AntoineGS/tidydots/internal/platform"
	"github.com/AntoineGS/tidydots/internal/workspace"
)

func TestSelectedTargets(t *testing.T) {
	t.Parallel()
	cfg, err := config.Parse([]byte(`version: 3
manager_priority: [paru, pacman]
applications:
  - name: label
    package:
      managers:
        pacman: {name: unused, deps: [needed]}
        paru: chosen
  - name: gated
    when: '{{ eq .Hostname "other" }}'
    package: {managers: {pacman: gated}}
  - name: no-provider
    package: {managers: {apt: nope}}
audit:
  packages:
    - {name: git, action: baseline, when: '{{ eq .Distro "arch" }}'}
    - {name: git, action: ignore, when: '{{ eq .Hostname "other" }}'}
`))
	if err != nil {
		t.Fatal(err)
	}
	w := &workspace.Workspace{Repositories: []*workspace.Repository{{Role: workspace.Private, Config: cfg}}}
	plat := &platform.Platform{OS: "linux", Distro: "arch", Hostname: "here"}
	managers := []packages.PackageManager{packages.Pacman, packages.Paru}
	d, err := Select(w, plat, managers)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Targets) != 2 || d.Targets[0].Name != "chosen" || d.Targets[1].Name != "needed" || d.Targets[0].Owner != "private" || d.Rules["git"].Action != Baseline || len(d.Warnings) != 1 {
		t.Fatalf("bad plan: %+v", d)
	}
	cfg.Audit.Packages[1].When = ""
	if _, err := Select(w, plat, managers); err == nil {
		t.Fatal("overlap must fail closed")
	}
	cfg.Audit.Packages[1].When = "{{ .Typo }}"
	if _, err := Select(w, plat, managers); err == nil {
		t.Fatal("invalid condition silently ignored")
	}
}
