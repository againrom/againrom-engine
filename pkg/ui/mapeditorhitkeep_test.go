package ui

import (
	"image"
	"testing"
	"time"
)

func TestChromeHitKeepAnswersAsBuiltAndEndsWithTheSample(t *testing.T) {
	e := newMapEditorFixture(t)
	e.Layout(640, 480)
	e.showRecords(0)
	e.ChromeImage()
	now := time.Unix(0, 0)
	for _, p := range []image.Point{{5, 5}, {320, 240}, {630, 470}, {100, 300}, {500, 100}} {
		want := e.chromeHitBuilt(p)
		e.Pointer(Input{CursorX: p.X, CursorY: p.Y}, now)
		if e.hitKeep.on || e.hitKeep.held {
			t.Fatalf("the keep outlived the sample at %v", p)
		}
		if got := e.chromeHit(p); got != want {
			t.Fatalf("hit at %v = %v, built %v", p, got, want)
		}
	}
	// A sample with a press keeps nothing.
	e.hitKeep = chromeHitKeep{}
	e.chromePointer(Input{CursorX: 5, CursorY: 5, PrimaryDown: true}, now)
	if e.hitKeep.on || e.hitKeep.held {
		t.Fatal("a pressed sample left a kept hit")
	}
}

type sackRowHost struct {
	*placementLayoutHost
	reads int
}

func (h *sackRowHost) Fields(kind RecordKind, index int) []InspectionField {
	if kind != KindSack {
		return h.placementLayoutHost.Fields(kind, index)
	}
	h.reads++
	item := int64(1)
	if h.dirty {
		item++
	}
	return []InspectionField{{Key: "item1", Value: item}}
}

func TestListRowsAndLayoutFollowEdits(t *testing.T) {
	e := newPlacementLayoutEditor(t, "en")
	h := &sackRowHost{placementLayoutHost: e.doc.Edits.(*placementLayoutHost)}
	h.self, e.doc.Edits = h, h
	e.showRecords(3)
	s := mustListSpec(t, e)
	l := layoutPopup(s, e.font, e.bodyFont())
	n := len(e.recordsOf(3))
	if n == 0 || s.Rows[len(s.Rows)-1].Label != "Choice 1" {
		t.Fatal("missing placed sack")
	}
	for i := range 120 {
		p := l.Rect.Min.Add(image.Pt(40+max(0, i-60), 45))
		e.Pointer(Input{CursorX: p.X, CursorY: p.Y}, time.Unix(0, 0))
		e.chromeHit(p)
		e.gridTipAt(p)
		if i == 0 || i == 119 {
			e.ChromeImage()
		}
		if got := layoutPopup(mustListSpec(t, e), e.font, e.bodyFont()); got.Window != l.Window || h.reads != n {
			t.Fatalf("frame %d rebuilt layout or rows (%d field reads for %d sacks)", i, h.reads, n)
		}
	}
	scrollGridRows(e, l, 1)
	s = mustListSpec(t, e)
	if got := layoutPopup(s, e.font, e.bodyFont()); got.GridTop == l.GridTop || h.reads != n {
		t.Fatalf("scroll to row %d made %d field reads for %d sacks", got.GridTop, h.reads, n)
	}
	if err := e.adoptEdit(h.SetField(KindSack, 0, "item1", 2)); err != nil {
		t.Fatal(err)
	}
	check := func(want string, builds int) {
		t.Helper()
		s := mustListSpec(t, e)
		if got := s.Rows[len(s.Rows)-1].Label; got != want || h.reads != builds*n {
			t.Fatalf("got %q and %d reads, want %q and %d", got, h.reads, want, builds*n)
		}
	}
	check("Choice 2", 2)
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	check("Choice 1", 3)
	if err := e.Key("redo"); err != nil {
		t.Fatal(err)
	}
	check("Choice 2", 4)
}
