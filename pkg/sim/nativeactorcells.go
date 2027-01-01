package sim

import "encoding/binary"

func (w *World) ReconcileNativeActorRegistry(bindings map[EntityID]uint32) {
	w.syncNativeActorCells(bindings)
}

func (w *World) syncNativeActorCells(bindings map[EntityID]uint32) {
	w.nativeSlotForm()
	if w.savedCellPlanes == nil {
		return
	}
	// A native actor (no source identity, no motion record) moves its slots
	// with it, so a slot bound to it on a cell it does not cover comes from a
	// loaded document; such an actor is reconciled as a mover is.
	native := map[EntityID]bool{}
	for i := range w.cellRecords {
		c := &w.cellRecords[i]
		for layer, slot := range [2]SavedActorSlot{c.Ground, c.Air} {
			if !slot.Bound || slot.Key != 0 {
				continue
			}
			at := indexOfEntity(w.entities, slot.Entity)
			if at < 0 {
				continue
			}
			e := w.slotAnchor(w.entities[at])
			if e.SourceBinding.Identity == 0 && w.motionFor(e.ID) == nil && e.Alive() &&
				(e.OffMap || layer != e.Domain.layer() || !entityCoversCell(&e, int32(c.Cell&255), int32(c.Cell>>8))) {
				native[e.ID] = true
			}
		}
	}
	actors := map[EntityID]int{}
	keys := map[EntityID]uint32{}
	unresolved := false
	for i := range w.entities {
		e := &w.entities[i]
		m := w.motionFor(e.ID)
		if !native[e.ID] && (m == nil || m.Current) || !e.Alive() {
			continue
		}
		// A step reconciles from its start: its destination is not yet bound.
		need := e.OffMap
		sx, sy := e.StepCell()
		if !need {
			eachFootprintCell(e.TokenSize, sx, sy, edgeKeepAll, func(cx, cy int32) bool {
				c := w.motionCell(uint16(cy)<<8 | uint16(cx))
				if c == nil || !motionSlot(c, e.Domain.layer()).Bound || motionSlot(c, e.Domain.layer()).Entity != e.ID {
					need = true
				}
				return !need
			})
		}
		if !need {
			continue
		}
		actors[e.ID], keys[e.ID] = i, e.SourceBinding.Identity
		if keys[e.ID] == 0 {
			keys[e.ID] = bindings[e.ID]
		}
		unresolved = unresolved || keys[e.ID] == 0 && !native[e.ID]
	}
	if len(actors) == 0 {
		return
	}
	if unresolved {
		for _, c := range w.cellRecords {
			for _, slot := range []SavedActorSlot{c.Ground, c.Air} {
				if _, ok := actors[slot.Entity]; ok && slot.Bound && keys[slot.Entity] == 0 {
					keys[slot.Entity] = slot.Key
				}
			}
		}
	}
	byKey := map[uint32]EntityID{}
	for _, e := range w.entities {
		if _, ok := actors[e.ID]; !ok {
			continue
		}
		if native[e.ID] {
			continue
		}
		if keys[e.ID] == 0 {
			delete(actors, e.ID)
		} else {
			byKey[keys[e.ID]] = e.ID
		}
	}
	if len(actors) == 0 {
		return
	}
	changed := false
	var left []uint16
	for i := range w.cellRecords {
		c := &w.cellRecords[i]
		for layer, slot := range []*SavedActorSlot{&c.Ground, &c.Air} {
			id, ok := byKey[slot.Key]
			if slot.Key == 0 && slot.Bound && native[slot.Entity] {
				id, ok = slot.Entity, true
			}
			if !ok || slot.Bound && slot.Entity != id {
				continue
			}
			e := w.slotAnchor(w.entities[actors[id]])
			if !e.OffMap && layer == e.Domain.layer() && entityCoversCell(&e, int32(c.Cell&255), int32(c.Cell>>8)) {
				continue
			}
			*slot = SavedActorSlot{}
			changed = true
			binary.LittleEndian.PutUint32(c.Payload[4+4*layer:], 0)
			w.syncCurrentCellActor(c.Cell, layer, *slot)
			left = append(left, c.Cell)
			if !w.motionReservedByOther(e.ID, layer, int32(c.Cell&255), int32(c.Cell>>8)) {
				w.savedCellPlanes.Dynamic[c.Cell] &^= 0x40 << layer
			}
		}
	}
	for _, key := range left {
		w.refreshCellEntry(key)
	}
	for _, e := range w.entities {
		if _, ok := actors[e.ID]; !ok || e.OffMap || keys[e.ID] == 0 && !native[e.ID] {
			continue
		}
		e = w.slotAnchor(e)
		want := keys[e.ID]
		if native[e.ID] {
			want = 0
		}
		eachFootprintCell(e.TokenSize, e.X, e.Y, edgeKeepAll, func(cx, cy int32) bool {
			key := uint16(cy)<<8 | uint16(cx)
			if w.createSavedCell(key) != "" {
				return true
			}
			c := w.motionCell(key)
			slot := motionSlot(c, e.Domain.layer())
			if slot.Key != 0 && slot.Key != want || slot.Key == 0 && slot.Bound && slot.Entity != e.ID {
				return true
			}
			bits := byte(0x20 | 0x40<<e.Domain.layer())
			if w.game.cellEntries {
				bits = 0 // the footprints drive them
			}
			if slot.Bound && slot.Entity == e.ID && w.savedCellPlanes.Dynamic[key]&bits == bits {
				return true
			}
			changed = true
			*slot = SavedActorSlot{Key: want, Entity: e.ID, Bound: true}
			binary.LittleEndian.PutUint32(c.Payload[4+4*e.Domain.layer():], slot.Key)
			w.syncCurrentCellActor(key, e.Domain.layer(), *slot)
			w.savedCellPlanes.Dynamic[key] |= 0x20 | 0x40<<e.Domain.layer()
			w.refreshCellEntry(key)
			return true
		})
	}
	if changed {
		w.refreshSavedPlaneBlocks()
	}
}

func (w *World) slotAnchor(e Entity) Entity {
	at := w.moverCell(e)
	e.X, e.Y = at.x, at.y
	return e
}

// nativeSlotForm gives every slot bound to a native actor (no source
// identity, no motion record) the form a native crossing writes: the actor
// and key 0. An imported mover's slot keeps its key (cellRecordFault). A LOAD
// binds a document key to its actor, so a World loaded from a SAV and the
// World that wrote it hold one slot form; SAVE writes the actor's Identity.
func (w *World) nativeSlotForm() {
	for i := range w.cellRecords {
		c := &w.cellRecords[i]
		for layer, slot := range []*SavedActorSlot{&c.Ground, &c.Air} {
			if !slot.Bound || slot.Key == 0 {
				continue
			}
			if !w.nativeMover(slot.Entity) {
				continue
			}
			slot.Key = 0
			binary.LittleEndian.PutUint32(c.Payload[4+4*layer:], 0)
			w.syncCurrentCellActor(c.Cell, layer, *slot)
		}
	}
}

// nativeMover is whether id is an actor without a source identity and a motion
// record.
func (w *World) nativeMover(id EntityID) bool {
	at := indexOfEntity(w.entities, id)
	return at >= 0 && w.entities[at].SourceBinding.Identity == 0 && w.motionFor(id) == nil
}

func (w *World) savedActorMotionList() []SavedActorMotion {
	if w.savedMotion == nil {
		return nil
	}
	return w.savedMotion.Motions
}
