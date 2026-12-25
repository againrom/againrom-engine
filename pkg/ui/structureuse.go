package ui

import (
	"image"
	"slices"

	"againrom/pkg/render/terrain"
)

type MapStructureUse func(entity, structure uint32)

func (v *Viewer) SetStructureUseSink(fn MapStructureUse) { v.structureUseSink = fn }

func (v *Viewer) structureState(ref InspectionSubject) (MapStructure, bool) {
	if ref.Kind != InspectionStructure {
		return MapStructure{}, false
	}
	for _, s := range v.structureStates {
		if s.ID == ref.ID {
			return s, true
		}
	}
	return MapStructure{}, false
}

func (v *Viewer) usableStructure(ref InspectionSubject) bool {
	s, ok := v.structureState(ref)
	return ok && s.UseAdmission != nil && s.UseAdmission.Usable()
}

// placementSight is structureSight of the structure a placed strip belongs to.
// The strip's grid index and cell give the footprint's first cell: the rows of
// the overhang all stand on the back row.
func (v *Viewer) placementSight(p terrain.StructurePlacement) uint8 {
	c := p.Class
	if c == nil || c.TileWidth <= 0 {
		return FogUnseen
	}
	back := max(0, p.GridIndex/c.TileWidth-(c.FullHeight-c.TileHeight))
	anchor := p.Cell.Sub(image.Pt(p.GridIndex%c.TileWidth, back))
	s, _ := v.structureState(InspectionSubject{Kind: InspectionStructure, ID: p.StructureID})
	return v.structureSight(s.Owner, c, anchor)
}

// structureSight is the one sight state of a whole structure (UNIT-579,
// R2-ENGINE-5376): the pointer picks it only while that is FogVisible. The local player's own and those of an owner who shares
// his sight are seen (R2-ENGINE-5555). Of any other, each column is read down
// the last FullHeight rows of the footprint, which start above it when the art
// is taller; a cell in sight ends its column, and the last column holding a
// known cell decides.
func (v *Viewer) structureSight(owner uint32, c *terrain.StructureClass, anchor image.Point) uint8 {
	if owner != 0 && v.seesOwner(owner) {
		return FogVisible
	}
	state := FogUnseen
	bottom := anchor.Y + c.TileHeight
	for x := anchor.X; x < anchor.X+c.TileWidth; x++ {
		for y := bottom - c.FullHeight; y < bottom; y++ {
			quad := v.fogQuadBits(x, y)
			if quad == fogPairBits(FogVisible) {
				state = FogVisible
				break
			}
			if quad == fogPairBits(FogExplored) {
				state = FogExplored
			}
		}
	}
	return state
}

// dropUnseenStructures ends the selection of a structure that left sight
// (UNIT-579, R2-ENGINE-5376).
func (v *Viewer) dropUnseenStructures() {
	if v.selStructure.Kind != InspectionStructure && len(v.loadedStructures) == 0 {
		return
	}
	loaded := make(map[uint32]bool, len(v.loadedStructures))
	for _, id := range v.loadedStructures {
		loaded[id] = true
	}
	owners := make(map[uint32]uint32, len(v.structureStates))
	// Backwards, so the first state of an id wins, as in structureState.
	for _, s := range slices.Backward(v.structureStates) {
		owners[s.ID] = s.Owner
	}
	unseen := map[uint32]bool{}
	for _, record := range v.grid.Structures {
		ref := InspectionSubject{InspectionStructure, record.ID}
		if ref != v.selStructure && !loaded[record.ID] {
			continue
		}
		c := v.structureInfo[record.ID]
		col, row := terrain.AnchorCell(record.X, record.Y)
		if c == nil || v.structureSight(owners[record.ID], c, image.Pt(col, row)) == FogVisible {
			continue
		}
		if ref == v.selStructure {
			v.selStructure = InspectionSubject{}
		}
		if loaded[record.ID] {
			unseen[record.ID] = true
		}
	}
	if len(unseen) > 0 {
		v.loadedStructures = slices.DeleteFunc(slices.Clone(v.loadedStructures), func(id uint32) bool { return unseen[id] })
	}
}
