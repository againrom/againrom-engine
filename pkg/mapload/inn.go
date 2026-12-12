package mapload

import (
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

func InnPlacements(m *alm.Map, t *Table) sim.InnMap {
	var inns sim.InnMap
	if m == nil {
		return inns
	}
	words := m.InnItems()
	inns.ItemFromCode = func(code uint16) sim.ItemInstance { return ItemInstanceFromCode(code, t) }
	for i, o := range m.Objects {
		key := alm.ShopStockID(o.Field12)
		site := sim.InnSite{Structure: sim.StructureID(i), Key: key, Col: int32(o.X >> 8), Row: int32(o.Y >> 8), Word: words[key]}
		inns.Sites = append(inns.Sites, site)
	}
	for i, u := range m.Units {
		if u.DefID&4 != 0 {
			inns.Escorts = append(inns.Escorts, sim.EntityID(i))
		}
		if u.DefID&1 != 0 {
			inns.Targets = append(inns.Targets, sim.EntityID(i))
		}
	}
	return inns
}
