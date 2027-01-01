package game

import (
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// layerGoods takes the goods rows out of the offer records: they patch no
// catalog row, so every row of every mod stands in book.goods, in load order.
func layerGoods(book *townBook, records []mod.OfferRecord, rules offerRules, in modTownInstall) ([]mod.OfferRecord, error) {
	offers := make([]mod.OfferRecord, 0, len(records))
	book.goods = nil
	for _, r := range records {
		if !r.Goods() {
			offers = append(offers, r)
			continue
		}
		row := r.Row
		if !slices.ContainsFunc(book.catalog.Towns, func(e town.Entry) bool { return row.Town == 0 || e.ID == row.Town }) {
			return nil, r.Errorf("a [[shop]] row: town %d is not a town of the catalog", row.Town)
		}
		// The row hands out nothing and speaks to nobody; its chapter and its
		// conditions are judged as an offer's are.
		judge := rules
		judge.npc, judge.talk = nil, nil
		if row.Chapter() == 0 {
			judge.stage = func(n int) bool { return n == 0 || rules.stage == nil || rules.stage(n) }
		}
		if err := judge.check(row, town.ShopTable); err != nil {
			return nil, r.Errorf("%v", err)
		}
		for _, name := range row.Things {
			if in.Item != nil && !in.Item(name) {
				return nil, r.Errorf("a [[shop]] row: things names %q, which is no item", name)
			}
		}
		row.When = slices.Clone(row.When)
		for i := range row.When {
			row.When[i].Member, _ = conditionMember(row.When[i].Companion, rules.member)
		}
		book.goods = append(book.goods, row)
		if book.closes(row.Town) && in.Warn != nil && !in.customStages() &&
			!slices.ContainsFunc(innVisits(book, in.Before), func(v innState) bool { return v.town == row.Town && v.standsHere(row) }) {
			in.Warn(mod.Refuse("editor.mod.warn.goodsclosed", r.Errorf("a [[shop]] row: its goods are never on sale, town %d is closed by then", row.Town), row.Town))
		}
	}
	return offers, nil
}

// modGoods are the items the mods keep on sale in the party's town now, one
// unit of each.
func (t *townScreen) modGoods() []ShopItem {
	book := t.townBook()
	if t.visit != nil || t.sess == nil || t.sess.Town == nil || book == nil || len(book.goods) == 0 {
		return nil
	}
	at := t.campaignTown().stageState()
	var out []ShopItem
	for _, row := range book.goods {
		if !at.admits(row) {
			continue
		}
		for _, name := range row.Things {
			item, ok := mapload.ItemByModName(name, t.in.Table)
			if unit := (sim.ItemInstance{Code: item.Code, Own: item.Own, Kind: item.Kind, Effects: item.Effects, Price: item.Price}); ok && !heldOnShelf(out, unit) {
				out = append(out, shopItemFromInstance(unit, 1))
			}
		}
	}
	return out
}

// shelfPlace is the place among items of one with unit's code and effects, -1
// for none. An emptied place holds none.
func shelfPlace(items []ShopItem, unit sim.ItemInstance) int {
	return slices.IndexFunc(items, func(i ShopItem) bool {
		return !sim.EmptyShopPlace(i.Count) && i.Code == mapload.CodeOf(unit) && slices.Equal(i.Effects, unit.Effects)
	})
}

func heldOnShelf(items []ShopItem, unit sim.ItemInstance) bool { return shelfPlace(items, unit) >= 0 }

// dropLapsedGoods takes off the shelves the unit shelveGoods put there of each
// item that is no longer among the goods, because its row's town or condition
// does not hold. An open deal keeps the stock.
func (s *Shop) dropLapsedGoods() {
	if s == nil || s.dealHolds() {
		return
	}
	var kept []ShopItem
	for _, item := range s.shelved {
		if heldOnShelf(s.goods, item.Instance()) {
			kept = append(kept, item)
			continue
		}
		for k, shelf := range s.shelves {
			at := shelfPlace(shelf, item.Instance())
			if at < 0 {
				continue
			}
			shelf = slices.Clone(shelf)
			if shelf[at].Count--; shelf[at].Count < 1 {
				shelf = slices.Delete(shelf, at, at+1)
			}
			s.shelves[k] = shelf
			break
		}
	}
	s.shelved = kept
}

// shelveGoods puts on the shelves each of the shop's goods they do not hold.
// An open deal keeps the stock, and a town with no shop record has no shelf.
func (s *Shop) shelveGoods() {
	if s == nil || s.dealHolds() || s.records[s.location] == nil {
		return
	}
	p := s.profile()
	for _, item := range s.goods {
		if slices.ContainsFunc(s.shelves[:], func(shelf []ShopItem) bool { return heldOnShelf(shelf, item.Instance()) }) {
			continue
		}
		k := p.shelve(s, item)
		s.shelves[k] = p.put(s, s.shelves[k], item)
		if !heldOnShelf(s.shelved, item.Instance()) {
			s.shelved = append(slices.Clip(s.shelved), item)
		}
	}
}
