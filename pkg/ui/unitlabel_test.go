package ui

import (
	"image"
	"testing"

	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
)

// A label holds a name line over a clan line in its ink, without a shadow,
// centred one empty row over the health bar of a small and of a large unit;
// a label with no slot, a dead unit and a cleared list place nothing.
func TestUnitLabelSlotsSitOverTheHealthBarOfSmallAndLargeUnits(t *testing.T) {
	v := litViewer(t)
	large := &terrain.UnitClass{Width: 160, Height: 160, CenterX: 80, CenterY: 80, TileSize: 3,
		Selection: image.Rect(32, 32, 128, 128)}
	units := []MapEntity{
		{ID: 1, Cell: image.Pt(6, 6), Life: LifeAlive, HP: 9, MaxHP: 9},
		{ID: 2, Cell: image.Pt(10, 9), TokenSize: 3, Art: large, Life: LifeAlive, HP: 9, MaxHP: 9},
		{ID: 3, Cell: image.Pt(3, 3), Life: LifeAlive, HP: 9, MaxHP: 9},
		{ID: 4, Cell: image.Pt(4, 8), Life: LifeDead, HP: 0, MaxHP: 9},
	}
	v.SetEntities(units)
	v.SetUnitLabels([]UnitLabel{
		{ID: 1, Name: "NAME", Clan: "CLAN", Ink: UnitLabelBlue},
		{ID: 2, Name: "GOAL", Clan: "QUESTS", Ink: UnitLabelPink},
		{ID: 3, Ink: UnitLabelPink},
		{ID: 4, Name: "GOAL", Clan: "QUESTS", Ink: UnitLabelPink},
	})
	if got := v.UnitLabels(); len(got) != 3 || got[0].ID != 1 || got[1].ID != 2 || got[2].ID != 4 {
		t.Fatalf("held labels %+v, want units 1, 2 and 4 (no slot holds none)", got)
	}
	placed := v.unitLabelPlacements()
	if len(placed) != 2 {
		t.Fatalf("%d labels placed, want the two living units'", len(placed))
	}
	twoLines := unitLabelPitch + v.font.Height()
	var above [2]int
	for i, u := range units[:2] {
		p, ink := placed[i], v.unitLabels[i].Ink
		b := p.Pic.Bounds()
		if b.Dy() != twoLines {
			t.Errorf("unit %d label is %d rows, want two lines of %d", u.ID, b.Dy(), twoLines)
		}
		painted := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				switch c := p.Pic.RGBAAt(x, y); {
				case c == ink:
					painted++
				case c.A != 0:
					t.Fatalf("unit %d label holds %v beside its ink %v", u.ID, c, ink)
				}
			}
		}
		if painted == 0 {
			t.Errorf("unit %d label paints nothing", u.ID)
		}
		shift := v.entityShift(u)
		bar, _ := terrain.StatusBarRect(terrain.HealthBar, u.Cell.X, u.Cell.Y, numeralGrid, numeralGrid, u.Art)
		top := image.Pt(bar.Min.X+bar.Dx()/2, bar.Min.Y).Add(shift)
		r, _ := v.placeArm(u.Cell, image.Rectangle{Min: top, Max: top.Add(image.Pt(1, 1))})
		if want := image.Pt(int(r.X)-b.Dx()/2, int(r.Y)-unitLabelRise-unitLabelPitch); p.At != want {
			t.Errorf("unit %d label at %v, want %v (centred, its lower row 15 over the bar's top)", u.ID, p.At, want)
		}
		mid := image.Pt(0, u.Cell.Y*terrain.CellSize+terrain.CellSize/2).Add(shift)
		centre, _ := v.placeArm(u.Cell, image.Rectangle{Min: mid, Max: mid.Add(image.Pt(1, 1))})
		above[i] = int(centre.Y) - p.At.Y
	}
	if above[1] <= above[0] {
		t.Errorf("the large unit's label stands %d over its cell, the small one's %d; want it higher", above[1], above[0])
	}
	small := &text.Font{Spacing: 1, Glyphs: make([]text.Glyph, 224)}
	for k := range small.Glyphs {
		small.Glyphs[k] = text.Glyph{Width: 3, Height: 4, Pixels: make([]text.Pixel, 12), Advance: 3}
		small.Glyphs[k].Pixels[k%12] = text.Pixel{Level: text.MaxLevel, Painted: true}
	}
	v.SetLabelFont(small)
	if got := v.unitLabelPlacements()[0].Pic.Bounds().Dy(); got != unitLabelPitch+small.Height() {
		t.Errorf("label is %d rows with a label font, want two lines of %d", got, small.Height())
	}
	v.SetGraphicsOptions(GraphicsOptions{HideNames: true})
	if got, placed := v.UnitLabels(), v.unitLabelPlacements(); len(got) != 3 || len(placed) != 0 {
		t.Fatalf("with the names off the view holds %d labels and places %d, want 3 and none", len(got), len(placed))
	}
	v.SetGraphicsOptions(GraphicsOptions{})
	v.SetUnitLabels(nil)
	if got, placed := v.UnitLabels(), v.unitLabelPlacements(); len(got) != 0 || len(placed) != 0 {
		t.Fatalf("a cleared list holds %+v and places %d", got, len(placed))
	}
}
