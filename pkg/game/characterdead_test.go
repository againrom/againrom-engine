package game

import (
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The second game's player character falls: the message line carries both
// character-dead rows of the install's words once the loss latches.
func TestSecondGameCharacterDeathPostsBothLines(t *testing.T) {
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
	var got []string
	for _, l := range mw.view.MessageLines() {
		got = append(got, l.Text)
	}
	if len(got) < 2 || got[len(got)-2] != "dead row" || got[len(got)-1] != "space row" {
		t.Fatalf("message lines %q, want the two character-dead rows last", got)
	}
}
