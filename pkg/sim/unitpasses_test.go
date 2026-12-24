package sim

// unitIDs is the units of the World by id as they stand now.
func (w *World) unitIDs() []EntityID {
	ids := make([]EntityID, len(w.entities))
	for i := range w.entities {
		ids[i] = w.entities[i].ID
	}
	return ids
}

// eachUnit runs one part of a unit's step over every unit by id.
func (w *World) eachUnit(one func(i int)) {
	for _, id := range w.unitIDs() {
		if i := indexOfEntity(w.entities, id); i >= 0 {
			one(i)
		}
	}
}

func stepEffects(w *World) {
	for _, id := range w.unitIDs() {
		w.stepAttachedEffects(id)
	}
}

// stepBooks runs the book casts of every unit and names the released ones.
func stepBooks(w *World, obs *castObs) map[EntityID]bool {
	released := map[EntityID]bool{}
	for _, id := range w.unitIDs() {
		if w.stepBookCast(id, obs) {
			released[id] = true
		}
	}
	return released
}

// awardKills pays the death of each unit as its teardown does.
func awardKills(w *World, ids ...EntityID) {
	for _, id := range ids {
		w.awardKill(indexOfEntity(w.entities, id))
	}
}
