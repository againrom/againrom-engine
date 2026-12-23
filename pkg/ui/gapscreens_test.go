package ui

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// Ctrl+C is the second game's message colour switch and the first game's Cast;
// the right strip arrow answers over 48 pixels of the strip's 90 rows.
func TestMessageColourKeyAndStripEdge(t *testing.T) {
	for _, tc := range []struct {
		name          string
		profile       missionKeyAction
		colours, cast bool
	}{{"first", missionKeyPatrol, false, true}, {"second", missionKeyPickup, true, false}} {
		var in appInput
		in.Viewer.Ctrl = true
		in.readMissionKeys(tc.profile, onlyKey(ebiten.KeyC), true)
		if in.MessageColours != tc.colours || in.Cast != tc.cast {
			t.Errorf("%s game Ctrl+C: colours %v cast %v", tc.name, in.MessageColours, in.Cast)
		}
	}
	for _, p := range []image.Point{{432, 390}, {479, 479}} {
		if c, ok := ShopControlAt(p); !ok || c.Kind != ShopControlPackRight {
			t.Errorf("point %v = %+v %v, want the right strip arrow", p, c, ok)
		}
	}
	if c, ok := ShopControlAt(image.Pt(480, 430)); ok && c.Kind == ShopControlPackRight {
		t.Error("x 480 is past the strip")
	}
}
