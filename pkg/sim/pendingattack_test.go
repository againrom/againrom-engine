package sim

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
)

func pendingPair(t *testing.T) *World {
	t.Helper()
	w := lcPlayerWorld(t, lcVictim(3, 2, 24, 21), lcVictim(4, 2, 23, 21))
	Step(w, []Command{Attack(1, 3)})
	e := laEnt(t, w, 1)
	if e.AttackTarget != 2 || !e.HasPendingAttackTarget || e.PendingAttackTarget != 3 {
		t.Fatalf("missing active/requested pair: %+v", e)
	}
	return w
}

func TestPendingAttackLastAcceptedCommandWins(t *testing.T) {
	for _, tc := range []struct {
		name     string
		commands []Command
		pending  EntityID
		present  bool
	}{
		{"repeat requested", []Command{Attack(1, 3), Attack(1, 3)}, 3, true},
		{"return active", []Command{Attack(1, 2)}, 0, false},
		{"third target", []Command{Attack(1, 4)}, 4, true},
		{"invalid target preserves accepted", []Command{Attack(1, 99)}, 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := pendingPair(t)
			control := worldRoundTripForTest(t, w)
			Step(control, nil)
			Step(w, tc.commands)
			e, c := laEnt(t, w, 1), laEnt(t, control, 1)
			if e.AttackTarget != 2 || e.AttackPhase != c.AttackPhase || e.AttackCountdown != c.AttackCountdown || e.HasPendingAttackTarget != tc.present || e.PendingAttackTarget != tc.pending {
				t.Fatalf("last command changed cycle or requested target: %+v", e)
			}
			for range 180 {
				Step(w, nil)
			}
			if tc.present && laEnt(t, w, tc.pending).HP >= 200 {
				t.Fatal("accepted requested victim was never struck")
			}
			if !tc.present && laEnt(t, w, 3).HP != 200 {
				t.Fatal("return to active revived the old request")
			}
		})
	}
}

func TestPendingAttackLaterOrderCancelsRequestedVictim(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command Command
	}{
		{"move", MoveTo(1, CellPoint{X: 17, Y: 20})},
		{"Defend", GroupDefend(1, 4, 1)},
		{"Patrol", GroupPatrolTo(1, CellPoint{X: 17, Y: 20}, 1)},
		{"use", UseStructure(1, 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := pendingPair(t)
			if tc.name == "use" {
				w.structures = []Structure{{ID: 0, Col: 14, Row: 20, MaxHealth: 1, Width: 1, Height: 1, Kind: 28, Attach: 1, Blocking: 1}}
				w.rebuildStructureSlots()
			}
			Step(w, []Command{tc.command})
			if e := laEnt(t, w, 1); e.HasPendingAttackTarget || e.AttackTarget != 2 || e.AttackPhase == AttackReady {
				t.Fatalf("later order lost active cycle or retained request: %+v", e)
			}
			if _, err := w.MarshalBinary(); err != nil {
				t.Fatal("later command left incompatible state", err)
			}
			for range 140 {
				Step(w, nil)
				e := laEnt(t, w, 1)
				// The patrol's and the defender's own pick queues the nearest
				// enemy, never the cancelled one.
				if e.HasPendingAttackTarget && (tc.name != "Patrol" && tc.name != "Defend" || e.PendingAttackTarget == 3) {
					t.Fatalf("cancelled request revived: %+v", e)
				}
			}
		})
	}
}

func TestPendingAttackVetoCancelsAcceptedRequest(t *testing.T) {
	w := pendingPair(t)
	w.entities[indexOfEntity(w.entities, 1)].Reach = 1
	w.entities[indexOfEntity(w.entities, 4)].Domain = DomainAir
	if !w.targetVetoed(indexOfEntity(w.entities, 1), indexOfEntity(w.entities, 4)) {
		t.Fatal("fixture did not reach preference veto")
	}
	Step(w, []Command{Attack(1, 4)})
	e := laEnt(t, w, 1)
	if e.HasPendingAttackTarget || e.HasAttackTarget || e.AttackPhase != AttackReady || e.ActorState != actorStateAcquire {
		t.Fatal("veto revived the accepted request or retained the replaced primary action")
	}
	if _, err := w.MarshalBinary(); err != nil {
		t.Fatal(err)
	}
}

