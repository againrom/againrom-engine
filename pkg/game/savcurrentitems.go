package game

import (
	"againrom/pkg/intmath"
	"againrom/pkg/savedclass"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Coverage records original-constructor uncertainty, not absent current values.
// This export view retains the native registry and emits every current operand.
// Bound stacks retain one identity; their native count width is supplemented.
// Unbound wide stacks occupy adjacent word-count records.
func projectCurrentItemGraph(state *SnapshotSAVDocument, world *sim.World, tables ...*mapload.Table) error {
	return projectCurrentItemGraphMode(state, world, false, tables...)
}

// projectCurrentItemGraphForSave resolves source-only ground roots while
// constructing the explicit current SAV document. Ordinary snapshots retain
// ambiguous source roots so a later producer cannot appear to have selected
// one original owner.
func projectCurrentItemGraphForSave(state *SnapshotSAVDocument, world *sim.World, tables ...*mapload.Table) error {
	return projectCurrentItemGraphMode(state, world, true, tables...)
}

func projectCurrentItemGraphMode(state *SnapshotSAVDocument, world *sim.World, forSave bool, tables ...*mapload.Table) error {
	if err := rejectRetiringSackAliases(state, world); err != nil {
		return err
	}
	if state.Objects == nil {
		state.Objects = &SnapshotSAVObjectBindings{Version: 2}
	}
	if a, err := readCurrentActions(state.Document); err != nil {
		return err
	} else if a != nil {
		a.Ownership = nil
		b, err := json.Marshal(a)
		if err != nil {
			return err
		}
		if err := sav.SetNativeActions(&state.Document.State, b); err != nil {
			return err
		}
	}
	r := world.SavedObjects()
	if r == nil {
		r = &sim.SavedObjects{Version: sim.SavedObjectsVersion, NextID: 1}
	}
	if err := r.ValidateNoInFlight(); err != nil {
		return err
	}
	nativeContainers := r.Containers
	packs := make(map[sim.SavedObjectOwner]bool, len(nativeContainers))
	for _, c := range nativeContainers {
		packs[c.Owner] = true
	}
	var sources map[sim.EntityID]sim.OriginalDeadSource
	for _, a := range state.Actors {
		if a.Retired {
			continue
		}
		owner := sim.SavedObjectOwner{Kind: sim.SavedOwnerActorPack, Entity: a.EntityID}
		if !packs[owner] {
			packs[owner] = true
			values, _ := world.CarriedStacks(a.EntityID)
			c := sim.SavedObjectContainer{Owner: owner, Present: true, InsertIndex: world.PackIndex(a.EntityID).Field(sim.NewPackIndex)}
			if sources == nil {
				sources = make(map[sim.EntityID]sim.OriginalDeadSource)
				for _, body := range world.OriginalDeadActors() {
					sources[body.ID] = body.Source
				}
			}
			if source, ok := sources[a.EntityID]; ok {
				c.Present = source.ContainerPresent
				c.InsertIndex, c.Accumulator = source.ContainerTail[0], int32(source.ContainerTail[1])
			}
			for _, v := range values {
				c.Items = append(c.Items, v.ObjectID)
			}
			// The world's sum counts table-weighted items.
			carried, _ := world.ContainerWeight(a.EntityID)
			c.Accumulator += carried
			if e, ok := world.Entity(a.EntityID); ok && e.ActorLoad.Present {
				c.Present = e.ActorLoad.ContainerPresent
				c.InsertIndex, c.Accumulator = e.ActorLoad.InsertIndex, e.ActorLoad.Accumulator
			}
			r.Containers = append(r.Containers, c)
		}
	}
	reservation := *state.Document
	reservation.Objects = slices.Clone(reservation.Objects)
	for _, item := range r.Items {
		reservation.Objects = append(reservation.Objects, savedObjectRecord("Item", &item.Token))
	}
	for _, effect := range r.Effects {
		reservation.Objects = append(reservation.Objects, savedCurrentEffectRecord(effect))
	}
	for _, spell := range r.Spells {
		reservation.Objects = append(reservation.Objects, savedCurrentSpellRecord(spell))
	}
	for _, sack := range r.Sacks {
		reservation.Objects = append(reservation.Objects, savedObjectRecord("Sack", &sack.Token))
	}
	keys, err := sav.ReserveDocumentKeys(reservation, 65536)
	if err != nil {
		return err
	}
	b := generatedDocumentBuilder{doc: *state.Document, reservedKeys: keys}
	if err := b.reserveCurrentWorld(world); err != nil {
		return err
	}
	if len(tables) != 0 {
		b.table = tables[0]
	}
	indices := savedObjectIndices(state.Objects)
	ordinary := currentItemOrdinaryRoots(state, world, r)
	needed := make(map[sim.SavedObjectID]bool)
	for _, row := range r.Items {
		if row.Retired || !ordinary[row.ID] {
			continue
		}
		for _, id := range row.Effects {
			needed[id] = true
		}
		needed[row.Spell] = true
	}
	for _, book := range r.BookRoots {
		for _, id := range book.Slots {
			needed[id] = true
		}
	}
	put := func(id sim.SavedObjectID, record sav.DocumentRecordData) error {
		index := indices[id]
		if index == 0 {
			var err error
			index, err = b.append(record)
			if err != nil {
				return err
			}
			indices[id] = index
		} else {
			b.doc.Objects[index-1] = record
		}
		return nil
	}
	for _, row := range r.Effects {
		if row.Retired || !needed[row.ID] && indices[row.ID] == 0 {
			continue
		}
		if err := put(row.ID, savedCurrentEffectRecord(row)); err != nil {
			return err
		}
	}
	for _, row := range r.Spells {
		if row.Retired || !needed[row.ID] && indices[row.ID] == 0 {
			continue
		}
		if err := put(row.ID, savedCurrentSpellRecord(row)); err != nil {
			return err
		}
	}
	chunks := func(record sav.DocumentRecordData, count uint32, first archiveIndex) ([]archiveIndex, error) {
		var refs []archiveIndex
		for count != 0 {
			part := min(count, uint32(65535))
			savedObjectSetValue(&record, "F42", part)
			if len(refs) == 0 && first != 0 {
				b.doc.Objects[first-1] = record
				refs = append(refs, first)
			} else {
				copy := record
				copy.Values = append([]sav.DocumentValueData(nil), record.Values...)
				if len(refs) != 0 {
					savedObjectSetValue(&copy, "Identity", b.identity())
				}
				index, err := b.append(copy)
				if err != nil {
					return nil, err
				}
				refs = append(refs, index)
			}
			count -= part
			record.Values = append([]sav.DocumentValueData(nil), record.Values...)
		}
		return refs, nil
	}
	itemRefs := make(map[sim.SavedObjectID][]archiveIndex)
	weights := make(map[uint16]sim.ItemWeight)
	for _, weight := range world.ItemWeights() {
		weights[weight.Code] = weight
	}
	held := make(map[sim.SavedObjectID]bool)
	for _, root := range r.ItemRoots {
		if root.Owner.Kind == sim.SavedOwnerActorWorn {
			held[root.ID] = true
		}
	}
	for _, row := range r.Items {
		if row.Retired || !ordinary[row.ID] {
			continue
		}
		count := row.Value.Count
		value := currentItemRecordValue(row.Value.Instance(), held[row.ID], weights, b.table)
		row.Value = sim.StackItem(value, min(count, uint32(65535)))
		record, err := savedCurrentItemRecord(row, indices)
		if err != nil {
			return err
		}
		itemRefs[row.ID], err = chunks(record, min(count, uint32(65535)), indices[row.ID])
		if err != nil {
			return err
		}
		indices[row.ID] = itemRefs[row.ID][0]
	}
	retiredSacks, err := projectCurrentUnboundSackRoots(&b, state, world, forSave)
	if err != nil {
		return err
	}
	boundRetired, err := projectCurrentSackRoots(&b, state.Objects, r, indices, put)
	if err != nil {
		return err
	}
	for index := range boundRetired {
		retiredSacks[index] = true
	}
	unbound := func(value sim.ItemStack, owner uint32, held bool) ([]archiveIndex, error) {
		if value.Empty() {
			return []archiveIndex{0}, nil
		}
		if value.ObjectID != 0 {
			refs := itemRefs[value.ObjectID]
			if len(refs) == 0 {
				return nil, fmt.Errorf("current owner names missing Item %d", value.ObjectID)
			}
			return refs, nil
		}
		item := currentItemRecordValue(value.Instance(), held, weights, b.table)
		index, err := b.item(item, min(value.Count, uint32(65535)), owner)
		if err != nil {
			return nil, err
		}
		return chunks(b.doc.Objects[index-1], value.Count, index)
	}
	knownItems := make(map[archiveIndex]sim.SavedObjectID)
	for _, item := range r.Items {
		if object := indices[item.ID]; object != 0 {
			knownItems[object] = item.ID
		}
	}
	for _, binding := range state.Objects.Items {
		if _, held := r.Item(binding.ID); !held && binding.ObjectIndex != 0 {
			knownItems[binding.ObjectIndex] = binding.ID
		}
	}
	hands := map[sim.EntityID]sim.ItemInstance{}
	for _, c := range world.ScrollCasts() {
		if c.Held {
			hands[c.Caster] = c.Item
		}
	}
	bodies := deadContentHolders(world)
	for _, a := range state.Actors {
		if a.Retired {
			clearCurrentRetiredActorItems(&b.doc.Objects[a.ObjectIndex-1], a.EntityID, knownItems, r)
			continue
		}
		if bodies[a.EntityID] {
			continue
		}
		items, ok := world.EquippedItems(a.EntityID)
		if !ok {
			return fmt.Errorf("current item owner %d is absent", a.EntityID)
		}
		owner, _ := savedStructureValue(&b.doc.Objects[a.ObjectIndex-1], "Reference")
		var worn [sim.EquipSlots]archiveIndex
		for slot, value := range sim.Worn(&items) {
			if value.Empty() {
				continue
			}
			refs, err := unbound(sim.StackItem(value, 1), owner, true)
			if err != nil {
				return err
			}
			worn[slot] = refs[0]
		}
		if hand, ok := hands[a.EntityID]; ok {
			refs, err := unbound(sim.StackItem(hand, 1), owner, false)
			if err != nil {
				return err
			}
			savedObjectSetRefs(&b.doc.Objects[a.ObjectIndex-1], "U68", refs, false)
		} else if refs, _ := savedObjectRefs(&b.doc.Objects[a.ObjectIndex-1], "U68"); len(refs) == 1 && refs[0] != 0 && int(refs[0]) <= len(b.doc.Objects) && b.doc.Objects[refs[0]-1].Class == "Item" {
			savedObjectSetRefs(&b.doc.Objects[a.ObjectIndex-1], "U68", []archiveIndex{0}, false)
		}
		actor := &b.doc.Objects[a.ObjectIndex-1]
		writeSavEquipment(worn, currentItemsWorn.carries(actor), func(field string, refs []archiveIndex) { savedObjectSetRefs(actor, field, refs, false) })
	}
	sacks := boundGroundSacks(world)
	unrecorded := unrecordedUnits(state, world)
	for _, c := range r.Containers {
		if c.Owner.Kind == sim.SavedOwnerActorPack && unrecorded[c.Owner.Entity] {
			continue // his record, and his pack in it, are the writer's
		}
		var values []sim.ItemStack
		var index archiveIndex
		field, cursor := "Inventory", "Inventory1C"
		var tail int
		switch c.Owner.Kind {
		case sim.SavedOwnerActorPack:
			for _, a := range state.Actors {
				if !a.Retired && a.EntityID == c.Owner.Entity {
					index, tail = a.ObjectIndex, a.packTail
				}
			}
			values, _ = world.CarriedStacks(c.Owner.Entity)
			// An older save's registry held a native pack's length here.
			if e, ok := world.Entity(c.Owner.Entity); ok && e.Alive() && !e.ActorLoad.Present {
				c.InsertIndex = world.PackIndex(e.ID).Field(sim.NewPackIndex)
			}
		case sim.SavedOwnerSack:
			index, field, cursor = indices[c.Owner.Object], "Contents", "Contents1C"
			items := currentSackItemInstances(sacks[c.Owner.Object])
			cut := c.InsertIndex
			if cut > uint32(len(c.Items)) || sim.PackIndexOf(cut) == 0 {
				cut = 0
			}
			at := 0
			for slot := 0; slot < len(c.Items); {
				id := c.Items[slot]
				if at >= len(items) || items[at].ObjectID != id {
					return fmt.Errorf("current Sack slot identity differs")
				}
				var count uint32
				if id != 0 {
					row, ok := r.Item(id)
					if !ok {
						return fmt.Errorf("current Sack names missing Item %d", id)
					}
					count = row.Value.Count
					slot++
				} else {
					n := sackRun(items, at, slot, cut, &c.InsertIndex)
					if n > len(c.Items)-slot || slices.ContainsFunc(c.Items[slot:slot+n], func(id sim.SavedObjectID) bool { return id != 0 }) {
						return fmt.Errorf("current Sack run exceeds unbound slots")
					}
					count = uint32(n)
					slot += n
				}
				if uint64(at)+uint64(count) > uint64(len(items)) {
					return fmt.Errorf("current Sack count exceeds holdings")
				}
				values = append(values, sim.StackItem(items[at], count))
				at += int(count)
			}
			if at != len(items) {
				return fmt.Errorf("current Sack omits holdings")
			}
		}
		if index == 0 || c.Owner.Kind != sim.SavedOwnerSack && len(values) != len(c.Items) {
			return fmt.Errorf("current container lacks its exact owner or slots")
		}
		if c.Owner.Kind == sim.SavedOwnerActorPack {
			if !c.Present {
				record, err := savedCurrentContainerRecord(b.doc.Objects[index-1], c, nil)
				if err != nil {
					return err
				}
				b.doc.Objects[index-1] = record
				continue
			}
			savedObjectSetValue(&b.doc.Objects[index-1], "HasInventory", 1)
			savedObjectSetValue(&b.doc.Objects[index-1], "Inventory20", uint32(c.Accumulator))
		}
		owner, _ := savedStructureValue(&b.doc.Objects[index-1], "Reference")
		var refs []archiveIndex
		insert := uint64(c.InsertIndex)
		for i, value := range values[:len(values)-tail] {
			if c.Owner.Kind != sim.SavedOwnerSack && value.ObjectID != c.Items[i] {
				return fmt.Errorf("current container slot identity differs")
			}
			parts, err := unbound(value, owner, false)
			if err != nil {
				return err
			}
			refs = append(refs, parts...)
			if uint32(i) < c.InsertIndex && c.InsertIndex <= uint32(len(values)) {
				insert += uint64(len(parts) - 1)
			}
		}
		if c.Present {
			savedObjectSetRefs(&b.doc.Objects[index-1], field, refs, true)
			savedObjectSetValue(&b.doc.Objects[index-1], cursor, uint32(min(insert, uint64(^uint32(0)))))
		}
	}
	for _, row := range r.Items {
		if refs := itemRefs[row.ID]; len(refs) > 0 {
			indices[row.ID] = refs[0]
		}
	}
	state.Objects.Items = state.Objects.Items[:0]
	state.Objects.Effects = state.Objects.Effects[:0]
	state.Objects.Spells = state.Objects.Spells[:0]
	bind := func(rows *[]SnapshotSAVObjectBinding, id sim.SavedObjectID, retired bool) {
		index := indices[id]
		if retired {
			index = 0
		}
		*rows = append(*rows, SnapshotSAVObjectBinding{ID: id, ObjectIndex: index})
	}
	for _, row := range r.Items {
		bind(&state.Objects.Items, row.ID, row.Retired)
	}
	for _, row := range r.Effects {
		bind(&state.Objects.Effects, row.ID, row.Retired)
	}
	for _, row := range r.Spells {
		bind(&state.Objects.Spells, row.ID, row.Retired)
	}
	state.Objects.Containers = nil
	for _, container := range nativeContainers {
		state.Objects.Containers = append(state.Objects.Containers, SnapshotSAVContainerBinding{Owner: container.Owner})
	}
	// Book roots share the current Spell table with weapons. Connect their
	// current slots before the one graph retirement can remove old children.
	if err := projectCurrentBookGraph(&b, state, world, forSave); err != nil {
		return err
	}
	retired, err := currentUnreachableItems(b.doc, retiredSacks)
	if err != nil {
		return err
	}
	doc, permutation, err := sav.RetireDocumentData(b.doc, retired)
	if err != nil {
		return err
	}
	state.Document = &doc
	return remapSavedSackDocument(state, permutation)
}

// Only the prefix of a pack that fits the archive gets ordinary roots.
// A shared Item needs one record if any of its roots is ordinary.
func currentItemOrdinaryRoots(state *SnapshotSAVDocument, world *sim.World, r *sim.SavedObjects) map[sim.SavedObjectID]bool {
	ordinary := make(map[sim.SavedObjectID]bool)
	if r == nil {
		return ordinary
	}
	for _, c := range world.ScrollCasts() {
		if c.Held && c.Item.ObjectID != 0 {
			ordinary[c.Item.ObjectID] = true
		}
	}
	for _, root := range r.ItemRoots {
		if root.Owner.Kind != sim.SavedOwnerSession {
			ordinary[root.ID] = true
		}
	}
	for _, c := range r.Containers {
		if state == nil || c.Owner.Kind == sim.SavedOwnerSack {
			for _, id := range c.Items {
				ordinary[id] = true
			}
		}
	}
	if state == nil {
		return ordinary
	}
	// A projection may coexist with the preceding one until retirement.
	room := sav.MaxArchiveIndex / 2
	for _, record := range state.Document.Objects {
		if !savedItemClass(record.Class) && record.Class != savedclass.EffectName && record.Class != "Spell" {
			room--
		}
	}
	room = max(0, min(room, sav.MaxArchiveIndex-len(state.Document.Objects)))
	for k := range state.Actors {
		a := &state.Actors[k]
		a.packTail = 0
		if a.Retired {
			continue
		}
		pack, _ := world.CarriedStacks(a.EntityID)
		refs := 0
		for i, st := range pack {
			parts, cost := 1, 0
			if !st.Empty() && (st.ObjectID == 0 || !ordinary[st.ObjectID]) {
				if st.ObjectID == 0 {
					parts += int((st.Count - 1) / 65535)
				}
				cost = parts + len(st.Effects)
				if st.SourceEquipment.Spell.Present {
					cost++
				}
			}
			refs += parts
			if cost > room || refs > sav.MaxArchiveList {
				a.packTail = len(pack) - i
				break
			}
			room -= cost
			if st.ObjectID != 0 {
				ordinary[st.ObjectID] = true
			}
		}
	}
	return ordinary
}

// A source-only Sack may not be collected merely because its root is stale.
// If it still points at a bound Sack that native state retired, the source
// edge is unresolved and removing both nodes would conceal its aliasing.
func rejectRetiringSackAliases(state *SnapshotSAVDocument, world *sim.World) error {
	if state == nil || state.Document == nil || state.Objects == nil || world == nil {
		return nil
	}
	registry := world.SavedObjects()
	if registry == nil {
		return nil
	}
	retiring := make(map[archiveIndex]bool)
	boundRetiring := make(map[archiveIndex]bool)
	for _, binding := range state.Objects.Sacks {
		if binding.ObjectIndex == 0 {
			continue
		}
		if !slices.ContainsFunc(registry.Sacks, func(row sim.SavedSackObject) bool { return row.ID == binding.ID && !row.Retired }) {
			retiring[binding.ObjectIndex] = true
			boundRetiring[binding.ObjectIndex] = true
		}
	}
	if len(retiring) == 0 {
		return nil
	}
	var walk func(archiveIndex, *sav.DocumentRecordData) error
	walk = func(source archiveIndex, record *sav.DocumentRecordData) error {
		for _, refs := range record.RefSlots {
			for _, target := range refs.Objects {
				if retiring[target] && source != target && !boundRetiring[source] {
					return fmt.Errorf("current graph retains retired Sack node %d through source node %d", target, source)
				}
			}
		}
		for i := range record.Inline {
			if err := walk(source, &record.Inline[i].Record); err != nil {
				return err
			}
		}
		for i := range record.Groups {
			if err := walk(source, &record.Groups[i]); err != nil {
				return err
			}
		}
		return nil
	}
	for i := range state.Document.Objects {
		if err := walk(archiveIndex(i+1), &state.Document.Objects[i]); err != nil {
			return err
		}
	}
	return nil
}

// Large sacks write equal unbound units as counted records.
const unboundSackRunBound = 4096

// A run stops at the original insertion place. Each extra unit before
// that place removes one slot from the index written to the document.
func sackRun(items []sim.ItemInstance, at, slot int, cut uint32, insert *uint32) int {
	first := items[at]
	if len(items) <= unboundSackRunBound || first.ObjectID != 0 || first.NativeRecord != nil {
		return 1
	}
	limit := min(len(items)-at, 65535)
	before := uint32(slot) < cut
	if before {
		limit = int(min(uint32(limit), cut-uint32(slot)))
	}
	n := 1
	for n < limit && first.LoadedWord.Coded() == items[at+n].LoadedWord.Coded() && sim.SameUnit(first, items[at+n], sim.UnitStack) {
		n++
	}
	if before {
		// A fresh container's reserved field must not replace a real place.
		if n > 1 && sim.PackIndexOf(*insert-uint32(n-1)) == 0 {
			n--
		}
		*insert -= uint32(n - 1)
	}
	return n
}

// sackUnitRecords writes the Item records of a Sack with no saved object
// under key. Each record contributes its price once and its weight per unit.
func (b *generatedDocumentBuilder) sackUnitRecords(sack sim.Sack, table *mapload.Table, key uint32, insert *uint32) (refs []archiveIndex, resolved []sim.ItemInstance, weight int32, err error) {
	items := currentSackItemInstances(sack)
	var cut uint32
	if sack.Index != 0 {
		cut = *insert
	}
	for at := 0; at < len(items); {
		n := sackRun(items, at, at, cut, insert)
		value := constructedGeneratedItem(items[at], table)
		index, err := b.item(value, uint32(n), key)
		if err != nil {
			return nil, nil, 0, err
		}
		refs = append(refs, index)
		resolved = append(resolved, value)
		weight = intmath.Clamp32(int64(weight) + int64(value.Weight)*int64(n))
		at += n
	}
	return refs, resolved, weight, nil
}

// A merged unbound Sack replaces all source roots at its cell with one
// current root. Retaining a stale source row would resurrect old contents.
func projectCurrentUnboundSackRoots(b *generatedDocumentBuilder, state *SnapshotSAVDocument, world *sim.World, reconcileAmbiguousSacks bool) (map[archiveIndex]bool, error) {
	retired := make(map[archiveIndex]bool)
	if b == nil || state == nil || state.Document == nil || world == nil {
		return retired, nil
	}
	bound := make(map[archiveIndex]bool)
	if state.Objects != nil {
		for _, row := range state.Objects.Sacks {
			if row.ObjectIndex != 0 {
				bound[row.ObjectIndex] = true
			}
		}
	}
	// A current interaction may have consumed an unbound source Sack before
	// the mission's retained document is snapshotted. Retire that stale root
	// from the wire graph as well; keeping it would resurrect the picked-up
	// ground item on cold LOAD.
	currentCells := make(map[uint16]bool)
	sacks := world.Sacks()
	for _, sack := range sacks {
		if sack.ObjectID == 0 {
			currentCells[uint16(sack.X)|uint16(sack.Y)<<8] = true
		}
	}
	roots := make(map[uint16][]archiveIndex)
	sourceKeys := make(map[uint16]uint32)
	var invalidRoot error
	for _, index := range b.doc.World.Sacks {
		if index == 0 {
			continue
		}
		if int(index) > len(b.doc.Objects) {
			if invalidRoot == nil {
				invalidRoot = fmt.Errorf("current unbound Sack root %d is outside the document", index)
			}
			continue
		}
		if bound[index] {
			continue
		}
		token, _, _, err := savedSackRecord(&b.doc.Objects[index-1])
		if err != nil {
			return nil, err
		}
		cell := uint16(token.Position[2]) | uint16(token.Position[3])<<8
		if !currentCells[cell] {
			retired[index] = true
			continue
		}
		roots[cell] = append(roots[cell], index)
		if sourceKeys[cell] == 0 {
			sourceKeys[cell] = token.Identity
		}
	}
	var wireKey func(uint16) (uint32, error)
	var generated []archiveIndex
	sackIDs := world.SackRuntimeIDs()
	for _, sackIndex := range sackArchiveOrder(sackIDs) {
		sack := sacks[sackIndex]
		if sack.ObjectID != 0 {
			continue
		}
		cell := uint16(sack.X) | uint16(sack.Y)<<8
		stale := roots[cell]
		if len(stale) > 1 && !reconcileAmbiguousSacks {
			continue
		}
		if invalidRoot != nil {
			return nil, invalidRoot
		}
		for _, index := range stale {
			retired[index] = true
		}
		sourceKey := sourceKeys[cell]
		if wireKey == nil {
			wireKey = currentSackWireKeys(world)
		}
		key, err := wireKey(cell)
		if err != nil {
			return nil, err
		}
		if len(stale) == 1 && (key == 0 || key == sourceKey) && currentUnboundSackMatchesSource(&b.doc, stale[0], sack) {
			delete(retired, stale[0])
			continue
		}
		if key == 0 {
			key = sourceKey
		}
		if key == 0 {
			key = b.identity()
		}
		record := mustNewRecord("Sack")
		mustSetToken(&record, nativeCityToken(key, 0, 0, 0))
		// The record carries the id the World's Sack holds (SAV-1371).
		mustSetValue(&record, "RuntimeID", sackIDs[sackIndex])
		// SAV-1093: every verified original Sack token carries publication
		// mask 2 at Token+0x18.
		mustSetValue(&record, "T18", 2)
		mustSetRaw(&record, "Block12", constructedPositionBlock(sack.X, sack.Y, b.doc.World.TerrainIdentity))
		mustSetValue(&record, "S3C", sim.PurseWord(sack.Gold))
		insert := world.SackRecordIndex(sack)
		refs, resolved, weight, err := b.sackUnitRecords(sack, b.table, key, &insert)
		if err != nil {
			return nil, err
		}
		mustSetRefs(&record, "Contents", refs)
		mustSetCount(&record, "Contents", uint32(len(refs)))
		mustSetValue(&record, "Contents1C", insert)
		mustSetValue(&record, "Contents20", uint32(weight))
		// ITEM-SACK-010: the same gold-plus-items rule the sim's own ground
		// writer recomputes (sim.SackTokenValue), off each item's own resolved
		// price rather than the pre-resolution Price this record's own Contents
		// refs were minted from.
		mustSetValue(&record, "T1C", sim.SackTokenValue(sack.Gold, resolved))
		index, err := b.append(record)
		if err != nil {
			return nil, err
		}
		generated = append(generated, index)
		for i := range b.doc.World.Cells {
			if b.doc.World.Cells[i].Cell == cell {
				b.doc.World.Cells[i].Sack = key
			}
		}
	}
	if len(retired) != 0 {
		b.doc.World.Sacks = slices.DeleteFunc(b.doc.World.Sacks, func(index archiveIndex) bool { return retired[index] })
		if state.Objects != nil {
			state.Objects.Unavailable = slices.DeleteFunc(state.Objects.Unavailable, func(row SnapshotSAVObjectCoverage) bool { return retired[row.ObjectIndex] })
		}
	}
	b.doc.World.Sacks = append(b.doc.World.Sacks, generated...)
	if state.Objects != nil {
		for _, index := range generated {
			state.Objects.Unavailable = append(state.Objects.Unavailable, SnapshotSAVObjectCoverage{ObjectIndex: index, Reason: savedSackNativeUnavailable})
		}
	}
	return retired, nil
}

func currentUnboundSackMatchesSource(doc *sav.DocumentData, index archiveIndex, sack sim.Sack) bool {
	if doc == nil || index == 0 || int(index) > len(doc.Objects) {
		return false
	}
	record := &doc.Objects[index-1]
	token, gold, _, err := savedSackRecord(record)
	if err != nil || uint32(gold) != sim.PurseWord(sack.Gold) || int32(token.Position[2]) != sack.X || int32(token.Position[3]) != sack.Y {
		return false
	}
	refs, ok := savedObjectRefs(record, "Contents")
	if !ok {
		return false
	}
	current := currentSackItemInstances(sack)
	unit := 0
	for _, ref := range refs {
		row, err := savedItemRecord(doc, ref)
		if err != nil || row.Value.Count > uint32(len(current)-unit) {
			return false
		}
		for range row.Value.Count {
			value := savedUnit(row.Value.Clone(), current[unit])
			if !sim.SameUnit(value, sim.StackItem(current[unit], row.Value.Count), sim.UnitStack) {
				return false
			}
			unit++
		}
	}
	return unit == len(current)
}

// The current cell and motion projections carry the same native Sack key when
// either one was imported. Preserve that key for a generated unbound root so
// a cold LOAD retains the current world's carrier state byte-for-byte.
func currentSackWireKeys(world *sim.World) func(uint16) (uint32, error) {
	keys := make(map[uint16]uint32)
	conflicts := make(map[uint16]bool)
	accept := func(cell uint16, candidate uint32) {
		if candidate == 0 {
			return
		}
		if key := keys[cell]; key != 0 && key != candidate {
			conflicts[cell] = true
		}
		keys[cell] = candidate
	}
	for _, row := range world.SavedCellRecords() {
		accept(row.Cell, row.Sack)
	}
	if _, cells, _, present := world.SavedActorMotions(); present {
		for _, row := range cells {
			accept(row.Cell, binary.LittleEndian.Uint32(row.Payload[16:]))
		}
	}
	return func(cell uint16) (uint32, error) {
		if conflicts[cell] {
			return 0, fmt.Errorf("current Sack cell %04x has conflicting native keys", cell)
		}
		return keys[cell], nil
	}
}

// Remove only known Item edges whose current native owner has gone away.
// Other source references and retained actor operands keep their own authority.
func clearCurrentRetiredActorItems(record *sav.DocumentRecordData, actor sim.EntityID, items map[archiveIndex]sim.SavedObjectID, registry *sim.SavedObjects) {
	equipment := sav.EquipmentFields()
	for _, field := range append([]string{"Inventory"}, equipment[:]...) {
		refs, present := savedObjectRefs(record, field)
		if !present {
			continue
		}
		var kept []archiveIndex
		changed := false
		for ordinal, ref := range refs {
			owner := sim.SavedObjectOwner{Kind: sim.SavedOwnerActorPack, Entity: actor}
			if slot, ok := sav.EquipmentFieldSlot(field, ordinal); ok {
				owner.Kind, owner.Slot = sim.SavedOwnerActorWorn, uint32(slot+1)
			}
			id, known := items[ref]
			retained := false
			if known {
				for _, location := range registry.Locations(id) {
					retained = retained || location.Owner == owner
				}
			}
			if known && !retained {
				changed = true
				if field != "Inventory" {
					kept = append(kept, 0)
				}
			} else {
				kept = append(kept, ref)
			}
		}
		if changed {
			savedObjectSetRefs(record, field, kept, field == "Inventory")
		}
	}
}

// The public ground view omits ItemInstances when every current item is plain.
// Expand only that representation; each code still names one unbound unit.
func currentSackItemInstances(sack sim.Sack) []sim.ItemInstance {
	if len(sack.ItemInstances) != 0 {
		return sack.ItemInstances
	}
	items := make([]sim.ItemInstance, len(sack.Items))
	for i, code := range sack.Items {
		items[i] = sim.PlainItem(code)
	}
	return items
}

// Current Sack roots and ordinary records share the same identity table as
// their Items. Only exact retired Sack bindings authorize record removal.
func projectCurrentSackRoots(b *generatedDocumentBuilder, bindings *SnapshotSAVObjectBindings, registry *sim.SavedObjects, indices map[sim.SavedObjectID]archiveIndex, put func(sim.SavedObjectID, sav.DocumentRecordData) error) (map[archiveIndex]bool, error) {
	oldObjects := make(map[archiveIndex]bool, len(bindings.Sacks))
	oldIDs := make(map[sim.SavedObjectID]bool, len(bindings.Sacks))
	oldCoverage := make(map[sim.SavedObjectID]string, len(bindings.Sacks))
	for _, binding := range bindings.Sacks {
		oldIDs[binding.ID] = true
		oldCoverage[binding.ID] = binding.Unavailable
		if binding.ObjectIndex != 0 {
			oldObjects[binding.ObjectIndex] = true
		}
	}
	retired := make(map[archiveIndex]bool)
	var rows []SnapshotSAVObjectBinding
	for _, sack := range registry.Sacks {
		delete(oldIDs, sack.ID)
		index := indices[sack.ID]
		if index != 0 && (int(index) > len(b.doc.Objects) || b.doc.Objects[index-1].Class != "Sack") {
			return nil, fmt.Errorf("current Sack %d has a different ordinary object", sack.ID)
		}
		if sack.Retired {
			if index != 0 {
				retired[index] = true
			}
			indices[sack.ID] = 0
			rows = append(rows, SnapshotSAVObjectBinding{ID: sack.ID})
			continue
		}
		container, ok := savedSackContainer(registry, sack.ID)
		if !ok {
			return nil, fmt.Errorf("current Sack %d lacks its exact container", sack.ID)
		}
		// Native key absence has its own anchored policy. Retaining the key
		// of this exact ordinary object avoids reminting its cell reference.
		if sack.Token.Identity == 0 && index != 0 {
			var err error
			sack.Token.Identity, err = savedStructureValue(&b.doc.Objects[index-1], "Identity")
			if err != nil {
				return nil, err
			}
		}
		record, err := savedCurrentSackRecord(sack, container, indices)
		if err != nil {
			return nil, err
		}
		if err := put(sack.ID, record); err != nil {
			return nil, err
		}
		coverage := oldCoverage[sack.ID]
		rows = append(rows, SnapshotSAVObjectBinding{ID: sack.ID, ObjectIndex: indices[sack.ID], Unavailable: coverage})
	}
	// The registry dropped these spent Sacks; their objects go with them.
	for id := range oldIDs {
		if index := indices[id]; index != 0 {
			retired[index] = true
		}
	}
	// Preserve unbound ordinary roots in place, and project the exact current
	// registered root sequence, including repeated references to one Sack.
	roots := make([]archiveIndex, 0, len(b.doc.World.Sacks)+len(registry.SackRoots))
	at := 0
	appendRoot := func() error {
		index := indices[registry.SackRoots[at]]
		if index == 0 {
			return fmt.Errorf("current Sack root lacks its ordinary object")
		}
		roots = append(roots, index)
		at++
		return nil
	}
	for _, index := range b.doc.World.Sacks {
		if retired[index] {
			continue
		}
		if !oldObjects[index] {
			roots = append(roots, index)
		} else if at < len(registry.SackRoots) {
			if err := appendRoot(); err != nil {
				return nil, err
			}
		}
	}
	for at < len(registry.SackRoots) {
		if err := appendRoot(); err != nil {
			return nil, err
		}
	}
	b.doc.World.Sacks, bindings.Sacks = roots, rows
	return retired, nil
}

func currentItemRecordValue(item sim.ItemInstance, held bool, weights map[uint16]sim.ItemWeight, table *mapload.Table) sim.ItemInstance {
	constructor := mapload.SourceConstructedItem(sim.ItemInstance{Code: item.Code, Own: item.Own}, table)
	historyClass := item.NativeRecord != nil && item.NativeRecord.Class != 0
	if item.SourceEquipment.Class == 0 && (held || !item.WeightPresent || historyClass) {
		if item.Own == 0 {
			item.SourceEquipment = weights[item.Code].Constructor
		}
		if item.SourceEquipment.Class == 0 {
			item.SourceEquipment = constructor.SourceEquipment
		}
		if item.SourceEquipment.Class == 0 {
			code := data.ItemCode(item.Code)
			switch code.Family() {
			case data.ItemWeapon:
				item.SourceEquipment.Class = sim.SourceWeapon
			case data.ItemShield:
				item.SourceEquipment.Class = sim.SourceShield
			case data.ItemArmour:
				item.SourceEquipment.Class = sim.SourceArmor
			}
			if item.SourceEquipment.Class != 0 {
				item.SourceEquipment.DefinitionRow = uint8(code.D())
			}
		}
		if historyClass {
			item.SourceEquipment.Class = item.NativeRecord.Class
		}
	}
	if !item.WeightPresent {
		item.WeightPresent, item.Weight = true, constructor.Weight
		if weight, present := weights[item.Code]; present && item.Own == 0 {
			item.Weight = weight.Weight
		}
	}
	return item
}

func currentUnreachableItems(doc sav.DocumentData, retiredSacks map[archiveIndex]bool) ([]archiveIndex, error) {
	seen := map[archiveIndex]bool{}
	var walk func(archiveIndex) error
	var record func(sav.DocumentRecordData) error
	record = func(r sav.DocumentRecordData) error {
		for _, refs := range r.RefSlots {
			for _, ref := range refs.Objects {
				if err := walk(ref); err != nil {
					return err
				}
			}
		}
		for _, child := range r.Inline {
			if err := record(child.Record); err != nil {
				return err
			}
		}
		for _, child := range r.Groups {
			if err := record(child); err != nil {
				return err
			}
		}
		return nil
	}
	walk = func(ref archiveIndex) error {
		if ref == 0 || seen[ref] {
			return nil
		}
		if int(ref) > len(doc.Objects) {
			return fmt.Errorf("current graph reference exceeds Document")
		}
		seen[ref] = true
		return record(doc.Objects[ref-1])
	}
	roots := [][]archiveIndex{doc.Players, doc.DeadActors}
	if doc.World != nil {
		roots = append(roots, doc.World.Buildings, doc.World.Sacks, doc.World.Effects)
	}
	for _, list := range roots {
		for _, ref := range list {
			if err := walk(ref); err != nil {
				return nil, err
			}
		}
	}
	var retired []archiveIndex
	for i, r := range doc.Objects {
		if seen[archiveIndex(i+1)] && retiredSacks[archiveIndex(i+1)] {
			return nil, fmt.Errorf("current graph retains retired Sack node %d", i+1)
		}
		if !seen[archiveIndex(i+1)] {
			if !savedItemClass(r.Class) && r.Class != savedclass.EffectName && r.Class != "Spell" && !(r.Class == "Sack" && retiredSacks[archiveIndex(i+1)]) {
				return nil, fmt.Errorf("current graph lost %s node %d", r.Class, i+1)
			}
			retired = append(retired, archiveIndex(i+1))
		}
	}
	return retired, nil
}

func boundGroundSacks(world *sim.World) map[sim.SavedObjectID]sim.Sack {
	sacks := make(map[sim.SavedObjectID]sim.Sack)
	for _, sack := range world.Sacks() {
		if sack.ObjectID != 0 {
			sacks[sack.ObjectID] = sack
		}
	}
	return sacks
}
