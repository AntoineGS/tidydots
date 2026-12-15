package config

import (
	"bytes"
	"testing"
)

func TestAuditRulesRoundTrip(t *testing.T) {
	t.Parallel()
	input := []byte(`version: 3
audit:
  packages:
    - name: linux
      action: baseline
      reason: ISO kernel
      when: '{{ eq .Distro "arch" }}'
`)
	cfg, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	out, err := marshalYAML(cfg)
	if err != nil || !bytes.Contains(out, []byte("ISO kernel")) || !bytes.Contains(out, []byte(".Distro")) {
		t.Fatalf("audit dropped: %s %v", out, err)
	}
	if _, err := Parse([]byte("version: 3\naudit: {packgaes: []}")); err == nil {
		t.Error("accepted unknown audit option")
	}
	for _, bad := range []string{"{name: linux, action: typo}", "{name: '', action: defer}", "{name: linux, action: ignore, whne: false}", "{name: linux, action: ignore}, {name: linux, action: defer}"} {
		if _, err := Parse([]byte("version: 3\naudit: {packages: [" + bad + "]}")); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
