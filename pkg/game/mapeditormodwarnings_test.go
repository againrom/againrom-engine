package game

import (
	"strings"
	"testing"
)

// A check warning reads as a sentence that names the mission, not as the
// loader's file and line, and it leaves the status once the mission that
// caused it is removed.
func TestModWarningsAreWordsAndLeaveWithTheirCause(t *testing.T) {
	_, s := contextEditor(t)
	n := openInW(t, s, copyFixture(t, "reniesta"))
	warned := n.ModStatus().Warnings
	if len(warned) == 0 {
		t.Fatal("the mission's map has no start point and the status does not say so")
	}
	for _, w := range warned {
		if strings.Contains(w.Text, "data/missions.toml") || strings.Contains(w.Text, `mod "`) || !strings.Contains(w.Text, "Reniesta") {
			t.Errorf("warning %q is not a sentence naming the mission", w.Text)
		}
	}
	if _, err := n.SetWorkspaceField("package", "remove", "confirmed"); err != nil {
		t.Fatal(err)
	}
	if left := n.ModStatus().Warnings; len(left) != 0 {
		t.Errorf("the mission is removed and the status still warns: %+v", left)
	}
}
