package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// routeClaimFront is a mission front holding a human participant's unit 1 at
// (4,10), walls on the cells in blocked, and a Move order for it to (20,10)
// stepped ticks times.
func routeClaimFront(t *testing.T, ticks int, blocked ...sim.CellPoint) *FrontEnd {
	t.Helper()
	f := currentPoolFixtureFront(t, 91, 92)
	if err := f.App("route claim SAV").OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	b := f.live.world.Bounds()
	grid := make([]byte, b.Width*b.Height)
	for _, c := range blocked {
		grid[c.Y*b.Width+c.X] = 1
	}
	actors := []sim.Entity{
		{ID: 1, Owner: sim.SelfSlot, X: 4, Y: 10, HP: 100, MaxHP: 100, Reach: 1, ScanRange: 8, Facing: 64},
		{ID: 2, Owner: 2, X: b.Width - 2, Y: b.Height - 2, HP: 100, MaxHP: 100, Reach: 1, ScanRange: 1, Facing: 192},
	}
	for i := range actors {
		actors[i].TokenSize, actors[i].TypeID, actors[i].Speed = 1, 1, 30
		actors[i].HealthRegenPeriod, actors[i].ManaRegenPeriod, actors[i].Capacity = 1, 1, data.UnitCapacity()
	}
	var rel sim.Relations
	rel.Set(sim.SelfSlot, 2, 1)
	rel.Set(2, sim.SelfSlot, 2)
	w, err := sim.NewRelatedWorld(1, b, sim.ModeCanonical, sim.Terrain{Block: grid}, actors, nil, rel)
	if err != nil {
		t.Fatal(err)
	}
	f.live.world, f.live.mission.state.World = w, w
	sim.Step(w, []sim.Command{sim.MoveTo(1, sim.CellPoint{X: 20, Y: 10})})
	for k := 1; k < ticks; k++ {
		sim.Step(w, nil)
	}
	return f
}

// SAVE writes a Move member's walk claim into its mover bytes from the
// current state, a found route's tail with the flag lowered and a static
// refusal's own cell with the flag raised, and a cold LOAD restores a World
// that hashes as the one saved and keeps step with it across the next Group
// pass (AI-1112, AI-658).
func TestASaveCarriesTheWalkClaimOfAFoundRouteAndARefusal(t *testing.T) {
	var pocket []sim.CellPoint
	for dy := int32(-1); dy <= 1; dy++ {
		for dx := int32(-1); dx <= 1; dx++ {
			if dx != 0 || dy != 0 {
				pocket = append(pocket, sim.CellPoint{X: 4 + dx, Y: 10 + dy})
			}
		}
	}
	for _, refused := range []bool{false, true} {
		var f *FrontEnd
		if refused {
			f = routeClaimFront(t, 1, pocket...)
		} else {
			f = routeClaimFront(t, 4)
		}
		w := f.live.world
		e, _ := w.Entity(1)
		want := [3]uint32{20 | 10<<8, uint32(e.TargetX) | uint32(e.TargetY)<<8, 0}
		if refused {
			want[1], want[2] = 4|10<<8, 1
		}
		if e.HasTarget == refused {
			t.Fatalf("refused %v: the unit walks %v", refused, e.HasTarget)
		}
		raw, doc, _ := saveCurrentEffect(t, f)
		cold := openCurrentEffectSave(t, f, raw)
		m, err := savedMotionRaw(&doc.Objects[pursuitMoverObject(t, cold, 1)-1], "U154", sim.MoverLen)
		if err != nil {
			t.Fatal(err)
		}
		got := [3]uint32{uint32(binary.LittleEndian.Uint16(m[0x74:])), uint32(binary.LittleEndian.Uint16(m[0x76:])), binary.LittleEndian.Uint32(m[0x90:])}
		if got != want {
			t.Fatalf("refused %v: mover +0x74, +0x76, +0x90 = %#x, want %#x", refused, got, want)
		}
		assertCurrentWorldEqual(t, w, cold.live.world, "route claim cold LOAD")
		for tick := 0; tick < 48; tick++ {
			sim.Step(w, nil)
			sim.Step(cold.live.world, nil)
			if w.Hash() != cold.live.world.Hash() {
				t.Fatalf("refused %v, tick %d: the loaded World parted from the uninterrupted one", refused, tick)
			}
		}
	}
}
