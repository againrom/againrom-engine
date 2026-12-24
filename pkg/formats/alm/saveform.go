package alm

import (
	"encoding/binary"
)

const (
	// saveFormVersion is the file version the original editor writes
	// (ALM-SAVE-255). The layout rules below hold from it up; a file below it
	// is returned as it is.
	saveFormVersion = 990

	// firstSlot is the player an unmatched owner is bound to (ALM-SAVE-256).
	firstSlot = 1

	// orphanUnitID is the unit id a loot record with no owner unit moves to
	// (ALM-SAVE-255).
	orphanUnitID = 1
)

// saveFormFixes says, per format, whether the save rewrites owners and loot
// links. The second game's rows are unread, so its map is kept as loaded.
var saveFormFixes = [...]bool{FirstFormat: true, SecondFormat: false}

// SaveForm returns the bytes the original editor's save writes for the map in
// data; every other byte rides the input, so a map the editor wrote itself
// comes back equal. A file below version 990 is returned as it is.
//
//   - A unit whose owner matches no type-5 record (ids 1 to the record count)
//     is owned by player 1 (ALM-SAVE-256).
//   - A unit's loot link outside 1 to the loot count is written as 0, and a
//     loot record a unit links takes that unit's id as owner (ALM-SAVE-255).
//   - A loot record with an owner takes the owner unit's position; one whose
//     owner is no unit moves to the unit with id 1 (ALM-SAVE-255, DIV-3252).
func SaveForm(data []byte, formats ...Format) ([]byte, error) {
	doc, err := OpenDocument(data, formats...)
	if err != nil {
		return nil, err
	}
	out := doc.Write()
	if !saveFormFixes[doc.format] || doc.Version() < saveFormVersion {
		return out, nil
	}
	m, err := doc.Map()
	if err != nil {
		return nil, err
	}
	pay := func(id uint32) []byte {
		var found []byte
		for i, tid := range doc.RecordTypeIDs() {
			if tid == id {
				sp := doc.spans[i]
				start := sp.headerOff + RecordHeaderSize
				found = out[start : start+sp.payloadSize]
			}
		}
		return found
	}
	units, lootBytes := pay(6), pay(8)
	le := binary.LittleEndian
	nUnits := len(m.Units)
	players := len(m.Groups)

	var heads []int
	if lootBytes != nil {
		heads, _, err = lootHeads(m, lootBytes)
		if err != nil {
			return nil, err
		}
	}
	unitOff := func(i int) int { return i * UnitSize }

	for i := 0; i < nUnits; i++ {
		u := units[unitOff(i):]
		if players > 0 {
			if o := le.Uint32(u[UnitOwner:]); o < 1 || o > uint32(players) {
				le.PutUint32(u[UnitOwner:], firstSlot)
			}
		}
		link := le.Uint32(u[UnitLoot:])
		if link < 1 || link > uint32(len(heads)) {
			le.PutUint32(u[UnitLoot:], 0)
			continue
		}
		le.PutUint32(lootBytes[heads[link-1]+LootOwner:], uint32(le.Uint16(u[UnitID:])))
	}

	unitByID := func(id uint32) int {
		for i := 0; i < nUnits && id <= 0xffff; i++ {
			if uint32(le.Uint16(units[unitOff(i)+UnitID:])) == id {
				return i
			}
		}
		return -1
	}
	for j, h := range heads {
		owner := le.Uint32(lootBytes[h+LootOwner:])
		if owner == 0 {
			continue
		}
		at := unitByID(owner)
		if at < 0 {
			if at = unitByID(orphanUnitID); at < 0 {
				continue
			}
			le.PutUint32(lootBytes[h+LootOwner:], orphanUnitID)
			le.PutUint32(units[unitOff(at)+UnitLoot:], uint32(j+1))
		}
		copy(lootBytes[h+LootX:h+LootX+8], units[unitOff(at):unitOff(at)+8])
	}
	return out, nil
}

// ReadableLoot returns the map in data with its type-8 section cut to the
// records that read whole, in the save form, and whether it was cut. It cuts
// only a section the save form refuses; any other map comes back as it is.
func ReadableLoot(data []byte, formats ...Format) ([]byte, bool) {
	doc, m, err := OpenDocumentMap(data, formats...)
	if err != nil || !saveFormFixes[doc.format] || doc.Version() < saveFormVersion {
		return data, false
	}
	meta, loot := -1, -1
	for i, tid := range doc.RecordTypeIDs() {
		switch tid {
		case TypeMeta:
			meta = i
		case 8:
			loot = i
		}
	}
	if meta < 0 || loot < 0 {
		return data, false
	}
	heads, end, err := lootHeads(m, doc.RecordPayload(loot))
	if err == nil {
		return data, false
	}
	out, le := doc.Write(), binary.LittleEndian
	le.PutUint32(out[doc.spans[meta].headerOff+RecordHeaderSize+MetaLootCount:], uint32(len(heads)))
	sp := doc.spans[loot]
	le.PutUint32(out[sp.headerOff+RecordPayloadSize:], uint32(end))
	start := sp.headerOff + RecordHeaderSize
	out = append(out[:start+end], out[start+sp.payloadSize:]...)
	if out, err = SaveForm(out, doc.format); err != nil {
		return data, false
	}
	return out, true
}

// lootHeads returns the payload offset of each type-8 record's head, walked
// as Loot walks them, and the end of the last one that reads whole.
func lootHeads(m *Map, b []byte) ([]int, int, error) {
	head := LootHeadShort
	if m.FormatVersion >= LootWideHeadVersion {
		head = LootHeadWide
	}
	var heads []int
	off := 0
	for i := int64(0); i < int64(m.Meta.Word2C); i++ {
		if len(b)-off < head {
			return heads, off, errLootWalk
		}
		n := int64(binary.LittleEndian.Uint32(b[off:]))
		if n*LootElementSize > int64(len(b)-off-head) {
			return heads, off, errLootWalk
		}
		heads = append(heads, off)
		off += head + int(n)*LootElementSize
	}
	return heads, off, nil
}

type saveFormError string

func (e saveFormError) Error() string { return string(e) }

const errLootWalk saveFormError = "alm: type8 records do not fit their payload"
