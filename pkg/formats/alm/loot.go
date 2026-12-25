package alm

// The type-8 leaf grammar: the map's own authored loot.
//
// alm.go decodes the type-8 record as a raw body only (LootSection) and says
// so in its own comment: the payload carries no count of its own, so a
// reader cannot even tell how many records it holds without the type-0
// metadata word that sits beside it.
//
// Nothing here resolves an item code to anything. class and index are a bit
// split and nothing more; what a class or an index NAMES is a data-tier
// question this leaf does not answer.

import (
	"encoding/binary"
	"fmt"
)

const (
	lootClassShift       = 8
	lootClassMask        = 0x0f
	lootIndexMask        = 0x1f
	lootIndexMaskClass14 = 0xff
	lootClass14          = 14
)

// LootElement is one 10-byte item entry inside a loot record (spec.md
// "An element").
//
// Code is the element's leading word, carried whole; ItemCode reads its low
// 16 bits, which is the item code proper. Field04 is the next word, read only
// by the original on the stock arm and given no meaning here. TileMarkerIndex
// is a 1-based index into the map's own type-9 enchantment list — 0 names
// none. This leaf preserves the link; mapload resolves it only where the
// linked record has the item-effect shape.
type LootElement struct {
	Code            uint32 // +0x00, whole; ItemCode() takes the low 16 bits
	Field04         uint16 // +0x04, whole, unread by this build
	TileMarkerIndex uint32 // +0x06, 1-based index into TileMarkers; 0 names none
}

// ItemCode returns the element's item code: the low 16 bits of its leading
// word (spec.md "An item code").
func (e LootElement) ItemCode() uint16 { return uint16(e.Code) }

// LootRecord is one entry of the type-8 section: a head and its elements
// (spec.md "A loot record").
//
// Owner, X, Y and Gold are carried at the file's own u32 width and range-
// checked nowhere, following Unit.Owner's precedent in this reader. Gold is
// 0 on a short (16-byte) head — the file never wrote a fifth word there, so
// there is nothing to read rather than a zero this reader invents.
type LootRecord struct {
	Owner    uint32 // +0x04, 0 puts the record on the ground
	X        uint32 // +0x08, fixed point
	Y        uint32 // +0x0c, fixed point
	Gold     uint32 // +0x10, present only on the 20-byte head; 0 on the short head
	Elements []LootElement
}

// Ground reports whether the record's owner word is 0 — a ground record,
// making a sack, as opposed to a stock record naming an existing actor
// (spec.md "A ground record"/"a stock record").
func (r LootRecord) Ground() bool { return r.Owner == 0 }

func (r LootRecord) CellX() int32 { return int32(r.X) >> 8 }
func (r LootRecord) CellY() int32 { return int32(r.Y) >> 8 }

// SackCell is the cell of the sack r lays on m: the low byte of each cell
// coordinate (ALM-SACK-065). A map past 256 cells, which only this engine
// loads, keeps the whole coordinate.
func (m *Map) SackCell(r LootRecord) (x, y int32) {
	bits := SackCellBits(int(m.Width), int(m.Height))
	return int32(uint32(r.X)&bits) >> 8, int32(uint32(r.Y)&bits) >> 8
}

// SackCellBits are the bits of a sack's X and Y that make its cell on a map of
// width x height cells.
func SackCellBits(width, height int) uint32 {
	if width > 256 || height > 256 {
		return ^uint32(0)
	}
	return 0xffff
}

// Loot is a map's decoded type-8 payload: every loot record the section
// authors, in file order.
type Loot struct {
	Records []LootRecord
}

func ItemClass(code uint16) uint8 {
	return uint8((code >> lootClassShift) & lootClassMask)
}

func ItemIndex(code uint16) uint8 {
	if ItemClass(code) == lootClass14 {
		return uint8(code & lootIndexMaskClass14)
	}
	return uint8(code & lootIndexMask)
}

// LinkedLoot is Loot as both games hold it once the units are read: a record a
// unit's own link names takes that unit's id as owner, whatever its head says,
// a later unit's over an earlier one's (ALM-LINK-321, R2-ASSET-119). A link
// past the records joins nothing here; the original's signed test admits those
// from 0x80000001 on, which aliases record 0, and what the rest reach is unknown.
func (m *Map) LinkedLoot() (Loot, error) {
	loot, err := m.Loot()
	if err != nil {
		return loot, err
	}
	for _, u := range m.Units {
		if u.LootLink != 0 && uint64(u.LootLink) <= uint64(len(loot.Records)) {
			loot.Records[u.LootLink-1].Owner = uint32(u.UnitID)
		}
	}
	return loot, nil
}

// Loot decodes the type-8 payload into its records.
//
// It is a METHOD ON THE DECODED MAP and not a second entry point, exactly as
// Script() is: a caller cannot ask for the leaf grammar of bytes this
// package never accepted as a map.
func (m *Map) Loot() (Loot, error) {
	b := m.LootSection.Body

	headSize := LootHeadShort
	if m.FormatVersion >= LootWideHeadVersion {
		headSize = LootHeadWide
	}

	n := int64(m.Meta.Word2C)
	var records []LootRecord
	off := 0
	for i := int64(0); i < n; i++ {
		if len(b)-off < headSize {
			return Loot{}, fmt.Errorf("alm: type8 record %d head does not fit in payload at offset %d (%d byte(s) left, want %d)",
				i, off, len(b)-off, headSize)
		}
		head := b[off : off+headSize]
		rec := LootRecord{
			Owner: binary.LittleEndian.Uint32(head[LootOwner:]),
			X:     binary.LittleEndian.Uint32(head[LootX:]),
			Y:     binary.LittleEndian.Uint32(head[LootY:]),
		}
		if headSize == LootHeadWide {
			rec.Gold = binary.LittleEndian.Uint32(head[LootGold:])
		}
		elemN := int64(binary.LittleEndian.Uint32(head[LootCount:]))
		off += headSize

		span := elemN * LootElementSize
		if span > int64(len(b)-off) {
			return Loot{}, fmt.Errorf("alm: type8 record %d declares %d element(s) at offset %d, which are %d byte(s), and %d remain",
				i, elemN, off, span, len(b)-off)
		}
		elems := make([]LootElement, elemN)
		for k := range elems {
			e := b[off+int(k)*LootElementSize : off+(int(k)+1)*LootElementSize]
			elems[k] = LootElement{
				Code:            binary.LittleEndian.Uint32(e[LootElementCode:]),
				Field04:         binary.LittleEndian.Uint16(e[LootElementField04:]),
				TileMarkerIndex: binary.LittleEndian.Uint32(e[LootElementMarker:]),
			}
		}
		off += int(span)
		rec.Elements = elems
		records = append(records, rec)
	}

	if off != len(b) {
		return Loot{}, fmt.Errorf("alm: type8 walk consumed %d of %d payload bytes", off, len(b))
	}
	return Loot{Records: records}, nil
}
