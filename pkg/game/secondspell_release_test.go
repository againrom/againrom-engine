package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// secondSpellMission starts a second-game campaign map with the one-hero
// party ordinary New Game builds and returns its world, its table and the
// hero.
func secondSpellMission(t *testing.T, mission int) (*sim.World, *mapload.Table, sim.EntityID) {
	t.Helper()
	archives := secondGameRoot(t)
	defs, err := LoadDefinitionsOf(archives.Containers, archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	address, _ := MissionMap(mission)
	raw, err := archives.Containers.ReadFile(address)
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.OpenFormat(raw, alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	party := MissionPartyAs(false, defs.StartWeapon, defs.Bodies, defs.Table)
	ms, err := StartMissionFrom(m, "", mission, defs.Table, mapload.DifficultyNormal, party)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ms.World.Entities() {
		if e.Owner == sim.SelfSlot {
			return ms.World, defs.Table, e.ID
		}
	}
	t.Fatal("no hero placed")
	return nil, nil, 0
}

// secondSpellCaster is the first placed mage, not the hero, whose book holds
// spell.
func secondSpellCaster(t *testing.T, w *sim.World, hero sim.EntityID, spell uint16) sim.Entity {
	t.Helper()
	for _, e := range w.Entities() {
		if e.ID != hero && e.MaxMana > 0 && e.KnownSpells&(1<<spell) != 0 {
			return e
		}
	}
	t.Fatalf("no placed mage knows spell %d", spell)
	return sim.Entity{}
}

func secondSpellRule(t *testing.T, w *sim.World, id uint16) sim.SpellRule {
	t.Helper()
	for _, r := range w.Spells() {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no rule for spell %d", id)
	return sim.SpellRule{}
}

// TestReleaseSecondGameSpellTableLoads: the second game's table holds 29
// spells past its blank trailing entries, and every row carries its arm.
func TestReleaseSecondGameSpellTableLoads(t *testing.T) {
	archives := secondGameRoot(t)
	defs, err := LoadDefinitionsOf(archives.Containers, archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	if got := defs.Table.Spells.Len(); got != 35 {
		t.Fatalf("Spells collection holds %d entries, want 35 (entry 0, 29 rows, 5 blank)", got)
	}
	spells, err := data.LoadSpells(defs.Table.Spells)
	if err != nil || len(spells) != 29 {
		t.Fatalf("LoadSpells = %d rows, %v; want 29", len(spells), err)
	}
	rules := mapload.SpellRules(defs.Table)
	if len(rules) != 29 {
		t.Fatalf("SpellRules = %d rows, want 29", len(rules))
	}
	for i, r := range rules {
		if r.ID != uint16(i+1) || r.ArmID() != sim.SecondGameSpellArm(r.ID) {
			t.Errorf("row %d: id %d arm %d", i+1, r.ID, r.ArmID())
		}
	}
	heal, drain, prismatic := rules[23], rules[25], rules[10]
	if !heal.Restorative || heal.Damaging || drain.Damaging || drain.Restorative || !prismatic.Damaging {
		t.Errorf("damage flags: Heal %v/%v, Drain Life %v/%v, Prismatic Spray %v", heal.Damaging, heal.Restorative, drain.Damaging, drain.Restorative, prismatic.Damaging)
	}
}

// TestReleaseSecondGameMissionTenMageHealsHimselfNotTheHero: mission 10's
// mage is neutral to the player, so his automatic Heal (row 24) passes over
// the wounded hero beside him (DIV-4756); wounded himself, he heals himself
// through the same cast, paying the row's mana cost.
func TestReleaseSecondGameMissionTenMageHealsHimselfNotTheHero(t *testing.T) {
	w, _, hero := secondSpellMission(t, 10)
	mage := secondSpellCaster(t, w, hero, 24)
	heal := secondSpellRule(t, w, 24)
	if heal.ArmID() != 6 || !heal.Restorative {
		t.Fatalf("row 24 runs arm %d restorative=%v, want the Heal arm", heal.ArmID(), heal.Restorative)
	}
	if h, _ := w.Entity(hero); w.Relations().Locked(mage.Owner, h.Owner) || w.Relations().Hostile(mage.Owner, h.Owner) {
		t.Fatalf("mission 10's mage (owner %d) is not neutral to the hero (owner %d)", mage.Owner, h.Owner)
	}
	sim.Step(w, []sim.Command{sim.MoveTo(hero, sim.CellPoint{X: mage.X - 2, Y: mage.Y})})
	paid, woundedAt := int32(-1), -1
	for tick := 0; tick < 2000; tick++ {
		secondSpellWoundNear(t, w, hero, mage.ID, 3)
		if h, _ := w.Entity(hero); woundedAt < 0 && h.HP < h.MaxHP {
			woundedAt = tick
		}
		if woundedAt >= 0 && tick == woundedAt+300 {
			secondSpellWoundSelf(t, w, mage.ID)
		}
		before, _ := w.Entity(mage.ID)
		events := sim.StepObserved(w, nil)
		if now, _ := w.Entity(mage.ID); paid < 0 && now.Mana < before.Mana {
			paid = before.Mana - now.Mana
		}
		for _, ev := range events {
			if ev.Caster != mage.ID || ev.Spell != 24 {
				// A drop paid for another spell of his is not the Heal's.
				if ev.Caster == mage.ID {
					paid = -1
				}
				continue
			}
			if ev.Target == hero {
				t.Fatalf("tick %d: the neutral mage healed the hero", w.Tick())
			}
			after, _ := w.Entity(mage.ID)
			if ev.Target != mage.ID || ev.HealthRestored <= 0 || after.HP <= before.HP {
				t.Fatalf("Heal at %d restored %d; mage health %d -> %d", ev.Target, ev.HealthRestored, before.HP, after.HP)
			}
			if paid != heal.ManaCost {
				t.Fatalf("caster paid %d mana, want the row's %d", paid, heal.ManaCost)
			}
			t.Logf("tick %d: mage %d passed over the hero wounded at step %d and healed himself by %d (%d -> %d) for %d mana", w.Tick(), mage.ID, woundedAt, ev.HealthRestored, before.HP, after.HP, paid)
			return
		}
	}
	t.Fatalf("the mage never healed himself; hero wounded at step %d", woundedAt)
}

// TestReleaseSecondGameMissionTwentyOneMageCastsIceMissile: the hero attacks
// mission 21's Ice Missile mage, who answers with the second game's new
// spell (row 5, no singular arm): it pays the row's cost and its damage lands.
func TestReleaseSecondGameMissionTwentyOneMageCastsIceMissile(t *testing.T) {
	w, _, hero := secondSpellMission(t, 21)
	mage := secondSpellCaster(t, w, hero, 5)
	ice := secondSpellRule(t, w, 5)
	if ice.ArmID() != sim.ArmNone || !ice.Damaging || !sim.SpellRuleLands(ice) {
		t.Fatalf("row 5 runs arm %d damaging=%v", ice.ArmID(), ice.Damaging)
	}
	sim.Step(w, []sim.Command{sim.Attack(hero, mage.ID)})
	released, paid := -1, int32(-1)
	var atRelease int32
	for tick := 0; tick < 2000; tick++ {
		caster, _ := w.Entity(mage.ID)
		// The mage draws its spell from the shared stream, so the cast that
		// answers the hero can come after the fight has worn him down. Until the
		// cast is out, the hero is healed whenever he is below half his health;
		// afterwards his health is the damage the test reads.
		if h, _ := w.Entity(hero); released < 0 && h.Alive() && h.HP < h.MaxHP/2 {
			if err := w.HeadlessHeal(hero); err != nil {
				t.Fatal(err)
			}
		}
		events := sim.StepObserved(w, nil)
		// The payment is the latest drop of the mage's mana: a cast pays when it
		// begins and releases on a later step, and no other cast pays between.
		if now, _ := w.Entity(mage.ID); released < 0 && now.Mana < caster.Mana {
			paid = caster.Mana - now.Mana
		}
		for _, ev := range events {
			if released < 0 && ev.Caster == mage.ID && ev.Target == hero && ev.Spell == 5 {
				if paid != ice.ManaCost {
					t.Fatalf("caster paid %d mana, want the row's %d", paid, ice.ManaCost)
				}
				h, _ := w.Entity(hero)
				released, atRelease = tick, h.HP
			}
		}
		if released >= 0 {
			if h, _ := w.Entity(hero); h.HP < atRelease {
				t.Logf("Ice Missile released at step %d for %d mana; hero health %d -> %d at step %d", released, paid, atRelease, h.HP, tick)
				return
			}
			if tick-released > 40 {
				t.Fatal("the Ice Missile released and the hero lost no health")
			}
		}
	}
	t.Fatal("the mage never cast Ice Missile at the hero")
}

// TestReleaseSecondMissionTenHealSaveContinuation: after mission 10's mage
// has healed himself, an ordinary named SAV and a cold LOAD keep the mage's
// spent mana, his book and the table's arms, and both worlds continue alike.
func TestReleaseSecondMissionTenHealSaveContinuation(t *testing.T) {
	secondGameRoot(t)
	out := secondMissionSaveDirectory(t)
	f, app := secondMissionSettled(t)
	hero := f.live.mission.ids[0]
	mage := secondSpellCaster(t, f.live.world, hero, 24)
	// The hero strikes the nearest creature, then walks to a cell inside the
	// mage's reach short of the meeting that ends the mission.
	victim := secondSpellNearestHostile(t, f.live.world, hero)
	f.live.strike(uint32(hero), uint32(victim))
	start := f.live.world.Tick()
	walked, healed := false, false
	for step := 0; step < 6000 && !healed; step++ {
		if !walked && f.live.world.Tick() >= start+400 {
			f.live.enqueue(uint32(hero), int(mage.X)-7, int(mage.Y))
			walked = true
		}
		if walked {
			secondSpellWoundSelf(t, f.live.world, mage.ID)
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		dismissSecondMissionDialogue(t, app, f.live)
		e, _ := f.live.world.Entity(mage.ID)
		healed = e.Mana < e.MaxMana
	}
	if !healed || f.live.world.Outcome() != sim.OutcomeUndecided {
		h, _ := f.live.world.Entity(hero)
		t.Fatalf("the mage cast %v; tick %d hero at %d,%d hp %d outcome %v", healed, f.live.world.Tick(), h.X, h.Y, h.HP, f.live.world.Outcome())
	}
	spent, _ := f.live.world.Entity(mage.ID)
	secondMissionNamedSave(t, f, app, out, "Spell mission")
	cold, a := secondMissionColdAt(t, out, secondSaveFile(t, out, "Spell mission"), 10)
	assertCurrentWorldEqual(t, f.live.world, cold.live.world, "cold LOAD")
	loaded, _ := cold.live.world.Entity(mage.ID)
	if loaded.Mana != spent.Mana || loaded.KnownSpells != spent.KnownSpells {
		t.Fatalf("cold LOAD mage mana %d known %b, want %d %b", loaded.Mana, loaded.KnownSpells, spent.Mana, spent.KnownSpells)
	}
	for i, r := range cold.live.world.Spells() {
		if want := f.live.world.Spells()[i]; r != want {
			t.Fatalf("cold LOAD row %d = %+v, want %+v", r.ID, r, want)
		}
	}
	casts := 0
	for range 300 {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		if err := a.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		e, _ := f.live.world.Entity(mage.ID)
		if e.Mana < spent.Mana {
			casts++
		}
		spent = e
	}
	assertCurrentWorldEqual(t, f.live.world, cold.live.world, "post-load continuation")
	if f.live.world.Hash() != cold.live.world.Hash() {
		t.Fatal("post-load continuation hashes differ")
	}
	t.Logf("M10 Heal cast -> named SAV -> cold LOAD -> 300 identical steps holding %d further cast(s)", casts)
}

// secondSpellWoundNear wounds an unhurt hero once he stands within reach
// cells of the mage, so the Heal has a wound to restore. The wound used to
// come from a creature whose chase crossed the hero's route; that encounter
// depends on routes, and the healing drive does not test routes.
func secondSpellWoundNear(t *testing.T, w *sim.World, hero, mage sim.EntityID, reach int32) {
	t.Helper()
	h, _ := w.Entity(hero)
	m, _ := w.Entity(mage)
	if h.HP < h.MaxHP || max(h.X-m.X, m.X-h.X, h.Y-m.Y, m.Y-h.Y) > reach {
		return
	}
	if err := w.HeadlessDamage(hero, h.MaxHP/4); err != nil {
		t.Fatal(err)
	}
}

// secondSpellWoundSelf wounds an unhurt mage, so his own Heal has a wound
// to restore.
func secondSpellWoundSelf(t *testing.T, w *sim.World, mage sim.EntityID) {
	t.Helper()
	if m, _ := w.Entity(mage); m.HP == m.MaxHP {
		if err := w.HeadlessDamage(mage, m.MaxHP/4); err != nil {
			t.Fatal(err)
		}
	}
}

// secondSpellNearestHostile is the placed creature nearest the hero that
// carries a creature spell slot.
func secondSpellNearestHostile(t *testing.T, w *sim.World, hero sim.EntityID) sim.EntityID {
	t.Helper()
	h, _ := w.Entity(hero)
	best, dist := sim.EntityID(0), int32(-1)
	for _, e := range w.Entities() {
		if e.CreatureSpells[0].ID == 0 || !e.Alive() {
			continue
		}
		d := max(e.X-h.X, h.X-e.X) + max(e.Y-h.Y, h.Y-e.Y)
		if dist < 0 || d < dist {
			best, dist = e.ID, d
		}
	}
	if dist < 0 {
		t.Fatal("no creature carries a spell slot")
	}
	return best
}

// secondSpellBookCastWorld is a world on the installed second-game table in
// which a mage casts row id on himself through an ordinary book command.
func secondSpellBookCastWorld(t *testing.T, id uint16) *sim.World {
	t.Helper()
	archives := secondGameRoot(t)
	defs, err := LoadDefinitionsOf(archives.Containers, archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	actor := sim.Entity{ID: 1, Owner: sim.SelfSlot, X: 2, Y: 2, HP: 100, MaxHP: 100, TypeID: sim.HumanTypeID, TokenSize: 1, Speed: 4, Mind: 60, MaxMana: 1000, Mana: 1000, KnownSpells: 1 << id, ScanRange: 12}
	observer := sim.Entity{ID: 2, Owner: 2, X: 6, Y: 2, HP: 100, MaxHP: 100, TokenSize: 1, ScanRange: 12}
	script, err := sim.NewROM2Script(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := sim.NewSpelledWorld(1, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{actor, observer}, script, mapload.SpellRules(defs.Table))
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 200; n++ {
		var commands []sim.Command
		if n == 0 {
			commands = []sim.Command{sim.Cast(1, 1, sim.SpellID(id))}
		}
		sim.Step(w, commands)
		if w.HasEffectSpell(1, id) {
			return w
		}
	}
	t.Fatalf("installed row %d never attached through an ordinary book cast", id)
	return nil
}

// TestReleaseSecondGameAttachedEffectsActAsTheirOwnArms: the installed Bless
// leaves its target free to move, the installed Invisibility hides its
// target and its spell record states the duration it applies.
func TestReleaseSecondGameAttachedEffectsActAsTheirOwnArms(t *testing.T) {
	t.Run("Bless allows movement", func(t *testing.T) {
		w := secondSpellBookCastWorld(t, 20)
		sim.Step(w, []sim.Command{sim.MoveTo(1, sim.CellPoint{X: 8, Y: 2})})
		if a, _ := w.Entity(1); !a.HasTarget && a.X == 2 && a.Y == 2 {
			t.Fatalf("installed Bless blocks MoveTo: target=%v at %d,%d", a.HasTarget, a.X, a.Y)
		}
	})
	t.Run("Invisibility hides", func(t *testing.T) {
		w := secondSpellBookCastWorld(t, 12)
		if !w.InvisibleTo(1, 2) || !w.HasEffectArm(1, 15) {
			t.Fatal("installed Invisibility leaves its caster visible")
		}
	})
	t.Run("Invisibility record duration", func(t *testing.T) {
		w := secondSpellBookCastWorld(t, 12)
		invisible := secondSpellRule(t, w, 12)
		if got := sim.SpellCharacteristicsFor(testSecondGame, sim.Rules{}, sim.Entity{Mind: 100}, invisible); got.Duration != 70<<4 {
			t.Fatalf("installed Invisibility record at P70 = %d, want %d", got.Duration, 70<<4)
		}
	})
}
