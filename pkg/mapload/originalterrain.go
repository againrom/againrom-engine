package mapload

import (
	"fmt"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// OriginalTerrainPlanes constructs the raw, fixed-stride original terrain,
// not the reduced native passability grid. TERR-PASS-049/050 fix the fills,
// ordered ingest and border stores. This is the constructor baseline only;
// saved overlays and later object callbacks belong to the caller.
func OriginalTerrainPlanes(m *alm.Map, costs [11]byte) (*sim.SavedCellPlanes, error) {
	return OriginalTerrainPlanesWith(m, costs, nil)
}

// OriginalTerrainPlanesWith is OriginalTerrainPlanes with the land kinds of
// the mod groups in groups: a mod group's cell takes its row's class, cost
// and water block (DIV-4413).
func OriginalTerrainPlanesWith(m *alm.Map, costs [11]byte, groups *mod.TerrainData) (*sim.SavedCellPlanes, error) {
	if m == nil || m.Width < alm.MinSide || m.Width > alm.MaxSide || m.Height < alm.MinSide || m.Height > alm.MaxSide {
		return nil, fmt.Errorf("original terrain requires dimensions in %d..%d", alm.MinSide, alm.MaxSide)
	}
	n := m.Width * m.Height
	if len(m.Tiles) != n || len(m.Altitudes) != n || len(m.Overlay) != n || costs[0] != 255 {
		return nil, fmt.Errorf("original terrain has incomplete planes or invalid reject cost")
	}
	p := &sim.SavedCellPlanes{Costs: costs}
	for i := range p.Cost {
		p.Cost[i] = 1
	}
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			i, cell := y*m.Width+x, y*256+x
			word := m.Tiles[i]
			index := word & alm.TileIndexMask
			_, modGroup := modGroupRow(word, groups)
			// These reachable pairs were never initialized by ROM1. Rejecting
			// the producer is explicit; assigning our native fallback is not.
			if !modGroup && index&0x300 != 0x200 && index&15 < 14 && (index>>6)&15 >= 13 {
				return nil, fmt.Errorf("original terrain cell %04x uses an uninitialized terrain pair", cell)
			}
			_, cost := classifyCosts(word, costs, groups)
			p.Cost[cell], p.Height[cell] = cost, m.Altitudes[i]
			p.Static[cell] = cellArms(word, m.Overlay[i], x, y, m.Width, m.Height, groups).static()
		}
	}
	if m.Width != m.Height {
		// A non-square map's border also covers the frame of the whole
		// 256-cell stride, past the map's own extent.
		for row := 0; row < 256; row++ {
			for col := 0; col < 256; col++ {
				if row < borderDepth || row >= 256-borderDepth || col < borderDepth || col >= 256-borderDepth {
					p.Static[row*256+col] = staticBorder
				}
			}
		}
	}
	p.Dynamic = p.Static
	return p, nil
}
