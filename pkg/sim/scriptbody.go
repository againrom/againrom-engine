package sim

import "slices"

// scriptBag is the row that holds the goods of the unit a script's item arm
// names, when they are not the unit's own: he left the field with a body, or he
// is the corpse of a loaded record. A script still reaches the bag of such a
// body (ITEM-386, R2-ENGINE-6181).
func (w *World) scriptBag(id EntityID) (DeadBody, bool) {
	if indexOfEntity(w.entities, id) >= 0 {
		if !w.originalCorpseEntity(id) {
			return DeadBody{}, false
		}
	} else if !w.leavesDeadBody(id) {
		return DeadBody{}, false
	}
	if at, held := w.deadBodyAt(id); held {
		return w.deadBodies[at].Clone(), true
	}
	return DeadBody{ID: id}, true
}

// scriptUnitHolds reports whether the unit or body id carries an item a script
// means by code (checks 12, 16 and 17).
func (w *World) scriptUnitHolds(id EntityID, code uint16) bool {
	if b, body := w.scriptBag(id); body {
		return w.containerHolds(b.Carried, code)
	}
	i := indexOfEntity(w.entities, id)
	return i >= 0 && w.containerHolds(w.carried[i], code)
}

// addScriptItemToBody puts one item of code in the bag of body b: on the first
// element of the same item, else at the tail.
func (w *World) addScriptItemToBody(b DeadBody, code uint16) {
	item, _ := w.bodyItem(w.scriptItem(code))
	k := slices.IndexFunc(b.Carried, func(st ItemStack) bool {
		return st.Count < maxBodyCount && SameUnit(st.Instance(), item, MergeUnit(w.SpellGame()))
	})
	switch {
	case k >= 0:
		b.Carried[k].Count++
	case len(b.Carried) < maxBodyCarried:
		b.Carried = append(b.Carried, StackItem(item, 1))
	}
	w.storeDeadBody(b)
}

// takeScriptItemFromBody destroys one item of code of the bag of body b.
func (w *World) takeScriptItemFromBody(b DeadBody, code uint16) {
	k := slices.IndexFunc(b.Carried, func(st ItemStack) bool { return w.isScriptItem(st.ItemInstance, code) })
	if k < 0 {
		return
	}
	if b.Carried[k].Count > 1 {
		b.Carried[k].Count--
		w.storeDeadBody(b)
		return
	}
	b.Carried = slices.Delete(b.Carried, k, k+1)
	place := uint32(EquipSlots + k)
	b.Children = slices.DeleteFunc(b.Children, func(c ItemChildren) bool { return c.Place == place })
	for i := range b.Children {
		if b.Children[i].Place > place {
			b.Children[i].Place--
		}
	}
	w.storeDeadBody(b)
}
