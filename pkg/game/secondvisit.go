package game

import (
	"math"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
)

// mapShopRecord is the type-11b stock record of structure on m (R2-ASSET-131,
// R2-ENGINE-512, R2-ENGINE-539, DIV-6191).
func mapShopRecord(m *alm.Map, structure sim.StructureID) (secondshop.Record, bool) {
	if m == nil || int(structure) < 0 || int(structure) >= len(m.Objects) {
		return secondshop.Record{}, false
	}
	stocks, ok := m.ShopStocks()
	if !ok {
		return secondshop.Record{}, false
	}
	id := alm.ShopStockID(m.Objects[structure].Field12)
	for _, s := range stocks {
		if s.ID == id {
			var r secondshop.Record
			for i, c := range s.Categories {
				r[i] = secondshop.Category{
					Min:   int32(min(c.MinPrice, math.MaxInt32)),
					Max:   int32(min(c.MaxPrice, math.MaxInt32)),
					Draws: int32(min(c.Draws, maxSecondShopDraws)),
					Bound: int32(min(c.Quantity, maxSecondShopBound)),
					Mask:  c.Mask,
				}
			}
			return r, true
		}
	}
	return secondshop.Record{}, false
}

var bankVisits = visitRule{
	rooms:    map[sim.VisitClass]string{sim.VisitShop: "shop", sim.VisitInn: "inn"},
	campaign: false,
	stock: func(t *townScreen) *Shop {
		c := secondOf(t.sess)
		if c == nil {
			return nil
		}
		shop := cloneShopMutation(&c.shop)
		if mw := t.sess.live; mw != nil && mw.mission != nil && mw.mission.state != nil &&
			mw.mission.buildings.visits && mw.shop.class == sim.VisitShop {
			if rec, ok := mapShopRecord(mw.mission.state.Map, mw.shop.structure); ok {
				shop.setRecord(mw.shop.town, rec)
			}
		}
		return shop
	},
	seat: func(n *CampaignSession, stock *Shop, town int, pack []sim.ItemInstance) (*[]sim.ItemInstance, func()) {
		orig := n.Town.second
		c := *orig
		c.available = slices.Clone(orig.available)
		c.party = []mapload.PartyMember{secondHero()}
		c.party[0].CarriedItems = pack
		c.current, c.room = partyPlace{kind: placeTown, id: town}, secondTownSquare
		c.innBits, c.talking, c.mapOpen = nil, nil, nil
		c.shop = *stock
		n.Town.second = &c
		return c.heroBag(), func() { orig.bank, orig.available = c.bank, c.available }
	},
	view: func(table *mapload.Table, u sim.ItemInstance) (sim.ItemInstance, bool) {
		u.ObjectID = 0
		return secondPartyItems.keptForm(u, table)
	},
	world: func(table *mapload.Table, u sim.ItemInstance) sim.ItemInstance {
		return secondPartyItems.missionForm(u, table)
	},
	table: func(s *Shop, p ShopPlace) []sim.ItemInstance {
		units, _ := s.units(p.ShopItem)
		return units
	},
}
