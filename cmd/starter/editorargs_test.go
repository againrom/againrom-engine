package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	basepkg "againrom/pkg/base"
)

// Only the game receives the detected base and enabled mods.
func TestEditorArgumentsNameTheAssetRootAndStarterWorkingDirectory(t *testing.T) {
	for _, c := range []struct {
		name, ini string
		base      bool
	}{
		{"no base, no mods", "[starter]\nlast-base = en\n[bases]\nen = {root}\n", false},
		{"base and mods", "[starter]\nlast-base = en\n[bases]\nen = {root}\n[mods]\nenabled = alpha\n", true},
	} {
		r := newRig(t, c.ini)
		if c.base {
			writeModFolder(t, filepath.Join(r.dir, "mods"), "alpha", goodMod("alpha"))
			r.fakes.validRoots[r.root] = profileInfo(basepkg.ROM1EN, true)
		}
		exe := writeEditor(t, r)
		a := r.app()
		got, _, start, check, err := a.mapEditorPlan()
		if err != nil || got != exe {
			t.Fatalf("%s: plan %q, %v", c.name, got, err)
		}
		if want := []string{"-editor", "-assets", r.root, "-starter-cwd", starterPath(".")}; !reflect.DeepEqual(start, want) {
			t.Errorf("%s: editor arguments %q, want %q", c.name, start, want)
		}
		if want := []string{"-editor", "-assets", r.root, "-starter-cwd", starterPath("."), "-list"}; !reflect.DeepEqual(check, want) {
			t.Errorf("%s: map list arguments %q, want %q", c.name, check, want)
		}
		if c.base {
			line, err := a.command(a.selected())
			if err != nil || !strings.Contains(line, "-base rom1-en") || !strings.Contains(line, "-mods alpha") {
				t.Errorf("%s: the game's command line %q (%v) lacks the base or the mods", c.name, line, err)
			}
		}
	}
}
