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
func waitingPlacement(t *testing.T, inParty bool) (front func() *FrontEnd, f *FrontEnd, record mapload.PartyMember) {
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
		if party, records, err = f.waitingRegistry(g.stash, g.previous, g.fallen); err != nil {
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

func TestAThingOfAnAbsentModWaitsWithItsWaitingOwner(t *testing.T) {
	ring := mapload.ModItem{Mod: "extra", Key: "ring", Code: 0x0e71, StandInCode: 0x0e02}
	modded := func(f *FrontEnd, on bool) *FrontEnd {
		if f.Table.Mods.Items = nil; on {
			f.Table.Mods.Items = []mapload.ModItem{ring}
			f.Table.Mods.Set.Mods = append(slices.Clone(f.Table.Mods.Set.Mods), mod.SetEntry{ID: ring.Mod, Version: "1", Digest: "e"})
		}
		return f
	}
	load := func(f *FrontEnd, raw []byte) *FrontEnd {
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
		party, _, err := f.waitingRegistry(g.stash, g.previous, g.fallen)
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
