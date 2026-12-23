package game

import (
	"path/filepath"
	"testing"

	"againrom/pkg/mapload"
)

// Leaving a second-game town writes game9998.sav from the town as it stood,
// before the departure changes it (R2-ENGINE-5281, R2-ENGINE-271).
func TestSecondTownLeaveWritesTheTownSave(t *testing.T) {
	f, _, _ := secondCampaignFixtureFiles(t, false)
	f.Table = secondDollTable()
	hero := mapload.PartyMember{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}
	f.Carried = []mapload.PartyMember{hero}
	c := secondShopSample()
	c.current, c.available = secondTown(2), []partyPlace{secondTown(2), {1, 10}}
	c.bank[768] = 10
	f.Town.second, f.Town.gold = c, 500
	screen := f.TownScreen().(*townScreen)
	dir := t.TempDir()
	queue := newAutosaveQueue()
	var stood partyPlace
	screen.OnLeave(func() {
		stood = c.current
		f.townLeaveAutosave(SaveStore{Dir: dir}, OriginalStore{Dir: t.TempDir()}, queue)
	})
	destinationTownCampaign{screen}.leave()
	queue.wait()
	for _, r := range queue.take(false) {
		if r.message != "" {
			t.Fatal(r.message)
		}
	}
	if stood != secondTown(2) || c.current != (partyPlace{}) {
		t.Fatalf("saved while standing at %+v, left to %+v", stood, c.current)
	}
	found, err := filepath.Glob(filepath.Join(dir, townLeaveSlot+".*"))
	if err != nil || len(found) != 1 {
		t.Fatalf("town-leave saves %v (%v), want one", found, err)
	}
}
