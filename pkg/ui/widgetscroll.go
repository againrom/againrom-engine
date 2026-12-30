package ui

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"againrom/pkg/render/backdrop"
	"againrom/pkg/render/text"
)

// scrlbars.256 frames the shared bar and slider painter selects (MENU-117).
// Every frame is 24x24 (MENU-129).
const (
	barTopFrame          = 18
	barTopHotFrame       = 21
	barTrackFrame        = 19
	barBottomFrame       = 20
	barBottomHotFrame    = 23
	barThumbFrame        = 22
	sliderLeftFrame      = 0
	sliderLeftHotFrame   = 3
	sliderTrackFrame     = 7
	sliderRightFrame     = 8
	sliderRightHotFrame  = 11
	sliderKnobFrame      = 10
	scrollArtFrames      = 24
	widgetShadowLevel    = 4
	widgetDisabledLevel  = 3
	widgetSpriteSize     = 24
	listPitchExtra       = 4
	listBottomExtra      = 2
	listFallbackPitch    = 19
	listTextX, listTextY = 3, 2
)

var widgetShadowOffset = image.Pt(4, 4)

// scrollArt reports whether frames hold every scrlbars.256 frame a painter
// selects.
func scrollArt(frames []*image.RGBA) bool {
	if len(frames) < scrollArtFrames {
		return false
	}
	for _, i := range []int{barTopFrame, barTopHotFrame, barTrackFrame, barBottomFrame, barBottomHotFrame, barThumbFrame,
		sliderLeftFrame, sliderLeftHotFrame, sliderTrackFrame, sliderRightFrame, sliderRightHotFrame, sliderKnobFrame} {
		if frames[i] == nil || frames[i].Bounds().Empty() {
			return false
		}
	}
	return true
}

// drawWidgetSprite is one part request: the sprite's shadow at (+4,+4),
// remapping the destination under its mask at level 4, then its body.
func drawWidgetSprite(dst, pic *image.RGBA, at image.Point, clip image.Rectangle) {
	if dst == nil || pic == nil {
		return
	}
	if l, err := backdrop.NewLevel(backdrop.RGB565, backdrop.Full, widgetShadowLevel); err == nil {
		remapDialogueMask(dst, pic, at.Add(widgetShadowOffset), clip, l, nil)
	}
	drawPicture(dst, pic, at, clip, pictureOver)
}

// darkenLevel darkens what dst already holds in r at level.
func darkenLevel(dst *image.RGBA, r image.Rectangle, level uint8) {
	if l, err := backdrop.NewLevel(backdrop.RGB565, backdrop.Full, level); err == nil {
		l.Apply(dst, r, dst.Bounds(), 1)
	}
}

// listSelectionLevel darkens a framed list's selected row (SESS-296).
const listSelectionLevel = 10

// remapDisabled is the level-3 remap a disabled widget requests over r
// after painting.
func remapDisabled(dst *image.RGBA, r image.Rectangle) {
	remapDisabledOwned(dst, r, nil)
}

// remapDisabledOwned is remapDisabled over only the pixels owned reports in
// r; a nil owned takes every pixel of r.
func remapDisabledOwned(dst *image.RGBA, r image.Rectangle, owned func(x, y int) bool) {
	l, err := backdrop.New(backdrop.RGB565, backdrop.Full)
	if err != nil {
		return
	}
	if owned == nil {
		l.Apply(dst, r, dst.Bounds(), 1)
		return
	}
	r = r.Intersect(dst.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if owned(x, y) {
				l.Apply(dst, image.Rect(x, y, x+1, y+1), dst.Bounds(), 1)
			}
		}
	}
}

// vScrollBar is the shared vertical bar (MENU-117, MENU-119): its rectangle,
// position and range count, the endcap states the pointer writes, and the
// enabled flag. The thumb is one fixed frame, not a visible fraction.
type vScrollBar struct {
	Rect              image.Rectangle
	Pos, Count        int
	TopHot, BottomHot bool
	Disabled          bool
}

// lineBar is the bar in r over a text or list of total lines of which visible
// show at once: its position is the first shown line, kept inside the range,
// and a bar with nothing hidden is disabled.
func lineBar(r image.Rectangle, top, total, visible int) vScrollBar {
	last := max(total-visible, 0)
	return vScrollBar{Rect: r, Pos: max(0, min(top, last)), Count: last + 1, Disabled: last == 0}
}

