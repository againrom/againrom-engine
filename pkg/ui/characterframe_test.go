package ui

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"
)

// With the second game's loader the character list is the full-screen
// character page of the owner's pictures of the original: the rows stand in
// the column and Accept, Delete and Cancel on their plaques; a character row
// reads its sheet, the New row none; the Rename plaque opens a box holding
// the row's name, and its Ok stores the typed name and lists the row again.
func TestCharacterPageIsTheFullScreenFrame(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	for name, a := range multiplayerApps(t) {
		t.Run(name, func(t *testing.T) {
			a.flow.menuFont = gameMenuTestFont()
			l := secondTestGenerator(t)
			if l.Loader == nil {
				t.Fatal("the second game's generator has no loader")
			}
			board := color.RGBA{40, 30, 20, 255}
			art := &ChargenPresentation{Layout: l, Font: chargenTestFont(),
				LoaderPlate:  panelTestPicture(image.Rect(0, 0, 160, 238), board),
				LoaderColumn: panelTestPicture(image.Rect(0, 0, 320, 480), board)}
			words := [8]string{"Accept", "Delete", "Rename", "Cancel", "GOLD", "MONSTERS", "PLAYERS", "DIED"}
			a.SetCharacterPage(CharacterPage{Title: "Characters", OK: "Accept", New: "New Character", Delete: true,
				Frame: &CharacterFrame{Art: art, Words: words, Empty: [2]string{"No units", "selected"}}})
			calls := &characterStoreCalls{rows: []SaveEntry{{Name: "b.a2c", Label: "Beta"}}}
			files := fakeCharacterFiles(calls)
			var read, renamed []string
			files.Sheet = func(c string) (CharacterSheet, bool) {
				read = append(read, c)
				return CharacterSheet{Counts: [4]int64{1000, 5, 0, 2}}, true
			}
			files.Rename = func(c, n string) error {
				renamed = append(renamed, c+"="+n)
				calls.rows[0].Label = n
				return nil
			}
			a.SetCharacterFiles(files)
			key := func(k string) {
				t.Helper()
				if err := a.HeadlessKey(k); err != nil {
					t.Fatal(err)
				}
			}
			compose := func() {
				t.Helper()
				if _, err := a.composeListPage(); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.HeadlessActivate("multi player"); err != nil {
				t.Fatal(err)
			}
			page, plaque := a.flow.loadPage(), func(i int) image.Rectangle { return l.Detail.Commands[i].Rect.Rectangle() }
			if page.backdrop == nil || !page.List.In(l.Loader.Column.Rect.Rectangle()) || page.Rows != l.Loader.Rows ||
				page.Buttons[loadOKButton].Rect != plaque(characterAccept) || page.Buttons[loadDeleteButton].Rect != plaque(characterDelete) ||
				page.Buttons[loadCancelButton].Rect != plaque(characterCancel) || len(page.Texts) != 0 {
				t.Fatalf("the character page is not the full-screen frame: list %v buttons %+v", page.List, page.Buttons)
			}
			compose()
			key("down")
			compose()
			if !slices.Equal(read, []string{"b.a2c"}) {
				t.Fatalf("sheets read %q, want the character row's once and none for the New row", read)
			}
			key("up")
			if m := a.flow.pageMessage(a.flow.loadView()); m == "Beta" {
				t.Fatalf("the selected row's %q stands again under the rows", m)
			}
			r := plaque(characterRename)
			x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Size().Div(2)))
			if !ok {
				t.Fatalf("the Rename plaque %v is not in the window", r)
			}
			clickAt(a, now, image.Pt(x, y))
			if got, open := a.HeadlessConnection(); !open || got.Title != "Rename" || got.Field != "Beta" {
				t.Fatalf("Rename opened %v %+v, want the box holding Beta", open, got)
			}
			compose()
			for range len("Beta") {
				if err := a.HeadlessType("", true); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.HeadlessType("Gam ma", false); err != nil {
				t.Fatal(err)
			}
			key("enter")
			if _, open := a.HeadlessConnection(); open || !a.CharacterList() || !slices.Equal(renamed, []string{"b.a2c=Gam ma"}) ||
				!slices.Equal(rowTexts(a), []string{"Gam ma", "New Character"}) || a.HeadlessListSelection() != 0 {
				t.Fatalf("Rename Ok: box %v renamed %q rows %q on row %d", open, renamed, rowTexts(a), a.HeadlessListSelection())
			}
			// Ok on the name the box opened with writes nothing.
			clickAt(a, now.Add(time.Minute), image.Pt(x, y))
			if _, open := a.HeadlessConnection(); !open {
				t.Fatal("the Rename plaque did not open the box again")
			}
			key("enter")
			if _, open := a.HeadlessConnection(); open || len(renamed) != 1 {
				t.Fatalf("Rename Ok on the listed name: box %v renamed %q", open, renamed)
			}
		})
	}
}
