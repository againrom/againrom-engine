package game

import (
	"strings"
	"testing"
	"unicode/utf8"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

// The map editor's unit card shows each placed unit's name and the name its
// empty field inherits in UTF-8; on the Russian install both read in Russian
// letters and never as question marks.
func TestReleaseMapEditorUnitCardNamesShowRussianLetters(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	x := installedInspector(t)
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open("scenario/10.alm"); err != nil {
		t.Fatal(err)
	}
	closeMapPanel(t, e)
	ru := installLanguage(x) == "ru"
	seen, cyr := 0, 0
	doc := e.Document()
	for _, r := range doc.Records {
		if r.Kind != ui.KindUnit {
			continue
		}
		rec := recordOf(doc, "Unit", r.Index)
		if rec < 0 || !e.Select(rec, false) {
			t.Fatalf("unit %d cannot be selected", r.Index)
		}
		subject, ok := e.UnitCharacterSubject()
		if !ok {
			t.Fatalf("unit %d has no card", r.Index)
		}
		name, named := ui.PanelSubjectName(subject)
		fields := e.ObjectFields()
		inherited := fields[fieldIndex(t, fields, placedNameField)].Inherited
		if !named || name == "" || inherited == "" {
			t.Errorf("unit %d card name %q named %v, inherited %q", r.Index, name, named, inherited)
			continue
		}
		if !utf8.ValidString(name) || !utf8.ValidString(inherited) || strings.ContainsAny(name+inherited, "?") {
			t.Errorf("unit %d card name %q, inherited %q does not read as UTF-8", r.Index, name, inherited)
		}
		if ru && cyrillic.MatchString(name) && cyrillic.MatchString(inherited) {
			cyr++
		}
		seen++
	}
	if seen == 0 || ru && cyr != seen {
		t.Fatalf("%d unit cards, %d with Russian letters in both names", seen, cyr)
	}
	t.Logf("root=%s unit cards=%d, both names Russian=%d", x.archives.Root, seen, cyr)
}
