package game

import (
	"testing"

	"againrom/pkg/mapload"
)

func TestTownSaveDifficultyIsTheRecordProfileValue(t *testing.T) {
	town := Snapshot{Difficulty: mapload.DifficultyHard}
	for _, tc := range []struct {
		name  string
		rules campaignService
		want  bool
	}{{"first", firstCampaignRules{}, false}, {"second", secondCampaignRules{}, true}} {
		if got := tc.rules.recordProfile().townDifficulty; got != tc.want {
			t.Fatalf("%s profile townDifficulty = %v, want %v", tc.name, got, tc.want)
		}
		var record currentSessionData
		recordTownDifficulty(tc.rules, town, &record)
		if (record.Difficulty != nil) != tc.want || tc.want && *record.Difficulty != mapload.DifficultyHard {
			t.Fatalf("%s town record difficulty = %v", tc.name, record.Difficulty)
		}
		mission := town
		mission.Mission = 3
		record = currentSessionData{}
		recordTownDifficulty(tc.rules, mission, &record)
		if record.Difficulty != nil {
			t.Fatalf("%s mission save records a difficulty", tc.name)
		}
		f := &FrontEnd{}
		f.Difficulty = mapload.DifficultyEasy
		s := Snapshot{Difficulty: mapload.DifficultyNormal}
		captureTownDifficulty(tc.rules, f, &s, false)
		want := mapload.DifficultyNormal
		if tc.want {
			want = mapload.DifficultyEasy
		}
		if s.Difficulty != want {
			t.Fatalf("%s captured %v, want %v", tc.name, s.Difficulty, want)
		}
		s = Snapshot{Difficulty: mapload.DifficultyNormal}
		captureTownDifficulty(tc.rules, f, &s, true)
		if s.Difficulty != mapload.DifficultyNormal {
			t.Fatalf("%s on-map capture changed difficulty", tc.name)
		}
	}
}
