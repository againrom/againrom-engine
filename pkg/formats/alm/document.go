package alm

import (
	"encoding/binary"
	"fmt"
)

// recordSpan locates one record inside a document's retained copy: the
// absolute offset of its 20-byte header and its payload byte length, in file
// order.
type recordSpan struct {
	headerOff   int
	payloadSize int
}

// Document is a raw-backed model of one accepted .alm stream. It retains a
// single private flat copy of the bytes, interprets none of them, and writes
// itself back; the header fields the interpreted reader validates or stores
// without using — dataSize, the record tags and hdrLens, the per-map
// constants — ride the copy verbatim like every other byte, whatever they
// turn out to mean. No byte of the copy is ever routed through a float32, so
// a signalling-NaN bit pattern cannot be quieted by a conversion.
type Document struct {
	data   []byte       // the accepted stream, one private flat copy
	spans  []recordSpan // one per record the file header counts, file order
	format Format
}

// OpenDocument retains a map accepted by the shared reader in the selected
// format, defaulting to the first game's. Its physical spans use the reader's
// actual payload extents; declared lengths can differ in the second game.
func OpenDocument(data []byte, formats ...Format) (*Document, error) {
	d, _, err := OpenDocumentMap(data, formats...)
	return d, err
}

// OpenDocumentMap is OpenDocument with the map its one decode read.
func OpenDocumentMap(data []byte, formats ...Format) (*Document, *Map, error) {
	format := selectedFormat(formats)
	m, err := open(cloneBytes(data), format)
	if err != nil {
		return nil, nil, fmt.Errorf("alm: document rejected: %w", err)
	}
	return DocumentOf(m, data, format), m, nil
}

// DocumentOf is the document of data, which the format's reader read as m.
func DocumentOf(m *Map, data []byte, format Format) *Document {
	buf := cloneBytes(data)
	d := &Document{data: buf, format: format, spans: make([]recordSpan, 0, len(m.Records))}
	cursor := FileHeaderSize
	for _, rec := range m.Records {
		d.spans = append(d.spans, recordSpan{headerOff: cursor, payloadSize: int(rec.PayloadSize)})
		cursor += RecordHeaderSize + int(rec.PayloadSize)
	}
	return d
}

// Write serializes the document into a fresh buffer. The writer emits the
// retained copy and reconstructs nothing from interpreted values, so the
// unedited document writes back exactly the bytes it was opened from.
// Mutating a returned buffer affects neither the document nor any other
// write.
func (d *Document) Write() []byte {
	return cloneBytes(d.data)
}

// Map reads the retained bytes in the document's accepted format.
func (d *Document) Map() (*Map, error) {
	return open(d.data, d.format)
}

// Version returns the file header's formatVersion, read from the u32 at
// +0x10 of the retained copy on every call. The document stores no decoded
// state, so the result cannot disagree with the written bytes.
func (d *Document) Version() uint32 {
	return binary.LittleEndian.Uint32(d.data[FileFormatVersion:])
}

// ItemKey is an item code's class and row index (the whole low byte for class 14).
type ItemKey struct {
	Class, Index uint8
}

// ItemKeyOf returns the class and row index of item code c.
func ItemKeyOf(c uint16) ItemKey {
	return ItemKey{Class: ItemClass(c), Index: ItemIndex(c)}
}

func withItemKey(code uint16, k ItemKey) uint16 {
	if k.Class == lootClass14 {
		return code&^0x0fff | uint16(k.Class&lootClassMask)<<lootClassShift | uint16(k.Index)
	}
	return code&^(uint16(lootClassMask)<<lootClassShift|lootIndexMask) |
		uint16(k.Class&lootClassMask)<<lootClassShift | uint16(k.Index&lootIndexMask)
}

// ScriptItem is the item a script node's value names: the code's word, and the
// number of a mod's own material above it (DIV-7504).
func ScriptItem(v uint32) (word, own uint16) { return uint16(ScriptItemCodeBase + v), uint16(v >> 16) }

// ScriptItemValue is ScriptItem's inverse.
func ScriptItemValue(word, own uint16) uint32 {
	return uint32(own)<<16 | uint32(uint16(uint32(word)-ScriptItemCodeBase))
}

