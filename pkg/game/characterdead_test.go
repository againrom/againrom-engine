package game

import (
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The second game's player character falls in a campaign mission: the loss
// latches and the message line carries neither character-dead row
// (R2-ENGINE-5484).
func TestSecondGameCampaignDeathPostsNoCharacterDeadLine(t *testing.T) {
	w := heroWorld(t, nil, nil, []sim.Entity{fallenHeroEntity(1, 20, 20, 0)})
	mw := grabWorld(t, w, 1, missionSource{})
	mw.mission.table = readUnder(base.GameROM2, &mapload.Table{})
	words := ui.AuthoredWords()
	words.CharacterDead = [2]string{"dead row", "space row"}
	mw.view.SetWords(words)

	mw.affect(1, true)
	for tick := 0; tick < 2000 && !mw.mission.announced; tick++ {
		mw.tick()
	}
	if !mw.mission.announced || mw.mission.outcome != sim.OutcomeLost {
		t.Fatalf("announced=%v outcome=%v, want the latched loss", mw.mission.announced, mw.mission.outcome)
	}
	for _, l := range mw.view.MessageLines() {
		if slices.Contains(words.CharacterDead[:], l.Text) {
			t.Fatalf("the campaign's message line holds %q", l.Text)
		}
	}
}