func TestPendingAttackRepeatedSavedEngagementKeepsThePair(t *testing.T) {
	w := lcBuild(t, SelfSlot, true, orderNone, lcVictim(3, 2, 24, 21))
	Step(w, []Command{Attack(1, 3)})
	cold := worldRoundTripForTest(t, w)
	control := worldRoundTripForTest(t, w)
	control.entities[indexOfEntity(control.entities, 1)].clearPendingAttack()
	oldApplied, reissued := false, false
	for range 180 {
		Step(w, nil)
		Step(cold, nil)
		Step(control, nil)
		if w.Hash() != cold.Hash() {
			t.Fatal("saved engagement changed after cold LOAD")
		}
		if e := laEnt(t, w, 1); e.HasPendingAttackTarget {
			c := laEnt(t, control, 1)
			if e.AttackTarget != 2 || e.AttackPhase != c.AttackPhase || e.AttackCountdown != c.AttackCountdown {
				t.Fatal("state3 reissue changed the running cycle")
			}
			if w.savedOrder(1).Raw[8] == 5 {
				reissued = true
			}
		}
		if !oldApplied && laEnt(t, w, 2).HP != 200 {
			if laEnt(t, w, 2).HP != 195 || laEnt(t, w, 3).HP != 200 {
				t.Fatal("saved state3 replaced the loaded victim")
			}
			oldApplied = true
		}
		if laEnt(t, w, 3).HP != 200 {
			if !oldApplied || !reissued || laEnt(t, w, 2).HP != 195 || laEnt(t, w, 3).HP != 195 {
				t.Fatal("saved state3 did not take the requested victim after recovery")
			}
			return
		}
	}
	t.Fatal("repeated saved engagement lost the request")
}

// A victim any writer chooses during a strike waits for its end; pending 6
// then turns to it where 5 walks. The hash carries the queued victim and not
// the last one struck, which no tick reads. The second game's row keeps the
// replacement of its own writers.
func TestAnyVictimChosenDuringAStrikeWaits(t *testing.T) {
	for _, stands := range []bool{false, true} {
		w := lcPlayerWorld(t, lcVictim(3, 2, 28, 20))
		w.entities[0].ActorState = actorStateAcquire
		if !stands && !w.orderAttack(0, 3) || stands && !w.orderAcquire(0, 3) {
			t.Fatal("the choice was refused")
		}
		if e := laEnt(t, w, 1); e.AttackTarget != 2 || e.AttackPhase != AttackCharging || e.PendingAttackTarget != 3 || (e.PendingAttackRow == QueuedTurns) != stands || e.AcquirePursuit {
			t.Fatalf("stands=%v: the choice did not wait: %+v", stands, e)
		}
		peer := worldRoundTripForTest(t, w)
		if peer.SetStruckVictims(nil); peer.Hash() != w.Hash() {
			t.Fatal("the last struck victim is in the hash")
		}
		lost := worldRoundTripForTest(t, w)
		if lost.entities[0].clearPendingAttack(); lost.Hash() == w.Hash() {
			t.Fatal("the queued victim is not in the hash")
		}
		for k := 0; k < 200 && laEnt(t, w, 1).HasPendingAttackTarget; k++ {
			Step(w, nil)
			Step(peer, nil)
		}
		e := laEnt(t, w, 1)
		if laEnt(t, w, 2).HP != 195 || e.AttackTarget != 3 || e.AcquirePursuit != stands || e.HasTarget == stands || peer.Hash() != w.Hash() {
			t.Fatalf("stands=%v: after the strike on 2 (hp %d): %+v", stands, laEnt(t, w, 2).HP, e)
		}
		if id, _, ok := w.ActiveVictim(e); !ok || id != 2 {
			t.Fatalf("the active victim is %v/%d before a strike on the new one, want 2", ok, id)
		}
	}
	w := lcPlayerWorld(t, lcVictim(3, 2, 23, 21))
	w.game.orders.queuedVictim = queuedVictimReordered
	if !w.orderAttack(0, 3) || w.entities[0].AttackTarget != 3 || w.entities[0].HasPendingAttackTarget {
		t.Fatal("a profile without the queued victim queued its own writer's choice")
	}
	unitChosenDuringAStrikeAtABuilding(t)
	checkReadsTheOrdersVictim(t)
	castDrawnAtAnotherVictimWaits(t)
}

