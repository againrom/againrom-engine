package ui

import "testing"

// The second game's Ctrl swarms over a hostile unit and its Alt wins over
// Ctrl on the ground; the first game attacks there and Ctrl comes first
// (R2-ENGINE-5823, AI-CURSOR-226).
func TestPointerKeysFollowTheGame(t *testing.T) {
	present := []MapEntity{{ID: 1, Life: LifeAlive}, {ID: 2, Life: LifeAlive}}
	second := PointerKeys{CtrlSwarmsFoe: true, AltFirst: true}
	foe := hoverMaskUnit | hoverMaskHostile
	for _, tt := range []struct {
		name          string
		mask          uint32
		ctrl, alt     bool
		first, second string
	}{
		{"foe", foe, false, false, "attack", "attack"},
		{"foe, Ctrl", foe, true, false, "attack", "swarm"},
		{"foe, Alt", foe, false, true, "move", "move"},
		{"hostile structure, Ctrl", foe | hoverMaskStructure, true, false, "select", "select"},
		{"other unit, Ctrl", hoverMaskUnit, true, false, "attack", "attack"},
		{"ground, Ctrl", 0, true, false, "swarm", "swarm"},
		{"ground, Ctrl and Alt", 0, true, true, "swarm", "move"},
	} {
		for keys, want := range map[PointerKeys]string{{}: tt.first, second: tt.second} {
			if got := hoverCursorName(present, 0, tt.mask, 0, false, tt.ctrl, tt.alt, keys); got != want {
				t.Errorf("%s with %+v: %q, want %q", tt.name, keys, got, want)
			}
		}
	}
}
