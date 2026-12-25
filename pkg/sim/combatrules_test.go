package sim

import "testing"

// eachGame runs one case under each game's profile.
func eachGame(t *testing.T, run func(t *testing.T, second bool)) {
	t.Helper()
	for _, second := range []bool{false, true} {
		name := map[bool]string{false: "first", true: "second"}[second]
		t.Run(name, func(t *testing.T) { run(t, second) })
	}
}

// walkerWorld holds an attacker of reach 1 at (3,3) and a victim at (5,3), the
// victim's step state set by the caller.
func walkerWorld(t *testing.T, second bool) *World {
	t.Helper()
	a := asFighter(1, SelfSlot, 3, 3)
	a.Reach, a.TokenSize = 1, 1
	v := asFoe(2, 5, 3)
	v.TokenSize = 1
	return asWorld(t, second, a, v)
}

// blowHealthLost resolves one blow of entity 1 on entity 2 and returns what it
// cost entity 2.
func blowHealthLost(w *World) int32 {
	before := w.entities[1].HP
	w.resolveBlow(0, 1, nil)
	return before - w.entities[1].HP
}

// The blow measures a unit between tiles at its fine point, and lands when the
// reach is at least the distance, up to 256 * reach + 191 sub-steps apart.
func TestBlowReachReadsTheFinePointOfAWalkingTarget(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, c := range []struct {
			name         string
			total, left  uint16
			rate         int32
			lands        bool
			attackerStep bool
		}{
			{"gap 447 lands", 10, 7, 107, true, false},
			{"gap 448 is refused", 10, 6, 80, false, false},
			{"attacker mid-step lands", 10, 7, 107, true, true},
		} {
			w := walkerWorld(t, second)
			if c.attackerStep {
				// The attacker walks east into (3,3) and the victim rests on (5,3).
				w.entities[0].retainStride(cell{2, 3}, cell{3, 3}, c.rate)
				w.entities[0].Transit, w.entities[0].TransitTotal = c.left, c.total
			} else {
				// The victim walks west from (6,3) into (5,3).
				w.entities[1].retainStride(cell{6, 3}, cell{5, 3}, c.rate)
				w.entities[1].Transit, w.entities[1].TransitTotal = c.left, c.total
			}
			// The swing start's flight term reads the same points: 0 at distance 1.
			if flight := w.rangedExtra(w.entities[0], w.entities[1]); c.lands != (flight == 0) {
				t.Errorf("%s: flight term %d", c.name, flight)
			}
			lost := blowHealthLost(w)
			if c.lands != (lost > 0) {
				t.Errorf("%s: blow lost %d health, want landed=%v", c.name, lost, c.lands)
			}
		}
	})
}

// A blow already begun at a unit the script takes off the map lands in the
// first game (AI-464) and takes no health in the second (R2-ENGINE-6175). So
// does a weapon spell due there, and its recovery follows in both (MAGIC-540,
// MAGIC-949, R2-ENGINE-1262).
func TestBegunBlowAtAUnitTakenOffTheMap(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := walkerWorld(t, second)
		w.entities[1].X = 4
		w.entities[0].AlwaysHits, w.entities[0].DamageBase = true, 5
		w.entities[1].OffMap = true
		draws := w.rng
		lost := blowHealthLost(w)
		if second != (lost == 0) || second && w.rng != draws {
			t.Errorf("a blow at a unit off the map took %d health, second game %v", lost, second)
		}
		row := SpellRule{ID: 1, TargetsUnit: true, Damaging: true, DamageMin: 40, DamageMax: 41, Delivery: 1}
		if second {
			row = secondRow(row)
		}
		w.spells = []SpellRule{row}
		e, hp := &w.entities[0], w.entities[1].HP
		e.WeaponSpell, e.MaxMana, e.Mana, e.AttackRelax = 1, 100, 1, 4
		e.HasAttackTarget, e.AttackTarget, e.AttackPhase, e.AttackCountdown = true, 2, AttackCasting, 2
		w.advanceAttack(0, nil)
		w.advanceAttack(0, nil)
		phase, countdown := e.AttackPhase, e.AttackCountdown
		w.stepSpellDeliveries(nil)
		if phase != AttackRelaxing || countdown < 4 || second != (w.entities[1].HP == hp) {
			t.Errorf("a weapon spell due off the map: phase %d, countdown %d, health %d of %d, second game %v; want a recovery",
				phase, countdown, w.entities[1].HP, hp, second)
		}
	})
}