// Every writer of a unit victim leaves a strike at a building its kind, and
// each state reads back, whether the building shares a unit's number or not.
func unitChosenDuringAStrikeAtABuilding(t *testing.T) {
	t.Helper()
	choose := func(c Command) func(w *World) { return func(w *World) { Step(w, []Command{c}) } }
	for name, write := range map[string]func(w *World){
		"acquire":       func(w *World) { w.orderAcquire(0, 3) },
		"idle":          func(w *World) { w.idlePick(0, 3) },
		"attack":        choose(Attack(1, 3)),
		"Defend":        choose(GroupDefend(1, 4, 7)),
		"Retreat":       choose(GroupRetreat(1, SelfSlot, 7)),
		"Swarm":         choose(GroupSwarmTo(1, CellPoint{X: 22, Y: 22}, 7)),
		"Patrol":        choose(GroupPatrolTo(1, CellPoint{X: 22, Y: 22}, 7)),
		"Stand Ground":  choose(GroupStance(1, int32(orderStandGround), 7)),
		"script Attack": func(w *World) { w.runInstant(lcGroupOrder(7, 3, subCommandAttack)) },
	} {
		for _, id := range []StructureID{1, 3, 40} {
			archer := lcArcher(1, SelfSlot, 20, 20)
			archer.Group = 7
			rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, relationHostile})
			s := Structure{ID: id, Col: 23, Row: 20, Width: 1, Height: 1, Attach: 1, Blocking: 1, Field42: 3000, MaxHealth: 3000}
			w, err := NewStructuredWorld(1, engBounds, ModeCanonical, Terrain{},
				[]Entity{archer, lcVictim(3, 2, 22, 21), lcVictim(4, SelfSlot, 19, 20)}, nil, rel, nil, nil, nil, GhostTemplate{}, []Structure{s})
			if err != nil {
				t.Fatal(err)
			}
			if name == "script Attack" { // a command would move the unit to another Group
				w.orderAttack(0, EntityID(id), AttackTargetStructure)
				Step(w, nil)
			} else {
				Step(w, []Command{AttackStructure(1, id)})
			}
			if e := laEnt(t, w, 1); e.AttackTargetKind != AttackTargetStructure || e.AttackPhase != AttackCharging {
				t.Fatalf("%s: fixture: no strike at the building: %+v", name, e)
			}
			write(w)
			queued := false
			for range 90 {
				e := laEnt(t, w, 1)
				queued = queued || e.HasPendingAttackTarget && e.AttackTargetKind == AttackTargetStructure
				if back := laEnt(t, worldRoundTripForTest(t, w), 1); !reflect.DeepEqual(back, e) {
					t.Fatalf("%s, building %d: the state read back as\n%+v, want\n%+v", name, id, back, e)
				}
				Step(w, nil)
			}
			if !queued && name != "Retreat" { // it walks off unless its route is refused
				t.Errorf("%s, building %d: no unit was queued behind the strike", name, id)
			}
		}
	}
}

// Script check 9 answers the order's victim: the queued one of a walking
// order and 0 for a turning one. Without the rule it is the active one.
func checkReadsTheOrdersVictim(t *testing.T) {
	t.Helper()
	for _, tc := range []struct {
		rule   queuedVictimRule
		stands bool
		want   int32
	}{{queuedVictimCopied, false, 33}, {queuedVictimCopied, true, 0}, {queuedVictimReordered, false, 22}} {
		w := lcPlayerWorld(t, lcVictim(3, 2, 28, 20))
		w.game.orders.queuedVictim = tc.rule
		w.entities[1].MapUnitID, w.entities[2].MapUnitID = 22, 33
		if tc.stands {
			w.orderAcquire(0, 3)
		} else {
			Step(w, []Command{Attack(1, 3)})
		}
		out := checkOutcome{w: w, register: 5}
		sharedCheckOps[ScriptCheckTargetID](w, ScriptCheck{Op: ScriptCheckTargetID, Register: 5, Unit: 1, HasUnit: true}, 0, nil, &out)
		if got := w.ScriptRegister(5); !out.wrote || got != tc.want {
			t.Errorf("%+v: check 9 answered %d, want %d", tc, got, tc.want)
		}
	}
}

