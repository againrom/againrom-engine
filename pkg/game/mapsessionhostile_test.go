package game

import (
	"encoding/binary"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
)

// A multiplayer map authors the local slot's control word as a computer's. The
// entry makes that slot's Player the human one, so a hostile side's unit in
// sight of the character's hero takes it as its target; with the slot left a
// computer's no unit of the map's Groups is inside the activity gate and none
// acts.
func TestMultiplayerMapHostileUnitActsOnTheCharacterHero(t *testing.T) {
	c := sessionCases()[0]
	c.mapB = func(t *testing.T) []byte {
		// The party's fallback start cell is (54,100); the placement stands
		// four cells east of it, inside the map and off its border ring.
		b := synth.ALM(synth.ALMOptions{Width: 160, Height: 160, Name: "Arena",
			Units: []synth.ALMUnit{{X: 58 << 8, Y: 100 << 8, Owner: 2, ClassID: 64, UnitID: 7}},
			Players: []synth.ALMPlayer{{Control: 1},
				{Control: 1, Relation: [16]uint16{1}}}})
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord70:], 2)
		return b
	}
	f, app, _ := sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	if f.live == nil {
		t.Fatalf("the map was not entered: %s", app.HeadlessMessage())
	}
	w := f.live.world
	hero := secondMissionActor(t, w)
	if len(w.Entities()) != 2 {
		t.Fatalf("%d entities, want the hero and the placement", len(w.Entities()))
	}
	f.live.advanceTicks(300, nil)
	for _, e := range w.Entities() {
		if e.Owner == 2 && !e.HasAttackTarget {
			t.Fatalf("the hostile unit at (%d,%d) holds no attack target after 300 ticks with the hero at (%d,%d)",
				e.X, e.Y, hero.X, hero.Y)
		}
	}
}
