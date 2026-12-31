package sim

// CellPlaneStart names what a World's cell planes are built from.
//
// Base is the installed terrain's constructor planes (TERR-PASS-049/050) under
// the installed map.reg cost table; nil where no install exists, and then the
// planes start from zero bytes with no cost table. Overlay is the map's
// Overlay plane, row-major over the World's bounds.
//
// Document marks a start from a loaded SAV: its Block records overlay Static
// and Dynamic on the base (SAV-LOAD-057, TERR-PASS-053) and nothing else does.
// Without it the World's own modelled fields fold over the base.
type CellPlaneStart struct {
	Base     *SavedCellPlanes
	Overlay  []byte
	Document bool
	Blocks   []SavedActorBlock
}

// CellPlanes is the one builder of a World's cell planes. Fresh mission entry
// and the SAV imports build through it; it writes nothing into the World.
//
// At mission start each in-bounds cell takes Static's low three bits from the
// native grid (passable bits 0..1, the scenery bit 3 as bit 2), with bit 2 set
// as well where the map's raw domain value is 2 or the Overlay plane marks the
// cell; Dynamic's low three bits follow Static; Cost and Height are the native
// planes' bytes. Every other byte is the base's: the border
// stamp, the Overlay's Static 5 outside the low bits and the cost table.
func (w *World) CellPlanes(s CellPlaneStart) *SavedCellPlanes {
	planes := &SavedCellPlanes{}
	if s.Base != nil {
		*planes = *s.Base
	}
	if s.Document {
		for _, b := range s.Blocks {
			planes.Static[b.Cell], planes.Dynamic[b.Cell] = b.Static, b.Dyn
		}
		return planes
	}
	width := int(w.bounds.Width)
	for at, grid := range w.grid {
		key := uint16(at/width)<<8 | uint16(at%width)
		stat := cellTerrain(grid, at < len(s.Overlay) && s.Overlay[at] != 0)
		planes.Static[key] = planes.Static[key]&^7 | stat
		planes.Dynamic[key] = planes.Dynamic[key]&^7 | planes.Static[key]&7
		planes.Cost[key], planes.Height[key] = w.cost[at], w.height[at]
	}
	for i := range w.entities {
		w.markFelledClaim(planes, i)
	}
	return planes
}

func cellTerrain(grid byte, overlay bool) byte {
	stat := grid&3 | (grid&8)>>1
	if grid&2 != 0 || overlay {
		stat |= 4
	}
	return stat
}

func cellDynamic(stat byte, ground, air bool) byte {
	if ground {
		stat |= 0x40
	}
	if air {
		stat |= 0x80
	}
	return stat
}

func cellBuildingBits(value byte, blocking bool) byte {
	if blocking {
		return value | 5
	}
	return value & 0xfa
}

// footprintGrid is the block grid's bits of cell key under st, whose ground is
// static, in a World that keeps no cell planes.
func footprintGrid(st Structure, key uint16, static byte) byte {
	b := cellBuildingBits(static, st.Blocking&footprintBit(st, key) != 0)
	return b&3 | (b&4)<<1
}

// footprintBit is cell key's bit of b's footprint words: row-major over the
// rectangle from b's origin.
func footprintBit(b Structure, key uint16) uint32 {
	return uint32(1) << (uint32((int32(key>>8)-b.Row)*int32(b.Width)+int32(key&255)-b.Col) & 31)
}

// BuildingCellPlanes is the Static and Dynamic byte of cell key where a
// structure's footprint holds the cell, for a World that keeps no cell
// planes: both bytes carry bits 0 and 2 where the structure's Blocking word
// closes the cell and neither where it opens it (R2-ENGINE-758). held is
// false, and the bytes are returned as given, where no structure holds key
// or the World keeps planes, which hold the bits already.
func (w *World) BuildingCellPlanes(key uint16, static, dynamic byte) (s, d byte, held bool) {
	i, ok := w.structureSlots[key]
	if !ok || i < 0 || w.savedCellPlanes != nil {
		return static, dynamic, false
	}
	b := w.structures[i]
	blocking := b.Blocking&footprintBit(b, key) != 0
	return cellBuildingBits(static, blocking), cellBuildingBits(dynamic, blocking), true
}

// cellPlaneParts are a cell's P2 inputs beside its terrain byte, each read
// from its own source. dynamic is the one Dynamic recipe; static is it without
// the occupied layers.
type cellPlaneParts struct {
	ground, air, footprint, blocking, area bool
	keep                                   byte
}

func (c cellPlaneParts) dynamic(terrain byte) byte {
	v := cellDynamic(terrain, c.ground, c.air)
	if c.footprint {
		v = cellBuildingBits(v, c.blocking)
	}
	if c.area {
		v |= 5
	}
	return v | c.keep
}

func (c cellPlaneParts) static(terrain byte) byte {
	c.ground, c.air = false, false
	return c.dynamic(terrain)
}
