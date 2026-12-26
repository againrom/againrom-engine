package game

import (
	"reflect"
	"testing"
)

func TestUnitStatisticsLinesFollowTheOriginalFormat(t *testing.T) {
	rows := []unitStatRow{
		{kind: 0, humanoid: true, xp: 10},
		{kind: 5, name: "Goblin", xp: 4},
		{kind: 0, xp: 20},
		{broken: true, xp: 100},
		{kind: 200, xp: 1},
		{kind: 5, name: "Goblin", xp: 4},
		{kind: 5, name: "Goblin", xp: 4},
		{kind: 9, name: "Orc", xp: 7},
	}
	want := []string{
		"",
		"Broken unit detected",
		"2   Humans          ( 30     xp )",
		"3   Goblin          ( 12     xp )",
		"1   Orc             ( 7      xp )",
		"",
		"",
		"Total monsters: 5, total monster xp: 20.",
		"",
		"",
		"Total mission: 7, total mission xp: 50.",
	}
	if got := unitStatisticsLines(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("lines %q, want %q", got, want)
	}
	noHumans := []unitStatRow{
		{kind: 5, name: "Goblin", xp: 4},
		{kind: 5, name: "Goblin", xp: 4},
		{kind: 5, name: "Goblin", xp: 4},
		{kind: 9, name: "Orc", xp: 7},
	}
	wantNoHumans := []string{
		"",
		"3   Goblin          ( 12     xp )",
		"1   Orc             ( 7      xp )",
		"",
		"",
		"Total monsters: 4, total monster xp: 19.",
		"",
		"",
		"Total mission: 4, total mission xp: 19.",
	}
	if got := unitStatisticsLines(noHumans); !reflect.DeepEqual(got, wantNoHumans) {
		t.Fatalf("lines without Humans %q, want %q", got, wantNoHumans)
	}
}
