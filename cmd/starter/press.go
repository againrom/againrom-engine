package main

import (
	"image"
	"slices"
)

// pressBy is what holds an item down.
type pressBy int

const (
	byNothing pressBy = iota
	byMouse
	byEnter
	bySpace
)

// control is what a press holds: an action at the place of its items and their
// words. A control with no place is every item of its action.
type control struct {
	act    action
	rect   image.Rectangle
	thumb  image.Rectangle
	text   string
	modDir string
}

// held is the press that goes on.
type held struct {
	control
	by   pressBy
	over bool // the pointer is on it; true for a key
	done bool // it acted when it went down
	grab int  // offset from top of the thumb, or -1 on a track press
}

// controlAt is the control at p: the topmost item there that can be used.
func (a *app) controlAt(p image.Point) control {
	var c control
	items := a.layout()
	for _, it := range items {
		if it.act.kind != aNone && !it.off && p.In(it.rect) {
			c.act, c.rect, c.thumb = it.act, it.rect, it.thumb
			c.modDir = it.modDir
		}
	}
	for _, it := range items {
		if c.act.kind != aNone && it.act == c.act && it.rect == c.rect {
			c.text += it.text + "\n"
		}
	}
	return c
}

// holds reports whether c is the control held down. An open field and a key
// hold every item of their action.
func (h held) holds(c control) bool {
	if h.by == byNothing || c.act != h.act {
		return false
	}
	return h.rect.Empty() || c.rect == h.rect
}

func (a *app) hold(c control, by pressBy) {
	a.held, a.dirty = held{control: c, by: by, over: true}, true
	a.sound()
}

// endPress lets the held item up without its action.
func (a *app) endPress() {
	if a.held.by != byNothing {
		a.held, a.dirty = held{}, true
	}
}

// press takes the mouse button going down at p. An open field is taken first,
// as a text box takes its text when another place is pointed at. The action of
// the control waits for release; a field opens at once, as a text box does.
func (a *app) press(p image.Point) {
	if a.folderDialogResults != nil {
		return
	}
	a.endPress()
	c := a.controlAt(p)
	open := a.focus != fNone
	if open && c.act == (action{aFocus, int(a.focus)}) || !a.takeField() {
		return
	}
	if open {
		// Taking the field may move the page under the pointer.
		now := a.controlAt(p)
		if now.act != c.act || now.text != c.text || now.modDir != c.modDir {
			now = control{}
		}
		c = now
	}
	if c.act.kind == aNone {
		a.dirty, a.sure = a.dirty || a.sure.kind != aNone, action{}
		return
	}
	a.hold(c, byMouse)
	switch c.act.kind {
	case aFocus:
		a.apply(c.act)
		a.held.done, a.held.rect = true, image.Rectangle{}
	case aScrollBar:
		a.held.done = true
		if p.In(c.thumb) {
			a.held.grab = p.Y - c.thumb.Min.Y
			return
		}
		a.held.grab = -1
		details := c.act.i == detailBar
		l := a.scrolling(details)
		step := l.pageStep()
		if p.Y < c.thumb.Min.Y {
			step = -step
		}
		a.scrollTo(details, l.top+step)
	}
}

func (a *app) dragBar(y int) {
	h := a.held
	if h.grab < 0 {
		return
	}
	details := h.act.i == detailBar
	l := a.scrolling(details)
	travel := h.rect.Dy() - h.thumb.Dy()
	offset := max(0, min(travel, y-h.grab-h.rect.Min.Y))
	a.scrollTo(details, (offset*(l.all-l.shown)+travel/2)/travel)
}

// release takes the mouse button going up at p: the action of the held control
// runs when the pointer is still on it.
func (a *app) release(p image.Point) {
	h := a.held
	if h.by != byMouse {
		return
	}
	a.endPress()
	a.front.at = image.Pt(-1, -1) // the next look at the pointer lights anew
	if !h.done && a.controlAt(p) == h.control {
		a.apply(h.act)
	}
}

// pointerShape is how the system's pointer looks over the page.
type pointerShape int

const (
	shapeArrow pointerShape = iota
	shapeHand               // over an action
	shapeCaret              // over an input field
)

// shapeAt is the pointer's shape at p.
func (a *app) shapeAt(p image.Point) pointerShape {
	c := a.controlAt(p)
	switch {
	case a.folderDialogResults != nil || c.act.kind == aNone || a.held.by == byMouse && !a.held.holds(c):
		return shapeArrow
	case c.act.kind == aFocus:
		return shapeCaret
	}
	return shapeHand
}

// keyDown takes Enter or Space going down. Enter takes an open field, else it
// presses the choice reached; a message that hides that is put away. Space
// presses only a choice reached with the keys and is a letter in a field.
func (a *app) keyDown(by pressBy) {
	if a.folderDialogResults != nil {
		return
	}
	if a.focus != fNone {
		if by == byEnter {
			a.takeField()
		}
		return
	}
	if a.held.by != byNothing {
		return
	}
	switch hot := a.front.hot; {
	case hot.kind != aNone && slices.Contains(a.choices(), hot) && (by == byEnter || a.front.byKey):
		a.hold(control{act: hot}, by)
	case by == byEnter && a.message() != nil:
		a.apply(action{kind: aCloseNote})
	}
}

// keyUp takes the key that holds a choice going up.
func (a *app) keyUp(by pressBy) {
	h := a.held
	if h.by != by {
		return
	}
	a.endPress()
	if slices.Contains(a.choices(), h.act) {
		a.apply(h.act)
	}
}