// Moves maps map-authored class, item and material numbers to their runtime
// numbers. A material is the upper half of an item's number.
type Moves struct {
	Units      map[int]int
	Structures map[int]int
	Scenery    map[int]int
	Items      map[ItemKey]ItemKey
	Materials  map[uint16]uint16
}

// item is the item of word and own after the moves, and whether they move it.
func (m Moves) item(word, own uint16, collect bool) (uint16, uint16, bool) {
	key, row := movedNumber(m.Items, ItemKeyOf(word), collect)
	if row {
		word = withItemKey(word, key)
	}
	to, material := movedNumber(m.Materials, own, collect)
	if material {
		own = to
	}
	return word, own, row || material
}

// Empty reports that m moves nothing.
func (m Moves) Empty() bool {
	return len(m.Units) == 0 && len(m.Structures) == 0 && len(m.Scenery) == 0 && len(m.Items) == 0 && len(m.Materials) == 0
}

func movedNumber[T comparable](numbers map[T]T, key T, collect bool) (T, bool) {
	if collect {
		numbers[key] = key
		return key, false
	}
	to, ok := numbers[key]
	return to, ok
}

func (d *Document) Numbers() (Moves, error) {
	return d.NumbersIn(nil)
}

func (d *Document) NumbersIn(keep func(record uint32, index int) bool) (Moves, error) {
	out := Moves{Units: map[int]int{}, Structures: map[int]int{}, Scenery: map[int]int{}, Items: map[ItemKey]ItemKey{}, Materials: map[uint16]uint16{}}
	err := d.move(out, true, keep)
	return out, err
}

// Move applies moves to the document's records in one pass over the records.
// Each value is read once and replaced at most once; values not in moves stay.
func (d *Document) Move(moves Moves) error {
	if moves.Empty() {
		return nil
	}
	return d.move(moves, false, nil)
}

