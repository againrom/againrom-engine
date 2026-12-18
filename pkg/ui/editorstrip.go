package ui

import (
	"image"
	"strconv"
	"strings"

	"againrom/pkg/render/text"
)

// stripRows is the lines a strip's cells stand high, under the row's label.
const stripRows = 4

// stripCells are the buttons of a strip row in box: the left arrow, the right
// arrow (both empty when every choice fits), then one square cell per shown
// choice from first; first is clamped so the last cell is never an empty gap.
// The second answer is the first choice shown.
func stripCells(box image.Rectangle, n, first, pitch int) ([]image.Rectangle, int) {
	side := box.Dy()
	out := make([]image.Rectangle, 2)
	if side <= 0 || n <= 0 {
		return out, 0
	}
	from, to, show := box.Min.X, box.Max.X, n
	if n*side > box.Dx() {
		arrow := pitch
		out[0] = image.Rect(box.Min.X, box.Min.Y, box.Min.X+arrow, box.Max.Y)
		out[1] = image.Rect(box.Max.X-arrow, box.Min.Y, box.Max.X, box.Max.Y)
		from, to = out[0].Max.X+2, out[1].Min.X-2
		show = max(1, (to-from)/side)
	}
	first = max(0, min(first, n-show))
	for k := range min(show, n) {
		x := from + k*side
		out = append(out, image.Rect(x, box.Min.Y, x+side, box.Max.Y).Intersect(box))
	}
	return out, first
}

// drawStrip paints a strip row's arrows and cells: the arrows as push
// buttons, each cell through drawGridCell, the one painter of picture cells,
// with the choice's label as its caption and the chosen one sunk.
func drawStrip(dst *image.RGBA, body *text.Font, held *buttonPress, over func(image.Rectangle) bool, l popupLayout, rr popupRowRect, row popupRow, ink popupInk) {
	capH := 0
	if body != nil {
		capH = fontHeight(body, 15) + 2
	}
	for k, b := range rr.Buttons {
		if b.Empty() {
			continue
		}
		if k < 2 {
			label, off := "<", rr.First == 0
			if k == 1 {
				label, off = ">", rr.First+len(rr.Buttons)-2 >= len(row.Choices)
			}
			drawPushButton(dst, body, pushButton{Press: held, Rect: b, Label: label, Literal: true, LabelRaise: labelRaise(body), Disabled: off, Hover: over(b)})
			continue
		}
		c := rr.First + k - 2
		cell := popupGridCell{Caption: row.Choices[c].Label, Pressed: c == row.Selected}
		if c < len(row.Pictures) {
			cell.Icon = row.Pictures[c]
		}
		drawGridCell(dst.SubImage(rr.Control.Intersect(l.Rect)).(*image.RGBA), body, held, over(b), b, cell, capH, ink)
	}
}

// stripPress is a press on button k of strip row n of the open window's
// layout: an arrow scrolls the strip, a cell chooses its choice as the
// field's drop-down would.
func (e *MapEditor) stripPress(l popupLayout, n, k int) {
	i, ok := e.obj.rowField[n]
	if !ok {
		return
	}
	var rr popupRowRect
	for _, r := range l.Rows {
		if r.Index == n {
			rr = r
		}
	}
	show := max(1, len(rr.Buttons)-2)
	if e.modStripTop == nil {
		e.modStripTop = map[string]int{}
	}
	key := e.obj.fields[i].Key
	switch {
	case k == 0:
		e.modStripTop[key] = max(0, rr.First-(show-1))
	case k == 1:
		e.modStripTop[key] = rr.First + show - 1
	default:
		c := rr.First + k - 2
		if c < 0 || c >= len(e.obj.fields[i].Choices) {
			return
		}
		o := &e.obj
		o.open, o.search = i, ""
		o.choices, o.choice = e.openChoiceList(o.fields[i], o.buf[i], func(n int) int { return e.choiceWindow(i, n) })
		e.chooseObjectChoice(c)
	}
}

// stripRow makes row, the choice row of field f, a strip of f's pictures with
// the choice the value text names chosen; a strip not yet scrolled opens on
// the chosen cell.
func (e *MapEditor) stripRow(row popupRow, f InspectionField, value string) popupRow {
	row.Kind, row.Selected = popupStrip, -1
	for k, c := range f.Choices {
		row.Pictures = append(row.Pictures, f.Icons[c.Value])
		if strconv.FormatInt(c.Value, 10) == strings.TrimSpace(value) {
			row.Selected = k
		}
	}
	if top, ok := e.modStripTop[f.Key]; ok {
		row.First = top
	} else {
		row.First = max(0, row.Selected-1)
	}
	return row
}
