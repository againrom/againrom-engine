package game

import (
	"errors"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// waitingPlacementCases are the two places companion 22 waits in: the party,
// which a town gave him to, and the registry, after a mission of his own.
var waitingPlacementCases = []struct {
	name  string
	party bool
}{{"in the party", true}, {"in the registry", false}}

// waitingPlacement plays to mission 35, which companion 23 plays alone while
// companion 22 waits and whose map places 22 as unit 31 under slot 4; mission
// 36 follows for 23. Mission 30 gave 22 a staff, body and skill of his own;
// record is he as he waits.
func waitingPlacement(t *testing.T, inParty bool, at30 ...func(f *FrontEnd)) (front func() *FrontEnd, f *FrontEnd, record mapload.PartyMember) {
	t.Helper()
	d := registryRows(t, afterRow(25, 20, `party = "npc22"`)+
		campaignFlowRow(30, `adjust = [{ character = "npc22", body = "+7", blade = 33, wear = ["Wood Staff"] }]`)+
		afterRow(35, 30, `party = "npc23"`)+afterRow(36, 35, `party = "npc23"`))
	for i := range d.Missions {
		if d.Missions[i].Number == 35 {
			d.Missions[i].MapBytes = placingMap(22)
		}
	}
	front = func() *FrontEnd {
		f := registryFront(t, registryRows(t, ""), false, inParty)
		node := func(name string) synth.RegNode {
			return synth.RegNode{Name: name, Kind: kindDir, Children: []synth.RegNode{
				{Name: "Flags", Kind: 0, Str: "Hero,Human"}, {Name: "DataBinID", Kind: kindInt, Int: 28}}}
		}
		r, err := reg.Parse(synth.Reg(kindRoot, []synth.RegNode{node("npc22"), node("npc23")}))
		if err != nil {
			t.Fatal(err)
		}
		npcs := data.LoadNPCCatalog(r)
		f.Table.NPC, f.Table.NPCCatalog, f.Table.Mods.Catalog = npcs.Defs, npcs, mod.InstallCharacters([]int32{22, 23})
		if _, err := f.SetModMissions(d); err != nil {
			t.Fatal(err)
		}
		return f
	}
	f = front()
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	openMissionFlow(t, f, 20)
	winMissionFlow(t, f, 25)
	openMissionFlow(t, f, 25)
	winRegistry(t, f)
	openMissionFlow(t, f, 30)
	for _, edit := range at30 {
		edit(f)
	}
	winMissionFlow(t, f, 35)
	record = waitingCompanion(t, f, inParty, "after mission 30")
	staff, _ := mapload.ItemByModName("Wood Staff", f.Table)
	if worn := wornCodes(record, f.Table); worn[0] != staff.Code || record.Carry == nil || record.Carry.SkillXP[data.SkillBlade] == 0 {
		t.Fatalf("companion 22 waits wearing %v (carried state %t), want the staff %#x and the experience of skill 33", worn, record.Carry != nil, staff.Code)
	}
	openMissionFlow(t, f, 35)
	if len(f.Town.guest.stash) == 0 {
		t.Fatal("the party does not wait while companion 23 plays mission 35")
	}
	return front, f, record
}

// waitingCompanion is companion 22 where he waits, held once: in the party of
// f's stash or of its town, or in the registry.
func waitingCompanion(t *testing.T, f *FrontEnd, inParty bool, when string) mapload.PartyMember {
	t.Helper()
	party := f.Carried
	_, records := f.Town.heroes(nil).parties()
	if g := f.Town.guestMission(); g != nil && len(g.stash) != 0 {
		var err error
		if party, records, _, err = f.waitingRegistry(g.stash, g.previous, g.fallen); err != nil {
			t.Fatal(err)
		}
	}
	member, joined := registryCompanion(party)
	record, waits := registryCompanion(records)
	if joined != inParty || waits == inParty {
		t.Fatalf("%s: companion 22 is in the party %t and waits in the registry %t, want %t and %t", when, joined, waits, inParty, !inParty)
	}
	if joined {
		return member
	}
	return record
}

// wornCodes are the codes of what p wears.
func wornCodes(p mapload.PartyMember, table *mapload.Table) (out [sim.EquipSlots]uint16) {
	for slot, item := range mapload.MemberItemEquipment(p, table) {
		out[slot] = item.Code
	}
	return out
}

// loadedFront is a new front end that loaded saved, a town save or one taken
// inside a mission.
func loadedFront(t *testing.T, front func() *FrontEnd, saved []byte, inTown bool) *FrontEnd {
	t.Helper()
	g := front()
	open, town, err := g.RestoreOriginal(saved)
	if err != nil || town != inTown {
		t.Fatalf("LOAD: town %t, want %t: %v", town, inTown, err)
	}
	if !inTown {
		if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

// Companion 22, waiting in the party or in the registry, stands on the map
// companion 23 plays alone with his own weapon and experience, as the map's
// unit and under its owner, the same after a SAVE and LOAD there. What he
// picks up on the map is in his one record afterwards: after
// a SAVE and LOAD in the chain's next mission, and in the town.
func TestAWaitingCompanionPlacedOnAMapPlaysAsHimself(t *testing.T) {
	for _, c := range waitingPlacementCases {
		t.Run(c.name, func(t *testing.T) {
			front, f, record := waitingPlacement(t, c.party)
			worn, xp := wornCodes(record, f.Table), record.Carry.SkillXP
			stands := func(f *FrontEnd, name string) sim.EntityID {
				t.Helper()
				id, ok := placedCompanion(f, 22)
				if !ok {
					t.Fatalf("%s: map 35 placed no companion 22", name)
				}
				e, _ := f.live.world.Entity(id)
				if got, _ := f.live.world.Equipped(id); got != worn || e.SkillXP != xp {
					t.Fatalf("%s: he wears %v with experience %v, want his own %v and %v", name, got, e.SkillXP, worn, xp)
				}
				if e.MapUnitID != 31 || e.Owner != 4 {
					t.Fatalf("%s: he is unit %d under slot %d, want the map's unit 31 under slot 4", name, e.MapUnitID, e.Owner)
				}
				return id
			}
			stands(f, "played")
			f = loadedFront(t, front, guestMissionSave(t, f), false)
			id := stands(f, "loaded")
			if !f.live.world.CheatAddItem(id, sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
				t.Fatal("the pickup was refused")
			}
			ended := func(f *FrontEnd, when string) {
				t.Helper()
				p := waitingCompanion(t, f, c.party, when)
				if got := wornCodes(p, f.Table); !carriesQuest(p) || got != worn || p.Carry == nil || p.Carry.SkillXP != xp {
					t.Fatalf("%s: he carries %v and wears %v, want the quest document and %v with his experience", when, p.Carried, got, worn)
				}
			}
			winMissionFlow(t, f, 36)
			ended(f, "after mission 35")
			openMissionFlow(t, f, 36)
			f = loadedFront(t, front, guestMissionSave(t, f), false)
			ended(f, "loaded in mission 36")
			winRegistry(t, f)
			ended(f, "in the town")
			ended(loadedFront(t, front, currentTownSave(t, f), true), "after a town LOAD")
		})
	}
}

// Companion 22, waiting in the party or in the registry, dies on the map
// companion 23 plays alone: he is dead. The party comes back without him, no
// record of him waits, and a town SAVE and LOAD keep it so.
func TestAWaitingCompanionWhoDiesOnAMapIsDead(t *testing.T) {
	for _, c := range waitingPlacementCases {
		t.Run(c.name, func(t *testing.T) {
			front, f, _ := waitingPlacement(t, c.party)
			id, ok := placedCompanion(f, 22)
			if !ok {
				t.Fatal("map 35 placed no companion 22")
			}
			if err := f.live.world.HeadlessKill(id); err != nil {
				t.Fatal(err)
			}
			tickMission(f, 32)
			winMissionFlow(t, f, 36)
			openMissionFlow(t, f, 36)
			winRegistry(t, f)
			for name, x := range map[string]*FrontEnd{"after the win": f, "after a town LOAD": loadedFront(t, front, currentTownSave(t, f), true)} {
				if _, ok := registryCompanion(x.Carried); ok || !slices.ContainsFunc(x.Carried, func(p mapload.PartyMember) bool { return p.StartingHero }) {
					t.Fatalf("%s: the party is %v, want the hero without companion 22", name, partyIDs(x.Carried))
				}
				if _, waits := x.Town.heroes(nil).lookup(companionKey(22)); waits || !x.Town.registryDead(companionKey(22)) {
					t.Fatalf("%s: a record of him waits %t, or he does not count dead", name, waits)
				}
			}
		})
	}
}

var keptRing = mapload.ModItem{Mod: "extra", Key: "ring", Code: 0x0e71, StandInCode: 0x0e02}

func keptRingMod(f *FrontEnd, on bool) *FrontEnd {
	if f.Table.Mods.Items = nil; on {
		f.Table.Mods.Items = []mapload.ModItem{keptRing}
		f.Table.Mods.Set.Mods = append(slices.Clone(f.Table.Mods.Set.Mods), mod.SetEntry{ID: keptRing.Mod, Version: "1", Digest: "e"})
	}
	return f
}

func keptRingLoad(t *testing.T, f *FrontEnd, raw []byte) *FrontEnd {
	t.Helper()
	open, town, err := f.RestoreOriginal(raw)
	if n := (*ui.ModLoadNotice)(nil); err != nil && !errors.As(err, &n) {
		t.Fatal(err)
	}
	if !town {
		if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func keptRingPlaces(t *testing.T, f *FrontEnd, playing bool) (places map[string]int, plain int) {
	t.Helper()
	places = map[string]int{}
	count := func(who string, code uint16, n int) {
		switch {
		case n != 0 && code == keptRing.Code:
			places[who] += n
		case code == keptRing.StandInCode:
			plain += n
		}
	}
	kept := func(k *keptPart, where string) {
		if k != nil {
			for _, v := range k.Things {
				places["kept "+where+" of "+v.Member] += int(v.Count)
			}
		}
	}
	people := func(party []mapload.PartyMember, out []string) {
		for _, p := range party {
			if !slices.Contains(out, registryKey(p)) {
				for _, it := range mapload.MemberCarriedItems(p, f.Table) {
					count(registryKey(p), it.Code, 1)
				}
			}
		}
	}
	kept(f.Town.kept, "in the game")
	_, records := f.Town.heroes(nil).parties()
	if !playing {
		people(slices.Concat(f.Carried, records), nil)
		return places, plain
	}
	g := f.Town.guestMission()
	ids, names := slices.Clone(f.live.mission.ids), partyIDs(f.live.mission.party)
	for _, id := range g.placedActors(f.live.mission.state.Start.Roster) {
		ids, names = append(ids, id), append(names, registryKey(f.live.mission.state.Start.Roster[id]))
	}
	for i, id := range ids {
		pack, _ := f.live.world.CarriedStacks(id)
		for _, s := range pack {
			count(names[i], s.Code, int(s.Count))
		}
	}
	party, waiting, stashed, err := f.waitingRegistry(g.stash, g.previous, slices.Concat(g.fallen, names))
	if err != nil {
		t.Fatal(err)
	}
	people(slices.Concat(party, waiting), names)
	kept(stashed, "in the stash")
	return places, plain
}

func TestAKeptThingHasOnePlace(t *testing.T) {
	give := func(t *testing.T, f *FrontEnd, who string) {
		t.Helper()
		i := slices.Index(partyIDs(f.live.mission.party), who)
		if i < 0 || !f.live.world.CheatAddItem(f.live.mission.ids[i], sim.PlainStack(keptRing.Code, 1)) {
			t.Fatalf("%s of %v took no ring", who, partyIDs(f.live.mission.party))
		}
	}
	const hero, mate, guest = "hero", "npc:22", "npc:23"
	chain := func(first, second string, loads ...bool) func(t *testing.T, who string) (func() *FrontEnd, *FrontEnd) {
		return func(t *testing.T, who string) (func() *FrontEnd, *FrontEnd) {
			rows := afterRow(35, 30, first) + afterRow(36, 35, second)
			front := func() *FrontEnd { return registryFront(t, registryRows(t, rows), false, true) }
			f := keptRingMod(front(), true)
			openMissionFlow(t, f, 10)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			winMissionFlow(t, f, 0)
			openMissionFlow(t, f, 30)
			give(t, f, who)
			for _, on := range loads {
				f = keptRingLoad(t, keptRingMod(front(), on), guestMissionSave(t, f))
			}
			winMissionFlow(t, f, 35)
			openMissionFlow(t, f, 35)
			return front, f
		}
	}
	placed := func(inParty bool) func(t *testing.T, who string) (func() *FrontEnd, *FrontEnd) {
		return func(t *testing.T, who string) (func() *FrontEnd, *FrontEnd) {
			front, f, _ := waitingPlacement(t, inParty, func(f *FrontEnd) {
				if keptRingMod(f, true); who == mate && inParty {
					give(t, f, who)
				} else if who == mate {
					g := f.Town.guestMission()
					packLostPosition(g.member, sim.PlainItem(keptRing.Code))
				}
			})
			if who == guest {
				give(t, f, who)
			}
			return front, f
		}
	}
	both := `party = ["hero", "npc22"]`
	for _, c := range []struct {
		name, owner string
		start       func(t *testing.T, who string) (func() *FrontEnd, *FrontEnd)
	}{
		{"waits, then plays", mate, chain(`party = "hero"`, `party = "npc22"`)},
		{"plays, then waits", mate, chain(both, `party = "hero"`)},
		{"plays twice", mate, chain(`party = "npc22"`, `party = "npc22"`)},
		{"waits twice", mate, chain(`party = "hero"`, `party = "hero"`)},
		{"is changed while he waits", mate, chain("party = \"hero\"\nadjust = [{ character = \"npc22\", body = \"+1\" }]", `party = "hero"`)},
		{"plays, then waits", hero, chain(`party = "hero"`, `party = "npc22"`)},
		{"plays twice", hero, chain(both, `party = "hero"`)},
		{"waits twice, his ring kept before", hero, chain(`party = "npc22"`, `party = "npc22"`, false)},
		{"waits, then plays, his ring kept before", mate, chain(`party = "hero"`, `party = "npc22"`, false)},
		{"plays, then waits, his ring kept before", mate, chain(both, `party = "hero"`, false)},
		{"waits twice", hero, chain(`party = "npc22"`, `party = "npc22"`)},
		{"stands on the map of guests, of the party", mate, placed(true)},
		{"stands on the map of guests, of the registry", mate, placed(false)},
		{"never joins", guest, placed(true)},
	} {
		t.Run(c.owner+" "+c.name, func(t *testing.T) {
			front, f := c.start(t, c.owner)
			raw := guestMissionSave(t, f)
			for _, loads := range [][2]string{{"off", "off"}, {"off", "on"}, {"on", "off"}, {"on", "on"}, {"off", ""}, {"on", ""}} {
				check := func(at string, f *FrontEnd, playing bool) map[string]int {
					t.Helper()
					places, plain := keptRingPlaces(t, f, playing)
					n := 0
					for _, v := range places {
						n += v
					}
					if n != 1 || plain != 0 {
						t.Errorf("LOADs %q, %s: rings %v and %d plain things, want one ring", loads, at, places, plain)
					}
					return places
				}
				f := keptRingLoad(t, keptRingMod(front(), loads[0] == "on"), raw)
				check("link 1", f, true)
				winMissionFlow(t, f, 36)
				openMissionFlow(t, f, 36)
				check("link 2 begun", f, true)
				if loads[1] != "" {
					f = keptRingLoad(t, keptRingMod(front(), loads[1] == "on"), guestMissionSave(t, f))
					check("link 2", f, true)
				}
				winRegistry(t, f)
				check("home", f, false)
				saved := modTownSave(t, f)
				if loads[0] == "off" {
					f = keptRingLoad(t, keptRingMod(front(), false), saved)
					check("home, mod off", f, false)
					saved = modTownSave(t, f)
				}
				f = keptRingLoad(t, keptRingMod(front(), true), saved)
				if places := check("home, mod on", f, false); places[c.owner] != 1 {
					t.Errorf("LOADs %q, home with the mod on: rings %v, want %s to have it", loads, places, c.owner)
				}
			}
		})
	}
}

func TestAThingOfAnAbsentModWaitsWithItsWaitingOwner(t *testing.T) {
	ring, modded := keptRing, keptRingMod
	load := func(f *FrontEnd, raw []byte) *FrontEnd { t.Helper(); return keptRingLoad(t, f, raw) }
	played := func(f *FrontEnd, code uint16) (n uint32) {
		for _, id := range f.live.mission.ids {
			pack, _ := f.live.world.CarriedStacks(id)
			for _, s := range pack {
				if s.Code == code {
					n += s.Count
				}
			}
		}
		return n
	}
	held := func(f *FrontEnd, who string, code uint16) (n int) {
		for _, p := range f.Carried {
			for _, it := range mapload.MemberCarriedItems(p, f.Table) {
				if p.ID == who && it.Code == code {
					n++
				}
			}
		}
		return n
	}
	waits := func(f *FrontEnd) int {
		if f.Town.kept == nil {
			return 0
		}
		return len(f.Town.kept.Things)
	}

	t.Run("the mod comes back in the guest's mission", func(t *testing.T) {
		front, f, _ := waitingPlacement(t, true)
		g := f.Town.guestMission()
		party, _, _, err := f.waitingRegistry(g.stash, g.previous, g.fallen)
		if err != nil || len(party) == 0 {
			t.Fatal("nobody waits:", err)
		}
		hero := party[0].ID
		f.Town.kept = &keptPart{Things: []keptThing{newKeptThing(keptHolder{Member: hero}, modMarkItem{Mod: ring.Mod, Key: ring.Key, Code: ring.Code}, sim.PlainItem(ring.Code), 1, 0, "")}}
		raw := guestMissionSave(t, f)
		for range 2 {
			f = load(modded(front(), true), raw)
			if n := played(f, ring.Code); n != 0 || waits(f) != 1 {
				t.Fatalf("in the guest's mission she has %d rings and %d wait, want none and 1", n, waits(f))
			}
			raw = guestMissionSave(t, f)
		}
		winMissionFlow(t, f, 36)
		openMissionFlow(t, f, 36)
		winRegistry(t, f)
		if f = load(modded(front(), true), modTownSave(t, f)); held(f, hero, ring.Code) != 1 || waits(f) != 0 {
			t.Fatalf("home the hero has %d rings and %d wait, want 1 and none", held(f, hero, ring.Code), waits(f))
		}
	})

	t.Run("the waiting companion plays the next link", func(t *testing.T) {
		rows := afterRow(35, 30, `party = "hero"`) + afterRow(36, 35, `party = "npc22"`)
		front := func(on bool) *FrontEnd { return modded(registryFront(t, registryRows(t, rows), false, true), on) }
		f := front(true)
		openMissionFlow(t, f, 10)
		winMissionFlow(t, f, 20)
		openMissionFlow(t, f, 20)
		winMissionFlow(t, f, 0)
		openMissionFlow(t, f, 30)
		i := slices.IndexFunc(f.live.mission.party, func(p mapload.PartyMember) bool { return p.CompanionNPC == 22 })
		if i < 0 || !f.live.world.CheatAddItem(f.live.mission.ids[i], sim.PlainStack(ring.Code, 1)) {
			t.Fatal("companion 22 took no ring")
		}
		who := f.live.mission.party[i].ID
		winMissionFlow(t, f, 35)
		openMissionFlow(t, f, 35)
		f = load(front(false), guestMissionSave(t, f))
		winMissionFlow(t, f, 36)
		openMissionFlow(t, f, 36)
		if n := played(f, ring.StandInCode); n != 0 {
			t.Fatalf("with the mod off he plays link 36 with %d plain things", n)
		}
		winRegistry(t, f)
		if waits(f) != 1 || held(f, who, ring.StandInCode) != 0 {
			t.Fatalf("home %d things wait and he has %d plain ones, want 1 and none", waits(f), held(f, who, ring.StandInCode))
		}
		f = load(front(true), modTownSave(t, f))
		if held(f, who, ring.Code) != 1 || held(f, who, ring.StandInCode) != 0 || waits(f) != 0 {
			t.Fatalf("with the mod on again he has %d rings and %d plain things, %d wait, want 1, none, none", held(f, who, ring.Code), held(f, who, ring.StandInCode), waits(f))
		}
	})
}
