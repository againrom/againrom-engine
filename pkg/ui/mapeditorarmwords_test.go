package ui

import (
	"strings"
	"testing"

	"againrom/pkg/words"
)

// The Lose add row of a second-game map is a word of the table, not the
// English text the row carries.
func TestSecondGameLoseAddRowReadsInRussian(t *testing.T) {
	ru, err := words.Load(words.Engine(), "ru")
	if err != nil {
		t.Fatal(err)
	}
	e := scriptsListEditor(t)
	e.SetWords(ru)
	g := InspectionGoal{Arm: "Lose", Text: "add: the death of a unit loses", Pick: "Unit", Index: -1}
	got := e.goalText(g)
	want := e.word("editor.arms.Lose") + ": " + e.word("editor.arms.add.loseunitany")
	if got != want || strings.Contains(got, "the death of a unit loses") {
		t.Fatalf("Lose add row = %q, want %q", got, want)
	}
}
