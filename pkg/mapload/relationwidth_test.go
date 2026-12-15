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
	groups[0].Participant = 0
	groups[17].Participant = 1
	groups[18].Participant = 2
	groups[19].Participant = 1
	groups[20].Participant = 0x100
	second := relationFrom(groups, sim.ScriptROM2.Profile())
	if second.Width() != 70 || second.Byte(55, 1) != 1 || second.Byte(49, 1) != 1 || second.Stored(55, 55) != 2 {
		t.Fatalf("second game: width %d M[55][1]=%d M[49][1]=%d M[55][55]=%d",
			second.Width(), second.Byte(55, 1), second.Byte(49, 1), second.Stored(55, 55))
	}
	// R2-ENGINE-4442: off-roster pairs start hostile when exactly one kind byte
	// is zero (Participant 2 treated as 0), else 0.
	if second.Byte(1, 18) != 1 || second.Byte(18, 1) != 1 || second.Byte(1, 19) != 0 ||
		second.Byte(18, 19) != 1 || second.Byte(19, 18) != 1 || second.Byte(18, 20) != 0 {
		t.Fatalf("second game off-roster: (1,18)=%d/%d (1,19)=%d (18,19)=%d/%d (18,20)=%d",
			second.Byte(1, 18), second.Byte(18, 1), second.Byte(1, 19),
			second.Byte(18, 19), second.Byte(19, 18), second.Byte(18, 20))
	}
	if second.Byte(20, 21) != 1 || second.Byte(21, 20) != 1 {
		t.Fatalf("second game high-byte kind: (20,21)=%d/%d",
			second.Byte(20, 21), second.Byte(21, 20))
	}
	first := relationFrom(groups, sim.ScriptROM1.Profile())
	if first.Width() != 50 || first.Byte(49, 1) != 1 || first.Byte(55, 1) != 0 || first.Byte(1, 18) != 0 {
		t.Fatalf("first game: width %d M[49][1]=%d M[55][1]=%d M[1][18]=%d",
			first.Width(), first.Byte(49, 1), first.Byte(55, 1), first.Byte(1, 18))
	}
}
