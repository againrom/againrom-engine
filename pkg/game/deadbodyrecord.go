package game

import (
	"reflect"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// departedActors are the kept bodies of departed actors by ID, each with its
// terminal row's tuple and its native basis: what their records are written
// from. A body freed at teardown has no row here and no record.
func departedActors(w *sim.World) map[sim.EntityID]sim.DeadBody {
	out := map[sim.EntityID]sim.DeadBody{}
	for _, body := range w.DeadBodies() {
		if body.Body != nil {
			out[body.ID] = body
		}
	}
	for _, row := range w.CurrentTerminalActors() {
		if body, held := out[row.ID]; held {
			e := body.Body
			e.X, e.Y, e.HP, e.Decay = int32(row.Cell&255), int32(row.Cell>>8), row.HP, sim.DecayStage(row.Stage)
			if row.MaxHPPresent {
				e.MaxHP = row.MaxHP
			}
		}
	}
	for _, row := range w.RemovedNativeActorBases() {
		if body, held := out[row.ID]; held {
			body.Body.NativeBasis = row.Basis
		}
	}
	return out
}

// reserveDeadBodyKeys claims, before any key is minted, the identity of each
// object a kept body names, so its record keeps it.
func (b *generatedDocumentBuilder) reserveDeadBodyKeys(w *sim.World) {
	for _, body := range w.DeadBodies() {
		eachBodyItem(body, func(_ uint32, item sim.ItemInstance) {
			if item.NativeRecord != nil {
				b.retainKey(item.NativeRecord.Token.Identity)
			}
		})
		for _, owned := range body.Children {
			for _, token := range owned.Effects {
				b.retainKey(token.Identity)
			}
			b.retainKey(owned.Spell)
		}
		for _, effect := range body.Effects {
			b.retainKey(effect.Token.Identity)
		}
	}
}

// retainKey claims key for the one object that writes it.
func (b *generatedDocumentBuilder) retainKey(key uint32) {
	if key != 0 && !b.claimHeldKey(key) {
		if b.retainedKeys == nil {
			b.retainedKeys = map[uint32]bool{}
		}
		b.retainedKeys[key] = true
	}
}

// deadBodyWriter writes the objects of one kept body. Two places that name
// one object keep naming one.
type deadBodyWriter struct {
	b       *generatedDocumentBuilder
	objects map[uint32]archiveIndex
}

// object writes the record build gives for key. It passes 0 for a key another
// object of the document holds, which leaves the record a minted one.
func (d deadBodyWriter) object(key uint32, build func(key uint32) (sav.DocumentRecordData, error)) (archiveIndex, error) {
	if index := d.objects[key]; index != 0 {
		record, err := build(key)
		if err != nil || reflect.DeepEqual(record, d.b.doc.Objects[index-1]) {
			return index, err
		}
		key = 0
	}
	if !d.b.retainedKeys[key] {
		key = 0
	}
	delete(d.b.retainedKeys, key)
	record, err := build(key)
	if err != nil {
		return 0, err
	}
	index, err := d.b.append(record)
	if err == nil && key != 0 {
		d.objects[key] = index
	}
	return index, err
}

// deadBodyContents writes the items and effects of a kept body on the record
// of index. A held Weapon the record already names stays that record's.
func (b *generatedDocumentBuilder) deadBodyContents(index archiveIndex, body sim.DeadBody, w *sim.World) error {
	d := deadBodyWriter{b, map[uint32]archiveIndex{}}
	if body.HoldsItems() {
		if err := d.items(index, body, w); err != nil {
			return err
		}
	}
	if len(body.Effects) == 0 {
		return nil
	}
	mask, err := savedStructureValue(&b.doc.Objects[index-1], "U144")
	if err != nil {
		return err
	}
	refs, _ := savedObjectRefs(&b.doc.Objects[index-1], "Effects")
	refs = slices.Clone(refs)
	for _, effect := range body.Effects {
		row := sim.SavedEffectObject{E0C: effect.Spell, Value: effect.Value, Token: effect.Token}
		ref, err := d.object(effect.Token.Identity, func(key uint32) (sav.DocumentRecordData, error) {
			row.Token.Identity = key
			return savedCurrentEffectRecord(row), nil
		})
		if err != nil {
			return err
		}
		refs = append(refs, ref)
		// The mask names the spells whose effects still run.
		if endedEffect(row) {
			mask &^= 1 << (effect.Spell & 31)
		} else {
			mask |= 1 << (effect.Spell & 31)
		}
	}
	r := &b.doc.Objects[index-1]
	savedObjectSetRefs(r, "Effects", refs, true)
	savedObjectSetValue(r, "U144", mask)
	return nil
}

func (d deadBodyWriter) items(index archiveIndex, body sim.DeadBody, w *sim.World) error {
	b := d.b
	weights := map[uint16]sim.ItemWeight{}
	for _, weight := range w.ItemWeights() {
		weights[weight.Code] = weight
	}
	owner, err := savedStructureValue(&b.doc.Objects[index-1], "Reference")
	if err != nil {
		return err
	}
	write := func(st sim.ItemStack, place int) (archiveIndex, error) {
		owned, _ := body.ChildrenAt(uint32(place))
		return d.item(currentItemRecordValue(st.Instance(), place < sim.EquipSlots, weights, b.table), min(st.Count, 65535), owner, owned)
	}
	var worn [sim.EquipSlots]archiveIndex
	for slot, item := range sim.Worn(&body.Worn) {
		if item.Empty() {
			continue
		}
		if worn[slot], err = write(sim.StackItem(item, 1), slot); err != nil {
			return err
		}
	}
	var carried []archiveIndex
	for i, st := range body.Carried {
		ref, err := write(st, sim.EquipSlots+i)
		if err != nil {
			return err
		}
		carried = append(carried, ref)
	}
	r := &b.doc.Objects[index-1]
	if weapon, _ := savedObjectRefs(r, sav.HeldWeaponField); worn[0] == 0 && len(weapon) == 1 {
		worn[0] = weapon[0]
	}
	writeSavEquipment(worn, deadBodyWorn.carries(r), func(field string, refs []archiveIndex) { mustSetRefs(r, field, refs) })
	if len(carried) != 0 {
		savedObjectSetValue(r, "HasInventory", 1)
		savedObjectSetRefs(r, "Inventory", carried, true)
	}
	return nil
}

// item writes one item with its identity and those of the objects it owns.
func (d deadBodyWriter) item(item sim.ItemInstance, count, owner uint32, owned sim.ItemChildren) (archiveIndex, error) {
	row, effects, spell, err := d.b.constructedItem(item, count, owner)
	if err != nil {
		return 0, err
	}
	indices := map[sim.SavedObjectID]archiveIndex{}
	for i, effect := range effects {
		var token sim.SavedObjectToken
		if i < len(owned.Effects) {
			token = owned.Effects[i]
		}
		if indices[effect.ID], err = d.object(token.Identity, func(key uint32) (sav.DocumentRecordData, error) {
			out := effect
			if i < len(owned.Effects) {
				out.Token = token
			}
			if key == 0 {
				out.Token.Identity = effect.Token.Identity
			}
			return savedCurrentEffectRecord(out), nil
		}); err != nil {
			return 0, err
		}
	}
	if spell != nil {
		if indices[spell.ID], err = d.object(owned.Spell, func(key uint32) (sav.DocumentRecordData, error) {
			out := *spell
			if key != 0 {
				out.This = key
			}
			return savedCurrentSpellRecord(out), nil
		}); err != nil {
			return 0, err
		}
	}
	if item.NativeRecord == nil {
		record, err := savedCurrentItemRecord(row, indices)
		if err != nil {
			return 0, err
		}
		return d.b.append(record)
	}
	if item.SourceEquipment.Class == 0 {
		row.Token.T0C = item.NativeRecord.Token.T0C
	}
	return d.object(row.Token.Identity, func(key uint32) (sav.DocumentRecordData, error) {
		out := row
		out.Token.Identity = key
		return savedCurrentItemRecord(out, indices)
	})
}

// deadBodyObjects are the record objects of the kept bodies by ID.
func deadBodyObjects(state *SnapshotSAVDocument, w *sim.World) map[sim.EntityID]archiveIndex {
	out := map[sim.EntityID]archiveIndex{}
	for _, d := range w.OriginalDeadActors() {
		if object := deadRootOf(state.Document, d.Source); object != 0 {
			out[d.ID] = object
		}
	}
	for _, a := range state.Actors {
		out[a.EntityID] = a.ObjectIndex
	}
	return out
}
