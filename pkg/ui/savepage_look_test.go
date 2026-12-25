package ui

import (
	"image"
	"image/color"
	"image/draw"
	"reflect"
	"testing"

	"againrom/pkg/formats/textinput"
	"againrom/pkg/render/text"
)

// lookPage is a save page as the second game builds it: ruled rows, a name
// hint, row hints and a gold heading while the list has the focus.
func lookPage(p *pageSeamsFake) SavePage {
	page := testSavePage(p)
	page.Ruled, page.RowHint = true, true
	page.NameHint = "ENTER A NAME"
	page.NameBox = image.Rect(120, 98, 527, 122)
	page.List = image.Rect(120, 160, 503, 160)
	page.Rows = 7
	page.EmptyInk = loadDisabledText
	page.Texts = []PageText{{Text: "Saved Games", At: image.Pt(120, 134), Focus: true, Listing: true}}
	return page
}

func lookApp(t *testing.T, fake *pageSeamsFake) *App {
	t.Helper()
	font := chargenTestFont()
	a := newTestApp(t, appRows(1), okLoader(t))
	a.SetWords(AuthoredWords(), font, func(r rune) (byte, bool) { return textinput.EncodeRune(r, font.Selector) })
	a.SetTooltipFont(font)
	seams := fake.seams()
	seams.CanDelete = func(dir, name string) bool { return true }
	seams.PrepareDelete = func(dir, name string) (func() error, error) {
		return func() error {
			for i, e := range fake.entries {
				if e.Name == name {
					fake.entries = append(fake.entries[:i], fake.entries[i+1:]...)
					break
				}
			}
			return nil
		}, nil
	}
	a.SetSaveDialogSeams(seams)
	page := lookPage(fake)
	a.SetSavePages(SavePages{Load: firstLoadPage(LoadWindowWords{}), Save: &page})
	openTestSavePage(t, a)
	return a
}

// secondRowInk is the ink of the list's second row, the saved game.
func secondRowInk(t *testing.T, a *App) (ink color.RGBA) {
	t.Helper()
	v := a.flow.saveScreen.view()
	row := a.pageListBox(v).Row(1)
	for _, c := range text.Record(func() {
		if _, err := a.composePage(v); err != nil {
			t.Fatal(err)
		}
	}) {
		if image.Pt(c.X, c.Y).In(row) {
			ink = c.Color
		}
	}
	return ink
}

func headingColor(t *testing.T, a *App) (got bool, gold bool) {
	t.Helper()
	calls := text.Record(func() {
		if _, err := a.composePage(a.flow.saveScreen.view()); err != nil {
			t.Fatal(err)
		}
	})
	for _, c := range calls {
		if c.Y == 134 && c.X == 120 {
			return true, c.Color == loadSelectedText
		}
	}
	return false, false
}

func TestSavePageHeadingIsGoldWhileTheListHasTheFocus(t *testing.T) {
	fake := &pageSeamsFake{entries: []SaveEntry{{Name: "game0000.sav", Label: "Alpha"}}}
	a := lookApp(t, fake)
	if drawn, gold := headingColor(t, a); !drawn || gold {
		t.Fatalf("heading drawn %v gold %v on a fresh page, want drawn and not gold", drawn, gold)
	}
	v := a.flow.saveScreen.view()
	a.stepPage(v, appInput{Down: true})
	if drawn, gold := headingColor(t, a); !drawn || !gold {
		t.Fatalf("heading drawn %v gold %v after a list key, want gold", drawn, gold)
	}
	if ink := secondRowInk(t, a); ink != listSelectedInk {
		t.Fatalf("chosen row ink %v while the list has the focus, want gold (R2-ENGINE-6408)", ink)
	}
	a.stepPage(v, appInput{Typed: "x"})
	if ink := secondRowInk(t, a); ink != listUnlitInk {
		t.Fatalf("chosen row ink %v while the name box has the focus, want %v (SESS-296)", ink, listUnlitInk)
	}
	if _, gold := headingColor(t, a); gold {
		t.Fatal("heading stays gold after typing in the name box")
	}
}

// A press on the save that is already chosen puts its title back over a typed
// one, so Ok writes the file the field names. On the Empty Slot the typed
// title stays.
func TestAPressOnTheChosenSaveGivesItsTitleBack(t *testing.T) {
	for _, row := range []struct {
		row  int
		want string
	}{{1, "Alpha"}, {0, "Beta"}} {
		a := lookApp(t, &pageSeamsFake{entries: []SaveEntry{{Name: "game0000.sav", Label: "Alpha"}, {Name: "game0001.sav", Label: "Beta"}}})
		v := a.flow.saveScreen.view()
		x, y, _ := a.nativeFrameToWindow(a.pageListBox(v).Row(row.row).Min.Add(image.Pt(10, 5)))
		press := func() {
			a.stepPage(v, appInput{CursorX: x, CursorY: y, PrimaryPressed: true, Viewer: Input{PrimaryDown: true}})
			a.stepPage(v, appInput{CursorX: x, CursorY: y, PrimaryReleased: true})
		}
		press()
		*v.nameField() = "Beta"
		press()
		if got := *v.nameField(); got != row.want || v.list.Selection() != row.row {
			t.Errorf("row %d pressed again: the field reads %q with row %d chosen, want %q", row.row, got, v.list.Selection(), row.want)
		}
		// The list has the focus now: the name shows its caret again once a
		// letter is typed, and keeps it at Home.
		caret := func() (shown bool) {
			for _, c := range recordWidgets(t, func() { _, _ = a.composeSaveScreen() }) {
				if c.kind == widgetEdit && c.rect == v.page.NameBox {
					shown = c.state.(editField).Focus
				}
			}
			return shown
		}
		if caret() {
			t.Error("the name line shows a caret while the list has the focus")
		}
		for _, in := range []appInput{{CursorX: x, CursorY: y, Typed: "A"}, {CursorX: x, CursorY: y, Home: true}} {
			if a.stepPage(v, in); !caret() {
				t.Errorf("no caret in the name line after %q, Home %v", in.Typed, in.Home)
			}
		}
	}
}

