package game

import (
	"fmt"
	"math"
	"slices"

	"againrom/pkg/formats/alm"
)

type structureEntry struct {
	row     int
	name    string
	present bool
}

func (x *MapInspector) hasStructureTable() bool {
	return x.choiceCatalogs().hasStructureTable(x)
}

func (x *MapInspector) structureEntry(kind uint32) structureEntry {
	return x.choiceCatalogs().structureEntry(x, kind)
}

func (x *MapInspector) checkStructureKind(kind int64) error {
	if kind < x.choiceCatalogs().structureKindMin || kind > math.MaxUint8 || !x.structureEntry(uint32(kind)).present {
		return wordErr("editor.err.structurekind", kind)
	}
	return nil
}

func (x *MapInspector) checkRosterKind(kind int64) error {
	if err := x.checkStructureKind(kind); err != nil {
		return err
	}
	if kinds := x.editorTables().rosterKinds; kinds != nil && !slices.Contains(kinds, int32(kind)) {
		return wordErr("editor.err.structureplain", kind)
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
