package game

import (
	"testing"

	"againrom/pkg/mapload"
)

// DIV-7608: with a waiting man and a woman on the map, the iam* arms ask her
// and the rest of the audience stays his.
func TestGuestMissionLinesAskTheCharacterWhoPlays(t *testing.T) {
	played := partyAudience([]mapload.PartyMember{{FigureDir: "ffighter"}}, nil)
	audience := partyAudience([]mapload.PartyMember{{FigureDir: "mfighter"}}, nil)
	if !played.HeroFemale || audience.HeroFemale {
		t.Fatalf("subjects: played %+v, waiting %+v", played, audience)
	}
	audience.player = &played
	payload := []byte("<part=3,iamfemale,npc=23>woman<part=3,iammale>man")
	if body, ok := EventPart(payload, 3, audience); !ok || body != "woman" {
		t.Fatalf("part 3 = %q %t, want the woman's line", body, ok)
	}
}
