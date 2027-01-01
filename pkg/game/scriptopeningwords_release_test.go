package game

import (
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
)

// A line ui.float_text writes in on_mission_started stands above the hero in
// the first frames of the map, in each game.
func TestReleaseScriptWordsOfTheOpeningAreSeen(t *testing.T) {
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	rules := unitScripts(t, modrt.Options{Report: func(s string) { t.Error(s) }}, `def on_mission_started(e):
    ui.float_text(e.party[0], "hello")
`)
	if err := f.SetMods(rules, mod.Set{}, false); err != nil {
		t.Fatal(err)
	}
	app := f.App("words of the opening")
	app.Layout(1024, 768)
	if f.Archives.Game() == base.GameROM2 {
		if err := app.HeadlessActivate("new game"); err != nil {
			t.Fatal(err)
		}
		f.Town.second = secondCampaignAt(10, 10)
		f.Town.second.current = partyPlace{}
	}
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		for _, n := range f.live.view.DamageNumeralStates() {
			if n.Words == "hello" {
				return
			}
		}
	}
	t.Fatalf("no line above the hero at tick %d", f.live.world.Tick())
}
