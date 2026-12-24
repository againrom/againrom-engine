package game

import (
	"encoding/binary"
	"fmt"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// refusedCastBook is caster 1's cast record, if it holds one.
func refusedCastBook(w *sim.World) (sim.BookContinuation, bool) {
	for _, c := range w.Actions().Books {
		if c.Caster == 1 {
			return c, true
		}
	}
	return sim.BookContinuation{}, false
}

func castOrderEntity(w *sim.World, id sim.EntityID) sim.Entity {
	e, _ := w.Entity(id)
	return e
}

// A player's cast whose way is closed keeps its order in both games: the
// caster asks again at the group passes, through a SAVE and a LOAD, casts once
// the way opens or the target walks into range, and another order ends it
// (AI-1296, R2-ENGINE-3687, R2-ENGINE-543).
func TestACastBehindAClosedPassageIsCastOnceItOpens(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, tc := range []struct{ cell, enemy, wall bool }{{}, {cell: true}, {enemy: true}, {wall: true}} {
			cell := tc.cell
			t.Run(fmt.Sprintf("second=%v/cell=%v/enemy in reach=%v/wall=%v", second, cell, tc.enemy, tc.wall), func(t *testing.T) {
				f := castOrderFront(t)
				actors := f.live.world.Entities()
				actors[1].X = 25
				// Eight bodies or eight closed cells stand around the caster.
				b := f.live.world.Bounds()
				ground := make([]byte, b.Width*b.Height)
				id := sim.EntityID(3)
				for y := int32(9); y <= 11; y++ {
					for x := int32(9); x <= 11; x++ {
						if tc.wall && (x != 10 || y != 10) {
							ground[y*b.Width+x] = 1
						} else if x != 10 || y != 10 {
							body := actors[1]
							body.ID, body.X, body.Y = id, x, y
							actors = append(actors, body)
							id++
						}
					}
				}
				var rel sim.Relations
				if tc.enemy {
					actors[2].Owner, actors[2].HP, actors[2].MaxHP = 2, 3000, 3000
					actors[0].AttackCharge, actors[0].AttackRelax, actors[0].Reach, actors[0].DamageBase, actors[0].AlwaysHits = 20, 9, 4, 1, true
					// A mage strikes unasked only from a reach of 2 or more.
					rel.Set(1, 2, 1)
					rel.Set(2, 1, 1)
				}
				var script *sim.Script
				if second {
					var err error
					if script, err = sim.NewROM2Script(nil, nil, nil); err != nil {
						t.Fatal(err)
					}
				}
				w, err := sim.NewStockedSpelledWorld(1, b, sim.ModeCanonical, sim.Terrain{Block: ground}, actors, script, rel, nil, nil, mapload.SpellRules(f.Table))
				if err != nil {
					t.Fatal(err)
				}
				if !second {
					// A first-game LOAD makes the session timer and the Player's Diary
					// where the file has none.
					w.ConstructSessionHead()
					w.SetDiaryUnits(f.Table.Units.Len(), nil)
				}
				f.live.world, f.live.mission.state.World = w, w
				command, state, spell := sim.Cast(1, 2, 6), uint32(0xd), uint16(6)
				if cell {
					command, state, spell = sim.CastAt(1, 3, sim.CellPoint{X: 25, Y: 10}), 0xe, 3
				}
				worlds := []*sim.World{w}
				struck := false
				step := func(cmds ...sim.Command) bool {
					cast := false
					for i, world := range worlds {
						for _, ev := range sim.StepObserved(world, cmds) {
							cast = cast || i == 0 && ev.Caster == 1 && ev.AtCell == cell
						}
					}
					struck = struck || castOrderEntity(w, 3).HP < 3000
					if len(worlds) == 2 && worlds[0].Hash() != worlds[1].Hash() {
						t.Fatal("the loaded world went another way")
					}
					return cast
				}
				step(command)
				refused := func() bool {
					c, ok := refusedCastBook(w)
					if !ok && !castOrderEntity(w, 1).PendingOrder.IsCastRow() {
						t.Fatal("the closed passage ended the cast order")
					}
					return c.Phase == sim.BookPhaseRefused
				}
				for tick := 0; !refused(); tick++ {
					if tick == 200 {
						t.Fatal("the way was never refused")
					}
					step()
				}
				if !second {
					raw, doc, actions := saveCurrentEffect(t, f)
					r := castOrderRecord(t, doc, actions, 1)
					order := savedRecordRawForTest(t, r, "U158")
					if got := binary.LittleEndian.Uint32(savedRecordRawForTest(t, r, "U50")); got != state || order[8] != 0 && !(tc.enemy && order[8] == 6) || binary.LittleEndian.Uint32(order[0x30:]) == 0 {
						t.Fatalf("saved command state %#x, pending kind %d, Spell %#x; want %#x, 0 and a Spell", got, order[8], order[0x30:0x34], state)
					}
					// The words alone, as a file of the original has them.
					fresh, err := sim.NewStockedSpelledWorld(1, b, sim.ModeCanonical, sim.Terrain{Block: ground}, actors, nil, rel, nil, nil, mapload.SpellRules(f.Table))
					if err != nil {
						t.Fatal(err)
					}
					words := &SnapshotSAVDocument{Document: &doc}
					for _, b := range actions.Bindings {
						if !b.Structure && !b.Missing && b.Object != 0 {
							words.Actors = append(words.Actors, SnapshotSAVActor{EntityID: b.ID, ObjectIndex: b.Object})
						}
					}
					if err := importSavedActorActions(&Mission{World: fresh}, words); err != nil {
						t.Fatal(err)
					}
					c, ok := refusedCastBook(fresh)
					if order[8] == 0 {
						// A pending kind 0 is an order the next group pass reads.
						p := castOrderEntity(fresh, 1).PendingOrder
						ok, c = p.Stored && p.IsCastRow() && p.Spell == spell, sim.BookContinuation{Phase: sim.BookPhaseRefused, AtCell: p.Kind == sim.PendingCellCast, X: p.X, Target: p.Target}
					}
					if !ok || c.Phase != sim.BookPhaseRefused || c.AtCell != cell || cell && c.X != 25 || !cell && c.Target != 2 {
						t.Fatalf("the saved words alone gave the cast %+v, %v", c, ok)
					}
					worlds = append(worlds, openCurrentEffectSave(t, f, raw).live.world)
				}
				// The second game's pass follows the casts of its tick, so a
				// refusal and the next walk can share one tick.
				again := 0
				for was, tick := false, 0; tick < 100; tick++ {
					if step() {
						t.Fatal("the cast was released through the closed passage")
					}
					refused()
					walks := castOrderEntity(w, 1).HasTarget
					if walks && !was {
						again++
					}
					was = walks
				}
				// A wall refuses the walk within its tick, so no tick shows it.
				if again < 2 && !tc.wall {
					t.Fatalf("the caster asked %d times in 100 ticks, want at least 2", again)
				}
				if tc.enemy && !struck {
					t.Fatal("the caster left the enemy in his reach alone")
				}
				form, err := w.MarshalBinary()
				if err != nil {
					t.Fatal(err)
				}
				var moved sim.World
				if err := moved.UnmarshalBinary(form); err != nil {
					t.Fatal(err)
				}
				sim.Step(&moved, []sim.Command{sim.MoveTo(1, sim.CellPoint{X: 10, Y: 14})})
				if c, ok := refusedCastBook(&moved); ok {
					t.Fatalf("a move order left the cast %+v", c)
				}
				// The bodies on the caster's east side walk off.
				var open []sim.Command
				for _, e := range w.Entities() {
					if e.ID > 2 && e.X == 11 {
						open = append(open, sim.MoveTo(e.ID, sim.CellPoint{X: 14, Y: e.Y + 12}))
					}
				}
				if tc.wall {
					open = append(open, sim.MoveTo(2, sim.CellPoint{X: 13, Y: 10}))
				}
				landed := step(open...)
				for tick := 0; tick < 600 && !landed; tick++ {
					landed = step()
				}
				if !landed {
					t.Fatal("the open passage brought no cast")
				}
			})
		}
	}
}
