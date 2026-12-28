package sim

import (
	"fmt"
	"slices"
	"testing"
)

func collectWorld(t *testing.T, sacks []Sack) *World {
	t.Helper()
	w := secondWorld(t, 1, Bounds{Width: 24, Height: 24}, nil,
		Entity{ID: 7, X: 10, Y: 10, TypeID: HumanTypeID, Humanoid: true, Owner: SelfSlot, HP: 100, MaxHP: 100, ScanRange: 3})
	if err := w.ReplaceGroundSacks(sacks); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestCollectChoosesTheClaimsLastCellOfTheFirstSuccessfulStep(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sacks []Sack
		want  CellPoint
	}{
		{"centre first", []Sack{{X: 10, Y: 10, Gold: 1}, {X: 9, Y: 11, Gold: 2}}, CellPoint{10, 10}},
		{"corner step last", []Sack{{X: 9, Y: 11, Gold: 1}, {X: 9, Y: 9, Gold: 2}}, CellPoint{9, 9}},
		{"four sides last", []Sack{{X: 10, Y: 11, Gold: 1}, {X: 10, Y: 9, Gold: 2}, {X: 11, Y: 10, Gold: 3}, {X: 9, Y: 10, Gold: 4}}, CellPoint{9, 10}},
		{"first step before later step", []Sack{{X: 9, Y: 11, Gold: 1}, {X: 9, Y: 10, Gold: 2}}, CellPoint{9, 11}},
		{"inclusive radius", []Sack{{X: 7, Y: 13, Gold: 1}}, CellPoint{7, 13}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := collectWorld(t, tc.sacks)
			before := w.Hash()
			order, ok := w.OrderSackCollect(7)
			if !ok || order.Kind != KindPickUp || order.X != tc.want.X || order.Y != tc.want.Y {
				t.Fatalf("collect %+v/%v, want pickup %+v", order, ok, tc.want)
			}
			if w.Hash() != before {
				t.Fatal("planning changed the World before command admission")
			}
		})
	}
}

func TestCollectChoosesTheCheapestReachableCellInSight(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sacks []Sack
		want  CellPoint
	}{
		{"centre first", []Sack{{X: 10, Y: 10, Gold: 1}, {X: 9, Y: 11, Gold: 2}}, CellPoint{10, 10}},
		{"equal diagonal costs", []Sack{{X: 9, Y: 11, Gold: 1}, {X: 9, Y: 9, Gold: 2}}, CellPoint{9, 9}},
		{"equal costs use map order", []Sack{{X: 10, Y: 11, Gold: 1}, {X: 10, Y: 9, Gold: 2}, {X: 11, Y: 10, Gold: 3}, {X: 9, Y: 10, Gold: 4}}, CellPoint{10, 9}},
		{"straight before diagonal", []Sack{{X: 9, Y: 11, Gold: 1}, {X: 9, Y: 10, Gold: 2}}, CellPoint{9, 10}},
		{"inclusive radius", []Sack{{X: 7, Y: 13, Gold: 1}}, CellPoint{7, 13}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := settleWorld(t, tc.sacks, 10, 10, 19, 19)
			before := w.Hash()
			orders := w.CollectOrders([]EntityID{7, 8}, nil, false)
			if len(orders) != 1 {
				t.Fatalf("want one reachable sack, got %v", orders)
			}
			order, ok := orders[0], orders[0].Entity == 7
			if !ok || order.Kind != KindPickUp || order.X != tc.want.X || order.Y != tc.want.Y {
				t.Fatalf("collect %+v/%v, want pickup %+v", order, ok, tc.want)
			}
			if w.Hash() != before {
				t.Fatal("planning changed the World before command admission")
			}
		})
	}
}

func TestCollectRefusesAMemberWhoseSearchFindsNoSack(t *testing.T) {
	w := collectWorld(t, []Sack{{X: 14, Y: 10, Gold: 17}})
	before := w.Hash()
	if order, ok := w.OrderSackCollect(7); ok {
		t.Fatalf("outside radius answered %+v", order)
	}
	if w.Hash() != before {
		t.Fatal("an empty search changed the World")
	}
	w.entities[0].ScanRange = 0
	if err := w.ReplaceGroundSacks([]Sack{{X: 11, Y: 10, Gold: 1}}); err != nil {
		t.Fatal(err)
	}
	if c, ok := w.OrderSackCollect(7); ok {
		t.Fatalf("zero radius sought %+v", c)
	}
}

