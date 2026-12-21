package sim

import (
	"encoding/binary"
	"testing"
)

// claimWalker is walker 1 at (2,4) on an open 30 by 30 map with walls on
// blocked and the units in extra, in a Move Group sent to dst.
func claimWalker(t *testing.T, dst cell, blocked []cell, extra ...Entity) *World {
	t.Helper()
	const size = 30
	grid := make([]byte, size*size)
	for _, c := range blocked {
		grid[c.y*size+c.x] = blockGround
	}
	w, err := NewRelatedWorld(1, Bounds{Width: size, Height: size}, ModeCanonical, Terrain{Block: grid},
		append([]Entity{engFighterOne(1, 2, 2, 4)}, extra...), nil, engRel(t, [3]uint32{2, 3, 1}, [3]uint32{3, 2, 1}))
	if err != nil {
		t.Fatalf("NewRelatedWorld: %v", err)
	}
	wakeGroups(w)
	i := indexOfEntity(w.entities, 1)
	w.commandGroup([]int{i}, orderMove, dst)
	w.walkAtStateOne([]int{i})
	w.issueGroupDestination([]int{i}, dst)
	return w
}

// heldStep gives walker 1 a listed step to next and a spent refresh count,
// so its next pass runs the far search with that step claimed, as the
// original's stepper claims the next cell before a turn (AI-658).
func heldStep(w *World, next cell) {
	e := &w.entities[indexOfEntity(w.entities, 1)]
	e.Walk.Listed, e.Walk.NextX, e.Walk.NextY = true, next.x, next.y
	e.Walk.Searches = 200
}

// A Move member whose far search finds a route claims the route's tail for
// the target its order asks, with the arrival flag lowered: the tail is the
// ordered cell when the search reaches it, and the cell the search settled
// on when a wall holds the ordered cell (AI-1112, AI-335). The claim stays
// through the walk to the tail.
func TestAFoundRouteClaimsItsTail(t *testing.T) {
	t.Parallel()
	for _, walled := range []bool{false, true} {
		var blocked []cell
		if walled {
			blocked = []cell{{20, 8}}
		}
		w := claimWalker(t, cell{20, 8}, blocked)
		asked := binary.LittleEndian.Uint16(w.savedOrder(1).Raw[10:])
		Step(w, nil)
		e := laEnt(t, w, 1)
		tail := packedCell(e.TargetX, e.TargetY)
		want := walkClaim{Target: asked, Claim: tail}
		if c := w.walkClaimOf(1); c != want || !e.HasTarget || walled == (tail == packedCell(20, 8)) {
			t.Fatalf("walled %v: claim %+v walking %v to %#x; want %+v, the tail settled only when walled", walled, c, e.HasTarget, tail, want)
		}
		for k := 0; k < 200 && laEnt(t, w, 1).HasTarget; k++ {
			Step(w, nil)
		}
		if e := laEnt(t, w, 1); e.HasTarget || packedCell(e.X, e.Y) != tail || w.walkClaimOf(1).Claim != tail {
			t.Errorf("walled %v: walker at (%d,%d) walking %v with claim %+v; want it on its tail %#x with the claim kept", walled, e.X, e.Y, e.HasTarget, w.walkClaimOf(1), tail)
		}
	}
}

