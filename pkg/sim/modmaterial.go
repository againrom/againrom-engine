package sim

import "slices"

// RemakeLoadedItems makes anew up to count things of code word and no own
// material that the holder at p has, on the unpublished LOAD candidate, and
// answers how many: the thing in slot p.Owner.Slot, else those of his pack, else
// the first one he wears. Of a larger stack the rest stays as it is.
func (w *World) RemakeLoadedItems(p LoadedPlace, word uint16, count uint32, remake func(ItemInstance) ItemInstance) uint32 {
	r := remaking{w: w, p: p, word: word, left: count, remake: remake}
	r.p.Count, r.p.Index = 0, 0
	var ok bool
	switch {
	case word == 0 || count == 0:
		return 0
	case p.Owner.Kind == SavedOwnerSack:
		ok = r.sack()
	case p.Body:
		ok = r.body()
	default:
		ok = r.actor()
	}
	if !ok || !w.savedMutationValid() {
		return 0
	}
	return count - r.left
}

type remaking struct {
	w      *World
	p      LoadedPlace
	word   uint16
	left   uint32
	remake func(ItemInstance) ItemInstance
}

func (r *remaking) fits(it ItemInstance) bool { return it.Code == r.word && it.Own == 0 && r.left != 0 }

func (r *remaking) made(it ItemInstance) ItemInstance {
	id := it.ObjectID
	it = r.remake(it)
	it.ObjectID = id
	return it
}

// part is n things made anew that leave their stack.
func (r *remaking) part(it ItemInstance, n uint32) ItemStack {
	it.ObjectID, it.NativeRecord = 0, nil
	r.left -= n
	return StackItem(r.made(it), n)
}

// object makes the saved object id anew wherever the World shows it.
func (r *remaking) object(id SavedObjectID) bool {
	row := r.w.savedObjects.item(id)
	if row == nil || row.Retired {
		return false
	}
	before := row.Value.Clone()
	row.Value.ItemInstance = r.made(row.Value.Instance())
	r.left -= min(r.left, row.Value.Count)
	return r.w.syncSavedItemViews(id, before, -1)
}

func (r *remaking) actor() bool {
	w, id := r.w, r.p.Owner.Entity
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return false
	}
	// An item that is taken as off and on again does not wound or drain him.
	hp, mana := w.entities[i].HP, w.entities[i].Mana
	defer func() {
		if e := &w.entities[i]; e.HP != hp {
			e.setCurrentHealth(hp)
		}
		if e := &w.entities[i]; e.Mana != mana {
			e.setCurrentMana(mana)
		}
	}()
	count := r.left
	if r.fits(w.WornAt(id, int(r.p.Owner.Slot))) {
		return r.worn(i, int(r.p.Owner.Slot))
	}
	for k := 0; k < len(w.carried[i]) && r.left != 0; k++ {
		st := w.carried[i][k]
		switch {
		case !r.fits(st.ItemInstance):
		case st.Count > r.left:
			n := r.left
			before := w.beginLoadMutation(i)
			for range n {
				one, ok := w.takeCarriedObject(i, k, false)
				if !ok || one.ObjectID != 0 && w.savedObjects.Dispose(one.ObjectID) != nil {
					return false
				}
			}
			if !w.finishLoadMutation(i, before) {
				return false
			}
			r.p.Owner.Slot = 0
			if _, ok := w.ReturnLoadedItem(r.p, r.part(st.Instance(), n)); !ok {
				return false
			}
		case st.ObjectID != 0:
			if !r.object(st.ObjectID) {
				return false
			}
		default:
			before := w.beginLoadMutation(i)
			w.carried[i][k] = StackItem(r.made(st.Instance()), st.Count)
			r.left -= st.Count
			if !w.finishLoadMutation(i, before) {
				return false
			}
		}
	}
	if r.left != count {
		return true
	}
	for slot := 1; slot <= lastWornSlot; slot++ {
		if r.fits(w.WornAt(id, slot)) {
			return r.worn(i, slot)
		}
	}
	return true
}

