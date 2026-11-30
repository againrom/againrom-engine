package scriptprofile

import "testing"

// TestPlayerGroupFollowsTheWidth pins each game's Player's group range to its
// relation width: Players 1 through 49 in the first game, 1 through 69 in the
// second, and one reserved band, that of the second game, in both.
func TestPlayerGroupFollowsTheWidth(t *testing.T) {
	for _, c := range []struct {
		name string
		p    Profile
		last uint32
	}{{"first game", First, 49}, {"second game", Second, 69}} {
		if c.p.Players != c.last+1 {
			t.Fatalf("%s: %d Players, want %d", c.name, c.p.Players, c.last+1)
		}
		for _, n := range []uint32{1, c.last} {
			if got, ok := c.p.PlayerGroupOf(PlayerGroupValue(n)); !ok || got != n {
				t.Errorf("%s: Player %d's group reads %d, %t", c.name, n, got, ok)
			}
		}
		for _, v := range []uint32{PlayerGroupBase, PlayerGroupValue(c.last + 1), PartyHeroesGroup} {
			if _, ok := c.p.PlayerGroupOf(v); ok {
				t.Errorf("%s: %#x reads as a Player's group", c.name, v)
			}
		}
	}
	for _, c := range []struct {
		name string
		p    Profile
		last uint32
	}{{"first game", First, 49}, {"second game", Second, 69}} {
		if !c.p.ReservedGroup(PlayerGroupValue(1)) || !c.p.ReservedGroup(PlayerGroupValue(c.last)) ||
			c.p.ReservedGroup(PlayerGroupValue(c.last+1)) || c.p.ReservedGroup(PlayerGroupValue(MaxPlayers)) ||
			c.p.ReservedGroup(PlayerGroupBase) || !c.p.ReservedGroup(PartyHeroesGroup) {
			t.Errorf("%s: the reserved band is not Players 1 through %d and Main Heroes", c.name, c.last)
		}
	}
}
