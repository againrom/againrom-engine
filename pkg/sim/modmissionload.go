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
