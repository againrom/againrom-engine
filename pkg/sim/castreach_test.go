package sim

import "testing"

// reachWorld puts a mage at (10, 10) with the reach-7 arrow row and one target
// at (tx, 10) whose body is size tokens wide.
func reachWorld(t *testing.T, tx int32, size uint8) *World {
	t.Helper()
	caster := spMage(1, 10, 10, 30, 50, 50, 1<<1)
	caster.Owner = 1
	victim := spEnt(2, tx, 10)
	victim.Owner = 2
	victim.TokenSize = size
	return hlWorld(t, 7, acEnemies(t), []SpellRule{hlArrow()}, caster, victim)
}

// TestAUnitCastReachIsTheFootprintGap: a wide target is reached across the gap
// between its edge and the caster, not from its anchor cell (MAGIC-REACH-179).
func TestAUnitCastReachIsTheFootprintGap(t *testing.T) {
	t.Parallel()

	// Anchor 8 cells away, footprint distance 7: inside the reach of 7.
	wide := reachWorld(t, 2, 2)
	if got := wide.BookSpellRefusal(1, 2, 1); got != "" {
		t.Fatalf("a two-wide target at anchor distance 8 (gap distance 7): refusal %q, want none", got)
	}
	if events := spRunCast(wide, spCast(1, 2, 1)); len(events) != 1 {
		t.Fatalf("the admitted cast released %d events, want 1", len(events))
	}
	if got := spAt(t, wide, 2).HP; got >= 100 {
		t.Fatalf("the wide target holds %d health after the release, want a hit", got)
	}

	// The same distance to a one-cell body is out of reach: the control.
	narrow := reachWorld(t, 2, 1)
	if got := narrow.BookSpellRefusal(1, 2, 1); got != refusalTargetOutOfRange {
		t.Fatalf("a one-cell target at distance 8: refusal %q, want %q", got, refusalTargetOutOfRange)
	}

	// One cell farther than the gap allows is out of reach for the wide body.
	far := reachWorld(t, 1, 2)
	if got := far.BookSpellRefusal(1, 2, 1); got != refusalTargetOutOfRange {
		t.Fatalf("a two-wide target at gap distance 8: refusal %q, want %q", got, refusalTargetOutOfRange)
	}
}

// TestAUnitCastReachIsMeasuredAtTheFinePoints: a target walking away stays in
// reach until its body passes the edge, though its cell is already past it
// (MAGIC-REACH-179, R2-ENGINE-1106).
func TestAUnitCastReachIsMeasuredAtTheFinePoints(t *testing.T) {
	t.Parallel()

	caster := Entity{ID: 1, X: 20, Y: 10, TokenSize: 1}
	target := Entity{ID: 2, X: 31, Y: 10, TokenSize: 1, Transit: 4, TransitTotal: 8,
		Stride: NativeStride{Present: true, FromX: 30, FromY: 10, ToX: 31, ToY: 10, StepX: 32}}
	if !(&World{}).withinCastReach(&caster, &target, 10, reachOrder) {
		t.Fatal("a target halfway to the cell past the reach is refused")
	}
	target.Transit, target.Stride = 0, NativeStride{}
	if (&World{}).withinCastReach(&caster, &target, 10, reachOrder) {
		t.Fatal("a target at rest past the reach is taken")
	}
}

// TestACasterAlwaysReachesItself: the self-target bypass holds at reach 0.
func TestACasterAlwaysReachesItself(t *testing.T) {
	t.Parallel()

	a := Entity{ID: 1, X: 3, Y: 3, TokenSize: 1}
	if !(&World{}).withinCastReach(&a, &a, 0, reachOrder) {
		t.Fatal("the caster is out of reach of itself at reach 0")
	}
	b := Entity{ID: 2, X: 3, Y: 3, TokenSize: 1}
	if (&World{}).withinCastReach(&a, &b, 0, reachOrder) {
		t.Fatal("another body in the caster's cell is within reach 0")
	}
}

