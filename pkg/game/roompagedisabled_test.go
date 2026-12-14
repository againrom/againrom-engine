package game

import (
	"image"
	"testing"

	"againrom/pkg/ui"
)

// A plaque whose target cannot act is Disabled once: the panel draws it
// disabled and its hit refuses the press, on the drawn page and on the
// hit-only page the press path builds without plaque art.
func TestRoomPagePlaqueDisabledDrawsAndRefuses(t *testing.T) {
	rects := []image.Rectangle{image.Rect(0, 0, 10, 10), image.Rect(20, 0, 30, 10), image.Rect(40, 0, 50, 10)}
	live := ui.RoomControl{Square: ui.TownSquareControl{Kind: ui.TownSquareControlButton, Door: 0}}
	// The third control names an action and is disabled by its value alone.
	targets := []ui.RoomControl{live, {Disabled: true}, {Square: ui.TownSquareControl{Kind: ui.TownSquareControlDoor, Door: 2}, Disabled: true}}
	for _, drawn := range []bool{true, false} {
		p := ui.RoomPage{Buttons: rects}
		c := roomPageContents{targets: targets}
		if drawn {
			c.buttons = []ui.RoomButton{{Rect: rects[0], Caption: "Get"}, {Rect: rects[1], Caption: "Hire"}, {Rect: rects[2], Caption: "Sleep"}}
		}
		finishRoomPage(&p, c)
		if drawn && (len(p.Panel.Buttons) != 3 || p.Panel.Buttons[0].Disabled || !p.Panel.Buttons[1].Disabled || !p.Panel.Buttons[2].Disabled) {
			t.Fatalf("drawn plaques %+v, want the second and third Disabled", p.Panel.Buttons)
		}
		for i, r := range rects {
			got, ok := p.ControlAt(r.Min.Add(image.Pt(1, 1)))
			if ok != (i == 0) || ok && got != live {
				t.Errorf("drawn %v plaque %d: control %+v acts %v, want only the first to act", drawn, i, got, ok)
			}
		}
	}
}
