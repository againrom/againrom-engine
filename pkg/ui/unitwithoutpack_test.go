package ui

import (
	"image"
	"image/color"
	"testing"
)

// Selecting a unit without a pack of its own ends the drag of the hero shown
// before, by the game's own rule for the held item, and closes the strip. The hero selected again has his pack at its scroll place.
func TestAUnitWithoutAPackEmptiesTheStrip(t *testing.T) {
	for _, front := range []bool{true, false} {
		a := inventoryTestApp(t)
		v := a.flow.viewer
		v.SetFont(panelFont())
		layoutViewport(v, MenuWindowW, MenuWindowH)
		v.missionScreen.HeldItemToFront = front
		v.SetEntities([]MapEntity{{ID: 5, Cell: image.Pt(1, 1), Life: LifeAlive}, {ID: 6, Cell: image.Pt(2, 1), Life: LifeAlive}})
		v.sel = selection{5}
		pics := make([]*image.RGBA, 40)
		for i := range pics {
			pics[i] = solidPic(8, 8, color.RGBA{R: 255, A: 255})
		}
		hero := packOf(5, pics...)
		hero.PackPurse = make([]bool, len(pics))
		hero.PackPurse[0] = true
		hero.PackKeys = make([]string, len(pics))
		hero.PackKeys[3] = "armour"
		v.SetInventorySubject(hero)
		v.SetQuickSpells(&ShortcutSlots{{Item: "armour"}})
		if !v.ScrollPack(1) {
			t.Fatal("the pack does not scroll")
		}
		send := func(action string, x, y int) {
			t.Helper()
			if err := a.HeadlessPointer(action, x, y); err != nil {
				t.Fatal(err)
			}
		}
		x, y := packCellCenter(t, v, 2)
		box, ok := v.dollBox()
		if !ok {
			t.Fatal("no figure box")
		}
		fx, fy := figureCenter(box)
		send("press", x, y)
		send("move", x+4*TapSlop, y)
		if !v.dragActive {
			t.Fatal("no drag before the hire is selected")
		}

		v.sel = selection{6}
		v.SetInventorySubject(InventorySubject{ID: 6, NoPack: true})
		owner, source, target, _, moved := v.TakeInventoryPackMove()
		if v.dragActive || moved != front || moved && (owner != 5 || source != 3 || target != 0) {
			t.Errorf("front %v: still dragged %v, request %d: %d to %d (%v)", front, v.dragActive, owner, source, target, moved)
		}
		send("release", fx, fy)

		for _, sel := range []selection{{6}, {6, 5}, {5, 6}, {}} {
			v.sel = sel
			if _, _, ok := v.packBar(); ok {
				t.Errorf("%v: the strip has cells", sel)
			}
			if _, ok := v.inventoryPackCellAt(x, y); ok {
				t.Errorf("%v: a cell names an item", sel)
			}
			if _, ok := v.hoveredItemInfoAt(x, y); ok {
				t.Errorf("%v: the strip shows an item's text", sel)
			}
			if v.ScrollPack(1) {
				t.Errorf("%v: the strip scrolls", sel)
			}
			for i := 0; i < 2; i++ {
				send("press", x, y)
				send("release", x, y)
			}
			if err := a.HeadlessKey("f4"); err != nil {
				t.Fatal(err)
			}
			if _, ok := v.TakeInventoryEquip(); ok {
				t.Errorf("%v: something was worn", sel)
			}
			if _, _, _, _, ok := v.TakeInventoryDrop(); ok {
				t.Errorf("%v: something was dropped", sel)
			}
			if _, _, _, _, ok := v.TakeInventoryPackMove(); ok {
				t.Errorf("%v: something was moved", sel)
			}
			if _, ok := v.TakeInventoryUnequip(); ok {
				t.Errorf("%v: something was taken off", sel)
			}
		}

		v.sel = selection{5}
		v.SetInventorySubject(hero)
		if v.packScroll != 1 {
			t.Errorf("the hero's scroll place is %d after his return, want 1", v.packScroll)
		}
		if i, ok := v.inventoryPackCellAt(x, y); !ok || i != 3 {
			t.Errorf("the hero's cell names %d (%v), want 3", i, ok)
		}
	}
}
