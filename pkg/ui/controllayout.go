package ui

import "image"

// controlLayout is a screen's control geometry: its controls and their
// rectangles, as rows. The draw reads a control's rectangle from it and the
// hit test asks it which rectangle holds a point, so a control has one
// rectangle for both.
type controlLayout []controlRow

// controlRow is one control: its identity on its screen, its rectangle in
// that screen's frame, and Disabled when the page sets it unable to act: the
// draw shows it disabled and it holds no point.
type controlRow struct {
	id       int
	rect     image.Rectangle
	Disabled bool
}

// row is control id's row, the zero row when the layout has no such row.
func (l controlLayout) row(id int) controlRow {
	for _, r := range l {
		if r.id == id {
			return r
		}
	}
	return controlRow{}
}

// rect is control id's rectangle, empty when the layout has no such row.
func (l controlLayout) rect(id int) image.Rectangle { return l.row(id).rect }

// disabled reports whether the page set control id Disabled.
func (l controlLayout) disabled(id int) bool { return l.row(id).Disabled }

// hit returns the first control row that is not Disabled and contains p.
func (l controlLayout) hit(p image.Point) (controlRow, bool) {
	for _, r := range l {
		if !r.Disabled && p.In(r.rect) {
			return r, true
		}
	}
	return controlRow{}, false
}

// holds reports whether p is inside control id and the control can act.
func (l controlLayout) holds(id int, p image.Point) bool {
	r := l.row(id)
	return !r.Disabled && p.In(r.rect)
}

// The controls of a SavePage's layout: the three push buttons by their
// latch ids, then the name box.
const pageNameControl = loadCancelButton + 1

// layout is the page's control geometry, read from its button and name box
// rectangles.
func (p SavePage) layout() controlLayout {
	l := make(controlLayout, 0, len(p.Buttons)+1)
	for i, b := range p.Buttons {
		l = append(l, controlRow{id: i, rect: b.Rect})
	}
	return append(l, controlRow{id: pageNameControl, rect: p.NameBox})
}

func (p SavePage) saveLayout() controlLayout {
	l := controlLayout{
		{id: int(saveDirectoryControl), rect: p.DirectoryBox},
		{id: int(saveOpenControl), rect: p.Navigation[0].Rect},
		{id: int(saveUpControl), rect: p.Navigation[1].Rect},
		{id: int(saveListControl), rect: p.List},
		{id: int(saveNameControl), rect: p.NameBox},
	}
	if p.directories {
		l[3].rect.Max.X += 24
	}
	for i, c := range pageButtonControls {
		l = append(l, controlRow{id: int(c), rect: p.Buttons[i].Rect})
	}
	return append(l, controlRow{id: int(saveRenameControl), rect: p.rename.Rect})
}