func (d *Document) move(moves Moves, collect bool, keep func(uint32, int) bool) error {
	m, err := d.Map()
	if err != nil {
		return err
	}
	le := binary.LittleEndian
	for i, id := range d.RecordTypeIDs() {
		start, size := d.spans[i].headerOff+RecordHeaderSize, d.spans[i].payloadSize
		payload := d.data[start : start+size]
		switch id {
		case TypeOverlay:
			if !collect && len(moves.Scenery) == 0 {
				continue
			}
			for j, b := range payload[:min(len(payload), len(m.Overlay))] {
				if b == 0 || keep != nil && !keep(id, j) {
					continue
				}
				if to, ok := movedNumber(moves.Scenery, int(b), collect); ok {
					payload[j] = byte(to)
				}
			}
		case TypeObjects:
			if !collect && len(moves.Structures) == 0 || m.Meta.Count4 == 0 {
				continue
			}
			cur := 0
			for j := 0; j < int(m.Meta.Count4) && cur+ObjectSize <= len(payload); j++ {
				rec := payload[cur : cur+ObjectSize]
				kind := le.Uint32(rec[ObjectKind:])
				ext := kind == ObjectExtKind || (d.format == dialectROM2 && kind&rom2ObjectExt != 0)
				if keep == nil || keep(id, j) {
					if to, ok := movedNumber(moves.Structures, int(uint8(kind)), collect); ok {
						le.PutUint32(rec[ObjectKind:], kind&^0xff|uint32(uint8(to)))
					}
				}
				cur += ObjectSize
				if ext {
					cur += ObjectExtSize
				}
			}
		case TypeUnits:
			if !collect && len(moves.Units) == 0 || m.Meta.Count6 == 0 {
				continue
			}
			stride := size / int(m.Meta.Count6)
			if stride < UnitClass+2 || stride*int(m.Meta.Count6) != size {
				continue
			}
			for at := 0; at < size; at += stride {
				if keep != nil && !keep(id, at/stride) {
					continue
				}
				class := payload[at+UnitClass:]
				if to, ok := movedNumber(moves.Units, int(int16(le.Uint16(class))), collect); ok {
					le.PutUint16(class, uint16(to))
				}
			}
		case TypeScript:
			if keep != nil && !keep(id, 0) || !collect && len(moves.Items) == 0 && len(moves.Materials) == 0 {
				continue
			}
			frame, err := FrameScript(payload)
			if err != nil {
				continue
			}
			for _, arr := range [2]ScriptArray{frame.Actions, frame.Conditions} {
				for j := 0; j < arr.N; j++ {
					rec := payload[arr.First+j*arr.Size : arr.First+(j+1)*arr.Size]
					for k := range ScriptParams {
						if le.Uint32(rec[ScriptNodeTypes+4*k:]) != ScriptParamItem {
							continue
						}
						value := rec[ScriptNodeValues+4*k:]
						code, material := ScriptItem(le.Uint32(value))
						if word, own, ok := moves.item(code, material, collect); ok {
							le.PutUint32(value, ScriptItemValue(word, own))
						}
					}
				}
			}
		case TypeLoot:
			if !collect && len(moves.Items) == 0 && len(moves.Materials) == 0 || m.Meta.Word2C == 0 {
				continue
			}
			heads, end, err := lootHeads(m, payload)
			if err != nil || end != len(payload) {
				continue
			}
			head := LootHeadShort
			if m.FormatVersion >= LootWideHeadVersion {
				head = LootHeadWide
			}
			for j, h := range heads {
				if keep != nil && !keep(id, j) {
					continue
				}
				elemN := int(le.Uint32(payload[h+LootCount:]))
				for k := 0; k < elemN; k++ {
					elem := payload[h+head+k*LootElementSize:]
					code := le.Uint32(elem[LootElementCode:])
					if word, own, ok := moves.item(uint16(code), uint16(code>>16), collect); ok {
						le.PutUint32(elem[LootElementCode:], uint32(own)<<16|uint32(word))
					}
				}
			}
		case SecondTypeLists:
			if d.format != dialectROM2 || !collect && len(moves.Items) == 0 || listCount(m.Meta.Count11[0]) == 0 {
				continue
			}
			n11 := m.Meta.Count11
			want := rom2Type11A*listCount(n11[0]) + rom2Type11B*listCount(n11[1]) + rom2Type11C*listCount(n11[2])
			n11a := rom2Type11A * listCount(n11[0])
			if uint64(size) != want && !(i == len(d.spans)-1 && uint64(len(d.data)-start) >= want) {
				continue
			}
			// An offer holds sixteen bits, so it names no own material.
			offers := d.data[start : start+int(n11a)]
			for at := 0; at < len(offers); at += rom2Type11A {
				if keep != nil && !keep(id, at/rom2Type11A) {
					continue
				}
				if le.Uint32(offers[at+4:])&2 == 0 {
					continue
				}
				code := le.Uint16(offers[at+8:])
				if to, ok := movedNumber(moves.Items, ItemKeyOf(code), collect); ok {
					le.PutUint16(offers[at+8:], withItemKey(code, to))
				}
			}
		}
	}
	return nil
}

// RecordTypeIDs returns the records' typeIds in file order, read from each
// indexed header's typeId word on every call into a fresh slice. Its length is
// the stream's own record count, which is at least three and need not be ten;
// an id at or above 10 appears here like any other, since the document types
// nothing and interprets nothing. Mutating a returned slice changes nothing the
// document holds.
func (d *Document) RecordTypeIDs() []uint32 {
	ids := make([]uint32, len(d.spans))
	for i, sp := range d.spans {
		ids[i] = binary.LittleEndian.Uint32(d.data[sp.headerOff+RecordTypeID:])
	}
	return ids
}

// RecordCount returns how many records the document holds — the length
// RecordTypeIDs returns and the exclusive upper bound of RecordPayload's index.
func (d *Document) RecordCount() int { return len(d.spans) }

// RecordPayload returns the byte-exact payload of record i in file order,
// cloned from the retained copy on every call. Mutating a returned slice
// changes nothing the document holds. An i outside 0..RecordCount()-1 reaches
// the span subscript unguarded and panics exactly as an out-of-range slice
// index does: misuse, not data.
func (d *Document) RecordPayload(i int) []byte {
	sp := d.spans[i]
	start := sp.headerOff + RecordHeaderSize
	return cloneBytes(d.data[start : start+sp.payloadSize])
}
