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

// addScriptItemToBody puts one item of code in the bag of body b.
func (w *World) addScriptItemToBody(b DeadBody, code uint16) {
	w.addToBody(&b, StackItem(w.scriptItem(code), 1))
	w.storeDeadBody(b)
}

// addToBody puts st in b's bag: on the first element of the same item, else at
// the tail.
func (w *World) addToBody(b *DeadBody, st ItemStack) {
	item, owned := w.bodyItem(st.Instance())
	for _, part := range splitBodyStack(StackItem(item, st.Count)) {
		k := slices.IndexFunc(b.Carried, func(held ItemStack) bool {
			return held.Count+part.Count <= maxBodyCount && SameUnit(held.Instance(), item, MergeUnit(w.SpellGame()))
		})
		switch {
		case k >= 0:
			b.Carried[k].Count += part.Count
			b.Carried[k].TakeStatedPrice(part.Price)
		case len(b.Carried) < maxBodyCarried:
			if len(owned.Effects) != 0 || owned.Spell != 0 {
				owned.Place = uint32(EquipSlots + len(b.Carried))
				b.Children = append(b.Children, owned)
			}
			b.Carried = append(b.Carried, part)
		}
		owned = ItemChildren{}
	}
}

// takeScriptItemFromBody destroys one item of code of the bag of body b.
func (w *World) takeScriptItemFromBody(b DeadBody, code uint16) {
	if k := slices.IndexFunc(b.Carried, func(st ItemStack) bool { return w.isScriptItem(st.ItemInstance, code) }); k >= 0 {
		b.takeCarried(k, false)
		w.storeDeadBody(b)
	}
}

// takeCarried takes one item, or the whole element, off place k of the bag. The
// objects the element owned end with its place.
func (b *DeadBody) takeCarried(k int, whole bool) ItemStack {
	out := b.Carried[k].Clone()
	out.NativeRecord = nil
	if !whole && out.Count > 1 {
		b.Carried[k].Count--
		out.Count = 1
		return out
	}
	b.Carried = slices.Delete(b.Carried, k, k+1)
	place := uint32(EquipSlots + k)
	b.Children = slices.DeleteFunc(b.Children, func(c ItemChildren) bool { return c.Place == place })
	for i := range b.Children {
		if b.Children[i].Place > place {
			b.Children[i].Place--
		}
	}
	return out
}

// moveBodyGoods is script actions 11 and 28 where the giver or the receiver is
// a body: the first item of the action's code, or with all the whole bag. It
// reports false when both are units.
func (w *World) moveBodyGoods(in ScriptInstant, all bool) bool {
	if !in.HasUnit || !in.HasUnit2 || !all && (!in.HasItem || in.Item == 0) {
		return false
	}
	from, fromBody := w.scriptBag(in.Unit)
	to, toBody := w.scriptBag(in.Unit2)
	if !fromBody && !toBody {
		return false
	}
	side := indexOfEntity(w.entities, in.Unit2)
	if toBody {
		side = indexOfEntity(w.entities, in.Unit)
	}
	unit := !fromBody || !toBody
	if in.Unit == in.Unit2 || unit && (side < 0 || !toBody && !w.hasActorContainer(side) || !w.sourceMutationReady(side)) {
		return true
	}
	n := w.sourceMutationCopy(max(side, 0))
	var load loadMutation
	if unit {
		load = n.beginLoadMutation(side)
	}
	stock := func() []ItemStack {
		if fromBody {
			return from.Carried
		}
		return n.carried[side]
	}
	room := len(to.Carried)
	if !toBody {
		room = len(n.carried[side])
	}
	bound := n.game.scriptLimits().GiveAllEntries
	lost := all && bound > 0 && room >= bound // R2-ENGINE-2344
	for k := 0; len(stock()) > 0; {
		if !all {
			if k = slices.IndexFunc(stock(), func(st ItemStack) bool { return w.isScriptItem(st.ItemInstance, in.Item) }); k < 0 {
				return true
			}
		}
		var item ItemStack
		if fromBody {
			item = from.takeCarried(k, all)
		} else {
			var ok bool
			if item, ok = n.takeCarriedObject(side, k, all || n.carried[side][k].Count <= 1); !ok {
				return true
			}
		}
		switch {
		case lost:
		case toBody:
			n.addToBody(&to, item)
		case !n.addCarried(side, item):
			return true
		}
		if !fromBody && item.ObjectID != 0 && n.savedObjects.Dispose(item.ObjectID) != nil {
			return true
		}
		if !all {
			break
		}
	}
	if unit && !n.finishLoadMutation(side, load) || !n.savedMutationValid() {
		return true
	}
	if fromBody {
		n.storeDeadBody(from)
	}
	if toBody {
		n.storeDeadBody(to)
	}
	*w = n
	return true
}

// dropBodyBag is script action 20 on body b: its bag goes to the sack on its
// cell, one unit after another.
func (w *World) dropBodyBag(b DeadBody) {
	x, y, ok := w.bodyCell(b)
	if !ok || sackFault(w.bounds, Sack{X: x, Y: y}) != nil {
		return
	}
	var items []ItemInstance
	for len(b.Carried) > 0 {
		items = append(items, expandItems([]ItemStack{b.takeCarried(0, true)})...)
	}
	w.storeDeadBody(b)
	w.pourPack(x, y, 0, items, 0)
}

// bodyCell is where body b lies.
func (w *World) bodyCell(b DeadBody) (x, y int32, ok bool) {
	if i := indexOfEntity(w.entities, b.ID); i >= 0 {
		return w.entities[i].X, w.entities[i].Y, true
	}
	if b.Body != nil {
		return b.Body.X, b.Body.Y, true
	}
	for _, row := range w.currentTerminalActors {
		if row.ID == b.ID {
			return int32(row.Cell & 0xff), int32(row.Cell >> 8), true
		}
	}
	for _, row := range w.originalDead {
		if row.ID == b.ID {
			return int32(row.terminal.Cell & 0xff), int32(row.terminal.Cell >> 8), true
		}
	}
	return 0, 0, false
}
