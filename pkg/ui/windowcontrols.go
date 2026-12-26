package ui

import (
	"image"
	"slices"
)

// The controls of a window and what the keys and the pointer do with them.
// A window states its controls, its first focus and its Enter as a
// windowSpec; windowRun is the state one open window keeps. No window reads
// Tab, latches a press or plays the press sound in a way of its own.

// controlSpec is one control of a window.
type controlSpec struct {
	ID   int
	Rect image.Rectangle
	// Disabled takes no focus and no press (R2-ENGINE-5966).
	Disabled bool
	// Field is a list, a text or an edit line: it takes the focus, no press
	// latches on it, and Enter over it runs the window's Enter control.
	Field bool
	// PointerOnly is passed over by the keys.
	PointerOnly bool
	// AtPress acts at the press; its release does nothing.
	AtPress bool
	// Double takes the second press of a double click too, which other
	// controls refuse (MENU-340).
	Double bool
	// Keys reports keys this control hears wherever the focus is: they give it
	// the focus, as typing gives it to a line (R2-ENGINE-5966).
	Keys func(appInput) bool
}

// releaseRule is what a window asks of a release over a control.
type releaseRule int

const (
	// releaseSame: the press was on the same control (MENU-116).
	releaseSame releaseRule = iota
	// releaseAfterPress: the press was anywhere on the open window.
	releaseAfterPress
	// releaseAlone: no press is asked for.
	releaseAlone
)

// windowSpec states a window's input. Controls stand in the order of the Tab
// walk, the order the original adds them in (MENU-501, R2-ENGINE-5966).
type windowSpec struct {
	Controls []controlSpec
	// First has the focus until something moves it.
	First int
	// Enter is the control Enter runs while a field has the focus.
	Enter int
	// Arrows makes the arrow keys walk too. Left and Right stay with a
	// focused field (R2-ENGINE-6358).
	Arrows bool
	// Sound is asked at a press a button takes. A release, Enter and a letter
	// ask for none (TOWN-548, R2-ENGINE-3933).
	Sound func(id int)
	// DisabledSound: a press on a disabled control asks for the sound too.
	DisabledSound bool
	// Drag: a press beside the controls belongs to the first one the held
	// pointer meets, a disabled one too, with no sound (MENU-364, MENU-532).
	Drag bool
	// Loose keeps no press: nothing goes down (MENU-729, R2-ENGINE-6064).
	Loose bool
	// Release is the window's rule for a release.
	Release releaseRule
}

// takes reports a press this tick that control id accepts.
func (s windowSpec) takes(in appInput, id int) bool {
	c, _ := s.control(id)
	return in.buttonPress() || in.PrimaryPressed && (c.Double || s.Release == releaseAfterPress)
}

// ask requests the sound of a press on control id. A list, a text or an edit
// line has none (TOWN-547).
func (s windowSpec) ask(id int) {
	if c, _ := s.control(id); s.Sound != nil && !c.Field {
		s.Sound(id)
	}
}

// windowWalk is the step of the focus a tick's Tab asks for: 1, or -1 with
// Shift held (MENU-501, R2-ENGINE-1305).
func windowWalk(in appInput) int {
	switch {
	case !in.PaneMode:
		return 0
	case in.ShiftHeld || in.Viewer.Shift:
		return -1
	}
	return 1
}

// control is control id of the window.
func (s windowSpec) control(id int) (controlSpec, bool) {
	for _, c := range s.Controls {
		if c.ID == id {
			return c, true
		}
	}
	return controlSpec{}, false
}

// at is the control under p.
func (s windowSpec) at(p image.Point, ok bool) (int, bool) {
	for _, c := range s.Controls {
		if ok && p.In(c.Rect) {
			return c.ID, true
		}
	}
	return 0, false
}

// walk is the live control by steps after from, past the disabled ones and
// round the ends; from itself when there is no other. A focus on no control
// enters at the near end.
func (s windowSpec) walk(from, by int) int {
	n := len(s.Controls)
	at := slices.IndexFunc(s.Controls, func(c controlSpec) bool { return c.ID == from })
	if at < 0 && by < 0 {
		at = n
	}
	for range n {
		at = ((at+by)%n + n) % n
		if c := s.Controls[at]; !c.Disabled && !c.PointerOnly {
			return c.ID
		}
	}
	return from
}

// step is the walk a tick's keys ask for while control from has the focus.
func (s windowSpec) step(in appInput, from int) int {
	if by := windowWalk(in); by != 0 || !s.Arrows {
		return by
	}
	back, on := in.Up, in.Down
	if c, _ := s.control(from); !c.Field {
		back, on = back || in.Left, on || in.Right
	}
	switch {
	case back == on:
		return 0
	case back:
		return -1
	}
	return 1
}