// A cast drawn at another victim leaves the running strike its victim and
// begins at the new one after the blow (AI-762).
func castDrawnAtAnotherVictimWaits(t *testing.T) {
	t.Helper()
	base := creatureWorld(t, []SpellRule{hlArrow()}, creatureCertain, 1<<1, creatureArrowBook())
	creature, victim := base.entities[0], base.entities[1]
	creature.AttackCharge, victim.X = 6, 6
	other := victim
	other.ID, other.X, other.Y = 3, 6, 6
	rel := engRel(t, [3]uint32{2, 3, relationHostile}, [3]uint32{3, 2, relationLocked})
	w, err := NewStockedSpelledWorld(1, engBounds, ModeCanonical, Terrain{}, []Entity{creature, victim, other}, nil, rel, nil, nil, []SpellRule{hlArrow()})
	if err != nil {
		t.Fatal(err)
	}
	w.attachAttack(0, 2, AttackTargetUnit, false)
	for n := 0; n < 64 && w.entities[0].AttackPhase == AttackReady; n++ {
		Step(w, nil)
	}
	struck := w.entities[0]
	if struck.AttackPhase != AttackCharging || struck.AttackTarget != 2 {
		t.Fatalf("fixture: no strike at 2: %+v", struck)
	}
	if !w.orderAttack(0, 3) {
		t.Fatal("the draw at another victim was refused")
	}
	if e := w.entities[0]; e.AttackTarget != 2 || e.AttackPhase != struck.AttackPhase || e.AttackCountdown != struck.AttackCountdown || e.PendingAttackTarget != 3 {
		t.Fatalf("the draw at another victim broke the strike: %+v", e)
	}
	for range 200 {
		worldRoundTripForTest(t, w)
		if k, ok := w.bookCastIndex(1); !ok {
			t.Fatal("the waiting cast order was dropped")
		} else if c := w.bookCasts[k]; c.Phase == bookCharging {
			if e := w.entities[0]; c.Target != 3 || w.entities[1].HP == 5000 || e.HasPendingAttackTarget {
				t.Fatalf("the cast began at %d with victim 2 at %d health: %+v", c.Target, w.entities[1].HP, e)
			}
			return
		}
		Step(w, nil)
	}
	t.Fatal("the cast drawn during the strike never began")
}

func TestPendingAttackScriptSetterKeepsTheLoadedVictim(t *testing.T) {
	w := lcBuild(t, SelfSlot, false, orderNone, lcVictim(3, 2, 24, 21))
	w.runInstant(lcGroupOrder(lcGroup, 3, subCommandAttack))
	e := laEnt(t, w, 1)
	if e.AttackTarget != 2 || !e.HasPendingAttackTarget || e.PendingAttackTarget != 3 || e.AttackPhase != AttackCharging {
		t.Fatal("script explicit setter replaced the loaded victim")
	}
	for range 180 {
		Step(w, nil)
		if laEnt(t, w, 3).HP < 200 {
			if laEnt(t, w, 2).HP != 195 {
				t.Fatal("script attack lost or repeated the old strike")
			}
			return
		}
	}
	t.Fatal("script attack never reached the requested victim")
}

func TestPendingAttackBytesHashAndOldBytes(t *testing.T) {
	w := pendingPair(t)
	form := mustMarshal(t, w)
	o := headerLen + 3*int(w.bounds.Width*w.bounds.Height)
	if form[0] != 95 || form[o+24] != 2 || binary.LittleEndian.Uint32(form[o+12:]) != 3 || binary.LittleEndian.Uint32(form[o+16:]) != 0 || binary.LittleEndian.Uint32(form[o+44:]) != 2 {
		t.Fatal("pending pair did not use the local destination tag")
	}
	cold := worldRoundTripForTest(t, w)
	if cold.Hash() != w.Hash() || !bytes.Equal(form, mustMarshal(t, cold)) {
		t.Fatal("pending bytes did not round trip")
	}
	lost := worldRoundTripForTest(t, w)
	lost.entities[0].clearPendingAttack()
	if lost.Hash() == w.Hash() {
		t.Fatal("pending target does not discriminate the hash")
	}
	for range 160 {
		Step(w, nil)
		Step(cold, nil)
		Step(lost, nil)
		if cold.Hash() != w.Hash() {
			t.Fatal("cold pending continuation diverged")
		}
	}
	if laEnt(t, w, 3).HP >= 200 || laEnt(t, lost, 3).HP != 200 {
		t.Fatal("deleting only pending state did not break requested strike")
	}
	if got := mustMarshal(t, pinWorld(t)); !bytes.Equal(got, pinBytes) {
		t.Fatal("unqueued historical form changed")
	}
}

