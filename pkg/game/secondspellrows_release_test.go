package game

import (
	"reflect"
	"testing"

	"againrom/pkg/sim"
)

// TestReleaseSecondCampaignStoneCurseAndSummonSurviveSAVEAndColdLOAD: a
// generated mage hero enters campaign mission 10, learns every spell by the
// unlocked #modify cheat, casts Summon at itself (R2-ENGINE-455) and then
// Stone Curse at the creature it made (R2-ENGINE-025, R2-ENGINE-454). A named
// SAV and a cold LOAD give equal actors, the creature and the hold included,
// and equal effect records, stream and tick; the cold World's own SAV and cold LOAD give an equal World, and the next
// ticks stay equal.
func TestReleaseSecondCampaignStoneCurseAndSummonSurviveSAVEAndColdLOAD(t *testing.T) {
	f, app := secondGeneratedMage(t, false)
	// Summon needs 100 mana; the generated mage holds 99 at Astral 10, and a
	// skill rises only at the next level's mark (R2-ENGINE-480), so the hero
	// enters at Astral 11, which gives him 100.
	if f.Carried[0].Carry != nil || f.Carried[0].Hero.Skill[5] != 10 {
		t.Fatalf("generated mage carries %v at Astral %d, want no carried state at 10", f.Carried[0].Carry, f.Carried[0].Hero.Skill[5])
	}
	f.Carried[0].Hero.Skill[5] = 11
	for _, target := range []string{"TAVERN", "TALK 517"} {
		if err := app.HeadlessActivate(target); err != nil {
			t.Fatal(err)
		}
	}
	for app.HeadlessActivate("notice") == nil {
	}
	for _, target := range []string{"EXIT", "GATES", "mission 10"} {
		if err := app.HeadlessActivate(target); err != nil {
			t.Fatal(err)
		}
	}
	for range 20 {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	dismissSecondMissionDialogue(t, app, f.live)
	app.Layout(1024, 768)
	f.live.stopped = true
	mw := f.live
	id := mw.mission.ids[0]
	secondCheatUnlock(t, f, app)
	secondCheatWantReply(t, f, secondCheatLines(t, f, app, "#modify self +spells"), 7, sim.SelfSlot)
	// Automatic casting at a level with no target class casts nothing, so the
	// waits below refill mana for the two casts. Off is not used: a second-game
	// Player set to Off reads the default Average again.
	mw.pending = append(mw.pending, sim.SetPlayerParameter(sim.SelfSlot, sim.PlayerParameterAutoCast, int32(sim.AutoCastMinimum)))
	hero := releaseEntity(t, mw, id)
	t.Logf("hero %d: mana %d of %d, Astral skill %d, known %#x", id, hero.Mana, hero.MaxMana, hero.Skill[5], hero.KnownSpells)
	for n := 0; n < 80 && releaseEntity(t, mw, id).Mana < min(releaseEntity(t, mw, id).MaxMana, 160); n++ {
		f.LiveAdvance(100)
		if err := mw.world.HeadlessHeal(id); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("after the wait: tick %d, mana %d of %d, regen %d/%d, autocast %#x", mw.world.Tick(), releaseEntity(t, mw, id).Mana, releaseEntity(t, mw, id).MaxMana, releaseEntity(t, mw, id).ManaRegeneration, releaseEntity(t, mw, id).ManaRegenPeriod, mw.world.AutoCast(sim.SelfSlot))
	known := map[sim.EntityID]bool{}
	for _, e := range mw.world.Entities() {
		known[e.ID] = true
	}

	t.Logf("Summon admission: %q, Stone Curse admission at the hero: %q", mw.world.BookSpellRefusal(id, id, 25), mw.world.BookSpellRefusal(id, id, 18))
	mw.pending = append(mw.pending, sim.Cast(id, id, 25))
	f.LiveAdvance(60)
	var creature sim.Entity
	for _, e := range mw.world.Entities() {
		if !known[e.ID] {
			creature = e
		}
	}
	hero = releaseEntity(t, mw, id)
	g, h := savedGroupOf(mw.world, creature.ID), savedGroupOf(mw.world, id)
	if creature.ID == 0 || creature.Owner != hero.Owner || g == nil || h == nil || g.ID == h.ID || len(g.Members) != 1 || g.OwnerID != h.OwnerID || g.ContainerID != h.ContainerID {
		t.Fatalf("Summon made actor %d owner %d Group %+v for hero owner %d Group %+v", creature.ID, creature.Owner, g, hero.Owner, h)
	}
	t.Logf("summoned actor %d type %d at %d,%d (%+d,%+d from the hero), group %d; hero mana %d", creature.ID, creature.TypeID, creature.X, creature.Y, creature.X-hero.X, creature.Y-hero.Y, g.ID, hero.Mana)

	// Each cast queues on the first tick the mana allows; the check reads
	// the curse, 0..26 ticks here (R2-ENGINE-025), as it lands.
	for try := 0; try < 4 && !mw.world.HasEffectArm(creature.ID, 20); try++ {
		for n := 0; n < 20000 && mw.world.BookSpellRefusal(id, creature.ID, 18) != ""; n++ {
			f.LiveAdvance(1)
		}
		h := releaseEntity(t, mw, id)
		t.Logf("try %d: tick %d, hero hp %d/%d mana %d/%d, cast wait %d, admission %q", try, mw.world.Tick(), h.HP, h.MaxHP, h.Mana, h.MaxMana, h.CastWait, mw.world.BookSpellRefusal(id, creature.ID, 18))
		mw.pending = append(mw.pending, sim.Cast(id, creature.ID, 18))
		for n := 0; n < 60 && !mw.world.HasEffectArm(creature.ID, 20); n++ {
			f.LiveAdvance(1)
		}
	}
	var curse sim.ActiveEffect
	for _, e := range mw.world.ActiveEffects() {
		if e.Target == creature.ID && e.Spell == 18 {
			curse = e
		}
	}
	if curse.Spell != 18 || curse.Caster != id || curse.Kind != sim.EffectNone || curse.Remaining == 0 {
		t.Fatalf("Stone Curse on the creature: %+v", mw.world.ActiveEffects())
	}
	t.Logf("Stone Curse on actor %d: remaining %d", creature.ID, curse.Remaining)

	out := secondMissionSaveDirectory(t)
	secondMissionNamedSave(t, f, app, out, "Spell rows")
	cold, coldApp := secondMissionColdAt(t, out, secondSaveFile(t, out, "Spell rows"), 10)
	cold.live.stopped = true
	// No SAV record holds the creature's caster key (R2-SESSION-326); our
	// document states its summoner, so the cold LOAD equals the saved World in
	// every actor field and counts the creature against the summoned limit
	// (R2-ENGINE-776).
	// The LOAD gives the party's units, the creature too, the thresholds of the
	// program's Retreat setting (R2-ENGINE-613, R2-ENGINE-1499).
	mw.world.SetRetreatMode(mw.localSlot, int32(f.labels.retreat))
	// The LOAD gives him the automatic casting of the options too, in the place
	// of the level the order above set.
	if !mw.world.SetAutoCast(mw.localSlot, cold.live.world.AutoCast(mw.localSlot)) {
		t.Fatal("the automatic casting of the LOAD was refused")
	}
	assertCurrentWorldEqual(t, mw.world, cold.live.world, "cold LOAD")
	if got := cold.live.world.Actions(); !summonedBy(got, creature.ID, id) {
		t.Fatal("cold LOAD lost the summoner of the creature")
	}
	// Beyond the actors, the saved World and its cold LOAD hold the same
	// effect records (the curse's remaining time, caster, kind and magnitude
	// included), the same stream and the same tick: at SAVE time no world
	// pass has drawn for the key yet.
	if want, got := mw.world.ActiveEffects(), cold.live.world.ActiveEffects(); !reflect.DeepEqual(want, got) {
		t.Fatalf("cold LOAD changed the effect records: %+v / %+v", want, got)
	}
	if want, got := mw.world.RandomState(), cold.live.world.RandomState(); want != got {
		t.Fatalf("cold LOAD changed the stream: %#x / %#x", want, got)
	}
	if want, got := mw.world.Tick(), cold.live.world.Tick(); want != got {
		t.Fatalf("cold LOAD changed the tick: %d / %d", want, got)
	}
	if !cold.live.world.HasEffectArm(creature.ID, 20) {
		t.Fatal("cold LOAD lost the hold")
	}
	// The creatures mission start declares for Summon are not in the
	// World's byte form; a LOAD without them refuses every later Summon.
	if got, want := len(cold.live.world.SpellCreatures()), len(mw.world.SpellCreatures()); got != want || got == 0 {
		t.Fatalf("cold LOAD declares %d Summon creatures, the saved World %d", got, want)
	}
	// A SAVE of the cold World and its cold LOAD give an equal World, and the
	// next ticks stay equal.
	secondMissionNamedSave(t, cold, coldApp, out, "Spell rows again")
	again, _ := secondMissionColdAt(t, out, secondSaveFile(t, out, "Spell rows again"), 10)
	again.live.stopped = true
	assertCurrentWorldEqual(t, cold.live.world, again.live.world, "second cold LOAD")
	for range 8 {
		cold.LiveAdvance(1)
		again.LiveAdvance(1)
		assertCurrentWorldEqual(t, cold.live.world, again.live.world, "next tick")
	}
	t.Logf("SAV, cold LOAD, its SAV and cold LOAD and 8 next ticks equal; World hash %#x", cold.live.world.Hash())
}

// summonedBy reports whether a states caster as the summoner of creature.
func summonedBy(a sim.ActionContinuations, creature, caster sim.EntityID) bool {
	for _, v := range a.Actors {
		if v.Entity == creature {
			return v.Summoner != nil && *v.Summoner == caster
		}
	}
	return false
}
