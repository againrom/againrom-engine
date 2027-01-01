package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// equipmentDefinitionRow keeps a nonzero row and derives an absent one from
// the code (ITEM-CODE-029, ITEM-NAMEKEY-037). The original terminates on LOAD
// of a row-0 Weapon, Armor or Shield (SAV-1089, SAV-1091).
func equipmentDefinitionRow(code uint16, row uint8) uint8 {
	if row != 0 {
		return row
	}
	return uint8(data.ItemCode(code).D())
}

func equipmentRecordClass(class string) bool {
	return class == "Weapon" || class == "Armor" || class == "Shield"
}

// statesNoOperands reports an equipment record of zeros: no class, material or
// capacity.
func statesNoOperands(class string, v sim.SavedItemObject) bool {
	return equipmentRecordClass(class) && v.F45 == 0 && v.F46 == 0 && v.F48 == 0
}

// repairEquipmentRecords derives every row-0 equipment record's row, and the
// class, material and capacity a record of table's item holds as 0.
func repairEquipmentRecords(doc *sav.DocumentData, table *mapload.Table) int {
	changed := 0
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if !equipmentRecordClass(r.Class) {
			continue
		}
		code, err := savedStructureValue(r, "F40")
		if err != nil {
			continue
		}
		for j := range r.Values {
			if r.Values[j].Name == "T0C" && r.Values[j].Value == 0 {
				r.Values[j].Value = uint32(equipmentDefinitionRow(uint16(code), 0))
				changed++
			}
		}
		if fillItemOperands(r, uint32(code), table) {
			changed++
		}
	}
	return changed
}

// fillItemOperands is stateItemOperands for a loaded record. A record stating
// either class or material keeps all three.
func fillItemOperands(r *sav.DocumentRecordData, code uint32, table *mapload.Table) bool {
	shape, errShape := savedStructureValue(r, "F45")
	material, errMaterial := savedStructureValue(r, "F46")
	capacity, errCapacity := savedStructureValue(r, "F48")
	if table == nil || errShape != nil || errMaterial != nil || errCapacity != nil || shape != 0 || material != 0 {
		return false
	}
	row := sim.SavedItemObject{F48: uint16(capacity)}
	row.Value.Code, row.Value.Own = uint16(code), uint16(code>>16)
	row.Value.SourceEquipment.Class = sim.SourceArmor // any equipment class
	stateItemOperands(&row, table)
	if row.F45 == 0 && row.F46 == 0 && uint32(row.F48) == capacity {
		return false
	}
	mustSetValue(r, "F45", uint32(row.F45))
	mustSetValue(r, "F46", uint32(row.F46))
	mustSetValue(r, "F48", uint32(row.F48))
	return true
}

// stateItemOperands gives equipment holding neither class nor material what its
// code states, and the capacity of its rows where it holds none; without them
// it cannot be enchanted (R2-ENGINE-711).
func stateItemOperands(row *sim.SavedItemObject, table *mapload.Table) {
	if row.Value.LoadedWord.Codeless() {
		return // the loaded file states these zeros
	}
	class := mapload.SourceConstructedItem(row.Value.Instance(), table).SourceEquipment.Class
	if class == 0 || row.F45 != 0 || row.F46 != 0 {
		return
	}
	c, err := nativeCityItemConstructionFor(mapload.CodeOf(row.Value.ItemInstance), table)
	if err != nil {
		return
	}
	classed := *row
	classed.Value.SourceEquipment.Class = class
	classed.StateCodeOperands()
	row.F45, row.F46 = classed.F45, classed.F46
	if row.F48 == 0 {
		row.F48 = c.F48
	}
}

// repairLoadedEquipmentRows re-encodes only a document it has repaired. rows is
// that saved is the records of a mission file of ours, read with their rows.
func repairLoadedEquipmentRows(saved []byte, base uint32, table *mapload.Table, rows bool) ([]byte, error) {
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil {
		return saved, nil // the LOAD itself answers for the file
	}
	adopted, err := adoptMapRuntimeIDs(&doc, base)
	if err != nil {
		return nil, err
	}
	if rows {
		adopted = settleRecordedMaximum(&doc) || adopted
	}
	stated, table, err := stateOlderItemRows(&doc, table)
	if err != nil {
		return nil, err
	}
	settled, err := settleNegativeMaximum(&doc)
	if err != nil {
		return nil, err
	}
	if repairEquipmentRecords(&doc, table) == 0 && !adopted && !stated && !settled {
		return saved, nil
	}
	repaired, err := sav.EncodeDocumentData(doc)
	if err != nil && !adopted {
		return saved, nil
	}
	return repaired, err
}

// stateOlderItemRows gives no table where a 0 is the file's own.
func stateOlderItemRows(doc *sav.DocumentData, table *mapload.Table) (bool, *mapload.Table, error) {
	a, err := readCurrentActions(doc)
	if err != nil || a == nil || a.ItemOperandsWritten || table == nil {
		return false, nil, nil // the LOAD itself answers for a damaged state
	}
	stated := false
	for i := range a.Objects {
		if row := a.Objects[i].Item; row != nil {
			shape, material := row.F45, row.F46
			stateItemOperands(row, table)
			stated = stated || row.F45 != shape || row.F46 != material
		}
	}
	if !stated {
		return false, table, nil
	}
	return true, table, writeCurrentActions(doc, a)
}

// markKeptItemOperands keeps the World's zeros through the next LOAD.
func markKeptItemOperands(doc *sav.DocumentData, table *mapload.Table) error {
	for i := range doc.Objects {
		r := doc.Objects[i]
		code, err := savedStructureValue(&r, "F40")
		if !equipmentRecordClass(r.Class) || err != nil {
			continue
		}
		r.Values = slices.Clone(r.Values)
		if !fillItemOperands(&r, code, table) {
			continue
		}
		a, err := readCurrentActions(doc)
		if err != nil || a == nil {
			return err
		}
		a.ItemOperandsWritten = true
		return writeCurrentActions(doc, a)
	}
	return nil
}
