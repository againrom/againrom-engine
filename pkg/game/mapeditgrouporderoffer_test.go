package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// offeredGroups is the group choices the drop-down of field n shows.
func offeredGroups(t *testing.T, e *ui.MapEditor, n int) []string {
	t.Helper()
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: n})
	trigClick(t, e, r, ok, "group field")
	got := slices.Clone(e.DropdownChoices())
	_ = e.Key("escape")
	return got
}

// A group command is carried out through a unit's group, so every list that
// offers the group of the command offers Main Heroes and the authored groups
// and no Player's group, the value the write refuses; the group of another
// group node still lists them.
func TestGroupCommandGroupListsOfferOnlyWhatTheWriteTakes(t *testing.T) {
	hasPlayer := func(list []string) bool {
		return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, "Player's group") })
	}
	check := func(what string, list []string) {
		t.Helper()
		if hasPlayer(list) || !slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, "Main Heroes") }) ||
			!slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, "Group 2") }) {
			t.Errorf("%s offers %q", what, list)
		}
	}
	e, _ := openGoalMap(t, orderMap(t))
	e.Fit()
	wizNewTrigger(t, e, "Mine")
	wizPress(t, e, "+action", 0)
	trigChoose(t, e, wizField(t, e, "a0.item"), "Order a group")
	check("the wizard's group order", offeredGroups(t, e, wizField(t, e, "a0.p0")))
	trigChoose(t, e, wizField(t, e, "a0.item"), "Give a group to a player")
	if list := offeredGroups(t, e, wizField(t, e, "a0.p0")); !hasPlayer(list) {
		t.Errorf("the wizard's give-a-group row lost the Player's groups: %q", list)
	}

	e, _ = openGoalMap(t, triggerMap(t))
	e.Select(trigRecord(t, e, "Trigger", 1), true)
	trigDetails(t, e)
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlRowButton, N: 11, K: 0, Flag: false})
	trigClick(t, e, r, ok, "Edit action 1")
	trigChoose(t, e, 1, "Group command")
	trigChoose(t, e, 2, "Stand Ground")
	check("the node form's group order", offeredGroups(t, e, 3))

	order := scriptNode{label: "order", opcode: 6, id: 4, tags: []uint32{mapload.ScriptConst, mapload.ScriptGroup}, values: []uint32{4, 0}}
	h := parameterEditorOf(t, parameterMapWith(t, order))
	var names []string
	for _, f := range h.Document().Edits.Fields(ui.RecordKind("Action"), 3) {
		if f.Key == "value1" {
			for _, c := range f.Choices {
				names = append(names, c.Label)
			}
		}
	}
	check("the field list of the group order", names)
}

// Main Heroes, the one reserved group a group command takes, is written by the
// wizard as the dword the shipped orders hold.
func TestWizardWritesAnOrderToMainHeroes(t *testing.T) {
	e, _ := openGoalMap(t, orderMap(t))
	e.Fit()
	wizNewTrigger(t, e, "Mine")
	wizPress(t, e, "+action", 0)
	trigChoose(t, e, wizField(t, e, "a0.item"), "Order a group")
	trigChoose(t, e, wizField(t, e, "a0.p0"), "Main Heroes")
	trigChoose(t, e, wizField(t, e, "a0.p1"), "Stand Ground")
	wizApply(t, e)
	sc := wizScript(t, e.Document().SourceBytes)
	n := wizNode(t, sc.Actions, sc.Triggers[len(sc.Triggers)-1].Acts[0])
	if n.Opcode != 6 || n.Value[0] != 3 || n.Value[9] != scriptprofile.PartyHeroesGroup || n.Type[9] != mapload.ScriptGroup {
		t.Fatalf("the order node reads %+v", n)
	}
}
