package sim

import (
	"bytes"
	"math"
	"math/rand"
	"testing"
)

// The bearing code's sixteen sectors, each edge included (MOVE-097).
func TestPickerBBearingCodeFollowsTheSixteenSectors(t *testing.T) {
	cases := []struct {
		dx, dy int64
		want   int32
	}{
		{1, -3, 0}, {1, -2, 1}, {1, -1, 1}, {2, -1, 2}, {3, -1, 3}, {1, 0, 3},
		{3, 1, 4}, {2, 1, 5}, {1, 1, 6}, {1, 2, 6}, {1, 3, 7},
		{0, 1, 8}, {-1, 3, 8}, {-1, 2, 9}, {-1, 1, 9}, {-2, 1, 10}, {-3, 1, 11},
		{-1, 0, 12}, {-3, -1, 12}, {-2, -1, 13}, {-1, -1, 14}, {-1, -2, 14}, {-1, -3, 15}, {0, -1, 15},
		{0, 0, 14},
	}
	for _, c := range cases {
		if got := bearingCode(c.dx, c.dy); got != c.want {
			t.Errorf("bearing of (%d,%d) is %d, want %d", c.dx, c.dy, got, c.want)
		}
	}
}

// The crossing equals the double-precision evaluation over a single-precision
// slope, the arithmetic the original runs (MOVE-098).
func TestPickerBCrossingIsTheDoublePrecisionLineOverASingleSlope(t *testing.T) {
	ref := func(alongT, acrossT, alongM, acrossM int64, line int32) int32 {
		q := float64(acrossT - acrossM)
		if q == 0 {
			q = 1
		}
		slope := float64(float32(float64(alongT-alongM) / q))
		c := math.Trunc(float64(alongT) - float64(acrossT)*slope)
		return int32(int64(math.Trunc(float64(int64(line)*256+0x80)*slope+c)) >> 8)
	}
	r := rand.New(rand.NewSource(1))
	for n := 0; n < 20000; n++ {
		at, ac := r.Int63n(255*256)+128, r.Int63n(255*256)+128
		am, cm := r.Int63n(255*256)+128, r.Int63n(255*256)+128
		line := int32(r.Intn(256))
		if got, want := pickerCrossing(at, ac, am, cm, line), ref(at, ac, am, cm, line); got != want {
			t.Fatalf("crossing (%d,%d,%d,%d,%d) = %d, want %d", at, ac, am, cm, line, got, want)
		}
	}
	for _, v := range [][2]int64{{1, 3}, {2, 3}, {-7, 9}, {1 << 20, 3}, {5, 1 << 20}, {16777217, 1}, {3, 16777217}} {
		m, s := singleQuotient(v[0], v[1])
		got := float64(m.Int64()) * math.Pow(2, -float64(s))
		if want := float64(float32(float64(v[0]) / float64(v[1]))); got != want {
			t.Errorf("%d/%d rounds to %v, want %v", v[0], v[1], got, want)
		}
	}
}

// pickerWorld is an open 200x200 world with a side-1 victim at (100,100) and
// a pursuer of the given footprint, with every label cleared.
func pickerWorld(t *testing.T, mx, my int32, side uint8) (*World, *routeScratch) {
	t.Helper()
	m := cbEnt(1, mx, my)
	m.TokenSize = side
	m.AttackTarget, m.HasAttackTarget = 2, true
	w, err := NewWorld(1, Bounds{Width: 200, Height: 200}, ModeCanonical, nil, []Entity{m, cbEnt(2, 100, 100)})
	if err != nil {
		t.Fatal(err)
	}
	s := newRouteScratch(w)
	s.reset()
	return w, s
}

func setLabel(w *World, s *routeScratch, x, y int32, l uint64) {
	i, _ := w.cellIndex(x, y)
	s.plane[i] = l + 1
	s.touched = append(s.touched, i)
}

