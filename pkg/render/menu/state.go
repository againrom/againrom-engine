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

// StateOf resolves the button under the cursor, 0 for none, and the button the
// press holds to what the frame should show:
//
//   - nothing latched: the hovered button, drawn hovered (or nothing).
//   - latched, cursor still on it: that button, drawn pressed.
//   - latched, cursor moved off it: no button, neither the one now under the
//     cursor nor the latched one, until the pointer comes back or the button is
//     released. The one under the cursor is Named.
func StateOf(hit int, press latch.Latch) State {
	if press.Holds() {
		if press.Pressed(hit) {
			return State{Selected: hit, Pressed: true}
		}
		return State{Named: hit}
	}
	return State{Selected: hit}
}
