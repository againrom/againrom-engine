package sim

import (
	"fmt"
	"slices"
	"testing"
)

func inGame(t *testing.T, w *World, second bool) *World {
	t.Helper()
	if second {
		asSecondGame(t, w)
		wakeGroups(w)
	}
	return w
}

// R2-ENGINE-4980, AI-371, SESS-283: an order of the group tick meets a Group
// that has already chosen. R2-ENGINE-4980: a Group's own withdrawal closes its
// turn. R2-ENGINE-1262: a cast begun at step s lands at step s + c.
func TestTheStepRunsTheGroupTurnThenTheCommandsThenTheActors(t *testing.T) {
	for _, second := range []bool{false, true} {
		name := map[bool]string{false: "first game", true: "second game"}[second]
		t.Run(name+"/order on the group tick", func(t *testing.T) {
			self := withdrawalFighter(1, 2, 20, 20, 30)
			self.Withdraw = 30
			w := inGame(t, engWorld(t, engRel(t, [3]uint32{2, 3, 1}), self, withdrawalFighter(2, 3, 21, 20, 100)), second)
			w.tick = scriptPassPhase
			chosen := StepWithdrawalTraced(w, []Command{MoveTo(1, CellPoint{X: 20, Y: 40})})
			if len(chosen) != 1 || chosen[0].Before.TargetY == 40 {
				t.Fatalf("the Group chose after the order: %+v", chosen)
			}
			if e := w.entities[0]; !e.HasTarget || e.TargetX != 20 || e.TargetY != 40 {
				t.Fatalf("the order did not act after the Group: goal (%d,%d,%t)", e.TargetX, e.TargetY, e.HasTarget)
			}
		})
		withdrawal := func(t *testing.T, absent bool) {
			var ents []Entity
			for k := range int32(2) {
				e := withdrawalFighter(EntityID(1+k), 2, 20, 10+20*k, 30)
				e.Withdraw, e.Group = 30, uint32(1+k)
				ents = append(ents, e)
			}
			ents = append(ents, withdrawalFighter(3, 3, 21, 10, 100), withdrawalFighter(4, 3, 21, 30, 100))
			w := inGame(t, engWorld(t, engRel(t, [3]uint32{2, 3, 1}), ents...), second)
			for k := range int32(2) {
				if second {
					w.setROM2GroupForced(2, uint32(1+k), true)
				}
				w.runInstant(ScriptInstant{Op: ScriptInstantGroupOrder, Group: uint32(1 + k), HasGroup: true,
					Args: [scriptParams]int32{subCommandPatrol, 30, 10 + 20*k}})
				if !w.nativePatrol(int(k)) {
					t.Fatal("the fixture unit does not patrol")
				}
			}
			var obs withdrawalObs
			var arms []string
			actorStateRead = func(id EntityID, state uint8) {
				if state == actorStatePatrol {
					arms = append(arms, fmt.Sprintf("%d after %d", id, len(obs.decisions)))
				}
			}
			defer func() { actorStateRead = nil }()
			if absent {
				g := w.savedGroupFor(1)
				g.Members = slices.Insert(g.Members, 0, SavedGroupMember{Entity: 99, Bound: true})
			}
			w.tick = scriptPassPhase
			stepWorld(w, nil, nil, nil, &obs)
			want := []string{"1 after 0", "2 after 1"}
			// A patrol listed behind an absent member does not act.
			if absent {
				want = []string{"2 after 0"}
			}
			if !slices.Equal(arms, want) || len(obs.decisions) != len(want) {
				t.Fatalf("arms %q with %d withdrawals, want %q with as many", arms, len(obs.decisions), want)
			}
		}
		t.Run(name+"/withdrawal in the Group's own turn", func(t *testing.T) { withdrawal(t, false) })
		t.Run(name+"/a patrol behind an absent member", func(t *testing.T) { withdrawal(t, true) })
		t.Run(name+"/a cast lands its wind-up after the order", func(t *testing.T) {
			for at := range uint64(scriptCycle) {
				w := stepOrderWorld(t, second)
				w.tick = at
				wind := int(castWindupTicks(w.entities[0]))
				got := -1
				for k := 0; k <= wind+1 && got < 0; k++ {
					var cmds []Command
					if k == 0 {
						cmds = []Command{Cast(1, 1, SpellID(stepOrderHeal(second)))}
					}
					for _, ev := range stepRead(w, cmds) {
						if ev.Caster == 1 {
							got = k
						}
					}
				}
				if got != wind {
					t.Fatalf("a cast ordered at phase %d landed after %d steps, want %d", at, got, wind)
				}
			}
		})
		t.Run(name+"/a queued cast lands its wind-up after it begins", func(t *testing.T) { queuedCastsLandWhole(t, second) })
	}
	for _, killed := range []string{"nobody", "script target", "trap target"} {
		t.Run("a script cast waits for the next step/killed "+killed, func(t *testing.T) { scriptCastWaits(t, killed) })
	}
}

