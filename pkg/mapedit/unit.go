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
// the Target_Unit parameters of the script, past every id the map still names
// (namedUnitNumbers).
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
	named, err := e.namedUnitNumbers()
	if err != nil {
		return 0, err
	}
	for highest < 0xFFFF && named[highest+1] {
		highest++
	}
	if highest >= 0xFFFF {
		return 0, fmt.Errorf("the highest unit id is already %d", highest)
	}
	return uint16(highest + 1), nil
}

// NumberUnit gives unit i a unit id no other unit and no script target holds,
// as one edit, and answers it: the id the format's row gives a new unit.
func (e *Editor) NumberUnit(i int) (uint16, error) {
	w, err := e.walkIndex(KindUnit, "number", i)
	if err != nil {
		return 0, err
	}
	at, l := w.at(i)
	rec := cloneBytes(e.data[at : at+l])
	if err := w.sec.renumber(e, w, rec); err != nil {
		return 0, err
	}
	id := w.sec.stockID
	e.apply(edit{replace(at+id, e.data[at+id:at+id+2], rec[id:id+2])})
	return binary.LittleEndian.Uint16(rec[id:]), nil
}

// unitIDShared reports that another unit of w has the id of unit i: what names
// the id is then that unit's too.
func (e *Editor) unitIDShared(w walk, i int) bool {
	id := func(u int) uint16 {
		at, _ := w.at(u)
		return binary.LittleEndian.Uint16(e.data[at+w.sec.stockID:])
	}
	for u := 0; u < w.n(); u++ {
		if u != i && id(u) == id(i) {
			return true
		}
	}
	return false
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
	highest := uint32(0)
	err := e.scriptTargets(param, func(v uint32) {
		if uint64(v) < limit {
			highest = max(highest, v)
		}
	})
	return highest, err
}

// scriptTargets visits the value of each parameter of type param in the nodes
// of the type-7 script.
func (e *Editor) scriptTargets(param uint32, visit func(v uint32)) error {
	m, err := e.Map()
	if err != nil {
		return err
	}
	sc, err := m.Script()
	if err != nil {
		return err
	}
	for _, nodes := range [][]alm.ScriptNode{sc.Actions, sc.Conditions} {
		for _, n := range nodes {
			for k, t := range n.Type {
				if t == param {
					visit(n.Value[k])
				}
			}
		}
	}
	return nil
}

// namedUnitNumbers is every unit number the map names, whether a unit holds it
// or not: the script's Target_Unit parameters and the numbers its checks
// compare a unit with, the unit spell records and the speaker rows. A new unit
// that took one would answer to it. A speakers record that does not decode
// names nothing.
func (e *Editor) namedUnitNumbers() (map[uint32]bool, error) {
	m, err := e.Map()
	if err != nil {
		return nil, err
	}
	sc, err := m.Script()
	if err != nil {
		return nil, err
	}
	named := m.UnitSpellKeys()
	if err := e.scriptTargets(paramUnit, func(v uint32) { named[v] = true }); err != nil {
		return nil, err
	}
	checks := map[uint32]alm.ScriptNode{}
	for _, n := range sc.Conditions {
		checks[n.ID] = n
	}
	ops := e.Profile().Ops
	for _, t := range sc.Triggers {
		for k := range t.Pairs() {
			left, right, cmp := t.Pair(k)
			if cmp > 1 {
				continue
			}
			for _, side := range [2][2]uint32{{left, right}, {right, left}} {
				check, number := checks[side[0]], checks[side[1]]
				if scriptprofile.ComparesUnit(ops, check.Opcode, number.Opcode, number.Type[0]) {
					named[number.Value[0]] = true
				}
			}
		}
	}
	speakers, _ := m.Speakers()
	for _, row := range speakers {
		named[uint32(row.Unit)] = true
	}
	return named, nil
}

func (e *Editor) ScriptGroups() (map[uint32]bool, error) {
	used := map[uint32]bool{}
	err := e.scriptTargets(paramGroup, func(group uint32) { used[group] = true })
	return used, err
}

// NamedGroups is every group number the map names, whether a unit carries it or
// not: the script's Target_Group parameters and the outposts. The one place a
// new group asks.
func (e *Editor) NamedGroups() (map[uint32]bool, error) {
	named, err := e.ScriptGroups()
	if err != nil {
		return nil, err
	}
	m, err := e.Map()
	if err != nil {
		return nil, err
	}
	outposts, _ := m.OutpostEntries()
	for _, o := range outposts {
		named[o.Group] = true
	}
	return named, nil
}

// HighestGroup is the highest group id a type-6 record holds or the map names
// (NamedGroups), 0 when there is none: a group id above it is one no record,
// script or outpost of the map uses.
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
	named, err := e.NamedGroups()
	if err != nil {
		return 0, err
	}
	out := uint64(0)
	for g := range named {
		if g <= scriptprofile.PlayerGroupBase {
			out = max(out, uint64(g))
		}
	}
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
