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
// reads its sheet, the New row none; the Rename plaque puts a field with the
// name's clan over the row, and Enter stores the typed text and lists again.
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
			calls := &characterStoreCalls{rows: []SaveEntry{{Name: "b.a2c", Label: "Beta|Old"}}}
			files := fakeCharacterFiles(calls)
			var read, renamed []string
			files.Sheet = func(c string) (CharacterSheet, bool) {
				read = append(read, c)
				return CharacterSheet{Counts: [4]int64{1000, 5, 0, 2}}, true
			}
			files.Rename = func(c, n string) error {
				renamed = append(renamed, c+"="+n)
				calls.rows[0].Label = "Beta|" + n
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
			if m := a.flow.pageMessage(a.flow.loadView()); m == "Beta|Old" {
				t.Fatalf("the selected row's %q stands again under the rows", m)
			}
			r := plaque(characterRename)
			x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Size().Div(2)))
			if !ok {
				t.Fatalf("the Rename plaque %v is not in the window", r)
			}
			clickAt(a, now, image.Pt(x, y))
			v := a.flow.loadView()
			page, row := a.flow.loadPage(), a.flow.loadPage().List
			if field := page.NameBox; !v.ui.renaming || *v.nameField() != "Old" || field.Size() != image.Pt(206, page.rowFont.Height()+4) || field.Min != row.Min.Sub(image.Pt(0, 1)) {
				t.Fatalf("Rename opened a field %v at %v holding %q, want 206 wide at the row's left end, 1 over the row of %v holding Old", v.ui.renaming, field, *v.nameField(), row)
			}
			if texts := rowTexts(a); a.flow.loadPage().NameBox.Empty() || len(texts) != 2 {
				t.Fatalf("rows under the field: %q", texts)
			}
			compose()
			for range len("Old") {
				if err := a.HeadlessType("", true); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.HeadlessType("Gam ma", false); err != nil {
				t.Fatal(err)
			}
			key("enter")
			if a.flow.loadView().ui.renaming || !a.CharacterList() || !slices.Equal(renamed, []string{"b.a2c=Gam ma"}) ||
				!slices.Equal(rowTexts(a), []string{"Beta|Gam ma", "New Character"}) || a.HeadlessListSelection() != 0 {
				t.Fatalf("Enter: field open %v renamed %q rows %q on row %d", a.flow.loadView().ui.renaming, renamed, rowTexts(a), a.HeadlessListSelection())
			}
			// Escape, and Enter on the unchanged text, close the field alone and
			// write nothing.
			for i, k := range []string{"escape", "enter"} {
				clickAt(a, now.Add(time.Duration(i+1)*time.Minute), image.Pt(x, y))
				if !a.flow.loadView().ui.renaming {
					t.Fatal("the Rename plaque did not open the field again")
				}
				key(k)
				if a.flow.loadView().ui.renaming || !a.CharacterList() || len(renamed) != 1 {
					t.Fatalf("%s: field open %v renamed %q", k, a.flow.loadView().ui.renaming, renamed)
				}
			}
		})
	}
}