// queuedCastsLandWhole gives a fighting mage a cast order and then another at
// every distance: the first waits behind the strike, the second replaces it.
func queuedCastsLandWhole(t *testing.T, second bool) {
	queued := 0
	for first := range 12 {
		for gap := 1; gap < 12; gap++ {
			w := hsMelee(t, 0, 50)
			if second {
				asSecondGame(t, w)
				heal := hlHeal()
				heal.ID = stepOrderHeal(true)
				w.spells = []SpellRule{secondRow(heal)}
				e := &w.entities[0]
				e.KnownSpells, e.Humanoid, e.Book.State = 1<<heal.ID, true, BookPresent
				e.Book.Slots[heal.ID-1] = BookSpell{Range: 6, Defensive: 1, ManaCost: 10}
			}
			w.entities[1].HP = 1
			hsToSecondCharge(t, w, true)
			w.entities[0].Mana = 50
			wind := castWindupTicks(w.entities[0])
			order := []Command{Cast(1, 2, SpellID(stepOrderHeal(second)))}
			begun, landed := -1, 0
			for k := range 80 {
				var cmds []Command
				if k == first || k == first+gap {
					cmds = order
				}
				waited := w.entities[0].PendingOrder.IsCastRow()
				for _, ev := range StepObserved(w, cmds) {
					if ev.Caster != 1 {
						continue
					}
					if begun < 0 || k-begun != int(wind) {
						t.Fatalf("orders at %d and %d: begun at %d, landed at %d, wind-up %d", first, first+gap, begun, k, wind)
					}
					begun, landed = -1, landed+1
				}
				if c, ok := w.bookCastIndex(1); ok && begun < 0 && w.bookCasts[c].Phase == bookCharging {
					begun = k
					if waited || k != first && k != first+gap {
						queued++
					}
				}
			}
			if landed == 0 {
				t.Fatalf("orders at %d and %d: no cast landed", first, first+gap)
			}
		}
	}
	if queued == 0 {
		t.Fatal("no cast began from the queue")
	}
}

// scriptCastWaits steps a group tick on which the script casts while an older
// cast of a cell trap is pending. The script's cast never lands in that step,
// and a cast whose target the step killed leaves a form a LOAD can read.
func scriptCastWaits(t *testing.T, killed string) {
	w := stepOrderWorld(t, true)
	heal := uint8(stepOrderHeal(true))
	bolt := secondRow(SpellRule{ID: 1, School: 1, Damaging: true, TargetsUnit: true, DamageMin: 500, DamageMax: 500})
	w.spells = append(w.spells, bolt)
	trap := scriptCast{FromX: 4, FromY: 8, Spell: heal, Power: 20, Target: 2, AtUnit: true}
	var cmds []Command
	want := 1
	switch killed {
	case "script target":
		w.script.instants[0] = ScriptInstant{Op: ScriptInstantCastAtUnit, Unit: 4, HasUnit: true,
			Args: [scriptParams]int32{2, 2, int32(heal), 20}}
		trap.Spell, trap.Target, want = uint8(bolt.ID), 4, 0
	case "trap target":
		cmds = []Command{TerminalKill(2)}
	}
	w.tick, w.casts = scriptPassPhase, []scriptCast{trap}
	rep := StepReported(w, cmds)
	if i := indexOfEntity(w.entities, trap.Target); killed != "nobody" && i >= 0 && w.entities[i].Alive() {
		t.Fatalf("the step killed nobody: %+v", w.entities[i])
	}
	for _, ev := range rep.ScriptCasts {
		if killed != "script target" && ev.Spell != uint16(heal) {
			t.Fatalf("the script's cast landed in the step that made it: %+v", ev)
		}
	}
	if got := w.ScriptCasts(); len(got) != want {
		t.Fatalf("pending casts %+v, want %d", got, want)
	}
	back := worldRoundTripForTest(t, w)
	Step(w, nil)
	Step(back, nil)
	if w.Hash() != back.Hash() || len(w.casts) != 0 {
		t.Fatalf("the step after a LOAD parts, or left %+v", w.casts)
	}
}

func stepOrderHeal(second bool) uint16 {
	if second {
		return 24
	}
	return hlHeal().ID
}

