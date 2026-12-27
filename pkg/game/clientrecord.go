package game

import (
	"slices"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type clientRecord struct {
	kind   ui.InspectionKind
	number int32
}

type clientRecordState uint8

const (
	recordPresent clientRecordState = iota + 1
	recordMissing
	recordReported
)

// UNIT-848 checks the type before dressing the unit.
func (mw *mapWorld) admitUnitRecord(e *sim.Entity) bool {
	if mw.units == nil {
		return true
	}
	number := e.TypeID
	if mw.mission != nil && mw.mission.drawnHeroes != nil {
		number = drawnTypeID(*e, mw.mission.drawnHeroes)
	}
	if number == 0 {
		number = e.Class
	}
	return mw.admitRecord(ui.InspectionUnit, number)
}

func (mw *mapWorld) projectSavedSelection(view *ui.SaveApplicationState) {
	view.Selection = slices.DeleteFunc(slices.Clone(view.Selection), func(id uint32) bool {
		e, ok := mw.entity(sim.EntityID(id))
		return ok && !mw.admitUnitRecord(&e)
	})
	view.Structures = slices.DeleteFunc(slices.Clone(view.Structures), func(id uint32) bool {
		return !slices.ContainsFunc(mw.structureStateScratch, func(s ui.MapStructure) bool { return s.ID == id })
	})
}

func (mw *mapWorld) admitRecord(kind ui.InspectionKind, number int32) bool {
	key := clientRecord{kind, number}
	state := mw.records[key]
	if state == 0 {
		if mw.records == nil {
			mw.records = make(map[clientRecord]clientRecordState)
		}
		state = recordMissing
		switch kind {
		case ui.InspectionUnit:
			if data.FigureIsHero(number) || mw.units.Classes[number] != nil {
				state = recordPresent
			}
		case ui.InspectionStructure:
			if mw.view.StructureClass(uint16(number)) != nil {
				state = recordPresent
			}
		}
		mw.records[key] = state
	}
	if state == recordMissing && mw.cheats.turnTrace {
		noun := "unit"
		if kind == ui.InspectionStructure {
			noun = "building"
		}
		mw.traceLine(ui.MessageGrey, 5*time.Second, "Invalid %s type %d.", noun, number)
		mw.records[key] = recordReported
	}
	return state == recordPresent
}
