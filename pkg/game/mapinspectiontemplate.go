package game

import (
	"image"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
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

type placementSource int

const (
	matchingRecord placementSource = iota
	definitionUnit
	rosterStructure
)

func (s *mapInspectionEdits) placeRecord(m *mapedit.Editor, cell image.Point, kind ui.RecordKind, value int64, id mapload.Identity) (bool, error) {
	k := editKinds[kind]
	for _, source := range rowFor(m).placementSources[kind] {
		var index int
		var err error
		switch source {
		case matchingRecord:
			index, err = s.matchingTemplate(m, k, cell, value, id)
			if index < 0 && err == nil {
				continue
			}
		case definitionUnit:
			index, err = s.addNewUnit(m, cell, id)
			if err == nil {
				for _, field := range rowFor(m).unitDefaults {
					if _, err = s.setFieldOn(m, kind, k, index, field, value); err != nil {
						return false, err
					}
				}
				if gold := s.templateGold(id); gold != 0 {
					if _, err = setUnitGold(m, index, int64(gold)); err != nil {
						return false, err
					}
				}
			}
		case rosterStructure:
			if err = s.inspector.checkRosterKind(value); err == nil {
				index, err = newRosterStructure(m, cell, value)
			}
		}
		if err != nil {
			return false, err
		}
		return true, s.checkPlacement(admissionFor(m, kind, admitAdd), k, m, index, image.Rectangle{})
	}
	return false, wordErr("editor.map.secondtemplate")
}

func newRosterStructure(m *mapedit.Editor, cell image.Point, kind int64) (int, error) {
	view, err := m.Map()
	if err != nil {
		return -1, err
	}
	if err := rosterSlotError(view, 1); err != nil && !rowFor(m).outcomes["owner-slot"].Warn {
		return -1, err
	}
	x, y := cellWords(cell, newSackFraction, newSackFraction)
	rec, err := m.NewStructureRecord(x, y, uint32(kind), uint16(newRecordOwner(view, ui.KindStructure)))
	if err != nil {
		return -1, err
	}
	return m.Place(mapedit.KindStructure, rec)
}

func (s *mapInspectionEdits) matchingTemplate(m *mapedit.Editor, k mapedit.Kind, cell image.Point, kind int64, id mapload.Identity) (int, error) {
	view, err := m.Map()
	if err != nil {
		return -1, err
	}
	switch k {
	case mapedit.KindUnit:
		for i, u := range view.Units {
			if got, _, ok := mapload.IdentifyAt(u, s.inspector.table, s.mission()); !ok || got != id {
				continue
			}
			at, err := s.fromTemplate(m, k, i, cell)
			if err != nil {
				return -1, err
			}
			return at, m.SetField(k, at, "owner", int64(newRecordOwner(view, ui.KindUnit)))
		}
	case mapedit.KindStructure:
		for i, o := range view.Objects {
			if int64(uint8(o.Kind)) == kind {
				mark := m.Mark()
				at, err := s.fromTemplate(m, k, i, cell)
				if err != nil {
					return -1, err
				}
				if err := m.SetFields(k, at,
					mapedit.FieldSet{Key: "owner", Value: int64(newRecordOwner(view, ui.KindStructure))},
					mapedit.FieldSet{Key: m.StructureWordKey(), Value: mapedit.FreshStructureWord}); err != nil {
					return -1, err
				}
				m.Squash(mark)
				return at, nil
			}
		}
	}
	return -1, nil
}
