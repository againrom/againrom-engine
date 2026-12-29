package game

import (
	"encoding/binary"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

type savedCastSources struct {
	doc      *sav.DocumentData
	spells   map[uint32]uint32
	incoming map[archiveIndex]uint32
}

func savedCastSourcesOf(doc *sav.DocumentData) *savedCastSources {
	out := &savedCastSources{doc: doc, spells: map[uint32]uint32{}}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Spell" {
			continue
		}
		key, err := savedStructureValue(r, "This")
		id, idErr := savedStructureValue(r, "S08")
		if err == nil && idErr == nil && key != 0 {
			out.spells[key] = id
		}
	}
	return out
}

func (s *savedCastSources) scroll(ref archiveIndex) (*sim.ItemInstance, uint16) {
	if s.doc == nil || ref == 0 || int(ref) > len(s.doc.Objects) || s.doc.Objects[ref-1].Class != "Item" {
		return nil, 0
	}
	if s.incoming == nil {
		s.incoming = savedDocumentIncoming(s.doc)
	}
	if s.incoming[ref] != 1 {
		return nil, 0
	}
	row, err := savedItemRecord(s.doc, ref)
	if err != nil || row.Value.Count != 1 {
		return nil, 0
	}
	id, _, ok := sim.ScrollSpell(row.Value.ItemInstance)
	if !ok {
		return nil, 0
	}
	return &row.Value.ItemInstance, id
}

// savedCastsOf reads the casts actor id's record r holds,
// and the steps of the recovery it is in. command is the order state, action
// and phase the actor's own, order the Order block; both games hold a cast's
// words at the same places of it. A cast that runs lies in the actor's fields
// (SAV-1807, R2-ENGINE-543, R2-ENGINE-1401), one ordered in the order's: the
// pending kind +8 is 0 until the group pass reads it, or 6 while its caster
// strikes a victim in reach behind a refused way (AI-1296, R2-ENGINE-3687),
// and 8 or 9 once read (R2-ENGINE-6445). A scroll has no Spell record
// (SAV-1771). Only an item held by U68 alone can be the detached scroll.
func savedCastsOf(r *sav.DocumentRecordData, id sim.EntityID, command, action, phase uint32, order []byte, keys *savedActorKeys, sources *savedCastSources) (casts []sim.OriginalBookCast, wait uint16) {
	value := func(name string) uint32 { v, _ := savedStructureValue(r, name); return v }
	count := value("U6C")
	runs, cast := action == 0xd || action == 0xe, command == 0xd || command == 0xe
	borrow, _ := savedObjectRefs(r, "U68")
	item := slices.ContainsFunc(borrow, func(ref archiveIndex) bool { return ref != 0 })
	kind, progress := order[8], order[9]
	var scroll *sim.ItemInstance
	var scrollID uint16
	if len(borrow) == 1 {
		scroll, scrollID = sources.scroll(borrow[0])
	}
	// The caster starts no cast before its recovery ends (MAGIC-CADENCE-126,
	// R2-ENGINE-543).
	if runs && phase == 7 && count <= 255 {
		wait = sim.RecoverySteps(uint8(count))
	}
	add := func(c sim.OriginalBookCast, spell, target uint32, x, y int32) {
		number, known := sources.spells[spell]
		if c.Spent {
			if !known || number == 0 || number > 255 {
				return
			}
			c.Scroll = &sim.ItemInstance{Code: 0xe00, Kind: 4, Effects: []sim.ItemEffect{{Kind: sim.ItemEffectCast, Operand: number}}}
		} else if scroll != nil && (!known || number == uint32(scrollID)) {
			number, known, c.Scroll = uint32(scrollID), true, scroll
		}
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
	orderedKey := binary.LittleEndian.Uint32(order[0x30:])
	if scroll != nil && cast && phase == 5 && kind == 0 && progress == 2 && count > 0 && count <= 255 && (action == 0 || runs && orderedKey != value("U64") && orderedKey != 0) {
		add(sim.OriginalBookCast{AtCell: order[0x5c] == 0, Countdown: uint8(count), Spent: true}, value("U64"), value("U5C"), int32(value("U60")), int32(value("U61")))
		if number, ok := sources.spells[orderedKey]; ok {
			queued := len(casts) != 0
			add(sim.OriginalBookCast{AtCell: command == 0xe, Ordered: true, Queued: queued, Stored: !queued, Spent: !queued || number != uint32(scrollID), BeforeRestore: action == 0}, orderedKey, binary.LittleEndian.Uint32(order[0x28:]), int32(order[0x3c]), int32(order[0x3d]))
		}
		return casts, wait
	}
	retained := (kind == 8 || kind == 9) && binary.LittleEndian.Uint32(order[0x60:]) != 0
	runningRetained := retained && kind == sim.CastOrderKind(action == 0xe)
	if runs && phase == 5 && (!item || scroll != nil && progress == 2) && count <= 255 {
		add(sim.OriginalBookCast{AtCell: action == 0xe, Countdown: uint8(count),
			Retained: runningRetained},
			value("U64"), value("U5C"), int32(value("U60")), int32(value("U61")))
	}
	// One begun and not yet tried is tried at the next step, and pays then.
	if runs && phase == 0 && (!item || scroll != nil) && progress == 2 && value("U136") == 0 {
		add(sim.OriginalBookCast{AtCell: action == 0xe, Ordered: true, Retained: runningRetained, Installed: scroll != nil},
			value("U64"), value("U5C"), int32(value("U60")), int32(value("U61")))
	}
	c := sim.OriginalBookCast{AtCell: kind == 9, Ordered: true}
	switch {
	case savedCastWaits(order):
		c.Retained = retained
	case cast && kind == 0 && (!item || scroll != nil && progress != 2):
		c = sim.OriginalBookCast{AtCell: command == 0xe, Stored: true}
	case cast && kind == 6 && (!item || scroll != nil) && !runs && progress <= 1:
		c.AtCell, c.Refused = command == 0xe, true
	default:
		return casts, wait
	}
	add(c, orderedKey, binary.LittleEndian.Uint32(order[0x28:]), int32(order[0x3c]), int32(order[0x3d]))
	return casts, wait
}

// savedCastWaits reports an order of kind 8 or 9 at progress 0 or 3: a cast not
// yet begun (SAV-1807).
func savedCastWaits(order []byte) bool {
	return (order[8] == 8 || order[8] == 9) && (order[9] == 0 || order[9] == 3)
}
