package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"
)

// warnedStatus has status-line warnings that jump to their pages.
var warnedStatus = ModStatus{
	Open: true,
	Warnings: []ModStatusLine{
		{Text: "Terrain warning", Page: ModTerrainScope},
		{Text: "Missions warning", Page: ModMissionsPage},
	},
}

// pagesEditor is answersEditor with status warnings and a mission name longer
// than its row.
func pagesEditor(t *testing.T, lang string) (*MapEditor, *modesCalls) {
	t.Helper()
	e, calls := answersEditor(t, lang)
	host := e.doc.Edits.(everyPageHost)
	host.status = warnedStatus
	for i := range host.fields {
		if host.fields[i].Key == "source" {
			host.fields[i].Choices[0].Label = strings.Repeat("The long road over the northern pass ", 8) + "(25)"
		}
	}
	_ = e.Key("package")
	return e, calls
}

// modLayout is W's spec and layout as shown.
func modLayout(t *testing.T, e *MapEditor) (popupSpec, popupLayout) {
	t.Helper()
	s, _, ok := e.modSpec()
	if !ok {
		t.Fatal("no window spec")
	}
	return s, layoutPopup(s, e.font, e.bodyFont())
}

// Each page of W at 1920x1080, in English and in Russian, keeps every part
// inside the screen, shows each label whole or cut with its whole text in
// its tip, and answers hit at each rectangle.
func TestModPagesHaveTheirLayoutPropertiesOnTheTargetScreen(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		e, _ := pagesEditor(t, lang)
		pages := e.modPages()
		if len(pages) != 6 {
			t.Fatalf("%s: W shows %d pages, want 6: %v", lang, len(pages), pages)
		}
		for k, n := range pages {
			e.turnModPage(k)
			modPageProperties(t, e, image.Rect(0, 0, 1920, 1080), fmt.Sprintf("%s page %d", lang, n))
		}
	}
}

// A press through the input path on each tab shows its page; on a status-line
// warning jumps to its page; on a list row chooses that thing; on a paired
// EN/RU row edits the Russian input directly.
func TestModPagesAnswerPressesThroughTheInputPath(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		e, calls := pagesEditor(t, lang)
		pages := e.modPages()
		for n := range pages {
			_, l := modLayout(t, e)
			if n >= len(l.Tabs) {
				t.Fatalf("%s: %d tabs for %d pages", lang, len(l.Tabs), len(pages))
			}
			modesClick(e, boxMidpoint(l.Tabs[n]))
			if e.modPage != pages[n] {
				t.Errorf("%s: tab %d shows page %d, want %d", lang, n, e.modPage, pages[n])
			}
		}

		for _, want := range []struct {
			line string
			page int
		}{{"Terrain warning", modPageTerrain}, {"Missions warning", modPageFields}} {
			turnTo(t, e, modPageItems)
			s, l := modLayout(t, e)
			pressed := false
			for i, rect := range l.Notes {
				if i < len(s.Notes) && strings.Contains(s.Notes[i], want.line) {
					modesClick(e, boxMidpoint(rect))
					pressed = true
					break
				}
			}
			if !pressed {
				t.Fatalf("%s: the status line lacks %q: %+v", lang, want.line, s.Notes)
			}
			if e.modPage != want.page {
				t.Errorf("%s: warning %q shows page %d, want %d", lang, want.line, e.modPage, want.page)
			}
		}

		turnTo(t, e, modPageItems)
		s, l := modLayout(t, e)
		pressed := false
		for _, r := range l.Rows {
			if row := s.Rows[r.Index]; row.Column == 0 && row.Label == "Weapon Pike" && !r.Label.Empty() {
				modesClick(e, boxMidpoint(r.Label))
				pressed = true
			}
		}
		if !pressed {
			t.Fatalf("%s: the Items list has no row Weapon Pike: %+v", lang, s.Rows)
		}
		s, l = modLayout(t, e)
		chosen := ""
		for _, r := range s.Rows {
			if r.Column == 1 && len(r.Buttons) > 0 {
				chosen = r.Label
				break
			}
		}
		if chosen != "Weapon Pike" {
			t.Errorf("%s: after a press on its list row the chosen thing is %q", lang, chosen)
		}
		// Click the RU side of the paired name input and accept an edit.
		edited := false
		for _, r := range l.Rows {
			if !r.Control2.Empty() {
				modesClick(e, boxMidpoint(r.Control2))
				_ = e.Key("clear")
				e.TextInput("Pika")
				_ = e.Key("enter")
				edited = true
				break
			}
		}
		if !edited {
			t.Fatalf("%s: Items has no paired EN/RU row", lang)
		}
		if got := strings.Join(calls.lines, "\n"); !strings.Contains(got, "weapon.pike.name.ru") {
			t.Errorf("%s: paired RU input ran: %s", lang, got)
		}
	}
}
