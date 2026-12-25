package game

import (
	"fmt"
	"testing"

	"againrom/pkg/sim"
)

func orderFixtureUnit(id sim.EntityID, x int32) sim.Entity {
	return sim.Entity{ID: id, X: x, Y: 14, HP: 50, MaxHP: 50, Class: 35, TypeID: 0x41, Owner: sim.SelfSlot, TokenSize: 1, Speed: 10, RotationSpeed: 6, Capacity: 100}
}

// A unit the client walks, then orders at a target that is gone, ends where
// the same walk without that order ends; so does a SAVE made after the order
// and loaded cold (AI-1018, AI-521, R2-ENGINE-2313).
func TestTheClientOrderAtAGoneTargetLeavesTheWalk(t *testing.T) {
	walks := map[string]func(*mapWorld){
		"move":  func(mw *mapWorld) { mw.enqueue(101, 14, 22) },
		"swarm": func(mw *mapWorld) { mw.march(101, false, 14, 22) },
	}
	for _, second := range []bool{false, true} {
		for name, walk := range walks {
			t.Run(fmt.Sprint(name, " second ", second), func(t *testing.T) {
				for _, gone := range []bool{false, true} {
					f := corpseDecayedFixtureFront(t, second, orderFixtureUnit(101, 14))
					mw := f.live
					walk(mw)
					for range 60 {
						mw.tick()
					}
					if e, _ := mw.world.Entity(101); e.Y == 14 || e.Y == 22 {
						t.Fatalf("fixture: unit 101 at (%d,%d) is not on its way", e.X, e.Y)
					}
					if gone {
						mw.strike(101, 9999)
					}
					mw.tick()
					_, cold, err := exportAndReloadCorpseSAV(t, f, second, nil)
					if err != nil {
						t.Fatal(err)
					}
					for range 600 {
						mw.tick()
						sim.Step(cold.live.world, nil)
					}
					for what, w := range map[string]*sim.World{"live": mw.world, "loaded": cold.live.world} {
						if e, _ := w.Entity(101); e.X != 14 || e.Y != 22 {
							t.Errorf("%s, gone order %v: unit 101 ends at (%d,%d), want (14,22)", what, gone, e.X, e.Y)
						}
					}
				}
			})
		}
	}
}

// A SAVE made while units turn and claim their next tile loads into the same
// walk.
func TestASaveInTheTurnLoadsTheSameWalk(t *testing.T) {
	motion := func(w *sim.World) (out string) {
		for _, e := range w.Entities() {
			out += fmt.Sprintln(e.ID, e.X, e.Y, e.Transit, e.Facing, e.DesiredFacing, e.HasTarget, e.TargetX, e.TargetY, e.Walk)
		}
		return out
	}
	for _, second := range []bool{false, true} {
		turning := 0
		for _, side := range []uint8{1, 2} {
			for _, at := range []int{1, 7, 16} {
				big := orderFixtureUnit(101, 14)
				big.TokenSize = side
				f := corpseDecayedFixtureFront(t, second, big, orderFixtureUnit(102, 17))
				w := f.live.world
				sim.Step(w, []sim.Command{sim.GroupMoveTo(101, sim.CellPoint{X: 14, Y: 20}, 1), sim.GroupMoveTo(102, sim.CellPoint{X: 11, Y: 15}, 2)})
				for range at {
					sim.Step(w, nil)
				}
				if e, _ := w.Entity(101); e.Turning() && e.Walk.Listed {
					turning++
				}
				_, cold, err := exportAndReloadCorpseSAV(t, f, second, nil)
				if err != nil {
					t.Fatal(err)
				}
				for n := range 150 {
					if a, b := motion(w), motion(cold.live.world); a != b {
						t.Fatalf("second game %v, side %d, saved at %d, %d ticks later:\n%s\nloaded\n%s", second, side, at, n, a, b)
					}
					sim.Step(w, nil)
					sim.Step(cold.live.world, nil)
				}
			}
		}
		if turning == 0 {
			t.Error("fixture: no SAVE fell in a turn")
		}
	}
}

// A fallen first unit of a press is skipped; one in the dead state ends it. The
// walk of the unit map meets 102 before 101 (AI-1828).
func TestTheClientPressSkipsAFallenFirstUnit(t *testing.T) {
	for _, second := range []bool{false, true} {
		for damage, want := range map[int32]bool{0: true, 50: true, 59: true, 60: false} {
			f := corpseDecayedFixtureFront(t, second, orderFixtureUnit(101, 14), orderFixtureUnit(102, 16))
			mw := f.live
			if damage > 0 {
				sim.Step(mw.world, []sim.Command{sim.Damage(102, damage)})
			}
			mw.tick()
			mw.enqueue(101, 14, 22)
			mw.enqueue(102, 14, 22)
			mw.tick()
			if e, _ := mw.world.Entity(101); e.HasTarget != want {
				first, _ := mw.world.Entity(102)
				t.Errorf("second game %v, first unit HP %d: unit 101 ordered %v, want %v", second, first.HP, e.HasTarget, want)
			}
		}
	}
}

// The client gives each press at a target its own tag, the two units of one
// press one tag, through every order that names one.
func TestEachPressAtATargetHasItsOwnTag(t *testing.T) {
	f := corpseDecayedFixtureFront(t, false, orderFixtureUnit(101, 14), orderFixtureUnit(102, 16))
	mw := f.live
	for name, order := range map[string]func(entity uint32){
		"attack": func(e uint32) { mw.strike(e, 103) },
		"cast":   func(e uint32) { mw.castAt(e, 103, 1) },
	} {
		mw.pending = nil
		for _, e := range []uint32{101, 102, 101, 102} {
			order(e)
		}
		q := mw.pending
		if len(q) != 4 || q[0].Group == 0 || q[0].Group != q[1].Group || q[2].Group != q[3].Group || q[0].Group == q[2].Group {
			t.Errorf("%s: the queue holds %+v", name, q)
		}
	}
}
