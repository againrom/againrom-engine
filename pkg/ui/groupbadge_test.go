package ui

import (
	"image"
	"slices"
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
	if d := v.groupDigit(1); d != "3" {
		t.Fatalf("unit 1 digit %q, want 3", d)
	}
	v.sel = selection{2}
	v.groupKey(3, true, false, false)
	if v.groupDigit(1) != "" || v.groupDigit(2) != "3" {
		t.Fatalf("after rebinding, unit 1 %q unit 2 %q, want none and 3", v.groupDigit(1), v.groupDigit(2))
	}
	for _, many := range []bool{false, true} {
		v.missionScreen.UnitInManyGroups = many
		v.groupKey(3, true, false, false)
		v.groupKey(5, true, false, true)
		want := "5"
		if many {
			want = "3"
		}
		if d := v.groupDigit(2); d != want || !slices.Contains(v.groups[5], 2) {
			t.Fatalf("many groups %v: Ctrl+Shift+5 left digit %q, group 5 %v, want digit %s", many, d, v.groups[5], want)
		}
		v.groupKey(7, true, false, false)
		if v.groupDigit(2) != "7" || len(v.groups[3])+len(v.groups[5]) != 0 {
			t.Fatalf("many groups %v: Ctrl+7 left groups 3 %v and 5 %v", many, v.groups[3], v.groups[5])
		}
	}
	// With a foreign unit selected the keys change nothing (AI-1647).
	v.localOwner, v.entities[0].Owner, v.sel = 1, 2, selection{1}
	if v.groupKey(7, true, false, false); !slices.Contains(v.groups[7], 2) {
		t.Fatalf("Ctrl+7 with a foreign unit selected left group 7 %v", v.groups[7])
	}
	// Alt with a click on one member selects the whole group (AI-SELECT-122).
	v = commandViewer(t)
	v.groups[4], v.altLatch = selection{unitBID, unitAID}, true
	x, y := cellPoint(v, unitACol, unitARow)
	v.command(appInput{PrimaryPressed: true, PrimaryReleased: true, CursorX: x, CursorY: y})
	if !slices.Equal(v.sel, selection{unitBID, unitAID}) {
		t.Fatalf("Alt with a click on a member of group 4 selected %v", v.sel)
	}
}
