package game

import (
	"encoding/binary"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// savedSpellIDs is the spell id S08 of each Spell record by its key.
func savedSpellIDs(doc *sav.DocumentData) map[uint32]uint32 {
	out := map[uint32]uint32{}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Spell" {
			continue
		}
		key, err := savedStructureValue(r, "This")
		id, idErr := savedStructureValue(r, "S08")
		if err == nil && idErr == nil && key != 0 {
			out[key] = id
		}
	}
	return out
}

// savedCastsOf is the one reader of the book casts actor id's record r holds,
// and the steps of the recovery it is in. command is the order state, action
// and phase the actor's own, order the Order block; both games hold a cast's
// words at the same places of it. A cast that runs lies in the actor's fields
// (SAV-1807, R2-ENGINE-543, R2-ENGINE-1401), one ordered in the order's: the
// pending kind +8 is 0 until the group pass reads it, or 6 while its caster
// strikes a victim in reach behind a refused way (AI-1296, R2-ENGINE-3687),
// and 8 or 9 once read (R2-ENGINE-6445). A cast that names an item is a
// weapon's or a scroll's and is not read here.
func savedCastsOf(r *sav.DocumentRecordData, id sim.EntityID, command, action, phase uint32, order []byte, keys *savedActorKeys, spells map[uint32]uint32) (casts []sim.OriginalBookCast, wait uint16) {
	value := func(name string) uint32 { v, _ := savedStructureValue(r, name); return v }
	count := value("U6C")
	runs, cast := action == 0xd || action == 0xe, command == 0xd || command == 0xe
	borrow, _ := savedObjectRefs(r, "U68")
	item := slices.ContainsFunc(borrow, func(ref uint16) bool { return ref != 0 })
	kind, progress := order[8], order[9]
	// The caster starts no cast before its recovery ends (MAGIC-CADENCE-126,
	// R2-ENGINE-543).
	if runs && phase == 7 && count <= 255 {
		wait = sim.RecoverySteps(uint8(count))
	}
	add := func(c sim.OriginalBookCast, spell, target uint32, x, y int32) {
		number, known := spells[spell]
		if !known || number > 0xffff {
			return
		}
		c.Entity, c.Spell, c.X, c.Y = id, uint16(number), x, y
		if !c.AtCell {
			if c.Target, known = keys.Resolve(target); !known {
				return
			}
			c.X, c.Y = 0, 0
		}
		casts = append(casts, c)
	}
	if runs && phase == 5 && !item && count <= 255 {
		add(sim.OriginalBookCast{AtCell: action == 0xe, Countdown: uint8(count),
			Retained: (kind == 8 || kind == 9) && binary.LittleEndian.Uint32(order[0x60:]) != 0},
			value("U64"), value("U5C"), int32(value("U60")), int32(value("U61")))
	}
	// One begun and not yet tried is tried at the next step, and pays then.
	if runs && phase == 0 && !item && progress == 2 && value("U136") == 0 {
		add(sim.OriginalBookCast{AtCell: action == 0xe, Ordered: true},
			value("U64"), value("U5C"), int32(value("U60")), int32(value("U61")))
	}
	c := sim.OriginalBookCast{AtCell: kind == 9, Ordered: true}
	switch {
	case savedCastWaits(order):
		c.Retained = binary.LittleEndian.Uint32(order[0x60:]) != 0
	case cast && kind == 0 && !item:
		c = sim.OriginalBookCast{AtCell: command == 0xe, Stored: true}
	case cast && kind == 6 && !item && !runs && progress <= 1:
		c.AtCell, c.Refused = command == 0xe, true
	default:
		return casts, wait
	}
	add(c, binary.LittleEndian.Uint32(order[0x30:]), binary.LittleEndian.Uint32(order[0x28:]), int32(order[0x3c]), int32(order[0x3d]))
	return casts, wait
}

// savedCastWaits reports an order of kind 8 or 9 at progress 0 or 3: a cast not
// yet begun (SAV-1807).
func savedCastWaits(order []byte) bool {
	return (order[8] == 8 || order[8] == 9) && (order[9] == 0 || order[9] == 3)
}
