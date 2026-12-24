package sim

import (
	"encoding/binary"
	"fmt"
)

const pendingOrderFormVersion byte = 102

// pendingCollectBit marks PendingOrder.Collect in a row's state byte, above
// the actor state (at most 0x18) and below RowAdmitted's 0x80. Forms written
// before it hold the bit clear.
const pendingCollectBit byte = 0x40

// pendingSlotBit marks PendingOrder.Slotted; older forms hold it clear.
const pendingSlotBit byte = 0x20

// pendingStoredBit marks PendingOrder.Stored in a row's kind byte; older forms
// hold it clear, so none of their orders waits.
const pendingStoredBit byte = 0x80

func (w *World) appendPendingOrders(b []byte) []byte {
	count := 0
	for _, e := range w.entities {
		if e.PendingOrder != (PendingOrder{}) {
			count++
		}
	}
	if count == 0 {
		return b
	}
	ws := beginWrapper(b)
	b = binary.LittleEndian.AppendUint32(b, uint32(count))
	for _, e := range w.entities {
		p := e.PendingOrder
		if p == (PendingOrder{}) {
			continue
		}
		b = binary.LittleEndian.AppendUint32(b, uint32(e.ID))
		state := byte(0)
		if e.Retreat.Known && e.ActorState != actorStateRetreat {
			state = e.ActorState + 1
		}
		if p.RowAdmitted {
			state |= 0x80
		}
		if p.Collect {
			state |= pendingCollectBit
		}
		if p.Slotted {
			state |= pendingSlotBit
		}
		kind := p.Kind
		if p.Stored {
			kind |= pendingStoredBit
		}
		b = append(b, kind, state)
		word := p.Spell
		if p.Slotted {
			word = p.Slot
		}
		b = binary.LittleEndian.AppendUint16(b, word)
		b = binary.LittleEndian.AppendUint32(b, uint32(p.Target))
		b = binary.LittleEndian.AppendUint32(b, uint32(p.X))
		b = binary.LittleEndian.AppendUint32(b, uint32(p.Y))
	}
	return endWrapper(b, ws, pendingOrderFormVersion)
}

func (w *World) unmarshalPendingOrders(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed pending order continuation") }
	env, ok := readWrapper(data, pendingOrderFormVersion)
	span := uint64(len(env.section()))
	if !ok || span < 24 {
		return fail()
	}
	start := env.start
	count := uint64(binary.LittleEndian.Uint32(data[start:]))
	if count == 0 || count > 65535 || span != 4+20*count {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	var prior EntityID
	for n := uint64(0); n < count; n++ {
		o := start + 4 + 20*int(n)
		id := EntityID(binary.LittleEndian.Uint32(data[o:]))
		i := indexOfEntity(next.entities, id)
		if i < 0 || n > 0 && id <= prior || data[o+4] == PendingNone {
			return fail()
		}
		prior = id
		slotted := data[o+5]&pendingSlotBit != 0
		spell, slot := binary.LittleEndian.Uint16(data[o+6:]), uint16(0)
		if slotted {
			spell, slot = 0, spell
		}
		p := PendingOrder{Kind: data[o+4] &^ pendingStoredBit, Stored: data[o+4]&pendingStoredBit != 0, RowAdmitted: data[o+5]&0x80 != 0, Collect: data[o+5]&pendingCollectBit != 0, Slot: slot, Slotted: slotted, Spell: spell, Target: EntityID(binary.LittleEndian.Uint32(data[o+8:])), X: int32(binary.LittleEndian.Uint32(data[o+12:])), Y: int32(binary.LittleEndian.Uint32(data[o+16:]))}
		next.entities[i].PendingOrder = p
		if state := data[o+5] &^ (0x80 | pendingCollectBit | pendingSlotBit); state != 0 {
			if !next.entities[i].Retreat.Known || !actorStateDefined(state-1) {
				return fail()
			}
			next.entities[i].ActorState = state - 1
		}
		if p.Kind == PendingPickupComplete {
			next.entities[i].ActorState = actorStatePickupComplete
		}
	}
	if err := next.pendingOrderFault(); err != nil {
		return fail()
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
