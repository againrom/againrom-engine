package ui

import (
	"strings"
	"testing"

	"againrom/pkg/scriptprofile"
)

// An undecoded second-game action carries the notice of its number's outcome
// (R2-ENGINE-2657, R2-ENGINE-2503).
func TestSecondGameUndecodedActionNoticeStatesTheOutcome(t *testing.T) {
	e := newMapEditorFixture(t)
	e.doc.Script = &InspectionScriptModel{Limits: scriptprofile.Second, Catalog: InspectionScriptCatalog{
		Checks:  []InspectionScriptOperation{{Opcode: 21, Named: true}},
		Actions: []InspectionScriptOperation{{Opcode: 3, Named: true}},
	}}
	notice := func(condition bool, opcode uint32) string {
		return e.nodeRule().notice(e, scriptView{condition: condition, node: &InspectionScriptNode{Opcode: opcode}})
	}
	for _, c := range []struct {
		condition bool
		opcode    uint32
		want      string
	}{
		{false, 3, ""},
		{false, 0, "editor.second.undecoded.nobody"},
		{false, 37, "editor.second.undecoded.nobody"},
		{false, 40, "editor.second.undecoded.nobody"},
		{false, 0x10003, "editor.second.undecoded.dropped"},
		{false, 8, "editor.second.undecoded.reason"},
		{true, 21, ""},
		{true, 40, "editor.second.undecoded.reason"},
	} {
		if got := notice(c.condition, c.opcode); got != c.want {
			t.Errorf("condition %v operation %#x: notice %q, want %q", c.condition, c.opcode, got, c.want)
		}
	}
	for _, word := range undecodedNoticeWords {
		if e.word(word) == word {
			t.Errorf("notice word %q has no text", word)
		}
	}
}

// A panel line carries its note; a mode with no writable word opens no field.
func TestMapPanelLinesCarryTheirNotes(t *testing.T) {
	e := newMapEditorFixture(t)
	lines := e.panelLines(InspectionMapFacts{Mode: 4, Players: 2, Sides: 1, ModeShown: true,
		ModeNote: "mode note", StartNote: "start note", SidesNote: "sides note"}, nil)
	seen := map[string]mapLine{}
	for _, l := range lines {
		seen[l.label] = l
	}
	mode := seen[e.word("editor.panel.mode")]
	if !strings.HasSuffix(mode.value, "\nmode note") || mode.link != linkNone {
		t.Errorf("mode line %+v", mode)
	}
	if l := seen[e.word("editor.panel.start")]; !strings.HasSuffix(l.value, "\nstart note") || l.link != linkStart {
		t.Errorf("start line %+v", l)
	}
	if l := seen[e.word("editor.panel.players")]; !strings.HasSuffix(l.value, "\nsides note") || l.link != linkPlayers {
		t.Errorf("players line %+v", l)
	}
	plain := e.panelLines(InspectionMapFacts{Mode: 1}, nil)
	for _, l := range plain {
		if strings.Contains(l.value, "note") {
			t.Errorf("a line with no note carries one: %+v", l)
		}
		if l.label == e.word("editor.panel.mode") && l.link != linkMode {
			t.Errorf("a writable mode line opens no field: %+v", l)
		}
	}
}