func TestCollectExcludesNonHeroForeignDeadAndOffMapMembers(t *testing.T) {
	for _, which := range []string{"non-hero", "foreign", "dead", "off-map", "missing"} {
		t.Run(which, func(t *testing.T) {
			w := collectWorld(t, []Sack{{X: 10, Y: 10, Gold: 17}})
			id := EntityID(7)
			switch which {
			case "non-hero":
				w.entities[0].TypeID = 1
			case "foreign":
				w.entities[0].Owner = 2
			case "dead":
				w.entities[0].HP = 0
			case "off-map":
				w.entities[0].OffMap = true
			case "missing":
				id = 99
			}
			if c, ok := w.OrderSackCollect(id); ok {
				t.Fatalf("excluded %s received %+v", which, c)
			}
		})
	}
}

func collectDrive(w *World, first Command, n int, docs SackDocuments, at func(k int, cmds []Command) []Command) []CellPoint {
	var taken []CellPoint
	cmds := []Command{first}
	w.SetSackDocuments(docs)
	for k := 0; k < n; k++ {
		if at != nil {
			cmds = at(k, cmds)
		}
		taken = append(taken, stepOnce(w, cmds)...)
		cmds = nil
	}
	return taken
}

func TestCollectRepeatsTheSearchFromEachTakenSackUntilItFails(t *testing.T) {
	// Range 3: each sack is three cells past the last take, the fourth four.
	w := collectWorld(t, []Sack{{X: 12, Y: 10, Gold: 1}, {X: 15, Y: 10, Gold: 2}, {X: 18, Y: 10, Gold: 4}, {X: 22, Y: 10, Gold: 8}})
	order, ok := w.OrderSackCollect(7)
	if !ok || order.Kind != KindPickUp || order.X != 12 {
		t.Fatalf("first search %+v/%v", order, ok)
	}
	taken := collectDrive(w, order, 240, SackDocuments{}, nil)
	want := []CellPoint{{12, 10}, {15, 10}, {18, 10}}
	if !slices.Equal(taken, want) {
		t.Fatalf("collect took %v, want %v", taken, want)
	}
	e, _ := w.Entity(7)
	sacks := w.Sacks()
	if len(sacks) != 1 || sacks[0].X != 22 || w.Purse(SelfSlot) != 7 || e.X != 18 || e.HasTarget || e.PendingOrder.Kind != PendingNone || e.ActorState != actorStateAcquire {
		t.Fatalf("after the failed search: %+v sacks %v purse %d, want Stand Ground at (18,10)", e, sacks, w.Purse(SelfSlot))
	}
}

func TestCollectEndsOnARefusedTakeAndSearchesAgainPastAVanishedSack(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		w := collectWorld(t, []Sack{{X: 12, Y: 10, Items: []uint16{5}}, {X: 14, Y: 10, Gold: 2}})
		order, _ := w.OrderSackCollect(7)
		var refusals int
		collectDrive(w, order, 240, SackDocuments{Code: 5}, func(k int, cmds []Command) []Command {
			if e, _ := w.Entity(7); e.X == 12 && e.PendingOrder.Kind == PendingNone && len(w.Sacks()) == 2 {
				refusals++
			}
			return cmds
		})
		e, _ := w.Entity(7)
		if len(w.Sacks()) != 2 || e.X != 12 || e.HasTarget || e.PendingOrder.Kind != PendingNone || refusals == 0 {
			t.Fatalf("refused take: %+v sacks %v", e, w.Sacks())
		}
	})
	t.Run("vanished", func(t *testing.T) {
		w := collectWorld(t, []Sack{{X: 12, Y: 10, Gold: 1}, {X: 14, Y: 10, Gold: 2}})
		order, _ := w.OrderSackCollect(7)
		taken := collectDrive(w, order, 240, SackDocuments{}, func(k int, cmds []Command) []Command {
			if e, _ := w.Entity(7); k > 0 && e.X == 11 && w.sackAt(12, 10) {
				if err := w.ReplaceGroundSacks([]Sack{{X: 14, Y: 10, Gold: 2}}); err != nil {
					t.Fatal(err)
				}
			}
			return cmds
		})
		e, _ := w.Entity(7)
		if !slices.Equal(taken, []CellPoint{{14, 10}}) || len(w.Sacks()) != 0 || w.Purse(SelfSlot) != 2 || e.X != 14 {
			t.Fatalf("vanished sack: took %v, %+v sacks %v", taken, e, w.Sacks())
		}
	})
}

