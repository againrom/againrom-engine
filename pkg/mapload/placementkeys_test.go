package mapload

import (
	"testing"

	"againrom/pkg/formats/alm"
)

// TestPlacementKeysRowsForBothGames reads the placement-key row of each game:
// the first game has class fields, no reward mark and no Inn role, and
// places a human by definition id; the second keeps the row's low three
// bits as the roles, reads the reward mark and places a human by server id
// under the person flag.
func TestPlacementKeysRowsForBothGames(t *testing.T) {
	marked := alm.Unit{DefID: 0x8f}
	for _, c := range []struct {
		name   string
		keys   UnitKeys
		fields bool
		mark   bool
		roles  uint32
		human  alm.Unit
	}{
		{"first", ClassUnitKeys, true, false, 0, alm.Unit{DefID: 9}},
		{"second", ServerUnitKeys, false, marked.RewardMarkROM2(), 7, alm.Unit{ServerID: 9, Flags: rom2PersonFlag}},
	} {
		if got := c.keys.classPlacementFields(); got != c.fields {
			t.Errorf("%s: class fields %v, want %v", c.name, got, c.fields)
		}
		if got := c.keys.placedRewardMark(marked); got != c.mark {
			t.Errorf("%s: reward mark %v, want %v", c.name, got, c.mark)
		}
		if got := c.keys.innRoles(marked); got != c.roles {
			t.Errorf("%s: inn roles %d, want %d", c.name, got, c.roles)
		}
		if got := c.keys.humanPlacement(9); got != c.human {
			t.Errorf("%s: human placement %+v, want %+v", c.name, got, c.human)
		}
	}
}
