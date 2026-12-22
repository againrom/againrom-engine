package game

import (
	"testing"

	"againrom/pkg/ui"
)

// The Scenario palette's New trigger button works on a second-game map: it
// adds one trigger and opens it in the wizard with its name selected.
func TestSecondMapNewTriggerButtonOpensTheWizard(t *testing.T) {
	x := secondTestInspector(t)
	doc, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	e := ui.NewMapEditor(nil, nil, func(string) (*ui.InspectionDocument, error) { return doc, nil })
	e.SetCardFont(viewsCardFont())
	e.Layout(1920, 1080)
	if err := e.Open("second.alm"); err != nil {
		t.Fatal(err)
	}
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlListButtonKey, Key: "newtrigger"})
	if !ok {
		if err := e.Key("scripts"); err != nil {
			t.Fatal(err)
		}
		r, ok = e.FindControl(ui.ControlQuery{Role: ui.ControlListButtonKey, Key: "newtrigger"})
	}
	trigClick(t, e, r, ok, "palette button newtrigger")
	if n := len(e.Document().Script.Triggers); n != 1 || !e.WizardShown() {
		t.Fatalf("the map holds %d triggers, want 1; wizard shown %v", n, e.WizardShown())
	}
}
