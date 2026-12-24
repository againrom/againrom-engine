package game

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A mod may play a network map as a campaign mission. Such a map marks every
// Player as the computer's; a SAVE needs the local one to be the human's.
func TestACampaignMissionGivesTheLocalPlayerTheHumanWord(t *testing.T) {
	ms := continuityMission(t, 10, sim.ScriptInstantWin)
	network := &alm.Map{Groups: []alm.Group{{Name: "Self", Participant: 1}, {Name: "Monsters", Participant: 1}}}
	if err := mapload.SlotPlayers(ms.World, network); err != nil {
		t.Fatal(err)
	}
	if err := campaignEntry(noGuests{}).seatLocalHuman(ms); err != nil {
		t.Fatal(err)
	}
	rows, present := ms.World.PlayerParticipants()
	if !present || len(rows) != 2 || rows[0].Value != 0 || rows[1].Value != 1 {
		t.Fatalf("control words %+v present %v, want the first Player human and the second the computer's", rows, present)
	}
}
