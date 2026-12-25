package ui

import (
	"image"
	"maps"
	"slices"

	"againrom/pkg/render/terrain"
)

// sceneryBurnTicks is how long the flame stands over a tree a fire reaches and
// scenerySteamTicks how long steam rises there on moving ground, in both games
// (R2-ENGINE-5525, R2-ENGINE-5904).
const (
	sceneryBurnTicks  = 22
	scenerySteamTicks = 18
)

// SetScorchedCellsAt seeds a cold scene without replaying old fires. A newly
// scorched tree shows its dead form from the first frame, under a flame that
// follows the simulation tick, so pause and game speed also govern it
// (R2-ENGINE-5904).
func (v *Viewer) SetScorchedCellsAt(cells []uint16, tick uint64) {
	if !v.scorchInitialized || tick < v.scorchTick {
		v.scorchInitialized = true
		v.scorchTick = tick
		v.scorchHistory = slices.Clone(cells)
		v.burningScenery = nil
		v.SetScorchedCells(cells)
		return
	}
	if slices.Equal(cells, v.scorchHistory) && len(v.burningScenery) == 0 {
		v.scorchTick = tick
		return
	}
	old := make(map[uint16]bool, len(v.scorchHistory))
	for _, cell := range v.scorchHistory {
		old[cell] = true
	}
	burning := make(map[uint16]uint64)
	for _, cell := range cells {
		if !old[cell] && v.destructibleScenery(cell) {
			burning[cell] = tick
		}
	}
	// A cell a burst lit burns on as the ground under it turns black.
	for cell, born := range v.burningScenery {
		if delete(burning, cell); tick-born < sceneryBurnTicks {
			burning[cell] = born
		}
	}
	v.scorchTick, v.scorchHistory, v.burningScenery = tick, slices.Clone(cells), burning
	v.SetScorchedCells(cells)
}

// BurnCellsAt lights the cells a burst marks: a tree that is not burnt yet,
// and water (MAGIC-948). A cell that burns already starts again.
func (v *Viewer) BurnCellsAt(cells []uint16, tick uint64) {
	for _, cell := range cells {
		at := int(cell>>8)*v.grid.Width + int(cell&255)
		if int(cell&255) >= v.grid.Width || at >= len(v.baseTileWords) || at >= len(v.grid.Tiles) || terrain.IsImpassable(v.baseTileWords[at]) {
			continue
		}
		object := at < len(v.grid.Overlay) && v.grid.Overlay[at] != 0
		if object && terrain.IsImpassable(v.grid.Tiles[at]) || !v.movingGround(at) && !v.destructibleScenery(cell) {
			continue
		}
		if v.burningScenery == nil {
			v.burningScenery = make(map[uint16]uint64)
		}
		v.burningScenery[cell] = tick
	}
}

// movingGround reports water at the tile index at.
func (v *Viewer) movingGround(at int) bool {
	return terrain.IsWaterGroup(int(v.baseTileWords[at]&0x1fff) >> 6)
}

func (v *Viewer) destructibleScenery(cell uint16) bool {
	x, y := int(cell&255), int(cell>>8)
	if v.staticSet == nil || x >= v.grid.Width || y >= v.grid.Height {
		return false
	}
	i := y*v.grid.Width + x
	if i >= len(v.grid.Overlay) || i >= len(v.baseTileWords) || terrain.IsImpassable(v.baseTileWords[i]) {
		return false
	}
	c := v.staticSet.Classes[v.grid.Overlay[i]]
	return c != nil && c.Dead != nil
}

// BurningTree is one cell that still burns.
type BurningTree struct {
	Cell image.Point
	// Age is the ticks since the fire came.
	Age int
	// Flames says a flame stands there, over an object, and Steams that steam
	// rises there: moving ground early in the fire.
	Flames, Steams bool
}

// BurningScenery is the burning cells in packed-cell order. In the first game
// Dynamic lighting off draws no steam (MAGIC-273, MAGIC-948).
func (v *Viewer) BurningScenery() []BurningTree {
	var out []BurningTree
	for _, cell := range slices.Sorted(maps.Keys(v.burningScenery)) {
		at := image.Pt(int(cell&255), int(cell>>8))
		i, age := at.Y*v.grid.Width+at.X, int(v.scorchTick)-int(v.burningScenery[cell])
		out = append(out, BurningTree{Cell: at, Age: max(age, 0), Flames: i < len(v.grid.Overlay) && v.grid.Overlay[i] != 0,
			Steams: v.movingGround(i) && age < scenerySteamTicks &&
				(!v.graphics.DisableLighting || v.missionScreen.SteamUnlit)})
	}
	return out
}

// cellTexture is the ordinary GPU upload's source and cache identity. Bit13
// selects the keyed dirt overlay on land only (TERR-DIRT-017); water keeps its
// animated surface even when a burned object stands on the cell.
func (v *Viewer) cellTexture(word uint16, col, row int) (*image.Paletted, *image.Paletted, cacheKey) {
	ref := v.resolveCell(word, col, row)
	src := v.set.Slot(ref.Slot).SubCell(ref.Sub)
	key := cacheKey{slot: ref.Slot, sub: ref.Sub, tint: v.lightTint()}
	if src == nil {
		key.tint = [3]uint8{}
		return nil, nil, key
	}
	var dirt *image.Paletted
	if terrain.IsImpassable(word) && !ref.Water {
		sub := terrain.DirtSubCell(col, row)
		dirt = v.set.Dirt.SubCell(sub)
		if dirt != nil {
			key.dirt = uint8(sub + 1)
		}
	}
	return src, dirt, key
}

// SetScorchedCells projects the world's fire history without changing the map
// or simulation. Both terrain geometries read these same tile words and lists.
func (v *Viewer) SetScorchedCells(cells []uint16) {
	if slices.Equal(cells, v.scorchedCells) {
		return
	}
	v.scorchedCells = slices.Clone(cells)
	v.grid.Tiles = slices.Clone(v.baseTileWords)
	for _, key := range cells {
		x, y := int(key&255), int(key>>8)
		if x >= v.grid.Width || y >= v.grid.Height {
			continue
		}
		at := y*v.grid.Width + x
		v.grid.Tiles[at] |= terrain.ImpassableBit
	}
	v.staticsFlat, v.staticCounts, v.animFlat = terrain.StaticPlacements(v.grid, v.staticSet, nil, 0, v.staticAnimGate)
	if v.proj != nil {
		v.staticsDisplaced, _, v.animDisplaced = terrain.StaticPlacements(v.grid, v.staticSet, v.proj.AnchorHeight, v.proj.MinV, v.staticAnimGate)
	}
	v.planeOrder = terrain.PlaneOrder(v.structuresFlat, v.staticsFlat)
	v.ambientStatics = ambientStaticCells(v.grid, v.staticSet)
}

// ScorchedScenery reports the tile and sprite selection used by the viewer.
func (v *Viewer) ScorchedScenery() (ground, objects int) {
	for _, key := range v.scorchedCells {
		x, y := int(key&255), int(key>>8)
		if x < v.grid.Width && y < v.grid.Height && terrain.IsImpassable(v.tileWord(x, y)) && !terrain.ResolveWith(v.tileWord(x, y), v.grid.ModWater).Water {
			ground++
		}
	}
	for _, p := range v.staticsFlat {
		code := v.grid.Overlay[p.Cell.Y*v.grid.Width+p.Cell.X]
		if c := v.staticSet.Classes[code]; c != nil && c.Dead != nil && p.Class == c.Dead {
			objects++
		}
	}
	return ground, objects
}
