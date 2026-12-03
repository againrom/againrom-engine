package archtest

import (
	"os"
	"strings"
	"testing"
)

// The live cast and the saved continuation apply a spell through shared
// helpers: the owner check is ownerlessPointTarget, the blast layer clearing
// is settleBlastLayers, and the frozen direct-damage payload is read through
// IsDirectDamage and applySavedDirectDamage. The saved path names no
// payload class.
func TestSavedSpellPathUsesSharedHelpers(t *testing.T) {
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
	src := func(name string) string {
		s, ok := files[name]
		if !ok {
			t.Fatalf("%s is missing; the scan guards nothing", name)
		}
		return s
	}
	for _, name := range []string{"pkg/sim/savedspellgraph.go", "pkg/sim/savedcontinuation.go", "pkg/sim/celleffect.go"} {
		if strings.Contains(src(name), `"Effect_`) {
			t.Errorf(`%s branches on a "Effect_" payload class name; use IsDirectDamage`, name)
		}
	}
	for _, c := range []struct{ file, call string }{
		{"pkg/sim/spell.go", "w.ownerlessPointTarget("},
		{"pkg/sim/savedspellgraph.go", "w.ownerlessPointTarget("},
		{"pkg/sim/celleffect.go", "w.settleBlastLayers("},
		{"pkg/sim/savedcontinuation.go", "w.fireAreaBlast("},
		{"pkg/sim/savedcontinuation.go", "w.pulseAreaCloud("},
		{"pkg/sim/savedcontinuation.go", "w.paintAreaRingStage("},
		{"pkg/sim/savedspellgraph.go", "applySavedDirectDamage("},
		{"pkg/sim/savedcontinuation.go", "applySavedDirectDamage("},
	} {
		if !strings.Contains(src(c.file), c.call) {
			t.Errorf("%s does not call %s", c.file, c.call)
		}
	}
	for _, name := range []string{"pkg/sim/savedspellgraph.go", "pkg/sim/savedcontinuation.go"} {
		s := src(name)
		for _, copyOf := range []string{"pointEffectNeedsOwner(", "clearBlastLayers(", "cloudPulseCells(", "ringStageCells(", "blastCellsInMap("} {
			if strings.Contains(s, copyOf) {
				t.Errorf("%s holds its own copy of a shared rule: %s", name, copyOf)
			}
		}
	}
}
