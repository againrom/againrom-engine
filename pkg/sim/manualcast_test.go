package sim

import "testing"

func manualCastWorld(t *testing.T) *World {
	t.Helper()
	e := spMage(1, 3, 3, 60, 1000, 1000, 1<<1|1<<26)
	e.Owner, e.AttackCharge, e.AttackRelax = 2, 8, 12
	return spWorld(t, 42, []SpellRule{
		{ID: 1, ManaCost: 5, MaxRange: 10, DamageMin: 4, DamageMax: 4, TargetsUnit: true, Damaging: true},
		{ID: 26, ManaCost: 7, MaxRange: 10},
	}, e, spEnt(2, 4, 3))
}

func TestManualCastPreemptsCurrentAction(t *testing.T) {
	for _, target := range []string{"unit", "cell"} {
		for _, action := range []string{"attack", "recovery", "turn", "move", "retreat", "pickup", "book-release"} {
			t.Run(target+"/"+action, func(t *testing.T) {
				w := manualCastWorld(t)
				e := &w.entities[0]
				switch action {
				case "attack":
					w.attachAttack(0, 2, AttackTargetUnit, false)
					e.AttackPhase, e.AttackCountdown = AttackCharging, 1
				case "recovery":
					e.CastWait = 200
				case "turn":
					e.DesiredFacing, e.TurnRemaining, e.TurnTotal = 128, 200, 200
				case "move":
					Step(w, []Command{{Kind: KindMoveTo, Entity: 1, X: 10, Y: 3}})
				case "retreat":
					Step(w, retreat1089(1))
				case "pickup":
					if !w.CompleteSackPickup(1) {
						t.Fatal("pickup completion refused")
					}
				case "book-release":
					// A different cast: the same one repeated runs on.
					if !w.beginBookCast(0, castAim{x: 5, y: 3, atCell: true}, 26, false) {
						t.Fatal("predecessor cast refused")
					}
					w.bookCasts[0].Remaining = 1
					e.clearTurn()
				}
				// A stale guard post must not become a walk-home order after casting.
				w.entities[0].PostX, w.entities[0].PostY = 1, 1
				cmd := spCast(1, 2, 1)
				if target == "cell" {
					cmd = Command{Kind: KindCastAt, Entity: 1, Spell: 26, X: 6, Y: 3}
				}
				beforeMana, beforeHP := w.entities[0].Mana, w.entities[1].HP
				if why := w.manualCastRefusal(cmd); why != "" {
					t.Fatalf("manual admission still refuses the busy actor: %s", why)
				}
				// A Teleport is presented on its admission tick (MAGIC-TELEPORT-371),
				// so the replacement tick carries the new cast's event and no other.
				// Behind a loaded strike the cast waits for progress zero.
				admitted := 0
				if target == "cell" && action != "attack" {
					admitted = 1
				}
				// The replaced action ends at the setter; the new cast begins after
				// the group pass and one installing step (AI-489, SESS-283).
				events := StepObserved(w, []Command{cmd})
				if action != "attack" {
					w.readStoredOrders()
					events = append(events, StepObserved(w, nil)...)
					if len(events) != 0 || len(w.bookCasts) != 0 {
						t.Fatalf("the installing step cast: events=%+v casts=%+v", events, w.bookCasts)
					}
					events = append(events, StepObserved(w, nil)...)
				}
				if len(events) != admitted || admitted == 1 && (events[0].Spell != 26 || events[0].ToX != 6 || events[0].ToY != 3) {
					t.Fatalf("old action released on replacement tick: %+v", events)
				}
				if action == "attack" {
					if !w.entities[0].HasAttackTarget || w.entities[0].AttackTarget != 2 || w.entities[0].PendingOrder.Kind == PendingNone || len(w.bookCasts) != 0 {
						t.Fatal("manual setter lost active fields before progress-zero dispatch")
					}
				} else if len(w.bookCasts) != 1 || w.bookCasts[0].AtCell != (target == "cell") ||
					w.entities[0].Mana != beforeMana || w.entities[1].HP != beforeHP {
					t.Fatalf("manual cast did not take over: casts=%+v actor=%+v", w.bookCasts, w.entities[0])
				}
				if w.entities[0].HasTarget || action != "attack" && w.entities[0].HasAttackTarget || w.entities[0].ActorState != actorStateAcquire {
					t.Fatal("old movement, attack or guard order survived")
				}
				back := retreatRoundTrip(t, w)
				casts := admitted
				for tick := 0; tick < 64; tick++ {
					casts += len(StepObserved(w, nil))
					Step(back, nil)
					if w.Hash() != back.Hash() {
						t.Fatalf("native reload diverged at tick %d", tick)
					}
				}
				cost := int32(5)
				if target == "cell" {
					cost = 7
					if w.entities[0].X != 6 || w.entities[0].Y != 3 {
						t.Fatalf("Teleport did not stay at its destination: %+v", w.entities[0])
					}
				}
				if casts != 1 || w.entities[0].Mana != beforeMana-cost {
					t.Fatalf("casts=%d mana=%d want%d", casts, w.entities[0].Mana, beforeMana-cost)
				}
			})
		}
	}
}

