package game

import (
	"encoding/binary"
	"image"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// secondArcHost is the editor host of the second-game fixture with unit ids 11
// and 12 and a name and description in its type-0 fields (R2-ENGINE-2111).
func secondArcHost(t *testing.T) *mapInspectionEdits {
	t.Helper()
	b := secondFixtureMap()
	at := secondPayloads(b)
	le := binary.LittleEndian
	le.PutUint16(b[at(6)+0x28:], 11)
	le.PutUint16(b[at(6)+alm.SecondUnitSize+0x28:], 12)
	copy(b[at(0)+0x44:], "Arc Map")
	copy(b[at(0)+0x94:], "Win by the death of unit 12.")
	d, err := secondTestInspector(t).inspect(b, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	return d.Edits.(*mapInspectionEdits)
}

// secondArcScript is the script of the host's bytes read back as a new
// editor reads a saved file.
func secondArcScript(t *testing.T, host *mapInspectionEdits) (alm.Script, *alm.Map) {
	t.Helper()
	m, err := mapedit.New(host.model.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	view, err := m.Map()
	if err != nil {
		t.Fatal(err)
	}
	sc, err := view.Script()
	if err != nil {
		t.Fatal(err)
	}
	return sc, view
}

// The second game's script panel offers the arms its table has: the unit win,
// the group win and the unit lose, no structure win. A unit's death wins through
// action 4 and loses through action 5 with a reason above 0 (R2-ENGINE-1729),
// measured by check 5, which reads 0 once the unit's state is 16
// (R2-ENGINE-1315, R2-ENGINE-627). Both arms are written, saved and read back,
// the panel lists them, and the trigger wizard writes the same nodes.
func TestSecondMapWinAndLoseArmsAreWrittenAndReadBack(t *testing.T) {
	host := secondArcHost(t)
	var arms []string
	for _, g := range host.Goals() {
		arms = append(arms, g.Arm+"/"+g.Text)
	}
	want := "Win/add: the death of a unit wins Win/add: a group with no living or unconscious member wins " +
		"Win/add: a structure whose word +0x42 falls to 0 or below wins (Medium: the word is its health) " +
		"Lose/add: the death of a unit loses Protect/add a check that loses the mission when a unit dies"
	if got := strings.Join(arms, " "); got != want {
		t.Fatalf("goal rows %q, want %q", got, want)
	}
	if _, err := host.SetGoalTarget(goalIndex(t, host.Goals(), "Win", "death of a unit"), ui.KindUnit, 1); err != nil {
		t.Fatalf("win arm: %v", err)
	}
	if _, err := host.SetGoalTarget(goalIndex(t, host.Goals(), "Lose", "death of a unit"), ui.KindUnit, 0); err != nil {
		t.Fatalf("lose arm: %v", err)
	}
	sc, _ := secondArcScript(t, host)
	if len(sc.Actions) != 2 || len(sc.Conditions) != 4 || len(sc.Triggers) != 2 {
		t.Fatalf("script holds %d actions, %d checks, %d triggers", len(sc.Actions), len(sc.Conditions), len(sc.Triggers))
	}
	if a := sc.Actions[0]; a.Opcode != 4 || a.Type != [10]uint32{} {
		t.Errorf("win action %+v", a)
	}
	if a := sc.Actions[1]; a.Opcode != 5 || a.Type[0] != 1 || a.Value[0] != 5 || a.Type[1] != 0 {
		t.Errorf("lose action %+v, want action 5 with the reason 5 as a number", a)
	}
	for i, target := range []uint32{12, 11} {
		check, limit := sc.Conditions[2*i], sc.Conditions[2*i+1]
		if check.Opcode != 5 || check.Type[0] != 4 || check.Value[0] != target || limit.Opcode != 0x10002 || limit.Type[0] != 1 || limit.Value[0] != 0 {
			t.Errorf("arm %d check %+v constant %+v", i, check, limit)
		}
		tr := sc.Triggers[i]
		if tr.Left[0] != check.ID || tr.Right[0] != limit.ID || tr.Cmp[0] != 0 || tr.Acts[0] != sc.Actions[i].ID || tr.Once != 1 {
			t.Errorf("arm %d trigger %+v", i, tr)
		}
	}
	goals := host.Goals()
	if len(goals) < 3 || goals[0].Arm != "Win" || goals[0].Index < 0 || !strings.Contains(goals[0].Text, "unit 12") ||
		goals[1].Arm != "Lose" || goals[1].Index < 0 || !strings.Contains(goals[1].Text, "unit 11") {
		t.Fatalf("goal rows after the writes: %+v", goals)
	}
	facts := host.MapFacts()
	if !reflect.DeepEqual(facts.Wins, []string{"Win"}) || !reflect.DeepEqual(facts.Losses, []string{"Lose"}) {
		t.Fatalf("panel wins %v losses %v", facts.Wins, facts.Losses)
	}

	// The wizard writes the same win nodes through its one writer.
	wizard := secondArcHost(t)
	_, err := wizard.WriteTrigger(ui.WizardTrigger{Index: -1, Name: "Win", Once: 1,
		Pairs: []ui.WizardPair{{
			Left:  ui.WizardNode{Opcode: 5, Types: [10]uint32{4}, Values: [10]uint32{12}},
			Right: ui.WizardNode{Opcode: 0x10002, Types: [10]uint32{1}, Values: [10]uint32{0}},
		}},
		Actions: []ui.WizardNode{{Opcode: 4}}})
	if err != nil {
		t.Fatalf("the wizard's win trigger: %v", err)
	}
	if ws, _ := secondArcScript(t, wizard); len(ws.Actions) != 1 || ws.Actions[0].Opcode != 4 || len(ws.Conditions) != 2 || ws.Conditions[0].Opcode != 5 {
		t.Errorf("wizard script %+v", ws)
	}
}

// The structure arm has a row in the second game: check 21 hands word +0x42
// of the structure to the script unchanged (R2-ENGINE-2656). The table holds
// every arm and writes the structure arm as check 21 against 0.
func TestSecondMapHoldsTheStructureArmRow(t *testing.T) {
	host := secondArcHost(t)
	if err := host.model.AddArm(mapedit.ArmWinStructure, 1); err != nil {
		t.Errorf("a structure arm is refused on a second-game map: %v", err)
	}
	for _, arm := range []mapedit.ArmKind{mapedit.ArmWinUnit, mapedit.ArmLoseUnit, mapedit.ArmWinGroup, mapedit.ArmWinStructure} {
		if !host.model.HasArm(arm) {
			t.Errorf("the second game has no row for arm %d", arm)
		}
	}
	sc, _ := secondArcScript(t, host)
	if len(sc.Conditions) != 2 || sc.Conditions[0].Opcode != 21 || sc.Conditions[0].Type[0] != 9 || sc.Triggers[0].Cmp[0] != 5 {
		t.Errorf("structure arm script %+v", sc)
	}
}

// The second game's group win is check 1 on the picked unit's group, equal
// to 0 once, with action 4: check 1 counts the group's living and
// unconscious members (R2-ENGINE-2285). It is written as one edit and read
// back from the saved bytes.
func TestSecondMapGroupWinArmIsWrittenAndReadBack(t *testing.T) {
	b := secondFixtureMap()
	binary.LittleEndian.PutUint32(b[secondPayloads(b)(6)+alm.SecondUnitGroup:], 7)
	d, err := secondTestInspector(t).inspect(b, "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	if _, err := host.SetGoalTarget(goalIndex(t, host.Goals(), "Win", "no living or unconscious member"), ui.KindUnit, 0); err != nil {
		t.Fatalf("group win arm: %v", err)
	}
	sc, _ := secondArcScript(t, host)
	if len(sc.Actions) != 1 || len(sc.Conditions) != 2 || len(sc.Triggers) != 1 {
		t.Fatalf("script holds %d actions, %d checks, %d triggers", len(sc.Actions), len(sc.Conditions), len(sc.Triggers))
	}
	check, limit, tr := sc.Conditions[0], sc.Conditions[1], sc.Triggers[0]
	if a := sc.Actions[0]; a.Opcode != 4 || a.Type != [10]uint32{} {
		t.Errorf("win action %+v", a)
	}
	if check.Opcode != 1 || check.Type[0] != 2 || check.Value[0] != 7 || limit.Opcode != 0x10002 || limit.Type[0] != 1 || limit.Value[0] != 0 {
		t.Errorf("check %+v constant %+v", check, limit)
	}
	if tr.Left[0] != check.ID || tr.Right[0] != limit.ID || tr.Cmp[0] != 0 || tr.Acts[0] != sc.Actions[0].ID || tr.Once != 1 {
		t.Errorf("trigger %+v", tr)
	}
}

// The objectives view of a second-game map holds a drop row for each action
// 65538, the compiler's entry of the party's drop list (R2-ENGINE-2650), and
// none for any other node; the drop cell is written as an action 65538.
func TestSecondMapShowsTheDropZonesItHolds(t *testing.T) {
	host := secondArcHost(t)
	if _, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindAction}); err != nil {
		t.Fatal(err)
	}
	if rows := host.DropGoals(); len(rows) != 0 {
		t.Errorf("drop rows %+v", rows)
	}
	if _, err := host.SetDropCell(image.Pt(5, 5)); err != nil {
		t.Errorf("a drop cell is refused on a second-game map: %v", err)
	}
	if rows := host.DropGoals(); len(rows) != 1 || rows[0].Cell != image.Pt(5, 5) {
		t.Errorf("drop rows after the cell is set %+v", rows)
	}
	for _, seam := range []reflect.Type{reflect.TypeFor[ui.InspectionDropZones](), reflect.TypeFor[ui.InspectionScript](), reflect.TypeFor[ui.InspectionAreaAuthor](), reflect.TypeFor[ui.InspectionMapPanel]()} {
		if !host.Offers(seam) {
			t.Errorf("seam %v is off", seam)
		}
	}
}

// A zone drawn on a second-game map is check 2 over the four corner scalars,
// inclusive (R2-ENGINE-1730, R2-ENGINE-2134): unit, left, top, right, bottom.
// The area reader draws the same rectangle back, and an edge edit moves it.
func TestSecondMapZoneIsACheckTwoNodeWithTheDrawnEdges(t *testing.T) {
	host := secondArcHost(t)
	if _, err := host.AddBoxArea(image.Rect(3, 4, 8, 9), -1); err != nil {
		t.Fatalf("draw zone: %v", err)
	}
	sc, view := secondArcScript(t, host)
	if len(sc.Conditions) != 2 || len(sc.Triggers) != 1 {
		t.Fatalf("script holds %d checks, %d triggers", len(sc.Conditions), len(sc.Triggers))
	}
	box, one := sc.Conditions[0], sc.Conditions[1]
	if box.Opcode != 2 || box.Type[0] != 4 || box.Type[1] != 5 || box.Type[2] != 6 || box.Type[3] != 5 || box.Type[4] != 6 ||
		box.Value[1] != 3 || box.Value[2] != 4 || box.Value[3] != 7 || box.Value[4] != 8 {
		t.Errorf("zone check %+v", box)
	}
	if one.Opcode != 0x10002 || one.Value[0] != 1 || sc.Triggers[0].Left[0] != box.ID || sc.Triggers[0].Right[0] != one.ID {
		t.Errorf("zone pair %+v constant %+v", sc.Triggers[0], one)
	}
	areas, _ := mapload.ScriptAreas(view, sc, host.model.Profile().Ops)
	if len(areas) != 1 || areas[0].Shape != mapload.AreaBox || areas[0].Rect != image.Rect(3, 4, 8, 9) {
		t.Fatalf("areas %+v", areas)
	}
	if _, err := host.SetFields(ui.KindCondition, 0, []ui.InspectionFieldValue{{Key: "value3", Value: 10}, {Key: "value4", Value: 12}}); err != nil {
		t.Fatalf("edge edit: %v", err)
	}
	sc, view = secondArcScript(t, host)
	areas, _ = mapload.ScriptAreas(view, sc, host.model.Profile().Ops)
	if len(areas) != 1 || areas[0].Rect != image.Rect(3, 4, 11, 13) {
		t.Fatalf("areas after the edit %+v", areas)
	}
}

// The Map panel of a second-game map states the type-0 name and description,
// says what the game reads them for, and leaves off the lines no claim backs:
// the mode word and the start point; its name and description open the
// metadata prompt.
func TestSecondMapPanelStatesWhatTheMapHolds(t *testing.T) {
	host := secondArcHost(t)
	if _, err := host.SetGoalTarget(goalIndex(t, host.Goals(), "Win", "death of a unit"), ui.KindUnit, 1); err != nil {
		t.Fatal(err)
	}
	f := host.MapFacts()
	if f.Name != "Arc Map" || f.Description != "Win by the death of unit 12." || !reflect.DeepEqual(f.Wins, []string{"Win"}) {
		t.Errorf("facts %+v", f)
	}
	if f.NoMode || f.NoStart || f.NoMetadata || !strings.Contains(f.Reads, "network-game announcement") || !strings.Contains(f.Reads, "description") {
		t.Errorf("panel lines %+v", f)
	}
}

// A map no trigger of which runs action 4 sends no victory (R2-ENGINE-2133,
// Medium): the map check warns, and the warning goes once a win arm is written.
func TestSecondMapCheckWarnsOfAMapNothingWins(t *testing.T) {
	x := secondTestInspector(t)
	host := secondArcHost(t)
	rows := ofRule(findings(t, x, host.model, "second.alm"), ui.RuleVictory)
	if len(rows) != 1 || rows[0].Error || !strings.Contains(rows[0].Text, "no victory is sent") {
		t.Fatalf("victory findings %+v", rows)
	}
	if _, err := host.SetGoalTarget(goalIndex(t, host.Goals(), "Win", "death of a unit"), ui.KindUnit, 1); err != nil {
		t.Fatal(err)
	}
	if rows := ofRule(findings(t, x, host.model, "second.alm"), ui.RuleVictory); len(rows) != 0 {
		t.Fatalf("victory findings with a win arm: %+v", rows)
	}
}

// A first-game map keeps its arms, zone and panel as before: all four add
// rows and the protect row, the box check over a hero unit, the mode line and
// the start line.
func TestFirstMapKeepsItsArmsZoneAndPanel(t *testing.T) {
	e, _ := openGoalMap(t, armlessMap(t))
	host := e.Document().Edits.(*mapInspectionEdits)
	var arms []string
	for _, g := range host.Goals() {
		arms = append(arms, g.Arm+"/"+string(g.Pick))
	}
	if got := strings.Join(arms, " "); got != "Win/Unit Win/Unit Win/Structure Lose/Unit Protect/Unit" {
		t.Errorf("first-game goal rows %q", got)
	}
	if _, err := host.AddBoxArea(image.Rect(3, 4, 8, 9), -1); err != nil {
		t.Fatal(err)
	}
	sc, _ := secondArcScript(t, host)
	box := sc.Conditions[len(sc.Conditions)-2]
	if box.Opcode != 2 || box.Type[0] != 4 || box.Value[0] != 10001 || box.Value[1] != 3 || box.Value[4] != 8 {
		t.Errorf("first-game zone check %+v", box)
	}
	if f := host.MapFacts(); f.NoMode || f.NoStart || f.NoMetadata || f.Reads != "" {
		t.Errorf("first-game panel facts %+v", f)
	}
	if len(host.DropGoals()) != 1 {
		t.Errorf("first-game drop rows %+v", host.DropGoals())
	}
}