// A member refused by the static search while it holds a step claim off its
// cell is released by the stand-down's member reset: its claimed cell is
// zeroed, so the next order 4 pass sends it again instead of latching it.
// That walk is refused again; the member, stood down, takes the hostile
// within reach and strikes it on that refusal, and the pass after latches
// it (AI-1112, AI-658, AI-659). Loss control: without the step claim the
// next pass latches it; a step claim on its own cell releases nothing.
func TestAClaimReleaseSendsTheRefusedMemberAgain(t *testing.T) {
	t.Parallel()
	w := pocketGroup(t, 30, orderMove, cell{4, 4}, engSight, 3)
	heldStep(w, cell{3, 4})
	Step(w, nil)
	if c, o := w.walkClaimOf(1), w.savedOrder(1); c != (walkClaim{Target: packedCell(20, 8), Arrived: true}) || !o.stoodDown || latched(o) {
		t.Fatalf("after the refusal: claim %+v, stood down %v, latch %v; want the claim released, stood down, no latch", c, o.stoodDown, latched(o))
	}
	claimed, picked, latchedAt := -1, -1, -1
	var passes []int
	for k := 0; k < 3*scriptCycle; k++ {
		Step(w, nil)
		if w.ScriptPassJustRan() {
			passes = append(passes, k)
		}
		if c := w.walkClaimOf(1); claimed < 0 && c.Claim == packedCell(2, 4) && c.Arrived {
			claimed = k
		}
		if picked < 0 && laEnt(t, w, 1).HasAttackTarget {
			picked = k
		}
		if latchedAt < 0 && latched(w.savedOrder(1)) {
			latchedAt = k
		}
	}
	if len(passes) < 2 || claimed != passes[0] || picked != passes[0] || latchedAt != passes[1] {
		t.Fatalf("passes %v: claimed again at step %d, picked at %d, latched at %d; want the claim and the pick on the first pass and the latch on the second",
			passes, claimed, picked, latchedAt)
	}
	if laEnt(t, w, 3).HP >= 2000 {
		t.Errorf("hostile health %d; want the hostile struck", laEnt(t, w, 3).HP)
	}
	for _, next := range []*cell{nil, {2, 4}} {
		loss := pocketGroup(t, 30, orderMove, cell{4, 4}, engSight, 3)
		if next != nil {
			heldStep(loss, *next)
		}
		Step(loss, nil)
		got := runClaim(t, loss, 3, nil)
		if c := loss.walkClaimOf(1); c.Claim != packedCell(2, 4) || got.latch != got.nextPass(-1) || got.resent != 0 {
			t.Errorf("loss control %v: claim %+v, latch step %d (first pass %d), sent again on %d passes; want the claim kept and the first pass latching",
				next, c, got.latch, got.nextPass(-1), got.resent)
		}
	}
}

// A latched refused member strikes a hostile only after a Group pass picks
// it: a hostile brought within reach after the latching pass is taken on the
// next pass, not before (AI-1112, AI-658). Loss control: the hostile within
// reach from the start is taken on the latching pass itself.
func TestALatchedMemberStrikesOnlyAfterAGroupPassPick(t *testing.T) {
	t.Parallel()
	for _, reach := range []uint8{1, 3} {
		w := pocketGroup(t, 30, orderMove, cell{4, 4}, engSight, reach)
		latchedAt, picked := -1, -1
		var passes []int
		for k := 0; k < 3*scriptCycle && picked < 0; k++ {
			Step(w, nil)
			if w.ScriptPassJustRan() {
				passes = append(passes, k)
			}
			o := w.savedOrder(1)
			if latchedAt < 0 && latched(o) {
				latchedAt = k
				i := indexOfEntity(w.entities, 1)
				w.entities[i].Reach, o.Raw[0x14] = 3, 3
			}
			if laEnt(t, w, 1).HasAttackTarget {
				picked = k
			}
		}
		want := latchedAt
		if reach == 1 && len(passes) > 1 {
			want = passes[1]
		}
		if latchedAt < 0 || picked != want {
			t.Errorf("reach %d: latched at step %d, picked at step %d, passes %v; want the pick at step %d", reach, latchedAt, picked, passes, want)
		}
	}
}

// A Move member at its Wimpy bound with a living hostile near is sent a
// flee walk by the Group pass: the order holds pending kind 1 toward the
// flee cell and the command state word is the one it held (AI-1112,
// AI-661). Loss control: above the bound the pass leaves its walk to the
// ordered cell.
func TestAWimpyFleeStoresTheWalkNotTheStateWord(t *testing.T) {
	t.Parallel()
	for _, wimpy := range []bool{false, true} {
		h := engFighter(3, 3, 5, 4)
		h.HP, h.MaxHP, h.ScanRange = 2000, 2000, 0
		w := claimWalker(t, cell{20, 8}, nil, h)
		i := indexOfEntity(w.entities, 1)
		if wimpy {
			w.entities[i].Wimpy = w.entities[i].HP
		}
		state := w.savedOrder(1).State
		for k := 0; k < scriptCycle && !w.ScriptPassJustRan(); k++ {
			Step(w, nil)
		}
		e, o := laEnt(t, w, 1), w.savedOrder(1)
		ordered := e.TargetX == 20 && e.TargetY == 8
		if o.Raw[8] != 1 || o.State != state || int32(o.Raw[10]) != e.TargetX || int32(o.Raw[11]) != e.TargetY || ordered == wimpy {
			t.Errorf("wimpy %v: kind %d, state %#x (was %#x), order cell (%d,%d), walk to (%d,%d); want kind 1, the state kept and the walk on the order cell, a flee cell only at the bound",
				wimpy, o.Raw[8], o.State, state, o.Raw[10], o.Raw[11], e.TargetX, e.TargetY)
		}
	}
}

