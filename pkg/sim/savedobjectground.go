package sim

import (
	"encoding/binary"
	"slices"
)

func (w *World) syncSavedSackSlots(j int) bool {
	s := &w.sacks[j]
	c := w.savedObjects.container(SavedObjectOwner{Kind: SavedOwnerSack, Object: s.ObjectID})
	c.Items = nil
	for at := 0; at < len(s.ItemInstances); {
		id := s.ItemInstances[at].ObjectID
		c.Items = append(c.Items, id)
		if id == 0 {
			at++
			c.Coverage.Unknown |= SavedUnknownContainerLoad | SavedUnknownMergePolicy
		} else {
			row := w.savedObjects.item(id)
			if row == nil || row.Value.Count == 0 || uint64(row.Value.Count) > uint64(len(s.ItemInstances)-at) {
				return false
			}
			for k := uint32(0); k < row.Value.Count; k++ {
				if s.ItemInstances[at+int(k)].ObjectID != id {
					return false
				}
			}
			at += int(row.Value.Count)
		}
	}
	return true
}

// New native Sacks have native identities but no fabricated original Token
// constructor fields or cell registration keys beyond the ITEM-SACK-010
// value slot (SackTokenValue), which every successful mutation below
// recomputes rather than leaving at its zero construction value. Existing
// source Sacks retain their exact row. The enclosing item operation owns
// this whole candidate. In the second game nothing on the ground has a number
// (groundByValue).
func (w *World) putGroundObject(x, y int32, gold int64, item ItemStack, adopt ...bool) bool {
	return w.putGroundObjectAt(-1, x, y, gold, item, adopt...)
}

func (w *World) putGroundObjectAt(active int, x, y int32, gold int64, item ItemStack, adopt ...bool) bool {
	if w.savedObjects == nil || sackFault(w.bounds, Sack{X: x, Y: y}) != nil {
		return false
	}
	if w.groundByValue() {
		if gold != 0 || item.Count == 0 {
			w.pourSack(x, y, gold, nil)
		}
		units, ok := w.unnumbered(item)
		if ok && len(units) != 0 {
			w.layByHand(x, y, units)
		}
		return ok
	}
	j, fresh := w.pourSack(x, y, gold, nil)
	s := &w.sacks[j]
	if s.ObjectID == 0 {
		id, err := w.savedObjects.mint()
		if err != nil {
			return false
		}
		s.ObjectID = id
		// SAV-655, SAV-1093: an original Sack token carries mask 2 at
		// Token+0x18. The row takes the id the Sack holds.
		if s.runtimeID == 0 {
			s.runtimeID = w.allocateRuntimeID()
		}
		token := SavedObjectToken{RuntimeID: s.runtimeID, T18: 2}
		s.runtimeID = 0
		binary.LittleEndian.PutUint16(token.Position[2:], uint16(x)|uint16(y)<<8)
		w.savedObjects.Sacks = append(w.savedObjects.Sacks, SavedSackObject{ID: id, Origin: SavedObjectOrigin{Kind: SavedObjectGenerated}, Token: token, Gold: s.Gold, Coverage: SavedObjectCoverage{Unknown: SavedUnknownToken}})
		w.savedObjects.SackRoots = append(w.savedObjects.SackRoots, id)
		w.savedObjects.Containers = append(w.savedObjects.Containers, SavedObjectContainer{Owner: SavedObjectOwner{Kind: SavedOwnerSack, Object: id}, Present: true, InsertIndex: s.Index.Field(FreshPackIndex(w.SpellGame())), Coverage: SavedObjectCoverage{Unknown: SavedUnknownContainerLoad | SavedUnknownMergePolicy}})
		s.Index = 0
	}
	if !w.syncSavedSackSlots(j) {
		return false
	}
	c := w.savedObjects.container(SavedObjectOwner{Kind: SavedOwnerSack, Object: s.ObjectID})
	if item.Count == 0 {
		w.savedObjects.sack(s.ObjectID).Token.T1C = w.sackRecordValue(*s)
		return true
	}
	if item.ObjectID == 0 {
		units := slices.Repeat([]ItemInstance{item.Instance()}, int(item.Count))
		if fresh || len(adopt) != 0 && adopt[0] {
			s.ItemInstances = append(s.ItemInstances, cloneItems(units)...)
		} else {
			s.ItemInstances = w.addToSack(*s, units)
		}
		if !w.syncSavedSackSlots(j) {
			return false
		}
		c.Coverage.Unknown |= SavedUnknownContainerLoad | SavedUnknownMergePolicy
		c.weight(item, item.Count, true)
		s.Items = itemCodes(s.ItemInstances)
		w.savedObjects.sack(s.ObjectID).Token.T1C = w.sackRecordValue(*s)
		return true
	}
	policy := w.savedMergePolicy()
	if fresh || len(adopt) != 0 && adopt[0] {
		policy = SavedMergeNone
	}
	// A drain into a new Sack keeps the pack's order; any other add enters at
	// the Sack's insert index, which stays (ITEM-256).
	index := c.InsertIndex
	if policy == SavedMergeNone {
		c.InsertIndex = uint32(len(c.Items))
	}
	unbound := make([]ItemInstance, 0)
	for _, value := range s.ItemInstances {
		if value.ObjectID == 0 {
			unbound = append(unbound, value)
		}
	}
	previous := make(map[SavedObjectID]ItemStack, len(c.Items))
	for _, id := range c.Items {
		if row := w.savedObjects.item(id); row != nil {
			previous[id] = row.Value.Clone()
		}
	}
	retained, err := w.savedObjects.Insert(item.ObjectID, c.Owner, policy)
	if err != nil {
		return false
	}
	if retained != item.ObjectID && !w.syncSavedItemViews(retained, previous[retained], active) {
		return false
	}
	c = w.savedObjects.container(SavedObjectOwner{Kind: SavedOwnerSack, Object: s.ObjectID})
	c.InsertIndex = index
	s.ItemInstances = nil
	for _, id := range c.Items {
		if id == 0 {
			if len(unbound) == 0 {
				return false
			}
			s.ItemInstances = append(s.ItemInstances, unbound[0].Clone())
			unbound = unbound[1:]
			continue
		}
		value := w.savedObjects.item(id).Value
		for range value.Count {
			s.ItemInstances = append(s.ItemInstances, value.Instance())
		}
	}
	s.Items = itemCodes(s.ItemInstances)
	w.savedObjects.sack(s.ObjectID).Token.T1C = w.sackRecordValue(*s)
	return len(unbound) == 0
}

