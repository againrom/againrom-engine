package game

import (
	"slices"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/data"
	"againrom/pkg/ui"
)

// A Humans creature made by "#summon hero" is a player character: it joins the
// party, a LOAD keeps it there and the win takes it into the town.
func TestASummonedHeroJoinsThePartyAndGoesIntoTown(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f, a, _ := cheatReleaseApp(t, false)
	summonedHeroJoins(t, f, a, false)
}

// The second game takes cheats in its campaign only (R2-ENGINE-296).
func TestReleaseSecondSummonedHeroJoinsTheParty(t *testing.T) {
	f, a := secondCheatMission(t, false, false)
	summonedHeroJoins(t, f, a, true)
}

func summonedHeroJoins(t *testing.T, f *FrontEnd, a *ui.App, second bool) {
	t.Helper()
	name, _ := cheatSummonName(t, f, true)
	cheatEnable(t, f, a)
	entering := len(f.live.mission.ids)
	cheatChat(t, a, "#summon hero "+name)
	entities := f.live.world.Entities()
	spawn := entities[len(entities)-1]
	if !spawn.Humanoid || !data.FigureIsHero(spawn.TypeID) {
		t.Fatalf("summoned actor type %d humanoid %t, want a hero type", spawn.TypeID, spawn.Humanoid)
	}
	f.live.tick()
	if len(f.live.mission.ids) != entering+1 || !slices.Contains(f.live.mission.ids, spawn.ID) {
		t.Fatalf("party ids %v after the summon of %d, want it joined", f.live.mission.ids, spawn.ID)
	}
	cold, coldApp := cheatColdApp(t, f)
	if len(cold.live.mission.ids) != entering+1 || len(cold.live.mission.party) != entering+1 {
		t.Fatalf("party of %d after LOAD, want %d", len(cold.live.mission.ids), entering+1)
	}
	joined := cold.live.mission.party[entering]
	cheatEnable(t, cold, coldApp)
	cheatChat(t, coldApp, "#victory")
	if err := coldApp.HeadlessActivate("victory"); err != nil {
		t.Fatal(err)
	}
	// The second game's first mission is won to its next map, not to a town.
	if !second && coldApp.Screen() != ui.ScreenTown {
		t.Fatalf("victory went to screen %v, want the town", coldApp.Screen())
	}
	for _, p := range cold.Carried {
		if p.ID == joined.ID && p.PlayerCharacter {
			return
		}
	}
	t.Fatalf("town party %d members lacks the summoned hero %q", len(cold.Carried), joined.ID)
}
