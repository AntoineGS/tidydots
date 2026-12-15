package arch

import (
	"reflect"
	"strings"
	"testing"
)

const local = `Name            : z-local
Description     : Example: a local build
Provides        : alpha=2:3.4-1
                  libdemo.so=4-64
Depends On      : bash  example>=1:2.0
                  util<3  libfoo.so=2-64
Optional Deps   : extra: for an extra feature
                  other: another feature [installed]
Install Reason  : Explicitly installed
`

const dependency = `Name            : alpha
Provides        : None
Depends On      : None
Install Reason  : Installed as a dependency for another package
`

func TestInventory(t *testing.T) {
	got, err := inventory(local+"\n"+dependency, "alpha\nalpha\nother\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []Package{
		{Name: "alpha"},
		{
			Name: "z-local", Explicit: true, Foreign: true,
			Depends:  []string{"bash", "example>=1:2.0", "util<3", "libfoo.so=2-64"},
			Provides: []string{"alpha=2:3.4-1", "libdemo.so=4-64"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("inventory = %+v, want %+v", got, want)
	}
}

func TestInventoryRejectsIncompleteData(t *testing.T) {
	for _, tc := range []struct{ name, info, catalog string }{
		{"empty inventory", "\n", "alpha"},
		{"empty catalog", local, ""},
		{"invalid catalog entry", local, "alpha\nrepo beta 1.0\n"},
		{"invalid name", strings.ReplaceAll(local, "z-local", "bad name"), "alpha"},
		{"missing name", strings.ReplaceAll(local, "Name", "Package"), "alpha"},
		{"duplicate name", local + "\n" + local, "alpha"},
		{"duplicate field", local + "Provides : foo\n", "alpha"},
		{"missing depends", strings.ReplaceAll(local, "Depends On", "Deps"), "alpha"},
		{"missing provides", strings.ReplaceAll(local, "Provides", "Virtual"), "alpha"},
		{"empty list", strings.ReplaceAll(dependency, "None", ""), "alpha"},
		{"invalid dependency", strings.ReplaceAll(local, "util<3", "util>="), "alpha"},
		{"unknown reason", strings.ReplaceAll(local, "Explicitly installed", "unknown"), "alpha"},
		{"stray continuation", "  bad: data\n" + local, "alpha"},
		{"malformed line", local + "bad\n", "alpha"},
		{"truncated second package", local + "\nName : partial\n", "alpha"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := inventory(tc.info, tc.catalog); err == nil || got != nil {
				t.Errorf("inventory = %+v, %v; want nil, error", got, err)
			}
		})
	}
}
