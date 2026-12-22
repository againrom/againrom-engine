package sim

import (
	"slices"
	"testing"
)

func TestGuardBlockFollowsTheRingScan(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		want   []int
	}{
		{"first game", false, []int{4, 3, 2, 1}},
		{"second game", true, []int{4, 3, 2, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			guard := withdrawalFighter(1, 2, 20, 20, 100)
			a := withdrawalFighter(2, 3, 22, 20, 100)
			b := withdrawalFighter(3, 3, 20, 22, 100)
			c := withdrawalFighter(4, 3, 18, 22, 100)
			d := withdrawalFighter(5, 3, 21, 20, 100)
			w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}), guard, a, b, c, d)
			if tc.second {
				secondProfileOf(w)
			}
			if got := w.postCandidates(0, cell{x: 20, y: 20}); !slices.Equal(got, tc.want) {
				t.Fatalf("block lists %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSecondGameGuardEngagesTheHeadOfTheRingScan(t *testing.T) {
	guard := withdrawalFighter(1, 2, 20, 20, 100)
	first := withdrawalFighter(2, 3, 22, 20, 100)
	head := withdrawalFighter(3, 3, 20, 22, 100)
	w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}), guard, first, head)
	secondProfileOf(w)
	if !w.postEngage(0, cell{x: 20, y: 20}) {
		t.Fatal("the guard engaged nothing")
	}
	if got := w.entities[0].AttackTarget; got != 3 {
		t.Fatalf("guard engaged %d, want the ring head 3", got)
	}
}

func TestGroupAcquisitionDetectsWideInvisibleByEdgeDistance(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		detect uint8
		want   int
	}{
		{"second game, edge distance 3", true, 3, 1},
		{"second game, one short", true, 2, 0},
		{"first game, edge distance 3", false, 3, 1},
		{"first game, one short", false, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			member := engFighter(1, 2, 20, 20)
			member.SeeInvisible = tc.detect
			wide := engFighter(2, SelfSlot, 15, 20)
			wide.TokenSize = 3
			w := engWorld(t, engRel(t, [3]uint32{2, SelfSlot, 1}), member, wide)
			if tc.second {
				secondProfileOf(w)
			}
			hideEntity(t, w, 2)
			if got := w.groupCandidates(aiGroup{owner: 2, members: []int{0}}, false); len(got) != tc.want {
				t.Fatalf("candidates %v, want %d", got, tc.want)
			}
		})
	}
}

func TestSecondGameRefusedCellMoveIsTriedAgainWhenIdle(t *testing.T) {
	for _, tc := range cellMoveWalkCases {
		t.Run(tc.name, func(t *testing.T) {
			hero := engFighterOne(1, SelfSlot, 8, 10)
			hero.Speed = 16
			blocker := engFighterOne(2, SelfSlot, 30, 40)
			hero.Domain, blocker.Domain = tc.domain, tc.domain
			w := cellMoveWalkWorld(t, hero, blocker)
			cmds := []Command{MoveTo(1, CellPoint{X: 10, Y: 10})}
			for tick := 1; tick <= 300 && !w.cellMovePending(1); tick++ {
				Step(w, cmds)
				cmds = nil
			}
			if !w.cellMovePending(1) {
				t.Fatal("no centre move attempted")
			}
			Step(w, nil)
			if e, _ := w.Entity(1); e.X != 10 || e.Y != 10 || !arrived(e) || e.CellMoveWord != tc.word {
				t.Fatalf("the refused unit is at (%d,%d) with word %#x", e.X, e.Y, e.CellMoveWord)
			}
			back := worldRoundTripForTest(t, w)
			if got, _ := back.Entity(1); got.CellMoveWord != tc.word || w.Hash() != back.Hash() {
				t.Fatalf("the byte form kept word %#x", got.CellMoveWord)
			}
			scriptTicks(back, 32, nil)
			if !w.relocateActor(1, 40, 40, nil) || !back.relocateActor(1, 40, 40, nil) {
				t.Fatal("the blocker could not leave")
			}
			scriptTicks(w, 32, nil)
			scriptTicks(back, 32, nil)
			if e, _ := w.Entity(1); e.X != tc.retryX || e.Y != tc.retryY || e.CellMoveWord != 0 {
				t.Fatalf("exit cleared after one refusal: (%d,%d), word %#x", e.X, e.Y, e.CellMoveWord)
			}
			if e, _ := back.Entity(1); e.X != 10 || e.Y != 10 || e.CellMoveWord != 0 {
				t.Fatalf("exit cleared after two refusals: (%d,%d), word %#x", e.X, e.Y, e.CellMoveWord)
			}
		})
	}
}
