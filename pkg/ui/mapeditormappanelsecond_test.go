package ui

import (
	"slices"
	"strings"
	"testing"
)

// A second-game map with no win and no lose rule says what the game does
// then: no victory is sent and a defeat still can be, and defeat still comes
// by the routes the game keeps (R2-ENGINE-625, R2-ENGINE-2133).
func TestMapPanelSecondGameNoWinAndNoLoseLines(t *testing.T) {
	f := InspectionMapFacts{Players: 2, NoSides: true,
		VictoryNone: "editor.panel.second.victory.none", DefeatNone: "editor.panel.second.defeat.none"}
	e, _ := mapPanelEditor(t, &mapPanelEdits{facts: f}, nil)
	lines := e.PanelLines()
	for _, want := range []string{"a defeat still can be", "companion"} {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, want) }) {
			t.Errorf("no line holds %q in %q", want, lines)
		}
	}
	for _, l := range lines {
		if strings.Contains(l, "only the hero's fall") || strings.Contains(l, "it is endless") {
			t.Errorf("a first-game line on a second-game map: %q", l)
		}
	}
}

// A map that holds win nodes no trigger names does not read "nothing wins".
func TestMapPanelWinNodesAreNotAnEndlessMap(t *testing.T) {
	f := InspectionMapFacts{Players: 1, WinNodes: 2, VictoryNone: "editor.panel.second.victory.none"}
	e, _ := mapPanelEditor(t, &mapPanelEdits{facts: f}, nil)
	for _, l := range e.PanelLines() {
		if strings.HasPrefix(l, "Victory ") && !strings.Contains(l, "2") {
			t.Errorf("victory line %q does not count the win nodes", l)
		}
	}
}

// The Players line of a map whose sides are unread shows the player count only.
func TestMapPanelPlayersLineWithoutSides(t *testing.T) {
	e, _ := mapPanelEditor(t, &mapPanelEdits{facts: InspectionMapFacts{Players: 2, Sides: 2, NoSides: true}}, nil)
	for _, l := range e.PanelLines() {
		if strings.HasPrefix(l, "Players ") && (strings.Contains(l, "sides") || !strings.Contains(l, "2 players")) {
			t.Errorf("players line %q", l)
		}
	}
	if !slices.ContainsFunc(e.PanelLines(), func(l string) bool { return strings.HasPrefix(l, "Players ") }) {
		t.Fatalf("no players line in %q", e.PanelLines())
	}
}
