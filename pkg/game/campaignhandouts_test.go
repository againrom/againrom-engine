package game

import (
	"reflect"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A chapter hands out the same companions and documents in a new game and
// after a LOAD: each companion at his own talk, and the main mission's
// document after a side mission with a higher number was played first.
func TestAChapterHandsOutTheSameInANewGameAndAfterALoad(t *testing.T) {
	c := Campaign{Main: []int{50, 60}, Side: []int{51}, Chapters: map[int]Chapter{
		50: {Mission: 50, Inn: []int{51}, InnNPC: []int{7}, AddHero: []int{22, 25}, TextDocuments: []int{4}},
	}}
	fresh := func() *Town { return NewTown(c) }
	loaded := func() *Town {
		return newTownFromCampaignProgress(c, &campaignProgress{campaignRecords: newCampaignRecords(c, 50), selected: 50})
	}
	for name, build := range map[string]func() *Town{"new game": fresh, "after a LOAD": loaded} {
		town := build()
		if !town.takeAddHero(50, 22) || town.takeAddHero(50, 22) {
			t.Fatalf("%s: the first companion does not join exactly once", name)
		}
		if got := town.takeAddHeroes(50); !reflect.DeepEqual(got, []int{25}) || len(town.takeAddHeroes(50)) != 0 {
			t.Fatalf("%s: the second companion's grant is %v, want [25] once", name, got)
		}
		town = build()
		keep := func(npc int) bool { return npc == 22 }
		if got := town.takeAddHeroesExcept(50, keep); !reflect.DeepEqual(got, []int{25}) || len(town.takeAddHeroesExcept(50, keep)) != 0 {
			t.Fatalf("%s: beside a companion who waits the chapter hands out %v, want [25] once", name, got)
		}
		town.CollectDocuments(51)
		town.CollectDocuments(50)
		if got, want := town.Documents(), []Document{{4, DocumentText}}; !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: documents %v, want %v", name, got, want)
		}
	}

	// The companion still waiting is what a SAVE takes.
	town := fresh()
	town.takeAddHero(50, 22)
	var s Snapshot
	snapshotTown(town, &s, firstCampaignRules)
	if got := testRestoreTown(c, s).pendingNativeHeroGrants(50); !reflect.DeepEqual(got, []int{25}) || len(s.ConsumedHeroGrants) != 0 {
		t.Fatalf("the save holds the pending companions %v and the finished chapters %v, want [25] and none", got, s.ConsumedHeroGrants)
	}
}

// On the machine that joined, the music, the chat commands and the name read
// the local player's own hero, not the host's, who stands first in the party.
func TestTheJoinedMachineReadsItsOwnHero(t *testing.T) {
	mw := &mapWorld{mission: &missionNotices{
		party: []mapload.PartyMember{
			{Name: "Host", StartingHero: true, Owner: 1},
			{Name: "Guest", StartingHero: true, Owner: 2},
		},
		ids: []sim.EntityID{10, 20},
	}}
	for _, c := range []struct {
		slot uint32
		name string
		id   sim.EntityID
	}{{1, "Host", 10}, {2, "Guest", 20}} {
		mw.localSlot = c.slot
		if id, ok := mw.primaryPartyID(); !ok || id != c.id {
			t.Errorf("slot %d: the starting hero is %d (%t), want %d", c.slot, id, ok, c.id)
		}
		if got := mw.cheatPlayerName(c.slot); got != c.name {
			t.Errorf("slot %d: the name is %q, want %q", c.slot, got, c.name)
		}
	}
	// A lone host plays the map's Self entry under his hero's name; in a
	// mission the entry's own name stays.
	mw.localSlot = 1
	mw.mission.state = &Mission{Map: &alm.Map{Groups: []alm.Group{{Name: "Self"}, {Name: "Monsters"}}}}
	if got := mw.cheatPlayerName(1); got != "Self" {
		t.Errorf("in a mission the name is %q, want Self", got)
	}
	mw.mission.buildings.visits = true
	if own, other := mw.cheatPlayerName(1), mw.cheatPlayerName(2); own != "Host" || other != "Monsters" {
		t.Errorf("on a session map the names are %q and %q, want Host and Monsters", own, other)
	}
}
