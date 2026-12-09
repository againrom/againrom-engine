package game

import (
	"image"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// fillTiles paints one wide grass stroke through the window's own stroke
// route and returns the saved bytes and the tile plane.
func fillTiles(t *testing.T, fill ui.BrushFill) ([]byte, []uint16) {
	t.Helper()
	m, err := mapedit.NewMap(alm.NewMapSpec{Width: 40, Height: 40, Tile: 0x14, Altitude: 64})
	if err != nil {
		t.Fatal(err)
	}
	op := ui.BrushStroke{Plane: ui.BrushPlaneTerrain, Value: int(mapedit.ClassGrass), Radius: 8, Shape: ui.BrushSquare, Fill: fill,
		Cells: []image.Point{{X: 20, Y: 20}}}
	if _, err := paintStroke(m, op, nil); err != nil {
		t.Fatal(err)
	}
	f, err := alm.Open(m.Bytes())
	if err != nil {
		t.Fatalf("the saved map does not load back: %v", err)
	}
	return m.Bytes(), f.Tiles
}

// A random fill draws a fresh seed for each stroke: two identical strokes
// over one area give different interiors, while the edge words stay those of
// the pattern. A fixed variant gives the same interior every time, and the
// pattern is the loss control that does not change between strokes.
func TestRandomFillIsFreshPerStrokeAndKeepsEdges(t *testing.T) {
	vars := mapedit.Variants(mapedit.ClassGrass)
	inside := func(w uint16) bool { return slices.Contains(vars, w) }

	_, pat := fillTiles(t, ui.BrushFill{})
	_, pat2 := fillTiles(t, ui.BrushFill{})
	if !slices.Equal(pat, pat2) {
		t.Fatal("the pattern changed between two identical strokes")
	}
	a, ta := fillTiles(t, ui.BrushFill{Mode: ui.BrushFillRandom})
	b, tb := fillTiles(t, ui.BrushFill{Mode: ui.BrushFillRandom})
	if slices.Equal(a, b) || slices.Equal(ta, tb) {
		t.Fatal("two random strokes over one area gave one interior")
	}
	for name, got := range map[string][]uint16{"first": ta, "second": tb} {
		for i := range pat {
			switch {
			case inside(pat[i]) != inside(got[i]):
				t.Fatalf("%s stroke: cell %d changes between interior and edge", name, i)
			case !inside(pat[i]) && pat[i] != got[i]:
				t.Fatalf("%s stroke: edge cell %d is %#x, the pattern wrote %#x", name, i, got[i], pat[i])
			}
		}
	}
	// A random fill limited to variants 2 and 5 lays both of them and no other.
	_, pooled := fillTiles(t, ui.BrushFill{Mode: ui.BrushFillRandom, Pool: 1<<2 | 1<<5})
	laid := map[uint16]bool{}
	for i, w := range pooled {
		if inside(w) && w != vars[2] && w != vars[5] {
			t.Fatalf("pooled stroke: cell %d is %#x, not variant 2 or 5", i, w)
		}
		laid[w] = laid[w] || inside(w)
	}
	if !laid[vars[2]] || !laid[vars[5]] {
		t.Fatal("a pool of two variants laid only one")
	}
	_, f1 := fillTiles(t, ui.BrushFill{Mode: ui.BrushFillVariant, Variant: 3})
	_, f2 := fillTiles(t, ui.BrushFill{Mode: ui.BrushFillVariant, Variant: 3})
	if !slices.Equal(f1, f2) {
		t.Fatal("a fixed variant gave two interiors")
	}
	for i, w := range f1 {
		if inside(w) && w != vars[3] {
			t.Fatalf("cell %d is %#x, not variant 3 %#x", i, w, vars[3])
		}
	}
	// The preview's word is the word a stroke paints at the centre cell, for
	// two different variants.
	for _, v := range []int{1, 3} {
		fill := ui.BrushFill{Mode: ui.BrushFillVariant, Variant: v}
		_, tiles := fillTiles(t, fill)
		b, _ := terrainFillBrush(nil, int(mapedit.ClassGrass), fill)
		if w, ok := b.FillWord(20, 20); !ok || w != tiles[20*40+20] || w != vars[v] {
			t.Fatalf("variant %d: preview word %#x, stroke painted %#x, want %#x", v, w, tiles[20*40+20], vars[v])
		}
	}
}

// With the seed seam fixed, one seed gives one interior.
func TestRandomFillSeedSeam(t *testing.T) {
	old := strokeSeed
	defer func() { strokeSeed = old }()
	strokeSeed = func() uint64 { return 5 }
	a, _ := fillTiles(t, ui.BrushFill{Mode: ui.BrushFillRandom})
	b, _ := fillTiles(t, ui.BrushFill{Mode: ui.BrushFillRandom})
	if !slices.Equal(a, b) {
		t.Fatal("one seed gave two interiors")
	}
	strokeSeed = func() uint64 { return 6 }
	c, _ := fillTiles(t, ui.BrushFill{Mode: ui.BrushFillRandom})
	if slices.Equal(a, c) {
		t.Fatal("two seeds gave one interior")
	}
}

// Under the Only water mask a terrain stroke paints only the cells whose
// ground is water, the game's or a mod group of the water kind, for a
// corner-rule ground and a whole-cell mod ground alike; any other cell
// changes only where it shares a corner with a painted cell. The same
// strokes without the mask are the control that paints the land.
func TestOnlyWaterStrokeReplacesOnlyWater(t *testing.T) {
	table := &mapload.Table{}
	table.Mods.Terrain = mod.TerrainData{Groups: []mod.TerrainGroup{
		{Group: 14, Class: mapedit.ClassWater, Name: "Ice", Frames: [4]int{2}},
		{Group: 15, Class: mapedit.ClassGrass, Name: "Moss", Frames: [4]int{2}},
	}}
	const w = 40
	paint := func(m *mapedit.Editor, value, radius int, mask ui.BrushMask) []uint16 {
		t.Helper()
		op := ui.BrushStroke{Plane: ui.BrushPlaneTerrain, Value: value, Radius: radius, Shape: ui.BrushSquare, Mask: mask,
			Cells: []image.Point{{X: 20, Y: 20}}}
		if _, err := paintStroke(m, op, table); err != nil {
			t.Fatal(err)
		}
		doc, err := m.Map()
		if err != nil {
			t.Fatal(err)
		}
		return doc.Tiles
	}
	lake := func() (*mapedit.Editor, []uint16) {
		m, err := mapedit.NewMap(alm.NewMapSpec{Width: w, Height: w, Tile: 0x14, Altitude: 64})
		if err != nil {
			t.Fatal(err)
		}
		paint(m, int(mapedit.ClassWater), 5, ui.BrushMaskAll)
		return m, paint(m, mapedit.GroupBrush(14), 0, ui.BrushMaskAll)
	}
	in := func(i int) bool { return i%w >= 12 && i%w <= 28 && i/w >= 12 && i/w <= 28 }
	water := func(word uint16) bool { return table.TileClass(word) == mapedit.ClassWater }
	nearWater := func(old []uint16, i int) bool {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if j := i + dy*w + dx; in(j) && water(old[j]) {
					return true
				}
			}
		}
		return false
	}
	for _, value := range []int{int(mapedit.ClassGrass), mapedit.GroupBrush(15)} {
		m, old := lake()
		if alm.TileGroup(old[20*w+20]) != 14 || !water(old[20*w+20]) || water(old[12*w+12]) {
			t.Fatalf("the lake's centre is %#x, its corner %#x", old[20*w+20], old[12*w+12])
		}
		next := paint(m, value, 8, ui.BrushMaskWater)
		for i := range old {
			switch {
			case in(i) && water(old[i]) && (water(next[i]) || table.TileClass(next[i]) != mapedit.ClassGrass):
				t.Fatalf("value %#x: water cell %d is %#x after the stroke", value, i, next[i])
			case old[i] != next[i] && !water(old[i]) && (value != int(mapedit.ClassGrass) || !nearWater(old, i)):
				t.Fatalf("value %#x: dry cell %d changed from %#x to %#x", value, i, old[i], next[i])
			}
		}
		m, old = lake()
		if next = paint(m, value, 8, ui.BrushMaskAll); next[12*w+12] == old[12*w+12] {
			t.Fatalf("value %#x: the unmasked stroke left the dry corner", value)
		}
	}
}
