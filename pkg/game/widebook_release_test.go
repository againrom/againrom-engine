package game

import (
	"image"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// On the install, a mod's 28-position book draws 14 columns from the
// installed atlas: each known spell's installed cell at its position, the
// spell moved to position 28 with its installed picture, and a press there
// arms it.
func TestReleaseAModBookOf28PositionsDrawsTheInstalledCellsInFourteenColumns(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	plain, _ := spellbookMissionApp(t)
	caster, ok := plain.live.entity(0)
	ground := plain.live.spells().BookRows
	moved, from := uint16(0), -1
	for i, id := range ground {
		if id != 0 && caster.KnownSpells&(1<<id) != 0 {
			moved, from = id, i
			break
		}
	}
	if !ok || moved == 0 {
		t.Fatalf("mission %d's mage knows no spell of the book", spellbookMission)
	}
	f, a := spellbookMissionApp(t, func(f *FrontEnd) {
		if err := f.SetModSpells(wideBookMod(t, rules.SpellGameFirst, moved)); err != nil {
			t.Fatal(err)
		}
	})
	live := f.live
	spellbookShow(t, a, live, 0)
	if _, _, err := a.HeadlessSpellPoint(uint32(moved)); err != nil {
		if err := a.HeadlessKey("book"); err != nil {
			t.Fatal(err)
		}
	}
	x, y, err := a.HeadlessSpellPoint(uint32(moved))
	if err != nil || x != 672 {
		t.Fatalf("spell %d at position 28 stands at x %d (%v), want the 14th column's 672", moved, x, err)
	}
	hud, _, err := a.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartBottomHUD})
	if err != nil {
		t.Fatal(err)
	}
	atlas := f.BottomHUDArt.Value().Book.Bounds().Min
	same := func(wide, native int) bool {
		at := image.Pt(160+38*(wide%14), 6+38*(wide/14))
		src := atlas.Add(image.Pt(6+38*(native%12), 6+38*(native/12)))
		for dy := range 36 {
			for dx := range 36 {
				if hud.RGBAAt(at.X+dx, at.Y+dy) != f.BottomHUDArt.Value().Book.RGBAAt(src.X+dx, src.Y+dy) {
					return false
				}
			}
		}
		return true
	}
	for i, id := range ground {
		if i != from && id != 0 && caster.KnownSpells&(1<<id) != 0 && !same(i, i) {
			t.Errorf("position %d of known spell %d is not its installed cell", i+1, id)
		}
	}
	if !same(27, from) {
		t.Errorf("position 28 does not draw spell %d's installed cell", moved)
	}
	for _, edge := range []string{"press", "release"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	if _, current, armed := live.view.QuickSpellState(); current != uint32(moved) || !armed {
		t.Fatalf("the press on position 28 made spell %d current, armed %v", current, armed)
	}
}
