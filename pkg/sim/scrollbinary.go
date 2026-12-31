package sim

import (
	"encoding/binary"
	"fmt"
)

const scrollRecordLen = 20

// A wide scroll keeps its high word after the fixed record.
const scrollWidePlace = 1 << 6

func (w *World) scrollSectionLen() int {
	n := 4
	for _, c := range w.scrollCasts {
		n += scrollRecordLen + itemByteLen(c.Item)
		if c.Index > 0xffff {
			n += 2
		}
	}
	return n
}

func (w *World) encodeScrolls(b []byte, off int) int {
	binary.LittleEndian.PutUint32(b[off:], uint32(len(w.scrollCasts)))
	off += 4
	for _, c := range w.scrollCasts {
		binary.LittleEndian.PutUint32(b[off:], uint32(c.Caster))
		binary.LittleEndian.PutUint32(b[off+4:], uint32(c.Target))
		binary.LittleEndian.PutUint32(b[off+8:], uint32(c.X))
		binary.LittleEndian.PutUint32(b[off+12:], uint32(c.Y))
		binary.LittleEndian.PutUint16(b[off+16:], uint16(c.Index))
		if c.AtCell {
			b[off+18] |= 1
		}
		if c.Started {
			b[off+18] |= 2
		}
		if c.Queued {
			b[off+18] |= 4
		}
		if c.FanPrepared {
			b[off+18] |= 8
		}
		if c.Held {
			b[off+18] |= 16
		}
		if c.BeforeRestore {
			b[off+18] |= 128
		}
		if c.Spent {
			b[off+18] |= 32
		}
		b[off+19] = c.Remaining
		if c.Index > 0xffff {
			b[off+18] |= scrollWidePlace
			binary.LittleEndian.PutUint16(b[off+scrollRecordLen:], uint16(c.Index>>16))
			off += 2
		}
		off = encodeItemAt(b, off+scrollRecordLen, c.Item)
	}
	return off
}

// scrollsFault is what the byte form refuses in the scroll casts of w.
func (w *World) scrollsFault() error {
	buf := make([]byte, w.scrollSectionLen())
	w.encodeScrolls(buf, 0)
	_, _, err := decodeScrolls(buf, w.entities, w.bounds, w.spells, itemCastSpell)
	return err
}

func decodeScrolls(b []byte, entities []Entity, bounds Bounds, spells []SpellRule, spellOf func(ItemInstance) (uint16, ScrollPower, bool)) ([]ScrollCast, int, error) {
	if len(b) < 4 {
		return nil, 0, fmt.Errorf("sim: truncated scroll count")
	}
	n := uint64(binary.LittleEndian.Uint32(b))
	if n > 2*uint64(len(entities)) || n > uint64((len(b)-4)/scrollRecordLen) {
		return nil, 0, fmt.Errorf("sim: invalid scroll count %d", n)
	}
	out, off := make([]ScrollCast, 0, int(n)), 4
	for i := uint64(0); i < n; i++ {
		if off > len(b)-scrollRecordLen {
			return nil, 0, fmt.Errorf("sim: truncated scroll record")
		}
		c := ScrollCast{Caster: EntityID(binary.LittleEndian.Uint32(b[off:])), Target: EntityID(binary.LittleEndian.Uint32(b[off+4:])), X: int32(binary.LittleEndian.Uint32(b[off+8:])), Y: int32(binary.LittleEndian.Uint32(b[off+12:])), Index: uint32(binary.LittleEndian.Uint16(b[off+16:])), AtCell: b[off+18]&1 != 0, Started: b[off+18]&2 != 0, Queued: b[off+18]&4 != 0, FanPrepared: b[off+18]&8 != 0, Held: b[off+18]&16 != 0, Spent: b[off+18]&32 != 0, Remaining: b[off+19]}
		c.BeforeRestore = b[off+18]&128 != 0
		if c.BeforeRestore && !c.Held || c.AtCell && c.Target != 0 || !c.Started && (c.Remaining > 1 || c.FanPrepared) || c.Started && c.Remaining == 0 ||
			c.Queued && (c.Started || c.Remaining != 0 || c.FanPrepared) || c.Held && (!c.Queued || c.Spent) {
			return nil, 0, fmt.Errorf("sim: invalid scroll lifecycle")
		}
		// A body, or a unit off the map, keeps its scroll until its next step.
		if indexOfEntity(entities, c.Caster) < 0 {
			return nil, 0, fmt.Errorf("sim: invalid scroll caster")
		}
		// A caster has one scroll cast and at most one queued scroll after it.
		if p := len(out) - 1; p >= 0 && (out[p].Caster > c.Caster || out[p].Caster == c.Caster && (!c.Queued || out[p].Queued)) {
			return nil, 0, fmt.Errorf("sim: unordered scroll casters")
		}
		if _, inside := cellIndexIn(bounds, c.X, c.Y); !inside {
			return nil, 0, fmt.Errorf("sim: scroll outside map")
		}
		if b[off+18]&scrollWidePlace != 0 {
			if len(b)-off < scrollRecordLen+2 || binary.LittleEndian.Uint16(b[off+scrollRecordLen:]) == 0 {
				return nil, 0, fmt.Errorf("sim: invalid wide scroll place")
			}
			c.Index |= uint32(binary.LittleEndian.Uint16(b[off+scrollRecordLen:])) << 16
			off += 2
		}
		off += scrollRecordLen
		item, used, err := decodeItemBytes(b[off:], "reserved scroll")
		if err != nil {
			return nil, 0, err
		}
		var (
			id uint16
			ok bool
		)
		id, _, ok = spellOf(item)
		found := false
		for _, rule := range spells {
			// At a cell too: the unit it was read at left (aimAtLastCell).
			if rule.ID == id && spellApplicable(rule) {
				found = true
				break
			}
		}
		if !ok || !found || c.Spent && item.ObjectID != 0 {
			return nil, 0, fmt.Errorf("sim: invalid reserved scroll")
		}
		c.Item = item
		off += used
		out = append(out, c)
	}
	return out, off, nil
}
