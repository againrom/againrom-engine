package archtest

import (
	"os"
	"strings"
	"testing"
)

// An area blow's answer on its victim has one builder, answerAreaBlow in
// pkg/sim/celleffect.go: the one landing of an area, live or saved, calls it,
// and only it reads the profile's blowOrdersAttack.
func TestAreaBlowsAnswerThroughOneHelper(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LoadRandomnessSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["pkg/sim/celleffect.go"]; !ok {
		t.Fatal("pkg/sim/celleffect.go is missing; the scan guards nothing")
	}
	for f, src := range files {
		want := 0
		if f == "pkg/sim/celleffect.go" {
			want = 1
		}
		if n := strings.Count(src, "w.answerAreaBlow("); n != want {
			t.Errorf("%s calls answerAreaBlow %d times, want %d", f, n, want)
		}
	}
}
