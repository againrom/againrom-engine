package sim

import "testing"

func visibilityWorld(t *testing.T, terrain Terrain, spell SpellRule, caster Entity, targets ...Entity) *World {
	t.Helper()
	ents := append([]Entity{caster}, targets...)
	w, err := NewStockedSpelledWorld(91, Bounds{Width: 32, Height: 32}, ModeCanonical,
		terrain, ents, nil, acEnemies(t), nil, nil, []SpellRule{spell})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func heightCell(x, y int, value byte) Terrain {
	h := make([]byte, 32*32)
	h[y*32+x] = value
	return Terrain{Height: h}
}

// A book cast at a unit its caster does not see starts all the same: the
// admission tests no sight (MAGIC-340, MAGIC-348, AI-718).
func TestActorDirectedCastTakesACurrentlyHiddenTarget(t *testing.T) {
	t.Parallel()

	rule := hlArrow()
	caster := spMage(1, 10, 10, 30, 50, 50, 1<<1)
	caster.Owner, caster.ScanRange, caster.Facing = 1, 1, 64
	target := spEnt(2, 11, 10)
	target.Owner = 2
	w := visibilityWorld(t, heightCell(11, 10, 127), rule, caster, target)

	if w.castSeesEntity(0, 1) {
		t.Fatal("fixture: the caster sees its target")
	}
	stepRead(w, []Command{spCast(1, 2, 1)})
	if len(w.bookCasts) != 1 {
		t.Fatalf("a cast at a hidden unit did not start: %q", w.BookSpellRefusal(1, 2, 1))
	}
}

// TestTheSecondGameReleasesAtATargetThatLeftSight: neither game's release
// asks the caster's sight (castrelease_test.go; R2-ENGINE-1136,
// R2-ENGINE-1138). The automatic cast still waits for sight.
func TestTheSecondGameReleasesAtATargetThatLeftSight(t *testing.T) {
	t.Parallel()

	rule := hlArrow()
	caster := spMage(1, 10, 10, 30, 50, 50, 1<<1)
	caster.Owner, caster.ScanRange, caster.AutoSpells = 1, 1, AutoSpellsOf(1)
	target := spEnt(2, 11, 10)
	target.Owner = 2
	w := visibilityWorld(t, Terrain{}, rule, caster, target)
	w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	// This probe moves the target explicitly; retaliation must not walk it
	// back into sight after the committed hit.
	for i := range w.groups {
		w.groups[i].order = orderStandGround
	}
	for i := range w.savedGroups.Groups {
		w.savedGroups.Groups[i].AI[0x20] = orderStandGround
	}

	stepRead(w, []Command{spCast(1, 2, 1)})
	if len(w.bookCasts) != 1 {
		t.Fatal("visible target was not admitted")
	}
	// Still in spell range, but outside the caster's current perception.
	w.entities[1].X, w.entities[1].PostX = 13, 13
	w.syncSavedPost(1)
	// The ordered cast releases at the unseen target. Application is
	// committed at release and is never rolled back; hidden follow-up auto
	// candidates are filtered until sight returns.
	var released []CastEvent
	for n := 0; n < castPeriod+32 && len(released) == 0; n++ {
		released = StepObserved(w, nil)
	}
	if len(released) != 1 || released[0].Target != 2 {
		t.Fatalf("the cast at a target in range out of sight released %+v, want one", released)
	}
	hp, mana := w.entities[1].HP, w.entities[0].Mana
	w.entities[1].X, w.entities[1].PostX = 13, 13
	for range 32 {
		if events := StepObserved(w, nil); len(events) != 0 {
			t.Fatalf("hidden follow-up autocast emitted %+v", events)
		}
	}
	if w.entities[1].HP != hp || w.entities[0].Mana != mana {
		t.Fatalf("post-release hiding rolled back or repeated the cast: hp %d/%d mana %d/%d",
			w.entities[1].HP, hp, w.entities[0].Mana, mana)
	}
}

func TestAutocastFiltersHiddenCandidatesBeforeStablePriority(t *testing.T) {
	t.Parallel()

	h := make([]byte, 32*32)
	for x := 11; x <= 13; x++ {
		h[10*32+x] = 127
	}
	caster := spMage(1, 10, 10, 30, 50, 50, 1<<1)
	caster.Owner, caster.ScanRange, caster.AutoSpells = 1, 4, AutoSpellsOf(1)
	hiddenNear := spEnt(2, 13, 10)
	hiddenNear.Owner = 2
	visibleFar := spEnt(3, 10, 14)
	visibleFar.Owner = 2
	w := visibilityWorld(t, Terrain{Height: h}, hlArrow(), caster, hiddenNear, visibleFar)

	events := spRunUnbidden(w)
	if len(events) != 1 || events[0].Target != 3 {
		t.Fatalf("autocast events = %+v, want the farther currently visible target 3", events)
	}
	if w.entities[1].HP != 100 || w.entities[2].HP >= 100 {
		t.Fatalf("hidden/visible health = %d/%d, want hidden untouched and visible hit",
			w.entities[1].HP, w.entities[2].HP)
	}
}

func TestPointCastDoesNotBorrowAutomaticHealVisibility(t *testing.T) {
	t.Parallel()

	t.Run("place", func(t *testing.T) {
		rule := SpellRule{ID: 3, ManaCost: 4, School: 1, MaxRange: 6, Area: true,
			Distribution: 2, Radius: 1, AreaDuration: 1, Damaging: true}
		caster := spMage(1, 10, 10, 30, 50, 50, 1<<3)
		caster.ScanRange, caster.Facing = 1, 32
		w := visibilityWorld(t, heightCell(11, 10, 127), rule, caster)
		events := spRunCast(w, Command{Kind: KindCastAt, Entity: 1, X: 11, Y: 10, Spell: 3})
		if len(events) != 1 || w.entities[0].Mana != 46 {
			t.Fatalf("point cast incorrectly used personal sight: events=%v caster=%+v", events, w.entities[0])
		}
	})

	t.Run("heal", func(t *testing.T) {
		caster := spMage(1, 10, 10, 30, 50, 50, 1<<6)
		caster.Owner, caster.ScanRange = 1, 1
		hidden := spEnt(2, 11, 10)
		hidden.Owner, hidden.HP = 1, 20
		visible := spEnt(3, 10, 11)
		visible.Owner, visible.HP = 1, 30
		// The heal of a player's mage asks a wounded unit's own regeneration.
		hidden.HealthRegenPeriod, visible.HealthRegenPeriod = 25, 25
		w := visibilityWorld(t, heightCell(11, 10, 127), hlHeal(), caster, hidden, visible)
		events := spRunUnbidden(w)
		if len(events) != 1 || events[0].Target != 3 || w.entities[1].HP != 20 {
			t.Fatalf("Heal selected through sight: events=%+v hiddenHP=%d", events, w.entities[1].HP)
		}
	})
}

// TestAWeaponSpellWindsUpAndLandsOnAHiddenTarget: a weapon-spell carrier
// ordered to attack a victim inside its reach that its own sight does not
// reach loads the wind-up and the release lands. No body on the route tests
// sight (R2-ENGINE-1136, R2-ENGINE-1138; first game MAGIC-403, MAGIC-410).
// The wind-up stamps the bare clock (UNIT-535, R2-ENGINE-1565).
func TestAWeaponSpellWindsUpAndLandsOnAHiddenTarget(t *testing.T) {
	t.Parallel()
	for _, second := range []bool{false, true} {
		rule := wpnRule(6, 6, 5)
		caster := wpnCaster(1, 10, 10, 1, 30, 2, 1)
		caster.Owner, caster.ScanRange, caster.Facing, caster.Reach = 1, 1, 64, 2
		caster.HealthRegenPeriod = 25
		target := spEnt(2, 11, 10)
		target.Owner = 2
		w := visibilityWorld(t, heightCell(11, 10, 127), rule, caster, target)
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		if w.actorSeesEntity(0, 1) {
			t.Fatal("fixture: the caster sees its victim")
		}
		Step(w, []Command{cbOrder(1, 2)})
		if a := w.entities[0]; !a.HasAttackTarget || a.AttackTarget != 2 {
			t.Fatalf("second game %v: a weapon-spell carrier refused an attack order on a hidden target: %+v", second, a)
		}
		wound := w.entities[0].AttackPhase == AttackCasting
		for n := 0; n < 24 && w.entities[1].HP == 100; n++ {
			Step(w, nil)
			wound = wound || w.entities[0].AttackPhase == AttackCasting
			if c := w.entities[0].ActionClock; wound && (!c.Known || uint64(c.End) > w.tick) {
				t.Fatalf("second game %v: stamp %+v at tick %d, want the bare clock", second, c, w.tick)
			}
		}
		if !wound || w.entities[1].HP >= 100 {
			t.Errorf("second game %v: wind-up loaded %v, target HP %d, want a landed release on the hidden target",
				second, wound, w.entities[1].HP)
		}
	}
}

// TestAWeaponSpellWindUpLandsWhenSightIsLostInsideTheReach: sight lost
// during the wind-up does not stop the release while the victim stays inside
// the reach, and a victim moved past the reach is hit as well.
func TestAWeaponSpellWindUpLandsWhenSightIsLostInsideTheReach(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		at  int32
		hit bool
	}{{14, true}, {16, true}} {
		rule := wpnRule(6, 6, 5)
		caster := wpnCaster(1, 10, 10, 1, 30, 6, 1)
		caster.Owner, caster.ScanRange, caster.Facing, caster.Reach = 1, 3, 64, 5
		target := spEnt(2, 11, 10)
		target.Owner = 2
		w := visibilityWorld(t, Terrain{}, rule, caster, target)

		stepRead(w, []Command{cbOrder(1, 2)})
		if w.entities[0].AttackPhase != AttackCasting {
			t.Fatalf("wind-up did not load: %+v", w.entities[0].AttackPhase)
		}
		// Out of the caster's scan range 3; inside the reach 5 at 14,14.
		w.entities[1].X, w.entities[1].PostX = tc.at, tc.at
		w.entities[1].Y, w.entities[1].PostY = tc.at, tc.at
		if w.actorSeesEntity(0, 1) {
			t.Fatal("fixture: the caster still sees its victim")
		}
		for n := 0; n < 8 && w.entities[0].AttackPhase == AttackCasting; n++ {
			Step(w, nil)
		}
		if hit := w.entities[1].HP < 100; hit != tc.hit {
			t.Errorf("victim at %d,%d: hit %v, want %v", tc.at, tc.at, hit, tc.hit)
		}
	}
}