func TestSavePageRowDetailAndNameHintAreHoverCaptions(t *testing.T) {
	fake := &pageSeamsFake{entries: []SaveEntry{{Name: "game0000.sav", Label: "Alpha", Detail: "Alpha  01.02.2003  04:05:06"}}}
	a := lookApp(t, fake)
	a.flow.saveScreen.list.Select(1)
	if got := a.flow.pageMessage(a.flow.saveScreen.view()); got != "" {
		t.Fatalf("line under the list %q, want none", got)
	}
	a.tooltipPoint = image.Pt(130, 105)
	if got := a.tooltipTarget().lines; !reflect.DeepEqual(got, []string{"ENTER A NAME"}) {
		t.Fatalf("name box caption %q", got)
	}
	box := a.pageListBox(a.flow.saveScreen.view())
	a.tooltipPoint = box.Row(1).Min.Add(image.Pt(10, 5))
	if got := a.tooltipTarget().lines; !reflect.DeepEqual(got, []string{"Alpha  01.02.2003  04:05:06"}) {
		t.Fatalf("row caption %q", got)
	}
	a.tooltipPoint = box.Row(0).Min.Add(image.Pt(10, 5))
	if got := a.tooltipTarget().lines; got != nil {
		t.Fatalf("Empty Slot row caption %q, want none", got)
	}
}

func TestSavePageListIsRuledAndTheFirstGamesIsNot(t *testing.T) {
	fake := &pageSeamsFake{}
	a := lookApp(t, fake)
	if box := a.pageListBox(a.flow.saveScreen.view()); !box.Ruled || !box.Dark || box.Rows != 7 {
		t.Fatalf("save list ruled %v dark %v rows %d", box.Ruled, box.Dark, box.Rows)
	}
	first := pageView{page: firstLoadPage(LoadWindowWords{})}
	box := a.pageListBox(first)
	if box.Ruled || !box.Framed || box.Dark || box.BarGap != 3 {
		t.Fatalf("first game's list ruled %v framed %v dark %v bar gap %d", box.Ruled, box.Framed, box.Dark, box.BarGap)
	}
	// Its chosen row darkens what lies under it, and leaves the next row.
	ground := color.RGBA{132, 121, 99, 255}
	pic := image.NewRGBA(image.Rect(0, 0, 640, 480))
	draw.Draw(pic, pic.Bounds(), &image.Uniform{C: ground}, image.Point{}, draw.Src)
	rows := NewPicker([]PickerRow{{Choosable: true}, {Choosable: true}})
	rows.Select(0)
	drawListBox(pic, a.flow.menuFont, a.media.scroll, box, rows, nil, image.Point{}, false)
	at := image.Pt(box.Rect.Dx()/2, box.Row(0).Dy()/2)
	if got, want := pic.RGBAAt(box.Row(0).Min.X+at.X, box.Row(0).Min.Y+at.Y), mustLevel(t, 10).Color(ground); got != want {
		t.Fatalf("chosen row pixel %v, want %v", got, want)
	}
	if got := pic.RGBAAt(box.Row(1).Min.X+at.X, box.Row(1).Min.Y+at.Y); got != ground {
		t.Fatalf("next row pixel %v, want the ground %v", got, ground)
	}
	if rows := a.HeadlessRows(); len(rows) == 0 || rows[0].Ink != loadDisabledText {
		t.Fatalf("Empty Slot row ink %v", rows)
	}
}

// MENU-655, R2-ENGINE-6671: after Delete the row that moved up is chosen, after
// the last row the new last one, and with no save left the Empty Slot with an
// empty name.
func TestSavePageDeleteChoosesTheRowThatMovedUp(t *testing.T) {
	fake := &pageSeamsFake{entries: []SaveEntry{
		{Name: "game0002.sav", Label: "Alpha"}, {Name: "game0001.sav", Label: "Beta"}, {Name: "game0000.sav", Label: "Gamma"}}}
	a := lookApp(t, fake)
	if err := a.HeadlessSaveSelect(2); err != nil {
		t.Fatal(err)
	}
	if got := a.flow.saveScreen.request.Label; got != "Beta" {
		t.Fatalf("name %q before the delete", got)
	}
	for _, want := range []struct {
		row  int
		name string
	}{{2, "Gamma"}, {1, "Alpha"}, {0, ""}} {
		v := a.flow.saveScreen.view()
		a.flow.confirmDeletePage(v)
		if !v.ui.confirm {
			t.Fatal("Delete did not ask")
		}
		a.acceptPage(v)
		s := a.flow.saveScreen
		if s.list.Selection() != want.row || s.request.Label != want.name {
			t.Fatalf("after Delete and Yes: row %d name %q, want row %d name %q", s.list.Selection(), s.request.Label, want.row, want.name)
		}
	}
	if rows := a.HeadlessRows(); len(rows) != 1 {
		t.Fatalf("rows %d after the deletes, want the Empty Slot alone", len(rows))
	}
}
