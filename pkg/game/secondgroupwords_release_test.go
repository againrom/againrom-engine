package game

import (
	"testing"

	"againrom/pkg/sim"
)

// secondEntryGroup is one Group of the original's own save of the entry into
// mission 10 (R2-SESSION-916): its unit count, the mean cell at +0x00 and
// +0x28, the three spread bytes from +0x2a, the radius at +0x2d and +0x38, the
// gate +0x45 and the mark +0x48.
type secondEntryGroup struct {
	units, programme  int
	x, y              uint8
	spread            [3]uint8
	radius, gate, set uint8
}

var secondEntryGroups = []secondEntryGroup{
	{1, 3, 0, 0, [3]uint8{}, 0, 1, 1},
	{4, 18, 19, 65, [3]uint8{5, 5, 10}, 10, 1, 0},
	{3, 18, 13, 24, [3]uint8{3, 8, 11}, 11, 1, 0},
	{3, 18, 20, 16, [3]uint8{7, 8, 15}, 15, 0, 0},
	{3, 18, 29, 40, [3]uint8{3, 4, 7}, 20, 1, 0},
	{3, 18, 37, 36, [3]uint8{2, 4, 6}, 20, 0, 0},
	{4, 18, 42, 15, [3]uint8{3, 4, 7}, 20, 1, 1},
	{1, 18, 46, 11, [3]uint8{0, 6, 6}, 20, 1, 1},
	{4, 18, 47, 11, [3]uint8{2, 8, 10}, 10, 1, 1},
	{1, 18, 66, 23, [3]uint8{0, 4, 4}, 20, 0, 0},
	{1, 18, 38, 68, [3]uint8{0, 5, 5}, 20, 0, 0},
	{1, 18, 64, 36, [3]uint8{0, 7, 7}, 20, 1, 1},
	{1, 18, 67, 68, [3]uint8{0, 12, 12}, 12, 1, 1},
}

// words holds the entry fields except the list pointer and the subcell fractions.
func (g secondEntryGroup) words() (ai [0x4c]uint8) {
	ai[0x00], ai[0x01], ai[0x28], ai[0x29], ai[0x25], ai[0x27] = g.x, g.y, g.x, g.y, g.x, g.y
	ai[0x20], ai[0x2d], ai[0x38] = uint8(g.programme), g.radius, g.radius
	copy(ai[0x2a:], g.spread[:])
	ai[0x45], ai[0x48] = g.gate, g.set
	return ai
}

// TestReleaseSecondMissionTenGroupWordsAreTheOriginals enters mission 10 of
// the second game anew and compares each Group's words with the original's
// save of the same entry, the gate +0x45 at the entry and again after the first
// group turn counted it anew.
func TestReleaseSecondMissionTenGroupWordsAreTheOriginals(t *testing.T) {
	f := secondGameFront(t)
	app := f.App("mission 10 groups")
	app.Layout(1024, 768)
	enterSecondCampaignMission(t, app)
	read := func() []sim.SavedGroup {
		t.Helper()
		groups, _, present := f.live.world.SavedGroups()
		if !present || len(groups) != len(secondEntryGroups) {
			t.Fatalf("registry %v holds %d Groups, the original's save %d", present, len(groups), len(secondEntryGroups))
		}
		return groups
	}
	for i, g := range read() {
		want := secondEntryGroups[i]
		if len(g.Members) != want.units {
			t.Errorf("Group %d of owner %d holds %d units, want %d", i, g.Owner.Owner, len(g.Members), want.units)
		}
		words := want.words()
		if want.programme == 18 {
			// The two low bytes are the fractions of the mean (R2-ENGINE-5851).
			var x, y int
			for _, m := range g.Members {
				e, ok := f.live.world.Entity(m.Entity)
				if !m.Bound || !ok {
					t.Fatalf("Group %d has no actor for %+v", i, m)
				}
				fx, fy, fine := f.live.world.ActorFinePosition(m.Entity)
				if !fine {
					fx, fy = 128, 128
				}
				x += int(e.X)*256 + int(fx)
				y += int(e.Y)*256 + int(fy)
			}
			words[0x24], words[0x26] = byte(x/want.units), byte(y/want.units)
		}
		for at, b := range words {
			if g.AI[at] != b {
				t.Errorf("Group %d of owner %d: +0x%02x = %d, want %d", i, g.Owner.Owner, at, g.AI[at], b)
			}
		}
	}
	counted := func() bool {
		for _, g := range read() {
			if g.AI[0x45] == 0 {
				return true
			}
		}
		return false
	}
	for i := 0; i < 64 && !counted(); i++ {
		sim.Step(f.live.world, nil)
	}
	for i, g := range read() {
		if want := secondEntryGroups[i].gate; g.AI[0x45] != want {
			t.Errorf("Group %d of owner %d: +0x45 = %d after the first group turn, want %d", i, g.Owner.Owner, g.AI[0x45], want)
		}
	}
}
