package game

import (
	"reflect"
	"testing"

	"againrom/pkg/ui"
)

// A speaker whose extra quest is completed is not in the live arrays, so the
// tavern lists the mercenary and the sentinel only, whatever record the
// campaign still holds, and no selection is retargeted.
func TestCompletedExtraTavernSpeakerIsNotListed(t *testing.T) {
	f := tavernAvailabilityFrontEnd(t, true)
	s := f.townUI
	want := []string{"Mercenary 3", "NPC 90"}
	if got := tavernLabels(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("roster before completion = %v, want %v", got, want)
	}
	s.TownSurfaceClick(ui.TownSurfaceControl{Kind: ui.TownSurfaceControlCell, Index: 1}, false)
	if _, accepted := f.Town.Won(31); !accepted {
		t.Fatal("extra quest completion was rejected")
	}
	if got := tavernLabels(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("roster after completion = %v, want %v", got, want)
	}
	if got := f.Town.TavernRoster(); !reflect.DeepEqual(got, f.Town.Offers(TownTavern)) {
		t.Fatalf("roster %+v differs from the live offers %+v", got, f.Town.Offers(TownTavern))
	}
}