// travel is the thumb's offset q from the painter's rule.
func (b vScrollBar) travel() int {
	if b.Count < 2 {
		return 0
	}
	w, h := b.Rect.Dx(), b.Rect.Dy()
	return b.Pos * (h - 3*w + 8) / (b.Count - 1)
}

// Thumb is the thumb body's rectangle.
func (b vScrollBar) Thumb() image.Rectangle {
	y := b.Rect.Min.Y + b.Rect.Dx() + b.travel() - 4
	return image.Rect(b.Rect.Min.X, y, b.Rect.Min.X+widgetSpriteSize, y+widgetSpriteSize)
}

// top and bottom are the endcap regions the press handler tests.
func (b vScrollBar) top() image.Rectangle {
	return image.Rect(b.Rect.Min.X, b.Rect.Min.Y, b.Rect.Max.X, b.Rect.Min.Y+b.Rect.Dx())
}

func (b vScrollBar) bottom() image.Rectangle {
	return image.Rect(b.Rect.Min.X, b.Rect.Max.Y-(b.Rect.Dx()-4), b.Rect.Max.X, b.Rect.Max.Y)
}

// The parts of a bar: its endcaps, its body and the reach a drag keeps.
const (
	barTopPart = iota
	barBottomPart
	barBodyPart
	barReachPart
)

func (b vScrollBar) parts() controlLayout {
	return controlLayout{
		{id: barTopPart, rect: b.top()},
		{id: barBottomPart, rect: b.bottom()},
		{id: barBodyPart, rect: b.Rect},
		{id: barReachPart, rect: b.Rect.Inset(-b.Rect.Dx())},
	}
}

// withPointer sets the endcap states from pointer membership, as the bar's
// move handler does.
func (b vScrollBar) withPointer(p image.Point, ok bool) vScrollBar {
	b.TopHot = pointerIn(p, ok, b.top())
	b.BottomHot = pointerIn(p, ok, b.bottom())
	return b
}

// drawVScrollBar paints top cap, track tiles, bottom cap and thumb, each a
// shadowed sprite part, then remaps a disabled bar. Without art it paints a
// plain fallback of the same geometry.
func drawVScrollBar(dst *image.RGBA, frames []*image.RGBA, b vScrollBar) {
	recordWidget(widgetVScrollBar, b.Rect, b)
	r := b.Rect
	if r.Empty() {
		return
	}
	if !scrollArt(frames) {
		draw.Draw(dst, r, &image.Uniform{C: helpBarTrackInk}, image.Point{}, draw.Src)
		draw.Draw(dst, b.Thumb().Intersect(r), &image.Uniform{C: helpBarKnobInk}, image.Point{}, draw.Src)
	} else {
		w := r.Dx()
		top, bottom := frames[barTopFrame], frames[barBottomFrame]
		if b.TopHot {
			top = frames[barTopHotFrame]
		}
		if b.BottomHot {
			bottom = frames[barBottomHotFrame]
		}
		clip := dst.Bounds()
		drawWidgetSprite(dst, top, r.Min, clip)
		track := image.Rect(r.Min.X, r.Min.Y+w, r.Max.X, r.Max.Y-w)
		tiles := image.Rect(r.Min.X, track.Min.Y, r.Max.X+widgetShadowOffset.X, track.Max.Y)
		for y := track.Min.Y; y < track.Max.Y; y += widgetSpriteSize {
			drawWidgetSprite(dst, frames[barTrackFrame], image.Pt(r.Min.X, y), tiles)
		}
		drawWidgetSprite(dst, bottom, image.Pt(r.Min.X, r.Max.Y-w), clip)
		drawWidgetSprite(dst, frames[barThumbFrame], b.Thumb().Min, clip)
	}
	if b.Disabled {
		remapDisabled(dst, r)
	}
}

// barRequest is what a bar asks its owner (MENU-119): a line or page step,
// a dragged position, or nothing.
type barRequest uint8

const (
	barNone barRequest = iota
	barLineUp
	barLineDown
	barPageUp
	barPageDown
	barSetPos
)

