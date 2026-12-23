package game

import (
	"image"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/ui"
)

// A refused unit says why, in the cause the pick can word: a creature of a
// class no portrait record carries has no picture, a person whose keys name
// no definition has no placement, and a person a record fits but another
// unit shows first is named with that record and the cell it shows.
func TestUnitSpeakerNamesWhyNone(t *testing.T) {
	const faceless = 36
	_, s := speakerPickEditorOn(t, speakerPickMapOf([]synth.ALMUnit{
		pickUnit(pickGoblinCell, pickGoblinClass, 1, 0, 2),
		pickUnit(pickLadyCell, faceless, 1, 0, 3),
		pickUnit(pickFighterCell, 1, 999, 1, 4),
		pickUnit(image.Pt(40, 16), 4, 0, 0, 5),
		pickUnit(pickPaladinCell, 1, 25, 1, 1),
	}))
	// The game builds no unit of a class without a Units row.
	row := dbEntry{name: "Faceless", params: slices.Clone(s.inspector.table.Units.(dbCollection)[1].params)}
	row.params[29] = faceless
	s.inspector.table.Units, s.speakers = append(s.inspector.table.Units.(dbCollection), row), nil
	for _, tc := range []struct {
		name  string
		unit  int
		cause ui.SpeakerCause
	}{
		{"a goblin with a portrait record", 0, ui.SpeakerShown},
		{"a creature class no record carries", 1, ui.SpeakerNoPicture},
		{"keys that name no definition", 2, ui.SpeakerNoPlacement},
		{"a woman shown after the paladin", 3, ui.SpeakerNotFirst},
	} {
		_, why := s.UnitSpeaker(tc.unit)
		if why.Cause != tc.cause {
			t.Errorf("%s: unit %d cause %d, want %d", tc.name, tc.unit, why.Cause, tc.cause)
		}
		if tc.cause == ui.SpeakerNotFirst && (why.Record != 3 || why.Cell != pickPaladinCell) {
			t.Errorf("%s: record %d at %v, want record 3 at %v", tc.name, why.Record, why.Cell, pickPaladinCell)
		}
	}
}
