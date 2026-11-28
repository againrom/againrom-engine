package mod

import (
	"strings"
	"testing"
)

// A guest mission row reads back with its After, and a guest row whose After
// is 0 is refused with the range the format states.
func TestGuestMissionRowWritesAndReadsBack(t *testing.T) {
	row := Mission{Mod: "m", File: MissionsFile, Kind: MissionGuest, Key: "map", Number: 25, Map: "maps/a.alm", After: 20, Guest: 22, Chapter: 30, Carry: CarryJoin}
	b, err := WriteMissions(nil, nil, []Mission{row})
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseMissions("m", MissionsFile, b, missionText, "en")
	if err != nil || len(back.Missions) != 1 || back.Missions[0].After != 20 || back.Missions[0].Guest != 22 {
		t.Fatalf("%s: %+v %v", b, back, err)
	}
	row.After = 0
	if _, err := WriteMissions(nil, nil, []Mission{row}); err == nil || !strings.Contains(err.Error(), "after is 0; use 1 to 65535") {
		t.Fatalf("guest row without After: %v", err)
	}
}
