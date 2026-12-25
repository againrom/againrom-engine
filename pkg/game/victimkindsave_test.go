package game

import (
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// victimKindMission is mission 10 with three creatures of Player 2 placed by
// the server ids 9201, 9202 and 9201, each of 1 hit point and value 100.
func victimKindMission() secondMissionContent {
	row := func(server int32) []int32 {
		p := make([]int32, 62)
		for i := range p {
			p[i] = -1
		}
		p[4], p[29], p[30], p[37], p[55] = 1, 71, 1, 100, server
		return p
	}
	c := secondMissionContent{side: 128, players: 2, creatures: map[int]dbEntry{}}
	for i, server := range []int32{9201, 9202, 9201} {
		c.creatures[2+i] = dbEntry{name: "Kind" + string(rune('A'+i)), params: row(server)}
		c.units = append(c.units, alm.Unit{X: uint32(70+4*i)<<8 | 0x80, Y: 70<<8 | 0x80, ClassID: 9, ClassSubID: 1,
			ServerID: uint32(server), Owner: 2, UnitID: uint16(11 + i), GroupID: 6})
	}
	return c
}

// victimKindKill places the creature of map unit id beside the hero and
// has the hero strike it until it falls.
func victimKindKill(t *testing.T, f *FrontEnd, hero sim.EntityID, id uint16) {
	t.Helper()
	w := f.live.world
	var victim sim.Entity
	found := false
	for _, e := range w.Entities() {
		if e.MapUnitID == id {
			victim, found = e, true
		}
	}
	if !found {
		t.Fatalf("no map unit %d", id)
	}
	victimKindKillActor(t, f, hero, victim.ID)
}

// victimKindKillActor places the victim beside the hero and has the hero
// strike it until it is dead: the kill counts at the death, not at zero health
// (AI-866 moves the draws, so the first blow may only down it).
func victimKindKillActor(t *testing.T, f *FrontEnd, hero, victim sim.EntityID) {
	t.Helper()
	w := f.live.world
	h, _ := w.Entity(hero)
	if err := w.HeadlessPlace(victim, h.X+1, h.Y); err != nil {
		t.Fatalf("actor %d cannot stand beside the hero: %v", victim, err)
	}
	f.live.strike(uint32(hero), uint32(victim))
	for range 3000 {
		f.live.tick()
		if v, _ := w.Entity(victim); v.Dead() {
			return
		}
	}
	t.Fatalf("the hero did not kill actor %d", victim)
}

// untilTorn ticks until the teardown of the three creatures, which counts a
// kill (R2-ENGINE-772).
func untilTorn(t *testing.T, f *FrontEnd) {
	t.Helper()
	for range 6000 {
		if !slices.ContainsFunc(f.live.world.Entities(), func(e sim.Entity) bool {
			return e.MapUnitID >= 11 && e.MapUnitID <= 13 && !e.CorpseDecayed
		}) {
			return
		}
		f.live.tick()
	}
	t.Fatal("the bodies were not torn down")
}

// strikeStandingBody has the hero strike a body that still answers an attack
// when he strikes none.
func strikeStandingBody(f *FrontEnd, hero sim.EntityID) {
	if h, _ := f.live.world.Entity(hero); h.HasAttackTarget {
		return
	}
	for _, e := range f.live.world.Entities() {
		if e.MapUnitID >= 11 && e.MapUnitID <= 13 && e.Dead() && e.OrdinaryTargetable() {
			f.live.strike(uint32(hero), uint32(e.ID))
			return
		}
	}
}

// attackedBodies lists the fallen bodies, still targetable, that an actor's
// attack order names.
func attackedBodies(w *sim.World) []sim.EntityID {
	var ids []sim.EntityID
	for _, e := range w.Entities() {
		if !e.HasAttackTarget || e.AttackTargetKind != sim.AttackTargetUnit {
			continue
		}
		if v, ok := w.Entity(e.AttackTarget); ok && v.Dead() && v.OrdinaryTargetable() {
			ids = append(ids, e.AttackTarget)
		}
	}
	return ids
}

func targetedNow(w *sim.World) []sim.EntityID {
	var ids []sim.EntityID
	for _, e := range w.Entities() {
		if e.HasAttackTarget {
			ids = append(ids, e.ID, e.AttackTarget)
		}
	}
	return ids
}

// bodyDecayedUnderAttack reports whether a body an attack order named before
// the tick is no longer targetable after it.
func bodyDecayedUnderAttack(w *sim.World, before []sim.EntityID) bool {
	for _, id := range before {
		if v, ok := w.Entity(id); ok && !v.OrdinaryTargetable() {
			return true
		}
	}
	return false
}

// A SAVE on the tick a corpse decays under an attack order succeeds, and the
// game loaded from it continues as the running game does.
func TestSaveOnTheTickATargetedCorpseDecays(t *testing.T) {
	f, app, screen, dir := secondBagFrontOf(t, nil, victimKindMission())
	secondBagEnter(t, f, app, screen)
	hero := f.live.mission.ids[0]
	victimKindKill(t, f, hero, 11)
	victimKindKill(t, f, hero, 12)
	victimKindKill(t, f, hero, 13)
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	type follower struct {
		cold  *FrontEnd
		steps int
	}
	var seen []string
	var following []follower
	for range 600 {
		// A loaded copy follows without orders, so none is given beside it.
		if len(following) == 0 {
			strikeStandingBody(f, hero)
		}
		before := attackedBodies(f.live.world)
		f.live.tick()
		kept := following[:0]
		for _, c := range following {
			c.cold.live.tick()
			if c.steps++; c.steps == 40 {
				assertCurrentWorldEqual(t, f.live.world, c.cold.live.world, "cold LOAD")
				continue
			}
			kept = append(kept, c)
		}
		following = kept
		if !bodyDecayedUnderAttack(f.live.world, before) {
			continue
		}
		if err := app.HeadlessGameMenuAction("save"); err != nil {
			t.Fatal(err)
		}
		entries, err := secondSaveFiles(dir, seen...)
		if err != nil || len(entries) != 1 {
			t.Fatalf("mission SAVE on the tick body %v decayed: %+v %v: %s", before, entries, err, app.HeadlessMessage())
		}
		seen = append(seen, entries[0].Name)
		cold, _ := secondMissionLoadOf(t, victimKindMission(), dir, entries[0].Name)
		if cold.live == nil {
			t.Fatal("the cold LOAD opened no mission")
		}
		following = append(following, follower{cold: cold})
	}
	if len(seen) < 2 {
		t.Fatalf("%d bodies stopped being targetable under an attack order, want at least 2", len(seen))
	}
}

// A new game's mission counts its placed creatures under their kind words,
// the low word of each Units row's server id (R2-ENGINE-1157,
// R2-ENGINE-525); the hero's list and every
// actor's kind word cross a mission SAVE and a cold LOAD with the complete
// World.
func TestSecondGameVictimListCrossesSaveAndColdLoad(t *testing.T) {
	f, app, screen, dir := secondBagFrontOf(t, nil, victimKindMission())
	secondBagEnter(t, f, app, screen)
	hero := f.live.mission.ids[0]
	victimKindKill(t, f, hero, 11)
	victimKindKill(t, f, hero, 12)
	victimKindKill(t, f, hero, 13)
	untilTorn(t, f)
	h, _ := f.live.world.Entity(hero)
	list := h.Values().VictimKinds
	if want := []sim.VictimKindCount{{Kind: 9201, Count: 1}, {Kind: 9202}}; !slices.Equal(list, want) {
		t.Fatalf("the hero's list is %+v, want %+v", list, want)
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessGameMenuAction("save"); err != nil {
		t.Fatal(err)
	}
	entries, err := secondSaveFiles(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("mission SAVE: %+v %v: %s", entries, err, app.HeadlessMessage())
	}
	cold, _ := secondMissionLoadOf(t, victimKindMission(), dir, entries[0].Name)
	if cold.live == nil {
		t.Fatal("the cold LOAD opened no mission")
	}
	loaded, _ := cold.live.world.Entity(hero)
	if got := loaded.Values().VictimKinds; !slices.Equal(got, list) {
		t.Fatalf("the loaded hero's list is %+v, want %+v", got, list)
	}
	assertCurrentWorldEqual(t, f.live.world, cold.live.world, "cold LOAD")
}

// The list goes home with the hero, through the town's SAVE and LOAD and into
// the next mission (R2-ENGINE-2978); a new member brings none.
func TestSecondGameVictimListGoesThroughTheTown(t *testing.T) {
	f, app, screen, _ := secondBagFrontOf(t, nil, victimKindMission())
	secondBagEnter(t, f, app, screen)
	ms := f.live.mission
	victimKindKill(t, f, ms.ids[0], 11)
	victimKindKill(t, f, ms.ids[0], 12)
	victimKindKill(t, f, ms.ids[0], 13)
	untilTorn(t, f)
	list := []sim.VictimKindCount{{Kind: 9201, Count: 1}, {Kind: 9202}}
	next := func(name string, party []mapload.PartyMember, want []sim.VictimKindCount) {
		t.Helper()
		w, st, err := mapload.StartMission(ms.state.Map, f.Table, mapload.DifficultyNormal, party)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if e, _ := w.Entity(st.IDs[0]); !slices.Equal(e.Values().VictimKinds, want) {
			t.Fatalf("%s: the next mission's hero has the list %+v, want %+v", name, e.Values().VictimKinds, want)
		}
	}
	carried, _, err := currentMissionCityParty(f.live.world, nil, ms.party, ms.ids, nil, f.Table, keptMotions(f.live.world, nil))
	if err != nil {
		t.Fatal(err)
	}
	next("the way home", carried, list)

	town := skillRankLoadFront(t, [data.SkillSlots]int32{1, 1, 1, 1, 1, 1})
	member := town.live.mission.state.Party[0]
	member.KnownSpells, member.Book = 0, sim.Spellbook{State: sim.BookAbsent}
	member.SpellbookPresent, member.SpellbookRestored = false, true
	for _, want := range [][]sim.VictimKindCount{list, nil} {
		member.Kept = &mapload.KeptActor{Done: 1, Deadline: 577, VictimKinds: want}
		doc, _ := skillRankCityDocument(t, []mapload.PartyMember{member}, town.Table)
		a, err := readCurrentActions(&doc)
		if err != nil {
			t.Fatal(err)
		}
		party, chars, _, err := restoreCurrentCityParty(&doc, a, town.Table)
		if err != nil || len(party) != 1 {
			t.Fatalf("the town's LOAD: %d members, %v", len(party), err)
		}
		keepLoadedTownActors(party, chars, town.Table)
		var got []sim.VictimKindCount
		if k := party[0].Kept; k != nil {
			got = k.VictimKinds
		}
		if !slices.Equal(got, want) {
			t.Fatalf("the town's LOAD holds the list %+v, want %+v", got, want)
		}
	}
	ms.party[0].Kept = nil
	next("a new member", ms.party, nil)
}