// stepOrderWorld holds a player's mage and fighter, a computer mage beside a
// wounded friend, a computer fighter that withdraws, a sack, and a script that
// casts at a cell on every group tick.
func stepOrderWorld(t *testing.T, second bool) *World {
	t.Helper()
	heal, cloud := hlHeal(), areaCloud()
	heal.ManaCost, heal.ID = 3, stepOrderHeal(second)
	rows := []SpellRule{cloud, heal}
	if second {
		cloud.ID = 6 // Poison Cloud of the second game: a layer a new cloud replaces
		rows = []SpellRule{secondRow(cloud), secondRow(heal)}
	}
	mage := func(id EntityID, owner uint32, x, y int32) Entity {
		e := spMage(id, x, y, 30, 60, 60, 1<<heal.ID)
		e.Owner, e.Book.State, e.Humanoid = owner, BookPresent, true
		e.Book.Slots[heal.ID-1] = BookSpell{Range: 6, Defensive: 1, ManaCost: 3}
		return e
	}
	fighter := withdrawalFighter(2, SelfSlot, 4, 8, 60)
	wounded := withdrawalFighter(4, 7, 20, 21, 50)
	weak := withdrawalFighter(5, 7, 12, 12, 40)
	weak.Withdraw, weak.Group = 40, 2
	instants := []ScriptInstant{{Op: ScriptInstantCastAtCell, Args: [scriptParams]int32{2, 2, 12, 13, int32(cloud.ID), 20}}}
	triggers := []ScriptTrigger{{Instants: acts(0)}}
	build := NewScript
	if second {
		build = NewROM2Script
	}
	script, err := build(nil, instants, triggers)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewStockedSpelledWorld(31, Bounds{Width: 32, Height: 32}, ModeCanonical, Terrain{},
		[]Entity{mage(1, SelfSlot, 5, 5), fighter, mage(3, 7, 20, 20), wounded, weak}, script,
		engRel(t, [3]uint32{7, SelfSlot, 1}, [3]uint32{SelfSlot, 7, 1}), nil, nil, rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.RestoreCurrentPlayers([]SavedGroupPlayer{{ID: 91, Slot: 7}, {ID: 92, Slot: SelfSlot}},
		[]PlayerParticipant{{PlayerID: 91, Value: 1}, {PlayerID: 92, Value: 0}}, true); err != nil {
		t.Fatal(err)
	}
	if err := w.ReplaceGroundSacks([]Sack{{X: 6, Y: 9, Gold: 25}}); err != nil {
		t.Fatal(err)
	}
	wakeGroups(w)
	return w
}

// Two machines given the same orders agree at every step, and a LOAD at any
// step of three cycles goes on as if there had been none.
func TestTwoMachinesAndALoadAgreeAtEveryStep(t *testing.T) {
	for name, second := range map[string]bool{"first game": false, "second game": true} {
		t.Run(name, func(t *testing.T) {
			heal := SpellID(stepOrderHeal(second))
			const span, loads = 144, 3 * scriptCycle
			orders := map[int][]Command{
				3:   {MoveTo(1, CellPoint{X: 7, Y: 6})},
				6:   {PickUp(2, CellPoint{X: 6, Y: 9}), Cast(1, 1, heal)},
				52:  {Attack(2, 5), Cast(1, 2, heal)},
				70:  {MoveTo(2, CellPoint{X: 9, Y: 10})},
				86:  {GroupStance(2, OrderStandGround, 0), Cast(1, 1, heal)},
				102: {Attack(2, 5), MoveTo(1, CellPoint{X: 9, Y: 7})},
			}
			host, guest := stepOrderWorld(t, second), stepOrderWorld(t, second)
			var loaded []*World
			var casts, withdrawals int
			var script []uint64
			for k := range span {
				if k < loads {
					loaded = append(loaded, worldRoundTripForTest(t, host))
				}
				at := host.Tick()
				rep := StepReported(host, orders[k])
				withdrawals += len(StepWithdrawalTraced(guest, orders[k]))
				if host.Hash() != guest.Hash() {
					t.Fatalf("the two machines part at step %d", k)
				}
				for n, w := range loaded {
					Step(w, orders[k])
					if w.Hash() != host.Hash() {
						t.Fatalf("a LOAD before step %d parts at step %d", n, k)
					}
				}
				casts += len(rep.Casts)
				for range rep.ScriptCasts {
					script = append(script, at%scriptCycle)
				}
			}
			if host.Purse(SelfSlot) != 25 || casts == 0 || withdrawals == 0 || len(script) == 0 {
				t.Fatalf("the run is too thin: purse %d, casts %d, withdrawals %d, script casts %d",
					host.Purse(SelfSlot), casts, withdrawals, len(script))
			}
			// The caster the script builds in the group turn lands one step later.
			if slices.ContainsFunc(script, func(p uint64) bool { return p != scriptPassPhase+1 }) {
				t.Fatalf("script casts landed on phases %v, want %d", script, scriptPassPhase+1)
			}
		})
	}
}
