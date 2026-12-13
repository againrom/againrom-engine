package mapload

import (
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// InnPlacements is the map's Inn data: each Inn with its type-11a word and
// flags, the type-6 units by their flag bits 4, 1 and 2, and the type-10
// group numbers by their flag bits 4 and 8 (R2-ENGINE-537).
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
	for i, o := range m.Objects {
		key := alm.ShopStockID(o.Field12)
		site := sim.InnSite{Structure: sim.StructureID(i), Key: key, Col: int32(o.X >> 8), Row: int32(o.Y >> 8), Word: words[key], Flags: flags[key]}
		inns.Sites = append(inns.Sites, site)
	}
	for i, u := range m.Units {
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