// The second game applies no spell or area to a unit off the map, and its
// creature takes another target (R2-ENGINE-6175); the first game's begun spell
// lands (MAGIC-949). The unit that returns is a target again.
func TestASpellAtAUnitInTheShopDoesNothingAndTheCasterTakesAnother(t *testing.T) {
	arrow := SpellRule{ID: 1, ManaCost: 3, School: 1, MaxRange: 7, TargetsUnit: true, Damaging: true, DamageMin: 4, DamageMax: 8, Delivery: 1}
	area := SpellRule{ID: 3, ManaCost: 3, School: 1, MaxRange: 7, Area: true, Damaging: true, DamageMin: 4, DamageMax: 8, Radius: 1}
	eachGame(t, func(t *testing.T, second bool) {
		w := walkerWorld(t, second)
		for _, row := range []SpellRule{arrow, area} {
			if second {
				row = secondRow(row)
			}
			if !w.takeOffMap(1) {
				t.Fatal("the unit stays on the map")
			}
			if got := w.pointEffectRefusal(0, 1, row, 0); (got != "") != second {
				t.Errorf("spell %d at a unit in the shop: refusal %q, second game %v", row.ID, got, second)
			}
			if !w.returnToMap(1) {
				t.Fatal("the unit does not return")
			}
			if got := w.pointEffectRefusal(0, 1, row, 0); got != "" {
				t.Errorf("spell %d at the unit that returned: refusal %q", row.ID, got)
			}
		}
	})

	book, known := creatureBookOf(map[uint32]uint8{1: 7})
	// The victims are the player's: a second-game Group sleeps with no party near.
	ents := []Entity{engFighter(1, 2, 5, 5), engFighter(2, SelfSlot, 9, 5), engFighter(3, SelfSlot, 5, 9)}
	for i := range ents {
		ents[i].HP, ents[i].MaxHP, ents[i].DamageBase = 5000, 5000, 0
	}
	ents[0].Book, ents[0].KnownSpells, ents[0].CreatureSpells = book, known, creatureCertainSlot(1)
	ents[0].Mana, ents[0].MaxMana = 5000, 5000
	s, err := newScript(ScriptROM2, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	rel := engRel(t, [3]uint32{2, SelfSlot, relationHostile}, [3]uint32{SelfSlot, 2, relationLocked})
	w, err := NewStockedSpelledWorld(1, engBounds, ModeCanonical, Terrain{}, ents, s, rel, nil, nil, []SpellRule{secondRow(arrow)})
	if err != nil {
		t.Fatal(err)
	}
	wakeGroups(w)
	if got := runEngageCall(w); !got.cast || got.castAt.target != 2 {
		t.Fatalf("the creature began no cast at its target: %+v", got)
	}
	w.takeOffMap(1)
	hp, other := w.entities[1].HP, false
	for range 200 {
		Step(w, nil)
		if w.entities[1].HP != hp {
			t.Fatalf("the unit in the shop lost %d health", hp-w.entities[1].HP)
		}
		e := w.entities[0]
		if k, ok := w.bookCastIndex(1); ok && w.bookCasts[k].Target == 3 || e.HasAttackTarget && e.AttackTarget == 3 {
			other = true
		}
	}
	if k, ok := w.bookCastIndex(1); ok && w.bookCasts[k].Target == 2 {
		t.Error("the creature still casts at the unit in the shop")
	}
	if !other {
		t.Error("the creature took no other target")
	}
}

// hidden builds an attacker holding Invisibility beside or far from its victim.
func hiddenAttacker(t *testing.T, second bool, victimY int32) *World {
	t.Helper()
	hide := SpellRule{ID: 15, Arm: InvisibilitySpellArm(), TargetsUnit: true, Defensive: true, Delivery: 1}
	if second {
		hide.ID = 12
		hide = secondRow(hide)
	}
	a, v := cbEnt(1, 6, 4), cbEnt(2, 6, victimY)
	a.Owner, v.Owner = SelfSlot, 3
	a.Facing, a.Reach, a.Speed = 128, 1, 12
	a.AttackCharge, a.AttackRelax = 3, 4
	a.AlwaysHits, a.DamageBase = true, 12
	a.HasAttackTarget, a.AttackTarget, a.ActorState = true, 2, 3
	w := spWorld(t, 17, []SpellRule{hide}, a, v)
	if second {
		w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	}
	if !w.attachEffect(1, 1, hide, EffectInvisible, 1, 30, EffectDuration) || !w.invisible(0) {
		t.Fatal("invisibility did not attach")
	}
	return w
}

func hidingLeft(w *World) (uint16, bool) {
	for _, e := range w.attached {
		if e.Target == 1 && e.Spell == w.hidingSpell() {
			return e.Remaining, true
		}
	}
	return 0, false
}

// The swing start leaves the attacker's Invisibility a remainder of one, the
// next update ends it, and the blow after that finds it gone.
func TestSwingStartEndsInvisibilityOnTheNextUpdate(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := hiddenAttacker(t, second, 5)
		Step(w, nil)
		if w.entities[0].AttackPhase != AttackCharging {
			t.Fatalf("the swing did not start: phase %d", w.entities[0].AttackPhase)
		}
		if r, ok := hidingLeft(w); !ok || r != 1 || !w.invisible(0) {
			t.Fatalf("at the swing start remaining=%d present=%v, want 1 and still hidden", r, ok)
		}
		Step(w, nil)
		if _, ok := hidingLeft(w); ok || w.invisible(0) {
			t.Fatal("invisibility survived the update after the swing start")
		}
		if w.entities[1].HP != 100 {
			t.Fatalf("the blow landed before the charge ran out: victim at %d", w.entities[1].HP)
		}
		for range 6 {
			Step(w, nil)
		}
		if w.entities[1].HP >= 100 {
			t.Fatal("the blow never landed")
		}
	})
}

