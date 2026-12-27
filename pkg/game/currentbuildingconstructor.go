package game

import (
	"fmt"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

func constructCurrentBuildings(ms *Mission, src entrySource, groups *mod.TerrainData) error {
	if ms == nil || ms.World == nil || ms.Map == nil {
		return fmt.Errorf("current Building constructor lacks a mission")
	}
	w := ms.World
	live := w.Structures()
	if len(live) == 0 {
		return nil
	}
	planes, err := currentSpatialPlanes(w, ms.Map, src, groups)
	if err != nil {
		return err
	}
	raw, err := w.MarshalBinary()
	if err != nil {
		return err
	}
	b := generatedDocumentBuilder{nextKey: 0x51000000}
	b.reserveCurrentForm(raw)
	terrain := b.identity()
	sources := make([]sim.SavedStructure, len(live))
	for i, st := range live {
		if st.Col < 0 || st.Col > 255 || st.Row < 0 || st.Row > 255 {
			return fmt.Errorf("current Building constructor position exceeds cell bytes")
		}
		sources[i] = b.currentBuilding(st, ms.Map, terrain)
	}
	return w.ConstructSavedStructures(sources, currentBuildingCells(w, planes))
}

// Both fresh paths sign-extend the map word into T08. Loaded buildings keep
// the full T08 from the save file.
// SAV-1093: every verified original Building token carries
// publication mask 2 at Token+0x18; zero leaves the structure undrawn.
// The type word is T0E (Token+17); T0C (Token+16) stays 0, as every
// original Building record carries it.
func (b *generatedDocumentBuilder) currentBuilding(st sim.Structure, m *alm.Map, terrain uint32) sim.SavedStructure {
	s := sim.SavedStructure{ID: st.ID, Class: sim.GeneratedBuilding, SourceKey: b.identity(),
		Kind: uint8(st.Kind), Token0E: st.Kind, Token18: 2, Blocking: st.Blocking}
	copy(s.Position[:], constructedPositionBlock(st.Col, st.Row, terrain))
	// Base52 keeps the Building constructor's zero record (SAV-1385).
	if uint64(st.ID) < uint64(len(m.Objects)) {
		if key := mapload.StructureKey(m.Objects[st.ID]); key != 0 {
			s.AuthoredID, s.AuthoredIndex, s.HasAuthored = key, uint32(st.ID), true
		}
	}
	return s
}

// currentBuildingCells is the cell row of every cell a structure of w's
// roster occupies, with the baselines planes holds. The constructor and the
// LOAD of a collapsed variable extent (restoreVariableExtents) build their
// rows here.
func currentBuildingCells(w *sim.World, planes *sim.SavedCellPlanes) []sim.SavedStructureCell {
	occupied := w.StructureOccupancy()
	cells := make([]sim.SavedStructureCell, len(occupied))
	for i, cell := range occupied {
		cells[i] = sim.SavedStructureCell{Cell: cell.Cell, ID: cell.ID, HasStructure: true,
			BaselineCost: planes.Cost[cell.Cell], BaselineStatic: planes.Static[cell.Cell]}
	}
	return cells
}
