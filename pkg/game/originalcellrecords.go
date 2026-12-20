package game

import (
	"fmt"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// originalCellRecords decodes the complete supported cell-record projection
// before a mission is prepared, mirroring originalCellTails's own shape for
// the narrower trigger-only projection of the same table.
func originalCellRecords(f *sav.File) ([]sav.Cell, bool, error) {
	return f.Cells()
}

// applyOriginalCellRecords is shared by both original LOAD doors, once the
// actor registry plan exists: registry.actors already carries every living
// actor's own archive Identity beside the EntityID it was assigned, a plan
// fixed by prepareOriginalActorRegistry independently of whether
// admitOriginalActorRegistry has actually run yet.
//
// It is an independent reader of the same source table applyOriginalCellTails
// (the trigger tail) and applyOriginalStructures (baselines and the Building
// key) already overlay: this carries the fields neither of those claims —
// layer count, both residue spans, the Sack and six SpellEffect identity
// keys, kept opaque because this build has no live identity registry for
// either class yet — and the two movement-domain actor keys, each rebound to
// a live EntityID per SAV-CELLLOAD-110 wherever this build's own actor
// registry names one, with the raw key surviving unresolved otherwise.
//
// Records are deduplicated to last-write-wins by cell key first, the same
// way applyOriginalStructures already dedupes StructureCells before its own
// overlay call: ImportOriginalCellRecords refuses an input list carrying a
// duplicate key outright, on validateSavedStructures' own precedent, rather
// than silently choosing one itself.
func applyOriginalCellRecords(ms *Mission, cells []sav.Cell, present bool, registry *originalActorRegistry, r *OriginalSaveResume) error {
	if !present {
		return nil
	}
	if ms == nil || ms.World == nil {
		return fmt.Errorf("original cell records: mission has no world")
	}
	byIdentity := savedActorNames{}
	if registry != nil {
		for _, binding := range registry.actors {
			byIdentity.bind(binding.Source.Identity, binding.ID)
		}
	}
	rebind := func(key uint32) sim.SavedCellActorSlot {
		slot := sim.SavedCellActorSlot{Key: key}
		if key != 0 {
			if id, ok := byIdentity[key]; ok {
				slot.Entity, slot.Bound = id, true
			}
		}
		return slot
	}
	resolvedBuilding := map[uint16]bool{}
	if _, structCells, ok := ms.World.SavedStructures(); ok {
		for _, sc := range structCells {
			if sc.HasStructure {
				resolvedBuilding[sc.Cell] = true
			}
		}
	}
	first := make([]uint16, 0, len(cells))
	last := make(map[uint16]int, len(cells))
	for i, c := range cells {
		if _, seen := last[c.Key]; !seen {
			first = append(first, c.Key)
		}
		last[c.Key] = i
	}
	records := make([]sim.SavedCellRecord, 0, len(first))
	for _, key := range first {
		c := cells[last[key]]
		rec := sim.SavedCellRecord{
			Cell: c.Key, LayerCount: c.LayerCount, Residue0: c.Residue0, Residue1: c.Residue1,
			Ground: rebind(c.Ground), Air: rebind(c.Air), Sack: c.Sack, SpellEffects: c.SpellEffects,
			HasFootprints: c.HasFootprints, FootGround: rebind(c.FootGround), FootAir: rebind(c.FootAir),
			HasEmbeddedKey: c.HasEmbeddedKey, EmbeddedKey: c.EmbeddedKey,
		}
		if ms.World.UsesCellEntries() && c.Building != 0 && !resolvedBuilding[c.Key] {
			rec.UnresolvedBuilding = c.Building
		}
		records = append(records, rec)
	}
	if err := ms.World.ImportOriginalCellRecords(records); err != nil {
		return fmt.Errorf("original cell records: %w", err)
	}
	if r != nil {
		r.CellRecords, r.CellRecordsApplied = len(cells), true
	}
	return nil
}
