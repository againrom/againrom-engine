package ui

import "time"

// paint settles the pre-create name field's caret, a `|` appended to the name
// while it shows (TEXT-076; the field reads no focus state). The original
// draws a frame, then flips the caret when more than phase has passed,
// stamping that frame's time. The stamp starts older than phase (DIV-1496), so
// the first frame shows the caret and the check after it flips; a character
// under the cap shows it and stamps its own time. One App tick composes one
// frame and paint runs at the tick's end: it applies the flip due after the
// previous pre-create frame, then this tick's restart, and records whether
// this tick's frame is a pre-create one.
func (k *caretBlink) paint(now time.Time, preCreate bool, phase time.Duration) {
	if !k.frame.IsZero() && (k.last.IsZero() || (cadence{period: phase}).due(k.last, k.frame)) {
		k.off = !k.off
		k.last = k.frame
	}
	if k.restart {
		k.off, k.last, k.restart = false, now, false
	}
	k.frame = time.Time{}
	if preCreate {
		k.frame = now
	}
}

// CaretVisible reports whether the pre-create name field's caret shows in the
// frame composed now. It is false on the detailed page, which has no field.
func (c *Chargen) CaretVisible() bool {
	return c != nil && c.stage == PreCreateStage && c.setup.PreCreate != nil && c.caret.on()
}

// paintChargenCaret runs at the end of every App tick for the generator's
// caret. A cutscene over the screen composes no pre-create frame.
func (a *App) paintChargenCaret(now time.Time) {
	c := a.flow.chargen
	if c == nil {
		return
	}
	phase := time.Duration(0)
	if l := c.layout(); l != nil {
		phase = ms(l.PreCreate.Name.CaretMS)
	}
	c.caret.paint(now, a.flow.screen == ScreenChargen && a.cutscene == nil && c.stage == PreCreateStage, phase)
}
