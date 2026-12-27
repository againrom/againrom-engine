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

// under returns the first control row that contains p, Disabled or not: a
// screen whose disabled control takes the press and refuses it asks this.
func (l controlLayout) under(p image.Point) (controlRow, bool) {
	for _, r := range l {
		if p.In(r.rect) {
			return r, true
		}
	}
	return controlRow{}, false
}

// clearOf reports whether r touches none of taken.
func clearOf(r image.Rectangle, taken ...image.Rectangle) bool {
	for _, t := range taken {
		if r.Overlaps(t) {
			return false
		}
	}
	return true
}

// clearIn is clearOf for a box that must also stand whole in view.
func clearIn(view, r image.Rectangle, taken ...image.Rectangle) bool {
	return r.In(view) && clearOf(r, taken...)
}

// controlSet is a layout whose rows name controls of a screen's own control
// type: row i has id i and names controls[i]. A screen adds its controls in
// its hit order.
type controlSet[T any] struct {
	rows     controlLayout
	controls []T
}

// add appends control c at rectangle r.
func (s *controlSet[T]) add(c T, r image.Rectangle, disabled bool) {
	s.rows = append(s.rows, controlRow{id: len(s.controls), rect: r, Disabled: disabled})
	s.controls = append(s.controls, c)
}

// hit is the control of the layout's hit at p.
func (s controlSet[T]) hit(p image.Point) (T, bool) {
	if r, ok := s.rows.hit(p); ok {
		return s.controls[r.id], true
	}
	var zero T
	return zero, false
}

// under is the control of the layout's first row containing p, and whether
// that row is Disabled.
func (s controlSet[T]) under(p image.Point) (c T, disabled, ok bool) {
	if r, ok := s.rows.under(p); ok {
		return s.controls[r.id], r.Disabled, true
	}
	return c, false, false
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
	l[3].rect.Max.X += p.rules().barReach
	for i, c := range pageButtonControls {
		l = append(l, controlRow{id: int(c), rect: p.Buttons[i].Rect})
	}
	return append(l, controlRow{id: int(saveRenameControl), rect: p.rename.Rect})
}
