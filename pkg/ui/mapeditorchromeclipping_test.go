package ui

import (
	"image"
	"strings"
	"testing"
	"time"
)

func TestMapTabUsesNaturalWidthWhenBothFit(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			e, _, _ := menuEditor(t, lang)
			e.font = e.face(wordsFont(lang))
			e.doc.Name = strings.Repeat("A", 106)
			e.openMaps = []*openMap{{doc: e.doc}, {doc: &InspectionDocument{Name: "Gate"}}}
			run := e.mapTabsRect().Inset(mapTabPad)
			long := e.font.Advance(e.doc.Name) + 2*popupPad + run.Dy()
			total := long + e.font.Advance("Gate") + 2*popupPad + run.Dy()
			if long <= run.Dx()/2 || total > run.Dx() {
				t.Fatalf("fixture needs %d + %d px in %d px", long, total-long, run.Dx())
			}
			_, tabs := e.mapTabStrip()
			if len(tabs.rects) != 2 || !tabs.page[0].Empty() || tabs.captions[0] != e.doc.Name || tabs.captions[1] != "Gate" {
				t.Fatalf("two natural-width tabs need %d of %d px, got %q and paging %v", total, run.Dx(), tabs.captions, tabs.page)
			}
		})
	}
}

// A caption is cut by height when it wraps to more lines than the height of
// what holds it allows, not by anything about the tip: a drop-down row holds
// as many lines as the room under its entry leaves, and a legend row as many
// as the map area above the status strip leaves. Both captions below are grown
// a few words at a time until the layout cuts them, so each carries the least
// text that is cut — the editor clips a caption by measuring it once per
// character dropped, so a long caption costs the square of its length.
func TestSearchResultClippedByHeightShowsFullTip(t *testing.T) {
	e, _, _ := menuEditor(t, "en")
	f := wordsFont("en")
	e.SetBodyFont(f)
	_ = e.Key("search")
	e.TextInput("Whitewall")
	entry, ok := e.openMenuEntry()
	if !ok {
		t.Fatal("no search menu")
	}
	var item PickerRow
	var r image.Rectangle
	label := ""
	for reps := 64; ; reps += 64 {
		label = strings.Repeat("Whitewall ", reps) + "by the bridge"
		e.doc.Records = []InspectionRecord{{Kind: KindStructure, Label: label}}
		// The tree keeps the member rows it built until the document they
		// were built from changes or the record count does, and the search
		// list is drawn from those rows: the document is the same object and
		// holds as many records, so the kept rows are let go here, and the
		// row's own text below states that the list shows this label.
		e.tree.builtDoc = nil
		d := e.menuDropdown(entry, true)
		if !d.Open || d.List.Len() != 1 {
			t.Fatal("expected one open search result")
		}
		l := d.listBox(f)
		item = d.List.Rows()[0]
		if !strings.HasSuffix(item.Text, label) {
			t.Fatalf("the search row holds %d bytes, not this label of %d", len(item.Text), len(label))
		}
		r = l.rowTextBox(l.Row(0), item)
		if l.wrapPitch == 0 {
			t.Fatal("the search list does not wrap its rows")
		}
		if len(editorTextLines(f, item.Text, r.Dx()))*f.Height()+listTextY > r.Dy() {
			break
		}
		if reps > 1<<13 {
			t.Fatal("search result fits without height clipping")
		}
	}
	requireFullEditorValueTip(t, e, center(r), item.Text)
}

func TestLegendCaptionClippedByHeightShowsFullTip(t *testing.T) {
	e, _, _ := menuEditor(t, "en")
	f := wordsFont("en")
	e.SetBodyFont(f)
	_ = e.Key("playertint")
	var label string
	var rr popupRowRect
	for reps := 64; ; reps += 64 {
		label = strings.Repeat("Player of the valley ", reps) + "at the ford"
		e.doc.Records = []InspectionRecord{{Kind: KindPlayer, Label: label}}
		s, ok := e.legendSpec()
		if !ok {
			t.Fatal("no player legend")
		}
		l := layoutPopup(s, e.font, f)
		if len(l.Rows) != 1 || !l.Rect.In(e.mapArea()) {
			t.Fatalf("legend row is not inside the map, legend %v", l.Rect)
		}
		rr = l.Rows[0]
		if len(rr.LabelLines) > 0 && len(strings.Join(rr.LabelLines, "")) < len(label) {
			break
		}
		if reps > 1<<13 {
			t.Fatal("legend caption fits without height clipping")
		}
	}
	requireFullEditorValueTip(t, e, center(rr.Label), label)
}

func requireFullEditorValueTip(t *testing.T, e *MapEditor, at image.Point, full string) {
	t.Helper()
	e.ChromeImage()
	in := Input{CursorX: at.X, CursorY: at.Y}
	now := time.Unix(1, 0)
	e.Pointer(in, now)
	if e.TipShown() != "" {
		t.Fatal("value tip appeared before the hover delay")
	}
	now = now.Add(editorTipDelay * time.Millisecond)
	e.Pointer(in, now)
	tip, ok := e.shownTip()
	if !ok || tip.Text != full || tip.Rows <= 0 || !tip.Rect.In(image.Rectangle{Max: e.window}) {
		t.Fatalf("hover shows %d of %d bytes in %v, rows %d", len(tip.Text), len(full), tip.Rect, tip.Rows)
	}
	in.WheelY = -float64(len(tip.Lines))
	e.Pointer(in, now)
	tip, ok = e.shownTip()
	if !ok || tip.Top+tip.Rows != len(tip.Lines) {
		t.Fatal("scrolling the tip did not reach the last line")
	}
}
