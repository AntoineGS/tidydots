package audit

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/packages"
	"github.com/AntoineGS/tidydots/internal/platform"
	"github.com/AntoineGS/tidydots/internal/workspace"
)

func fixture(t *testing.T) (*workspace.Workspace, *platform.Platform) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	pub, priv := t.TempDir(), t.TempDir()
	for _, dir := range []string{pub, priv} {
		if err := config.Save(&config.Config{Version: 3}, filepath.Join(dir, "tidydots.yaml")); err != nil {
			t.Fatal(err)
		}
	}
	w, err := workspace.Load(pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	return w, &platform.Platform{OS: "linux", Distro: "arch", Hostname: "workstation"}
}

func TestPolicyOwnership(t *testing.T) {
	w, plat := fixture(t)
	s := Session{Workspace: w, Platform: plat, Inventory: []Package{{Name: "tool", Explicit: true}}}
	decision := Decision{Action: "ignore", Name: "tool", Reason: "local build"}
	if _, err := s.Decide(t.Context(), decision, false); err == nil {
		t.Fatal("implicit paired ownership")
	}
	decision.Owner = "private"
	pub, priv := w.Repositories[0].ConfigPath, w.Repositories[1].ConfigPath
	original, err := os.ReadFile(pub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(t.Context(), decision, true); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(priv); err != nil || !bytes.Equal(b, original) {
		t.Fatal("dry run wrote manifest")
	}
	if _, err := s.Decide(t.Context(), decision, false); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(pub); err != nil || !bytes.Equal(b, original) {
		t.Fatal("private rule leaked")
	}
	if r, err := s.Report(); err != nil || r.Counts[Ignored] != 1 {
		t.Fatalf("lost rule: %+v %v", r, err)
	}
	plat.Hostname = "other"
	if r, err := s.Report(); err != nil || r.Counts[Unexplained] != 1 {
		t.Fatal("wrong host selected")
	}
	plat.Hostname = "workstation"
	decision.Owner = "public"
	if _, err := s.Decide(t.Context(), decision, false); err == nil {
		t.Fatal("owner change should fail")
	}
	decision.Owner = "private"
	decision.Action = "clear"
	decision.Reason = ""
	if _, err := s.Decide(t.Context(), decision, false); err != nil {
		t.Fatal(err)
	}
	if r, err := s.Report(); err != nil || r.Counts[Unexplained] != 1 {
		t.Fatal("clear failed")
	}
	if err := os.WriteFile(pub, []byte("version: 3\n# concurrent edit\n"), 0600); err != nil {
		t.Fatal(err)
	}
	decision.Action = "baseline"
	if _, err := s.Decide(t.Context(), decision, false); err == nil {
		t.Fatal("stale workspace accepted")
	}
}

func TestDecisionRejectsUnsafeScopeAndDescription(t *testing.T) {
	w, plat := fixture(t)
	s := Session{Workspace: w, Platform: plat, Managers: []packages.PackageManager{packages.Pacman}, Inventory: []Package{{Name: "local", Explicit: true}}}
	for _, req := range []Decision{
		{Action: "manage", Name: "local", Owner: "public", When: "  "},
		{Action: "manage", Name: "local", Owner: "public", Reason: "term\x1b[0m"},
		{Action: "manage", Name: "local", Owner: "public", When: `{{ eq .Hostname "other" }}`},
	} {
		if _, err := s.Decide(t.Context(), req, true); err == nil {
			t.Errorf("accepted %+v", req)
		}
	}
}

func TestManageWritesRealPackage(t *testing.T) {
	w, plat := fixture(t)
	s := Session{Workspace: w, Platform: plat, Managers: []packages.PackageManager{packages.Pacman, packages.Paru}, Inventory: []Package{{Name: "mine", Explicit: true, Foreign: true}}}
	req := Decision{Action: "manage", Name: "mine", Owner: "public"}
	if _, err := s.Decide(t.Context(), req, false); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(w.Repositories[0].ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Applications) != 1 || cfg.Applications[0].Package.Managers["paru"].PackageName != "mine" {
		t.Fatalf("no installable definition: %+v", cfg)
	}
	if r, err := s.Report(); err != nil || r.Counts[Managed] != 1 {
		t.Fatalf("new audit: %+v %v", r, err)
	}
	if _, err := s.Decide(t.Context(), req, false); err == nil {
		t.Fatal("duplicate manage accepted")
	}
}
