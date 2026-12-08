package mod

import (
	"strings"
	"testing"
)

// A row played after a win takes party = "main": it lands the main party,
// names no companion, and writes back as it reads. A guest party's keys
// beside it are refused at their line.
func TestMissionAfterAWinTakesTheMainParty(t *testing.T) {
	const row = "[[mission]]\nkey = \"m\"\nnumber = 25\nmap = \"m.alm\"\nafter = 20\nparty = \"main\"\n"
	d, err := ParseMissions("x", MissionsFile, []byte(row), nil, "en")
	if err != nil {
		t.Fatalf("party = main after a win is refused: %v", err)
	}
	m := d.Missions[0]
	if !m.MainParty || m.Kind != MissionGuest || m.After != 20 || m.GuestParty() || m.Companion() != 0 || m.Carry != "" {
		t.Fatalf("the row reads %+v", m)
	}
	out, err := WriteMissions(nil, nil, d.Missions)
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseMissions("x", MissionsFile, out, nil, "en")
	if err != nil || len(again.Missions) != 1 || !again.Missions[0].MainParty || again.Missions[0].After != 20 {
		t.Fatalf("the written row\n%s\nreads %+v, %v", out, again.Missions, err)
	}
	for _, extra := range []string{"gold = 5", "guest = 22", "chapter = 30", "carry = \"join\""} {
		_, err := ParseMissions("x", MissionsFile, []byte(row+extra+"\n"), nil, "en")
		if err == nil || !strings.Contains(err.Error(), "party = main") || !strings.Contains(err.Error(), ":7") {
			t.Fatalf("%s beside party = main: %v", extra, err)
		}
	}
}