func TestPendingAttackMalformedBytesAreAtomic(t *testing.T) {
	w := pendingPair(t)
	good := mustMarshal(t, w)
	o := headerLen + 3*int(w.bounds.Width*w.bounds.Height)
	for _, control := range []string{"unknown tag", "second operand", "absent victim", "self victim", "same victim", "stall", "ready residue", "structure kind"} {
		t.Run(control, func(t *testing.T) {
			bad := bytes.Clone(good)
			switch control {
			case "unknown tag":
				bad[o+24] = 6
			case "second operand":
				bad[o+16] = 1
			case "absent victim":
				binary.LittleEndian.PutUint32(bad[o+12:], 99)
			case "self victim":
				binary.LittleEndian.PutUint32(bad[o+12:], 1)
			case "same victim":
				binary.LittleEndian.PutUint32(bad[o+12:], 2)
			case "stall":
				bad[o+25] = 1
			case "ready residue":
				bad[o+48] = 0
			case "structure kind":
				bad[o+24] = 3
			}
			before := w.Hash()
			if err := w.UnmarshalBinary(bad); err == nil || before != w.Hash() || !bytes.Equal(good, mustMarshal(t, w)) {
				t.Fatal("malformed pending bytes accepted or changed receiver", err)
			}
		})
	}
}

func TestPendingAttackBorrowedOperandsExcludeStructureUse(t *testing.T) {
	w := pendingPair(t)
	w.structures = []Structure{{ID: 0, Col: 14, Row: 20, MaxHealth: 1, Width: 1, Height: 1, Kind: 28, Attach: 1, Blocking: 1}}
	w.rebuildStructureSlots()
	Step(w, []Command{UseStructure(1, 0)})
	good := mustMarshal(t, w)
	bad := bytes.Clone(good)
	o := headerLen + 3*int(w.bounds.Width*w.bounds.Height)
	bad[o+24] = 2
	binary.LittleEndian.PutUint32(bad[o+12:], 3)
	binary.LittleEndian.PutUint32(bad[o+16:], 0)
	if err := w.UnmarshalBinary(bad); err == nil || !bytes.Equal(good, mustMarshal(t, w)) {
		t.Fatal("pending tag silently discarded structure use", err)
	}
	w.entities[indexOfEntity(w.entities, 1)].PendingAttackTarget = 3
	w.entities[indexOfEntity(w.entities, 1)].HasPendingAttackTarget = true
	if _, err := w.MarshalBinary(); err == nil {
		t.Fatal("producer accepted pending attack with destination/use")
	}
}