func TestManualCastInterruptsReservedScroll(t *testing.T) {
	for _, stage := range []string{"approach", "charge", "release"} {
		t.Run(stage, func(t *testing.T) {
			w := scrollWorld1090(t, 12, 2)
			w.entities[0].Owner = 2
			w.entities[0].Mana, w.entities[0].MaxMana, w.entities[0].Mind = 100, 100, 60
			w.entities[0].KnownSpells = 1 << 26
			w.spells = append(w.spells, SpellRule{ID: 26, ManaCost: 7, MaxRange: 10})
			Step(w, []Command{{Kind: KindUseScroll, Entity: 1, X: 2}})
			if len(w.scrollCasts) != 1 {
				t.Fatal("scroll not reserved")
			}
			if stage != "approach" {
				for tick := 0; tick < 200 && !w.scrollCasts[0].Started; tick++ {
					Step(w, nil)
				}
				if !w.scrollCasts[0].Started {
					t.Fatal("scroll did not start")
				}
				if stage == "release" {
					w.scrollCasts[0].Remaining = 1
					w.entities[0].clearTurn()
				}
			}
			// The replacing Teleport's own admission event is the one event.
			// It is admitted after the group pass and one installing step.
			events := StepObserved(w, []Command{{Kind: KindCastAt, Entity: 1, Spell: 26, X: 4, Y: 4}})
			w.readStoredOrders()
			events = append(append(events, StepObserved(w, nil)...), StepObserved(w, nil)...)
			if len(events) != 1 || events[0].ToX != 4 || events[0].ToY != 4 {
				t.Fatalf("cancelled scroll applied: %+v", events)
			}
			if len(w.scrollCasts) != 0 || len(w.carried[0]) != 1 || w.carried[0][0].Count != 2 || len(w.bookCasts) != 1 {
				t.Fatalf("scroll refund or manual admission failed: casts=%+v stock=%+v", w.scrollCasts, w.carried[0])
			}
			back := retreatRoundTrip(t, w)
			for tick := 0; tick < 64; tick++ {
				Step(w, nil)
				Step(back, nil)
				if w.Hash() != back.Hash() {
					t.Fatal("refunded scroll continuation differs after reload")
				}
			}
			if w.entities[0].X != 4 || w.entities[0].Y != 4 || w.entities[0].Mana != 93 || w.carried[0][0].Count != 2 {
				t.Fatal("manual Teleport did not replace the scroll exactly once")
			}
		})
	}
}

// A first-game manual Teleport given during an imported crossing waits for the
// crossing to reach its centre, then teleports (MOVE-199).
func TestManualTeleportWaitsForAnImportedCrossing(t *testing.T) {
	w := importedRelocationWorld1115(t)
	Step(w, []Command{{Kind: KindCastAt, Entity: 1, Spell: 26, X: 7, Y: 5}})
	if len(w.bookCasts) != 0 || !w.motionFor(1).Active || !w.motionFor(1).Current {
		t.Fatal("the manual cast ended the imported crossing")
	}
	back := retreatRoundTrip(t, w)
	for tick := 0; tick < 64; tick++ {
		Step(w, nil)
		Step(back, nil)
		if w.Hash() != back.Hash() {
			t.Fatalf("imported continuation diverged after reload at %d", tick)
		}
	}
	if w.entities[0].X != 7 || w.entities[0].Y != 5 {
		t.Fatal("imported caster did not teleport")
	}
}

func TestInvalidManualCastPreservesCurrentAction(t *testing.T) {
	for _, bad := range []string{"mana", "unknown", "bounds", "off-map"} {
		t.Run(bad, func(t *testing.T) {
			w := manualCastWorld(t)
			if !w.beginBookCast(0, castAim{target: 2}, 1, false) {
				t.Fatal("predecessor refused")
			}
			cmd := Command{Kind: KindCastAt, Entity: 1, Spell: 26, X: 6, Y: 3}
			switch bad {
			case "mana":
				w.entities[0].Mana = 5
			case "unknown":
				cmd.Spell = 29
			case "bounds":
				cmd.X = -1
			case "off-map":
				w.entities[0].OffMap = true
			}
			back := retreatRoundTrip(t, w)
			stepRead(w, []Command{cmd})
			Step(back, nil)
			if w.Hash() != back.Hash() {
				t.Fatal("invalid manual cast changed its predecessor")
			}
		})
	}
}

// A manual cast in reach or a cast approach given while a loaded step is
// between cells leaves the step running to its centre in both games, as a walk
// order does: no cast path zeroes the step counter (MOVE-199, R2-ENGINE-541).
// The cast in reach waits as a pending row.
func TestManualCastLeavesALoadedStepToItsCentre(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   CellPoint
		game ScriptDialect
	}{
		{"in reach", CellPoint{X: 6, Y: 3}, ScriptROM1},
		{"approach", CellPoint{X: 15, Y: 15}, ScriptROM1},
		{"second game in reach", CellPoint{X: 6, Y: 3}, ScriptROM2},
		{"second game approach", CellPoint{X: 15, Y: 15}, ScriptROM2},
	} {
		w := manualCastWorld(t)
		w.game = newGameProfile(tc.game)
		w.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{{Entity: 1, Current: true, Active: true,
			Position: SavedActorPosition{Cell: 0x0303, PackedCell: 0x0303, FineX: 160, FineY: 128}}}}
		admitted := w.beginManualCast(0, CastAt(1, 26, tc.at), false)
		m := w.motionFor(1)
		if kept := m.Current && m.Active; !admitted || !kept {
			t.Errorf("%s: admitted %v, step kept %v, issue %q", tc.name, admitted, kept, m.Issue)
		}
		if tc.at.X == 6 && !w.entities[0].PendingOrder.IsCastRow() {
			t.Errorf("%s: the cast does not wait for the step: %+v", tc.name, w.entities[0].PendingOrder)
		}
	}
}
