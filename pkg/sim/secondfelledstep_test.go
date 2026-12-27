package sim

import (
	"encoding/binary"
	"testing"
)

func TestRecordedPlacementWritesStepCost(t *testing.T) {
	w := secondWorld(t, 1, Bounds{Width: 16, Height: 16}, nil, Entity{ID: 1, X: 5, Y: 5, Speed: 16, HP: 10, MaxHP: 10})
	i, _ := w.cellIndex(5, 5)
	w.cost[i] = 16
	for _, domain := range []Domain{DomainGround, DomainGhost, DomainAir} {
		e := w.entities[0]
		e.Domain = domain
		m, ok := w.ProjectRecordedWalk(e, SavedActorMotion{Entity: 1}, func(id EntityID) uint32 { return uint32(id) }, func(uint32) bool { return true })
		want := uint16(e.SpeedWord())
		if domain == DomainGround {
			want /= 2
		}
		if got := binary.LittleEndian.Uint16(m.Mover[0x72:]); !ok || got != want || want == 0 {
			t.Fatalf("domain %d: cost %d, want %d", domain, got, want)
		}
	}
}

// A second-game unit felled in a step holds both cells of it, and its record
// names them: +0x80 is the next cell before the border and the left one after
// it, +0x06 the next cell and +0x70 the first. A LOAD closes both again
// (R2-ENGINE-7570).
func TestASecondGameBodyKeepsBothCellsOfItsStepThroughItsRecord(t *testing.T) {
	left, entered := cell{5, 5}, cell{6, 5}
	for _, after := range []bool{false, true} {
		body, other := left, entered
		if after {
			body, other = entered, left
		}
		w := secondWorld(t, 1, Bounds{Width: 16, Height: 16}, nil,
			Entity{ID: 1, Owner: SelfSlot, X: 5, Y: 5, Speed: 16, HP: 10, MaxHP: 10, DyingTime: 6},
			Entity{ID: 2, X: 9, Y: 5, Speed: 16, HP: 10, MaxHP: 10})
		Step(w, []Command{MoveTo(1, CellPoint{X: 8, Y: 5})})
		for n := 0; n < 64 && !(w.entities[0].stepping() && cellOf(&w.entities[0]) == body); n++ {
			Step(w, nil)
		}
		if e := w.entities[0]; !e.stepping() || cellOf(&e) != body {
			t.Fatalf("after %v: the walker is not in the step: %+v", after, e)
		}
		Step(w, []Command{Damage(1, 110)})
		held := func(w *World) bool {
			s := newRouteScratch(w)
			return !w.enterable(s, 1, left.x, left.y) && !w.enterable(s, 1, entered.x, entered.y)
		}
		if at, ok := w.entities[0].heldCell(); w.entities[0].Alive() || !ok || at != other || !held(w) {
			t.Fatalf("after %v: the body holds %v (%v), want %v", after, at, ok, other)
		}

		m, ok := w.ProjectRecordedWalk(w.entities[0], SavedActorMotion{Entity: 1},
			func(id EntityID) uint32 { return uint32(id) }, func(uint32) bool { return true })
		word := func(at int) cell { return unpackCell(binary.LittleEndian.Uint16(m.Mover[at:])) }
		if !ok || word(0x80) != other || word(0x06) != entered || word(0x70) != left {
			t.Fatalf("after %v: the record (%v) names %v, %v and %v", after, ok, word(0x80), word(0x06), word(0x70))
		}
		loaded := cloneWorld(t, w)
		loaded.entities[0].clearStride()
		loaded.ImportRecordedWalks([]RecordedWalk{{Motion: m}})
		if loaded.entities[0].Stride != w.entities[0].Stride || !held(loaded) {
			t.Fatalf("after %v: the record gives the body %+v", after, loaded.entities[0].Stride)
		}
	}
}
