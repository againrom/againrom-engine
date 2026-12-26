package ui

import (
	"image"
	"slices"
	"testing"
)

// paneDropModes are the pane's two presentation modes. A pack item released
// on the pane is worn in both: TOWN-348 tests the held item before any
// rectangle and the mode is read only when painting.
var paneDropModes = []struct {
	name       string
	statistics bool
}{{"figure", false}, {"statistics", true}}

func openPaneDropAt(t *testing.T, statistics bool) (*Viewer, image.Rectangle) {
	t.Helper()
	v, _ := openDollAt(t)
	if statistics {
		v.toggleHudPanel(hudPanelDoll)
	}
	if v.characterPaneStatistics() != statistics {
		t.Fatalf("setup: statistics mode = %v, want %v", v.characterPaneStatistics(), statistics)
	}
	pane, ok := v.characterPaneRect()
	if !ok {
		t.Fatal("setup: the frame has no character pane")
	}
	return v, pane
}

func armPackDrag(t *testing.T, v *Viewer, cell int) {
	t.Helper()
	cx, cy := packCellCenter(t, v, cell)
	dollPress(v, cx, cy)
	dollMove(v, cx+3*TapSlop, cy)
	if !v.dragActive || v.dragCandKind != dragFromPack {
		t.Fatalf("setup: dragActive=%v dragCandKind=%v, want an armed pack drag", v.dragActive, v.dragCandKind)
	}
}

// An item dragged off the pack strip and let go over another own unit drops
// and selects nobody; a frame over that unit, begun on the map, selects him
// (MENU-592).
func TestAnItemReleasedOverAUnitKeepsTheSelection(t *testing.T) {
	v, _ := openDollAt(t)
	other, ok := v.entityByID(6)
	if !ok {
		t.Fatal("setup: no second unit")
	}
	r, ok := v.entityPickRect(other)
	if !ok {
		t.Fatal("setup: the second unit has no place on the screen")
	}
	x, y := int(r.X+r.W/2), int(r.Y+r.H/2)
	if !v.mapSurfaceCaptures(x, y) || v.groundSurfaceCaptures(x, y) {
		t.Fatalf("setup: the second unit at %d,%d is not on the open map", x, y)
	}
	armPackDrag(t, v, 1)
	dollRelease(v, x, y)
	if _, idx, _, _, ok := v.TakeInventoryDrop(); !ok || idx != 1 {
		t.Errorf("the release dropped element %d (%v), want 1", idx, ok)
	}
	if want := (selection{5}); !slices.Equal(v.sel, want) {
		t.Errorf("the release left %v selected, want %v", v.sel, want)
	}
	dragTo(v, int(r.X)-1, int(r.Y)-1, int(r.X+r.W)+1, int(r.Y+r.H)+1)
	if want := (selection{6}); !slices.Equal(v.sel, want) {
		t.Errorf("the frame left %v selected, want %v", v.sel, want)
	}
}

// A thing let go over a hired man is aimed at no cell, so it lands at its
// holder's, and nobody is selected (MENU-772).
func TestAnItemReleasedOverAHiredManIsAimedAtNoCell(t *testing.T) {
	v, _ := openDollAt(t)
	for i := range v.entities {
		v.entities[i].DropsAtHolder = v.entities[i].ID == 6
	}
	other, ok := v.entityByID(6)
	if !ok {
		t.Fatal("setup: no second unit")
	}
	r, ok := v.entityPickRect(other)
	if !ok {
		t.Fatal("setup: the second unit has no place on the screen")
	}
	armPackDrag(t, v, 1)
	dollRelease(v, int(r.X+r.W/2), int(r.Y+r.H/2))
	if _, _, x, y, ok := v.TakeInventoryDrop(); !ok || x != dropOffMapCell || y != dropOffMapCell {
		t.Errorf("the drop aims at %d,%d (%v), want no cell", x, y, ok)
	}
	if want := (selection{5}); !slices.Equal(v.sel, want) {
		t.Errorf("the release left %v selected, want %v", v.sel, want)
	}
}

