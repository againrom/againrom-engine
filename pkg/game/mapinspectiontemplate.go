package game

import (
	"image"
	"math"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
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
		owner := int64(min(2, max(1, len(view.Groups))))
		return at, m.SetField(mapedit.KindUnit, at, "owner", owner)
	}
	return s.newUnit(m, view, cell, id)
}

// newUnit adds a creature of a definition the map holds no unit of: a record
// of the definition's server id, whose word at 0x08 is the definition row's
// type id. Its words at 0x0a and 0x20, which no claim fixes, are those of the
// map's first unit, so a map without a unit takes none. A person is refused:
// the installed maps give a person's 0x08 the row's type id in 971 of 1066
// cases only. The game builds no actor of a row whose type id is 0
// (R2-ENGINE-2283), so that row is refused; so is a negative type id.
func (s *mapInspectionEdits) newUnit(m *mapedit.Editor, view *alm.Map, cell image.Point, id mapload.Identity) (int, error) {
	if len(view.Units) == 0 {
		return -1, wordErr("editor.map.secondtemplate")
	}
	if id.Kind == mapload.UnitPerson {
		return -1, wordErr("editor.map.secondnewperson", s.inspector.identityName(id))
	}
	keys, ok := mapload.Place(alm.Unit{}, id, s.inspector.table, s.mission())
	if !ok || keys.ServerID == 0 {
		return -1, wordErr("editor.err.identitykey")
	}
	typeID, _, _ := data.UnitKeyPair(s.inspector.table.Units.EntryParams(id.Row))
	if typeID <= 0 || typeID > math.MaxInt16 {
		return -1, wordErr("editor.map.secondtypeid", s.inspector.identityName(id))
	}
	x, y := cellWords(cell, newUnitFraction, newUnitFraction)
	owner := uint32(min(2, max(1, len(view.Groups))))
	rec, err := m.NewSecondUnitRecord(0, x, y, owner, keys.ServerID, int16(typeID))
	if err != nil {
		return -1, err
	}
	return m.PlaceUnit(rec)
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
