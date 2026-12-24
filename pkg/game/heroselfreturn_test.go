package game

import (
	"encoding/binary"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A shipped network map lists its first Player as a computer's. The hero who
// sits there is a human's all the same: his group has no Outpost, and he lies
// until Space is pressed.
func TestSessionHeroOnAComputersRosterRowWaitsForSpace(t *testing.T) {
	c := sessionEndCases()[0]
	c.mapB = func(t *testing.T) []byte {
		b := synth.ALM(synth.ALMOptions{Width: 128, Height: 128, Name: "Arena", Players: []synth.ALMPlayer{{Control: 1}}})
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord70:], 2)
		return b
	}
	f, app, _, id, _ := returnSession(t, c)
	owner := returnHeroEntity(t, f, id).Owner
	if slices.ContainsFunc(f.live.world.Outposts(), func(o sim.Outpost) bool { return o.Owner == owner }) {
		t.Error("the hero's own group has an Outpost")
	}
	returnFall(t, f, id)
	for range 130 * 16 {
		f.live.tick()
	}
	if _, waiting := f.live.waitingHero(); !waiting {
		t.Fatal("the hero came back without Space")
	}
	if app.Screen() != ui.ScreenMap {
		t.Fatalf("the fall left the map for screen %v", app.Screen())
	}
}
