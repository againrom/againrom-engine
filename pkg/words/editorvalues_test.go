package words

import (
	"strings"
	"testing"
)

func TestEditorUnitValueMeaningsExistInBothLanguages(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		b := For(lang)
		for _, key := range []string{"owner", "classkey", "tier", "class", "definition", "unitdefinition", "npcdefinition", "group", "gear", "skipgear", "result", "untilrecount"} {
			id := "editor.unit.meaning." + key
			text := b.Text(id)
			if text == id || text == "" || strings.ContainsAny(text, "ёЁ") {
				t.Fatalf("%s: %s=%q", lang, id, text)
			}
		}
	}
}

func TestEditorUnitBlockWordsExistInBothLanguages(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		b := For(lang)
		for _, id := range []string{"editor.unit.group.vitals", "editor.unit.group.attributes", "editor.unit.group.defence",
			"editor.unit.group.skills", "editor.unit.group.protections", "editor.unit.group.equipment", "editor.unit.clear",
			"editor.unit.zero.allowed", "editor.unit.zero.refused", "editor.unit.zero.error"} {
			text := b.Text(id)
			if text == id || text == "" || strings.ContainsAny(text, "ёЁ") {
				t.Fatalf("%s: %s=%q", lang, id, text)
			}
		}
		for _, id := range []string{"editor.unit.meaning.template", "editor.unit.meaning.explicit"} {
			if b.Text(id) != id {
				t.Fatalf("%s still carries the retired %s", lang, id)
			}
		}
	}
}

func TestEditorKeptMessageSaysNothingWasLost(t *testing.T) {
	if got := For("ru").Text("editor.message.kept"); got != "Карта и история правок не тронуты." {
		t.Fatalf("ru: %q", got)
	}
	if got := For("en").Text("editor.message.kept"); got != "The map and its edit history are kept." {
		t.Fatalf("en: %q", got)
	}
}

func TestEditorScreensHelpExplainsOverflowAndMissionActions(t *testing.T) {
	for _, tc := range []struct{ lang, scroll, abandon, restart, limit string }{
		{"en", "scroll", "Abandon", "Restart", "up to "},
		{"ru", "прокрут", "Покинуть", "Начать", "до "},
	} {
		b := For(tc.lang)
		help := b.Text("editor.screens.help")
		for _, word := range []string{b.Text("menu.mods"), tc.scroll, tc.abandon, tc.restart} {
			if !strings.Contains(help, word) {
				t.Errorf("%s: missing %q in %q", tc.lang, word, help)
			}
		}
		if strings.Contains(help, tc.limit+"3") || strings.Contains(help, tc.limit+"2") {
			t.Errorf("%s: obsolete menu limits in %q", tc.lang, help)
		}
	}
}
