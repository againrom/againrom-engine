package sim

import (
	"slices"
	"testing"
)

// A unit carrying one item and a purse of 7 dies on a cell whose sack holds
// entries distinct items and 5 gold, under a build whose death merge refuses
// a sack of limit entries or more.
func deathOnFullSack(t *testing.T, entries, limit int) Sack {
	t.Helper()
	w := mustStockedWorld(t, 1,
		[]Entity{{ID: 1, X: 4, Y: 6, HP: 1, MaxHP: 10, Purse: 7}},
		[]Stock{{ID: 1, Items: []uint16{0x101}}})
	codes := make([]uint16, entries)
	for k := range codes {
		codes[k] = uint16(0x1000 + k)
	}
	if err := w.ReplaceGroundSacks([]Sack{makeSack(4, 6, 5, plainItems(codes))}); err != nil {
		t.Fatal(err)
	}
	w.SetBuildRules(BuildRules{DeathSackCap: limit})
	Step(w, []Command{TerminalKill(1)})
	sacks := w.Sacks()
	if len(sacks) != 1 {
		t.Fatalf("%d sacks, want 1", len(sacks))
	}
	if carried, _ := w.Carried(1); len(carried) != 0 {
		t.Fatalf("body still carries %v", carried)
	}
	return sacks[0]
}

// The Russian merge returns at once when the cell's sack holds 1024 entries
// or more: the bag's items are lost and the gold is still added. Below the
// bound, and in a build with none, the bag joins the sack (R2-ENGINE-1828).
func TestDeathBagMergesNothingIntoASackOfTheBuildsBound(t *testing.T) {
	for _, c := range []struct {
		name           string
		entries, limit int
		items          int
	}{
		{"full sack", 1024, 1024, 1024},
		{"one below the bound", 1023, 1024, 1024},
		{"no bound", 1024, 0, 1025},
	} {
		s := deathOnFullSack(t, c.entries, c.limit)
		if len(s.Items) != c.items || s.Gold != 12 {
			t.Errorf("%s: sack of %d items and %d gold, want %d and 12", c.name, len(s.Items), s.Gold, c.items)
		}
		if lost := s.Items[len(s.Items)-1] != 0x101; lost != (c.items == c.entries) {
			t.Errorf("%s: last item %#x", c.name, s.Items[len(s.Items)-1])
		}
	}
}

