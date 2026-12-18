package game

import (
	"image"
	"os"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// A mod with water groups that meet land (Swamp, Green water), the install's
// water (Swamp to water) and each other (Green to swamp) paints one corner
// rule on one map: a Swamp patch in a lake is ringed by its joint with no
// Land between it and the water, even where it reaches the lake's shore; a
// Swamp patch on land meets it with its shore; Green water in the Swamp meets
// it with its joint; no corner is hard; and the terrain list offers the two
// joint rows' groups never.
func TestModWaterJointsAndShoresShareOneMap(t *testing.T) {
	src, err := os.ReadFile("testdata/modwaterjoint-terrain.toml")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := mod.ParseTerrain("water", mod.TerrainFile, src)
	if err != nil {
		t.Fatal(err)
	}
	table := &mapload.Table{}
	table.Mods.Terrain = rows
	blends := groupBlends(table)
	doc, err := alm.NewMap(alm.DefaultNewMap())
	if err != nil {
		t.Fatal(err)
	}
	ed, err := mapedit.New(doc.Write())
	if err != nil {
		t.Fatal(err)
	}
	paint := func(value, radius, x, y int) {
		t.Helper()
		op := ui.BrushStroke{Plane: ui.BrushPlaneTerrain, Value: value, Radius: radius, Shape: ui.BrushSquare, Cells: []image.Point{{X: x, Y: y}}}
		if _, err := paintStroke(ed, op, table); err != nil {
			t.Fatal(err)
		}
	}
	const swamp, green = 14, 13
	paint(int(mapedit.ClassWater), 8, 30, 30)   // a lake, x 22 to 38
	paint(mapedit.GroupBrush(swamp), 2, 28, 30) // in the lake
	paint(mapedit.GroupBrush(green), 0, 28, 30) // water inside the swamp
	paint(mapedit.GroupBrush(swamp), 2, 36, 30) // at the lake's shore
	paint(mapedit.GroupBrush(swamp), 2, 30, 46) // on land
	m, err := ed.Map()
	if err != nil {
		t.Fatal(err)
	}
	w := int(m.Width)
	corners := func(x, y int) [4]uint8 {
		q, _ := mapedit.WordCorners(m.Tiles[y*w+x], mapload.TileClass, blends...)
		return q
	}
	groups := map[int]int{}
	for y := 10; y < 54; y++ {
		for x := 10; x < 50; x++ {
			groups[alm.TileGroup(m.Tiles[y*w+x])]++
			if mapedit.HardCorner(m.Tiles, w, x, y, mapload.TileClass, blends...) {
				t.Errorf("hard corner at (%d,%d)", x, y)
			}
		}
	}
	if groups[15] == 0 || groups[16] == 0 {
		t.Errorf("joints of Swamp to water %d, Green to swamp %d cells", groups[15], groups[16])
	}
	land := false
	for y := 40; y < 52; y++ {
		for x := 24; x < 36; x++ {
			if q := corners(x, y); alm.TileGroup(m.Tiles[y*w+x]) == swamp && slices.Contains(q[:], mapedit.ClassLand) {
				land = true
			}
		}
	}
	if !land {
		t.Error("the Swamp patch on land has no shore to Land")
	}
	// Along the water sides of both lake patches no corner is Land.
	for _, r := range []image.Rectangle{image.Rect(25, 27, 32, 34), image.Rect(33, 26, 39, 27), image.Rect(33, 33, 39, 35)} {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if q := corners(x, y); slices.Contains(q[:], mapedit.ClassLand) {
					t.Errorf("cell (%d,%d) in the lake shows Land %v", x, y, q)
				}
			}
		}
	}
	for _, r := range modBrushTerrains(table, nil, func(s string) string { return s }) {
		if g, _ := mapedit.BrushGroup(r.Class); g == 15 || g == 16 {
			t.Errorf("the terrain list offers joint group %d", g)
		}
	}
}
