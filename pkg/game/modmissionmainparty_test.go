package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// afterRow is a mod mission row played after mission after's win.
func afterRow(number, after int, fields string) string {
	return fmt.Sprintf("[[mission]]\nkey = \"after%d\"\nnumber = %d\nmap = \"after.alm\"\nafter = %d\n%s\n", number, number, after, fields)
}

// afterRows are the rows of source, each map one whose script drops the
// party at 16,16.
func afterRows(t *testing.T, source string) mod.MissionData {
	t.Helper()
	d := campaignFlowRows(t, source)
	for i := range d.Missions {
		d.Missions[i].MapBytes = synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "after", Type7Payload: scriptPayload([]scriptNode{{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}}}, nil)})
	}
	return d
}

// carriesQuest reports that member p carries the quest document.
func carriesQuest(p mapload.PartyMember) bool {
	return slices.ContainsFunc(p.CarriedItems, func(i sim.ItemInstance) bool { return i.Code == uint16(data.QuestDocumentCode) })
}

// mainPartyMember is the member of f's carried party with identity id.
func mainPartyMember(t *testing.T, f *FrontEnd, id string) mapload.PartyMember {
	t.Helper()
	i := slices.IndexFunc(f.Carried, func(p mapload.PartyMember) bool { return p.ID == id })
	if i < 0 {
		t.Fatalf("the party %v holds no %s", partyIDs(f.Carried), id)
	}
	return f.Carried[i]
}

