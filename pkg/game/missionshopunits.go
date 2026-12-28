package game

import (
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The units a map's Shop page trades for. The unit the page's picker shows at
// a move or a buy is its customer while he stands near a Shop (SHOP-213); the
// goods of every unit lie in the world, and an item on the table stays in its
// unit's pack there until the deal takes it.

// roster is the units the picker steps over, in party order: the player's
// living ones with a pack. An Inn's page, and one a hire came in to, is his who
// came in.
func (v *missionShopVisit) roster() []sim.EntityID {
	mw := v.live
	at := mw.managedMember(v.hero)
	if v.building.Class != sim.VisitShop || at >= 0 && mw.mission.party[at].Hired() {
		return []sim.EntityID{v.hero}
	}
	var out []sim.EntityID
	for _, id := range mw.mission.ids {
		if k := mw.managedMember(id); k < 0 || mw.mission.party[k].Hired() || !v.alive(id) {
			continue
		}
		if _, packed := mw.world.CarriedStacks(id); packed {
			out = append(out, id)
		}
	}
	return out
}

// party is the page's party: the members as they stand in the world.
func (v *missionShopVisit) party() []mapload.PartyMember {
	party := make([]mapload.PartyMember, 0, len(v.members))
	for _, id := range v.members {
		party = append(party, v.live.mission.party[slices.Index(v.live.mission.ids, id)])
	}
	return mapload.CarryParty(party, v.live.pageWorld(), v.members)
}

// readPackPlaces gives the page's strip each unit's place in the mission's
// strip, and keepPackPlaces gives them back: a unit has one place for both
// (INV-026, R2-ENGINE-6080).
func (v *missionShopVisit) readPackPlaces() {
	v.screen.packPlaces = map[string]int{}
	v.eachPackPlace(func(id sim.EntityID, name string) {
		v.screen.packPlaces[name] = int(v.live.view.PackScrollBase(uint32(id)))
	})
}

func (v *missionShopVisit) keepPackPlaces() {
	v.eachPackPlace(func(id sim.EntityID, name string) {
		if place, ok := v.screen.packPlaces[name]; ok {
			v.live.view.SetPackScroll(uint32(id), place)
		}
	})
}

func (v *missionShopVisit) eachPackPlace(do func(id sim.EntityID, name string)) {
	if v.live.view == nil {
		return
	}
	for _, id := range v.members {
		if k := slices.Index(v.live.mission.ids, id); k >= 0 && v.live.mission.party[k].ID != "" {
			do(id, v.live.mission.party[k].ID)
		}
	}
}

// member is the unit at index i of the page's party.
func (v *missionShopVisit) member(i int) sim.EntityID {
	if i < 0 || i >= len(v.members) {
		return v.hero
	}
	return v.members[i]
}

// shown is the unit the page shows, the one selected in it.
func (v *missionShopVisit) shown() sim.EntityID { return v.member(v.screen.shopMemberIndex()) }

// trades reports whether the Shop takes id for its customer: he came in, or he
// stands near a Shop.
func (v *missionShopVisit) trades(id sim.EntityID) bool {
	return v.building.Class != sim.VisitShop || v.live.world.ShopCustomer(id)
}

// worldPack is a unit's pack in the world as the page can show it: each unit
// of goods with the index of its stack. kept marks what the page's pack holds
// too, gone what is on the table or was taken.
type worldPack struct {
	id         sim.EntityID
	units      []sim.ItemInstance
	stack      []int
	kept, gone []bool
}

// worldPacks reads the members' packs against the page's.
func (v *missionShopVisit) worldPacks(t *townScreen) []worldPack {
	out := make([]worldPack, 0, len(v.members))
	for _, id := range v.members {
		p := worldPack{id: id}
		stacks, _ := v.live.pageWorld().CarriedStacks(id)
		for e, s := range stacks {
			if u, ok := v.rule.viewOf(t.in.Table, s.Instance()); ok {
				for range s.Count {
					p.units, p.stack = append(p.units, u.Clone()), append(p.stack, e)
				}
			}
		}
		p.kept, p.gone = make([]bool, len(p.units)), make([]bool, len(p.units))
		if page := v.packs[id]; page != nil {
			for _, u := range *page {
				if k := p.lost(u); k >= 0 {
					p.kept[k] = true
				}
			}
		}
		out = append(out, p)
	}
	return out
}

// dealIndex is the index of the first free unit equal to u: u's own recorded
// object before a twin, then one of the same price before any other.
func dealIndex(units []sim.ItemInstance, u sim.ItemInstance, free func(k int) bool) int {
	best, rank := -1, 0
	for k, x := range units {
		if !free(k) || !sim.SameUnit(x, u, sim.UnitDeal) {
			continue
		}
		r := 1
		if x.HandMark() == u.HandMark() {
			r += 2
		}
		if x.Price == u.Price {
			r++
		}
		if r > rank {
			best, rank = k, r
		}
	}
	return best
}

// find is the first unit equal to u that is not gone and that ok admits,
// preferring one of the same price.
func (p *worldPack) find(u sim.ItemInstance, ok func(k int) bool) int {
	return dealIndex(p.units, u, func(k int) bool { return !p.gone[k] && ok(k) })
}

// lost is the first unit equal to u that the page's pack does not hold.
func (p *worldPack) lost(u sim.ItemInstance) int {
	return p.find(u, func(k int) bool { return !p.kept[k] })
}

// left is the pack without what is gone, in the world's order.
func (p *worldPack) left() []sim.ItemInstance {
	var out []sim.ItemInstance
	for k, u := range p.units {
		if !p.gone[k] {
			out = append(out, u)
		}
	}
	return out
}

// packTakes is what each of packs lost on the page and no place holds.
func packTakes(packs []worldPack) []sim.PackTake {
	var out []sim.PackTake
	for _, p := range packs {
		var sold []int
		for k, e := range p.stack {
			if !p.gone[k] && (p.kept == nil || !p.kept[k]) {
				sold = append(sold, e)
			}
		}
		if len(sold) != 0 {
			out = append(out, sim.PackTake{Hero: p.id, Sold: sold})
		}
	}
	return out
}

// otherPacks is the packs of the members other than shown, with what each
// offered marked gone, and the offered units none of them lost: shown's.
func (v *missionShopVisit) otherPacks(t *townScreen, shown sim.EntityID) (others []worldPack, offered []sim.ItemInstance) {
	others = slices.DeleteFunc(v.worldPacks(t), func(p worldPack) bool { return p.id == shown })
	deal := t.deal()
	for _, place := range deal.Table() {
		if !place.Mine {
			continue
		}
	units:
		for _, u := range stackUnits(place.ShopItem) {
			for i := range others {
				if k := others[i].lost(u); k >= 0 {
					others[i].gone[k] = true
					continue units
				}
			}
			offered = append(offered, u)
		}
	}
	return others, offered
}

// readPacks makes the page's packs the world's, in the world's order, less
// what is on the table. A place whose units no pack in the world holds any more
// leaves the table.
func (v *missionShopVisit) readPacks(t *townScreen) {
	packs := v.worldPacks(t)
	if shop := t.deal(); shop != nil {
		for i := len(shop.table) - 1; i >= 0; i-- {
			if place := shop.table[i]; place.Mine && !claimPlace(packs, stackUnits(place.ShopItem)) {
				shop.table = slices.Delete(shop.table, i, i+1)
			}
		}
	}
	for i := range packs {
		pack := packs[i].left()
		if held := v.packs[packs[i].id]; held != nil {
			*held = pack
		} else {
			v.packs[packs[i].id] = &pack
		}
	}
}

// packLayout is member i's pack as the page shows it, in the world's forms: the
// order of its elements and its insert index. What he offers on the table is
// not in it, so it keeps its place in the world until he takes it back.
func (v *missionShopVisit) packLayout(t *townScreen, i int) *sim.PackLayout {
	pack := v.packs[v.member(i)]
	if pack == nil || t.sess == nil || i < 0 || i >= len(t.sess.Carried) {
		return nil
	}
	var elements []sim.ItemInstance
	for _, units := range sim.PackElements(*pack, v.live.world.SpellGame()) {
		elements = append(elements, v.rule.worldOf(t.in.Table, units[0]))
	}
	return sim.NewPackLayout(elements, t.sess.Carried[i].PackAt())
}

// readPackIndexes makes each member's insert index, which the world counts over
// his whole pack, a place of the pack the page shows. It follows readPacks.
func (v *missionShopVisit) readPackIndexes(t *townScreen) {
	world := v.live.pageWorld()
	for i, id := range v.members {
		l := v.packLayout(t, i)
		stacks, ok := world.CarriedStacks(id)
		if l == nil || !ok {
			continue
		}
		if at := l.PageIndex(stacks, world.PackIndex(id)); at != l.Index {
			t.sess.Carried[i].StorePackAt(at)
		}
	}
}

// claimPlace marks units gone from packs, first where the page's pack lost
// them; when a unit is in no pack it marks none and reports false.
func claimPlace(packs []worldPack, units []sim.ItemInstance) bool {
	type mark struct{ pack, unit int }
	var marks []mark
	claim := func(u sim.ItemInstance, kept bool) bool {
		for i := range packs {
			p := &packs[i]
			if k := p.find(u, func(k int) bool { return p.kept[k] == kept }); k >= 0 {
				p.gone[k] = true
				marks = append(marks, mark{i, k})
				return true
			}
		}
		return false
	}
	for _, u := range units {
		if !claim(u, false) && !claim(u, true) {
			for _, m := range marks {
				packs[m.pack].gone[m.unit] = false
			}
			return false
		}
	}
	return true
}

// sameShopGoods reports whether two states of a Shop hold the same goods on
// the shelves and the table.
func sameShopGoods(a, b *Shop) bool {
	for i := range a.shelves {
		if !slices.EqualFunc(a.shelves[i], b.shelves[i], shopItemStateEqual) {
			return false
		}
	}
	return slices.EqualFunc(a.table, b.table, shopSamePlace)
}