// On a second-game session map the world pass culls sacks in list order while
// count > trunc(W/2) and at 1/21 spawns one random sack below that bound;
// campaign maps and the first game do neither (R2-ENGINE-4446).
func TestSecondGameSessionSackPassCullsAndSpawns(t *testing.T) {
	b := Bounds{Width: 32, Height: 32} // limit = 16
	makeWorld := func(second, session bool) *World {
		w, err := NewLootWorld(7, b, ModeCanonical, Terrain{}, nil, nil, Relations{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		setTestGame(w, second)
		w.SetBuildRules(BuildRules{SessionMap: session})
		w.SetDeathItemDraw(func(roll DeathItemRoll, _ func() int) []ItemInstance {
			return []ItemInstance{{Code: 0x0e01, Kind: 3, Price: roll.Min}}
		})
		return w
	}
	excess := make([]Sack, 19)
	for i := range excess {
		excess[i] = makeSack(int32(i+1), 5, uint32(i+1), nil)
	}
	w := makeWorld(true, true)
	if err := w.ReplaceGroundSacks(excess); err != nil {
		t.Fatal(err)
	}
	w.sessionSackPass()
	if got := w.Sacks(); len(got) != 16 || got[0].X != 4 {
		t.Fatalf("after cull: len=%d first=%+v, want len=16 first X=4", len(got), got[0])
	}
	// The map's own sacks go in the order of the map file (R2-ENGINE-5773).
	listed := makeWorld(true, true)
	if err := listed.ReplaceGroundSacks(excess[:17]); err != nil {
		t.Fatal(err)
	}
	listed.InsertSackRuntimeIDs(CellPoint{X: 9, Y: 5}, CellPoint{X: 2, Y: 5})
	if listed.sessionSackPass(); len(listed.sacks) != 16 || listed.sackAt(9, 5) || !listed.sackAt(1, 5) || !listed.sackAt(2, 5) {
		t.Fatalf("the pass left %+v, want all but the first sack of the map file", listed.Sacks())
	}
	// The Russian server's limit is an eighth of that outside cooperative play
	// (R2-ENGINE-4447).
	for mode, want := range map[GameType]int{GameCooperative: 16, GameDeathmatch: 2, GameTeamplay: 2, GameArena: 2} {
		eighth := makeWorld(true, true)
		eighth.SetBuildRules(BuildRules{SessionMap: true, GameType: mode, SessionSackEighth: true})
		if err := eighth.ReplaceGroundSacks(excess); err != nil {
			t.Fatal(err)
		}
		if eighth.sessionSackPass(); len(eighth.Sacks()) != want {
			t.Fatalf("game type %d culled to %d, want %d", mode, len(eighth.Sacks()), want)
		}
	}
	// Spawn on an empty session map within 400 passes (chance 1/21 per pass).
	wSpawn := makeWorld(true, true)
	for i := 0; i < 400 && len(wSpawn.Sacks()) == 0; i++ {
		wSpawn.sessionSackPass()
	}
	got := wSpawn.Sacks()
	if len(got) == 0 {
		t.Fatal("session sack pass spawned no random sack in 400 passes")
	}
	if s := got[0]; s.X < 10 || s.X > 22 || s.Y < 10 || s.Y > 22 || len(s.Items) == 0 && (s.Gold < 100 || s.Gold > 500) || len(s.Items) != 0 && s.Gold != 0 {
		t.Fatalf("spawned sack out of claimed bounds: %+v", s)
	}
	// Outside cooperative play the Russian server draws one SuperScroll sack
	// with no gold below an eighth of the limit; a cell that takes no sack ends
	// the pass with no second cell (R2-ENGINE-5621).
	for _, mode := range []GameType{GameDeathmatch, GameTeamplay, GameArena} {
		scroll := makeWorld(true, true)
		scroll.SetBuildRules(BuildRules{SessionMap: true, GameType: mode, SessionSackEighth: true})
		scroll.innMap.Rewards.Named = func(name string) (ItemInstance, bool) {
			return ItemInstance{Code: 0x0e30, Kind: 4, Price: int32(len(name))}, true
		}
		blocked, open := &scriptedDraws{answers: map[int32][]int32{12: {3, 5}, 4: {2}}}, &scriptedDraws{answers: map[int32][]int32{12: {3, 5}, 4: {2}}}
		scroll.grid = make([]byte, 32*32)
		scroll.grid[15*32+13] = blockGround
		scroll.rng.scripted = blocked
		if scroll.sessionSackPass(); len(scroll.Sacks()) != 0 || !slices.Equal(blocked.widths, []int32{20, 12, 12, 4}) {
			t.Fatalf("game type %d: a blocked cell gave %+v on draws %v", mode, scroll.Sacks(), blocked.widths)
		}
		scroll.grid[15*32+13], scroll.rng.scripted = 0, open
		scroll.sessionSackPass()
		s := scroll.Sacks()
		if len(s) != 1 || s[0].X != 13 || s[0].Y != 15 || s[0].Gold != 0 || !slices.Equal(s[0].Items, []uint16{0x0e30}) || s[0].ItemInstances[0].Price != int32(len(sessionSackScrolls[2])) {
			t.Fatalf("game type %d put out %+v", mode, s)
		}
		scroll.rng.scripted = &scriptedDraws{}
		scroll.pourSack(1, 1, 1, nil)
		if scroll.sessionSackPass(); len(scroll.Sacks()) != 2 {
			t.Fatalf("game type %d: %d sacks at the limit, want 2", mode, len(scroll.Sacks()))
		}
	}
	// A campaign map and the first game remove none.
	for _, tc := range []struct{ second, session bool }{{true, false}, {false, true}} {
		inert := makeWorld(tc.second, tc.session)
		if err := inert.ReplaceGroundSacks(excess); err != nil {
			t.Fatal(err)
		}
		inert.sessionSackPass()
		if len(inert.Sacks()) != len(excess) {
			t.Fatalf("second=%v session=%v culled to %d, want %d", tc.second, tc.session, len(inert.Sacks()), len(excess))
		}
	}
	// A sack with a saved object row leaves with its items' rows.
	bound := itemOperationsWorld(t)
	setTestGame(bound, true)
	bound.SetBuildRules(BuildRules{SessionMap: true})
	for x := int32(11); x < 27; x++ {
		bound.sacks = append(bound.sacks, makeSack(x, 20, 1, nil))
	}
	culled := bound.sacks[0].ObjectID
	bound.sessionSackPass()
	if err := bound.validateSavedObjects(); err != nil || len(bound.sacks) != 16 || bound.sackAt(10, 20) || !bound.savedObjects.item(10).Retired || !bound.savedObjects.sack(culled).Retired {
		t.Fatalf("cull over a saved sack with items: %d sacks, %v", len(bound.sacks), err)
	}
}

// TestFirstGameSessionMapLaysRandomSacks: a network map of the first game
// starts with half of one sack per 400 cells, at least ten draws, and is topped
// up to that count; nothing is taken away, and a campaign map gets none
// (ITEM-423).
func TestFirstGameSessionMapLaysRandomSacks(t *testing.T) {
	makeWorld := func(side int32, session bool) *World {
		w, err := NewLootWorld(7, Bounds{Width: side, Height: side}, ModeCanonical, Terrain{}, nil, nil, Relations{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		setTestGame(w, false)
		w.SetBuildRules(BuildRules{SessionMap: session})
		w.SetDeathItemDraw(func(roll DeathItemRoll, _ func() int) []ItemInstance {
			if !roll.Sack {
				t.Fatalf("a random sack asks for %+v", roll)
			}
			return []ItemInstance{{Code: 0x0e01, Kind: 3, Price: roll.Min}}
		})
		return w
	}
	campaign := makeWorld(256, false)
	campaign.LaySessionSacks()
	campaign.sessionSackPass()
	if n := len(campaign.Sacks()); n != 0 {
		t.Fatalf("a campaign map got %d random sacks", n)
	}
	// Two draws on one cell are one sack, so a few less than the 81 may lie.
	w := makeWorld(256, true)
	w.LaySessionSacks()
	n := len(w.Sacks())
	if n > 81 || n < 75 {
		t.Fatalf("a map of 256 by 256 starts with %d sacks, want about 81", n)
	}
	for _, s := range w.Sacks() {
		if s.X < 10 || s.X > 246 || s.Y < 10 || s.Y > 246 || len(s.Items) == 0 && s.Gold < 100 {
			t.Fatalf("a random sack out of bounds: %+v", s)
		}
	}
	for range 4000 {
		w.sessionSackPass()
	}
	if n := len(w.Sacks()); n != 163 {
		t.Fatalf("%d sacks after the top-up, want 163", n)
	}
	for x := int32(0); x < 9; x++ {
		w.pourSack(x, 1, 1, nil)
	}
	if w.sessionSackPass(); len(w.Sacks()) != 172 {
		t.Fatalf("the pass left %d of 172 sacks", len(w.Sacks()))
	}
	small := makeWorld(40, true)
	small.LaySessionSacks()
	if n := len(small.Sacks()); n == 0 || n > 10 {
		t.Fatalf("a map of 40 by 40 starts with %d sacks, want ten draws", n)
	}
}
