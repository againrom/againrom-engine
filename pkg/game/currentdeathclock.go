package game

import (
	"fmt"
	"image"

	"againrom/pkg/sim"
)

const maxCurrentDeathAge = 1<<31 - 1

type currentDeathAge struct {
	Entity sim.EntityID
	Age    int
	Slide  *crossingMemo `json:",omitempty"`
}

func (mw *mapWorld) captureCurrentDeathAges() []currentDeathAge {
	var rows []currentDeathAge
	if mw.world == nil {
		return nil
	}
	for _, e := range mw.world.Entities() {
		if e.Alive() {
			continue
		}
		stamp, ok := mw.died[e.ID]
		if !ok {
			continue
		}
		age := mw.scene - stamp
		if age > maxCurrentDeathAge {
			age = maxCurrentDeathAge
		}
		row := currentDeathAge{Entity: e.ID, Age: age}
		if slide, ok := mw.deathSlide[e.ID]; ok {
			row.Slide = &slide
		}
		rows = append(rows, row)
	}
	return rows
}

func validateCurrentDeathAges(rows []currentDeathAge) error {
	if len(rows) > 131072 {
		return fmt.Errorf("current death-age population exceeds bound")
	}
	seen := make(map[sim.EntityID]bool, len(rows))
	for _, row := range rows {
		if seen[row.Entity] || row.Age < 0 || row.Age > maxCurrentDeathAge {
			return fmt.Errorf("invalid current death age for actor %d", row.Entity)
		}
		if s := row.Slide; s != nil && (s.Owed <= 0 || s.Owed > s.Span || s.Span > 65535 ||
			s.Step == (image.Point{}) || s.Step.X < -1 || s.Step.X > 1 || s.Step.Y < -1 || s.Step.Y > 1) {
			return fmt.Errorf("invalid slide for actor %d", row.Entity)
		}
		seen[row.Entity] = true
	}
	return nil
}

func (mw *mapWorld) restoreCurrentDeathAges(rows []currentDeathAge, ids map[sim.EntityID]sim.EntityID) error {
	for _, row := range rows {
		id, ok := ids[row.Entity]
		if !ok {
			return fmt.Errorf("current death-age actor lacks a binding")
		}
		e, ok := mw.world.Entity(id)
		if !ok || e.Alive() {
			return fmt.Errorf("current death-age actor %d is not fallen", id)
		}
	}
	for _, row := range rows {
		id := ids[row.Entity]
		mw.died[id] = mw.scene - row.Age
		if s := row.Slide; s != nil {
			if mw.deathSlide == nil {
				mw.deathSlide = make(map[sim.EntityID]crossingMemo)
			}
			mw.deathSlide[id] = *s
		}
	}
	return nil
}
