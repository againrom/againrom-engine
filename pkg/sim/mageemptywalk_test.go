package sim

import "testing"

// emptyWalkStaff is the weapon Spell of the staff fixture: a damaging unit row
// the strike releases for no mana.
func emptyWalkStaff() SpellRule {
	return SpellRule{ID: 26, ManaCost: 20, School: 1, MaxRange: 7,
		DamageMin: 2, DamageMax: 3, TargetsUnit: true, Damaging: true}
}

// emptyWalkMage is engageMageWorld's computer mage knowing Fire Arrow (cost 3)
// with three mana, beside its victim 2, in the second game or the first. A
// staff gives it the weapon Spell 26.
func emptyWalkMage(t *testing.T, second, staff bool) *World {
	t.Helper()
	w := engageMageWorld(t, 1<<1, 3, hlArrow(), emptyWalkStaff())
	if second {
		w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	}
	e := &w.entities[0]
	e.Reach, e.DamageBase, e.AlwaysHits = 1, 3, true
	if staff {
		e.WeaponSpell, e.WeaponSpellSource, e.WeaponSpellLevel = 26, WeaponSpellItem, 1
	}
	return w
}

// emptyWalkCast runs the mage's first engage, a Fire Arrow at victim 2 kept
// as its retained order, to the release; the mage is then out of mana.
func emptyWalkCast(t *testing.T, w *World) {
	t.Helper()
	if !w.orderAttack(0, 2) {
		t.Fatal("fixture: the first engage cast nothing")
	}
	if k, ok := w.bookCastIndex(1); !ok || w.bookCasts[k].Spell != 1 || !w.bookCasts[k].Retained {
		t.Fatalf("fixture: the first engage armed %+v, want a retained Fire Arrow", w.bookCasts)
	}
	if ev, ok := runCast(w, 60); !ok || ev.Target != 2 {
		t.Fatalf("fixture: the Fire Arrow never released: %+v", ev)
	}
	if m := w.entities[0].Mana; m >= hlArrow().ManaCost {
		t.Fatalf("fixture: the mage keeps %d mana after the cast", m)
	}
}

// emptyWalkEngage runs the engage the group decision issues every 16 ticks
// for up to n ticks and reports the tick a strike or a staff release starts.
func emptyWalkEngage(w *World, n int) (int, bool) {
	for k := range n {
		if k%scriptCycle == 0 {
			w.orderAttack(0, 2)
		}
		Step(w, nil)
		if e := w.entities[0]; e.HasAttackTarget && e.AttackTarget == 2 &&
			(e.AttackPhase == AttackCharging || e.AttackPhase == AttackCasting) {
			return k, true
		}
	}
	return 0, false
}

// A second-game computer mage whose book holds no spell it can pay for
// attacks: the book walk's miss lets the engage's attack order replace the
// retained cast order (R2-ENGINE-902, R2-ENGINE-351; owner observation of the
// necromancers). With a staff the strike releases the staff's Spell; without
// one it is a plain blow. Before, the retained Fire Arrow held the mage
// standing until its mana came back.
func TestASecondGameMageOutOfManaStrikesWithItsStaff(t *testing.T) {
	for _, staff := range []bool{true, false} {
		w := emptyWalkMage(t, true, staff)
		w.equipment[0][slotWeapon].SourceEquipment.Spell = SourceItemSpell{Present: staff, ID: 26}
		emptyWalkCast(t, w)
		k, ok := emptyWalkEngage(w, 4*scriptCycle)
		if !ok {
			t.Fatalf("staff %v: no strike started in %d ticks; casts %+v", staff, 4*scriptCycle, w.bookCasts)
		}
		if _, cast := w.bookCastIndex(1); cast {
			t.Fatalf("staff %v: the retained cast order outlived the miss: %+v", staff, w.bookCasts)
		}
		want := AttackCharging
		if staff {
			want = AttackCasting
		}
		if got := w.entities[0].AttackPhase; got != want {
			t.Fatalf("staff %v: tick %d phase %v, want %v", staff, k, got, want)
		}
	}
}