func TestCollectStopsAtAnyNewOrder(t *testing.T) {
	for _, action := range []string{"patrol", "guard", "attack", "fall", "off map", "hand over", "click"} {
		t.Run(action, func(t *testing.T) {
			pair := settleWorld(t, []Sack{{X: 13, Y: 10, Gold: 1}, {X: 13, Y: 17, Gold: 2}, {X: 15, Y: 17, Gold: 4}}, 10, 10, 10, 17)
			Step(pair, pair.CollectOrders([]EntityID{7, 8}, nil, false))
			if !pair.entities[0].PendingOrder.Collect || !pair.entities[1].PendingOrder.Collect {
				t.Fatal("both actors must have a pickup")
			}
			var q []Command
			switch action {
			case "patrol":
				q = []Command{GroupPatrolTo(7, CellPoint{10, 12}, 1)}
			case "guard":
				q = []Command{GroupStance(7, OrderGuard, 1)}
			case "attack":
				pair.handOver(1, 2)
				q = []Command{Attack(7, 8)}
			case "fall":
				q = []Command{Kill(7)}
			case "off map":
				pair.entities[0].OffMap = true
			case "hand over":
				pair.handOver(0, 2)
			case "click":
				q = []Command{MapPickUp(7, CellPoint{13, 10}, 0)}
			}
			Step(pair, q)
			if p := pair.entities[0].PendingOrder; p.Collect || p.Kind == PendingCollect {
				t.Fatalf("pickup survived %s: %+v", action, p)
			}
			if action == "attack" {
				return
			}
			for range 240 {
				Step(pair, nil)
			}
			want := uint32(6)
			if action == "click" {
				want++
			}
			if pair.Purse(SelfSlot) != want {
				t.Fatalf("purse %d want %d, sacks %v", pair.Purse(SelfSlot), want, pair.Sacks())
			}
		})
	}
	t.Run("stone", func(t *testing.T) {
		w := curseWorld(t, 0x18, 0)
		e := &w.entities[1]
		e.TypeID, e.ScanRange = HumanTypeID, 3
		if err := w.ReplaceGroundSacks([]Sack{{X: e.X, Y: e.Y, Gold: 3}}); err != nil {
			t.Fatal(err)
		}
		if !w.ordinaryEffectPayload(0, 1, w.spells[0], 50) {
			t.Fatal("no curse")
		}
		w.attached[0].Remaining = 20
		Step(w, w.CollectOrders([]EntityID{2}, nil, false))
		for range 10 {
			Step(w, nil)
		}
		if !w.entities[1].PendingOrder.Collect || w.SackCount() != 1 {
			t.Fatal("stone lost or executed pickup")
		}
		for range 80 {
			Step(w, nil)
		}
		if w.Purse(SelfSlot) != 3 {
			t.Fatal("pickup did not resume")
		}
	})
	w := collectWorld(t, []Sack{{X: 12, Y: 10, Gold: 1}, {X: 15, Y: 10, Gold: 2}})
	order, _ := w.OrderSackCollect(7)
	stopped := false
	taken := collectDrive(w, order, 240, SackDocuments{}, func(k int, cmds []Command) []Command {
		if e, _ := w.Entity(7); !stopped && e.PendingOrder.Collect && e.PendingOrder.X == 15 {
			stopped = true
			return []Command{MoveTo(7, CellPoint{X: 12, Y: 12})}
		}
		return cmds
	})
	e, _ := w.Entity(7)
	if !stopped || !slices.Equal(taken, []CellPoint{{12, 10}}) || len(w.Sacks()) != 1 || e.X != 12 || e.Y != 12 || e.PendingOrder.Kind != PendingNone {
		t.Fatalf("move mid-collect: stopped %v took %v, %+v sacks %v", stopped, taken, e, w.Sacks())
	}
}

func TestCollectMarkSurvivesTheByteForm(t *testing.T) {
	w := collectWorld(t, []Sack{{X: 13, Y: 10, Gold: 1}})
	plain := collectWorld(t, []Sack{{X: 13, Y: 10, Gold: 1}})
	order, _ := w.OrderSackCollect(7)
	Step(w, []Command{order})
	Step(plain, []Command{PickUp(7, CellPoint{X: 13, Y: 10})})
	if e, _ := w.Entity(7); !e.PendingOrder.Collect || w.Hash() == plain.Hash() {
		t.Fatalf("collect pickup %+v, hash equal to a plain pickup's: %v", e.PendingOrder, w.Hash() == plain.Hash())
	}
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if e, _ := back.Entity(7); !e.PendingOrder.Collect || back.Hash() != w.Hash() {
		t.Fatalf("byte form lost the collect mark: %+v", e.PendingOrder)
	}
}

