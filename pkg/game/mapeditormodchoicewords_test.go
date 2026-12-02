package game

import (
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// wantChoiceWords checks every choice of the field holds the host encoding of
// the words, in order.
func wantChoiceWords(t *testing.T, x *MapInspector, f ui.InspectionField, words []string) {
	t.Helper()
	if len(f.Choices) != len(words) {
		t.Fatalf("%s holds %d choices, want %d", f.Key, len(f.Choices), len(words))
	}
	for i, id := range words {
		w := x.word(id)
		if want := EncodeHostText(w, x.font.Selector); f.Choices[i].Label != want {
			t.Fatalf("%s choice %d is %q, want %q", f.Key, i, f.Choices[i].Label, want)
		}
	}
}

// A choice list of the Screens and Settings pages reads in the font's
// encoding, not in UTF-8, on the Russian words and a Russian font.
func TestModPageChoicesAreInTheFontEncoding(t *testing.T) {
	x, s, _ := charactersPage(t, "ru")
	if x.font == nil || x.font.Selector == 0 {
		t.Fatal("the fixture has no Russian font selector")
	}
	if w := x.word("editor.screens.kind"); w == EncodeHostText(w, x.font.Selector) {
		t.Fatalf("the word %q is the same in the font's encoding", w)
	}
	pageStep(t, s, ui.ModScreensScope, screensAddKey, "")
	pageStep(t, s, ui.ModScreensScope, screensActionKey, "")
	seen := 0
	for _, f := range s.WorkspaceFields(ui.ModScreensScope) {
		var words []string
		switch {
		case strings.HasSuffix(f.Key, ".action"):
			words = screenActionWords
		case strings.HasSuffix(f.Key, ".kind"):
			words = screenKindWords
		case strings.HasSuffix(f.Key, ".place"):
			words = screenPlaceWords
		default:
			continue
		}
		wantChoiceWords(t, x, f, words)
		seen++
	}
	if seen != 3 {
		t.Fatalf("the Screens page held %d word lists, want 3", seen)
	}

	pageStep(t, s, ui.ModSettingsScope, settingsAddKey, "")
	types := []string{"editor.settings.type.int", "editor.settings.type.bool", "editor.settings.type.choice"}
	wantChoiceWords(t, x, pageField(t, s, ui.ModSettingsScope, "setting.0.type"), types)
	pageStep(t, s, ui.ModSettingsScope, "setting.0.type", "1")
	if got := heldSettings(t, s)[0].Kind; got != mod.KindBool {
		t.Fatalf("the setting is of kind %v", got)
	}
	wantChoiceWords(t, x, pageField(t, s, ui.ModSettingsScope, "setting.0.default"), []string{"editor.settings.no", "editor.settings.yes"})
}