// TestAScrollCastAtAWideTargetStartsAcrossTheFootprintGap: the scroll route
// asks the same reach gate as the book, so the caster starts the wind-up where
// the gap distance is within reach and does not first walk to the anchor.
func TestAScrollCastAtAWideTargetStartsAcrossTheFootprintGap(t *testing.T) {
	t.Parallel()

	rule := SpellRule{ID: 1, ManaCost: 100, School: 1, MaxRange: 3, DamageMin: 10, DamageMax: 10, TargetsUnit: true, Damaging: true}
	reach := int32(spellRangeOf(Rules{}, rule, 60, rangeCast))
	build := func(size uint8) *World {
		caster := spEnt(1, 10, 1)
		caster.AttackCharge, caster.AttackRelax = 4, 2
		victim := spEnt(2, 9-reach, 1)
		victim.TokenSize = size
		w := spWorld(t, 1090, []SpellRule{rule}, caster, victim)
		w.carried[0] = []ItemStack{StackItem(ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 1 | 60<<16}}}, 1)}
		return w
	}
	wide, narrow := build(2), build(1)
	stepRead(wide, []Command{UseScroll(1, 0, 2)})
	stepRead(narrow, []Command{UseScroll(1, 0, 2)})
	Step(wide, nil)
	if c := wide.ScrollCasts(); len(c) != 1 || !c[0].Started {
		t.Fatalf("a wide target at gap distance %d (reach %d): scroll %+v, want a started wind-up", reach, reach, c)
	}
	if c := narrow.ScrollCasts(); len(c) != 1 || c[0].Started {
		t.Fatalf("a one-cell target one cell out of reach: scroll %+v, want an approach", c)
	}
}

// TestTheSecondGameOrderReachIsTheFootprintGap: in the second game a book
// order at a wide target is admitted and released at the footprint gap
// (R2-ENGINE-1143); the candidate test keeps the anchor
// cells there (R2-ENGINE-348), not in the first game.
func TestTheSecondGameOrderReachIsTheFootprintGap(t *testing.T) {
	t.Parallel()

	second := func(tx int32, size uint8) *World {
		w := reachWorld(t, tx, size)
		w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		return w
	}
	// Anchor distance 8, gap distance 7: in reach, as in the first game.
	wide := second(2, 2)
	if got := wide.BookSpellRefusal(1, 2, 1); got != "" {
		t.Fatalf("second game, a two-wide target at gap distance 7: refusal %q, want none", got)
	}
	if events := spRunCast(wide, spCast(1, 2, 1)); len(events) != 1 {
		t.Fatalf("second game: the admitted cast released %d events, want 1", len(events))
	}
	if got := spAt(t, wide, 2).HP; got >= 100 {
		t.Fatalf("second game: the wide target holds %d health after the release, want a hit", got)
	}
	// Gap distance 8: out of reach, and the order walks.
	far := second(1, 2)
	if got := far.BookSpellRefusal(1, 2, 1); got != refusalTargetOutOfRange {
		t.Fatalf("second game, a two-wide target at gap distance 8: refusal %q, want %q", got, refusalTargetOutOfRange)
	}
	if events := stepRead(far, []Command{spCast(1, 2, 1)}); len(events) != 0 || !far.orderStateAt(0).approaching() {
		t.Fatalf("second game: the cast at gap distance 8 produced %d events or armed no approach", len(events))
	}
	// A scroll cast at a unit measures the nearest body cell in both games,
	// and so does the first game's automatic cast (AI-1646).
	near, broad := Entity{ID: 1, X: 10, Y: 10, TokenSize: 1}, Entity{ID: 2, X: 2, Y: 10, TokenSize: 2}
	for _, game := range []ScriptDialect{ScriptROM1, ScriptROM2} {
		w := &World{game: newGameProfile(game), entities: []Entity{near, broad}}
		if game == ScriptROM2 {
			w.rom2 = &rom2ScriptState{}
		}
		if got := w.withinCastReach(&near, &broad, 7, reachChoice); got != (game == ScriptROM1) {
			t.Fatalf("game %d: the candidate test at anchor distance 8, gap 7 and reach 7 answers %v", game, got)
		}
		if !w.scrollInReach(near, ScrollCast{Caster: 1, Target: 2}, 7) {
			t.Fatalf("game %d: a scroll refuses nearest-cell distance 7 at reach 7", game)
		}
	}
}
