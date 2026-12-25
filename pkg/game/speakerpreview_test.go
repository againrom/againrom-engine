package game

import (
	"maps"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// The editor's speaker preview puts first the units the game puts first
// (DIV-7587): those of the triggers that send an existing page, and for a
// page not yet made those of the trigger that is to send it.
func TestSpeakerPreviewNamesTheUnitsOfTheMessagesTrigger(t *testing.T) {
	model, err := mapedit.New(synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Type7Payload: areaScript(
		[]scriptNode{{label: "talk", opcode: 2, id: 1, values: []uint32{4}, tags: []uint32{1}},
			{label: "other", opcode: 2, id: 2, values: []uint32{5}, tags: []uint32{1}}},
		[]scriptNode{{label: "alive", opcode: 5, id: 1, values: []uint32{57}, tags: []uint32{4}},
			{label: "zero", opcode: 0x10002, id: 2, values: []uint32{62}, tags: []uint32{1}},
			{label: "alive", opcode: 5, id: 3, values: []uint32{62}, tags: []uint32{4}}},
		[]areaTrigger{{name: "Talk", pairs: [][3]uint32{{1, 2, 1}}, acts: []uint32{1}},
			{name: "Other", pairs: [][3]uint32{{3, 2, 1}}, acts: []uint32{2}}})}))
	if err != nil {
		t.Fatal(err)
	}
	s := &mapInspectionEdits{inspector: &MapInspector{}, model: model}
	plan := &ui.WizardTrigger{Pairs: []ui.WizardPair{{Left: ui.WizardNode{Types: [10]uint32{4}, Values: [10]uint32{71}}}}}
	for _, c := range []struct {
		name  string
		page  uint32
		owner *ui.InspectionMessageOwner
		want  []uint32
	}{
		{"an existing page", 4, nil, []uint32{57}},
		{"another page", 5, nil, []uint32{62}},
		{"a new page of no trigger", ui.NewMessagePage, nil, nil},
		{"a new page of a trigger's row", ui.NewMessagePage, &ui.InspectionMessageOwner{Kind: ui.KindTrigger, Index: 1}, []uint32{62}},
		{"a new page of a listed action", ui.NewMessagePage, &ui.InspectionMessageOwner{Kind: ui.KindAction, Index: 0}, []uint32{57}},
		{"a new page of the wizard's plan", ui.NewMessagePage, &ui.InspectionMessageOwner{Kind: ui.KindTrigger, Index: 1, Trigger: plan}, []uint32{71}},
	} {
		s.SetMessageSender(c.owner)
		if got := slices.Sorted(maps.Keys(s.messageNamed(c.page))); !slices.Equal(got, c.want) {
			t.Errorf("%s: units %v, want %v", c.name, got, c.want)
		}
	}
}