// press is the bar's down handler: which request a press at p makes, and
// whether it grabbed the thumb.
func (b vScrollBar) press(p image.Point) (barRequest, bool) {
	parts := b.parts()
	if b.Disabled || !parts.holds(barBodyPart, p) {
		return barNone, false
	}
	switch thumb := b.Thumb(); {
	case parts.holds(barTopPart, p):
		return barLineUp, false
	case parts.holds(barBottomPart, p):
		return barLineDown, false
	case p.Y < thumb.Min.Y:
		return barPageUp, false
	case p.Y >= thumb.Max.Y:
		return barPageDown, false
	}
	return barNone, true
}

// dragPos maps a dragged pointer row to a position, the drag arm's rule.
func (b vScrollBar) dragPos(y int) int {
	w, h := b.Rect.Dx(), b.Rect.Dy()
	span := h - 3*(w-4)
	if b.Count < 2 || span <= 0 {
		return 0
	}
	return min(max((b.Count-1)*(y-b.Rect.Min.Y-24)/span, 0), b.Count-1)
}

// scrollBarInput is one bar's held gesture: a held line or page part
// repeats on the character page's held-button timing, and a grabbed thumb
// follows the pointer until release. A held page part becomes that drag once
// the thumb reaches the pointer. A pointer over a bar's width outside ends
// the drag; back on the bar with the button down it presses again
// (MENU-304, R2-ENGINE-5962).
type scrollBarInput struct {
	held   barRequest
	drag   bool
	away   bool
	repeat chargenRepeat
	// latch is the first page step's direction. The other one does nothing
	// until a release over the bar or of the thumb.
	latch barRequest
}

// latched is req, or nothing for a page step against the latch.
func (s *scrollBarInput) latched(req barRequest) barRequest {
	if req != barPageUp && req != barPageDown {
		return req
	}
	if s.latch == barNone {
		s.latch = req
	}
	if s.latch != req {
		return barNone
	}
	return req
}

// drop ends the gesture and keeps the latch.
func (s *scrollBarInput) drop() { *s = scrollBarInput{latch: s.latch} }

// step runs one tick of the bar's input and returns the request it makes.
func (s *scrollBarInput) step(b vScrollBar, p image.Point, ok bool, in appInput) (barRequest, int) {
	if in.Unfocused {
		s.reset()
		return barNone, 0
	}
	down := in.Viewer.PrimaryDown && !in.PrimaryReleased
	if in.PrimaryPressed || s.away && down && ok && b.parts().holds(barBodyPart, p) {
		s.drop()
		if !ok {
			return barNone, 0
		}
		req, grab := b.press(p)
		s.held, s.drag = req, grab
		s.repeat.tick(in)
		return s.latched(req), 0
	}
	if !down && (s.active() || in.PrimaryReleased) && (s.drag || ok && b.parts().holds(barBodyPart, p)) {
		s.latch = barNone
	}
	if !s.active() {
		return barNone, 0
	}
	if !down {
		s.drop()
		return barNone, 0
	}
	if s.held != barNone {
		if !s.repeat.tick(in) || !ok {
			return barNone, 0
		}
		req, grab := b.press(p)
		if req == s.held && !grab {
			return s.latched(req), 0
		}
		if !grab || s.held != barPageUp && s.held != barPageDown {
			return barNone, 0
		}
		s.held, s.drag = barNone, true
	}
	if !s.drag || !ok {
		return barNone, 0
	}
	if !b.parts().holds(barReachPart, p) {
		s.drag, s.away = false, true
	}
	return barSetPos, b.dragPos(p.Y)
}

// dragPosFrom maps a dragged pointer row to a position when the thumb was
// grabbed grab rows below its top; it reports false for a bar without travel.
func (b vScrollBar) dragPosFrom(y, grab int) (int, bool) {
	span := b.Rect.Dy() - 3*b.Rect.Dx() + 8
	if span <= 0 {
		return 0, false
	}
	y -= grab + b.Rect.Min.Y + b.Rect.Dx() - 4
	return min(max((y*(b.Count-1)+span/2)/span, 0), b.Count-1), true
}

// drive runs one tick of the bar's input over owner o: the step reads the
// owner's bar, and the request it makes is applied to the owner, which
// updates its position. It returns the request.
func (s *scrollBarInput) drive(o *scrollOwner, p image.Point, ok bool, in appInput) barRequest {
	req, pos := s.step(o.Bar, p, ok, in)
	if req == barNone {
		return req
	}
	if req == barSetPos && o.Grabbed && o.Grab >= 0 && o.Grab < widgetSpriteSize {
		if at, found := o.Bar.dragPosFrom(p.Y, o.Grab); found {
			pos = at
		}
	}
	if o.Before != nil {
		o.Before()
	}
	o.apply(req, pos)
	return req
}

