package game

import (
	"bytes"
	"image"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// A chrome composed and settled in the region that changed is the chrome
// composed and settled whole: two editors take the same events, one whole.
func TestCampaignGraphChromeRegionEqualsWhole(t *testing.T) {
	dir := fileFormMod(t, map[string][]byte{"10.almx": graphExtendedMap(t), "11.almx": graphExtendedMap(t), "12.almx": graphExtendedMap(t)})
	a, _ := graphFormStateIn(t, dir)
	b, _ := graphFormStateIn(t, dir)
	b.SetChromeRegions(false)
	screens := [2]*ebiten.Image{ebiten.NewImage(2000, 1087), ebiten.NewImage(2000, 1087)}
	editors := [2]*ui.MapEditor{a, b}
	at := time.Unix(1, 0)
	frame := func(name string) {
		t.Helper()
		for i, e := range editors {
			_ = e.PopupLines()
			e.Draw(screens[i])
		}
		x, y := a.ChromeWitness(), b.ChromeWitness()
		if x.Pic == nil || y.Pic == nil {
			t.Fatalf("%s: no chrome was drawn", name)
		}
		if x.Pic.Rect != y.Pic.Rect {
			t.Fatalf("%s: the chrome is %v whole and %v in a region", name, y.Pic.Rect, x.Pic.Rect)
		}
		if !bytes.Equal(x.Pic.Pix, y.Pic.Pix) {
			t.Fatalf("%s: the composed chrome differs from the whole one at %v", name, differAt(x.Pic, y.Pic))
		}
		if !bytes.Equal(x.Blit.Pix, y.Blit.Pix) {
			t.Fatalf("%s: the settled chrome differs from the whole one at %v", name, differAt(x.Blit, y.Blit))
		}
		if !bytes.Equal(x.Text.Pix, y.Text.Pix) {
			t.Fatalf("%s: the smoothed text differs from the whole one at %v", name, differAt(x.Text, y.Text))
		}
		if len(x.Kept) != len(y.Kept) {
			t.Fatalf("%s: %d calls are kept, %d whole", name, len(x.Kept), len(y.Kept))
		}
		for i := range x.Kept {
			if !reflect.DeepEqual(x.Kept[i], y.Kept[i]) {
				t.Fatalf("%s: kept call %d differs from the whole one", name, i)
			}
		}
	}
	both := func(f func(e *ui.MapEditor)) {
		for _, e := range editors {
			f(e)
		}
	}
	frame("first")
	frame("idle")

	view := a.PopupCanvasView()
	mid := view.Min.Add(view.Size().Div(2))
	both(func(e *ui.MapEditor) { e.Pointer(ui.Input{CursorX: mid.X, CursorY: mid.Y, PrimaryDown: true}, at) })
	frame("pan press")
	for i := range 12 {
		both(func(e *ui.MapEditor) {
			e.Pointer(ui.Input{CursorX: mid.X + i%3, CursorY: mid.Y - 9*(i+1), PrimaryDown: true}, at)
		})
		frame("pan")
	}
	both(func(e *ui.MapEditor) { e.Pointer(ui.Input{CursorX: mid.X, CursorY: mid.Y - 90}, at) })
	frame("pan release")
	for i := range 8 {
		both(func(e *ui.MapEditor) {
			e.Pointer(ui.Input{CursorX: mid.X, CursorY: mid.Y, WheelY: float64(1 - 2*(i%2))}, at)
		})
		frame("wheel")
	}
	if got := a.ChromeWitness(); got.Canvas == 0 {
		t.Fatal("no frame drew the graph canvas alone")
	}

	both(func(e *ui.MapEditor) {
		pickGraphAdded(t, e, 12)
		if err := graphField(t, e, "landing", "0"); err != nil {
			t.Fatal(err)
		}
	})
	frame("mission picked")

	for i := range 3 {
		both(func(e *ui.MapEditor) {
			if !e.FocusModField("gold") {
				var ks []string
				for _, f := range e.ObjectFields() {
					ks = append(ks, f.Key)
				}
				t.Fatalf("no gold field in %v", ks)
			}
			_ = e.Key("clear")
			e.TextInput(string(rune('1' + i)))
		})
		frame("typing")
		both(func(e *ui.MapEditor) { _ = e.Key("enter") })
		frame("typed")
	}
	if got := a.ChromeWitness(); got.Part == 0 {
		t.Fatal("no frame was settled in a region")
	}

	canvases := a.ChromeWitness().Canvas
	both(func(e *ui.MapEditor) {
		if !e.FocusModField("gold") {
			t.Fatal("no gold field")
		}
	})
	frame("field focused")
	for i := range 6 {
		both(func(e *ui.MapEditor) {
			e.Pointer(ui.Input{CursorX: mid.X, CursorY: mid.Y, WheelY: float64(1 - 2*(i%2))}, at)
		})
		frame("wheel with a field focused")
	}
	if a.ChromeWitness().Canvas == canvases {
		t.Fatal("no frame drew the graph canvas alone with a field focused")
	}

	open := func(e *ui.MapEditor) {
		if !e.FocusModField(partyLevelField) {
			t.Fatal("no party level field")
		}
		e.FocusModField(partyLevelField)
		n, _, _ := e.FieldFocus()
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: n})
		if !ok {
			t.Fatal("no party level control")
		}
		p := r.Min.Add(r.Size().Div(2))
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, at)
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, at)
	}
	both(open)
	frame("dropdown open")
	both(func(e *ui.MapEditor) {
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlDropdownRow, N: 0})
		if !ok {
			t.Fatal("no dropdown row")
		}
		p := r.Min.Add(r.Size().Div(2))
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, at)
	})
	frame("dropdown hover")
	both(func(e *ui.MapEditor) { _ = e.Key("escape") })
	frame("dropdown closed")
	both(open)
	both(func(e *ui.MapEditor) {
		r, _ := e.FindControl(ui.ControlQuery{Role: ui.ControlDropdownRow, N: 0})
		p := r.Min.Add(r.Size().Div(2))
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, at)
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, at)
	})
	frame("companion chosen")

	rect, ok := a.PopupRect()
	if !ok {
		t.Fatal("no popup")
	}
	grab := image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y+6)
	both(func(e *ui.MapEditor) { e.Pointer(ui.Input{CursorX: grab.X, CursorY: grab.Y, PrimaryDown: true}, at) })
	frame("window grabbed")
	for i := range 4 {
		both(func(e *ui.MapEditor) {
			e.Pointer(ui.Input{CursorX: grab.X - 20*(i+1), CursorY: grab.Y + 12*(i+1), PrimaryDown: true}, at)
		})
		frame("window moved")
	}
	both(func(e *ui.MapEditor) { e.Pointer(ui.Input{CursorX: grab.X - 80, CursorY: grab.Y + 48}, at) })
	frame("window dropped")
	both(func(e *ui.MapEditor) { e.Layout(1920, 1080) })
	frame("resized")
	both(func(e *ui.MapEditor) { e.Layout(2000, 1087) })
	frame("resized back")
	both(func(e *ui.MapEditor) { e.SetWords(words.For("ru")) })
	frame("russian")
	both(func(e *ui.MapEditor) { e.SetWords(words.For("en")) })
	frame("english")
}

