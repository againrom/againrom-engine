package mapload

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// A roster past the first game's width keeps its authored relations and its
// forced diagonal in the second game, and drops them in the first. Both games
// start a pair hostile when exactly one of the two is of kind zero.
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
	groups[21].Participant = 0x102
	second := relationFrom(groups, sim.ScriptROM2.Profile())
	if second.Width() != 70 || second.Byte(55, 1) != 1 || second.Byte(49, 1) != 1 || second.Stored(55, 55) != 2 {
		t.Fatalf("second game: width %d M[55][1]=%d M[49][1]=%d M[55][55]=%d",
			second.Width(), second.Byte(55, 1), second.Byte(49, 1), second.Stored(55, 55))
	}
	first := relationFrom(groups, sim.ScriptROM1.Profile())
	if first.Width() != 50 || first.Byte(49, 1) != 1 || first.Byte(55, 1) != 0 {
		t.Fatalf("first game: width %d M[49][1]=%d M[55][1]=%d",
			first.Width(), first.Byte(49, 1), first.Byte(55, 1))
	}
	// AI-DIPLO-083, R2-ENGINE-4442: kind zero is the whole word 2 or a zero low
	// byte, so 0x100 is of kind zero and 0x102 is not.
	for game, rel := range map[string]sim.Relations{"first": first, "second": second} {
		for _, c := range []struct {
			a, b uint32
			want byte
		}{{17, 18, 1}, {17, 19, 0}, {18, 19, 1}, {18, 20, 0}, {20, 21, 1}, {20, 22, 0}, {21, 22, 1}} {
			if rel.Byte(c.a, c.b) != c.want || rel.Byte(c.b, c.a) != c.want {
				t.Errorf("%s game: pair (%d,%d) = %d/%d, want %d both ways",
					game, c.a, c.b, rel.Byte(c.a, c.b), rel.Byte(c.b, c.a), c.want)
			}
		}
	}
}
