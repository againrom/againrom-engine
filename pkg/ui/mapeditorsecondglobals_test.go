package ui

import (
	"testing"

	"againrom/pkg/scriptprofile"
)

// On a second-game map the trigger wizard offers the three global rows when
// the map belongs to a mod that names a global, and none otherwise, as on a
// first-game map. The rows come from the second game's operation rows.
func TestSecondGameTriggerWizardOffersTheGlobalRowsInAMod(t *testing.T) {
	e, _ := wizardChoiceEditor(t)
	e.Layout(1920, 1080)
	e.doc.Script.Limits = scriptprofile.Second
	e.doc.Script.Catalog = secondCatalog()
	globalRows := func() map[uint32]wizItem {
		out := map[uint32]wizItem{}
		for _, condition := range []bool{true, false} {
			for _, it := range e.wizItems(condition) {
				if it.subject == subjectGlobals {
					out[it.opcode] = it
				}
			}
		}
		return out
	}
	delete(e.doc.Script.Targets, ScriptGlobalParameter)
	if got := globalRows(); len(got) != 0 {
		t.Fatalf("outside a mod the wizard offers %d global rows", len(got))
	}
	if e.doc.Script.Targets == nil {
		e.doc.Script.Targets = map[uint32][]InspectionScriptTarget{}
	}
	e.doc.Script.Targets[ScriptGlobalParameter] = []InspectionScriptTarget{{Value: 1, Name: "goblins_driven"}}
	got := globalRows()
	for _, id := range []uint32{scriptprofile.ReadGlobalOp, scriptprofile.SetGlobalOp, scriptprofile.AddGlobalOp} {
		it, ok := got[id]
		if !ok {
			t.Errorf("a second-game map in a mod offers no ready row for operation %d", id)
			continue
		}
		if len(it.params) == 0 || it.params[0].kind != wpGlobal {
			t.Errorf("operation %d reads its first parameter as %+v, want a global", id, it.params)
		}
	}
}
