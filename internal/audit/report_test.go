package audit

import (
	"reflect"
	"testing"
)

func TestPackageCoverage(t *testing.T) {
	t.Parallel()
	inv := []Package{
		{Name: "editor-bin", Explicit: true, Foreign: true, Provides: []string{"editor=2"}, Depends: []string{"helper>=1"}},
		{Name: "helper", Depends: []string{"lib"}}, {Name: "lib", Explicit: true, Depends: []string{"helper"}},
		{Name: "kernel", Explicit: true, Depends: []string{"firmware"}}, {Name: "firmware", Explicit: true},
		{Name: "scratch", Explicit: true, Depends: []string{"other"}}, {Name: "later", Explicit: true}, {Name: "other", Explicit: true},
	}
	d := Declarations{Targets: []Target{{Name: "editor", Owner: "private", App: "edit"}, {Name: "absent"}}, Rules: map[string]Rule{
		"kernel": {Action: "baseline", Owner: "public"}, "scratch": {Action: "ignore"}, "later": {Action: "defer"},
	}}
	r, err := Classify(inv, d)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"managed": 1, "dependency": 2, "ignored": 1, "deferred": 1, "unexplained": 1, "baseline": 1}
	if r.Explicit != 7 || r.Installed != 8 || len(r.Packages) != 7 || !reflect.DeepEqual(r.Counts, want) || len(r.Missing) != 1 {
		t.Fatalf("bad coverage: %+v", r)
	}
	if row := r.Packages[0]; row.Name != "editor-bin" || row.Owner != "private" || row.Source != "foreign" || row.Via != "editor" {
		t.Fatalf("provider attribution: %+v", row)
	}
}

func TestAmbiguousVirtualDoesNotHidePackages(t *testing.T) {
	t.Parallel()
	inv := []Package{{Name: "a", Explicit: true, Provides: []string{"alt"}}, {Name: "b", Explicit: true, Provides: []string{"alt"}}}
	r, err := Classify(inv, Declarations{Targets: []Target{{Name: "alt"}}})
	if err != nil || r.Counts["unexplained"] != 2 || len(r.Warnings) == 0 {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := Classify(append(inv, inv[0]), Declarations{}); err == nil {
		t.Fatal("duplicated inventory accepted")
	}
}