// R2-ENGINE-1625: a ring cell needs the taker's footprint open to his domain;
// the centre takes the sack test alone. The first game collects by the same
// search (DIV-6571).
func TestCollectRingCellNeedsTheTakersFootprintOpen(t *testing.T) {
	closed := func(w *World, x, y int32) {
		at, ok := cellIndexIn(w.bounds, x, y)
		if !ok {
			t.Fatal("cell outside the fixture")
		}
		w.grid[at] |= blockGround
	}
	w := collectWorld(t, []Sack{{X: 11, Y: 10, Gold: 1}, {X: 12, Y: 10, Gold: 2}})
	closed(w, 11, 10)
	if order, ok := w.OrderSackCollect(7); !ok || order.X != 12 || order.Y != 10 {
		t.Fatalf("collect %+v/%v, want the open ring-2 cell (12,10)", order, ok)
	}
	w = collectWorld(t, []Sack{{X: 10, Y: 10, Gold: 1}})
	closed(w, 10, 10)
	if order, ok := w.OrderSackCollect(7); !ok || order.X != 10 || order.Y != 10 {
		t.Fatalf("collect %+v/%v, want the centre sack", order, ok)
	}
	// A ground unit on a ring cell refuses it (R2-ENGINE-3011).
	w = secondWorld(t, 1, Bounds{Width: 24, Height: 24}, nil,
		Entity{ID: 7, X: 10, Y: 10, TypeID: HumanTypeID, Humanoid: true, Owner: SelfSlot, HP: 100, MaxHP: 100, ScanRange: 3},
		Entity{ID: 8, X: 11, Y: 10, Owner: SelfSlot, HP: 100, MaxHP: 100})
	if err := w.ReplaceGroundSacks([]Sack{{X: 11, Y: 10, Gold: 1}, {X: 12, Y: 10, Gold: 2}}); err != nil {
		t.Fatal(err)
	}
	if order, ok := w.OrderSackCollect(7); !ok || order.X != 12 || order.Y != 10 {
		t.Fatalf("collect %+v/%v, want the unoccupied ring-2 cell (12,10)", order, ok)
	}
	first, err := NewSpelledWorld(1, Bounds{Width: 24, Height: 24}, ModeCanonical, nil,
		[]Entity{{ID: 7, X: 10, Y: 10, TypeID: HumanTypeID, Humanoid: true, Owner: SelfSlot, HP: 100, MaxHP: 100, ScanRange: 3}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.ReplaceGroundSacks([]Sack{{X: 11, Y: 10, Gold: 1}, {X: 12, Y: 10, Gold: 2}}); err != nil {
		t.Fatal(err)
	}
	if order, ok := first.OrderSackCollect(7); !ok || order.X != 11 || order.Y != 10 {
		t.Fatalf("first game collect %+v/%v, want the ring-1 sack (11,10)", order, ok)
	}
}

func TestCollectPassesAnOccupiedSackInBothGames(t *testing.T) {
	sacks := []Sack{{X: 11, Y: 10, Gold: 1}, {X: 12, Y: 10, Gold: 2}}
	w := settleWorld(t, sacks, 10, 10, 11, 10)
	first, err := NewSpelledWorld(1, w.bounds, ModeCanonical, nil, w.Entities(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.ReplaceGroundSacks(sacks); err != nil {
		t.Fatal(err)
	}
	mod, err := NewRules(RulesParams{SkillCap: 120, Abandon: 1})
	if err != nil {
		t.Fatal(err)
	}
	for i, game := range []*World{first, w} {
		c, ok := game.OrderSackCollect(7)
		if !ok || c.X != 12 || c.Y != 10 {
			t.Errorf("game %d sent a neighbour to the occupied sack: %+v", i+1, c)
		}
		ids := []EntityID{7, 8}
		plain := game.CollectOrders(ids, nil, false)
		game.SetRules(mod)
		if got := game.CollectOrders(ids, nil, false); len(got) != 2 || !slices.Equal(got, plain) {
			t.Fatalf("game %d orders with changed rules %v, default %v", i+1, got, plain)
		}
		Step(game, plain)
		for range 160 {
			Step(game, nil)
		}
		if game.Purse(SelfSlot) != 3 || game.SackCount() != 0 {
			t.Fatalf("game %d changed rules left %v", i+1, game.Sacks())
		}
	}
}

func TestCollectSimultaneousSearchesShareTheNextSacks(t *testing.T) {
	w := settleWorld(t, []Sack{
		{X: 10, Y: 10, Gold: 1}, {X: 13, Y: 10, Gold: 2},
		{X: 11, Y: 10, Gold: 4}, {X: 8, Y: 10, Gold: 8},
	}, 10, 10, 13, 10)
	cmds := []Command{CollectPickUp(7, CellPoint{10, 10}), CollectPickUp(8, CellPoint{13, 10})}
	orders := map[EntityID]CellPoint{}
	for k := 0; k < 150 && len(w.sacks) > 0; k++ {
		stepOnce(w, cmds)
		cmds = nil
		for _, e := range w.entities {
			if p := e.PendingOrder; p.Collect && p.Y == 10 && (p.X == 8 || p.X == 11) {
				orders[e.ID] = CellPoint{p.X, p.Y}
			}
		}
		if len(orders) == 2 && orders[7] == orders[8] {
			t.Fatalf("both heroes sent to %v", orders[7])
		}
	}
	if orders[7] != (CellPoint{8, 10}) || orders[8] != (CellPoint{11, 10}) || len(w.sacks) != 0 || w.Purse(SelfSlot) != 15 {
		t.Fatalf("orders %v, sacks %v, purse %d", orders, w.sacks, w.Purse(SelfSlot))
	}
}

func TestCollectAssignsByRouteAndReservesPendingPickups(t *testing.T) {
	w := settleWorld(t, []Sack{{X: 11, Y: 10, Gold: 1}, {X: 8, Y: 10, Gold: 2}}, 10, 10, 13, 10)
	before := w.Hash()
	want := []Command{CollectPickUp(7, CellPoint{8, 10}), CollectPickUp(8, CellPoint{11, 10})}
	for _, ids := range [][]EntityID{{7, 8}, {8, 7, 8, 999}} {
		if got := w.CollectOrders(ids, nil, false); !slices.Equal(got, want) || w.Hash() != before {
			t.Fatalf("members %v got %+v, want %+v without mutation", ids, got, want)
		}
	}
	if got := w.CollectOrders([]EntityID{7}, want[1:], false); !slices.Equal(got, want[:1]) {
		t.Fatalf("ignored queued reservation: %+v", got)
	}
	Step(w, want[1:])
	if got := w.CollectOrders([]EntityID{7}, nil, false); !slices.Equal(got, want[:1]) {
		t.Fatalf("ignored active reservation: %+v", got)
	}
}

func TestCollectSkipsDetoursAndSealedSacks(t *testing.T) {
	w := settleWorld(t, []Sack{{X: 12, Y: 10, Gold: 1}, {X: 7, Y: 10, Gold: 2}}, 10, 10, 19, 19)
	for y := int32(9); y <= 11; y++ {
		i, _ := w.cellIndex(11, y)
		w.grid[i] |= blockGround
	}
	if c := w.CollectOrders([]EntityID{7, 8}, nil, false); len(c) != 1 || c[0].X != 7 {
		t.Fatalf("preferred a detour to the straight path: %+v", c)
	}
	for y := int32(0); y < w.bounds.Height; y++ {
		i, _ := w.cellIndex(11, y)
		w.grid[i] |= blockGround
	}
	if c, ok := w.OrderSackCollect(7); !ok || c.X != 7 || c.Y != 10 {
		t.Fatalf("missed reachable alternative behind the hero: %+v", c)
	}
	if err := w.TakeSack(7, 7, 10); err != nil {
		t.Fatal(err)
	}
	if c, ok := w.OrderSackCollect(7); ok {
		t.Fatalf("unreachable sack: %+v", c)
	}
}

func TestCollectReleasesABagOccupiedDuringTheWalk(t *testing.T) {
	w := settleWorld(t, []Sack{{X: 12, Y: 10, Gold: 1}, {X: 9, Y: 10, Gold: 2}}, 10, 10, 13, 10)
	cmds := []Command{CollectPickUp(7, CellPoint{12, 10}), MoveTo(8, CellPoint{12, 10})}
	for k := 0; k < 150; k++ {
		stepOnce(w, cmds)
		cmds = nil
	}
	e, _ := w.Entity(7)
	if e.X != 9 || e.HasTarget || e.PendingOrder.Kind != PendingNone || w.Purse(SelfSlot) != 2 || !w.sackAt(12, 10) {
		t.Fatalf("blocked collector at %d with %+v, sacks %v", e.X, e.PendingOrder, w.sacks)
	}
}

func TestCollectKeepsTargetWhileAnotherHeroCrossesIt(t *testing.T) {
	w := settleWorld(t, []Sack{{X: 13, Y: 10, Gold: 1}}, 10, 10, 13, 9)
	cmds := []Command{CollectPickUp(7, CellPoint{13, 10}), MoveTo(8, CellPoint{13, 11})}
	crossed := false
	for k := 0; k < 100; k++ {
		stepOnce(w, cmds)
		cmds = nil
		e, _ := w.Entity(8)
		if e.X == 13 && e.Y == 10 {
			crossed = true
		}
	}
	a, _ := w.Entity(7)
	if !crossed || a.X != 13 || a.Y != 10 || w.Purse(SelfSlot) != 1 || len(w.sacks) != 0 {
		t.Fatalf("crossed %v, collector at (%d,%d), sacks %v", crossed, a.X, a.Y, w.sacks)
	}
}

func TestCollectMatchingAgainstExhaustiveAssignments(t *testing.T) {
	for mask := 0; mask < 512; mask++ {
		choices := make([][]collectChoice, 3)
		for i := range choices {
			for j := 0; j < 3; j++ {
				if mask&(1<<(3*i+j)) != 0 {
					choices[i] = append(choices[i], collectChoice{cell{int32(j), 0}, int64((mask + i*7 + j*3 + i*j) % 11)})
				}
			}
		}
		var search func(int, int, int, int64)
		var count int
		var cost int64
		search = func(i, used, n int, sum int64) {
			if i == len(choices) {
				if n > count || n == count && sum < cost {
					count, cost = n, sum
				}
				return
			}
			search(i+1, used, n, sum)
			for _, c := range choices[i] {
				bit := 1 << c.at.x
				if used&bit == 0 {
					search(i+1, used|bit, n+1, sum+c.cost)
				}
			}
		}
		search(0, 0, 0, 0)
		seen := map[cell]bool{}
		var got int64
		for i, c := range matchCollect(choices) {
			if c.cost >= 0 {
				if seen[c.at] || !slices.Contains(choices[i], c) {
					t.Fatalf("mask %d: duplicate or unavailable assignment %+v", mask, c)
				}
				seen[c.at] = true
				got += c.cost
			}
		}
		if len(seen) != count || got != cost {
			t.Fatalf("mask %d: assigned %d with cost %d, want %d with cost %d", mask, len(seen), got, count, cost)
		}
	}
}

func collectParty() ([]Entity, []EntityID) {
	var party []Entity
	var ids []EntityID
	for x := int32(10); x < 26; x += 2 {
		id := EntityID(x)
		ids = append(ids, id)
		party = append(party, Entity{ID: id, X: x, Y: 10, TypeID: HumanTypeID, Humanoid: true, Owner: SelfSlot, HP: 100, MaxHP: 100, ScanRange: 7})
	}
	return party, ids
}

func TestCollectPartyDrainsDenseField(t *testing.T) {
	t.Run("crowded approaches", func(t *testing.T) {
		for _, scene := range []struct {
			seed   uint32
			second bool
		}{{3422897431, true}, {113838127, false}, {739909399, true}} {
			b := Bounds{Width: 80, Height: 80}
			var heroes []Entity
			var ids []EntityID
			used := make(map[cell]bool)
			for i := range 24 {
				id := EntityID(i + 1)
				ids = append(ids, id)
				e := Entity{ID: id, X: 36 + int32(i%6), Y: 36 + int32(i/6)*2, Owner: SelfSlot, TypeID: HumanTypeID, HP: 100, MaxHP: 100, ScanRange: 16}
				heroes = append(heroes, e)
				used[cellOf(&e)] = true
			}
			var sacks []Sack
			for k := range 60 {
				at := cell{42 + int32(k%8), 34 + int32(k/8)}
				used[at] = true
				sacks = append(sacks, Sack{X: at.x, Y: at.y, Gold: 1})
			}
			var w *World
			if scene.second {
				w = secondWorld(t, 1, b, nil, heroes...)
			} else {
				var err error
				w, err = NewSpelledWorld(1, b, ModeCanonical, nil, heroes, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
			}
			rnd := scene.seed
			next := func() int32 {
				rnd = rnd*1664525 + 1013904223
				return int32(rnd>>8) % 24
			}
			for range 120 {
				at := cell{28 + next(), 30 + next()}
				if !used[at] {
					k, _ := w.cellIndex(at.x, at.y)
					w.grid[k] |= blockGround
				}
			}
			if err := w.ReplaceGroundSacks(sacks); err != nil {
				t.Fatal(err)
			}
			q := w.CollectOrders(ids, nil, false)
			checkedWait := false
			for tick := range 8000 {
				var obs castObs
				stepWorld(w, q, nil, &obs, nil)
				q = nil
				if obs.collect.visited > collectCellLimit {
					t.Fatalf("seed %d tick %d visited %d", scene.seed, tick, obs.collect.visited)
				}
				active := false
				for i := range w.entities {
					e := &w.entities[i]
					p := e.PendingOrder
					if !checkedWait && p.Kind == PendingCollect && e.Stall != 0 {
						saved := w.Actions().Actors[i]
						if saved.Entity != e.ID || !saved.HasTarget || saved.Stall != e.Stall || saved.PendingOrder != p {
							t.Fatalf("seed %d lost the blocked walk of %d", scene.seed, e.ID)
						}
						checkedWait = true
					}
					if p.Collect || p.Kind == PendingCollect {
						active = true
					}
				}
				if !active {
					break
				}
				if tick == 7999 {
					t.Fatalf("seed %d still collecting", scene.seed)
				}
			}
			if w.SackCount() != 0 || w.Purse(SelfSlot) != 60 {
				t.Errorf("seed %d left %v, purse %d", scene.seed, w.Sacks(), w.Purse(SelfSlot))
			}
		}
	})
	t.Run("saturated pack", func(t *testing.T) {
		w := mustWeighedWorld(t, []Entity{{ID: 7, Owner: SelfSlot, TypeID: HumanTypeID, HP: 100, MaxHP: 100, X: 1, Y: 1, Capacity: 10}},
			[]Stock{{ID: 7, Items: []uint16{0x2001}}}, []ItemWeight{{Code: 0x2001, Weight: 64000}})
		if err := w.ReplaceGroundSacks([]Sack{{X: 1, Y: 1, Items: []uint16{0x2001}, Gold: 5}}); err != nil {
			t.Fatal(err)
		}
		Step(w, w.CollectOrders([]EntityID{7}, nil, false))
		for range 40 {
			Step(w, nil)
		}
		if got, _ := w.Carried(7); len(got) != 2 || w.Purse(SelfSlot) != 5 || loadOfEntity(t, w, 7) != 32000 {
			t.Fatalf("pack %v purse %d load %d", got, w.Purse(SelfSlot), loadOfEntity(t, w, 7))
		}
	})
	party, ids := collectParty()
	var sacks []Sack
	for y := int32(11); y < 27; y++ {
		for x := int32(10); x < 26; x++ {
			sacks = append(sacks, Sack{X: x, Y: y, Gold: 1})
		}
	}
	first, err := NewSpelledWorld(1, Bounds{Width: 40, Height: 40}, ModeCanonical, nil, party, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	second := secondWorld(t, 1, first.bounds, nil, party...)
	for game, w := range []*World{first, second} {
		if err := w.ReplaceGroundSacks(sacks); err != nil {
			t.Fatal(err)
		}
		cmds := w.CollectOrders(ids, nil, false)
		workers := map[EntityID]int{}
		for k := 0; k < 3000 && len(w.sacks) != 0; k++ {
			for _, s := range StepReported(w, cmds).SackPickups {
				if s.Outcome == SackPickupTaken {
					workers[s.Taker]++
				}
			}
			targets := map[cell]bool{}
			for i := range w.entities {
				if p := w.entities[i].PendingOrder; p.Collect {
					at := cell{p.X, p.Y}
					if targets[at] {
						t.Fatalf("game %d tick %d: duplicate destination %v", game+1, k, at)
					}
					targets[at] = true
				}
			}
			cmds = nil
		}
		t.Logf("game %d: %d ticks, takes by hero %v", game+1, w.Tick(), workers)
		if len(workers) != len(ids) || len(w.sacks) != 0 || w.Purse(SelfSlot) != uint32(len(sacks)) {
			t.Errorf("game %d: %d workers, %d sacks left, purse %d", game+1, len(workers), len(w.sacks), w.Purse(SelfSlot))
		}
	}
}

func TestCollectBoundsEachSearch(t *testing.T) {
	for _, tc := range []struct {
		count  int
		sight  uint8
		sealed bool
	}{
		{1, 16, false}, {1, 255, false}, {1, 255, true}, {24, 16, false}, {24, 16, true},
	} {
		var heroes []Entity
		var ids []EntityID
		for i := range tc.count {
			id := EntityID(i + 1)
			ids = append(ids, id)
			e := Entity{ID: id, X: 120 + int32(i%6), Y: 116 + 3*int32(i/6), Owner: uint32(1 + i/12), TypeID: HumanTypeID, HP: 100, MaxHP: 100, ScanRange: tc.sight}
			if i == 23 && !tc.sealed {
				e.X, e.Y = 128, 116
			}
			heroes = append(heroes, e)
		}
		b := Bounds{Width: 256, Height: 256}
		first, err := NewSpelledWorld(1, b, ModeCanonical, nil, heroes, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		for game, w := range []*World{first, secondWorld(t, 1, b, nil, heroes...)} {
			w.SeatHuman(1)
			w.SeatHuman(2)
			if tc.sealed || tc.count == 24 {
				for y := int32(0); y < b.Height; y++ {
					k, _ := w.cellIndex(126, y)
					w.grid[k] |= blockGround
				}
			}
			bag := Sack{X: 136, Y: 132, Gold: 1}
			if tc.sight == 255 {
				bag.X = 200
			}
			if err := w.ReplaceGroundSacks([]Sack{bag}); err != nil {
				t.Fatal(err)
			}
			var press collectSearch
			q := press.orders(w, ids, nil, false)
			if press.searches == 0 || press.visited > 6000 || press.wide != (tc.sight == 255) || !press.wide && press.visited <= 512 {
				t.Fatalf("game %d %+v press %+v", game, tc, press)
			}
			if tc.count == 24 {
				if press.searches != 1 || len(q) != 23 || q[len(q)-1].Entity != 24 || q[len(q)-1].Spell != pickupWaits {
					t.Fatalf("last hero did not wait: %+v", q)
				}
			} else if (len(q) == 1 && q[0].Kind == KindPickUp) == tc.sealed {
				t.Fatalf("single hero %+v orders %+v", tc, q)
			}
			searches := press.searches
			if tc.count == 24 && tc.sealed {
				q, searches = nil, 0
				for i, e := range heroes {
					w.awaitCollectPass(i, PendingOrder{X: e.X, Y: e.Y})
				}
			}
			for tick := 0; tick < 1500; tick++ {
				var obs castObs
				stepWorld(w, q, nil, &obs, nil)
				if obs.collect.visited > 6000 || tc.sealed && obs.collect.searches > 1 {
					t.Fatalf("game %d tick %d all owners %+v", game, tick, obs.collect)
				}
				searches += obs.collect.searches
				q = nil
				active := false
				for i := range w.entities {
					order := w.entities[i].PendingOrder
					if order.Kind == PendingCollect || order.Collect {
						active = true
					}
				}
				if !active {
					break
				}
				if tick == 1499 {
					t.Fatalf("game %d %+v collection never ended", game, tc)
				}
			}
			if tc.sealed && searches != tc.count {
				t.Fatalf("game %d exhausted %d windows in %d searches", game, tc.count, searches)
			}
			if (w.SackCount() == 1) != tc.sealed || !tc.sealed && w.Purse(heroes[len(heroes)-1].Owner) != 1 {
				t.Fatalf("game %d %+v sacks %d purses %d %d", game, tc, w.SackCount(), w.Purse(1), w.Purse(2))
			}
		}
	}
}

func BenchmarkCollectOrders(b *testing.B) {
	party, ids := collectParty()
	var local []Sack
	for _, e := range party {
		local = append(local, Sack{X: e.X, Y: e.Y + 2, Gold: 1})
	}
	w, err := NewSpelledWorld(1, Bounds{Width: 256, Height: 256}, ModeCanonical, nil, party, nil, nil)
	if err != nil {
		b.Fatal(err)
	}
	for _, distant := range []int{0, 1000, 50000} {
		b.Run(fmt.Sprint(distant), func(b *testing.B) {
			sacks := slices.Clone(local)
			for k := 0; k < distant; k++ {
				sacks = append(sacks, Sack{X: int32(k % 250), Y: 40 + int32(k/250), Gold: 1})
			}
			if err := w.ReplaceGroundSacks(sacks); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if got := w.CollectOrders(ids, nil, false); len(got) != len(ids) {
					b.Fatalf("assigned %d of %d", len(got), len(ids))
				}
			}
		})
	}
}

func TestCollectReplacesAnOlderMapPickup(t *testing.T) {
	w := settleWorld(t, []Sack{{X: 11, Y: 10, Gold: 1}}, 10, 10, 13, 10)
	at := CellPoint{11, 10}
	q := []Command{MapPickUp(8, at, 2)}
	want := []Command{CollectPickUp(7, at), GroupStance(8, OrderStandGround, 0)}
	for _, active := range []bool{false, true} {
		if active {
			Step(w, q)
			q = nil
		}
		if got := w.CollectOrders([]EntityID{7, 8}, q, false); !slices.Equal(got, want) {
			t.Fatalf("active %v: previous taker still walking, orders %+v", active, got)
		}
	}
}

func TestCollectChangesCourseWhenASackVanishes(t *testing.T) {
	for _, paired := range []bool{false, true} {
		other := Sack{X: 18, Y: 18, Gold: 4}
		w := settleWorld(t, []Sack{{X: 13, Y: 10, Gold: 1}, other}, 10, 10, 15, 18)
		ids := []EntityID{7}
		if paired {
			ids = append(ids, 8)
		}
		stepOnce(w, w.CollectOrders(ids, nil, false))
		if err := w.ReplaceGroundSacks([]Sack{{X: 9, Y: 10, Gold: 2}, other}); err != nil {
			t.Fatal(err)
		}
		for range 200 {
			stepOnce(w, nil)
		}
		e, _ := w.Entity(7)
		if paired {
			if w.Purse(SelfSlot) != 6 || e.X != 9 {
				t.Fatalf("pair left %v, hero at %d", w.Sacks(), e.X)
			}
		} else if w.Purse(SelfSlot) != 0 || e.X != 13 {
			t.Fatalf("single hero turned before searching the empty cell: %d, %v", e.X, w.Sacks())
		}
	}
}