// With the mana for its book spell the second-game mage still casts it: the
// draw rewrites the retained order and the Fire Arrow fires again.
func TestASecondGameMageWithTheManaStillCastsFromItsBook(t *testing.T) {
	w := emptyWalkMage(t, true, true)
	emptyWalkCast(t, w)
	w.entities[0].Mana = hlArrow().ManaCost
	w.orderAttack(0, 2)
	if k, ok := w.bookCastIndex(1); !ok || w.bookCasts[k].Spell != 1 {
		t.Fatalf("the paid engage holds %+v, want the Fire Arrow", w.bookCasts)
	}
	if ev, ok := runCast(w, 60); !ok || ev.Spell != 1 || ev.Target != 2 {
		t.Fatalf("the second Fire Arrow never released: %+v", ev)
	}
	if e := w.entities[0]; e.AttackPhase == AttackCharging || e.AttackPhase == AttackCasting {
		t.Fatalf("the paying mage loaded a strike, phase %v", e.AttackPhase)
	}
	// The same caster with the mana and no mage bit never reaches the book
	// choice or the computer support (R2-ENGINE-3551).
	w = emptyWalkMage(t, true, false)
	w.entities[0].Humanoid, w.entities[0].NativeClass = true, NativeClass{Present: true, Fighter: true}
	w.orderAttack(0, 2)
	if _, cast := w.bookCastIndex(1); cast {
		t.Fatalf("a caster without the mage bit armed %+v", w.bookCasts)
	}
	w.supportCast(0)
	if len(w.bookCasts) != 0 || len(w.casts) != 0 {
		t.Fatalf("a caster without the mage bit prepared support %+v %+v", w.bookCasts, w.casts)
	}
}

// Control: a second-game caster with a staff and no book strikes at once, as
// before.
func TestASecondGameStaffCasterWithoutABookStrikesAtOnce(t *testing.T) {
	w := emptyWalkMage(t, true, true)
	w.entities[0].KnownSpells = 0
	if !w.orderAttack(0, 2) {
		t.Fatal("the engage refused")
	}
	if _, cast := w.bookCastIndex(1); cast {
		t.Fatalf("a caster without a book armed %+v", w.bookCasts)
	}
	if k, ok := emptyWalkEngage(w, scriptCycle); !ok || k > 1 {
		t.Fatalf("the staff release started at tick %d (%v), want at once", k, ok)
	}
}

// The second game's offensive choice with nothing affordable still calls the
// range draw once with count 0 (R2-ENGINE-3726), so the walk consumes one
// stream value and answers 0; the first game's walk draws nothing then.
func TestASecondGameEmptyBookWalkConsumesOneDraw(t *testing.T) {
	for _, second := range []bool{true, false} {
		w := emptyWalkMage(t, second, false)
		w.entities[0].Mana, w.entities[0].Mind = 0, 20
		want := w.rng
		if second {
			want.raw()
		}
		id, drew := w.offensiveChoice(0, 2)
		if !drew || id != 0 {
			t.Fatalf("second %v: choice (%d, %v), want (0, true)", second, id, drew)
		}
		if w.rng.state != want.state {
			t.Fatalf("second %v: the empty walk left the stream at %d, want %d", second, w.rng.state, want.state)
		}
	}
}

// A first-game computer mage whose book holds no spell it can pay for
// attacks too: an empty walk with no id 28 returns 0 and the engage writes
// the attack order over the retained cast order (MAGIC-430). Before, the
// first game's retained Fire Arrow held the mage standing until its mana came
// back.
func TestAFirstGameMageOutOfManaStrikes(t *testing.T) {
	for _, staff := range []bool{true, false} {
		w := emptyWalkMage(t, false, staff)
		emptyWalkCast(t, w)
		if k, ok := emptyWalkEngage(w, 4*scriptCycle); !ok {
			t.Fatalf("staff %v: no strike started in %d ticks (last tick %d); casts %+v", staff, 4*scriptCycle, k, w.bookCasts)
		}
		if _, cast := w.bookCastIndex(1); cast {
			t.Fatalf("staff %v: the retained cast order outlived the empty walk: %+v", staff, w.bookCasts)
		}
	}
}
