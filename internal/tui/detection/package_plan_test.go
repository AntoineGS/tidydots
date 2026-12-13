package detection

import (
	"testing"

	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/packages"
	"gopkg.in/yaml.v3"
)

func TestURLPackageDetection(t *testing.T) {
	var pkg config.EntryPackage
	if err := yaml.Unmarshal([]byte(`
url:
  linux: {url: "https://example.org/tool", command: "install {file}", binary: go}
  windows: {url: "https://example.org/tool.exe", command: "install {file}", binary: tidydots-nonexistent-tool}
  darwin: {url: "https://example.org/tool", command: "install {file}"}
`), &pkg); err != nil {
		t.Fatal(err)
	}
	for _, osType := range []string{"linux", "windows", "darwin"} {
		plan := GetPackageInstallPlan(&pkg, osType, &packages.Config{})
		if plan.Method != packages.MethodURL {
			t.Fatalf("%s: method = %s, want url", osType, plan.Method)
		}
		if got := IsPackageInstalled(&pkg, plan, "go", osType); got != (osType == "linux") {
			t.Errorf("%s: installed = %t", osType, got)
		}
	}
}

func TestPackageDetectionUsesDomainPlan(t *testing.T) {
	pkg := &config.EntryPackage{Managers: map[string]config.ManagerValue{
		"installer": {Installer: &config.InstallerPackage{Command: map[string]string{"linux": "install-tool"}}},
	}}
	var available []packages.PackageManager
	for _, mgr := range DetectAvailableManagers() {
		if mgr == "git" {
			continue
		}
		pkg.Managers[mgr] = config.ManagerValue{Deps: []string{"dependency"}}
		available = append(available, packages.PackageManager(mgr))
	}
	prefs := &packages.Config{ManagerPriority: available}
	converted := packages.FromPackageSpec("tool", pkg)
	plan := packages.PlanInstallation(*converted, prefs, "linux", available)
	if got := GetPackageInstallMethod(pkg, "linux", prefs); got != "installer" || got != plan.Method {
		t.Fatalf("detection=%s domain=%s", got, plan.Method)
	}
}
