package ui

import (
	"fmt"
	"image"
)

// terrainVariantCols is the most tiles a row of the variants grid holds; a
// terrain with more wraps them onto rows of its own group.
const terrainVariantCols = 8

// terrainVariantRows is the most rows of the variants grid the list popup
// keeps room for; the grid scrolls past them.
const terrainVariantRows = 4

// terrainVariantShape is the variants grid's columns and the rows each of
// its two groups takes for n variants.
func terrainVariantShape(n int) (cols, rows int) {
	cols = min(n, terrainVariantCols)
	return cols, (n + cols - 1) / cols
}

// terrainVariantGridSpec is the Terrain window's variants as popup data: the
// chosen terrain's look-alike tiles in two groups, each from a row of its
// own headed in the label column, a short last row filled with inert cells.
// A press in the first group paints with that variant, drawn pressed while
// it is the fill; a press in the second marks or unmarks it for the random
// fill, drawn ticked while marked. None for a terrain with one tile.
func (e *MapEditor) terrainVariantGridSpec() (*popupGrid, bool) {
	n := e.brushVariants()
	class, ok := e.brushTerrainClass()
	if e.shownBrush().grid != brushGridVariants || n < 2 || !ok {
		return nil, false
	}
	fill := e.brushFill()
	cols, rows := terrainVariantShape(n)
	g := &popupGrid{Top: e.brush.variantTop, TopAt: &e.brush.variantTop, Act: e.terrainVariantPress, Cols: cols, LeastRows: 1}
	for group, head := range []string{"editor.brush.variants.pick", "editor.brush.variants.random"} {
		for r := range rows {
			if r == 0 {
				g.RowHeads = append(g.RowHeads, e.word(head))
			} else {
				g.RowHeads = append(g.RowHeads, "")
			}
		}
		for v := range rows * cols {
			if v >= n {
				g.Cells = append(g.Cells, popupGridCell{Inert: true})
				continue
			}
			cell := popupGridCell{Icon: e.variantIcon(class, v), Tip: fmt.Sprintf(e.word(head+".tip"), v+1, n)}
			if group == 0 {
				cell.Pressed = fill.Mode == BrushFillVariant && fill.Variant == v
			} else {
				cell.Ticked = e.brush.pools[class]>>v&1 == 1
			}
			g.Cells = append(g.Cells, cell)
		}
	}
	return g, true
}

// terrainVariantGridHeight is the room the variants grid takes in the list
// popup, 0 when it does not show.
func (e *MapEditor) terrainVariantGridHeight() int {
	if g, ok := e.terrainVariantGridSpec(); ok {
		g.Rows = min(len(g.RowHeads), terrainVariantRows)
		return g.height()
	}
	return 0
}

// terrainVariantPress is a press on variants grid cell k: in the first group
// the fill becomes that variant; in the second the variant is marked or
// unmarked for the chosen terrain's random fill, and the fill becomes random.
func (e *MapEditor) terrainVariantPress(k int) {
	n := e.brushVariants()
	class, ok := e.brushTerrainClass()
	if !ok || n < 2 || k < 0 {
		return
	}
	cols, rows := terrainVariantShape(n)
	group, v := k/(rows*cols), k%(rows*cols)
	switch {
	case group > 1 || v >= n:
		return
	case group == 0:
		e.brush.fill, e.brush.fillSet = BrushFill{Mode: BrushFillVariant, Variant: v}, true
		return
	}
	if e.brush.pools == nil {
		e.brush.pools = map[int]uint64{}
	}
	e.brush.pools[class] ^= 1 << v
	e.brush.fill, e.brush.fillSet = BrushFill{Mode: BrushFillRandom}, true
}

// variantIcon is the host's picture of variant v of terrain class, read once
// for the shown map.
func (e *MapEditor) variantIcon(class, v int) *image.RGBA {
	key := [2]int{class, v}
	if pic, ok := e.brush.variantIcons[key]; ok {
		return pic
	}
	h, ok := Seam[InspectionBrushFill](e.brushHost())
	if !ok {
		return nil
	}
	pic := h.BrushVariantSwatch(class, BrushFill{Mode: BrushFillVariant, Variant: v})
	if e.brush.variantIcons == nil {
		e.brush.variantIcons = map[[2]int]*image.RGBA{}
	}
	e.brush.variantIcons[key] = pic
	return pic
}
