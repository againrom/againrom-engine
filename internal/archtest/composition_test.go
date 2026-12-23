package archtest

import (
	"os"
	"testing"
)

// TestLiveCompositionMatchesItsBaseline measures the real pkg/game and holds
// both ratcheted numbers against the committed record. A field added to a
// component, or a function that starts reaching a third component, fails
// here; driving either down requires writing the new number into
// composition_baseline.go in the same commit.
func TestLiveCompositionMatchesItsBaseline(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatalf("module root not found from %s: %v", wd, err)
	}
	report, err := LoadComposition(root)
	if err != nil {
		t.Fatalf("measure: %v", err)
	}
	if len(report.Components) == 0 {
		t.Fatal("measured no owned components; the loader or the module root is wrong")
	}
	sum := 0
	for _, c := range report.Components {
		if c.Fields == 0 {
			t.Errorf("component %s declares no fields; a component with nothing in it owns no lifecycle", c.Name)
		}
		sum += c.Fields
	}
	if sum != report.Fields {
		t.Fatalf("component field counts sum to %d, total says %d", sum, report.Fields)
	}
	for _, v := range CommittedComposition.Check(report.Counts()) {
		t.Error(v)
	}
}

// TestRatchetReportsEveryMove holds the one evaluator against a table: a rise,
// a new name, a fall and a gone name are each one violation.
func TestRatchetReportsEveryMove(t *testing.T) {
	r := Ratchet{What: "sites", Record: "Committed", Instead: "use the builder", Committed: map[string]int{"a": 2, "b": 1}}
	cases := []struct {
		name    string
		got     map[string]int
		want    int
		wantSub string
	}{
		{"equal", map[string]int{"a": 2, "b": 1}, 0, ""},
		{"a rise", map[string]int{"a": 3, "b": 1}, 1, "a: sites rose from 2 to 3; use the builder"},
		{"a new name", map[string]int{"a": 2, "b": 1, "c": 1}, 1, "c: sites rose from 0 to 1"},
		{"a fall", map[string]int{"a": 1, "b": 1}, 1, "a: sites fell from 2 to 1; write it into Committed"},
		{"a gone name", map[string]int{"a": 2}, 1, "b: sites fell from 1 to 0"},
		{"both moved", map[string]int{"a": 1}, 2, "fell"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.Check(c.got)
			if len(got) != c.want {
				t.Fatalf("violations = %v, want %d", got, c.want)
			}
			if c.wantSub != "" && !contains(got, c.wantSub) {
				t.Fatalf("violations = %v, want one naming %q", got, c.wantSub)
			}
		})
	}
}

func contains(list []string, sub string) bool {
	for _, s := range list {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
	}
	return false
}
