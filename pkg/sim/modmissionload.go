package sim

import "slices"

func (w *World) releaseEquipment(i, slot int, accept func(ItemInstance) bool) bool {
	if w.entities[i].ActorLoad.Source.Class != 0 {
		item, ok := w.sourceUnequipCommand(i, slot, false)
		return ok && accept(item)
	}
	before := w.beginLoadMutation(i)
	item := w.wornItem(i, slot)
	if item.Empty() || !w.takeWornObject(i, slot, item) || !w.clearWorn(i, slot) {
		return false
	}
	w.applyEquipmentItemState(&w.entities[i], item, ItemInstance{}, w.spells, w.damageObservation)
	if slot == slotWeapon+1 {
		syncWeaponItem(&w.entities[i], ItemInstance{})
	}
	return w.takeOffWorn(i, slot, &item) && accept(item) && w.finishLoadMutation(i, before)
}

// LoadedPlace is a location before the current graph removes temporary object IDs.
type LoadedPlace struct {
	SavedItemLocation
	Body  bool
	X, Y  int32
	Count int
}

// RemoveLoadedItem operates on the unpublished LOAD candidate. Remove later slots first.
func (w *World) RemoveLoadedItem(p LoadedPlace) bool {
	id, k, slot := p.Owner.Entity, int(p.Index), int(p.Owner.Slot)
	if p.Body {
		j, ok := w.deadBodyAt(id)
		if !ok {
			return false
		}
		b := w.deadBodies[j].Clone()
		if slot != 0 {
			if slot > EquipSlots || b.Worn[slot-1].Empty() {
				return false
			}
			b.Worn[slot-1] = ItemInstance{}
			b.Children = slices.DeleteFunc(b.Children, func(c ItemChildren) bool { return int(c.Place) == slot-1 })
		} else if k < len(b.Carried) {
			b.takeCarried(k, true)
		} else {
			return false
		}
		return w.RestoreDeadBodies([]DeadBody{b}) == nil
	}
	dispose := func(id SavedObjectID) bool { return id == 0 || w.savedObjects.Dispose(id) == nil }
	if p.Owner.Kind == SavedOwnerSack {
		j := w.savedGroundIndex(p.X, p.Y)
		if j < 0 {
			return false
		}
		s := &w.sacks[j]
		if k >= len(s.ItemInstances) || p.Count <= 0 || p.Count > len(s.ItemInstances)-k {
			return false
		}
		if s.Gold == 0 && p.Count == len(s.ItemInstances) {
			return w.discardSackAt(j)
		}
		if s.ObjectID != 0 {
			owner := SavedObjectOwner{Kind: SavedOwnerSack, Object: s.ObjectID}
			if !w.syncSavedSackSlots(j) {
				return false
			}
			c := w.savedObjects.container(owner)
			if item := s.ItemInstances[k].ObjectID; item != 0 {
				row := w.savedObjects.item(item)
				at := slices.Index(c.Items, item)
				if row == nil || at < 0 || int(row.Value.Count) != p.Count {
					return false
				}
				if _, err := w.savedObjects.TakeWholeAt(item, SavedItemLocation{owner, uint32(at)}, row.Value); err != nil || !dispose(item) {
					return false
				}
			}
		}
		s.ItemInstances = slices.Delete(s.ItemInstances, k, k+p.Count)
		s.Items = itemCodes(s.ItemInstances)
		if s.ObjectID != 0 {
			if !w.syncSavedSackSlots(j) {
				return false
			}
			w.savedObjects.sack(s.ObjectID).Token.T1C = w.sackRecordValue(*s)
		}
		return w.savedMutationValid()
	}
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return false
	}
	if slot != 0 {
		return slot <= EquipSlots && w.releaseEquipment(i, slot, func(item ItemInstance) bool { return dispose(item.ObjectID) }) && w.savedMutationValid()
	}
	before := w.beginLoadMutation(i)
	item, ok := w.takeCarriedObject(i, k, true)
	return ok && dispose(item.ObjectID) && w.finishLoadMutation(i, before) && w.savedMutationValid()
}

// RemoveLoadedPosition packs or removes the item from a lost slot.
func (w *World) RemoveLoadedPosition(id EntityID, body bool, p Position, keep bool) bool {
	if body {
		if !keep {
			return true
		}
		b := DeadBody{ID: id}
		if j, ok := w.deadBodyAt(id); ok {
			b = w.deadBodies[j].Clone()
		}
		if len(b.Carried) >= maxBodyCarried {
			return false
		}
		w.addToBody(&b, StackItem(p.Item, 1))
		return w.RestoreDeadBodies([]DeadBody{b}) == nil
	}
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return false
	}
	if !w.SetPositions(id, WithPosition(w.positions[id], p)) {
		return false
	}
	if keep && w.entities[i].ActorLoad.Source.Class != 0 {
		_, ok := w.sourceUnequipCommand(i, p.Slot, true)
		return ok && w.savedMutationValid()
	}
	return w.releaseEquipment(i, p.Slot, func(item ItemInstance) bool {
		if keep {
			return w.addCarried(i, StackItem(item, 1))
		}
		return item.ObjectID == 0 || w.savedObjects.Dispose(item.ObjectID) == nil
	}) && w.savedMutationValid()
}

