package mapedit_test

import (
	"errors"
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
		if !errors.As(err, &out) || !slices.Equal(itemNames(out.Items), want) {
			t.Fatalf("format %d: a shrink answers %v", f, err)
		}
		rep, err := e.Resize(mapedit.Resize{Width: 16, Height: 16, Crop: true, Admits: admits})
		if err != nil || !slices.Equal(itemNames(rep.Removed), want) || e.Count(mapedit.KindUnit) != 0 {
			t.Fatalf("format %d: crop names %v (%v), want %v", f, itemNames(rep.Removed), err, want)
		}
	}
}
