package sim

import "encoding/binary"

// CorpseRemoved: the mark, or stage DecayBones on.
func (e *Entity) CorpseRemoved() bool { return e.CorpseDecayed || e.Decay >= DecayBones }

func (e *Entity) settleCorpse() { e.CorpseDecayed = e.CorpseRemoved() }

func terminalRegistryActor(e *Entity) bool {
	return e.CorpseRemoved() && !e.Alive()
}

func (w *World) detachTerminalRegistry(id EntityID, removed bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].Alive() || !terminalRegistryActor(&w.entities[i]) && (!removed || w.entities[i].Decay == DecayNone) {
		return
	}
	w.clearTerminalRegistry(map[EntityID]bool{id: true}, map[uint32]bool{w.entities[i].SourceBinding.Identity: true}, nil)
}

// HERO-DEATH-026, SAV-1787: terminal bodies leave slots, dispatch, and Groups.
func (w *World) ReconcileTerminalActorRegistry(bindings map[EntityID]uint32) {
	ids, keys := map[EntityID]bool{}, map[uint32]bool{}
	var bodyCells []uint16
	for _, e := range w.entities {
		if terminalRegistryActor(&e) {
			ids[e.ID], keys[e.SourceBinding.Identity] = true, true
		}
	}
	for _, d := range w.OriginalDeadActors() {
		if d.Current.Stage >= uint8(DecayBones) && LifeBones.Holds(int64(d.Current.HP), 0, false) {
			ids[d.ID], keys[d.Source.Identity] = true, true
			if indexOfEntity(w.entities, d.ID) < 0 {
				bodyCells = append(bodyCells, d.Current.Cell)
			}
		}
	}
	for _, d := range w.currentTerminalActors {
		if LifeBones.Holds(int64(d.HP), 0, false) {
			ids[d.ID] = true
			if d.Stage >= uint8(DecayBones) && indexOfEntity(w.entities, d.ID) < 0 {
				bodyCells = append(bodyCells, d.Cell)
			}
		}
	}
	for id := range ids {
		keys[bindings[id]] = true
	}
	for _, e := range w.entities {
		if !terminalRegistryActor(&e) {
			delete(ids, e.ID)
			delete(keys, e.SourceBinding.Identity)
			delete(keys, bindings[e.ID])
		}
	}
	w.clearTerminalRegistry(ids, keys, bodyCells)
	w.dropSavedMembers(ids)
}

func (w *World) unoccupiedBodyBits(ids map[EntityID]bool, bodyCells []uint16) map[uint16]byte {
	touched := map[uint16]byte{}
	if w.savedCellPlanes == nil {
		return touched
	}
	var scratch *routeScratch
	probe := func(x, y int32, layer int) {
		key, ok := savedPlaneKey(x, y)
		i, inside := w.cellIndex(x, y)
		mask := byte(0x40 << layer)
		if !ok || !inside || w.savedCellPlanes.Dynamic[key]&mask == 0 {
			return
		}
		if c := w.motionCell(key); c != nil && cellSlotTaken(*motionSlot(c, layer)) {
			return
		}
		if scratch == nil {
			scratch = tickRouteScratch(w)
		}
		if scratch.at(layer, i) == 0 {
			touched[key] |= mask
		}
	}
	for id := range ids {
		if i := indexOfEntity(w.entities, id); i >= 0 && !w.entities[i].OffMap {
			e := &w.entities[i]
			eachFootprintCell(e.TokenSize, e.X, e.Y, edgeClipTo(w.bounds), func(x, y int32) bool {
				probe(x, y, e.Domain.layer())
				return true
			})
		}
	}
	for _, cell := range bodyCells {
		probe(int32(cell&255), int32(cell>>8), DomainGround.layer())
	}
	if scratch != nil {
		releaseRouteScratch(scratch)
	}
	return touched
}

func (w *World) clearTerminalRegistry(ids map[EntityID]bool, keys map[uint32]bool, bodyCells []uint16) {
	delete(keys, 0)
	for _, c := range w.cellRecords {
		for _, slot := range []SavedActorSlot{c.Ground, c.Air} {
			if slot.Bound && ids[slot.Entity] && slot.Key != 0 {
				keys[slot.Key] = true
			}
		}
	}
	if w.savedMotion != nil {
		for i := range w.savedMotion.Motions {
			m := &w.savedMotion.Motions[i]
			if ids[m.Entity] {
				m.ActorAction = 16
			}
		}
	}
	touched := w.unoccupiedBodyBits(ids, bodyCells)
	for i := range w.savedCellRecords {
		c := &w.savedCellRecords[i]
		for layer, slot := range []*SavedCellActorSlot{&c.Ground, &c.Air} {
			if keys[slot.Key] {
				*slot = SavedCellActorSlot{}
				touched[c.Cell] |= 0x40 << layer
			}
		}
	}
	for i := range w.cellRecords {
		c := &w.cellRecords[i]
		for layer, slot := range []*SavedActorSlot{&c.Ground, &c.Air} {
			// A native actor's slot holds the actor and key 0 (nativeSlotForm).
			if keys[slot.Key] || slot.Key == 0 && slot.Bound && ids[slot.Entity] {
				*slot = SavedActorSlot{}
				binary.LittleEndian.PutUint32(c.Payload[4+4*layer:], 0)
				touched[c.Cell] |= 0x40 << layer
			}
		}
	}
	for cell, mask := range touched {
		if w.savedCellPlanes == nil {
			// The slot table keeps a row only while a slot holds it.
			w.deleteEmptySavedCell(cell)
		}
		if c := w.motionCell(cell); c != nil {
			if cellSlotTaken(c.Ground) {
				mask &^= 0x40
			}
			if cellSlotTaken(c.Air) {
				mask &^= 0x80
			}
		}
		for _, m := range w.savedActorMotionList() {
			if !ids[m.Entity] && w.motionReserves(&m, int32(cell&255), int32(cell>>8)) {
				i := indexOfEntity(w.entities, m.Entity)
				mask &^= 0x40 << w.entities[i].Domain.layer()
			}
		}
		if w.savedCellPlanes != nil {
			w.savedCellPlanes.Dynamic[cell] &^= mask
		}
		w.refreshCellEntry(cell)
		if w.savedMotion != nil {
			for i := range w.savedMotion.Blocks {
				if w.savedMotion.Blocks[i].Cell == cell {
					w.savedMotion.Blocks[i].Dyn &^= mask
				}
			}
		}
	}
	if len(touched) != 0 {
		w.refreshSavedPlaneBlocks()
	}
}
