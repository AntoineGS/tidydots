package arch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakePacman(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	const script = `#!/bin/sh
[ "$LC_ALL" = C ] || exit 2
case "$*" in
  -Qi) printf '%s' "$INFO" ;;
  -Slq) printf 'alpha\n' ;;
  *) exit 2 ;;
esac
if [ "$*" = "$BAD_QUERY" ]; then
  printf 'missing database\n' >&2
  exit "$STATUS"
fi
`
	if err := os.WriteFile(filepath.Join(dir, "pacman"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("INFO", dependency)
	t.Setenv("BAD_QUERY", "")
}

func TestDiscoverNoForeign(t *testing.T) {
	fakePacman(t)
	got, err := Discover(t.Context())
	if err != nil || len(got) != 1 || got[0].Name != "alpha" || got[0].Foreign {
		t.Fatalf("Discover = %+v, %v; want one native package", got, err)
	}
}

func TestDiscoverCanceled(t *testing.T) {
	fakePacman(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := Discover(ctx); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("Discover = %+v, %v; want nil, context.Canceled", got, err)
	}
}

func TestDiscoverRejectsPartialResults(t *testing.T) {
	fakePacman(t)
	for _, tc := range []struct{ name, query, status string }{
		{"failed inventory", "-Qi", "1"},
		{"failed catalog", "-Slq", "1"},
		{"incomplete catalog warning", "-Slq", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("BAD_QUERY", tc.query)
			t.Setenv("STATUS", tc.status)
			got, err := Discover(t.Context())
			if got != nil || err == nil || !strings.Contains(err.Error(), "missing database") {
				t.Fatalf("Discover = %+v, %v; want nil and pacman diagnostic", got, err)
			}
		})
	}
}
