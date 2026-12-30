package sim

import (
	"fmt"
	"slices"
)

// NativeForm is the spatial form of a World that a mission of ours began: it
// keeps no cell planes, and a save's records always give some. The planes
// price the opened ground of a building and close cells to a ghost by other
// bits than the map's own grid, so units walk otherwise under them.
type NativeForm struct {
	// Structures is that the World holds the roster of its structures, and
	// Imported that the roster names a save's own records.
	Structures bool `json:",omitempty"`
	Imported   bool `json:",omitempty"`
	// Scenery is that the block plane marks the cells that scenery and the
	// map's border close to a ghost, as a LOAD builds it. The plane of a
	// mission of ours has no such mark.
	Scenery bool `json:",omitempty"`
	// Motions is that some actor has imported motion.
	Motions bool `json:",omitempty"`
	// Slots are the cells of the slot table. A unit that has not crossed a
	// cell since the mission began has none.
	Slots []uint16 `json:",omitempty"`
}

// BegunWithCellPlanes is whether w is a mission of ours that holds cell planes
// from its start: no building in it is of a save's record. A map without
// buildings counts too, for LOAD gives every World it imports a roster.
func (w *World) BegunWithCellPlanes() bool {
	return w.savedCellPlanes != nil && !w.nativeStructurePlanes
}

// NativeForm is the form of w, nil for a World with cell planes.
func (w *World) NativeForm() *NativeForm {
	if w.savedCellPlanes != nil {
		return nil
	}
	f := &NativeForm{Structures: w.hasSavedStructures, Imported: w.nativeStructurePlanes, Motions: w.savedMotion != nil,
		Scenery: slices.ContainsFunc(w.grid, func(b byte) bool { return b&blockStaticObject != 0 })}
	if w.HoldsSlotTable() {
		for _, c := range w.cellRecords {
			f.Slots = append(f.Slots, c.Cell)
		}
	}
	return f
}

// RestoreNativeForm gives a World a LOAD built from records the form f. grid
// is the block plane the mission's map gives; a World whose plane marked the
// scenery keeps the one this LOAD built.
func (w *World) RestoreNativeForm(f NativeForm, grid []byte) error {
	if len(grid) != len(w.grid) || !cellPlaneBodies[w.game.cellPlanes](w) {
		return fmt.Errorf("sim: the World does not take a mission's own form")
	}
	loaded := w.savedMotion
	w.entities = slices.Clone(w.entities)
	if f.Scenery {
		grid = w.grid
	}
	w.grid = slices.Clone(grid)
	for i := range w.grid {
		w.grid[i] &^= blockMagicWall // restoreCarriers marks the standing walls
	}
	w.restoreCarriers(CurrentWorldPolicy{MotionCarrier: f.Motions, SlotCarrier: len(f.Slots) != 0, StructureCarrier: f.Structures})
	if !f.Structures {
		w.hasSavedStructures, w.savedStructures, w.savedStructureCells = false, nil, nil
		w.rebuildStructureSlots()
	}
	w.cellRecords = slices.DeleteFunc(w.cellRecords, func(c SavedActorCell) bool { return !slices.Contains(f.Slots, c.Cell) })
	if len(w.cellRecords) == 0 {
		w.cellRecords = nil
	}
	w.savedCellRecords, w.cellChain = nil, nil
	w.cellTails = slices.DeleteFunc(slices.Clone(w.cellTails), func(t cellTail) bool { return t.Bytes == [6]byte{} })
	if len(w.cellTails) == 0 {
		w.cellTails = nil
	}
	if !f.Imported {
		w.savedStructures = cloneSavedStructures(w.savedStructures)
		for i := range w.savedStructures {
			s := &w.savedStructures[i]
			s.Class, s.ArchiveIndex, s.Pointer6C, s.Shop70, s.Tavern9C = GeneratedBuilding, 0, 0, 0, 0
			s.OutpostWords, s.OutpostRecords = [4]uint32{}, nil
		}
		w.savedStructureCells = slices.DeleteFunc(slices.Clone(w.savedStructureCells), func(c SavedStructureCell) bool { return !c.HasStructure })
		w.rebuildStructureSlots()
	}
	if loaded != nil && w.savedMotion == nil {
		w.adoptMovers(loaded)
	}
	return nil
}

// EffectForm is whether a World keeps a spell graph and a table of drivers,
// the forms of the effects a save's records gave.
type EffectForm struct {
	Graph   bool `json:",omitempty"`
	Drivers bool `json:",omitempty"`
}

// EffectForm is the form of w's effects.
func (w *World) EffectForm() EffectForm {
	return EffectForm{Graph: w.savedSpellGraph != nil, Drivers: w.savedWorldEffects != nil}
}

// RestoreEffectForm gives w the form f after its own effects left the graph.
func (w *World) RestoreEffectForm(f EffectForm) {
	w.restoreEffectCarriers(CurrentWorldPolicy{SpellGraphCarrier: &f.Graph, EffectDriverCarrier: &f.Drivers})
}
