package mapload

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// InnPlacements is the map's Inn data: each Inn with its type-11a word and
// flags, the type-6 units by their flag bits 4, 1 and 2 and each unit's
// level byte (its row's face), the type-10 group numbers by their flag bits
// 4 and 8 (R2-ENGINE-537), and the type-5 players whose word +4 has bit 2
// (player +0xa60, R2-ENGINE-1291).
func InnPlacements(m *alm.Map, t *Table) sim.InnMap {
	var inns sim.InnMap
	if m == nil {
		return inns
	}
	words := m.InnItems()
	flags := make(map[uint32]uint32)
	offers, _ := m.InnOffers()
	for _, o := range offers {
		flags[o.ID] = o.Flags
	}
	inns.ItemFromCode = func(code uint16) sim.ItemInstance { return ItemInstanceFromCode(code, t) }
	inns.Enchant = innEnchantData(t)
	for i, o := range m.Objects {
		key := alm.ShopStockID(o.Field12)
		site := sim.InnSite{Structure: sim.StructureID(i), Key: key, Col: int32(o.X >> 8), Row: int32(o.Y >> 8), Word: words[key], Flags: flags[key]}
		inns.Sites = append(inns.Sites, site)
	}
	if t != nil {
		inns.Levels = make([]uint8, len(m.Units))
		inns.UnitValue = func(class int32, level uint8) (int32, bool) { return unitKeyValue(t, class, level) }
		inns.AllyRows = func() []sim.InnAllyRow { return innAllyRows(t) }
		inns.AllyCreature = func(class, face int32) (sim.SpellCreature, bool) { return innAllyCreature(t, class, face) }
	}
	for i, g := range m.Groups {
		if g.Participant&2 != 0 {
			inns.Flagged = append(inns.Flagged, uint32(i+1))
		}
	}
	for i, u := range m.Units {
		if inns.Levels != nil && t.units() != nil {
			if r := Resolve(u, t); r.Arm == ArmUnits && r.Found() {
				if d, err := data.NewUnitDef(t.units().EntryName(r.Index), t.units().EntryParams(r.Index)); err == nil {
					inns.Levels[i] = t.unitKeys().placedCreatureFace(u, d)
				}
			}
		}
		if u.DefID&4 != 0 {
			inns.Escorts = append(inns.Escorts, sim.EntityID(i))
		}
		if u.DefID&1 != 0 {
			inns.Targets = append(inns.Targets, sim.EntityID(i))
		}
		if u.DefID&2 != 0 {
			inns.Intercepts = append(inns.Intercepts, sim.EntityID(i))
		}
	}
	entries, _ := m.OutpostEntries()
	for _, e := range entries {
		if e.Flags&4 != 0 && !slices.Contains(inns.GroupTargets, e.Group) {
			inns.GroupTargets = append(inns.GroupTargets, e.Group)
		}
		if e.Flags&8 != 0 && !slices.Contains(inns.Raiders, e.Group) {
			inns.Raiders = append(inns.Raiders, e.Group)
		}
	}
	return inns
}

// unitKeyValue is the experience value of the Units row a hunt key names:
// the last row, row 0 never, whose type and face equal the key's class and
// level (R2-ENGINE-3900).
func unitKeyValue(t *Table, class int32, level uint8) (int32, bool) {
	units := t.units()
	if units == nil {
		return 0, false
	}
	for i := units.Len() - 1; i >= 1; i-- {
		d, err := data.NewUnitDef(units.EntryName(i), units.EntryParams(i))
		if err == nil && d.TypeID == class && d.Face == int32(level) {
			return d.XPValue, true
		}
	}
	return 0, false
}

// innAllyRows are the Units rows from row 1 with the columns the ally chooser
// reads (R2-ENGINE-4230); nil without a Units table.
func innAllyRows(t *Table) []sim.InnAllyRow {
	units := t.units()
	if units == nil {
		return nil
	}
	rows := make([]sim.InnAllyRow, 0, units.Len())
	for i := 1; i < units.Len(); i++ {
		row := sim.InnAllyRow{Name: units.EntryName(i)}
		if d, err := data.NewUnitDef(row.Name, units.EntryParams(i)); err == nil {
			row.TypeID, row.Face, row.ExperienceVal = d.TypeID, d.Face, d.XPValue
		} else {
			row.Name = ""
		}
		rows = append(rows, row)
	}
	return rows
}

// innAllyCreature is the actor of the last Units row whose class word and
// face are class and face, the row the ally entry's word builds
// (R2-ENGINE-2369).
func innAllyCreature(t *Table, class, face int32) (sim.SpellCreature, bool) {
	units := t.units()
	if units == nil {
		return sim.SpellCreature{}, false
	}
	for i := units.Len() - 1; i >= 1; i-- {
		d, err := data.NewUnitDef(units.EntryName(i), units.EntryParams(i))
		if err != nil || d.TypeID != class || d.Face != face {
			continue
		}
		name := units.EntryName(i)
		e, pack, worn, err := CheatActor(name, false, t, DifficultyNormal)
		if err != nil {
			return sim.SpellCreature{}, false
		}
		return sim.SpellCreature{Name: name, Actor: e, Pack: pack, Worn: worn}, true
	}
	return sim.SpellCreature{}, false
}

// innEnchantData is the tables the Inn's enchant reward reads: a worn
// piece's capacity from its shape and material, and an effect tag's row of
// the Magic table, weight first and maximum third.
func innEnchantData(t *Table) sim.InnEnchantData {
	if t == nil {
		return sim.InnEnchantData{}
	}
	return sim.InnEnchantData{
		Capacity: func(code uint16) int32 {
			c := data.ItemCode(code)
			if !c.Family().Equipment() || t.Shapes == nil || t.Materials == nil {
				return 0
			}
			return data.ItemMagCap(t.Shapes, t.Materials, c.C(), c.A())
		},
		Row: func(tag uint8) (int32, int32, bool) {
			if t.Magic == nil || tag == 0 {
				return 0, 0, false
			}
			row, ok := shopstock.EffectRowOf(t.Magic, shopstock.InnTagRules, tag)
			if !ok {
				return 0, 0, false
			}
			return row.Cost, row.Maximum, true
		},
	}
}
