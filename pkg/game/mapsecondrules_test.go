package game

import (
	"strings"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// The Map panel of a second-game map shows the 512-byte type-0 description
// the map list reads, not its first 64 bytes (R2-ENGINE-2111, R2-ENGINE-2143).
func TestSecondMapPanelShowsTheWholeDescriptionBlock(t *testing.T) {
	b := secondFixtureMap()
	at := secondPayloads(b)
	long := strings.Repeat("0123456789", 12)
	copy(b[at(0)+0x94:], long)
	d, err := secondTestInspector(t).inspect(b, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	if got := host.MapFacts().Description; got != long {
		t.Fatalf("description %d bytes %q, want the %d the block holds", len(got), got, len(long))
	}
}

// An action 4 node raises the win counter whether a trigger or a Pointer's
// record runs it, so a map that holds one is not a map nothing wins
// (R2-ENGINE-2133, Medium).
func TestSecondMapVictoryCountsEveryActionFourNode(t *testing.T) {
	x := secondTestInspector(t)
	host := secondArcHost(t)
	if _, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindAction}); err != nil {
		t.Fatal(err)
	}
	if err := host.model.SetScriptNode(mapedit.KindAction, 0, "Win", 4); err != nil {
		t.Fatal(err)
	}
	if rows := ofRule(findings(t, x, host.model, "second.alm"), ui.RuleVictory); len(rows) != 0 {
		t.Errorf("a map that holds an action 4 node is warned: %+v", rows)
	}
	if f := host.MapFacts(); f.WinNodes != 1 || len(f.Wins) != 0 {
		t.Errorf("panel facts win nodes %d, wins %v", f.WinNodes, f.Wins)
	}
}

// An action 5 of the second game loses the map only with p0 above 0
// (R2-ENGINE-1729): the panel count and the objectives view read it through
// one predicate, and a reason-0 action 5 leaves the add row in place.
func TestSecondMapReasonZeroLoseIsNoLoseRule(t *testing.T) {
	host := secondArcHost(t)
	lose := func(reason uint32) {
		t.Helper()
		_, err := host.WriteTrigger(ui.WizardTrigger{Index: -1, Name: "Lose", Once: 1,
			Pairs: []ui.WizardPair{{
				Left:  ui.WizardNode{Opcode: 5, Types: [10]uint32{4}, Values: [10]uint32{12}},
				Right: ui.WizardNode{Opcode: 0x10002, Types: [10]uint32{1}, Values: [10]uint32{0}},
			}},
			Actions: []ui.WizardNode{{Opcode: 5, Types: [10]uint32{1}, Values: [10]uint32{reason}}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	lose(0)
	if f := host.MapFacts(); len(f.Losses) != 0 {
		t.Errorf("a reason-0 action 5 counts as a lose rule: %v", f.Losses)
	}
	goalIndex(t, host.Goals(), "Lose", "death of a")
	lose(5)
	if f := host.MapFacts(); len(f.Losses) != 1 {
		t.Errorf("lose rules %v, want the reason-5 one", f.Losses)
	}
}

// The second game's lose arm takes any unit: no claim states which roster
// slot the party is (R2-ENGINE-983), and action 5 works for every unit.
func TestSecondMapLoseArmTakesAnyUnit(t *testing.T) {
	host := secondArcHost(t)
	if _, err := host.SetField(ui.KindUnit, 1, "owner", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetGoalTarget(goalIndex(t, host.Goals(), "Lose", "death of a"), ui.KindUnit, 1); err != nil {
		t.Fatalf("lose arm on a unit of slot 2: %v", err)
	}
	for _, g := range host.Goals() {
		if strings.Contains(g.Text, "party") {
			t.Errorf("a second-game row states the party: %q", g.Text)
		}
	}
}
