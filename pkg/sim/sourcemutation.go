package sim

import "slices"

// publishHeld makes n, a sourceMutationCopy of w, the World and keeps the arrays
// and records of w: the passes of a running step hold references into them.
func (w *World) publishHeld(n World) {
	holdArray(w.entities, &n.entities)
	holdArray(w.carried, &n.carried)
	holdArray(w.equipment, &n.equipment)
	holdArray(w.attached, &n.attached)
	holdArray(w.scrollCasts, &n.scrollCasts)
	holdArray(w.routes, &n.routes)
	holdArray(w.sacks, &n.sacks)
	holdArray(w.grid, &n.grid)
	holdArray(w.cost, &n.cost)
	holdArray(w.cellTails, &n.cellTails)
	holdArray(w.cellRecords, &n.cellRecords)
	holdArray(w.savedStructureCells, &n.savedStructureCells)
	g := w.savedGroups
	holdArray(g.Groups, &n.savedGroups.Groups)
	holdArray(g.Orders, &n.savedGroups.Orders)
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
	n.entities = append([]Entity(nil), w.entities...)
	n.carried = append([][]ItemStack(nil), w.carried...)
	for j := range n.carried {
		n.carried[j] = cloneStacks(w.carried[j])
	}
	n.equipment = append([][EquipSlots]ItemInstance(nil), w.equipment...)
	for j := range n.equipment {
		n.equipment[j] = cloneEquipment(w.equipment[j])
	}
	n.attached = append([]ActiveEffect(nil), w.attached...)
	n.scrollCasts = append([]ScrollCast(nil), w.scrollCasts...)
	n.routes = append([][]cell(nil), w.routes...)
	return n
}
