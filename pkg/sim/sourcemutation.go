package sim

import "slices"

// publishHeld makes n, a sourceMutationCopy of w, the World and keeps the arrays
// and records of w: the passes of a running step hold references into them.
func (w *World) publishHeld(n World) {
	holdGrown(w.entities, &n.entities)
	holdGrown(w.carried, &n.carried)
	holdGrown(w.equipment, &n.equipment)
	holdArray(w.attached, &n.attached)
	holdArray(w.scrollCasts, &n.scrollCasts)
	holdGrown(w.routes, &n.routes)
	holdArray(w.sacks, &n.sacks)
	holdArray(w.grid, &n.grid)
	holdArray(w.cost, &n.cost)
	holdArray(w.cellTails, &n.cellTails)
	holdArray(w.cellRecords, &n.cellRecords)
	holdArray(w.savedStructureCells, &n.savedStructureCells)
	g := w.savedGroups
	holdArray(g.Groups, &n.savedGroups.Groups)
	holdGrown(g.Orders, &n.savedGroups.Orders)
	holdArray(g.Players, &n.savedGroups.Players)
	holdRecord(g, &n.savedGroups)
	if m := w.savedMotion; m != nil && n.savedMotion != nil {
		holdArray(m.Motions, &n.savedMotion.Motions)
		holdArray(m.Blocks, &n.savedMotion.Blocks)
		holdRecord(m, &n.savedMotion)
	}
	holdRecord(w.savedCellPlanes, &n.savedCellPlanes)
	holdRecord(w.damageObservation, &n.damageObservation)
	*w = n
}

func holdArray[T any](held []T, made *[]T) {
	if len(held) == len(*made) {
		copy(held, *made)
		*made = held
	}
}

// holdGrown is holdArray for an array that may have taken a new unit at its end.
// Groups are no such array: a new one stands among the others.
func holdGrown[T any](held []T, made *[]T) {
	if n := len(*made); len(held) <= n && n <= cap(held) {
		holdArray(held[:n], made)
	}
}

func holdRecord[T any](held *T, made **T) {
	if held != nil && *made != nil {
		*held = **made
		*made = held
	}
}

// sourceMutationCopy isolates the owners touched by an item producer. The
// caller publishes this candidate only after all source callbacks succeed.
// Death normalization runs after commit, never against the shallow shared
// sack/script/AI owners of this bounded candidate.
func (w *World) sourceMutationCopy(i int) World {
	n := *w
	if w.damageObservation != nil {
		n.damageObservation = &damageObservation{events: slices.Clone(w.damageObservation.events), texts: slices.Clone(w.damageObservation.texts)}
	}
	n.savedGroups = cloneSavedGroups(w.savedGroups)
	if g := n.savedGroups; g != nil && w.scripted.listens {
		g.Orders = withRoom(g.Orders)
	}
	n.savedObjects = w.savedObjects.Clone()
	n.savedMotion = cloneActorMotions(w.savedMotion)
	n.cellRecords = slices.Clone(w.cellRecords)
	if w.savedCellPlanes != nil {
		planes := *w.savedCellPlanes
		n.savedCellPlanes = &planes
	}
	n.sacks = make([]Sack, len(w.sacks))
	for j, sack := range w.sacks {
		n.sacks[j] = makeSack(sack.X, sack.Y, sack.Gold, sack.ItemInstances)
		n.sacks[j].ObjectID = sack.ObjectID
		n.sacks[j].runtimeID, n.sacks[j].kept, n.sacks[j].Index, n.sacks[j].laid = sack.runtimeID, sack.kept, sack.Index, sack.laid
	}
	n.grid = append([]byte(nil), w.grid...)
	n.cost = append([]byte(nil), w.cost...)
	n.cellTails = append([]cellTail(nil), w.cellTails...)
	n.savedStructureCells = append([]SavedStructureCell(nil), w.savedStructureCells...)
	n.rebuildStructureSlots()
	n.entities = cloneRoom(w.entities)
	n.carried = cloneRoom(w.carried)
	for j := range n.carried {
		n.carried[j] = cloneStacks(w.carried[j])
	}
	n.equipment = cloneRoom(w.equipment)
	for j := range n.equipment {
		n.equipment[j] = cloneEquipment(w.equipment[j])
	}
	n.attached = append([]ActiveEffect(nil), w.attached...)
	n.scrollCasts = append([]ScrollCast(nil), w.scrollCasts...)
	n.routes = cloneRoom(w.routes)
	return n
}
