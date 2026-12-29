package mapedit_test

import (
	"bytes"
	"errors"
	"image"
	"slices"
	"testing"

	"againrom/pkg/mapedit"
)

// An item Admits refuses at its new cell falls outside as one off the grid
// does: the resize refuses naming it, and crop removes and names it.
func TestResizeAdmitsRefusalFallsOutside(t *testing.T) {
	for _, f := range resizeFormats {
		e := resizeFixture(t, f)
		admits := func(it mapedit.ResizeItem, w, h int) bool { return it.Kind != mapedit.KindUnit || it.To.X < w-8 }
		_, err := e.Resize(mapedit.Resize{Width: 16, Height: 16, Admits: admits})
		var out *mapedit.ResizeOutsideError
		want := []string{"unit 0 at 12,13", "structure 0 at 20,9", "action 0 at 24,20"}
		want = append(want, sceneryOutside(t, e, image.Rect(0, 0, 16, 16))...)
		if !errors.As(err, &out) || !slices.Equal(itemNames(out.Items), want) {
			t.Fatalf("format %d: a shrink answers %v", f, err)
		}
		rep, err := e.Resize(mapedit.Resize{Width: 16, Height: 16, Crop: true, Admits: admits})
		if err != nil || !slices.Equal(itemNames(rep.Removed), want) || e.Count(mapedit.KindUnit) != 0 {
			t.Fatalf("format %d: crop names %v (%v), want %v", f, itemNames(rep.Removed), err, want)
		}
	}
}

// A script node whose removal is refused stays through a crop: its cell goes
// with the ground off the map and comes back with it, a node freed by a later
// removal goes, and what the map refuses already stops no pull outwards.
func TestResizeKeepsWhatItCannotRemoveOrDidNotPutOutside(t *testing.T) {
	for _, f := range resizeFormats {
		e := resizeFixture(t, f)
		rec, err := mapedit.NewScriptNode("Far cell", 14, 901, mapedit.ScriptParam{Type: 5, Value: 3}, mapedit.ScriptParam{Type: 6, Value: 5})
		if err != nil {
			t.Fatal(err)
		}
		node, err := e.Place(mapedit.KindCondition, rec)
		if err != nil {
			t.Fatal(err)
		}
		before, triggers := e.Bytes(), e.Count(mapedit.KindTrigger)
		cell := func() [2]int64 {
			x, errX := e.FieldValue(mapedit.KindCondition, node, "value0")
			y, errY := e.FieldValue(mapedit.KindCondition, node, "value1")
			if errX != nil || errY != nil {
				t.Fatal(f, errX, errY)
			}
			return [2]int64{x, y}
		}
		// The condition stands named while the drop zone's trigger does.
		remove := func(k mapedit.Kind, i int) error {
			if k == mapedit.KindCondition && e.Count(mapedit.KindTrigger) == triggers {
				return errors.New("a trigger names it")
			}
			if k == mapedit.KindAction {
				if err := e.Delete(mapedit.KindTrigger, triggers-1); err != nil {
					return err
				}
			}
			return e.Delete(k, i)
		}
		left := mapedit.Resize{Width: 28, Height: 32, Anchor: mapedit.Anchor{X: 2}, Crop: true, Remove: remove}
		gone := sceneryOutside(t, e, image.Rect(4, 0, 32, 32))
		rep, err := e.Resize(left)
		if err != nil || !slices.Equal(itemNames(rep.Removed), gone) || len(rep.Stays) != 1 || rep.Stays[0].Index != node || cell() != [2]int64{-1, 5} {
			t.Fatalf("format %d: the cut at the left removes %v, keeps %v at %v (%v)", f, rep.Removed, rep.Stays, cell(), err)
		}
		off, err := e.OffGridNodes()
		if err != nil || len(off) != 1 || off[0] != (mapedit.OffGridNode{Kind: mapedit.KindCondition, Index: node, Cell: mapedit.Cell{X: -1, Y: 5}}) {
			t.Fatalf("format %d: nodes off the map %v (%v)", f, off, err)
		}
		if err := e.SetField(mapedit.KindCondition, node, "value0", -1); err == nil {
			t.Fatalf("format %d: a typed cell before the map's first is taken", f)
		}
		ring := func(it mapedit.ResizeItem, w, h int) bool { return it.Kind != mapedit.KindUnit }
		if rep, err = e.Resize(mapedit.Resize{Width: 32, Height: 32, Anchor: mapedit.Anchor{X: 2}, Admits: ring}); err != nil || cell() != [2]int64{3, 5} {
			t.Fatalf("format %d: the pull back answers %+v, the cell %v (%v)", f, rep, cell(), err)
		}
		if !e.Undo() || !e.Undo() || !bytes.Equal(before, e.Bytes()) {
			t.Fatalf("format %d: two undos do not restore the map", f)
		}
		both := mapedit.Resize{Width: 16, Height: 32, Anchor: mapedit.Anchor{X: 1}, Crop: true, Remove: remove}
		if rep, err = e.Resize(both); err != nil || len(rep.Stays) != 0 || e.Count(mapedit.KindTrigger) != triggers-1 {
			t.Fatalf("format %d: the node freed by the drop zone's removal stays: %v (%v)", f, rep.Stays, err)
		}
		if !e.Undo() || !bytes.Equal(before, e.Bytes()) {
			t.Fatalf("format %d: one undo does not restore the map", f)
		}
	}
}
