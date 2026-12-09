package mod

import (
	"strings"
	"testing"
)

const olderPartySource = `[[mission]]
key    = "first"
number = 25
map    = "a.alm"
after  = 20
# who joins
party  = [{ character = "npc23" }]
gold   = 5 # purse

[[mission]]
key    = "second"
number = 26
map    = "b.alm"
after  = 25
party  = [{ character = "npc22", level = 3 }]
`

func partySaveRows(t *testing.T) (src []byte, rows []Mission) {
	t.Helper()
	src = []byte(olderPartySource)
	d, err := ParseMissions("m", MissionsFile, src, nil, "en")
	if err != nil || len(d.Missions) != 2 {
		t.Fatalf("parse: %v", err)
	}
	return src, d.Missions
}

func TestMissionSaveWritesAnUntouchedRowsPartyInTheCurrentForm(t *testing.T) {
	src, rows := partySaveRows(t)
	after := []Mission{CloneMission(rows[0]), CloneMission(rows[1])}
	after[1].Gold = 9
	got, err := WriteMissions(src, rows, after)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, want := range []string{"# who joins\nparty  = \"npc23\"\ngold   = 5 # purse\n", `party  = [{ character = "npc22", level = 3 }]`, "gold = 9"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
	back, err := ParseMissions("m", MissionsFile, got, nil, "en")
	if err != nil || back.Missions[0].Party[0].Character != "npc23" {
		t.Fatalf("read back: %v", err)
	}
}

func TestMissionSaveWritesARemovedAndAddedRowInTheCurrentForm(t *testing.T) {
	src, rows := partySaveRows(t)
	got, err := WriteMissions(src, rows, []Mission{CloneMission(rows[1]), CloneMission(rows[0])})
	if err != nil {
		t.Fatal(err)
	}
	if text := string(got); strings.Contains(text, `[{ character = "npc23" }]`) || !strings.Contains(text, `party  = "npc23"`) {
		t.Fatalf("older form kept:\n%s", text)
	}
	mid, err := WriteMissions(src, rows, rows[1:])
	if err != nil {
		t.Fatal(err)
	}
	again, err := WriteMissions(mid, rows[1:], []Mission{rows[0], rows[1]})
	if err != nil || !strings.Contains(string(again), `party = "npc23"`) {
		t.Fatalf("re-added row: %v\n%s", err, again)
	}
}