// A mission after mission 20's win that lands the main party opens with the
// party as mission 20 left it and the town's purse; what it gains there
// (loot, gold) is carried by the campaign carry into the town
// mission 20's win opens, which grants its companion as without the mod,
// and into the next mission. A SAVE and cold LOAD inside the mission and a
// town SAVE and LOAD after it keep that state.
func TestModMissionAfterAWinPlaysTheMainParty(t *testing.T) {
	d := afterRows(t, afterRow(25, 20, "party = \"main\""))
	if m := d.Missions[0]; !m.MainParty || m.Kind != mod.MissionGuest || m.After != 20 {
		t.Fatalf("the row reads %+v", m)
	}
	f := campaignFlowFront(t, d)
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	openMissionFlow(t, f, 20)
	winMissionFlow(t, f, 25)
	if g := f.Town.guest; g == nil || !g.mission.MainParty || g.stash != nil || !f.missionIdentity(25).guest {
		t.Fatalf("mission 20's win started %+v", g)
	}
	before, gold := partyIDs(f.Carried), f.Town.Gold()
	hero := f.Carried[0].ID
	openMissionFlow(t, f, 25)
	if got := partyIDs(f.liveParty); !slices.Equal(got, before) {
		t.Fatalf("mission 25 opened with %v, the main party is %v", got, before)
	}
	if got := f.live.world.Purse(sim.SelfSlot); got != uint32(gold) {
		t.Fatalf("mission 25's purse is %d, the town holds %d", got, gold)
	}
	if !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
		t.Fatal("the loot was refused")
	}
	f.live.world.CheatAddGold(sim.SelfSlot, 37)
	saved := guestMissionSave(t, f)
	winMissionFlow(t, f, 0)

	g := campaignFlowFront(t, d)
	open, town, err := g.RestoreOriginal(saved)
	if err != nil || town {
		t.Fatalf("LOAD inside mission 25: %t %v", town, err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	if !g.Town.guest.mission.MainParty || !g.Town.guest.playing(25) || g.liveMission != 25 {
		t.Fatal("the LOAD lost the main party's link")
	}
	winMissionFlow(t, g, 0)

	control := campaignFlowFront(t, mod.MissionData{})
	openMissionFlow(t, control, 10)
	winMissionFlow(t, control, 20)
	openMissionFlow(t, control, 20)
	winMissionFlow(t, control, 0)
	for name, x := range map[string]*FrontEnd{"played": f, "loaded": g} {
		member := mainPartyMember(t, x, hero)
		switch {
		case x.Town.guest != nil || !x.Town.Open() || x.Town.Chapter() != 30 || x.Offered != 30:
			t.Fatalf("%s: town open %t chapter %d offered %d guest %v", name, x.Town.Open(), x.Town.Chapter(), x.Offered, x.Town.guest != nil)
		case !carriesQuest(member):
			t.Fatalf("%s: the hero came home without what mission 25 gave him", name)
		case x.Town.Gold() != gold+37:
			t.Fatalf("%s: town gold %d, want %d", name, x.Town.Gold(), gold+37)
		}
		if _, ok := guestMember(x); !ok {
			t.Fatalf("%s: the town of chapter 30 did not grant its companion", name)
		}
		if got, want := len(x.Carried), len(control.Carried); got != want {
			t.Fatalf("%s: party of %d, the town without the mod holds %d", name, got, want)
		}
	}
	raw := currentTownSave(t, f)
	// A LOAD inside any mission writes the actors' records apart from
	// straight play, so the two towns compare by campaign record, and by the
	// party's gains above.
	ca, _ := json.Marshal(autoGetCampaign(t, raw))
	cb, _ := json.Marshal(autoGetCampaign(t, currentTownSave(t, g)))
	if !bytes.Equal(ca, cb) {
		t.Fatalf("the town after a LOAD inside mission 25 records another campaign:\n%s\n%s", ca, cb)
	}
	cold := campaignFlowFront(t, d)
	if _, town, err := cold.RestoreOriginal(raw); err != nil || !town {
		t.Fatalf("town LOAD: %t %v", town, err)
	}
	if winRouteParty(cold.Carried) != winRouteParty(f.Carried) || !bytes.Equal(raw, currentTownSave(t, cold)) {
		t.Fatal("the town LOAD changed the party or its SAV")
	}
	openMissionFlow(t, cold, 30)
	items, _ := cold.live.world.CarriedStacks(cold.live.mission.ids[0])
	found := false
	for _, item := range items {
		found = found || item.Code == uint16(data.QuestDocumentCode)
	}
	if !found {
		t.Fatal("mission 30 opened the hero without mission 25's loot")
	}
}

// A chain mixes the landings: a companion link after a main-party link plays
// the companion alone while the party waits as the main link left it, and a
// main-party link after a companion link plays the party as the win before
// the chain left it; either way the town gets the main party's state and the
// companion's record joins there.
func TestModMissionChainMixesMainPartyAndCompanionLinks(t *testing.T) {
	for _, tc := range []struct {
		name, first, second string
	}{
		{"main then companion", "party = \"main\"", "guest = 22"},
		{"companion then main", "guest = 22", "party = \"main\""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := afterRows(t, afterRow(25, 20, tc.first)+afterRow(26, 25, tc.second))
			f := campaignFlowFront(t, d)
			openMissionFlow(t, f, 10)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			winMissionFlow(t, f, 25)
			main := partyIDs(f.Carried)
			for _, n := range []int{25, 26} {
				// A main-party link after a companion link plays the party as
				// the stash brings it back: the town of the chain, whose grant
				// took the companion's record.
				waiting := partyIDs(f.Carried)
				openMissionFlow(t, f, n)
				companion := f.Town.guest.mission.Companion() != 0
				if got := partyIDs(f.liveParty); companion && (len(f.liveParty) != 1 || f.liveParty[0].CompanionNPC != 22) ||
					!companion && (!slices.Equal(got, waiting) || got[0] != main[0]) {
					t.Fatalf("mission %d opened with %v", n, got)
				}
				if !f.live.world.CheatAddItem(f.live.mission.ids[0], sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
					t.Fatal("the loot was refused")
				}
				next := 0
				if n == 25 {
					next = 26
				}
				winMissionFlow(t, f, next)
			}
			if !f.Town.Open() || f.Town.Chapter() != 30 || f.Town.guest != nil {
				t.Fatalf("town open %t chapter %d guest %v", f.Town.Open(), f.Town.Chapter(), f.Town.guest != nil)
			}
			if hero := mainPartyMember(t, f, main[0]); !carriesQuest(hero) {
				t.Fatal("the main party lost what its link gave it")
			}
			if joined, ok := guestMember(f); !ok || !carriesQuest(joined) {
				t.Fatal("the companion did not join with what his link gave him")
			}
		})
	}
}
