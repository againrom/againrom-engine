package game

import (
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// The areas of a trigger being built are those the map shows once it is
// written: a box whose first corner lies past the second never holds and has
// none (TRIG-CHECKGEOM-130), and a square whose centre lies off the map has
// none either.
func TestTriggerPlacesAreTheAreasOfTheWrittenTrigger(t *testing.T) {
	conditions := []scriptNode{
		{label: "swapped", opcode: 2, id: 1, values: []uint32{10001, 8, 4, 3, 6}, tags: []uint32{4, 5, 6, 5, 6}},
		{label: "one", opcode: 0x10002, id: 2, values: []uint32{1}, tags: []uint32{1}},
	}
	o := synth.ALMOptions{Width: 40, Height: 40, Type7Payload: goalScript([]scriptNode{{label: "win", opcode: 4, id: 1}}, conditions,
		[]goalTrigger{{name: "A", left: 1, right: 2, actions: []uint32{1}}})}
	e, _ := openGoalMap(t, built(t, o, nil, nil).Bytes())
	host := e.Document().Edits.(ui.InspectionTriggerPlaces)
	one := ui.WizardNode{ID: 2, Keep: true}
	box := ui.WizardNode{Opcode: 2, Types: [10]uint32{4, 5, 6, 5, 6}, Values: [10]uint32{10001, 3, 4, 8, 6}}
	off := ui.WizardNode{Opcode: 15, Types: [10]uint32{3, 5, 6}, Values: [10]uint32{1, 41, 20}}
	four := ui.WizardNode{Opcode: 0x10002, Types: [10]uint32{1}, Values: [10]uint32{4}}
	if got := host.TriggerPlaces([]ui.WizardPair{{Left: ui.WizardNode{ID: 1, Keep: true}, Right: one}, {Left: off, Right: four, Cmp: 5}}); len(got) != 0 {
		t.Fatalf("a box that never holds and a square off the map have the areas %v", got)
	}
	if got, want := host.TriggerPlaces([]ui.WizardPair{{Left: box, Right: one}}), []image.Rectangle{image.Rect(3, 4, 9, 7)}; !slices.Equal(got, want) {
		t.Fatalf("the box has the areas %v, want %v", got, want)
	}
	conditions[0].values = []uint32{10001, 3, 4, 8, 6}
	conditions = append(conditions, conditions[0])
	o.Type7Payload = goalScript(nil, conditions, nil)
	e, _ = openGoalMap(t, built(t, o, nil, nil).Bytes())
	host = e.Document().Edits.(ui.InspectionTriggerPlaces)
	if got := host.TriggerPlaces([]ui.WizardPair{{Left: ui.WizardNode{ID: 1, Keep: true}, Right: one}}); len(got) != 0 {
		t.Fatalf("ambiguous kept condition drew %v", got)
	}
}

// A picked unit gives only a number a script finds it by, and a group number
// counts the units of the owner it resolves to (AI-366, R2-ENGINE-3534).
func TestAPickedUnitGivesTheNumberAScriptFindsItBy(t *testing.T) {
	m := &alm.Map{Units: []alm.Unit{{UnitID: 10005, Owner: 1, GroupID: 5}, {UnitID: 7, Owner: 2, GroupID: 5}}}
	if v, err := goalValue(m, scriptprofile.First, scriptUnitParam, ui.KindUnit, 0); err == nil {
		t.Errorf("a unit with a hero's number gave %d", v)
	}
	if v, err := goalValue(m, scriptprofile.First, scriptUnitParam, ui.KindUnit, 1); err != nil || v != 7 {
		t.Errorf("unit 7 gave %d, %v", v, err)
	}
	if got, _, ok := groupTarget(m, 5); !ok || !strings.Contains(got, "1 units of player 2") {
		t.Errorf("group 5 reads %q", got)
	}
	if v, err := goalValue(m, scriptprofile.First, scriptGroupParam, ui.KindUnit, 0); err == nil {
		t.Errorf("picking player 1 targeted player 2 through group %d", v)
	}
	if v, err := goalValue(m, scriptprofile.First, scriptGroupParam, ui.KindUnit, 1); err != nil || v != 5 {
		t.Errorf("player 2 gave group %d, %v", v, err)
	}
	m.Units[1].GroupID = scriptprofile.PlayerGroupValue(50)
	if _, err := goalValue(m, scriptprofile.Second, scriptGroupParam, ui.KindUnit, 1); err == nil {
		t.Error("picked a group whose number names every unit of player 50")
	}
	if _, err := goalValue(m, scriptprofile.First, scriptGroupParam, ui.KindUnit, 1); err != nil {
		t.Fatal(err)
	}
}
