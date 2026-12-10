package ui

import "image"

// listFrames are the boxes around the runs of list rows a layout shows: the
// rows of one list stand in one column, one under the next.
func listFrames(rows []popupRow, l popupLayout) []image.Rectangle {
	var out []image.Rectangle
	for _, rr := range l.Rows {
		if rr.Index >= len(rows) || !rows[rr.Index].List {
			continue
		}
		r := rr.Rect
		if rows[rr.Index].GapAfter {
			r.Max.Y -= noteGap(l.Pitch)
		}
		if n := len(out) - 1; n >= 0 && out[n].Min.X == r.Min.X && out[n].Max.Y >= r.Min.Y-1 {
			out[n].Max.Y = max(out[n].Max.Y, r.Max.Y)
			continue
		}
		out = append(out, r)
	}
	return out
}

// popupRowGroup is the kind of block a row belongs to, for the gaps between
// blocks: a heading (0), a line of text (1), a row of a list (2) or a field
// or button row (3).
func popupRowGroup(r popupRow) int {
	switch {
	case r.Kind == popupHeading:
		return 0
	case r.List:
		return 2
	case r.Kind == popupText && r.Value == "" && len(r.Buttons) == 0 && r.Portrait == nil && r.Hold == holdNone:
		return 1
	}
	return 3
}

// buttonOnly is a row that is its buttons alone: no label, value or control.
// Two of them one under the other stand a gap apart.
func buttonOnly(r popupRow) bool {
	return r.Kind == popupText && r.Label == "" && r.Value == "" && len(r.Buttons) > 0 && !r.List && !r.placed()
}

// spaceStackedButtons gives each button-only row that stands directly over
// another one the gap under it, on a page whose other rows keep their own
// spacing.
func spaceStackedButtons(rows []popupRow) {
	for i := 0; i+1 < len(rows); i++ {
		if buttonOnly(rows[i]) && buttonOnly(rows[i+1]) && rows[i].Column == rows[i+1].Column {
			rows[i].GapAfter = true
		}
	}
}

// spaceRows marks the rows that end a block of one kind with a gap under
// them: before a heading, and where the next row is of another kind. A
// heading stays with the rows under it. Each column is spaced on its own.
func spaceRows(rows []popupRow) {
	last := map[int]int{}
	for i := range rows {
		if rows[i].placed() {
			continue
		}
		rows[i].GapAfter = false
		if prev, ok := last[rows[i].Column]; ok {
			a, b := popupRowGroup(rows[prev]), popupRowGroup(rows[i])
			if a != 0 && (b == 0 || a != b || buttonOnly(rows[prev]) && buttonOnly(rows[i])) {
				rows[prev].GapAfter = true
			}
		}
		last[rows[i].Column] = i
	}
}
