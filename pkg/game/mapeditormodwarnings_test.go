package game

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"againrom/pkg/mod"
)

func TestModRefusalKeepsItsWordsWhenTheLogChanges(t *testing.T) {
	m := mod.Manifest{ID: "sample", API: mod.SupportedAPI, AppliesTo: []string{"rom2-en", "rom2-ru"}}
	refused := mod.Fit(m, "rom1-en")
	if len(refused) != 1 || refused[0].Error() != `mod "sample": applies-to rom2-en,rom2-ru does not include the active base rom1-en` {
		t.Fatalf("loader log %v", refused)
	}
	cause := mod.WithWords(errors.New("changed log"), refused[0])
	x := &MapInspector{archives: &Archives{}, mod: &editorMod{contextIssue: cause.Error(), contextCause: cause}}
	for _, lang := range []string{"en", "ru"} {
		x.archives.Base.Profile.Language = lang
		want := x.word("editor.mod.readonly") + " " + fmt.Sprintf(x.word("editor.mod.why.appliesto"), x.baseNames("rom2-en,rom2-ru"), x.baseName("rom1-en"))
		if got := x.modContextRefusal(); got != want {
			t.Errorf("%s refusal %q, want %q", lang, got, want)
		}
	}
}

// A check warning reads as a sentence that names the mission, not as the
// loader's file and line, and it leaves the status once the mission that
// caused it is removed.
func TestModWarningsAreWordsAndLeaveWithTheirCause(t *testing.T) {
	_, s := contextEditor(t)
	n := firstModMapEdits(t, openInW(t, s, copyFixture(t, "reniesta")))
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
