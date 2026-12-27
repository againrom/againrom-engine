package game

import (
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

// stateItemOperands gives an equipment row holding neither class nor material
// what the constructor stores from the code: both, and the capacity of its
// rows where it holds none. Without them the item cannot be enchanted
// (R2-ENGINE-711). Equipment is what the writers' constructor classes. The
// mission seed and sack SAVE skip a row held against its item's own record.
func stateItemOperands(row *sim.SavedItemObject, table *mapload.Table) {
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

// repairLoadedEquipmentRows re-encodes only a document holding a row-0
// record or an older engine's ids of map-placed objects (adoptMapRuntimeIDs),
// so every reader of the loaded bytes binds the derived row and the map's id.
func repairLoadedEquipmentRows(saved []byte, base uint32, table *mapload.Table) ([]byte, error) {
	doc, err := sav.DecodeDocumentData(saved)
	if err != nil {
		return saved, nil // the LOAD itself answers for the file
	}
	adopted, err := adoptMapRuntimeIDs(&doc, base)
	if err != nil {
		return nil, err
	}
	if repairEquipmentRecords(&doc, table) == 0 && !adopted {
		return saved, nil
	}
	repaired, err := sav.EncodeDocumentData(doc)
	if err != nil && !adopted {
		return saved, nil
	}
	return repaired, err
}