// An attacker still walking to its victim keeps its Invisibility until its
// swing starts.
func TestInvisibleAttackerKeepsItWhileApproaching(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := hiddenAttacker(t, second, 12)
		w.entities[0].HasAttackTarget, w.entities[0].ActorState = false, 0
		Step(w, []Command{Attack(1, 2)})
		for range 2 {
			Step(w, nil)
		}
		if w.entities[0].AttackPhase == AttackCharging {
			t.Fatal("the swing started while the victim was far")
		}
		if r, ok := hidingLeft(w); !ok || r < 20 || !w.invisible(0) {
			t.Fatalf("approaching attacker: remaining=%d present=%v, want it still running", r, ok)
		}
	})
}

// The strike check leaves the attacker's Invisibility a remainder of one only
// when the victim, a unit or a Building, has an owner; an ownerless victim
// leaves it running, and the walk to a Building keeps it (MAGIC-842,
// R2-ENGINE-2211, R2-ENGINE-3769).
func TestSwingEndsInvisibilityOnlyAtAnOwnedVictim(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, owner := range []uint32{0, 3} {
			w := hiddenAttacker(t, second, 5)
			w.entities[1].Owner = owner
			Step(w, nil)
			r, ok := hidingLeft(w)
			if w.entities[0].AttackPhase != AttackCharging || !ok || owner != 0 && r != 1 || owner == 0 && r <= 1 {
				t.Fatalf("unit victim owner %d: phase %d remaining=%d present=%v", owner, w.entities[0].AttackPhase, r, ok)
			}
		}
		hide := SpellRule{ID: 15, TargetsUnit: true, Defensive: true, Delivery: 1}
		if second {
			hide = secondRow(SpellRule{ID: 12, Arm: InvisibilitySpellArm(), TargetsUnit: true, Defensive: true, Delivery: 1})
		}
		for _, owner := range []uint32{0, 3} {
			a, s := structureCombatActor(), structureCombatTarget()
			a.ID, a.Owner, a.AttackCharge = 1, SelfSlot, 4
			s.Col, s.Owner = 7, owner
			w, err := NewStructuredWorld(17, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{a}, nil,
				Relations{}, nil, nil, []SpellRule{hide}, GhostTemplate{}, []Structure{s})
			if err != nil {
				t.Fatal(err)
			}
			if second {
				w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
			}
			if !w.attachEffect(1, 1, hide, EffectInvisible, 1, 300, EffectDuration) {
				t.Fatal("invisibility did not attach")
			}
			Step(w, []Command{AttackStructure(1, 0)})
			for n := 0; w.entities[0].AttackPhase != AttackCharging; n++ {
				if r, ok := hidingLeft(w); !ok || r <= 1 || n > 60 {
					t.Fatalf("Building owner %d, step %d before the swing: remaining=%d present=%v", owner, n, r, ok)
				}
				Step(w, nil)
			}
			if r, ok := hidingLeft(w); !ok || owner != 0 && r != 1 || owner == 0 && r <= 1 {
				t.Fatalf("Building owner %d at the swing start: remaining=%d present=%v", owner, r, ok)
			}
		}
	})
}