// A wide mover near NNE enters ring 1 east of the box: its first walker probes
// cells off the ring and its second leaves ring cells unprobed (MOVE-098,
// MOVE-099).
func TestPickerBWideMoverEntryLeavesTheRing(t *testing.T) {
	w, s := pickerWorld(t, 109, 88, 2)
	setLabel(w, s, 108, 98, 5)
	if got, ok := w.pickerB(s, 0, cell{x: 109, y: 88}); !ok || got != (cell{x: 108, y: 98}) {
		t.Fatalf("picker B returned %v %v, want the off-ring cell (108,98)", got, ok)
	}
	w, s = pickerWorld(t, 109, 88, 2)
	setLabel(w, s, 101, 100, 5)
	if got, ok := w.pickerB(s, 0, cell{x: 109, y: 88}); ok {
		t.Fatalf("picker B returned %v; the ring-1 cell (101,100) is never probed", got)
	}
}

// Ties go to the entry, then to the first walker; the first ring with a label
// ends the scan, and nothing labelled returns nothing (MOVE-099).
func TestPickerBKeepsTheFirstStrictlyLowestLabel(t *testing.T) {
	w, s := pickerWorld(t, 100, 90, 1)
	for x := int32(99); x <= 101; x++ {
		for y := int32(99); y <= 101; y++ {
			if x != 100 || y != 100 {
				setLabel(w, s, x, y, 7)
			}
		}
	}
	if got, _ := w.pickerB(s, 0, cell{x: 100, y: 90}); got != (cell{x: 100, y: 99}) {
		t.Errorf("equal labels on the ring return %v, want the entry (100,99)", got)
	}
	w, s = pickerWorld(t, 100, 90, 1)
	setLabel(w, s, 101, 99, 7)
	setLabel(w, s, 99, 99, 7)
	if got, _ := w.pickerB(s, 0, cell{x: 100, y: 90}); got != (cell{x: 101, y: 99}) {
		t.Errorf("equal labels beside the entry return %v, want the first walker's (101,99)", got)
	}
	w, s = pickerWorld(t, 100, 90, 1)
	setLabel(w, s, 99, 101, 9)
	setLabel(w, s, 100, 98, 1)
	if got, _ := w.pickerB(s, 0, cell{x: 100, y: 90}); got != (cell{x: 99, y: 101}) {
		t.Errorf("a ring-1 label 9 against a ring-2 label 1 returns %v, want the ring-1 cell", got)
	}
	w, s = pickerWorld(t, 100, 90, 1)
	if got, ok := w.pickerB(s, 0, cell{x: 100, y: 90}); ok {
		t.Errorf("no label returned %v", got)
	}
}

// A victim walking east from (100,100) is read at its sub-cell position: a
// quarter cell along, the line from a pursuer at (105,89) crosses the north
// row of ring 1 in column 101, where at rest it crosses in column 100
// (MOVE-230, MOVE-098).
func TestPickerBReadsAMovingVictimAtItsSubCellPosition(t *testing.T) {
	for _, c := range []struct {
		name    string
		walking bool
		want    cell
	}{
		{"resting", false, cell{x: 100, y: 99}},
		{"walking", true, cell{x: 101, y: 99}},
	} {
		w, s := pickerWorld(t, 105, 89, 1)
		if c.walking {
			v := &w.entities[1]
			v.retainStride(cell{100, 100}, cell{101, 100}, 32)
			v.Transit, v.TransitTotal = 6, 8
			if x, y := w.moverFinePoint(*v); x != 100*256+0xc0 || y != 100*256+0x80 || v.X != 100 {
				t.Fatalf("the fixture's victim stands at fine (%#x,%#x) in cell %d", x, y, v.X)
			}
		}
		for x := int32(99); x <= 101; x++ {
			for y := int32(99); y <= 101; y++ {
				if x != 100 || y != 100 {
					setLabel(w, s, x, y, 7)
				}
			}
		}
		if got, ok := w.pickerB(s, 0, cell{x: 105, y: 89}); !ok || got != c.want {
			t.Errorf("%s victim: picker B entered at %v %v, want %v", c.name, got, ok, c.want)
		}
	}
}