// active reports whether the bar owns the held button.
func (s scrollBarInput) active() bool { return s.held != barNone || s.drag || s.away }

// holdText is the button held on the text r beside the bar: at each repeat a
// line down below r's middle, else a line up (MENU-545, R2-ENGINE-6410). on
// reports the pointer over r.
func (s *scrollBarInput) holdText(r image.Rectangle, p image.Point, ok bool, in appInput) (up, down, on bool) {
	on = ok && controlLayout{{rect: r}}.holds(0, p)
	if in.Unfocused || s.active() || !s.repeat.tick(in) || !on {
		return false, false, on
	}
	down = p.Y > (r.Min.Y+r.Max.Y)/2
	return !down, down, on
}

// reset drops the held gesture.
func (s *scrollBarInput) reset() { *s = scrollBarInput{} }

// listBox is the shared list's geometry (MENU-120, MENU-121): rows of font
// height plus 4, the bottom rounded to whole rows plus 2, and the bar 24
// wide at the list's right edge.
type listBox struct {
	Rect  image.Rectangle
	Pitch int
	Rows  int
	// Ruled draws a rule under every row whose rule lies inside the list,
	// empty rows included.
	Ruled bool
	// Dark fills the selected row opaque and dark, with no outline.
	Dark bool
	// Framed draws each row as its own edit-field bevel one pixel shorter
	// than the pitch, in place of the well around the list; BarGap is the
	// space between the rows and the bar.
	Framed bool
	BarGap int
	// HeadingFace draws the rows marked Heading; nil draws them as any row.
	HeadingFace *text.Font
	// Columns, when set, are the shares of the row width its columns take,
	// left to right (the window layout gives each column's width in pixels):
	// a row's text holds one cell per column, parted by a tab, each cell
	// fitted to its column with the cut mark, and a rule parts the columns.
	Columns   []int
	wrapPitch int
	// NoSelect draws every row unselected and binds the bar to the top row
	// rather than the selection (a scrolling log such as chat).
	NoSelect bool
	// Unlit is a list without the focus: the bar marks its selected row, whose
	// text is not gold (SESS-296, R2-ENGINE-6408).
	Unlit bool
	// Shade, when nonzero, darkens the selected row's ground at this level
	// with no fill or outline; an unlit list then draws its text as the other
	// rows (R2-ENGINE-6408).
	Shade uint8
	// BarRect, when set, is the scroll bar's rectangle, else the list's edge.
	BarRect image.Rectangle
	noBar   bool
	// ColumnsFromRow places columns after the first from the full row and
	// fits the last one to the row's edge; otherwise they follow the text.
	ColumnsFromRow bool
	// Look, when set, is the list's own row look in place of the shared
	// one: no well and no bar, each row centred.
	Look *listLook
}

// listLook is a list's own row look: the rows' ink, the selected row's ink,
// the ink of the row under the pointer and the level that darkens the ground
// of the selected row.
type listLook struct {
	Row, Selected, Hover color.RGBA
	Level                uint8
}

// listColumnGap is the room between a column's text and the next column.
const listColumnGap = 8

// columnStops are the left edges, from the text's left, of the columns that
// take shares of width, then width itself.
func columnStops(shares []int, width int) []int {
	total := 0
	for _, s := range shares {
		total += max(0, s)
	}
	stops := make([]int, len(shares)+1)
	at := 0
	for i, s := range shares {
		if total > 0 {
			stops[i] = at * width / total
		}
		at += max(0, s)
	}
	stops[len(shares)] = width
	return stops
}

// newListBox places a list of rows rows at the argument rectangle's top
// left, as wide as it, for font f.
func newListBox(r image.Rectangle, rows int, f *text.Font) listBox {
	return listAtPitch(r, rows, listRowPitch(f))
}

// framed is the menu list class's look (SESS-296, MENU-121): each row its own
// bevel, three pixels short of the list's right edge, where the bar stands.
func (l listBox) framed() listBox {
	l.Rect.Max.X -= 3
	l.Framed, l.BarGap = true, 3
	return l
}

func listRowPitch(f *text.Font) int {
	if f != nil && f.Height() > 0 {
		return f.Height() + listPitchExtra
	}
	return listFallbackPitch
}

