package alm

import (
	"fmt"
	"iter"
	"slices"
)

// CellBinding is the type-9 cell arm's six-byte payload, not an item recipe
// or a building caster. Coordinates are narrowed by the builder (UNIT-M10CELL-054).
type CellBinding struct {
	X, Y             uint8
	Spell, Power     uint8
	SourceX, SourceY uint8
	LastX, LastY     uint8
	// Whole is the record's WholePowerMark.
	Whole bool
}

// CellBindings selects the cell arm and preserves file order. The other type-9
// arms remain available through Enchantments. Missing tail words are refused;
// they must not become an invented source at (0,0).
func (m *Map) CellBindings() ([]CellBinding, error) {
	if m == nil {
		return nil, nil
	}
	if m.Present(TypeTileMarkers) && uint64(len(m.Enchantments)) != uint64(m.TileMarkers.Count) {
		return nil, fmt.Errorf("alm: type-9 records do not tile the cell-binding payload")
	}
	var out []CellBinding
	for i, r := range m.Enchantments {
		if r.X == 0 && r.Y == 0 || r.A >= 4 {
			continue
		}
		if len(r.Elements) < 2 {
			return nil, fmt.Errorf("alm: cell binding %d needs two tail records, has %d", i, len(r.Elements))
		}
		_, whole := r.CellPower()
		out = append(out, CellBinding{Whole: whole,
			X: uint8(r.X), Y: uint8(r.Y), Spell: uint8(r.SpellRaw), Power: uint8(r.SpellRaw >> 16),
			SourceX: uint8(r.Elements[0].Kind), SourceY: uint8(r.Elements[0].Low),
			LastX: uint8(r.Elements[1].Kind), LastY: uint8(r.Elements[1].Low),
		})
	}
	return out, nil
}

// SackBound is the set of type-9 record indexes a loot element links to: the
// sack binding the building and unit arms both exclude.
func (m *Map) SackBound() map[uint32]bool {
	bound := map[uint32]bool{}
	if loot, err := m.Loot(); err == nil {
		for _, r := range loot.Records {
			for _, e := range r.Elements {
				if e.TileMarkerIndex != 0 {
					bound[e.TileMarkerIndex-1] = true
				}
			}
		}
	}
	return bound
}

// UnitSpellRecords selects the records of mode mask 8 with no sack binding
// whose key is the unit id (ALM-T9CONTROL-175, ALM-T9ACTOR-176). It needs no
// nonzero cell. The result maps the record's low spell byte to the ascending
// indexes of Enchantments that give the unit that spell.
func (m *Map) UnitSpellRecords(id uint16) map[uint16][]int {
	out := map[uint16][]int{}
	if m == nil {
		return out
	}
	for i, key := range m.unitSpellKeys() {
		if key == uint32(id) {
			spell := uint16(m.Enchantments[i].SpellRaw & 0xff)
			out[spell] = append(out[spell], i)
		}
	}
	return out
}

// spellKeys are the type-9 records whose A holds bit with no sack binding, by
// their index in Enchantments, each with the key it names.
func (m *Map) spellKeys(bit uint16) iter.Seq2[int, uint32] {
	return func(yield func(int, uint32) bool) {
		if m == nil {
			return
		}
		bound := m.SackBound()
		for i, r := range m.Enchantments {
			if r.A&bit != 0 && !bound[uint32(i)] && !yield(i, uint32(r.B)|uint32(r.C)<<16) {
				return
			}
		}
	}
}

// unitSpellKeys are the unit spell records by their index in Enchantments, each
// with the key it names.
func (m *Map) unitSpellKeys() iter.Seq2[int, uint32] { return m.spellKeys(8) }

// UnitSpellKeys are the unit ids the unit spell records name, whether or not a
// unit holds them.
func (m *Map) UnitSpellKeys() map[uint32]bool {
	out := map[uint32]bool{}
	for _, key := range m.unitSpellKeys() {
		out[key] = true
	}
	return out
}

// BuildingSpellKeys are the building keys the mode-4 type-9 records name,
// bound by no sack and whether or not the record has a cell (R2-ENGINE-1006).
func (m *Map) BuildingSpellKeys() map[uint32]bool {
	out := map[uint32]bool{}
	for _, key := range m.spellKeys(4) {
		out[key] = true
	}
	return out
}

// BuildingCasterRecord is the mode-4 arm of a type-9 record: a caster bound to
// the building its Key names (R2-ENGINE-1006, R2-ENGINE-1009).
type BuildingCasterRecord struct {
	Key          uint32
	X, Y         uint8
	Spell, Power uint8
	Reach        uint8
	Whole        bool // the record's WholePowerMark
}

// BuildingCasters selects the records of mode mask 4 with a nonzero cell and no
// sack binding, in file order. A loot element's link to a record is the sack
// binding (R2-ASSET-230); whether the key names a building is the loader's
// test, which holds the buildings.
func (m *Map) BuildingCasters() []BuildingCasterRecord {
	if m == nil {
		return nil
	}
	bound := m.SackBound()
	var out []BuildingCasterRecord
	for i, r := range m.Enchantments {
		if r.A&4 == 0 || r.X == 0 && r.Y == 0 || bound[uint32(i)] {
			continue
		}
		// A record with A&8 is looked up as a unit first, and a key no unit
		// holds ends it (ALM-T9CONTROL-175, R2-ENGINE-1292).
		if r.A&8 != 0 && !slices.ContainsFunc(m.Units, func(u Unit) bool { return uint32(u.UnitID) == uint32(r.B)|uint32(r.C)<<16 }) {
			continue
		}
		_, whole := r.CellPower()
		out = append(out, BuildingCasterRecord{Whole: whole, Key: uint32(r.B) | uint32(r.C)<<16, X: uint8(r.X), Y: uint8(r.Y),
			Spell: uint8(r.SpellRaw), Power: uint8(r.SpellRaw >> 16), Reach: uint8(r.Tag)})
	}
	return out
}
