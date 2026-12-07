package game

import (
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// The rows of mod.GuestRows by index.
const (
	rowSkills = iota
	rowSpells
	rowBest
)

// tpm is a window choice with the plays box and the three rows as named here.
func tpm(on, skills, spells, best bool) ui.TestPlayMember {
	return ui.TestPlayMember{On: on, Rows: [ui.TestPlayMostRows]bool{rowSkills: skills, rowSpells: spells, rowBest: best}}
}

// Every row of mod.GuestRows has its step, and a step's grant is set; the
// table the window, the profile and the mission file read is the one the
// grant reads.
func TestGuestRowStepsFollowTheTable(t *testing.T) {
	for i, r := range mod.GuestRows {
		s := guestRowSteps[i]
		if s.offered == nil || s.grant == nil {
			t.Fatalf("row %q has no offered test or grant step", r.Key)
		}
		var g mod.GuestMember
		if r.Has(g) {
			t.Fatalf("row %q is asked for by an empty member", r.Key)
		}
		r.Set(&g)
		if !r.Has(g) {
			t.Fatalf("row %q is not asked for after Set", r.Key)
		}
	}
}
