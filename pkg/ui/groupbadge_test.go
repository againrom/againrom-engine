package ui

import (
	"image"
	"testing"
)

// A unit bound with Ctrl+digit draws that digit at the top-left corner of its box; an
// unbound unit draws none, and binding the group to another unit moves it.
func TestGroupDigitDrawsOverBoundUnit(t *testing.T) {
	v := litViewer(t)
	v.SetEntities([]MapEntity{
		{ID: 1, Cell: image.Pt(6, 6), Life: LifeAlive, HP: 9, MaxHP: 9},
		{ID: 2, Cell: image.Pt(8, 6), Life: LifeAlive, HP: 9, MaxHP: 9},
	})
	if got := v.numeralPlacements(); len(got) != 0 {
		t.Fatalf("%d placements with no group bound, want none", len(got))
	}
	v.sel = selection{1}
	v.groupKey(3, true, false, false)
	got := v.numeralPlacements()
	if len(got) != 1 || got[0].Pic == nil {
		t.Fatalf("%d placements after binding unit 1, want its digit", len(got))
	}
	if d := v.groupDigits(1); d != "3" {
		t.Fatalf("unit 1 digits %q, want 3", d)
	}
	v.sel = selection{2}
	v.groupKey(3, true, false, false)
	if v.groupDigits(1) != "" || v.groupDigits(2) != "3" {
		t.Fatalf("after rebinding, unit 1 %q unit 2 %q, want none and 3", v.groupDigits(1), v.groupDigits(2))
	}
}
