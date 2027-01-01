package sim

import "slices"

// RemoveUnit takes a living unit off the map without a death. He leaves his
// cell at once and is in no list from the end of the step on. A refusal is its
// plain word and changes nothing.
func (a eventAct) RemoveUnit(unit eventTarget) (string, error) {
	w, i := a.w, a.standing(unit)
	if i < 0 {
		return "unit", nil
	}
	id := w.entities[i].ID
	if w.IsMainHero(id) {
		return "hero", nil
	}
	if w.MissionNames(func(u EntityID) bool { return u == id }, nil, nil) {
		return "mission", nil
	}
	if _, ok := w.releasedActorObjects(id); !ok {
		return "unit", nil
	}
	a.begin()
	w.takeOffMap(i)
	w.scripted.leaving = append(w.scripted.leaving, id)
	return "", nil
}

// MissionNames reports a unit, a Group or a building the mission would miss: a
// check of the map's script names it, or a quest of an Inn is about the unit.
// A nil question is no.
func (w *World) MissionNames(unit func(EntityID) bool, group func(uint32) bool, building func(StructureID) bool) bool {
	for _, c := range w.Script().Checks() {
		if unit != nil && (c.HasUnit && unit(c.Unit) || c.HasUnit2 && unit(c.Unit2)) ||
			group != nil && c.HasGroup && group(c.Group) || building != nil && c.HasStructure && building(c.Structure) {
			return true
		}
	}
	return unit != nil && slices.ContainsFunc(w.inn.InnQuests, func(q InnQuest) bool {
		row, ok := innKindOf(q.Kind)
		return ok && row.subject == InnSubjectUnit && q.State != innFailed && unit(EntityID(q.Subject))
	})
}

// removedNow reports a unit a script removed in this step. He is off the map, and
// what still runs in the step neither strikes, orders, places nor tells of him.
func (w *World) removedNow(id EntityID) bool {
	return len(w.scripted.leaving) != 0 && slices.Contains(w.scripted.leaving, id)
}

// orderAtLeaving reports a command of or at a unit a script removed in this step.
func (w *World) orderAtLeaving(c Command) bool {
	if len(w.scripted.leaving) == 0 || c.Kind == KindModPress {
		return false
	}
	class := commandKinds[c.Kind]
	bound, structure := class.TargetBinding()
	return class.NamesActor(c) && w.removedNow(c.Entity) || bound && !structure && w.removedNow(EntityID(uint32(c.X)))
}

// takeLeaving takes the units scripts removed in this step out of the World. It
// is the last act of the step: no pass holds an index any more.
func (w *World) takeLeaving() {
	gone := w.scripted.leaving
	if len(gone) == 0 {
		return
	}
	w.scripted.leaving = nil
	w.takeUnits(gone, nil)
	// The call has tried the release of his things, so none is refused here.
	// One who stayed would be off the map for good: he goes back instead.
	for _, id := range gone {
		if i := indexOfEntity(w.entities, id); i >= 0 {
			if x, y, ok := nearestFreeCell(w.entities[i].X, w.entities[i].Y)(w, i); ok {
				w.placeAt(i, x, y)
			}
		}
	}
	w.recountROM2Activity()
}