// Instant 34 stores its parameter whole (DIV-7018): a negative absorption adds
// its magnitude to the physical part.
func TestScriptDefenceAndAbsorptionAreWholeNumbers(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := walkerWorld(t, second)
		w.entities[0].X, w.entities[1].X = 4, 5
		for _, c := range []struct {
			selector, value int32
			read            func(Entity) int32
			want            int32
		}{
			{propertyDefence, 40000, func(e Entity) int32 { return e.Defence }, 40000},
			{propertyDefence, -100, func(e Entity) int32 { return e.Defence }, -100},
			{propertyDefence, 70000, func(e Entity) int32 { return e.Defence }, 70000},
			{propertyAbsorption, -100, func(e Entity) int32 { return e.Absorption }, -100},
			{propertyAbsorption, 32768, func(e Entity) int32 { return e.Absorption }, 32768},
		} {
			laNode(w, ScriptInstant{Op: ScriptInstantProperty, Unit: 2, HasUnit: true,
				Args: [scriptParams]int32{c.selector, c.value}})
			if got := c.read(w.entities[1]); got != c.want {
				t.Errorf("selector %d value %d reads %d, want %d", c.selector, c.value, got, c.want)
			}
		}
		// Ten physical damage against an absorption set from -100 is 110.
		a := &w.entities[0]
		a.AlwaysHits, a.ToHit, a.DamageBase, a.DamageSpread = false, 1000, 10, 0
		laNode(w, ScriptInstant{Op: ScriptInstantProperty, Unit: 2, HasUnit: true,
			Args: [scriptParams]int32{propertyAbsorption, -100}})
		laNode(w, ScriptInstant{Op: ScriptInstantProperty, Unit: 2, HasUnit: true,
			Args: [scriptParams]int32{propertyDefence, 0}})
		if lost := blowHealthLost(w); lost != 110 {
			t.Errorf("blow against absorption -100 cost %d, want 110", lost)
		}
	})
}

// A physical part of zero meets no absorption, so a negative one adds nothing
// to it.
func TestAbsorptionComesOffOnlyAPositivePhysicalPart(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := walkerWorld(t, second)
		w.entities[1].X = 4
		a := &w.entities[0]
		a.AlwaysHits, a.ToHit, a.DamageBase, a.DamageSpread = false, 1000, 0, 0
		w.entities[1].Absorption = -100
		if lost := blowHealthLost(w); lost != 0 {
			t.Errorf("a zero part against absorption -100 cost %d, want 0", lost)
		}
	})
}