// TestMpRestSettingsOverSelectNewCharacterBrightAndColumnScroll checks the
// second game's multiplayer screens: TCP/IP Settings composes Select
// Connection beneath it, the New Character row draws in the ink of the other
// rows, and the column stands still while the rows scroll (R2-ENGINE-5861).
func TestMpRestSettingsOverSelectNewCharacterBrightAndColumnScroll(t *testing.T) {
	countPixels := func(pix *image.RGBA, r image.Rectangle, c color.RGBA) int {
		n := 0
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if pix.RGBAAt(x, y) == c {
					n++
				}
			}
		}
		return n
	}
	setupCharacterFrame := func(a *App, rows []SaveEntry) *GeneratorDescription {
		t.Helper()
		l := secondTestGenerator(t)
		art := &ChargenPresentation{Layout: l, Font: chargenTestFont(),
			LoaderPlate:  panelTestPicture(image.Rect(0, 0, 160, 238), color.RGBA{40, 30, 20, 255}),
			LoaderColumn: panelTestPicture(image.Rect(0, 0, 320, 480), color.RGBA{40, 30, 20, 255})}
		words := [8]string{"Accept", "Delete", "Rename", "Cancel", "GOLD", "MONSTERS", "PLAYERS", "DIED"}
		a.SetCharacterPage(CharacterPage{Title: "Characters", OK: "Accept", New: "New Character", Delete: true,
			Frame: &CharacterFrame{Art: art, Words: words, Empty: [2]string{"No units", "selected"}}})
		c := &characterStoreCalls{rows: rows}
		f := fakeCharacterFiles(c)
		f.Sheet = func(string) (CharacterSheet, bool) { return CharacterSheet{}, true }
		a.SetCharacterFiles(f)
		return l
	}

	// TCP/IP Settings stands over Select Connection, which is composed
	// beneath it and still differs from the plain page.
	a := multiplayerApps(t)["second"]
	a.flow.menuFont = gameMenuTestFont()
	calls := &characterStoreCalls{rows: []SaveEntry{{Name: "b.chr", Label: "Beta"}}}
	files := fakeCharacterFiles(calls)
	files.Maps = func(string) []MapChoiceItem {
		return []MapChoiceItem{{Source: "m.alm", Row: PickerRow{Text: "Map", Choosable: true}}}
	}
	files.Enter = func(string, string) (MapOpener, error) { return nil, nil }
	a.SetCharacterFiles(files)
	if err := a.HeadlessActivate("multi player"); err != nil {
		t.Fatal(err)
	}
	plain, err := a.composeListPage()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessKey("enter"); err != nil {
		t.Fatal(err)
	}
	if got, open := a.HeadlessConnection(); !open || got.Title != "Select Connection for Multiplayer Game" {
		t.Fatalf("Accept on a character row opened %v %q, want Select Connection", open, got.Title)
	}
	selectPix, err := a.composeListPage()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessKey("enter"); err != nil {
		t.Fatal(err)
	}
	if got, open := a.HeadlessConnection(); !open || got.Title != "TCP/IP Settings" {
		t.Fatalf("Ok in Select Connection opened %v %q, want TCP/IP Settings", open, got.Title)
	}
	settingsPix, err := a.composeListPage()
	if err != nil {
		t.Fatal(err)
	}
	panel := a.flow.loadPage().Panel
	under := a.flow.loadUI.connect.selectRun.layout(a.flow.menuFont, panel).Rect
	top := a.flow.loadUI.connect.run.layout(a.flow.menuFont, panel).Rect
	if under.Empty() || top.Empty() || top.Dy() >= under.Dy() {
		t.Fatalf("Settings window %v does not stand inside Select Connection's %v", top, under)
	}
	diff := 0
	for y := under.Min.Y; y < under.Max.Y; y++ {
		for x := under.Min.X; x < under.Max.X; x++ {
			if image.Pt(x, y).In(top) {
				continue
			}
			if settingsPix.RGBAAt(x, y) != selectPix.RGBAAt(x, y) {
				t.Fatalf("Settings stage pixel (%d,%d) %v, want Select Connection's %v beneath it",
					x, y, settingsPix.RGBAAt(x, y), selectPix.RGBAAt(x, y))
			}
			if selectPix.RGBAAt(x, y) != plain.RGBAAt(x, y) {
				diff++
			}
		}
	}
	if diff == 0 {
		t.Fatal("Select Connection's window leaves no pixel different from the plain page")
	}

	// The unselected New Character row draws the loader's gold as the character
	// rows do, and the selected New row the selected look.
	build := multiplayerApps(t)["second"]
	build.flow.menuFont = gameMenuTestFont()
	l := setupCharacterFrame(build, []SaveEntry{{Name: "b.a2c", Label: "Beta"}, {Name: "a.a2c", Label: "Alpha"}})
	if err := build.HeadlessActivate("multi player"); err != nil {
		t.Fatal(err)
	}
	pix, err := build.composeListPage()
	if err != nil {
		t.Fatal(err)
	}
	row := func(a *App, i int) image.Rectangle { return a.pageListBox(a.flow.loadView()).Row(i) }
	if n := countPixels(pix, row(build, 2), l.Loader.RowInk.RGBA()); n == 0 {
		t.Fatal("the unselected New Character row draws no gold pixel")
	}
	if n := countPixels(pix, row(build, 1), l.Loader.RowInk.RGBA()); n == 0 {
		t.Fatal("an unselected character row draws no dull gold pixel")
	}
	if err := build.HeadlessKey("down"); err != nil {
		t.Fatal(err)
	}
	if err := build.HeadlessKey("down"); err != nil {
		t.Fatal(err)
	}
	pix, err = build.composeListPage()
	if err != nil {
		t.Fatal(err)
	}
	if n := countPixels(pix, row(build, 2), l.Loader.Selected.RGBA()); n == 0 {
		t.Fatal("the selected New Character row draws no selected ink")
	}

	// A press on an empty row or beside the list, where a bar would stand,
	// keeps the character (R2-ENGINE-6058).
	build.flow.loadList.Select(0)
	list := build.pageListBox(build.flow.loadView())
	for i, p := range []image.Point{list.Row(9).Min.Add(image.Pt(40, 8)), {X: list.Rect.Max.X + 10, Y: list.Row(12).Min.Y}, list.Row(1).Min.Add(image.Pt(40, 8))} {
		x, y, ok := build.nativeFrameToWindow(p)
		if !ok {
			t.Fatalf("%v is not in the window", p)
		}
		clickAt(build, time.Unix(1_700_000_000, 0).Add(time.Duration(i)*time.Minute), image.Pt(x, y))
		if want := i / 2; build.HeadlessListSelection() != want {
			t.Fatalf("a press at %v chose row %d, want %d", p, build.HeadlessListSelection(), want)
		}
	}

	// With more rows than fit, the scrolled list leaves the column whole.
	scroll := multiplayerApps(t)["second"]
	scroll.flow.menuFont = gameMenuTestFont()
	saves := make([]SaveEntry, 16)
	for i := range saves {
		saves[i] = SaveEntry{Name: string(rune('a'+i)) + ".chr", Label: string(rune('A' + i))}
	}
	sl := setupCharacterFrame(scroll, saves)
	col := image.NewRGBA(image.Rect(0, 0, 320, 480))
	for y := 0; y < 480; y++ {
		for x := 0; x < 320; x++ {
			col.SetRGBA(x, y, color.RGBA{R: uint8(y), G: uint8(y / 2), B: uint8(y/4 + 20), A: 255})
		}
	}
	scroll.flow.pages.characterSet.Frame.Art.LoaderColumn = col
	if err := scroll.HeadlessActivate("multi player"); err != nil {
		t.Fatal(err)
	}
	unscrolled, err := scroll.composeListPage()
	if err != nil {
		t.Fatal(err)
	}
	box := scroll.flow.loadPage().backdrop.columnBox
	if box != image.Rect(160, 0, 480, 480) {
		t.Fatalf("column box %v, want the loader's 320x480 column", box)
	}
	for _, y := range []int{20, 240, 470} {
		if got, want := unscrolled.RGBAAt(box.Min.X+20, box.Min.Y+y), col.RGBAAt(20, y); got != want {
			t.Fatalf("unscrolled column pixel y=%d %v, want the picture's %v", y, got, want)
		}
	}
	for range 16 {
		if err := scroll.HeadlessKey("down"); err != nil {
			t.Fatal(err)
		}
	}
	topRow, _ := scroll.flow.loadList.Visible()
	offset := topRow * sl.Loader.Pitch
	if offset <= 0 || offset >= box.Dy()/3 {
		t.Fatalf("scroll offset %d (%d rows), want a scroll inside the top third", offset, topRow)
	}
	scrolled, err := scroll.composeListPage()
	if err != nil {
		t.Fatal(err)
	}
	for _, y := range []int{20, 240, 350} {
		if got, want := scrolled.RGBAAt(box.Min.X+20, y), col.RGBAAt(20, y); got != want {
			t.Fatalf("scrolled column pixel y=%d %v, want the picture's %v", y, got, want)
		}
	}
}
