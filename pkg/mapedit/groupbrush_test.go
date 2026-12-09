package mapedit_test

import (
	"bytes"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
)

// A mod group's brush paints whole cells of its words; the mask names the
// group; a later terrain stroke beside it leaves its cells alone; the saved
// bytes reopen with the same words and mask.
func TestModGroupBrushPaintsWholeCellsAndSaves(t *testing.T) {
	ed, err := mapedit.New(brushMap(0x14, 40))
	if err != nil {
		t.Fatal(err)
	}
	snow := []uint16{13<<6 | 0x00, 13<<6 | 0x01, 13<<6 | 0x10}
	ice := []uint16{31<<6 | 0x21}
	paint := func(b mapedit.Brush, x, y int) {
		t.Helper()
		if _, err := ed.Paint(b, []mapedit.Cell{{X: x, Y: y}}, testClass); err != nil {
			t.Fatal(err)
		}
	}
	paint(mapedit.Brush{Plane: mapedit.PlaneTile, Value: mapedit.GroupBrush(13), Words: snow, Radius: 1, Shape: mapedit.BrushSquare}, 12, 12)
	paint(mapedit.Brush{Plane: mapedit.PlaneTile, Value: mapedit.GroupBrush(31), Words: ice}, 20, 20)
	before, _, _ := planes(t, ed.Bytes())
	paint(mapedit.Brush{Plane: mapedit.PlaneTile, Value: int(mapedit.ClassSand)}, 14, 12)
	tiles, _, mask := planes(t, ed.Bytes())
	for y := 11; y <= 13; y++ {
		for x := 11; x <= 13; x++ {
			w := tiles[y*brushSide+x]
			if !slices.Contains(snow, w) || w != before[y*brushSide+x] {
				t.Errorf("cell (%d,%d) = %#04x, want its snow word %#04x kept", x, y, w, before[y*brushSide+x])
			}
		}
	}
	if tiles[20*brushSide+20] != ice[0] {
		t.Errorf("ice cell %#04x", tiles[20*brushSide+20])
	}
	if mask&(1<<13) == 0 || mask&(1<<31) == 0 || mask != alm.TileGroupMask(tiles) {
		t.Errorf("mask %#x, want bits 13 and 31 (%#x)", mask, alm.TileGroupMask(tiles))
	}
	saved, err := ed.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	again, err := mapedit.New(saved)
	if err != nil {
		t.Fatal(err)
	}
	m, err := again.Map()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Tiles, tiles) || m.Meta.Bitmask != mask {
		t.Error("the reopened map's words or mask differ")
	}
	if _, err := ed.Paint(mapedit.Brush{Plane: mapedit.PlaneTile, Value: mapedit.GroupBrush(13), Words: ice}, []mapedit.Cell{{X: 5, Y: 5}}, testClass); err == nil {
		t.Error("a word of group 31 under group 13's brush was painted")
	}
	if g, ok := mapedit.BrushGroup(mapedit.GroupBrush(31)); !ok || g != 31 {
		t.Error("BrushGroup does not invert GroupBrush")
	}
	if _, ok := mapedit.BrushGroup(int(mapedit.ClassRoad)); ok {
		t.Error("a terrain class reads as a mod group")
	}
}

