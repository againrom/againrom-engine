package ui

import (
	"testing"
)

// An empty name at the make speaker prompt is the unit's own: the record is
// written and picked, and no window is asked.
func TestNewSpeakerEmptyNameTakesTheUnitsName(t *testing.T) {
	e, h, requests := speakerAddEditor(t, "en")
	armSpeakerPrompt(t, e)
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	noRequest(t, requests)
	if len(h.added) != 1 || h.added[0] != ([2]any{1, ""}) || e.prompt.open() || e.obj.buf[1] != "20000" {
		t.Fatalf("added %v, prompt %v, speaker %q", h.added, e.prompt.kind, e.obj.buf[1])
	}
}

// A unit a record of the list shows is still its own speaker where the host
// binds records to units: the click opens make speaker rather than taking the
// record, and Enter writes the unit's record. A host that binds none takes
// the record (TestMessageSpeakerTakesAClickOnAUnit).
func TestSpeakerPickOfAShownUnitMakesItsOwnSpeaker(t *testing.T) {
	e, h, _ := speakerAddEditor(t, "en")
	pressSpeakerPick(t, e, 0)
	clickCell(e, cellShownUnit)
	if e.prompt.kind != promptSpeaker || e.obj.buf[1] != "-1" {
		t.Fatalf("the click left prompt %v, speaker %q", e.prompt.kind, e.obj.buf[1])
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	if len(h.added) != 1 || h.added[0] != ([2]any{0, ""}) || e.obj.buf[1] != "20000" {
		t.Fatalf("added %v, speaker %q", h.added, e.obj.buf[1])
	}
}
