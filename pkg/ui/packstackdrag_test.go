package ui

import (
	"image"
	"image/color"
	"testing"
)

// A release on the bar past the last item, on the purse cell or beside the
// cells names a place by its column (ITEM-271). Another subject ends the drag;
// the first game puts the item in the front cell of its own pack (UNIT-603).
func TestPackStackDragReleaseOffTheItemsNamesAPlace(t *testing.T) {
	for _, tc := range []struct {
		name           string
		source, target int
		at             func(bar image.Rectangle, cells []image.Rectangle) image.Point
	}{
		{"past the last item", 0, 2, func(_ image.Rectangle, c []image.Rectangle) image.Point { return c[6].Min.Add(image.Pt(3, 3)) }},
		{"the purse", 0, 2, func(_ image.Rectangle, c []image.Rectangle) image.Point { return c[3].Min.Add(image.Pt(3, 3)) }},
		{"left of the cells", 2, 0, func(b image.Rectangle, c []image.Rectangle) image.Point {
			return image.Pt(c[0].Min.X-1, c[0].Min.Y+3)
		}},
		{"right of the cells", 0, 2, func(b image.Rectangle, c []image.Rectangle) image.Point {
			return image.Pt(c[len(c)-1].Max.X+1, c[0].Min.Y+3)
		}},
	} {
		a := inventoryTestApp(t)
		v := a.flow.viewer
		layoutViewport(v, MenuWindowW, MenuWindowH)
		v.SetEntities([]MapEntity{{ID: 5, Cell: image.Pt(1, 1)}})
		v.sel = selection{5}
		pic := solidPic(8, 8, color.RGBA{R: 255, A: 255})
		s := packOf(5, pic, pic, pic, pic)
		s.PackCount = []uint32{1, 1, 1, 90}
		s.PackPurse = []bool{false, false, false, true}
		v.SetInventorySubject(s)
		bar, cols, ok := v.packBar()
		if !ok || cols < 7 {
			t.Fatal("no pack bar", cols)
		}
		to := tc.at(bar, packCellRects(bar, cols))
		x, y := packCellCenter(t, v, tc.source)
		for _, edge := range []string{"press", "move", "release"} {
			if edge != "press" {
				x, y = to.X, to.Y
			}
			if err := a.HeadlessPointer(edge, x, y); err != nil {
				t.Fatal(err)
			}
		}
		_, source, target, _, ok := v.TakeInventoryPackMove()
		if !ok || source != tc.source || target != tc.target {
			t.Errorf("%s: request %d to %d (%v), want %d to %d", tc.name, source, target, ok, tc.source, tc.target)
		}
		v.missionScreen.HeldItemToFront = tc.source == 2
		x, y = packCellCenter(t, v, 2)
		for _, edge := range []string{"press", "move"} {
			if err := a.HeadlessPointer(edge, x, y); err != nil {
				t.Fatal(err)
			}
			x += 3 * TapSlop
		}
		dragged := v.dragActive
		v.SetInventorySubject(packOf(6, pic, pic, pic))
		owner, source, target, _, ok := v.TakeInventoryPackMove()
		if !dragged || v.dragActive || ok != v.missionScreen.HeldItemToFront || ok && (owner != 5 || source != 2 || target != 0) {
			t.Errorf("another subject: dragged %v, still %v, request %d: %d to %d (%v)", dragged, v.dragActive, owner, source, target, ok)
		}
		if err := a.HeadlessPointer("release", to.X, to.Y); err != nil {
			t.Fatal(err)
		}
		if _, _, _, _, ok := v.TakeInventoryPackMove(); ok || v.invGrab {
			t.Errorf("the release after another subject: request %v, grab %v", ok, v.invGrab)
		}
	}
}

func TestPackStackDragLatchesQuantityAndPreviewsRemainder(t *testing.T) {
	for _, whole := range []bool{false, true} {
		a := inventoryTestApp(t)
		v := a.flow.viewer
		layoutViewport(v, MenuWindowW, MenuWindowH)
		v.SetEntities([]MapEntity{{ID: 5, Cell: image.Pt(1, 1)}})
		v.sel = selection{5}
		pic := solidPic(8, 8, color.RGBA{R: 255, A: 255})
		s := packOf(5, pic, pic)
		s.PackCount = []uint32{3, 2}
		v.SetInventorySubject(s)
		sx, sy := packCellCenter(t, v, 0)
		dx, dy := packCellCenter(t, v, 1)
		prefix := ""
		if whole {
			prefix = "shift-"
		}
		for _, edge := range []string{"press", "move"} {
			x, y := sx, sy
			if edge == "move" {
				x, y = dx, dy
			}
			if err := a.HeadlessPointer(prefix+edge, x, y); err != nil {
				t.Fatal(err)
			}
		}
		want := uint32(2)
		if whole {
			want = 0
		}
		if got := v.previewSubject().PackCount[0]; got != want || v.invSubject.PackCount[0] != 3 {
			t.Fatalf("whole=%v preview=%d stored=%d", whole, got, v.invSubject.PackCount[0])
		}
		if err := a.HeadlessPointer("release", dx, dy); err != nil {
			t.Fatal(err)
		}
		_, source, target, all, ok := v.TakeInventoryPackMove()
		if !ok || source != 0 || target != 1 || all != whole {
			t.Fatalf("request=%d,%d,%v,%v", source, target, all, ok)
		}
		if _, _, _, _, ok := v.TakeInventoryPackMove(); ok {
			t.Fatal("request was not drained")
		}
	}
}