// pursuitLine is an open strip with a reach-1 pursuer at (0,10) and a
// stationary victim d cells east of it, both moving a cell a tick.
func pursuitLine(t *testing.T, d int32) *World {
	t.Helper()
	w, err := NewWorld(1, Bounds{Width: 40, Height: 21}, ModeCanonical, nil, []Entity{puFighter(1, 0, 10), cbEnt(2, d, 10)})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// A fresh pursuit searches in full; passes above a third of the count plus one
// search in full again while the last count is above five, then rebuild the
// route end as one node (AI-413, AI-414, AI-415).
func TestAPursuitSearchesInFullThenRebuildsTheRouteEnd(t *testing.T) {
	w := pursuitLine(t, 8)
	var counts []uint16
	var xs []int32
	cmds := []Command{cbOrder(1, 2)}
	last := PursuitSearch{}
	for k := 0; k < 12; k++ {
		stepRead(w, cmds)
		cmds = nil
		a := cbAt(t, w, 1)
		p := a.Pursuit
		if p.Held && (!last.Held || p.Passes < last.Passes) {
			counts = append(counts, p.Count)
			xs = append(xs, a.X)
		}
		last = p
	}
	if len(counts) != 3 || counts[0] != 8 || counts[1] != 5 || counts[2] != 1 {
		t.Fatalf("searches left counts %v at x %v, want 8, then 5 after three steps, then the rebuild's 1", counts, xs)
	}
	if xs[1] != 4 {
		t.Errorf("the second full search ran at x %d, want the fourth pass (x 4 after its step)", xs[1])
	}
	if r := w.Route(1); len(r) > 1 || len(r) == 1 && r[0] != [2]int32{8, 10} {
		t.Errorf("the rebuilt route is %v, want the route end (8,10) alone", r)
	}
	// The rebuild stores the victim's present cell as the aim, as a full
	// search does (AI-1250, AI-1251): a victim that moved before the rebuild
	// is the aim, and the route end stays where the last full search left it.
	w = pursuitLine(t, 8)
	cmds = []Command{cbOrder(1, 2)}
	moved := false
	for k := 0; k < 12; k++ {
		stepRead(w, cmds)
		cmds = nil
		p := cbAt(t, w, 1).Pursuit
		if !moved && p.Held && p.Count == 5 {
			if !w.takeOffMap(1) || !w.placeAt(1, 8, 12) {
				t.Fatal("fixture: the victim cannot move to (8,12)")
			}
			moved = true
			continue
		}
		if moved && p.Count == 1 {
			if p.AimX != 8 || p.AimY != 12 || p.EndX != 8 || p.EndY != 10 {
				t.Fatalf("after the rebuild the aim is (%d,%d) and the route end (%d,%d), want the victim's (8,12) and the old end (8,10)", p.AimX, p.AimY, p.EndX, p.EndY)
			}
			return
		}
	}
	t.Fatalf("the pursuit did not rebuild after the victim moved (moved %v)", moved)
}

// A victim behind a band of four impassable rings: from Chebyshev 7 the first
// full search finds no ring within (7>>2)+3 and cancels at once; from 12 the
// pursuer walks to ring 5, its route end, and cancels there (AI-418).
func TestABandAroundTheVictimCancelsWhereTheFullSearchFindsNoRing(t *testing.T) {
	for _, c := range []struct {
		from, wantX int32
	}{{7, 93}, {12, 95}} {
		grid := make([]byte, 200*200)
		for y := int32(96); y <= 104; y++ {
			for x := int32(96); x <= 104; x++ {
				if x != 100 || y != 100 {
					grid[int(y)*200+int(x)] = blockGround
				}
			}
		}
		a := puFighter(1, 100-c.from, 100)
		a.Reach = 3
		w, err := NewWorld(1, Bounds{Width: 200, Height: 200}, ModeCanonical, grid, []Entity{a, cbEnt(2, 100, 100)})
		if err != nil {
			t.Fatal(err)
		}
		cmds := []Command{cbOrder(1, 2)}
		for k := 0; k < 40 && !cbAt(t, w, 1).PursuitIdle; k++ {
			Step(w, cmds)
			cmds = nil
		}
		if e := cbAt(t, w, 1); !e.PursuitIdle || e.X != c.wantX || e.Y != 100 {
			t.Errorf("from %d: idle %v at (%d,%d), want idle at (%d,100)", c.from, e.PursuitIdle, e.X, e.Y, c.wantX)
		}
	}
}

// ringWorld puts a victim at (10,10), bodies on the given ring-1 cells and a
// reach-1 pursuer at (12,10).
func ringWorld(t *testing.T, bodies []cell) *World {
	t.Helper()
	ents := []Entity{puFighter(1, 12, 10), cbEnt(2, 10, 10)}
	for i, c := range bodies {
		ents = append(ents, cbEnt(EntityID(10+i), c.x, c.y))
	}
	w, err := NewWorld(1, Bounds{Width: 24, Height: 24}, ModeCanonical, nil, ents)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func ringOne(skip cell) []cell {
	var out []cell
	for x := int32(9); x <= 11; x++ {
		for y := int32(9); y <= 11; y++ {
			if (x != 10 || y != 10) && (cell{x: x, y: y}) != skip {
				out = append(out, cell{x: x, y: y})
			}
		}
	}
	return out
}

// Occupied ring cells carry no label, so picker B passes them by and takes
// the free one; with the whole ring occupied it returns the mover's own start
// cell, the near search has no step, and the pursuit aimed at its route end is
// cancelled (MOVE-100, AI-373, AI-416).
func TestPickerBSkipsOccupiedCellsAndAFullRingCancels(t *testing.T) {
	free := cell{x: 10, y: 9}
	w := ringWorld(t, ringOne(free))
	cmds := []Command{cbOrder(1, 2)}
	for k := 0; k < 10; k++ {
		stepRead(w, cmds)
		cmds = nil
	}
	if e := cbAt(t, w, 1); e.X != free.x || e.Y != free.y || e.PursuitIdle {
		t.Errorf("with one free ring cell the pursuer stands at (%d,%d) idle %v, want (10,9)", e.X, e.Y, e.PursuitIdle)
	}
	w = ringWorld(t, ringOne(cell{}))
	stepRead(w, []Command{cbOrder(1, 2)})
	if e := cbAt(t, w, 1); !e.PursuitIdle || e.X != 12 || e.Y != 10 || !e.Pursuit.Held || e.Pursuit.Victim != 2 {
		t.Errorf("with the ring full the pursuer is idle %v at (%d,%d) holding %+v, want idle at (12,10) still holding victim 2",
			e.PursuitIdle, e.X, e.Y, e.Pursuit)
	}
}

// A world mid-pursuit carries its search state through the byte form.
func TestAHeldPursuitSearchRoundTrips(t *testing.T) {
	w := pursuitLine(t, 12)
	stepRead(w, []Command{cbOrder(1, 2)})
	Step(w, nil)
	if !cbAt(t, w, 1).Pursuit.Held {
		t.Fatal("the fixture needs a held pursuit")
	}
	b, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	// The search's aim and route end are the walk claim's words, so the claim
	// form wraps the search form.
	if b[0] != walkClaimFormVersion || b[len(b)-5] != pursuitSearchFormVersion {
		t.Fatalf("the form reads %d over base %d", b[0], b[len(b)-5])
	}
	var got World
	if err := got.UnmarshalBinary(b); err != nil {
		t.Fatal(err)
	}
	if again, _ := got.MarshalBinary(); !bytes.Equal(again, b) || got.Hash() != w.Hash() {
		t.Fatal("the held pursuit did not survive the round trip")
	}
	if cbAt(t, &got, 1).Pursuit != cbAt(t, w, 1).Pursuit {
		t.Fatalf("restored %+v, want %+v", cbAt(t, &got, 1).Pursuit, cbAt(t, w, 1).Pursuit)
	}
	for k := 0; k < 8; k++ {
		Step(w, nil)
		Step(&got, nil)
	}
	if got.Hash() != w.Hash() {
		t.Fatal("the restored pursuit continued differently")
	}
	b[len(b)-10] ^= 0xff
	var bad World
	if err := bad.UnmarshalBinary(b); err == nil {
		t.Fatal("a corrupted record was accepted")
	}
}

// An order rewritten at the victim the pursuit holds keeps its route and its
// counters; a different victim starts afresh (AI-413, AI-REISSUE-077).
func TestAReissueAtTheHeldVictimKeepsThePursuit(t *testing.T) {
	w := pursuitLine(t, 14)
	Step(w, []Command{cbOrder(1, 2)})
	Step(w, nil)
	before, route := cbAt(t, w, 1).Pursuit, w.Route(1)
	i := indexOfEntity(w.entities, 1)
	if !w.orderAttack(i, 2) {
		t.Fatal("reissue refused")
	}
	if p := cbAt(t, w, 1).Pursuit; p != before || len(w.Route(1)) != len(route) {
		t.Fatalf("reissue left %+v and %d cells, want %+v and %d", p, len(w.Route(1)), before, len(route))
	}
}

// An attack order moved from a pursued unit to a structure ends the held
// search, so the world saves and loads (DIV-2557).
func TestPursuitEndsWhenTheOrderTurnsToAStructure(t *testing.T) {
	s := structureCombatTarget()
	s.ID, s.Col, s.Row = 3, 15, 10
	w, err := NewStructuredWorld(1, Bounds{Width: 40, Height: 21}, ModeCanonical, Terrain{}, []Entity{puFighter(1, 0, 10), cbEnt(2, 12, 10)}, nil, Relations{}, nil, nil, nil, GhostTemplate{}, []Structure{s})
	if err != nil {
		t.Fatal(err)
	}
	stepRead(w, []Command{Attack(1, 2)})
	if !w.entities[0].Pursuit.Held {
		t.Fatal("no held pursuit after the unit order")
	}
	stepRead(w, []Command{AttackStructure(1, 3)})
	if e := w.entities[0]; e.AttackTargetKind != AttackTargetStructure || e.Pursuit != (PursuitSearch{}) {
		t.Fatalf("after the structure order: kind %d pursuit %+v", e.AttackTargetKind, e.Pursuit)
	}
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatalf("the saved world does not load: %v", err)
	}
}

// Both actor remaps carry the held victim with the attack target, so the
// next pass continues the search instead of starting a new one.
// legacyPursuitActions is w's action supplement as a SAV written before the
// mover carried the search held it: with the first actor's search.
func legacyPursuitActions(w *World) ActionContinuations {
	a := w.Actions()
	p := w.entities[0].Pursuit
	a.Actors[0].Pursuit = &p
	return a
}

func TestPursuitVictimFollowsActorRemaps(t *testing.T) {
	t.Run("action supplement", func(t *testing.T) {
		w := pursuitLine(t, 12)
		stepRead(w, []Command{Attack(1, 2)})
		a := legacyPursuitActions(w)
		if err := a.RemapActors(func(id EntityID, _ bool) (EntityID, error) { return id + 10, nil }); err != nil {
			t.Fatal(err)
		}
		e := a.Actors[0]
		if e.Pursuit == nil || e.Pursuit.Victim != e.AttackTarget {
			t.Fatalf("remapped target %d, pursuit %+v", e.AttackTarget, e.Pursuit)
		}
	})
	t.Run("world identities", func(t *testing.T) {
		w := pursuitLine(t, 12)
		stepRead(w, []Command{Attack(1, 2)})
		var uninterrupted World
		raw, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		if err := uninterrupted.UnmarshalBinary(raw); err != nil {
			t.Fatal(err)
		}
		if err := w.RestoreActorIdentities(map[EntityID]EntityID{1: 11, 2: 12}, nil); err != nil {
			t.Fatal(err)
		}
		if p := w.entities[0].Pursuit; p.Victim != 12 {
			t.Fatalf("held victim %d after the remap, want 12", p.Victim)
		}
		Step(w, nil)
		Step(&uninterrupted, nil)
		got, want := w.entities[0].Pursuit, uninterrupted.entities[0].Pursuit
		if got.Count != want.Count || got.Passes != want.Passes {
			t.Fatalf("count/passes %d/%d after the remap, %d/%d without it", got.Count, got.Passes, want.Count, want.Passes)
		}
	})
	t.Run("actor id zero", func(t *testing.T) {
		w := pursuitLine(t, 12)
		stepRead(w, []Command{Attack(1, 2)})
		w.entities[0].Pursuit.Victim = 0
		w.entities[0].AttackTarget = 0
		a := legacyPursuitActions(w)
		if err := a.RemapActors(func(id EntityID, _ bool) (EntityID, error) { return id + 10, nil }); err != nil {
			t.Fatal(err)
		}
		if e := a.Actors[0]; e.Pursuit == nil || e.Pursuit.Victim != 10 || e.AttackTarget != 10 {
			t.Fatalf("victim zero remapped to target %d, pursuit %+v", e.AttackTarget, e.Pursuit)
		}
	})
}

// The head of the static list is removed when it lay within three cells of
// the cell the near search started from; the step that search allows does
// not count (AI-373, AI-384).
func TestPursuitHeadRemovalUsesTheSearchStart(t *testing.T) {
	w := pursuitLine(t, 14)
	stepRead(w, []Command{Attack(1, 2)})
	p := w.entities[0].Pursuit
	w.routes[0] = w.routes[0][3:]
	p.Passes = 0
	w.entities[0].Pursuit = p
	head := w.routes[0][0]
	start := cell{x: w.entities[0].X, y: w.entities[0].Y}
	if start.chebyshevTo(head) != 4 {
		t.Fatalf("set-up: start %v head %v", start, head)
	}
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var check World
	if err := check.UnmarshalBinary(raw); err != nil {
		t.Fatalf("set-up is not a valid saved state: %v", err)
	}
	Step(w, nil)
	if e := w.entities[0]; e.X == start.x && e.Y == start.y {
		t.Fatal("the pass took no step")
	}
	if len(w.routes[0]) == 0 || w.routes[0][0] != head {
		t.Fatalf("head %v, four cells from the search start, was removed; route %v", head, w.routes[0])
	}
}

// A route found for another walk ends a held pursuit on its own last cell
// (AI-413), and the action record carries a fresh Bless mark (R2-ENGINE-349).
func TestActionsKeepAPursuitOnItsRouteAndAFreshBlessMark(t *testing.T) {
	w := pursuitLine(t, 12)
	stepRead(w, []Command{cbOrder(1, 2)})
	Step(w, nil)
	e := cbAt(t, w, 1)
	last := cell{e.X, e.Y + 2}
	w.routes[0] = []cell{{e.X, e.Y + 1}, last}
	w.claimRoute(0, last)
	if p := cbAt(t, w, 1).Pursuit; !p.Held || p.EndX != last.x || p.EndY != last.y {
		t.Fatalf("the pursuit reads %+v, want its end at %v", p, last)
	}
	w.entities[1].blessPrepared = w.tick + 1
	kept := w.Actions()
	w.entities[1].blessPrepared = 0
	if err := w.RestoreCurrentContinuation(nil, nil, kept, nil); err != nil {
		t.Fatal(err)
	}
	if !w.blessPaused(1) {
		t.Fatal("the restored unit lost its Bless mark")
	}
}
