package mapedit

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/formats/alm"
)

// recWord is a word of a record: its offset and byte width.
type recWord struct{ off, width int }

// recFill is a word of a new record that is not zero.
type recFill struct {
	recWord
	value uint32
}

// newUnitRow holds the size, fixed words and template words of a new type-6 record.
type newUnitRow struct {
	size         int
	fill         []recFill
	fromTemplate []recWord
}

// absentU16 is the absent value of the u16 words at +0x20 to +0x26
// (ALM-TAILU16-082, UNIT-PLACE-034).
const absentU16 = 0xFFFF

// firstNewUnit: override bytes absent, definition 0 so the class key
// resolves. Keys: class and secondary.
var firstNewUnit = &newUnitRow{
	size: alm.UnitSize,
	fill: []recFill{
		{recWord{alm.UnitHP, 2}, absentU16}, {recWord{alm.UnitHP + 2, 2}, absentU16},
		{recWord{alm.UnitMana, 2}, absentU16}, {recWord{alm.UnitMana + 2, 2}, absentU16},
	},
}

// secondNewUnit: health -1 (R2-ENGINE-2281); +0x0a and +0x20 are 0, which the
// actor builders do not read (R2-ENGINE-2653, Medium), so a map with no unit
// takes a new one. Keys: server id and the lookup index at +0x08, which the
// builders do not read either (R2-ENGINE-2654).
var secondNewUnit = &newUnitRow{
	size: alm.SecondUnitSize,
	fill: []recFill{{recWord{alm.SecondUnitHP, 2}, 0xFFFF}, {recWord{alm.SecondUnitHPMax, 2}, 0xFFFF}},
}

// NewUnitKeys names the two identity words NewUnit writes in order.
func (e *Editor) NewUnitKeys() [2]string { return NewUnitKeysFor(e.format) }

func NewUnitKeysFor(format alm.Format) [2]string {
	row, _ := originalSection(KindUnit, frame{format: format})
	return row.identityKeys
}

// UnitGiven is what a caller gives a new unit record: the cell words, the
// owner's roster slot, the values of the format's two keys, the flag word and
// the template unit a format that takes words from one reads.
type UnitGiven struct {
	Template int
	X, Y     uint32
	Owner    uint32
	Keys     [2]uint32
	Flags    uint32
}

func putWord(rec []byte, w recWord, v uint32) {
	if w.width == 2 {
		binary.LittleEndian.PutUint16(rec[w.off:], uint16(v))
		return
	}
	binary.LittleEndian.PutUint32(rec[w.off:], v)
}

// NewUnit builds a new type-6 record from the format's row and g, with the
// next free unit id (DIV-3209). PlaceUnit places it, as the first of a map
// without the record where the format's row lets Place create it.
func (e *Editor) NewUnit(g UnitGiven) ([]byte, error) {
	w, err := e.placementSection(KindUnit, "build a unit")
	if err != nil {
		return nil, err
	}
	row := w.sec.fresh
	if row == nil {
		return nil, fmt.Errorf("mapedit: the format has no new unit record")
	}
	var src []byte
	if len(row.fromTemplate) > 0 {
		if g.Template < 0 || g.Template >= w.n() {
			return nil, fmt.Errorf("mapedit: cannot build a unit: the map has %d, not %d", w.n(), g.Template)
		}
		at, l := w.at(g.Template)
		if l != row.size {
			return nil, fmt.Errorf("mapedit: cannot build a unit: the template is not a type-6 record")
		}
		src = e.data[at : at+l]
	}
	rec := make([]byte, row.size)
	fields := w.sec.fields(e, rec)
	keys := w.sec.identityKeys
	given := map[string]uint32{"owner": g.Owner, "flags": g.Flags, keys[0]: g.Keys[0], keys[1]: g.Keys[1]}
	written := []string{"owner", keys[0], keys[1]}
	if g.Flags != 0 {
		written = append(written, "flags")
	}
	for _, key := range written {
		f, ok := fieldByKey(fields, key)
		if !ok {
			return nil, fmt.Errorf("mapedit: the unit row has no field %q", key)
		}
		putWord(rec, recWord{f.Offset, f.Width}, given[key])
	}
	for _, t := range row.fromTemplate {
		copy(rec[t.off:t.off+t.width], src[t.off:t.off+t.width])
	}
	for _, f := range row.fill {
		putWord(rec, f.recWord, f.value)
	}
	putWord(rec, recWord{w.sec.x, 4}, g.X)
	putWord(rec, recWord{w.sec.y, 4}, g.Y)
	if g.Owner < 1 {
		return nil, fmt.Errorf("mapedit: cannot build a unit: owner slot %d", g.Owner)
	}
	if err := w.sec.renumber(e, w, rec); err != nil {
		return nil, fmt.Errorf("mapedit: cannot build a unit: %w", err)
	}
	return rec, nil
}