func (w *World) savedDropCell(i int, x, y int32) (int32, int32, bool) {
	return w.dropWindowCell(i, x, y)
}

func (w *World) dropSavedCarried(i, index int, x, y int32, whole bool) bool {
	x, y, ok := w.savedDropCell(i, x, y)
	if !ok || !w.sourceMutationReady(i) {
		return false
	}
	before := w.beginLoadMutation(i)
	item, ok := w.takeCarriedObject(i, index, whole)
	if !ok || !w.putGroundObjectAt(i, x, y, 0, item) || !w.finishLoadMutation(i, before) {
		return false
	}
	w.keepSack(x, y)
	return w.savedMutationValid()
}

// dropSavedPack is script action 20's drop at the actor's feet; an empty pack
// leaves its sack too (TRIG-DROPALL-024).
func (w *World) dropSavedPack(i int) bool {
	x, y, index := w.entities[i].X, w.entities[i].Y, w.packIndex(i)
	if !w.dropSavedPackAt(i, 0, x, y) {
		return false
	}
	if w.savedGroundIndex(x, y) < 0 {
		w.pourPack(x, y, 0, nil, index)
	}
	return true
}

// A newly created Sack adopts the whole source container's ordered objects.
// An existing Sack receives the repeated one-unit drain instead.
func (w *World) dropSavedPackAt(i int, gold int64, x, y int32) bool {
	if sackFault(w.bounds, Sack{X: x, Y: y}) != nil {
		return false
	}
	if w.groundByValue() {
		index := w.packIndex(i)
		var items []ItemInstance
		for len(w.carried[i]) > 0 {
			item, ok := w.takeCarriedObject(i, 0, true)
			if !ok {
				return false
			}
			units, ok := w.unnumbered(item)
			if !ok {
				return false
			}
			items = append(items, units...)
		}
		if gold != 0 || len(items) != 0 {
			w.pourPack(x, y, gold, items, index)
		}
		return true
	}
	existing := w.savedGroundIndex(x, y) >= 0
	index := w.drainedPackIndex(i)
	var adopted *SavedObjectContainer
	if c := w.savedObjects.container(w.savedPackOwner(i)); c != nil && !existing {
		copy := *c
		copy.Items = slices.Clone(c.Items)
		adopted = &copy
	}
	first := true
	for len(w.carried[i]) > 0 {
		item, ok := w.takeCarriedObject(i, 0, !existing)
		if !ok || !w.putGroundObjectAt(i, x, y, gold, item, !existing) {
			return false
		}
		gold, first = 0, false
	}
	if first && gold != 0 && !w.putGroundObjectAt(i, x, y, gold, ItemStack{}) {
		return false
	}
	if j := w.savedGroundIndex(x, y); !existing && j >= 0 {
		c := w.savedObjects.container(SavedObjectOwner{Kind: SavedOwnerSack, Object: w.sacks[j].ObjectID})
		c.InsertIndex = index
		if adopted != nil && !first {
			c.Accumulator, c.Coverage = adopted.Accumulator, adopted.Coverage
		}
	}
	return true
}