// Random terrain leaves every cell of a mod group as it is, whatever its
// group's low bits read as in the install's table, and draws the install's
// cells word for word as on a map without the mod cells.
func TestRandomTerrainKeepsModGroupCells(t *testing.T) {
	last := func(n int) int { return n - 1 }
	groups := []int{13, 16, 20, 24, 28, 31}
	paintMap := func(withMod bool) *mapedit.Editor {
		t.Helper()
		ed, err := mapedit.New(brushMap(0x14, 40))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ed.Paint(mapedit.Brush{Plane: mapedit.PlaneTile, Value: int(mapedit.ClassSand)}, []mapedit.Cell{{X: 4, Y: 18}}, testClass); err != nil {
			t.Fatal(err)
		}
		if !withMod {
			return ed
		}
		for n, g := range groups {
			words := []uint16{uint16(g<<6 | 0x00), uint16(g<<6 | 0x01), uint16(g<<6 | 0x10), uint16(g<<6 | 0x21)}
			b := mapedit.Brush{Plane: mapedit.PlaneTile, Value: mapedit.GroupBrush(g), Words: words}
			if _, err := ed.Paint(b, []mapedit.Cell{{X: 3 + 3*n, Y: 12}}, testClass); err != nil {
				t.Fatal(err)
			}
		}
		return ed
	}
	ed, twin := paintMap(true), paintMap(false)
	before, _, _ := planes(t, ed.Bytes())
	if _, err := ed.RandomizeTerrain(last, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := twin.RandomizeTerrain(last, nil); err != nil {
		t.Fatal(err)
	}
	after, _, _ := planes(t, ed.Bytes())
	base, _, _ := planes(t, twin.Bytes())
	for n, g := range groups {
		i := 12*brushSide + 3 + 3*n
		if alm.TileGroup(before[i]) != g || after[i] != before[i] {
			t.Errorf("group %d cell: before %#04x after %#04x", g, before[i], after[i])
		}
	}
	changed := false
	for i, w := range after {
		if alm.TileGroup(before[i]) >= alm.InstallTileGroups {
			continue
		}
		if w != base[i] {
			t.Errorf("install cell %d: %#04x, the map without mod cells gives %#04x", i, w, base[i])
		}
		changed = changed || w != before[i]
	}
	if sand := 18*brushSide + 4; !changed || after[sand] != base[sand] {
		t.Errorf("the install's cells were not drawn as without the mod cells (sand %#04x, want %#04x)", after[sand], base[sand])
	}
}

// A mod group that blends over Land paints by the corner rule: its centre
// cells show its class, Land lies between it and Grass or Sand, no corner on
// the map is hard, Random terrain draws its cells among words of the same
// corners, and an install stroke beside no mod cell writes the same bytes as
// with no blending group. Group 24's low ten bits read as water in the
// install's table; its cells are not water. A second-game map takes the same
// rule.
func TestBlendedModGroupPaintsByTheCornerRule(t *testing.T) {
	blends := []mapedit.GroupBlend{{Group: 24, Underlay: mapedit.ClassLand}}
	own := mapedit.GroupClass(24)
	ed, err := mapedit.New(brushMap(0x11, 40))
	if err != nil {
		t.Fatal(err)
	}
	paint := func(e *mapedit.Editor, b mapedit.Brush, x, y int) {
		t.Helper()
		if _, err := e.Paint(b, []mapedit.Cell{{X: x, Y: y}}, testClass); err != nil {
			t.Fatal(err)
		}
	}
	corners := func(w uint16) [4]uint8 {
		q, _ := mapedit.WordCorners(w, testClass, blends...)
		return q
	}
	holds := func(q [4]uint8, c uint8) bool { return q[0] == c || q[1] == c || q[2] == c || q[3] == c }
	check := func(stage string, other uint8) []uint16 {
		t.Helper()
		tiles, _, mask := planes(t, ed.Bytes())
		land := 0
		for i, w := range tiles {
			q := corners(w)
			if holds(q, own) && holds(q, other) {
				t.Errorf("%s: cell %d (%#04x) joins group 24 to class %d with no Land between", stage, i, w, other)
			}
			if holds(q, own) && holds(q, mapedit.ClassLand) {
				land++
			}
		}
		for py := 1; py < brushSide; py++ {
			for px := 1; px < brushSide; px++ {
				if mapedit.HardCorner(tiles, brushSide, px, py, testClass, blends...) {
					t.Errorf("%s: hard corner at (%d,%d)", stage, px, py)
				}
			}
		}
		if land == 0 || mask&(1<<24) == 0 {
			t.Errorf("%s: %d cells blend group 24 into Land, mask %#x", stage, land, mask)
		}
		return tiles
	}
	brush := mapedit.Brush{Plane: mapedit.PlaneTile, Value: mapedit.GroupBrush(24), Radius: 1, Shape: mapedit.BrushSquare, Blends: blends}
	paint(ed, brush, 12, 12)
	tiles := check("over grass", mapedit.ClassGrass)
	for y := 11; y <= 13; y++ {
		for x := 11; x <= 13; x++ {
			if w := tiles[y*brushSide+x]; alm.TileGroup(w) != 24 || corners(w) != [4]uint8{own, own, own, own} {
				t.Errorf("centre (%d,%d) = %#04x, corners %v", x, y, w, corners(w))
			}
		}
	}
	paint(ed, mapedit.Brush{Plane: mapedit.PlaneTile, Value: int(mapedit.ClassSand), Blends: blends}, 16, 12)
	before := check("sand beside", mapedit.ClassSand)

	if _, err := ed.RandomizeTerrain(func(n int) int { return n - 1 }, blends); err != nil {
		t.Fatal(err)
	}
	after, _, _ := planes(t, ed.Bytes())
	drawn := 0
	for i := range after {
		if corners(after[i]) != corners(before[i]) || alm.TileGroup(after[i]) != alm.TileGroup(before[i]) {
			t.Errorf("random terrain moved cell %d: %#04x to %#04x", i, before[i], after[i])
		}
		if alm.TileGroup(after[i]) == 24 && after[i] != before[i] {
			drawn++
		}
	}
	if drawn == 0 {
		t.Error("random terrain drew no group 24 cell among its look-alikes")
	}

	centre := mapedit.Variants(own)
	fill := brush
	fill.Radius, fill.Fill = 0, mapedit.Fill{Mode: mapedit.FillVariant, Variant: 2}
	paint(ed, fill, 4, 18)
	if got, _, _ := planes(t, ed.Bytes()); len(centre) != 7 || got[18*brushSide+4] != centre[2] {
		t.Errorf("variant 2 of %d centre words: %#04x", len(centre), got[18*brushSide+4])
	}
	if _, err := ed.Paint(mapedit.Brush{Plane: mapedit.PlaneTile, Value: mapedit.GroupBrush(24)}, []mapedit.Cell{{X: 4, Y: 18}}, testClass); err == nil {
		t.Error("a group brush with no words and no blend painted")
	}

	// A second-game map takes the same rule and adds no hard corner to the
	// ones its plane of 0 words holds; its Random terrain draws only inside
	// the map's band.
	second, err := mapedit.New(secondPlanesMap())
	if err != nil {
		t.Fatal(err)
	}
	m0, err := second.ViewCopy()
	if err != nil {
		t.Fatal(err)
	}
	paint(second, mapedit.Brush{Plane: mapedit.PlaneTile, Value: int(mapedit.ClassGrass), Radius: 6, Shape: mapedit.BrushSquare}, 12, 12)
	paint(second, brush, 12, 12)
	m2, err := second.Map()
	if err != nil {
		t.Fatal(err)
	}
	if corners(m2.Tiles[12*24+12]) != [4]uint8{own, own, own, own} {
		t.Errorf("second-game centre %#04x", m2.Tiles[12*24+12])
	}
	for py := 1; py < 24; py++ {
		for px := 1; px < 24; px++ {
			if mapedit.HardCorner(m2.Tiles, 24, px, py, testClass, blends...) && !mapedit.HardCorner(m0.Tiles, 24, px, py, testClass) {
				t.Errorf("second-game map: hard corner at (%d,%d)", px, py)
			}
		}
	}
	if _, err := second.RandomizeTerrain(func(n int) int { return n - 1 }, blends); err != nil {
		t.Fatal(err)
	}
	r2, err := second.Map()
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range r2.Tiles {
		was := m2.Tiles[i]
		if w != was && !inBand(i) || alm.TileGroup(was) == 24 && (alm.TileGroup(w) != 24 || corners(w) != corners(was)) {
			t.Errorf("second-game random terrain moved cell %d: %#04x to %#04x", i, m2.Tiles[i], w)
		}
	}

	plain, err := mapedit.New(brushMap(0x11, 40))
	if err != nil {
		t.Fatal(err)
	}
	blended, err := mapedit.New(brushMap(0x11, 40))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []uint8{mapedit.ClassMountain, mapedit.ClassWater, mapedit.ClassFlowers} {
		b := mapedit.Brush{Plane: mapedit.PlaneTile, Value: int(c), Radius: 2}
		paint(plain, b, 8+int(c), 12)
		b.Blends = blends
		paint(blended, b, 8+int(c), 12)
	}
	if !bytes.Equal(plain.Bytes(), blended.Bytes()) {
		t.Error("install strokes write other bytes when a mod group blends")
	}
}

// A mod water group with a shore over Land and joints with the install's
// water and with a second mod water paints by the one corner rule: its full
// cells and shore are its own group's words of the install's water layout,
// Land lies between it and Grass, the joints' groups join it to water and to
// the second water, no corner is hard, and Random terrain keeps every
// cell's corners. A joint that is not of a water group's shore is refused.
func TestModWaterGroupPaintsShoreAndJoints(t *testing.T) {
	blends := []mapedit.GroupBlend{
		{Group: 25, Underlay: mapedit.ClassLand, Water: true},
		{Group: 26, Underlay: mapedit.ClassWater, Water: true, Of: 25},
		{Group: 27, Underlay: mapedit.ClassLand, Water: true},
		{Group: 28, Underlay: mapedit.GroupClass(27), Water: true, Of: 25},
	}
	swamp, bog := mapedit.GroupClass(25), mapedit.GroupClass(27)
	spec := alm.DefaultNewMap()
	spec.Tile = 0x11
	doc, err := alm.NewMap(spec)
	if err != nil {
		t.Fatal(err)
	}
	ed, err := mapedit.New(doc.Write())
	if err != nil {
		t.Fatal(err)
	}
	paint := func(value, at, radius int) {
		t.Helper()
		b := mapedit.Brush{Plane: mapedit.PlaneTile, Value: value, Radius: radius, Shape: mapedit.BrushSquare, Blends: blends}
		if _, err := ed.Paint(b, []mapedit.Cell{{X: at, Y: at}}, testClass); err != nil {
			t.Fatal(err)
		}
	}
	tiles := func() ([]uint16, uint32) {
		t.Helper()
		m, err := ed.Map()
		if err != nil {
			t.Fatal(err)
		}
		return m.Tiles, m.Meta.Bitmask
	}
	// A lake holds the swamp and the swamp the bog, away from any Land; a
	// second swamp lies in Grass.
	paint(int(mapedit.ClassWater), 30, 7)
	paint(mapedit.GroupBrush(25), 30, 3)
	paint(mapedit.GroupBrush(27), 30, 1)
	paint(mapedit.GroupBrush(25), 55, 2)
	corners := func(w uint16) [4]uint8 {
		q, _ := mapedit.WordCorners(w, testClass, blends...)
		return q
	}
	shows := func(w uint16, a, b uint8) bool {
		q := corners(w)
		return slices.Contains(q[:], a) && slices.Contains(q[:], b) && !slices.ContainsFunc(q[:], func(c uint8) bool { return c != a && c != b })
	}
	side := alm.NewMapDefaultSide
	before, mask := tiles()
	joins := map[int]int{}
	for i, w := range before {
		g := alm.TileGroup(w)
		switch {
		case shows(w, swamp, mapedit.ClassGrass) || shows(w, bog, mapedit.ClassGrass):
			t.Errorf("cell %d (%#04x) joins a mod water to Grass with no Land between", i, w)
		case g == 25 && shows(w, swamp, mapedit.ClassLand), g == 26 && shows(w, swamp, mapedit.ClassWater), g == 28 && shows(w, swamp, bog):
			joins[g]++
		}
	}
	for py := 1; py < side; py++ {
		for px := 1; px < side; px++ {
			if mapedit.HardCorner(before, side, px, py, testClass, blends...) {
				t.Errorf("hard corner at (%d,%d)", px, py)
			}
		}
	}
	if joins[25] == 0 || joins[26] == 0 || joins[28] == 0 || mask&(1<<25|1<<26|1<<27|1<<28) != 1<<25|1<<26|1<<27|1<<28 {
		t.Errorf("shore, water and bog joints %v, mask %#x", joins, mask)
	}
	full, centre := mapedit.Variants(swamp, blends...), before[55*side+55]
	if len(full) != 6 || !slices.Contains(full, centre) || alm.TileGroup(full[0]) != 25 {
		t.Errorf("swamp centre %#04x, full cells %#04x", centre, full)
	}
	if _, err := ed.RandomizeTerrain(func(n int) int { return n - 1 }, blends); err != nil {
		t.Fatal(err)
	}
	after, _ := tiles()
	for i := range after {
		if corners(after[i]) != corners(before[i]) || alm.TileGroup(after[i]) != alm.TileGroup(before[i]) {
			t.Errorf("random terrain moved cell %d: %#04x to %#04x", i, before[i], after[i])
		}
	}
	for _, bad := range [][]mapedit.GroupBlend{
		{{Group: 24, Underlay: mapedit.ClassLand}, {Group: 26, Underlay: mapedit.ClassWater, Water: true, Of: 24}},
		{blends[0], blends[1], {Group: 29, Underlay: mapedit.ClassWater, Water: true, Of: 25}},
		{blends[0], {Group: 26, Underlay: mapedit.ClassLand, Water: true, Of: 25}},
	} {
		b := mapedit.Brush{Plane: mapedit.PlaneTile, Value: int(mapedit.ClassGrass), Blends: bad}
		if _, err := ed.Paint(b, []mapedit.Cell{{X: 40, Y: 40}}, testClass); err == nil {
			t.Errorf("blends %+v painted", bad)
		}
	}
	if _, err := ed.Paint(mapedit.Brush{Plane: mapedit.PlaneTile, Value: int(mapedit.ClassGrass), Blends: blends}, []mapedit.Cell{{X: 40, Y: 40}}, testClass); err != nil {
		t.Errorf("the good blends refuse a stroke: %v", err)
	}

	// Install strokes beside no mod cell write the same bytes with the water
	// groups' blends as with none.
	plain, err := mapedit.New(brushMap(0x11, 40))
	if err != nil {
		t.Fatal(err)
	}
	blended, err := mapedit.New(brushMap(0x11, 40))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []uint8{mapedit.ClassWater, mapedit.ClassSand, mapedit.ClassMountain} {
		b := mapedit.Brush{Plane: mapedit.PlaneTile, Value: int(c), Radius: 2}
		for _, e := range []*mapedit.Editor{plain, blended} {
			if _, err := e.Paint(b, []mapedit.Cell{{X: 8 + int(c), Y: 12}}, testClass); err != nil {
				t.Fatal(err)
			}
			b.Blends = blends
		}
	}
	if !bytes.Equal(plain.Bytes(), blended.Bytes()) {
		t.Error("install strokes write other bytes when a mod water group blends")
	}
}