// pointerPlace is where the pointer stood at a window's last tick.
type pointerPlace struct {
	at   image.Point
	tick uint64
	seen bool
}

// moved records p and reports whether the pointer moved since the tick before.
// A window that opens or comes back missed that tick: a pointer resting over
// it has not moved and gives no focus (R2-ENGINE-5966, MENU-588).
func (w *pointerPlace) moved(in appInput, p image.Point) bool {
	was, last := w.at, w.seen && in.tick-w.tick <= 1
	w.at, w.tick, w.seen = p, in.tick, true
	return last && was != p
}

// windowRun is an open window's focus and held press. The zero value has the
// focus where the window says it starts and no press.
type windowRun struct {
	buttonLatch
	focus int
	// taken is set once a key or the pointer gave focus the focus.
	taken bool
	place pointerPlace
	// open is a held press that met no control yet.
	open bool
}

// Clear drops the held press.
func (r *windowRun) Clear() {
	r.buttonLatch.Clear()
	r.open = false
}

// held reports a held press, on a control or beside them.
func (r *windowRun) held() bool { return r.Holds() || r.open }

// focused is the control that has the focus.
func (r *windowRun) focused(s windowSpec) int {
	if _, ok := s.control(r.focus); ok && r.taken {
		return r.focus
	}
	return s.First
}

// take gives control id the focus.
func (r *windowRun) take(id int) { r.focus, r.taken = id, true }

// keys moves the focus by a tick's Tab and arrows, then to the control that
// hears the tick's keys.
func (r *windowRun) keys(s windowSpec, in appInput) {
	if in.Unfocused {
		return
	}
	from := r.focused(s)
	if by := s.step(in, from); by != 0 {
		r.take(s.walk(from, by))
	}
	for _, c := range s.Controls {
		if c.Keys != nil && !c.Disabled && c.Keys(in) {
			r.take(c.ID)
		}
	}
}

// enter is the control Enter runs this tick: the focused button, else the
// window's Enter control. A disabled one runs nothing.
func (r *windowRun) enter(s windowSpec, in appInput) (int, bool) {
	if !in.Enter || in.Unfocused {
		return 0, false
	}
	c, ok := s.control(r.focused(s))
	if !ok || c.Field {
		c, ok = s.control(s.Enter)
	}
	return c.ID, ok && !c.Disabled
}

// press latches a press on control id and asks for its sound.
func (r *windowRun) press(s windowSpec, in appInput, id int, live bool) {
	if !live || !s.takes(in, id) {
		return
	}
	r.Press(id, true)
	s.ask(id)
}

// point runs one tick of the pointer over control id: a move over a live
// control and a press on it give it the focus (R2-ENGINE-5966), a press
// latches a button, and a release runs it by the window's rule. A lost focus
// of the game drops the press.
func (r *windowRun) point(s windowSpec, in appInput, id int, over bool) (int, bool) {
	if in.Unfocused {
		r.Clear()
		return 0, false
	}
	c, ok := s.control(id)
	live := over && ok && !c.Disabled
	moved := r.place.moved(in, image.Pt(in.CursorX, in.CursorY)) && !in.Viewer.PrimaryDown && !in.PrimaryReleased
	if live && (moved || in.PrimaryPressed) {
		r.take(id)
	}
	pressed := s.takes(in, id)
	switch {
	case pressed && s.Loose:
		r.open = true
	case pressed:
		r.open = !live && !(s.Drag && over && ok)
		r.press(s, in, id, live && !c.Field)
		if s.DisabledSound && over && c.Disabled {
			s.ask(id)
		}
	case s.Drag && r.open && over && ok && in.Viewer.PrimaryDown && !in.PrimaryReleased:
		if live {
			r.Press(id, true)
		}
		r.open = false
	}
	atPress := live && c.AtPress
	if !in.PrimaryReleased {
		return id, atPress && pressed
	}
	held := r.held()
	r.open = false
	_, same := r.Release(id, live)
	switch {
	case atPress:
		return id, pressed
	case s.Release == releaseSame:
		return id, same
	}
	return id, live && (held || s.Release == releaseAlone)
}

// forgetOffPanel forgets a press on a button of panel once the pointer at p is off
// it: the button does not go down again when the pointer comes back
// (R2-ENGINE-6353). button reports which latched controls are panel's. A page
// that places its buttons anywhere names their rectangles beside its panel.
func forgetOffPanel(l *buttonLatch, p image.Point, inside bool, button func(id int) bool, panel ...image.Rectangle) bool {
	if id, held := l.Latched(); held && button(id) && !(inside && slices.ContainsFunc(panel, p.In)) {
		l.Clear()
		return true
	}
	return false
}

// controlClick is the sound of a press on a button of a window.
func (a *App) controlClick(int) { a.playUISound(UISoundCommonControl) }
