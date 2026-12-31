package game

import (
	"testing"

	"againrom/pkg/sim"
)

func TestASecondGameHeroWhoWalkedToAThingLoadsAsTheSameWorld(t *testing.T) {
	m := secondWeaponMemoryMission(t)
	mw := m.f.live
	swapFrames(mw, 2)
	e, _ := mw.world.Entity(m.id)
	at := sim.CellPoint{X: e.X, Y: e.Y}
	mw.pending = append(mw.pending, sim.DropCarried(m.id, sim.ItemSlot(0), at))
	swapFrames(mw, 3)
	mw.pending = append(mw.pending, sim.MoveTo(m.id, sim.CellPoint{X: at.X + 3, Y: at.Y}))
	swapFrames(mw, 40)
	e, _ = mw.world.Entity(m.id)
	if e.X == at.X && e.Y == at.Y {
		t.Fatal("setup: the hero has not left the dropped item's cell")
	}
	mw.pending = append(mw.pending, sim.PickUp(m.id, at))
	swapFrames(mw, 30)
	raw := m.save(t, m.f)
	assertMissionWorldEqual(t, mw.world, m.reload(t, raw).live.world, "the walk to the thing")
}