// drainedPackIndex is actor i's pack index over the places his pack takes in
// a bound Sack, where an unbound stack takes one place for each unit.
func (w *World) drainedPackIndex(i int) uint32 {
	index := w.savedPackIndex(i)
	if PackIndexOf(index) == 0 {
		return index
	}
	for _, st := range w.carried[i][:PackIndexOf(index).Place(len(w.carried[i]))] {
		if st.ObjectID == 0 {
			index += st.Count - 1
		}
	}
	return index
}

func (w *World) disposeSavedPack(i int) bool {
	for len(w.carried[i]) > 0 {
		item, ok := w.takeCarriedObject(i, 0, true)
		if !ok || item.ObjectID != 0 && w.savedObjects.Dispose(item.ObjectID) != nil {
			return false
		}
	}
	return true
}

// dropDeathPackAt is dropSavedPackAt for a death bag: where the cell's sack
// refuses it (deathSackRefuses) its objects are disposed of and only its
// gold is added.
func (w *World) dropDeathPackAt(i int, gold int64, x, y int32) bool {
	if w.deathSackRefuses(x, y) && !w.disposeSavedPack(i) {
		return false
	}
	held := gold != 0 || len(w.carried[i]) != 0
	if !w.dropSavedPackAt(i, gold, x, y) {
		return false
	}
	if held {
		w.markHeroSack(i, x, y)
	}
	return true
}

func (w *World) terminalSavedNative(i int, x, y int32, validCell bool) bool {
	e := &w.entities[i]
	if !validCell && !w.discardsCorpseLoot(*e) {
		return true
	}
	before := w.beginLoadMutation(i)
	purse := w.takeDeathPurse(i)
	for at := range wornInOrder(&w.equipment[i], slotSecond, w.positions[w.entities[i].ID]...) {
		slot := at + 1
		item := w.wornItem(i, slot)
		if item.Empty() {
			continue
		}
		if slot == 1 && item.innateWeapon() {
			continue
		}
		if !w.takeWornObject(i, slot, item) || !w.clearWorn(i, slot) {
			return false
		}
		if !w.takeOffWorn(i, slot, &item) || !w.addCarried(i, StackItem(item, 1)) {
			return false
		}
	}
	syncWeaponItem(e, ItemInstance{})
	if w.discardsCorpseLoot(*e) && !w.disposeSavedPack(i) {
		return false
	}
	if validCell {
		gold, item, rolled := w.deathRoll(i)
		if rolled && !w.addCarried(i, StackItem(item, 1)) || !w.dropDeathPackAt(i, gold+purse, x, y) {
			return false
		}
	}
	w.newPack(i)
	return w.finishLoadMutation(i, before)
}