func differAt(a, b *image.RGBA) image.Point {
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return image.Pt(x, y)
			}
		}
	}
	return image.Point{}
}

// partyLevelField is a drop-down of a companion landing's party: the landing
// is a party of one, and the guest field no longer takes the choice.
const partyLevelField = "party.0.level"

// pickGraphAdded selects the added mission n (11 or 12) in the graph row of
// mission 10.
func pickGraphAdded(t *testing.T, e *ui.MapEditor, n int) {
	t.Helper()
	texts, rects := e.PopupCanvasBoxes()
	i10 := slices.IndexFunc(texts, func(s string) bool { return strings.Contains(s+" ", " 10 ") && !strings.Contains(s, ",") })
	if i10 < 0 {
		t.Fatal("no mission 10")
	}
	var row []int
	for i, r := range rects {
		if r.Min.Y == rects[i10].Min.Y && r.Min.X > rects[i10].Min.X {
			row = append(row, i)
		}
	}
	slices.SortFunc(row, func(a, b int) int { return rects[a].Min.X - rects[b].Min.X })
	if len(row) < n-10 {
		t.Fatalf("the graph row of mission 10 has %d boxes after it", len(row))
	}
	clickCanvasBox(t, e, row[n-11])
}

// With a drop-down open over or beside the canvas, a pan draws the pixels
// the whole composition draws.
func TestCampaignGraphChromeOverCanvasEqualsWhole(t *testing.T) {
	dir := fileFormMod(t, map[string][]byte{"10.almx": graphExtendedMap(t), "11.almx": graphExtendedMap(t), "12.almx": graphExtendedMap(t)})
	a, _ := graphFormStateIn(t, dir)
	b, _ := graphFormStateIn(t, dir)
	b.SetChromeRegions(false)
	screens := [2]*ebiten.Image{ebiten.NewImage(2000, 1087), ebiten.NewImage(2000, 1087)}
	editors := [2]*ui.MapEditor{a, b}
	at := time.Unix(1, 0)
	frame := func(name string) {
		t.Helper()
		for i, e := range editors {
			_ = e.PopupLines()
			e.Draw(screens[i])
		}
		x, y := a.ChromeWitness(), b.ChromeWitness()
		if x.Pic == nil || y.Pic == nil || !bytes.Equal(x.Pic.Pix, y.Pic.Pix) || !bytes.Equal(x.Blit.Pix, y.Blit.Pix) || !bytes.Equal(x.Text.Pix, y.Text.Pix) {
			t.Fatalf("%s: the region chrome differs from the whole one", name)
		}
	}
	both := func(f func(e *ui.MapEditor)) {
		for _, e := range editors {
			f(e)
		}
	}
	frame("first")
	both(func(e *ui.MapEditor) {
		// Mission 12 is picked; a second click on it is a double click and leaves the graph.
		if !e.FocusModField("landing") {
			t.Fatal("no landing field")
		}
		n, _, _ := e.FieldFocus()
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: n})
		if !ok {
			t.Fatal("no landing control")
		}
		p := r.Min.Add(r.Size().Div(2))
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, at)
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, at)
	})
	frame("dropdown open")
	view := a.PopupCanvasView()
	if view.Empty() {
		t.Fatal("the drop-down opened on a page without the graph")
	}
	mid := view.Min.Add(view.Size().Div(2))
	for i := range 6 {
		both(func(e *ui.MapEditor) {
			e.Pointer(ui.Input{CursorX: mid.X, CursorY: mid.Y, WheelY: float64(1 - 2*(i%2))}, at)
		})
		frame("wheel over the open drop-down")
	}
	if row, ok := a.FindControl(ui.ControlQuery{Role: ui.ControlDropdownRow, N: 0}); ok && row.Intersect(view).Empty() && a.ChromeWitness().Canvas == 0 {
		t.Fatal("a drop-down clear of the canvas kept the canvas from being drawn alone")
	}
}
