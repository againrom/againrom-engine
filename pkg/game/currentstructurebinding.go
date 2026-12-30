package game

import (
	"fmt"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

type currentStructureBinding struct {
	ID            sim.StructureID
	Object        archiveIndex
	SourceKey     uint32
	Class         sim.SavedStructureClass
	Ordinal       uint16
	HasAuthored   bool
	AuthoredIndex uint32
	// RuntimeID is an older SAVE's coordinate; LOAD reads it and keeps the saved id.
	RuntimeID *sim.ActorRuntimeCoordinate `json:",omitempty"`
	// Pointer6C is a Pointer's +0x6c word, which the engine's Building
	// record does not hold; zero for every other class.
	Pointer6C uint32 `json:",omitempty"`
	// Slot is the action slot of a Pointer kind of another class; an older
	// SAVE has none.
	Slot *int32 `json:",omitempty"`
}

// pointerSlot is the action slot the record of a Pointer kind held, false for
// a form that holds none. A negative word runs nothing, whatever its value.
func (row currentStructureBinding) pointerSlot() (int32, bool) {
	switch {
	case row.Class == sim.SavedPointer:
		return max(int32(row.Pointer6C), sim.PointerUnnamed), true
	case row.Slot != nil:
		return max(*row.Slot, sim.PointerUnnamed), true
	}
	return 0, false
}

func captureCurrentStructureBindings(doc *sav.DocumentData, w *sim.World, a *currentActionData) error {
	source, _, present := w.SavedStructures()
	if !present {
		return nil
	}
	slots := map[sim.StructureID]int32{}
	for _, s := range w.Structures() {
		if word, ok := s.PointerWord(); ok {
			slots[s.ID] = int32(word)
		}
	}
	rows := make([]currentStructureBinding, len(source))
	for i, s := range source {
		object, err := currentTypedIdentityIndex(doc, savedStructureClass(s.Class), s.SourceKey)
		if err != nil {
			return err
		}
		rows[i] = currentStructureBinding{ID: s.ID, Object: object, SourceKey: s.SourceKey, Class: s.Class,
			Ordinal: uint16(i), HasAuthored: s.HasAuthored, AuthoredIndex: s.AuthoredIndex, Pointer6C: s.Pointer6C}
		if slot, ok := slots[s.ID]; ok && s.Class != sim.SavedPointer {
			rows[i].Slot = &slot
		}
	}
	a.StructureBindings = &rows
	return validateCurrentStructureBindings(doc, a)
}

func validateCurrentStructureBindings(doc *sav.DocumentData, a *currentActionData) error {
	if a.StructureBindings == nil {
		return nil
	}
	if doc == nil || doc.World == nil || len(*a.StructureBindings) > 32767 {
		return fmt.Errorf("current structures: invalid world/population")
	}
	roots := map[archiveIndex]bool{}
	for _, object := range doc.World.Buildings {
		roots[object] = true
	}
	if len(roots) != len(*a.StructureBindings) {
		return fmt.Errorf("current structures: incomplete root coverage")
	}
	used, keys := map[archiveIndex]bool{}, map[uint32]bool{}
	coordinates := map[archiveIndex]currentArchiveCoordinate{}
	a.structureGenerated = map[uint32]bool{}
	for _, row := range a.ArchiveCoordinates {
		coordinates[row.Object] = row
	}
	// holders is the object that names a row's key, -1 for several.
	holders := make(map[uint32]int, len(*a.StructureBindings))
	for _, row := range *a.StructureBindings {
		holders[row.SourceKey] = 0
	}
	for i := range doc.Objects {
		for _, v := range doc.Objects[i].Values {
			if v.Name != "Identity" && v.Name != "This" {
				continue
			}
			if at, bound := holders[v.Value]; bound && at == 0 {
				holders[v.Value] = i + 1
			} else if bound && at != i+1 {
				holders[v.Value] = -1
			}
		}
	}
	for i, row := range *a.StructureBindings {
		if row.Object == 0 || int(row.Object) > len(doc.Objects) || !roots[row.Object] || used[row.Object] ||
			row.SourceKey == 0 || keys[row.SourceKey] || row.Ordinal != uint16(i) || i > 0 && row.ID <= (*a.StructureBindings)[i-1].ID ||
			!row.Class.Known() || row.Class != sim.SavedPointer && row.Pointer6C != 0 ||
			row.HasAuthored && uint32(row.ID) != row.AuthoredIndex || !row.HasAuthored && row.AuthoredIndex != 0 {
			return fmt.Errorf("current structures: aliased or invalid binding")
		}
		record := &doc.Objects[row.Object-1]
		if row.RuntimeID != nil && (row.RuntimeID.Wire == 0 || row.RuntimeID.Wire > 65535 || row.RuntimeID.Wire == row.RuntimeID.Value) {
			return fmt.Errorf("current structures: invalid runtime coordinate")
		}
		key, err := savedStructureValue(record, "Identity")
		if err != nil || record.Class != savedStructureClass(row.Class) || key != row.SourceKey {
			return fmt.Errorf("current structures: record/class/key differs")
		}
		if holders[row.SourceKey] != int(row.Object) {
			return fmt.Errorf("current structures: cross-object identity collision")
		}
		coordinate, ok := coordinates[row.Object]
		if !ok || coordinate.Generated != row.Class.Generated() || row.Class.Generated() &&
			(coordinate.Native != 0 || coordinate.ModeAnchor == nil) {
			return fmt.Errorf("current structures: missing construction coordinate")
		}
		if row.Class.Generated() {
			a.structureGenerated[row.SourceKey] = *coordinate.ModeAnchor == currentArchiveModeAnchor(record)
		}
		used[row.Object], keys[row.SourceKey] = true, true
	}
	return nil
}

func currentStructureSubjects(a *currentActionData, ms *Mission, source []sav.Building) (map[uint32]currentStructureBinding, error) {
	if a == nil || a.StructureBindings == nil {
		return nil, nil
	}
	if len(source) != len(*a.StructureBindings) {
		return nil, fmt.Errorf("current structures: physical roster differs")
	}
	byKey := map[uint32]currentStructureBinding{}
	for _, row := range *a.StructureBindings {
		if row.Class.Generated() && !a.structureGenerated[row.SourceKey] {
			row.Class = row.Class.BaseClass()
		}
		byKey[row.SourceKey] = row
	}
	for _, s := range source {
		row, ok := byKey[s.Identity]
		if !ok || savedStructureClass(row.Class) != s.Class {
			return nil, fmt.Errorf("current structures: physical subject differs")
		}
		word := savedStructureWord(s.AuthoredID)
		if row.HasAuthored && (uint64(row.AuthoredIndex) >= uint64(len(ms.Map.Objects)) || word == 0 ||
			ms.Map.Objects[row.AuthoredIndex].Field12 != word) {
			if !ms.changedMods {
				return nil, fmt.Errorf("current structures: authored coordinate differs")
			}
			row.HasAuthored, row.AuthoredIndex = false, 0
			byKey[s.Identity] = row
		}
	}
	return byKey, nil
}
