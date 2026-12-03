package game

import (
	"fmt"
	"math"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
)

type structureTable int

const (
	structureClasses structureTable = iota
	buildingRows
)

type structureEntry struct {
	row     int
	name    string
	present bool
}

func (x *MapInspector) structureEntries(kind uint32) [2]structureEntry {
	id := int(byte(kind))
	var class structureEntry
	if x.structures != nil && id > 0 && x.structures.Classes[id] != nil {
		class = structureEntry{id, x.structures.Classes[id].Name, true}
	}
	row, name, ok := mapload.BuildingName(x.table, kind)
	return [2]structureEntry{structureClasses: class, buildingRows: {row, name, ok}}
}

func (r *editRow) checkStructureKind(x *MapInspector, kind int64) error {
	minimum := [...]int64{structureClasses: 1, buildingRows: math.MinInt64}
	if kind < minimum[r.structureTable] || kind > math.MaxUint8 || !x.structureEntries(uint32(kind))[r.structureTable].present {
		return wordErr("editor.err.structurekind", kind)
	}
	return nil
}

type structureLabel struct{ named, missing string }

func (w structureLabel) line(x *MapInspector, entry structureEntry, o alm.Object) string {
	if !entry.present {
		return fmt.Sprintf(x.inspectionUTF8(x.word(w.missing)), o.Kind)
	}
	return fmt.Sprintf(x.inspectionUTF8(x.word(w.named)), x.inspectionUTF8(entry.name), entry.row)
}