func listAtPitch(r image.Rectangle, rows, pitch int) listBox {
	rect := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+rows*pitch+listBottomExtra)
	return listBox{Rect: rect, Pitch: pitch, Rows: rows}
}

// holds reports whether p is inside the list, below its last row too.
func (l listBox) holds(p image.Point) bool { return controlLayout{{rect: l.Rect}}.holds(0, p) }

// Row is visible row i's rectangle.
func (l listBox) Row(i int) image.Rectangle {
	y := l.Rect.Min.Y + i*l.Pitch
	return image.Rect(l.Rect.Min.X, y, l.Rect.Max.X, y+l.Pitch)
}

// listMarkInset and listMarkText place a free picture from the row's left edge
// and the text from the picture's left (R2-ENGINE-5859, R2-ENGINE-5862).
const (
	listMarkInset = 4
	listMarkText  = 30
	listMarkRise  = 2
)

func listIconSide(pitch int) int { return max(1, pitch-2) }

func listRowLead(row PickerRow, pitch, inset int) int {
	lead := max(0, row.Indent) * listIndentStep
	if row.Fold != FoldNone {
		lead += listIndentStep
	}
	if row.IconFree {
		lead += listMarkInset + listMarkText - inset
	} else if row.Icon != nil || row.IconCell {
		lead += listIconSide(pitch) + inset
	}
	return lead
}

// Bar is the attached bar's rectangle.
func (l listBox) Bar() image.Rectangle {
	if l.Look != nil || l.noBar {
		return image.Rectangle{}
	}
	if !l.BarRect.Empty() {
		return l.BarRect
	}
	x := l.Rect.Max.X + l.BarGap
	return image.Rect(x, l.Rect.Min.Y, x+widgetSpriteSize, l.Rect.Max.Y)
}

// RowAt is the visible row under p.
func (l listBox) RowAt(p image.Point) (int, bool) {
	row, _, ok := l.CellAt(p)
	return row, ok
}

func (l listBox) visibleEntryAt(m *Picker, p image.Point) (int, bool) {
	row, ok := l.RowAt(p)
	if !ok || m == nil {
		return 0, false
	}
	top, count := m.Visible()
	return top + row, row < count
}

// EntryAt is the entry of list m a press at p chooses: the one of the row
// under p, below the last entry the last one (MENU-144, R2-ENGINE-5961).
func (l listBox) EntryAt(m *Picker, p image.Point) (int, bool) {
	row, ok := l.RowAt(p)
	if !ok || m.Len() == 0 {
		return 0, false
	}
	top, _ := m.Visible()
	return min(top+row, m.Len()-1), true
}

// listBar is the bar bound to list m: position is the selected index and
// range is the item count (MENU-120), or the scroll top when l.NoSelect is set.
func listBar(l listBox, m *Picker) vScrollBar {
	switch {
	case m == nil:
		return vScrollBar{Rect: l.Bar()}
	case l.NoSelect:
		top, _ := m.Visible()
		return lineBar(l.Bar(), top, m.Len(), l.Rows)
	}
	return vScrollBar{Rect: l.Bar(), Pos: max(m.Selection(), 0), Count: m.Len()}
}

// listOwner is the owner value of list m's bar: its requests move m's
// highlight.
func listOwner(l listBox, m *Picker) scrollOwner {
	return scrollOwner{Bar: listBar(l, m), List: m}
}

var (
	listRowInk      = townShellText
	listSelectedInk = loadSelectedText
	listUnlitInk    = color.RGBA{255, 255, 255, 255}
	listSelectFill  = color.RGBA{0, 7, 6, 220}
	listSelectEdge  = color.RGBA{57, 77, 65, 255}
	listSelectDark  = color.RGBA{9, 7, 8, 255}
)

// listRowText is how a row's text reaches the font: the screen's own
// encoder and fitting.
type listRowText func(row int, width int) string

// listWell is the sunken well every list sits in, the edit field's bevel one
// pixel outside the list and its bar (DIV-2645): Save, Load, the cutscene
// library and the Sound Options track list draw it alike.
func listWell(l listBox) editField { return editField{Rect: l.Rect.Inset(-1)} }

func (l listBox) textInset() int {
	if l.Framed {
		return editTextX
	}
	return listTextX
}

