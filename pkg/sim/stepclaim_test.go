package sim

import (
	"encoding/binary"
	"testing"
)

func claimWorld(t *testing.T, side uint8) *World {
	e := engFighter(1, 1, 5, 5)
	e.TokenSize = side
	e.HasTarget, e.TargetX, e.TargetY = true, 9, 5
	return engWorld(t, engRel(t), e)
}

// A live and a loaded walker answer one predicate and count alike.
func TestAStepClaimAnswersAlikeLiveAndLoaded(t *testing.T) {
	for _, side := range []uint8{1, 2} {
		for _, words := range [][2]cell{{{6, 5}}, {{6, 5}, {5, 5}}, {{4, 4}, {6, 6}}} {
			var packed [2]uint16
			var live [2]stepClaim
			for k, c := range words {
				if c == (cell{}) {
					continue
				}
				packed[k] = uint16(c.y)<<8 | uint16(c.x)
				lw := claimWorld(t, side)
				lw.entities[0].Walk = WalkRefresh{Listed: true, NextX: c.x, NextY: c.y}
				live[k] = lw.claimOf(0)
			}
			w := claimWorld(t, side)
			var m SavedActorMotion
			m.Entity, m.Current, m.Active = 1, true, true
			binary.LittleEndian.PutUint16(m.Mover[0x80:], packed[0])
			binary.LittleEndian.PutUint16(m.Mover[0xa6:], packed[1])
			w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{m}}
			loaded := w.claimOf(0)
			for y := int32(0); y < 12; y++ {
				for x := int32(0); x < 12; x++ {
					want := live[0].covers(1, x, y) || live[1].covers(1, x, y)
					if got := loaded.covers(1, x, y); got != want {
						t.Fatalf("side %d words %v: loaded covers (%d,%d) = %v, live %v", side, words, x, y, got, want)
					}
					if got := w.motionReserves(&w.savedMotion.Motions[0], x, y); got != want {
						t.Fatalf("side %d words %v: motionReserves (%d,%d) = %v, live %v", side, words, x, y, got, want)
					}
				}
			}
			liveCount, loadedCount := newRouteScratch(w), newRouteScratch(w)
			for i := range liveCount.occ {
				liveCount.occ[i], loadedCount.occ[i] = 0, 0
			}
			liveCount.addClaim(w, live[0], 1)
			liveCount.addClaim(w, live[1], 1)
			loadedCount.addClaim(w, loaded, 1)
			for i := range liveCount.occ {
				if liveCount.occ[i] > 1 {
					liveCount.occ[i] = 1
				}
				if liveCount.occ[i] != loadedCount.occ[i] {
					t.Fatalf("side %d words %v: count %d live %d loaded %d", side, words, i, liveCount.occ[i], loadedCount.occ[i])
				}
			}
			loadedCount.addClaim(w, loaded, -1)
			for i, n := range loadedCount.occ {
				if n != 0 {
					t.Fatalf("side %d words %v: count %d left %d after the claim is removed", side, words, i, n)
				}
			}
			var back [MoverLen]byte
			for k := range loaded.at {
				if loaded.held&(1<<k) != 0 {
					c := loaded.at[k]
					binary.LittleEndian.PutUint16(back[map[int]int{0: 0x80, 1: 0xa6}[k]:], uint16(c.y)<<8|uint16(c.x))
				}
			}
			var want [MoverLen]byte
			binary.LittleEndian.PutUint16(want[0x80:], packed[0])
			binary.LittleEndian.PutUint16(want[0xa6:], packed[1])
			if back != want {
				t.Fatalf("side %d words %v: words do not come back byte for byte", side, words)
			}
		}
	}
}

// A walker with a listed step and the same walker loaded mid-step hold one
// claim, one listed step and one answer to who owns a cell, and the saved
// words come back as they were.
func TestAStepClaimOneRecordLiveAndLoaded(t *testing.T) {
	for _, side := range []uint8{1, 2} {
		live := claimWorld(t, side)
		live.entities[0].Walk.list(cell{x: 6, y: 5})
		want := live.claimOf(0)
		m, err := live.ProjectMotion(live.entities[0], SavedActorMotion{Entity: 1}, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := moverClaimWords(&m.Mover); got != [2]uint16{5<<8 | 6, 0} {
			t.Fatalf("side %d: saved words %v", side, got)
		}
		saved := m.Mover
		m.Current, m.Active = true, true
		loaded := claimWorld(t, side)
		loaded.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{m}}
		if got := loaded.claimOf(0); got != want {
			t.Fatalf("side %d: loaded claim %+v, live %+v", side, got, want)
		}
		for y := int32(0); y < 12; y++ {
			for x := int32(0); x < 12; x++ {
				if a, b := live.claimOf(0).covers(1, x, y), loaded.motionReserves(&loaded.savedMotion.Motions[0], x, y); a != b {
					t.Fatalf("side %d: owner of (%d,%d) live %v loaded %v", side, x, y, a, b)
				}
			}
		}
		loaded.savedMotion.Motions[0].Current, loaded.savedMotion.Motions[0].Active = false, false
		loaded.routes[0] = []cell{{x: 6, y: 5}}
		s := newRouteScratch(loaded)
		s.occupy(loaded)
		loaded.listSavedClaim(s, 0, &loaded.savedMotion.Motions[0])
		if a, b := loaded.entities[0].Walk, live.entities[0].Walk; a != b {
			t.Fatalf("side %d: listed step %+v, live %+v", side, a, b)
		}
		if got := loaded.claimOf(0); got != want {
			t.Fatalf("side %d: claim after the handoff %+v, live %+v", side, got, want)
		}
		if loaded.savedMotion.Motions[0].Mover != saved {
			t.Fatalf("side %d: saved words changed", side)
		}
	}
}
