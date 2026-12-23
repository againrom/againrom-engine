package archtest

import (
	"os"
	"strings"
	"testing"
)

// TestNewRecordChoiceHasOneTable pins that the create-record choices have one
// table: each refusal word and each retired target flag has one home in
// pkg/ui/mapeditorscriptmodel.go, and no non-test source sets a flag.
func TestNewRecordChoiceHasOneTable(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	const home = "pkg/ui/mapeditorscriptmodel.go"
	words := map[string]int{
		"a new global is added on the Globals page":               0,
		"a new message is written in the window's message editor": 0,
	}
	retired := []string{"NewMessage bool", "NewGlobal bool", "NewMessage: true", "NewGlobal: true"}
	list, err := sourceList(root, shippedGo, "pkg")
	for _, f := range list {
		b, rel := f.Src, f.Rel
		for w := range words {
			if n := strings.Count(string(b), w); n > 0 {
				if rel != home {
					t.Errorf("%s repeats the create refusal %q; the table in %s is its one home", rel, w, home)
				}
				words[w] += n
			}
		}
		for _, r := range retired {
			if strings.Contains(string(b), r) {
				t.Errorf("%s sets the retired target flag %q; a target carries NewChoice", rel, r)
			}
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	for w, n := range words {
		if n != 1 {
			t.Errorf("refusal %q appears %d times, want 1", w, n)
		}
	}
}