// A Move member latched by the static refusal whose health is at its Wimpy
// bound with a living hostile near is sent a flee walk by the Group pass; the
// flee stores pending kind 1 and the flee cell and keeps the latch (AI-1112,
// AI-661).
func TestAWimpyFleeKeepsTheLatchedMovesLatch(t *testing.T) {
	t.Parallel()
	h := engFighter(3, 3, 5, 4)
	h.HP, h.MaxHP, h.ScanRange = 2000, 2000, 0
	w := claimWalker(t, cell{20, 8}, nil, h)
	for k := 0; k < scriptCycle && w.walkClaimOf(1) == (walkClaim{}); k++ {
		Step(w, nil)
	}
	if w.walkClaimOf(1) == (walkClaim{}) {
		t.Fatal("fixture: the member never held a route")
	}
	i := indexOfEntity(w.entities, 1)
	w.entities[i].Wimpy = w.entities[i].HP
	binary.LittleEndian.PutUint32(w.savedOrder(1).Raw[0x50:], 1)
	pass := -1
	for k := 0; k < 2*scriptCycle; k++ {
		Step(w, nil)
		if w.ScriptPassJustRan() {
			pass = k
			break
		}
	}
	e, o := laEnt(t, w, 1), w.savedOrder(1)
	if pass < 0 || binary.LittleEndian.Uint32(o.Raw[0x50:]) != 1 || o.Raw[8] != 1 ||
		int32(o.Raw[10]) != e.TargetX || int32(o.Raw[11]) != e.TargetY || (e.TargetX == 20 && e.TargetY == 8) {
		t.Fatalf("after the flee pass (step %d): latch %d, kind %d, order cell (%d,%d), walk (%d,%d); want the latch kept, kind 1 and the flee cell",
			pass, binary.LittleEndian.Uint32(o.Raw[0x50:]), o.Raw[8], o.Raw[10], o.Raw[11], e.TargetX, e.TargetY)
	}
}

// Each claim state, a found route's tail, a refusal's cell and a released
// claim, survives the World's byte form and the Mover bytes a SAVE writes
// and a LOAD adopts (ApplyMover, adoptMover): each twin hashes as the World
// and keeps step with it for two Group periods.
func TestEachClaimStateSurvivesTheByteFormAndTheMoverBytes(t *testing.T) {
	t.Parallel()
	states := map[string]func() *World{
		"route":   func() *World { return claimWalker(t, cell{20, 8}, []cell{{20, 8}}) },
		"refusal": func() *World { return pocketGroup(t, 30, orderMove, cell{4, 4}, engSight, 3) },
		"released": func() *World {
			w := pocketGroup(t, 30, orderMove, cell{4, 4}, engSight, 3)
			heldStep(w, cell{3, 4})
			return w
		},
	}
	for _, name := range []string{"route", "refusal", "released"} {
		for _, how := range []string{"form", "mover"} {
			w := states[name]()
			Step(w, nil)
			if w.walkClaimOf(1) == (walkClaim{}) {
				t.Fatalf("%s: no claim to carry", name)
			}
			twin := states[name]()
			Step(twin, nil)
			switch how {
			case "form":
				b, err := w.MarshalBinary()
				if err != nil {
					t.Fatal(err)
				}
				twin = &World{}
				if err := twin.UnmarshalBinary(b); err != nil {
					t.Fatal(err)
				}
			case "mover":
				var m [MoverLen]byte
				if !w.ApplyMover(1, &m) || readWalkClaim(&m) != w.walkClaimOf(1) {
					t.Fatalf("%s: the Mover bytes hold claim %+v, want %+v", name, readWalkClaim(&m), w.walkClaimOf(1))
				}
				twin.setWalkClaim(1, walkClaim{})
				twin.adoptMover(laEnt(t, twin, 1), &m)
			}
			for k := 0; k <= 2*scriptCycle; k++ {
				if twin.Hash() != w.Hash() || twin.walkClaimOf(1) != w.walkClaimOf(1) {
					t.Fatalf("%s %s step %d: twin claim %+v, World claim %+v; want equal Worlds", name, how, k, twin.walkClaimOf(1), w.walkClaimOf(1))
				}
				Step(w, nil)
				Step(twin, nil)
			}
		}
	}
}
