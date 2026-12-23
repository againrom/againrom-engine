package menu

import "againrom/pkg/render/latch"

// State is what the menu shows in one frame: which button is selected, and
// whether it is shown pressed rather than merely hovered.
//
// Selected is 1..ButtonCount, or 0 for none — and 0 means the frame is exactly
// the base bitmap. At most one button is ever selected, so at most one overlay is
// ever composited; there is no representable state that asks for two.
//
// Named is the button under the pointer while another one is held: its caption
// alone shows, in a menu that has captions (R2-ENGINE-5822).
type State struct {
	Selected int
	Pressed  bool
	Named    int
}

// Selection is the menu's pointer state machine: which button the cursor is over,
// and which button (if any) the primary mouse button is latched on.
//
// The zero value is the correct initial state — nothing hovered, nothing latched.
// It is pure: it holds no assets, reads no clock and takes no engine input, so
// the whole interaction contract is decidable without a window.
//
// Only a NON-ZERO latch suppresses hover tracking. A press that lands on no
// button latches nothing by itself; Drag latches the first button it meets.
type Selection struct {
	hit   int         // button under the cursor, 0 for none
	press latch.Latch // the button the press latched onto
	open  bool        // the held press has met no button yet
}

// Move records the button under the cursor.
func (s *Selection) Move(hit int) { s.hit = hit }

// Drag is a Move with the primary button held that also latches the first
// button a press begun on none meets (MENU-364).
func (s *Selection) Drag(hit int) {
	if s.open && hit != 0 {
		s.Press(hit)
	}
	s.Move(hit)
}

// Press records the primary mouse button going down over hit. A press on no
// button latches nothing.
func (s *Selection) Press(hit int) {
	s.hit, s.open = hit, hit == 0
	s.press.Press(hit, hit != 0)
}

// Release records the primary mouse button coming up over hit, and reports which
// button was activated — the latched one, and only when the release lands on it.
// A release anywhere else activates nothing. Either way the latch is cleared.
//
// The caller decides what an activation means.
func (s *Selection) Release(hit int) (activated int) {
	s.hit, s.open = hit, false
	if at, ok := s.press.Release(hit, true); ok {
		activated = at
	}
	return activated
}

// Clear drops the latch without activating anything, as on a lost focus.
func (s *Selection) Clear() {
	s.open = false
	s.press.Clear()
}

// Latched reports the button the primary mouse button is currently held on, or 0.
func (s *Selection) Latched() int {
	b, _ := s.press.Latched()
	return b
}

// State resolves the pointer state to what the frame should show:
//
//   - nothing latched: the hovered button, drawn hovered (or nothing).
//   - latched, cursor still on it: that button, drawn pressed.
//   - latched, cursor moved off it: no button, neither the one now under the
//     cursor nor the latched one, until the pointer comes back or the button is
//     released. The one under the cursor is Named.
func (s *Selection) State() State {
	if s.press.Holds() {
		if s.press.Pressed(s.hit) {
			return State{Selected: s.hit, Pressed: true}
		}
		return State{Named: s.hit}
	}
	return State{Selected: s.hit}
}
