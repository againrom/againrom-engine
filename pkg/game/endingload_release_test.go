package game

import (
	"fmt"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

// A campaign saved inside its last mission still ends in the credits after a
// LOAD, with the LastMission word 1 as this engine writes it and with 0, as
// some original files hold it (SESS-551, SAV-1335, DIV-3800).
func TestReleaseLastMissionLoadedStillRollsCredits(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	for _, word := range []int{1, 0} {
		t.Run(fmt.Sprint("word", word), func(t *testing.T) {
			f := releaseFront(t)
			f.SetDeterministicFrames(true)
			prepareAcceptedCampaignMission(t, f, 150)
			a := f.App("last mission LOAD")
			if err := a.OpenMission(f.MissionOpenerWith(150, f.NextParty())); err != nil {
				t.Fatal(err)
			}
			store, _, _ := campaignSave(t, f, true)
			cold, coldApp := campaignCold(t, store)
			if cold.Town.progress == nil || cold.Town.progress.last != 1 {
				t.Fatal("the last mission's word in our save", cold.Town.progress)
			}
			if word == 0 {
				cold.Town.progress.last = 0
				store, _, _ = campaignSave(t, cold, true)
				cold, coldApp = campaignCold(t, store)
			}
			if cold.Town.progress.last != word {
				t.Fatal("the word did not live through SAVE and LOAD", cold.Town.progress.last, word)
			}
			campaignWin1176(t, cold, coldApp, 150)
			if err := coldApp.HeadlessStep(); err != nil || coldApp.Screen() != ui.ScreenCredits {
				t.Fatal("the loaded campaign missed its credits", err, coldApp.Screen())
			}
		})
	}
}
