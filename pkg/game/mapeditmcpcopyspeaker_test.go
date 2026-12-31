package game

import (
	"fmt"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// A trigger whose line a map speaker says is not copied to another map, where
// the number names another row.
func TestCopyBetweenMapsRefusesATriggerThatAMapSpeakerSpeaks(t *testing.T) {
	_, source, _ := modSpeakerEditor(t)
	id, err := source.AddUnitSpeaker(speakerLady, "Lady")
	if err != nil {
		t.Fatal(err)
	}
	// Action 0 of the map is its message.
	if _, _, err := source.CreateMessage(ui.InspectionMessageOwner{Kind: ui.KindAction, Index: 0, Key: "value0"}, "Halt", id); err != nil {
		t.Fatal(err)
	}
	record, err := source.model.NewTrigger(alm.ScriptTrigger{Name: "Say", Acts: []uint32{1}, Once: 1})
	if err != nil {
		t.Fatal(err)
	}
	trigger, err := source.model.Place(mapedit.KindTrigger, record)
	if err != nil {
		t.Fatal(err)
	}
	clip, _, err := source.CopyRecords([]ui.RecordRef{{Kind: ui.KindUnit, Index: 0}})
	if err != nil {
		t.Fatal(err)
	}
	_, target, _ := modSpeakerEditor(t)
	report, err := target.PlanClipTriggers(clip, []ui.ClipTrigger{{Index: trigger}})
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("map speaker %d: Lady", id); !slices.Contains(report.Refused, want) {
		t.Fatalf("refused %q, want %q", report.Refused, want)
	}
}
