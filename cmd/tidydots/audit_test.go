package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AntoineGS/tidydots/internal/audit"
	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/platform"
	"github.com/AntoineGS/tidydots/internal/workspace"
	"github.com/spf13/cobra"
)

func TestAuditRootWiring(t *testing.T) {
	useIsolatedHome(t)
	preserveCommandGlobals(t)
	root := newRootCommand()
	c, rest, err := root.Find([]string{"audit", "packages", "manage"})
	if err != nil || c.Name() != "manage" || len(rest) != 0 {
		t.Fatalf("missing audit command: %v %v", rest, err)
	}
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{"audit", "--os", "linux"})
	if err := root.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "--os") {
		t.Fatal("audit must use the live OS")
	}
}

func TestAuditPackagesCLI(t *testing.T) {
	useIsolatedHome(t)
	preserveCommandGlobals(t)
	dir := t.TempDir()
	if err := config.Save(&config.Config{Version: 3}, filepath.Join(dir, "tidydots.yaml")); err != nil {
		t.Fatal(err)
	}
	w, err := workspace.Load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	s := &audit.Session{Workspace: w, Platform: &platform.Platform{OS: "linux", Distro: "arch", Hostname: "desk"}, Inventory: []audit.Package{{Name: "utility", Explicit: true}, {Name: "lib"}}}
	opened := false
	run := func(args ...string) (string, error) {
		cmd := newAuditCommand(func(*cobra.Command) (*audit.Session, error) { return s, nil }, func(_ *cobra.Command, _ *audit.Session) error { opened = true; return nil })
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(args)
		err := cmd.ExecuteContext(t.Context())
		return out.String(), err
	}
	if out, err := run(); err != nil || !strings.Contains(out, "1 unexplained") {
		t.Fatalf("summary: %s %v", out, err)
	}
	if out, err := run("packages"); err != nil || !strings.Contains(out, "utility") {
		t.Fatalf("findings: %s %v", out, err)
	}
	if _, err := run("packages", "--tui"); err != nil || !opened {
		t.Fatal("TUI not opened")
	}
	for _, args := range [][]string{{"packages", "ignore", "utility"}, {"packages", "--json", "--tui"}, {"packages", "ignore", "utility", "--owner", "public", "--json"}, {"packages", "unknown"}} {
		if _, err := run(args...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	dryRun = true
	args := []string{"packages", "ignore", "utility", "--owner", "public", "--reason", "test"}
	if out, err := run(args...); err != nil || !strings.Contains(out, "Dry run") || len(w.Repositories[0].Config.Audit.Packages) != 0 {
		t.Fatalf("preview: %s %v", out, err)
	}
	dryRun = false
	if out, err := run(args...); err != nil {
		t.Fatalf("apply: %s %v", out, err)
	}
	out, err := run("packages", "--json")
	var r audit.Report
	if err != nil || json.Unmarshal([]byte(out), &r) != nil || r.Counts[audit.Ignored] != 1 || r.Installed != 2 {
		t.Fatalf("json: %s %v", out, err)
	}
	if out, err := run("packages"); err != nil || strings.Contains(out, "utility") {
		t.Fatal("resolved finding not hidden")
	}
	if out, err := run("packages", "--all"); err != nil || !strings.Contains(out, "utility") {
		t.Fatal("all omits resolved finding")
	}
	t.Run("update reason", func(t *testing.T) {
		if _, err := run("packages", "defer", "utility", "--owner", "public"); err != nil {
			t.Fatal(err)
		}
		if got := w.Repositories[0].Config.Audit.Packages[0].Reason; got != "test" {
			t.Fatalf("omitting --reason changed the reason to %q", got)
		}
		if _, err := run("packages", "ignore", "utility", "--owner", "public", "--reason", ""); err != nil {
			t.Fatal(err)
		}
		if got := w.Repositories[0].Config.Audit.Packages[0].Reason; got != "" {
			t.Fatalf("explicit empty --reason kept %q", got)
		}
	})
}
