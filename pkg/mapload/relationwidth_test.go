package mapload

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// A roster past the first game's width keeps its authored relations and its
// forced diagonal in the second game, and drops them in the first.
func TestRosterRelationFollowsTheGameWidth(t *testing.T) {
	groups := make([]alm.Group, 56)
	for i := range groups {
		groups[i].Relation[0] = 1
	}
	second := relationFrom(groups, sim.ScriptROM2.Profile().Players)
	if second.Width() != 70 || second.Byte(55, 1) != 1 || second.Byte(49, 1) != 1 || second.Stored(55, 55) != 2 {
		t.Fatalf("second game: width %d M[55][1]=%d M[49][1]=%d M[55][55]=%d",
			second.Width(), second.Byte(55, 1), second.Byte(49, 1), second.Stored(55, 55))
	}
	first := relationFrom(groups, sim.ScriptROM1.Profile().Players)
	if first.Width() != 50 || first.Byte(49, 1) != 1 || first.Byte(55, 1) != 0 {
		t.Fatalf("first game: width %d M[49][1]=%d M[55][1]=%d", first.Width(), first.Byte(49, 1), first.Byte(55, 1))
	}
}