func (l listBox) rowIconPitch(r image.Rectangle) int {
	if l.wrapPitch > 0 {
		return min(r.Dy(), l.wrapPitch)
	}
	return r.Dy()
}

func (l listBox) rowTextBox(r image.Rectangle, row PickerRow) image.Rectangle {
	x := l.textInset()
	box := r
	box.Min.X, box.Max.X = r.Min.X+x+listRowLead(row, l.rowIconPitch(r), x), r.Max.X-x
	return box
}

func (l listBox) rowFace(body *text.Font, row PickerRow) *text.Font {
	if row.Heading && l.HeadingFace != nil {
		return l.HeadingFace
	}
	return body
}

func (l listBox) captions(body *text.Font, list *Picker) listRowText {
	return func(i, width int) string {
		rows := list.Rows()
		if i < 0 || i >= len(rows) {
			return ""
		}
		row := rows[i]
		if l.wrapPitch > 0 || len(l.Columns) > 0 {
			return row.Text
		}
		face := l.rowFace(body, row)
		if cut := len(row.Text) - row.Tail; row.Tail > 0 && cut > 0 && face.Advance(row.Text) > width {
			return editorClip(face, row.Text[:cut], width-face.Advance(row.Text[cut:])) + row.Text[cut:]
		}
		return editorClip(face, row.Text, width)
	}
}

func visibleListLines(face *text.Font, r image.Rectangle, full string) ([]string, bool) {
	lines := editorTextLines(face, full, r.Dx())
	visible := max(0, r.Dy()-listTextY) / max(1, face.Height())
	return lines[:min(len(lines), visible)], len(lines) > visible
}

