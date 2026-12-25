package ui

import (
	"image"
	"image/color"
	"image/draw"
	"time"
)

// The edit field's requested colours, selection level and caret blink
// (MENU-126).
var (
	editShade = color.RGBA{8, 8, 8, 255}
	editLight = color.RGBA{94, 115, 101, 255}
	editCaret = color.RGBA{255, 255, 255, 255}
)

const (
	editSelectionLevel = 12
	editTextX          = 4
	editBlink          = 500 * time.Millisecond
)

// editField is one edit control's look: rectangle, the text's pixel origin
// offset (the engine's scroll of a long text), the selection and caret as
// pixel offsets from the text origin, the text height, focus and the blink
// phase. Text itself is drawn by the caller's label routine.
type editField struct {
	Rect           image.Rectangle
	SelFrom, SelTo int
	Caret          int
	TextH          int
	Focus, Phase   bool
	// Look is nil for the menu bevel; a row value gives the other looks.
	Look *editLook
}

// editLook is what a field that is not the menu bevel changes: a plain field
// has no bevel, no recorded widget and no caret bar; Fill paints the rectangle
// first; Panel replaces the bevel with a frame; At is a text origin of its
// own; Tail is a glyph the shown text carries as its caret; Spans are a
// multiline view's selection and caret rectangles, kept inside Clip.
type editLook struct {
	Plain, Fill bool
	Ground      color.RGBA
	Panel       *frameSpec
	At          *image.Point
	Tail        string
	Spans       []editSpan
	Clip        image.Rectangle
	CaretInk    color.RGBA
}

// editSpan is one line of a multiline view: its selection and caret.
type editSpan struct{ Sel, Caret image.Rectangle }

// Shown is s as the field shows it: with its glyph caret while that shows.
func (e editField) Shown(s string) string {
	if e.Look != nil && e.Focus && e.Phase {
		return s + e.Look.Tail
	}
	return s
}

// TextOrigin is where the text starts: (L+4, T+trunc((B-T)/2)) centred on
// the text height.
func (e editField) TextOrigin() image.Point {
	if e.Look != nil && e.Look.At != nil {
		return *e.Look.At
	}
	l, t, b := e.Rect.Min.X, e.Rect.Min.Y, e.Rect.Max.Y-1
	return image.Pt(l+editTextX, t+(b-t)/2-e.TextH/2)
}

// drawEditField paints the four bevel lines, the level-12 selection remap
// and, after label draws the text, the two-pixel white caret while focused
// in the visible phase. It fills nothing: the parent's background shows.
func drawEditField(dst *image.RGBA, e editField, label func(at image.Point)) {
	look := e.Look
	if look == nil {
		look = &editLook{}
	}
	if !look.Plain {
		recordWidget(widgetEdit, e.Rect, e)
	}
	if dst == nil || e.Rect.Dx() < 3 || e.Rect.Dy() < 3 {
		return
	}
	l, t, r, b := e.Rect.Min.X, e.Rect.Min.Y, e.Rect.Max.X-1, e.Rect.Max.Y-1
	set := func(x, y int, c color.RGBA) {
		if image.Pt(x, y).In(dst.Bounds()) {
			dst.SetRGBA(x, y, c)
		}
	}
	if look.Fill {
		draw.Draw(dst, e.Rect, &image.Uniform{C: look.Ground}, image.Point{}, draw.Src)
	}
	switch {
	case look.Panel != nil:
		drawFrame(dst, *look.Panel)
	case !look.Plain:
		for x := l + 1; x <= r-1; x++ {
			set(x, t, editShade)
			set(x, b, editLight)
		}
		for y := t + 1; y <= b-1; y++ {
			set(l, y, editShade)
			set(r, y, editLight)
		}
	}
	inner := image.Rect(l+1, t+1, r, b).Intersect(dst.Bounds())
	if e.SelFrom != e.SelTo {
		x0, x1 := min(e.SelFrom, e.SelTo), max(e.SelFrom, e.SelTo)
		sel := image.Rect(l+editTextX+x0, t+2, l+editTextX+x1, b-2).Intersect(inner)
		darkenLevel(dst, sel, editSelectionLevel)
	}
	for _, s := range look.Spans {
		if sel := s.Sel.Intersect(look.Clip); !sel.Empty() {
			draw.Draw(dst, sel, image.NewUniform(editorSelectInk), image.Point{}, draw.Src)
		}
	}
	if label != nil {
		label(e.TextOrigin())
	}
	for _, s := range look.Spans {
		for p := s.Caret.Min; p.Y < s.Caret.Max.Y; p.Y++ {
			if p.In(look.Clip) {
				dst.SetRGBA(p.X, p.Y, look.CaretInk)
			}
		}
	}
	if e.Focus && e.Phase && look.Tail == "" && !look.Plain {
		x := l + editTextX + e.Caret
		for y := t + 2; y < b-2; y++ {
			for dx := 0; dx < 2; dx++ {
				if image.Pt(x+dx, y).In(inner) {
					dst.SetRGBA(x+dx, y, editCaret)
				}
			}
		}
	}
}

// caretBlink is the one caret phase. The edit fields poll it: visible on
// reset, toggled by tick when more than 500 ms have passed since the last
// toggle. The pre-create name field settles it a frame late through paint
// (chargen_caret.go), which is why it also holds the last composed frame and a
// pending restart.
type caretBlink struct {
	last    time.Time // the last flip or restart; zero is before the first
	off     bool      // the zero value shows the caret
	frame   time.Time // the last composed pre-create frame; zero is none since the last paint
	restart bool      // a character under the cap arrived during this tick
}

// tick advances the phase to now.
func (c *caretBlink) tick(now time.Time) {
	if c.last.IsZero() || now.Before(c.last) {
		c.last = now
		return
	}
	if past(editBlink).step(&c.last, now) {
		c.off = !c.off
	}
}

// step is tick for a field that takes in's keys.
func (c *caretBlink) step(now time.Time, in appInput) {
	if editsText(in) {
		c.reset(now)
		return
	}
	c.tick(now)
}

// reset shows the caret and restarts the interval.
func (c *caretBlink) reset(now time.Time) { c.off, c.last = false, now }

// on reports the visible phase.
func (c caretBlink) on() bool { return !c.off || c.restart }
