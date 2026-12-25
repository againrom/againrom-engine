package ui

import (
	"slices"
	"testing"
)

// A map Shop's page appends the unit it shows, so a selection can hold a
// larger id first. A toggle of the later unit takes it out.
func TestToggleRemovesAUnitFromAnUnsortedSelection(t *testing.T) {
	if got := toggled(selection{9, 3}, 3); !slices.Equal(got, selection{9}) {
		t.Fatalf("toggled = %v, want [9]", got)
	}
}