// felledDefence fells a unit holding defence d and returns what it holds when
// fallen, then after a health script lifts it back above zero.
func felledDefence(t *testing.T, second bool, d int32) (fallen, revived int32) {
	t.Helper()
	e := Entity{ID: 1, X: 3, Y: 3, HP: 50, MaxHP: 50, TypeID: 10, Defence: d}
	e.SourceBinding.RuntimeID = 5
	var s *Script
	if second {
		s = secondGameScript(t, nil, nil, nil)
	}
	w, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{e}, s, Relations{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	Step(w, []Command{Damage(1, 52)})
	fallen = w.entities[0].Defence
	laNode(w, ScriptInstant{Op: ScriptInstantProperty, Unit: 1, HasUnit: true,
		Args: [scriptParams]int32{propertyHealth, 5}})
	return fallen, w.entities[0].Defence
}

// The first fall halves defence toward zero and the revival doubles it, so an
// odd value comes back one nearer zero.
func TestFallHalvesDefenceTowardZeroAndRevivalDoublesIt(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, c := range []struct{ d, fallen, revived int32 }{
			{-5, -2, -4}, {-3, -1, -2}, {-1, 0, 0}, {5, 2, 4}, {4, 2, 4}, {-32768, -16384, -32768},
		} {
			fallen, revived := felledDefence(t, second, c.d)
			if fallen != c.fallen || revived != c.revived {
				t.Errorf("defence %d: fallen %d revived %d, want %d and %d", c.d, fallen, revived, c.fallen, c.revived)
			}
		}
	})
}

// A raised person is derived: an odd defence comes back whole.
func TestARaisedPersonKeepsAnOddDefence(t *testing.T) {
	w := sourceMutationWorld(t, PlainItem(0xe01))
	w.BindSourceDerive(func(s SourceActor, _ int32, _ Rules) (SourceActor, error) {
		s.SetNumber(NumberDefence, 5)
		return s, nil
	})
	w.entities[0].setCurrentDefence(5)
	Step(w, []Command{Damage(1, 52)})
	if d := w.entities[0].Defence; d != 2 {
		t.Fatalf("the fallen man has defence %d, want 2", d)
	}
	laNode(w, ScriptInstant{Op: ScriptInstantProperty, Unit: 1, HasUnit: true,
		Args: [scriptParams]int32{propertyHealth, 5}})
	if e := w.entities[0]; e.HP != 5 || e.Defence != 5 {
		t.Errorf("the raised man has health %d and defence %d, want 5 and 5", e.HP, e.Defence)
	}
}

// The doubling is a 16-bit shift: a word that was never halved wraps.
func TestDefenceDoublingIsWhole(t *testing.T) {
	for _, c := range []struct{ in, want int32 }{{16384, 32768}, {-16385, -32770}, {-5, -10}, {2000000000, 1<<31 - 1}} {
		if got := doubledDefence(c.in); got != c.want {
			t.Errorf("doubledDefence(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

// mainBody fells the unit named main character from full health to exact health
// hp, with a fall countdown of dwell updates, and returns the world.
func mainBody(t *testing.T, second bool, hp int32, dwell int32, main bool) *World {
	t.Helper()
	typeID := int32(10)
	if second {
		typeID = HumanTypeID
	}
	e := Entity{ID: 1, X: 3, Y: 3, HP: 50, MaxHP: 50, TypeID: typeID, DyingTime: dwell}
	e.SourceBinding.RuntimeID = 5
	var s *Script
	if second {
		s = secondGameScript(t, nil, nil, nil)
	}
	w, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{e}, s, Relations{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if main {
		w.SetMainHeroes([]EntityID{1})
	}
	Step(w, []Command{Damage(1, 50-hp)})
	return w
}

// The main character's corpse is written at -50 when its teardown comes, however
// deep the blow left it, and holds stage 4 at once.
func TestMainCharacterCorpseStartsAtMinusFifty(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, dwell := range []int32{0, 3} {
			w := mainBody(t, second, -700, dwell, true)
			var e Entity
			for range 8 {
				if got := w.Entities(); len(got) == 1 && got[0].CorpseDecayed {
					e = got[0]
					break
				}
				Step(w, nil)
			}
			if e.ID == 0 {
				t.Fatalf("dwell %d: the body is gone or never torn down", dwell)
			}
			if e.HP != -50 && e.HP != -51 || e.Decay != 4 {
				t.Errorf("dwell %d: health %d stage %d, want -50 or -51 and stage 4", dwell, e.HP, e.Decay)
			}
		}
		// Another unit keeps the health the blow left.
		other := mainBody(t, second, -700, 0, false)
		if got := other.Entities(); len(got) == 1 && got[0].HP == -50 {
			t.Error("a unit that is not the main character was written at -50")
		}
	})
}
