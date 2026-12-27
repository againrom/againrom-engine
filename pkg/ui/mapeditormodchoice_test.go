package ui

import "testing"

func TestAModChoiceLabelWinsOverAChoiceNumber(t *testing.T) {
	f := InspectionField{Key: "default", Choices: []InspectionChoice{{Value: 0, Label: "1"}, {Value: 1, Label: "2"}, {Value: 2, Label: "3"}}}
	e := &MapEditor{}
	for given, want := range map[string]string{"1": "0", "2": "1", "3": "2", "0": "0"} {
		if got, err := e.modChoiceValue(f, given); err != nil || got != want {
			t.Errorf("%q takes %q (%v), want %q", given, got, err, want)
		}
	}
}
