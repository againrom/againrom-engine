package ui

import "testing"

// The tests name each Game Options row's page action; production reaches
// them only through optionAction and actionOption.
const (
	gameMenuHealth      = gameMenuDayNight + gameMenuAction(GameOptionHealth)
	gameMenuDamage      = gameMenuDayNight + gameMenuAction(GameOptionDamage)
	gameMenuFormation   = gameMenuDayNight + gameMenuAction(GameOptionFormation)
	gameMenuRetreat     = gameMenuDayNight + gameMenuAction(GameOptionRetreat)
	gameMenuPathfinding = gameMenuDayNight + gameMenuAction(GameOptionPathfinding)
	gameMenuSmoothing   = gameMenuDayNight + gameMenuAction(GameOptionSmoothing)
	gameMenuShadows     = gameMenuDayNight + gameMenuAction(GameOptionShadows)
	gameMenuLighting    = gameMenuDayNight + gameMenuAction(GameOptionLighting)
	gameMenuAnimation   = gameMenuDayNight + gameMenuAction(GameOptionAnimation)
	gameMenuAutoHealing = gameMenuDayNight + gameMenuAction(GameOptionAutoHealing)
	gameMenuLootDots    = gameMenuDayNight + gameMenuAction(GameOptionLootDots)
	gameMenuAutoCast    = gameMenuDayNight + gameMenuAction(GameOptionAutoCast)
	gameMenuNames       = gameMenuDayNight + gameMenuAction(GameOptionNames)

	gameMenuMessageColours = gameMenuDayNight + gameMenuAction(GameOptionMessageColours)
)

// TestGameOptionActionsKeepTheirValues pins the menu actions around the
// option block: each option's action is its row's, and the actions after the
// block follow its last row.
func TestGameOptionActionsKeepTheirValues(t *testing.T) {
	if gameMenuDayNight != 22 || gameMenuAutoCast != 34 || gameMenuNames != 36 || gameMenuMusicVolume != 37 || gameMenuAutosaveMinutes != 53 {
		t.Fatalf("actions moved: day/night %d, autocast %d, names %d, music %d, autosave minutes %d",
			gameMenuDayNight, gameMenuAutoCast, gameMenuNames, gameMenuMusicVolume, gameMenuAutosaveMinutes)
	}
	for _, o := range GameOptions() {
		if got, ok := actionOption(optionAction(o)); !ok || got != o {
			t.Errorf("option %d action round trip %d %v", o, got, ok)
		}
	}
	if _, ok := actionOption(gameMenuMusicVolume); ok {
		t.Fatal("the action after the block names an option")
	}
}
