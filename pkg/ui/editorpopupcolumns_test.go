package ui

import (
	"image"
	"testing"
)

func TestPopupGridInColumnStandsUnderLeftRows(t *testing.T) {
	f := panelFont()
	s := popupSpec{Title: "Items", At: image.Pt(20, 40), Width: 800, Bounds: image.Rect(0, 0, 1600, 1200), Columns: 2,
		Grid: &popupGrid{Side: 30, Cells: []popupGridCell{{Label: "a"}, {Label: "b"}, {Label: "c"}, {Label: "d"}}}}
	for range 2 {
		s.Rows = append(s.Rows, popupRow{Kind: popupText, Label: "base", Value: "iron"})
	}
	for range 6 {
		s.Rows = append(s.Rows, popupRow{Kind: popupEdit, Label: "field", Value: "value", Column: 1})
	}
	columns := func(l popupLayout) (left, right image.Rectangle, leftBottom, rightBottom int, ok bool) {
		leftSet, rightSet := false, false
		for _, rr := range l.Rows {
			if s.Rows[rr.Index].Column == 0 {
				if !leftSet {
					left, leftSet = rr.Rect, true
				} else {
					left = left.Union(rr.Rect)
				}
				leftBottom = max(leftBottom, rr.Rect.Max.Y)
				ok = true
			} else {
				if !rightSet {
					right, rightSet = rr.Rect, true
				} else {
					right = right.Union(rr.Rect)
				}
				rightBottom = max(rightBottom, rr.Rect.Max.Y)
			}
		}
		return left, right, leftBottom, rightBottom, leftSet && rightSet
	}
	old := layoutPopup(s, f, f)
	oldLeft, _, _, oldRightBottom, ok := columns(old)
	if !ok || old.Grid.Min.Y != oldRightBottom {
		t.Fatalf("without the flag the grid stands at %v, not under all rows %d: %+v", old.Grid, oldRightBottom, oldLeft)
	}
	s.GridInColumn = true
	l := layoutPopup(s, f, f)
	left, _, leftBottom, rightBottom, ok := columns(l)
	if !ok || !s.GridInColumn {
		t.Fatal("the layout lacks a column of rows")
	}
	if l.Grid.Min.Y != leftBottom || l.Grid.Min.Y >= rightBottom {
		t.Fatalf("the grid starts at %d, want under the left rows %d and above the right bottom %d", l.Grid.Min.Y, leftBottom, rightBottom)
	}
	if l.Grid.Min.X < left.Min.X || l.Grid.Max.X > left.Max.X {
		t.Fatalf("the grid spans %v, outside the left column %v", l.Grid, left)
	}
}

func TestPopupColumnsTabsAndRowsUseOneLayout(t *testing.T) {
	s := popupSpec{Width: 1200, Bounds: image.Rect(0, 0, 1280, 800), Columns: 3, MaxRows: 18, Tabs: []string{"Identity", "Equipment", "Bag", "Stats"}, Buttons: []string{"Apply", "Cancel"}}
	for c := 0; c < 3; c++ {
		for i := 0; i < 16-c; i++ {
			s.Rows = append(s.Rows, popupRow{Kind: popupChoice, Column: c, Label: "label", Value: "item"})
		}
	}
	l := layoutPopup(s, nil, nil)
	if popupRowCount(specWindow(s)) != 16 || len(l.Rows) != 45 || len(l.Tabs) != 4 || !l.Rect.In(s.Bounds) {
		t.Fatal("column layout", l.Rect, len(l.Rows))
	}
	for i, rr := range l.Rows {
		if !rr.Rect.In(l.Rect) || rr.Control.Empty() {
			t.Fatal("row outside popup", rr)
		}
		p := rr.Control.Min.Add(rr.Control.Size().Div(2))
		part, row := l.hit(p)
		if part != popupRowControl || row != rr.Index {
			t.Fatal("row hit differs from draw", part, row, rr.Index)
		}
		for _, other := range l.Rows[:i] {
			if rr.Rect.Overlaps(other.Rect) {
				t.Fatal("columns overlap", rr, other)
			}
		}
	}
	for i, tab := range l.Tabs {
		p := tab.Min.Add(tab.Size().Div(2))
		part, row := l.hit(p)
		if part != popupTab || row != i {
			t.Fatal("tab hit differs from draw", i, part, row)
		}
	}
	s.Top, s.MaxRows = 8, 5
	l = layoutPopup(s, nil, nil)
	if len(l.Rows) != 15 || l.RowBar.Empty() {
		t.Fatal("column scrolling does not share the visible rows")
	}
}

func TestPickerSearchSkipsUnavailableChoicesAndKeepsTheFullLabel(t *testing.T) {
	p := NewPicker([]PickerRow{{Text: "Empty NPC", Choosable: false}, {Text: "0x101: Long Sword", Choosable: true}, {Text: "Броня", Choosable: true}}).SetWindow(1)
	if p.Find("empty", nil) || !p.Find("sWoRd", nil) || p.Selection() != 1 || !p.Find("БРОНЯ", nil) || p.Selection() != 2 {
		t.Fatal("choice search", p.Selection())
	}
	if p.Rows()[1].Text != "0x101: Long Sword" {
		t.Fatal("search changed item labels")
	}
	p.MoveChoice(-1)
	p.MoveChoice(-1)
	if p.Selection() != 1 {
		t.Fatal("keyboard selected an unavailable choice")
	}
}
