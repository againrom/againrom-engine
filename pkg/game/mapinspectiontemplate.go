package game

import (
	"image"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
)

// fromTemplate places a record on cell of the map m as a copy of the
// template record, which keeps every byte the format notes do not read.
// The copy takes its own id, sack and bound elements from the section row.
func (s *mapInspectionEdits) fromTemplate(m *mapedit.Editor, k mapedit.Kind, template int, cell image.Point) (int, error) {
	x, y, err := m.Position(k, template)
	if err != nil {
		return -1, err
	}
	nx, ny := placeWords(m, cell, x, y)
	return m.CloneRecord(k, template, nx, ny)
}

// unitFromTemplate adds a unit who is id: a copy of a unit of the map who is
// id, owned by the map's second roster slot when it has one; where the map
// holds none, a new record of that definition.
func (s *mapInspectionEdits) unitFromTemplate(m *mapedit.Editor, cell image.Point, id mapload.Identity) (int, error) {
	view, err := m.Map()
	if err != nil {
		return -1, err
	}
	for i, u := range view.Units {
		if got, _, ok := mapload.IdentifyAt(u, s.inspector.table, s.mission()); !ok || got != id {
			continue
		}
		at, err := s.fromTemplate(m, mapedit.KindUnit, i, cell)
		if err != nil {
			return -1, err
		}
		return at, m.SetField(mapedit.KindUnit, at, "owner", int64(newUnitOwner(view)))
	}
	return s.addNewUnit(m, cell, id)
}

// structureFromTemplate adds a structure of kind: a copy of a structure of the
// map of that kind.
func (s *mapInspectionEdits) structureFromTemplate(m *mapedit.Editor, cell image.Point, kind int64) (int, error) {
	view, err := m.Map()
	if err != nil {
		return -1, err
	}
	for i, o := range view.Objects {
		if int64(uint8(o.Kind)) == kind {
			return s.fromTemplate(m, mapedit.KindStructure, i, cell)
		}
	}
	return -1, wordErr("editor.map.secondtemplate")
}
