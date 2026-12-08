package mapedit

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
)

// UnitCount returns the number of type-6 records in the map, and zero on a map
// that carries no type-6 record at all.
//
// It is read from #type6 at type-0 +0x24, not from the type-6 payload's length.
// With the record absent the count word is inert rather than authoritative: the
// engine's unit case never runs, so the figure names records nothing will read,
// and the decoded view has no units there either.
func (e *Editor) UnitCount() int { return e.Count(KindUnit) }

// UnitRecord returns the 70 bytes of the record at file-order index i as a fresh
// copy, or an error and no record if there is no such index. The copy is the
// point: the cheap way to a record this model will accept is to clone one that
// is already in the map, and a window into the buffer would edit the map
// without going through an edit.
func (e *Editor) UnitRecord(i int) ([]byte, error) { return e.Record(KindUnit, i) }

// PlaceUnit appends record, exactly 70 bytes copied verbatim, after the last
// type-6 record and returns its file-order index. A map that carries no type-6
// record is a rejection and not the first unit of a new roster.
func (e *Editor) PlaceUnit(record []byte) (int, error) { return e.Place(KindUnit, record) }

// CloneUnit is CloneRecord for a unit; renumberUnit gives the copy its unit id.
func (e *Editor) CloneUnit(i int, x, y uint32) (int, error) { return e.CloneRecord(KindUnit, i, x, y) }

// MoveUnit sets the X and Y words of unit i, leaving its other 62 bytes as
// they arrived.
func (e *Editor) MoveUnit(i int, x, y uint32) error { return e.Move(KindUnit, i, x, y) }

// DeleteUnit removes unit i, decrementing #type6 and shifting every later
// index down by one: the mirror of PlaceUnit.
func (e *Editor) DeleteUnit(i int) error { return e.Delete(KindUnit, i) }

// UnitFields returns a copy of the settable type-6 fields in window order.
func UnitFields() []UnitField { return append([]UnitField(nil), unitFields...) }

// UnitFieldValue reads the field named key from unit i.
func (e *Editor) UnitFieldValue(i int, key string) (int64, error) {
	return e.FieldValue(KindUnit, i, key)
}

// SetUnitField writes v into the field named key of unit i as one edit.
func (e *Editor) SetUnitField(i int, key string, v int64) error {
	return e.SetField(KindUnit, i, key, v)
}

// renumberUnit sets a clone's unit id to one above the highest of every
// type-6 unit id and every unit id a Target_Unit parameter of the type-7
// script names, so a script id whose unit was deleted stays unclaimed. The
// group id and every other byte stay the source's. A map whose next id would
// pass 0xFFFF is refused: the u16 field has no next value (ALM-UNIT-048).
func renumberUnit(e *Editor, w walk, rec []byte) error {
	next, err := e.nextUnitID(w)
	if err != nil {
		return err
	}
	binary.LittleEndian.PutUint16(rec[alm.UnitID:], next)
	return nil
}

// nextUnitID is the unit id one above the highest of the units w walks and of
// the Target_Unit parameters of the script.
func (e *Editor) nextUnitID(w walk) (uint16, error) {
	highest := uint32(0)
	for k := 0; k < w.n(); k++ {
		at, _ := w.at(k)
		highest = max(highest, uint32(binary.LittleEndian.Uint16(e.data[at+alm.UnitID:])))
	}
	scripted, err := e.highestScriptUnit()
	if err != nil {
		return 0, err
	}
	highest = max(highest, scripted)
	if highest >= 0xFFFF {
		return 0, fmt.Errorf("the highest unit id is already %d", highest)
	}
	return uint16(highest + 1), nil
}

// NumberUnit gives unit i a unit id no other unit and no script target holds,
// as one edit, and answers it.
func (e *Editor) NumberUnit(i int) (uint16, error) {
	w, err := e.walkIndex(KindUnit, "number", i)
	if err != nil {
		return 0, err
	}
	next, err := e.nextUnitID(w)
	if err != nil {
		return 0, err
	}
	at, _ := w.at(i)
	was := e.data[at+alm.UnitID : at+alm.UnitID+2]
	e.apply(edit{replace(at+alm.UnitID, was, binary.LittleEndian.AppendUint16(nil, next))})
	return next, nil
}

// Script parameter type code of a Target_Unit value, and the first value of the
// hero band, which names the party and no placed unit.
const (
	scriptUnitParam = 4
	scriptHeroBand  = 10001
)

// highestScriptUnit is the highest unit id a Target_Unit parameter of the type-7
// script names below the hero band, 0 when the map has no script or none.
func (e *Editor) highestScriptUnit() (uint32, error) {
	return e.highestScriptTarget(scriptUnitParam, scriptHeroBand)
}

func (e *Editor) highestScriptTarget(param uint32, limit uint64) (uint32, error) {
	m, err := e.Map()
	if err != nil {
		return 0, err
	}
	sc, err := m.Script()
	if err != nil {
		return 0, err
	}
	highest := uint32(0)
	for _, nodes := range [][]alm.ScriptNode{sc.Actions, sc.Conditions} {
		for _, n := range nodes {
			for k, t := range n.Type {
				if t == param && uint64(n.Value[k]) < limit {
					highest = max(highest, n.Value[k])
				}
			}
		}
	}
	return highest, nil
}

// HighestGroup is the highest group id a type-6 record holds or a
// Target_Group parameter of the type-7 script names, 0 when there is none: a
// group id above it is one no record and no script of the map uses.
func (e *Editor) HighestGroup() (uint64, error) {
	m, err := e.Map()
	if err != nil {
		return 0, err
	}
	// The editor hands out fresh ids up to PlayerGroupBase only, so a fresh id
	// never meets a reserved value. Ids above the base stay out of the counter
	// whether the game reserves them or reads them as ordinary groups: no
	// fresh id can equal one, and counting them would push the counter into
	// the reserved band.
	highest, err := e.highestScriptTarget(paramGroup, uint64(scriptprofile.PlayerGroupBase)+1)
	if err != nil {
		return 0, err
	}
	out := uint64(highest)
	for _, u := range m.Units {
		if u.GroupID <= scriptprofile.PlayerGroupBase {
			out = max(out, uint64(u.GroupID))
		}
	}
	return out, nil
}

// sizeWordPart is the part that moves a located record's own payloadSize word,
// in its 20-byte header, by delta bytes.
func (e *Editor) sizeWordPart(sp span, delta int) part {
	return e.wordPart(sp.headerOff+alm.RecordPayloadSize, delta)
}

// wordPart builds the part that adds delta to the little-endian word at absolute
// offset at. Every caller adds or removes one record's or element's worth after
// establishing that the word is large enough to take it.
func (e *Editor) wordPart(at, delta int) part {
	var img [4]byte
	binary.LittleEndian.PutUint32(img[:], uint32(int64(e.u32(at))+int64(delta)))
	return replace(at, e.data[at:at+len(img)], img[:])
}