func TestHireRecallAndReleaseReturnTheItemToTheHero(t *testing.T) {
	for _, worn := range []bool{false, true} {
		for _, where := range []string{"figure", "pack", "ground"} {
			v, box := openDollAt(t)
			x, y := packCellCenter(t, v, 2)
			switch where {
			case "figure":
				x, y = dollMaskPoint(box, 0, 0)
			case "ground":
				x, y = 5, 5
			}
			if worn {
				sx, sy := dollMaskPoint(box, 0, 0)
				dollPress(v, sx, sy)
				dollMove(v, sx+3*TapSlop, sy)
			} else {
				armPackDrag(t, v, 1)
			}
			v.groups[1] = selection{6}
			v.groupKey(1, false, false, true)
			v.groupKey(1, false, false, false)
			if !slices.Equal(v.sel, selection{6}) || !v.dragActive {
				t.Fatalf("selection %v, held %v", v.sel, v.dragActive)
			}
			dollRelease(v, x, y)
			if slot, ok := v.DraggedDollSlot(); ok != worn || worn && slot != 0 {
				t.Fatalf("%s: holder must recover worn slot 0, got %d, held %v", where, slot, ok)
			}
			v.SetInventorySubject(InventorySubject{ID: 6, NoPack: true})
			owner, from, to, _, moved := v.TakeInventoryPackMove()
			if moved == worn || moved && (owner != 5 || from != 1 || to != 0) {
				t.Fatalf("%s: pack return %v for %d from %d to %d", where, moved, owner, from, to)
			}
			_, equip := v.TakeInventoryEquip()
			_, _, _, _, drop := v.TakeInventoryDrop()
			if equip || drop || v.dragActive || v.inventoryEligible() {
				t.Fatalf("%s: worn %v, equip %v, drop %v, held %v", where, worn, equip, drop, v.dragActive)
			}
		}
	}
}

func TestDragPackCellOntoThePaneEquipsInEitherMode(t *testing.T) {
	for _, mode := range paneDropModes {
		t.Run(mode.name, func(t *testing.T) {
			v, pane := openPaneDropAt(t, mode.statistics)
			armPackDrag(t, v, 1)
			dollRelease(v, (pane.Min.X+pane.Max.X)/2, (pane.Min.Y+pane.Max.Y)/2)

			idx, ok := v.TakeInventoryEquip()
			if !ok || idx != 1 {
				t.Fatalf("TakeInventoryEquip = (%d,%v), want (1,true)", idx, ok)
			}
			if worn, dropIdx, x, y, ok := v.TakeInventoryDrop(); ok {
				t.Errorf("the release also raised a ground drop (worn=%v idx=%d x=%d y=%d)", worn, dropIdx, x, y)
			}
			if v.dragActive || v.dragCandKind != dragNone {
				t.Errorf("dragActive=%v dragCandKind=%v after the release, want the gesture cleared", v.dragActive, v.dragCandKind)
			}
		})
	}
}

func TestDragPackCellOntoAPaneCornerEquipsAndPressesNoCorner(t *testing.T) {
	corners := []struct {
		name   string
		corner CharacterPaneCorner
	}{{"backpack", CharacterPaneBackpack}, {"book", CharacterPaneBook}, {"mode", CharacterPaneMode},
		{"previous", CharacterPanePrev}, {"next", CharacterPaneNext}, {"menu", CharacterPaneMenu}}
	for _, mode := range paneDropModes {
		for _, c := range corners {
			t.Run(mode.name+"/"+c.name, func(t *testing.T) {
				v, pane := openPaneDropAt(t, mode.statistics)
				switches := v.hudHidden
				armPackDrag(t, v, 2)
				at := CharacterPaneCornerRect(pane, c.corner).Min.Add(image.Pt(1, 1))
				dollRelease(v, at.X, at.Y)

				idx, ok := v.TakeInventoryEquip()
				if !ok || idx != 2 {
					t.Fatalf("TakeInventoryEquip = (%d,%v), want (2,true)", idx, ok)
				}
				if v.hudHidden != switches {
					t.Errorf("the release pressed the corner: switches %v, want %v", v.hudHidden, switches)
				}
				if v.TakeCharacterPaneMenu() {
					t.Error("the release raised the menu request")
				}
			})
		}
	}
}

func TestDragPackCellOffThePaneInStatisticsModeStillDropsToTheGround(t *testing.T) {
	v, _ := openPaneDropAt(t, true)
	armPackDrag(t, v, 1)
	dollRelease(v, 0, 0)

	worn, idx, _, _, ok := v.TakeInventoryDrop()
	if !ok || worn || idx != 1 {
		t.Fatalf("TakeInventoryDrop = (worn=%v,idx=%d,ok=%v), want (worn=false,idx=1,ok=true)", worn, idx, ok)
	}
	if idx, ok := v.TakeInventoryEquip(); ok {
		t.Errorf("a release off the pane also raised TakeInventoryEquip(%d)", idx)
	}
}