func (r *remaking) worn(i, slot int) bool {
	w := r.w
	before := w.beginLoadMutation(i)
	if id := w.entities[i].ID; slot > EquipSlots {
		k := slices.IndexFunc(w.positions[id], func(p Position) bool { return p.Slot == slot })
		if k < 0 {
			return false
		}
		p := w.positions[id][k]
		p.Item = r.made(p.Item)
		r.left--
		return w.SetPositions(id, WithPosition(w.positions[id], p)) && w.finishLoadMutation(i, before)
	}
	if it := w.equipment[i][slot-1]; it.ObjectID != 0 {
		return r.object(it.ObjectID)
	}
	w.equipment[i][slot-1] = r.made(w.equipment[i][slot-1].Clone())
	r.left--
	return w.finishLoadMutation(i, before)
}

func (r *remaking) body() bool {
	w := r.w
	j, ok := w.deadBodyAt(r.p.Owner.Entity)
	if !ok {
		return false
	}
	b := w.deadBodies[j].Clone()
	worn := func(slot int) bool {
		if slot > 0 && slot <= EquipSlots && r.fits(b.Worn[slot-1]) {
			b.Worn[slot-1] = r.made(b.Worn[slot-1])
			r.left--
			return true
		}
		for k, p := range b.Positions {
			if p.Slot == slot && r.fits(p.Item) {
				b.Positions[k].Item = r.made(p.Item)
				r.left--
				return true
			}
		}
		return false
	}
	count := r.left
	if !worn(int(r.p.Owner.Slot)) {
		for k := 0; k < len(b.Carried) && r.left != 0; k++ {
			st := b.Carried[k]
			switch {
			case !r.fits(st.ItemInstance):
			case st.Count <= r.left:
				b.Carried[k] = StackItem(r.made(st.Instance()), st.Count)
				r.left -= st.Count
			case len(b.Carried) < maxBodyCarried:
				b.Carried[k].Count -= r.left
				w.addToBody(&b, r.part(st.Instance(), r.left))
			}
		}
		for slot := 1; slot <= lastWornSlot && r.left == count; slot++ {
			worn(slot)
		}
	}
	return w.RestoreDeadBodies([]DeadBody{b}) == nil
}

func (r *remaking) sack() bool {
	w := r.w
	j := w.savedGroundIndex(r.p.X, r.p.Y)
	if j < 0 {
		return false
	}
	w.unnumberSack(j)
	for k := 0; k < len(w.sacks[j].ItemInstances) && r.left != 0; k++ {
		it := w.sacks[j].ItemInstances[k]
		if !r.fits(it) {
			continue
		}
		if it.ObjectID == 0 {
			units := cloneItems(w.sacks[j].ItemInstances)
			units[k] = r.made(units[k])
			w.sacks[j].ItemInstances, w.sacks[j].Items = units, itemCodes(units)
			r.left--
			continue
		}
		row := w.savedObjects.item(it.ObjectID)
		if row == nil {
			return false
		}
		n := row.Value.Count
		if n <= r.left {
			if !r.object(it.ObjectID) {
				return false
			}
			continue
		}
		rest := StackItem(it, n-r.left)
		rest.ObjectID, rest.NativeRecord = 0, nil
		if _, ok := w.ReturnLoadedItem(r.p, r.part(it, r.left)); !ok {
			return false
		}
		units := w.sacks[j].ItemInstances
		r.p.Index = uint32(slices.IndexFunc(units, func(u ItemInstance) bool { return u.ObjectID == it.ObjectID }))
		r.p.Count = int(n)
		if !w.RemoveLoadedItem(r.p) {
			return false
		}
		_, ok := w.ReturnLoadedItem(r.p, rest)
		return ok
	}
	return true
}
