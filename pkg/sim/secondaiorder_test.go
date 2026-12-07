package sim

import (
	"slices"
	"testing"
)

func TestSecondGameGuardBlockFollowsTheRingScan(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		want   []int
	}{
		{"first game", false, []int{1, 2, 3, 4}},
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

func TestSecondGameGroupAcquisitionDetectsWideInvisibleByEdgeDistance(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		detect uint8
		want   int
	}{
		{"second game, edge distance 3", true, 3, 1},
		{"second game, one short", true, 2, 0},
		{"first game, anchor distance 5", false, 3, 0},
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
	hero := engFighterOne(1, SelfSlot, 8, 10)
	hero.Speed = 16
	blocker := engFighterOne(2, SelfSlot, 30, 40)
	w, err := NewRelatedWorld(1, engBounds, ModeCanonical, Terrain{}, []Entity{hero, blocker}, secondGameScript(t, nil, nil, nil), engRel(t))
	if err != nil {
		t.Fatal(err)
	}
	wakeGroups(w)
	if err := w.DeclareCellTails([]CellTail{{X: 10, Y: 10, Bytes: [cellTailLen]byte{secondCellEvent, 0, 10, 10, 30, 40}}}); err != nil {
		t.Fatal(err)
	}
	const word = 30 | 40<<8
	cmds := []Command{MoveTo(1, CellPoint{X: 10, Y: 10})}
	var held bool
	for tick := 1; tick <= 300 && !held; tick++ {
		Step(w, cmds)
		cmds = nil
		e, _ := w.Entity(1)
		held = e.X == 10 && e.Y == 10 && e.Transit == 0 && !e.HasTarget && e.CellMoveWord == word
	}
	if !held {
		e, _ := w.Entity(1)
		t.Fatalf("the refused unit is at (%d,%d) with word %#x", e.X, e.Y, e.CellMoveWord)
	}
	back := worldRoundTripForTest(t, w)
	if got, _ := back.Entity(1); got.CellMoveWord != word || w.Hash() != back.Hash() {
		t.Fatalf("the byte form kept word %#x", got.CellMoveWord)
	}
	if !w.relocateActor(1, 40, 40, nil) {
		t.Fatal("the blocker could not leave")
	}
	for tick := 1; tick <= 300; tick++ {
		Step(w, nil)
		if e, _ := w.Entity(1); e.X == 30 && e.Y == 40 {
			if e.CellMoveWord != 0 {
				t.Fatalf("word %#x outlived the move", e.CellMoveWord)
			}
			return
		}
	}
	e, _ := w.Entity(1)
	t.Fatalf("the unit stayed at (%d,%d)", e.X, e.Y)
}