type LoadedSpells struct {
	Entity EntityID
	Known  uint32
	Auto   AutoSpells
}

// TakeLoadedSpells takes the spells of gone out of every book and series of the
// unpublished LOAD candidate, with the casts that wait their turn.
func (w *World) TakeLoadedSpells(gone uint32) (out []LoadedSpells) {
	add := func(row LoadedSpells) bool {
		held := row.Known != 0 || !row.Auto.Empty()
		if held {
			out = append(out, row)
		}
		return held
	}
	for i := range w.entities {
		if row := w.entities[i].takeSpells(gone); add(row) && row.Known != 0 {
			w.refreshSavedBookRoots(i)
		}
	}
	for _, b := range w.deadBodies {
		if b.Body == nil {
			continue
		}
		if e := Entity(*b.Body); add(e.takeSpells(gone)) {
			w.storeBody(b, e)
		}
	}
	return out
}

func (e *Entity) takeSpells(gone uint32) LoadedSpells {
	row := LoadedSpells{Entity: e.ID, Known: e.KnownSpells & gone}
	for _, id := range e.AutoSpells.IDs() {
		if gone&(1<<id) != 0 {
			row.Auto, e.AutoSpells = row.Auto.with(id), e.AutoSpells.Without(id)
		}
	}
	if p := e.PendingOrder; p.IsCastRow() && gone&(1<<p.Spell) != 0 {
		e.PendingOrder = PendingOrder{}
	}
	if row.Known != 0 {
		e.Book, e.KnownSpells = e.Book.Forget(e.KnownSpells, gone)
	}
	return row
}

func (w *World) storeBody(b DeadBody, e Entity) {
	b, body := b.Clone(), BodyEntity(e)
	b.Body = &body
	w.storeDeadBody(b)
}

// ReturnLoadedSpell gives a spell back to a unit or to a kept body.
func (w *World) ReturnLoadedSpell(id EntityID, spell uint16, known, auto bool) bool {
	if _, ok := w.findSpell(uint32(spell)); !ok {
		return false
	}
	if i := indexOfEntity(w.entities, id); i >= 0 {
		if known && !w.CheatSpell(id, spell) {
			return false
		}
		if auto {
			w.entities[i].AutoSpells = w.entities[i].AutoSpells.with(spell)
		}
		return true
	}
	j, held := w.deadBodyAt(id)
	if !held || w.deadBodies[j].Body == nil {
		return false
	}
	e := Entity(*w.deadBodies[j].Body)
	if known {
		if storeBookSpell(&e, spell, w.spells); !knowsSpell(e, uint32(spell)) {
			return false
		}
	}
	if auto {
		e.AutoSpells = e.AutoSpells.with(spell)
	}
	w.storeBody(w.deadBodies[j], e)
	return true
}

// ReturnLoadedItem gives item back at the place p, on the unpublished LOAD
// candidate: into a sack that still lies there, a kept body or a unit's pack,
// from which it goes on the unit's slot if that is free. It enters a pack last,
// so several come back in the order given. ok is false where the place takes
// nothing.
func (w *World) ReturnLoadedItem(p LoadedPlace, item ItemStack) (worn, ok bool) {
	id := p.Owner.Entity
	switch {
	case item.Empty() || item.Count == 0:
		return false, false
	case p.Owner.Kind == SavedOwnerSack:
		if w.savedGroundIndex(p.X, p.Y) < 0 {
			return false, false
		}
		units := make([]ItemInstance, item.Count)
		for i := range units {
			units[i] = item.Instance()
		}
		w.pourSack(p.X, p.Y, 0, units)
		return false, w.savedMutationValid()
	case p.Body:
		j, found := w.deadBodyAt(id)
		if !found || len(w.deadBodies[j].Carried) >= maxBodyCarried {
			return false, false
		}
		b := w.deadBodies[j].Clone()
		w.addToBody(&b, item)
		return false, w.RestoreDeadBodies([]DeadBody{b}) == nil
	}
	i, slot := indexOfEntity(w.entities, id), int(p.Owner.Slot)
	if i < 0 {
		return false, false
	}
	stored, own := w.packIndex(i) != 0, w.savedPackIndex(i)
	if stored {
		w.storeInsertIndex(i, uint32(len(w.carried[i])))
	}
	added := w.CheatAddItem(id, item)
	if stored {
		w.storeInsertIndex(i, own)
	}
	if !added {
		return false, false
	}
	if slot == 0 || !w.wornItem(i, slot).Empty() {
		return false, true
	}
	if rule := w.equipmentDisplacement; rule != nil && slot <= EquipSlots && rule(slot, item.Instance(), w.equipment[i]) != 0 {
		return false, true
	}
	k := slices.IndexFunc(w.carried[i], func(held ItemStack) bool {
		return SameUnit(held.Instance(), item.Instance(), MergeUnit(w.SpellGame()))
	})
	return k >= 0 && w.equip(i, k, slot, 0), true
}