func TestPendingAttackVictimRemovalAndLethalOldStrike(t *testing.T) {
	t.Run("requested victim killed", func(t *testing.T) {
		killer := lcArcher(5, SelfSlot, 23, 21)
		killer.AttackCharge, killer.AttackRelax, killer.DamageBase = 1, 1, 250
		w := lcPlayerWorld(t, lcVictim(3, 2, 24, 21), killer)
		Step(w, []Command{Attack(1, 3), Attack(5, 3)})
		for range 20 {
			Step(w, nil)
			if !entityRef(laEnt(t, w, 3)).OrdinaryTargetable() {
				break
			}
		}
		if entityRef(laEnt(t, w, 3)).OrdinaryTargetable() {
			t.Fatal("requested victim did not reach the terminal floor")
		}
		if e := laEnt(t, w, 1); e.HasPendingAttackTarget || e.AttackTarget != 2 {
			t.Fatalf("dead requested victim replaced the active one: %+v", e)
		}
		if _, err := w.MarshalBinary(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("old strike reaches terminal floor", func(t *testing.T) {
		archer, first := lcArcher(1, SelfSlot, 20, 20), lcVictim(2, 2, 24, 20)
		archer.DamageBase, first.HP = 25, 1
		rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, 2})
		w := engWorld(t, rel, archer, first, lcVictim(3, 2, 24, 21))
		Step(w, []Command{Attack(1, 2)})
		Step(w, []Command{Attack(1, 3)})
		var killed bool
		for range 180 {
			Step(w, nil)
			if laEnt(t, w, 2).HP <= -10 {
				killed = true
			}
			if killed && laEnt(t, w, 3).HP < 200 {
				return
			}
		}
		t.Fatal("lethal active cleanup lost the requested victim")
	})
}

func TestPendingAttackDuringWeaponCastKeepsActiveInputs(t *testing.T) {
	caster := wpnCaster(1, 4, 4, 1, 30, 40, 30)
	caster.Owner, caster.Reach, caster.ScanRange = SelfSlot, 4, 6
	first, next := wpnEnt(2, 5, 4), wpnEnt(3, 4, 5)
	first.Owner, next.Owner = 2, 2
	w := spWorld(t, 17, []SpellRule{wpnRule(6, 6, 5)}, caster, first, next)
	w.relations = engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, 2})
	Step(w, []Command{Attack(1, 2)})
	if laEnt(t, w, 1).AttackPhase != AttackCasting {
		t.Fatal("weapon cast did not load")
	}
	control := worldRoundTripForTest(t, w)
	Step(control, nil)
	Step(w, []Command{Attack(1, 3)})
	e, old := laEnt(t, w, 1), laEnt(t, control, 1)
	if e.AttackTarget != 2 || !e.HasPendingAttackTarget || e.PendingAttackTarget != 3 || e.AttackPhase != old.AttackPhase || e.AttackCountdown != old.AttackCountdown || e.WeaponSpell != old.WeaponSpell || e.WeaponSpellLevel != old.WeaponSpellLevel || e.Mana != old.Mana {
		t.Fatal("explicit Attack changed a loaded weapon cast")
	}
	cold := worldRoundTripForTest(t, w)
	oldApplied := false
	for range 200 {
		Step(w, nil)
		Step(cold, nil)
		if w.Hash() != cold.Hash() {
			t.Fatal("weapon cast pending state changed after LOAD")
		}
		if !oldApplied && laEnt(t, w, 2).HP != 100 {
			if laEnt(t, w, 2).HP != 88 || laEnt(t, w, 3).HP != 100 {
				t.Fatal("loaded spell reached the wrong victim")
			}
			oldApplied = true
		}
		if laEnt(t, w, 3).HP != 100 {
			e := laEnt(t, w, 1)
			if !oldApplied || laEnt(t, w, 2).HP != 88 || laEnt(t, w, 3).HP != 88 || e.AttackTarget != 3 || e.HasPendingAttackTarget || e.WeaponSpell != 1 || e.WeaponSpellLevel != 30 || e.Mana != 100 {
				t.Fatal("requested attack lost its weapon mode or ran before the old spell")
			}
			return
		}
	}
	t.Fatal("weapon casts did not reach old and requested victims")
}

func TestPendingAttackZeroAndStructureNamespaces(t *testing.T) {
	for _, kind := range []AttackTargetKind{AttackTargetUnit, AttackTargetStructure} {
		archer := lcArcher(1, SelfSlot, 20, 20)
		rel := engRel(t, [3]uint32{SelfSlot, 2, relationHostile}, [3]uint32{2, SelfSlot, 2})
		structure := Structure{ID: 0, Col: 22, Row: 21, Width: 1, Height: 1, Field42: 100, MaxHealth: 100, Attach: 1, Blocking: 1}
		w, err := NewStructuredWorld(1, engBounds, ModeCanonical, Terrain{}, []Entity{archer, lcVictim(0, 2, 24, 21), lcVictim(2, 2, 24, 20)}, nil, rel, nil, nil, nil, GhostTemplate{}, []Structure{structure})
		if err != nil {
			t.Fatal(err)
		}
		Step(w, []Command{Attack(1, 2)})
		command := Attack(1, 0)
		if kind == AttackTargetStructure {
			command = AttackStructure(1, 0)
		}
		Step(w, []Command{command})
		cold := worldRoundTripForTest(t, w)
		e := laEnt(t, cold, 1)
		if !e.HasPendingAttackTarget || e.PendingAttackTarget != 0 || e.PendingAttackTargetKind != kind {
			t.Fatalf("zero pending handle lost its namespace: %+v", e)
		}
		a := cold.Actions()
		if err := a.RemapActors(func(id EntityID, structure bool) (EntityID, error) {
			if structure {
				return id + 100, nil
			}
			return id + 10, nil
		}); err != nil {
			t.Fatal(err)
		}
		var got ActorContinuation
		for _, v := range a.Actors {
			if v.Entity == 11 {
				got = v
			}
		}
		want := EntityID(10)
		if kind == AttackTargetStructure {
			want = 100
		}
		if !got.HasPendingAttackTarget || got.PendingAttackTarget != want || got.AttackTarget != 12 {
			t.Fatalf("typed remap conflated namespaces: %+v", got)
		}
	}
}
