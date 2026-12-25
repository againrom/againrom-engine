package alm

import (
	"encoding/binary"
)

const enchantmentHeadSize = 26
const enchantmentElementSize = 6
const enchantmentTagSize = 4

// WholePowerMark in the high byte of a cell spell's power word says the cast
// takes the low byte whole. The first game reads the low byte alone and casts
// above WholePowerFrom as at it (ALM-T9CAST-333, MAGIC-862, DIV-7071).
const (
	WholePowerMark uint16 = 0x8000
	WholePowerFrom uint16 = 100
)

// CellPower is a cell spell's power as its record states it, and whether the
// word carries the mark. A word above a byte without the mark reads as it is.
func (r Enchantment) CellPower() (power uint16, whole bool) {
	return CellPowerOf(uint16(r.SpellRaw >> 16))
}

// CellPowerOf is CellPower of the word itself.
func CellPowerOf(word uint16) (power uint16, whole bool) {
	if low := word & 0xff; word&^0xff == WholePowerMark && low > WholePowerFrom {
		return low, true
	}
	return word, false
}

// HeldPowerOf is the power a first-game cast takes from the word, and whether
// it is held there: a byte above WholePowerFrom without the mark casts at it.
func HeldPowerOf(word uint16) (power uint16, held bool) {
	power, whole := CellPowerOf(word)
	if whole || power <= WholePowerFrom || power > 0xff {
		return power, false
	}
	return WholePowerFrom, true
}

// EnchantmentRecordSize is the length of the type-9 record at the start of b,
// whose head leaves out omitted leading bytes, or -1 when it does not fit.
func EnchantmentRecordSize(b []byte, omitted int) int {
	head := enchantmentHeadSize - omitted
	if len(b) < head {
		return -1
	}
	n := uint64(binary.LittleEndian.Uint32(b[head-4:]))
	if n > uint64(len(b)-head)/enchantmentElementSize {
		return -1
	}
	return head + int(n)*enchantmentElementSize
}

// EnchantmentOmitted is how many leading bytes the records of a type-9 body
// leave out of the head, for the map reader and the editor alike. A record of
// a file older than the tag version has no tag. A body of such a file that
// reads only with the tag is one an earlier editor of ours added to.
func EnchantmentOmitted(version, count uint32, body []byte) int {
	if version >= enchantmentTagVersion {
		return 0
	}
	if !enchantmentsFill(count, body, enchantmentTagSize) && enchantmentsFill(count, body, 0) {
		return 0
	}
	return enchantmentTagSize
}

// enchantmentsFill reports count records that take body exactly.
func enchantmentsFill(count uint32, body []byte, omitted int) bool {
	off := 0
	for i := uint32(0); i < count; i++ {
		size := EnchantmentRecordSize(body[off:], omitted)
		if size < 0 {
			return false
		}
		off += size
	}
	return off == len(body)
}

func (m *Map) decodeEnchantments() error {
	if !m.Present(TypeTileMarkers) {
		m.Enchantments = nil
		return nil
	}
	b := m.TileMarkers.Body
	off := 0
	// An untagged record's tag reads as zero.
	tag := EnchantmentOmitted(m.FormatVersion, m.TileMarkers.Count, b)
	head := enchantmentHeadSize - tag
	// Count comes from the file. Bound the capacity by the smallest possible
	// number of records the already in-bounds body could hold before allocating;
	// a malformed raw section may advertise billions beside only a few bytes.
	out := make([]Enchantment, 0, enchantmentCapacity(m.TileMarkers.Count, len(b)))
	for i := uint32(0); i < m.TileMarkers.Count; i++ {
		if len(b)-off < head {
			// Type 9 was historically raw-preserved, and editor inputs may
			// carry a body outside the newly decoded item grammar. Preserve
			// that acceptance surface. A non-zero item link still fails in
			// mapload because there is no decoded record for it to resolve.
			m.Enchantments = nil
			return nil
		}
		var h [enchantmentHeadSize]byte
		copy(h[tag:], b[off:off+head])
		n := binary.LittleEndian.Uint32(h[22:26])
		span := uint64(n) * enchantmentElementSize
		if span > uint64(len(b)-off-head) {
			m.Enchantments = nil
			return nil
		}
		r := Enchantment{
			Tag:      binary.LittleEndian.Uint32(h[0:4]),
			X:        binary.LittleEndian.Uint32(h[4:8]),
			Y:        binary.LittleEndian.Uint32(h[8:12]),
			A:        binary.LittleEndian.Uint16(h[12:14]),
			B:        binary.LittleEndian.Uint16(h[14:16]),
			C:        binary.LittleEndian.Uint16(h[16:18]),
			SpellRaw: binary.LittleEndian.Uint32(h[18:22]),
			Elements: make([]EnchantmentElement, n),
		}
		off += head
		for k := range r.Elements {
			e := b[off+k*enchantmentElementSize : off+(k+1)*enchantmentElementSize]
			r.Elements[k] = EnchantmentElement{
				Kind: binary.LittleEndian.Uint16(e[0:2]),
				Low:  binary.LittleEndian.Uint16(e[2:4]),
				High: binary.LittleEndian.Uint16(e[4:6]),
			}
		}
		off += int(span)
		out = append(out, r)
	}
	if off != len(b) {
		m.Enchantments = nil
		return nil
	}
	m.Enchantments = out
	return nil
}

func enchantmentCapacity(count uint32, bodyLen int) int {
	capacity := bodyLen / (enchantmentHeadSize - 4)
	if uint64(count) < uint64(capacity) {
		return int(count)
	}
	return capacity
}