// drawListBox paints the shared list's well, its visible rows and its bar.
// The selected row is filled and outlined and drawn in the selected ink.
func drawListBox(dst *image.RGBA, f *text.Font, frames []*image.RGBA, l listBox, m *Picker, rowText listRowText, pointer image.Point, pointerOK bool) {
	recordWidget(widgetListBox, l.Rect, l)
	if l.Framed {
		rows := dst.SubImage(l.Rect).(*image.RGBA)
		for i := 0; i < l.Rows; i++ {
			r := l.Row(i)
			drawEditField(rows, editField{Rect: image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y-1)}, nil)
		}
	} else if l.Look == nil {
		drawEditField(dst, listWell(l), nil)
	}
	if m != nil && f != nil {
		if rowText == nil {
			rowText = l.captions(f, m)
		}
		top, count := m.Visible()
		hover, over := 0, false
		if l.Look != nil && pointerOK {
			hover, over = l.RowAt(pointer)
		}
		for i := 0; i < count && i < l.Rows; i++ {
			r := l.Row(i)
			item := m.Rows()[top+i]
			ink := listRowInk
			if l.Look != nil {
				ink = l.Look.Row
			}
			if !l.NoSelect && top+i == m.Selection() {
				ink = listSelectedInk
				if l.Unlit {
					ink = listUnlitInk
					if l.Shade > 0 {
						ink = listRowInk
					}
				}
				if l.Look != nil {
					darkenLevel(dst, r, l.Look.Level)
					ink = l.Look.Selected
				} else if l.Framed {
					// The frame's top line and right edge stay lit.
					darkenLevel(dst, image.Rect(r.Min.X, r.Min.Y+1, r.Max.X-1, r.Max.Y-1), listSelectionLevel)
				} else if l.Shade > 0 {
					darkenLevel(dst, r, l.Shade)
				} else if l.Dark {
					draw.Draw(dst, r, &image.Uniform{C: listSelectDark}, image.Point{}, draw.Src)
				} else {
					draw.Draw(dst, r, &image.Uniform{C: listSelectFill}, image.Point{}, draw.Over)
					outline(dst, r, listSelectEdge)
				}
			}
			if over && hover == i {
				ink = l.Look.Hover
			}
			if item.Ink != (color.RGBA{}) {
				ink = item.Ink
			}
			box := l.rowTextBox(r, item)
			x, width := box.Min.X, box.Dx()
			if !item.IconFree && (item.Icon != nil || item.IconCell) {
				side := listIconSide(l.rowIconPitch(r))
				editorBlit(dst, item.Icon, screenRect{X: float64(r.Min.X + l.textInset()), Y: float64(r.Min.Y + 1), W: float64(side), H: float64(side)}, false)
			}
			if item.Fold != FoldNone {
				f.Draw(dst.SubImage(r.Inset(1)).(*image.RGBA), rowFoldMarks[item.Fold], x-listIndentStep, r.Min.Y+listTextY, ink)
			}
			face := l.rowFace(f, item)
			row := dst.SubImage(r.Inset(1)).(*image.RGBA)
			line := rowText(top+i, width)
			if len(l.Columns) == 0 {
				if l.Look != nil {
					drawChargenCentered(dst, face, line, r, ink)
				} else if l.wrapPitch > 0 {
					lines, _ := visibleListLines(face, box, line)
					step := max(1, face.Height())
					for i, line := range lines {
						face.Draw(row, line, x, r.Min.Y+listTextY+i*step, ink)
					}
				} else {
					face.Draw(row, line, x, r.Min.Y+listTextY, ink)
				}
				continue
			}
			if !l.ColumnsFromRow {
				stops := columnStops(l.Columns, width)
				for k, cell := range strings.SplitN(l.fitCells(editorFit(face), line, width), "\t", len(l.Columns)) {
					box := image.Rect(x+stops[k], r.Min.Y, x+stops[k+1]-listColumnGap/2, r.Max.Y)
					face.Draw(row.SubImage(box).(*image.RGBA), cell, x+stops[k], r.Min.Y+listTextY, ink)
				}
				continue
			}
			fullX, fullW := r.Min.X+l.textInset(), r.Dx()-2*l.textInset()
			stops := columnStops(l.Columns, fullW)
			fit := editorFit(face)
			for k, cell := range strings.SplitN(line, "\t", len(l.Columns)) {
				cx := fullX + stops[k]
				if k == 0 {
					cx = x
				}
				right := fullX + stops[k+1] - listColumnGap/2
				if k+1 == len(l.Columns) {
					right = fullX + stops[k+1]
				}
				fitW := max(0, right-cx-listColumnGap/2)
				if k+1 == len(l.Columns) {
					fitW = max(0, right-cx)
				}
				if right > cx {
					shown := fit.Fit(cell, fitW)
					cbox := image.Rect(cx, r.Min.Y, right, r.Max.Y)
					face.Draw(row.SubImage(cbox).(*image.RGBA), shown, cx, r.Min.Y+listTextY, ink)
				}
			}
		}
	}
	if len(l.Columns) > 1 {
		x, width := l.Rect.Min.X+listTextX, l.Rect.Dx()-2*listTextX
		for _, stop := range columnStops(l.Columns, width)[1:len(l.Columns)] {
			at := x + stop - listColumnGap/2
			draw.Draw(dst, image.Rect(at, l.Rect.Min.Y, at+1, l.Rect.Max.Y), &image.Uniform{C: listRuleLight}, image.Point{}, draw.Src)
		}
	}
	if l.Ruled {
		for i := 0; i < l.Rows; i++ {
			if r := l.Row(i); r.Max.Y-1 < l.Rect.Max.Y {
				drawListRule(dst, r)
			}
		}
	}
	if m != nil && f != nil {
		// A free picture rises over the rule of the row above.
		top, count := m.Visible()
		for i := 0; i < count && i < l.Rows; i++ {
			if item := m.Rows()[top+i]; item.IconFree {
				at := l.Row(i).Min.Add(image.Pt(listMarkInset, -listMarkRise))
				drawPicture(dst, item.Icon, at, dst.Bounds(), pictureOver)
			}
		}
	}
	if l.Look == nil && !l.noBar {
		drawVScrollBar(dst, frames, listBar(l, m).withPointer(pointer, pointerOK))
	}
}

var (
	listRuleLight = color.RGBA{94, 112, 106, 255}
	listRuleDark  = color.RGBA{0, 15, 9, 255}
)

// drawListRule draws the rule at the foot of row r: a light line three pixels
// above its bottom edge and a dark line on the last pixel row, across the row.
func drawListRule(dst *image.RGBA, r image.Rectangle) {
	for _, line := range []struct {
		y int
		c color.RGBA
	}{{r.Max.Y - 3, listRuleLight}, {r.Max.Y - 1, listRuleDark}} {
		draw.Draw(dst, image.Rect(r.Min.X, line.y, r.Max.X, line.y+1), &image.Uniform{C: line.c}, image.Point{}, draw.Src)
	}
}
