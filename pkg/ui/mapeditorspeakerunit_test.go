package ui

import (
	"testing"
)

// A unit a record of the list shows is still its own speaker where the host
// binds records to units: the click makes the unit's own speaker rather than
// taking the record. A host that binds none takes the record
// (TestMessageSpeakerTakesAClickOnAUnit).
func TestSpeakerPickOfAShownUnitMakesItsOwnSpeaker(t *testing.T) {
	e, _, _ := speakerAddEditor(t, "en")
	pressSpeakerPick(t, e, 0)
	clickCell(e, cellShownUnit)
	if e.prompt.open() || e.obj.buf[1] != "10007" || e.obj.madeSpeakers[10007] != 0 {
		t.Fatalf("the click left prompt %v, speaker %q, made %v", e.prompt.kind, e.obj.buf[1], e.obj.madeSpeakers)
	}
}
