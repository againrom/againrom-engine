package sim

import "fmt"

// LastStep is the last step of an actor that stands on the cell it led to: its
// direction and its rate. Total is its length where the rate does not give it,
// and that of a step without a rate. The next order of the actor reads it: he
// goes on from it (walking).
type LastStep struct {
	Direction uint8  `json:",omitempty"`
	Rate      uint8  `json:",omitempty"`
	Total     uint16 `json:",omitempty"`
}

// MissionStep is the last step of the actor Entity.
type MissionStep struct {
	Entity EntityID
	LastStep
}

// LastStep is the step behind e, a living actor; ok is false where there is
// none, and where e moves, which a MissionMotion states.
func (e *Entity) LastStep() (s LastStep, ok bool) {
	if !e.Alive() && !e.HealthOnly() || e.Transit != 0 || e.walking() || e.Stride.Rate == 0 && e.TransitTotal == 0 {
		return s, false
	}
	s = LastStep{Direction: e.Stride.Direction, Rate: e.Stride.Rate}
	if e.TransitTotal != s.length() {
		s.Total = e.TransitTotal
	}
	return s, true
}

// length is what the rate of s gives, 0 without one.
func (s LastStep) length() uint16 {
	if s.Rate == 0 || s.Direction >= directions {
		return 0
	}
	by := stepOf[s.Direction]
	return uint16(transitOf(int32(s.Rate), by[0] != 0 && by[1] != 0))
}

func (w *World) restoreMissionStep(row MissionStep) error {
	i := indexOfEntity(w.entities, row.Entity)
	if i < 0 || !w.entities[i].Alive() && !w.entities[i].HealthOnly() || w.entities[i].Transit != 0 || row.Direction >= directions {
		return fmt.Errorf("sim: the last step of actor %d does not fit", row.Entity)
	}
	e := w.entities[i]
	e.clearStride()
	if row.Rate != 0 {
		to, by := cellOf(&e), stepOf[row.Direction]
		e.retainStride(cell{x: to.x - by[0], y: to.y - by[1]}, to, int32(row.Rate))
	}
	if e.TransitTotal = row.Total; row.Total == 0 {
		e.TransitTotal = row.length()
	}
	if err := movementFault(e); err != nil {
		return err
	}
	w.entities[i] = e
	return nil
}
