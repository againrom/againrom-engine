package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// shopEffectRepeat is the first game's effect-repeat rule: an effect of a
// kind the item holds replaces that entry's value in place.
const shopEffectRepeat = shopstock.RepeatReplace

// shopStockCandidate is one candidate of a first-game shelf: a definition
// row the draw makes an item of, or a books-shelf item taken as it is.
type shopStockCandidate struct {
	row  data.ShopCandidate
	item ShopItem
}

func shopRowCandidates(pool []data.ShopCandidate) []shopStockCandidate {
	out := make([]shopStockCandidate, len(pool))
	for i, c := range pool {
		out[i].row = c
	}
	return out
}

func shopItemCandidates(items []ShopItem) []shopStockCandidate {
	out := make([]shopStockCandidate, len(items))
	for i, it := range items {
		out[i].item = it
	}
	return out
}

// shopFixedBound bounds every attempt of a roll at n.
func shopFixedBound(n int) shopstock.Bound {
	return shopstock.Bound{Attempts: func(int) int { return n }}
}

// stockProfile is the first game's profile of the shared stock generator for
// this shop (SHOP-GEN-005, SHOP-POOL-006, SHOP-MAGIC-007). The location is the
// shop's ceiling. Weapons and armour draw 100 plain units each from their
// filtered pools. Each pick draws a discarded count. The shelf then draws by
// joined shape (plainArmsCounts). Magic Items draws 20 enchanted units
// from both unfiltered pools; the 201st failed try ends it, and a made piece
// is no failure (SHOP-546). The books shelf draws 1..8 picks from the books
// and scrolls, then takes the guaranteed books (DIV-1025) and the potions.
// Each shelf is stacked and sorted. The mods' stocked items join the armour
// shelf without a draw
// (DIV-1862). The stock multiplier (DIV-3960) and scroll quantities
// (DIV-4870) draw on their own generators. A nil draw source omits books.
func (s *Shop) stockProfile(t *mapload.Table, r shopDrawSource) shopstock.Profile[shopStockCandidate, ShopItem] {
	record := *s.records[s.location]
	ceiling := record[ShelfArmour].Max
	allArmour := shopArmourPool(t, ceiling)
	allWeapons := shopWeaponPool(t, ceiling)
	armour := shopPlainShelfPool(allArmour)
	weapons := shopPlainShelfPool(allWeapons)
	magic := append(append([]data.ShopCandidate{}, allArmour...), allWeapons...)
	stack := shopstock.Filling(shopShelfStack(t), shopItemStack)
	order := func(items []ShopItem) []ShopItem {
		if len(items) < 2 {
			return items
		}
		return shopstock.Insert(make([]ShopItem, 0, len(items)), stack, items...)
	}
	finish := func(items []ShopItem, _ shopstock.Source) []ShopItem { return order(items) }
	shelf := func(pool []data.ShopCandidate, n int, bound, again shopstock.Bound, mk func(shopStockCandidate, shopstock.Source) (ShopItem, bool)) shopstock.Category[shopStockCandidate, ShopItem] {
		cands := shopRowCandidates(pool)
		return shopstock.Category[shopStockCandidate, ShopItem]{
			Candidates: func(shopstock.Source) []shopStockCandidate { return cands },
			Count:      func(shopstock.Source) int { return n },
			Bound:      bound,
			Again:      again,
			Make:       mk,
			Finish:     finish,
		}
	}
	plain := func(c shopStockCandidate, src shopstock.Source) (ShopItem, bool) {
		// The joined shelf replaces this first count (SHOP-525).
		src.Intn(3)
		return shopItemFromInstance(sim.ItemInstance{Code: c.row.Code.Word(), Own: c.row.Code.Own(), Kind: c.row.ItemKind, Price: c.row.Price}, 1), true
	}
	p := shopstock.Profile[shopStockCandidate, ShopItem]{Repeat: shopEffectRepeat, DrawOrder: []int{int(ShelfWeapons), int(ShelfArmour)}}
	enchanted := func(c shopStockCandidate, src shopstock.Source) (ShopItem, bool) {
		return shopEnchant(c.row, ceiling, t, src, p.Repeat)
	}
	plainDraws, magicDraws := int(record[ShelfArmour].Draws), int(record[ShelfMagic].Draws)
	weaponDraws := int(record[ShelfWeapons].Draws)
	magicBound := shopstock.Bound{Failures: func(n int) int { return 10 * n }}
	p.Categories = []shopstock.Category[shopStockCandidate, ShopItem]{
		ShelfArmour:  shelf(armour, plainDraws, shopFixedBound(plainDraws), shopFixedBound(plainDraws), plain),
		ShelfWeapons: shelf(weapons, weaponDraws, shopFixedBound(weaponDraws), shopFixedBound(weaponDraws), plain),
		ShelfMagic:   shelf(magic, magicDraws, magicBound, shopFixedBound(100*(10*magicDraws+1)), enchanted),
	}
	if r != nil {
		var books []ShopItem
		quantities := s.ownRolls()
		p.Categories = append(p.Categories, shopstock.Category[shopStockCandidate, ShopItem]{
			Candidates: func(src shopstock.Source) []shopStockCandidate {
				books = shopBookPool(t, ceiling)
				return shopItemCandidates(append(books, shopScrollPool(t, ceiling, src)...))
			},
			Count: func(src shopstock.Source) int {
				n, _ := shopDrawInclusive(src, 1, 8)
				return n
			},
			Make: func(c shopStockCandidate, _ shopstock.Source) (ShopItem, bool) {
				it := c.item.Clone()
				if k, ok := shopItemStack(it); ok {
					it.Count = k.Draw(quantities, 0)
				}
				return it, true
			},
			Finish: func(items []ShopItem, src shopstock.Source) []ShopItem {
				items = shopGuaranteedBooks(items, books, mapload.SpellGameOf(t))
				return order(append(items, shopPotionStock(t, src)...))
			},
		})
	}
	counts := s.ownRolls()
	for _, k := range plainArmsShelves {
		p.Categories[k].Finish = func(items []ShopItem, src shopstock.Source) []ShopItem {
			return plainArmsCounts(order(items), 1, src)
		}
	}
	p.Place = func(stock [][]ShopItem) {
		policy := firstModStock(s.drawSeed, s.restocks, len(armour))
		var extra []ShopItem
		for _, m := range modStock(t, policy) {
			extra = append(extra, m.shelfItem())
		}
		if len(extra) != 0 {
			shelf := stock[policy.shelf]
			stock[policy.shelf] = order(append(shelf[:len(shelf):len(shelf)], extra...))
		}
	}
	p.Multiplier = shopstock.Multiplier[ShopItem]{
		Factor: int(s.stockMultiplier),
		Source: s.ownRolls,
		Join: func(category int, list, more []ShopItem) []ShopItem {
			if slices.Contains(plainArmsShelves[:], ShopShelf(category)) {
				more = plainArmsCounts(order(more), s.stockMultiplier-1, counts)
			}
			return order(append(list[:len(list):len(list)], more...))
		},
	}
	return p
}

// plainArmsShelves are the shelves whose goods carry no effect.
var plainArmsShelves = [...]ShopShelf{ShelfArmour, ShelfWeapons}

// plainArmsStacks are the stack-table rows of plain arms, by the shape the code
// holds; a later shape has one piece.
var plainArmsStacks = [...]shopstock.StackKind{shopstock.ArmsShape0, shopstock.ArmsShape1, shopstock.ArmsShape2}

// plainArmsCounts writes over each entry's count, the picks of its kind, a new
// one by its shape (SHOP-468): one draw a roll, for as many of the rolls as
// picked the kind at most.
func plainArmsCounts(items []ShopItem, rolls int32, src shopstock.Source) []ShopItem {
	for i := range items {
		picked := min(items[i].Count, rolls)
		items[i].Count = 0
		for range picked {
			n := int32(1)
			if shape := items[i].Code.C(); shape < len(plainArmsStacks) {
				n = plainArmsStacks[shape].Draw(src, 0)
			}
			items[i].Count += n
		}
	}
	return items
}

// ownRolls is a fresh generator at the shop's seed apart from the shop
// stream: what it gives moves no number of the stream.
func (s *Shop) ownRolls() shopstock.Source { return random.NewGo(shopExtraRollSeed(s.drawSeed)) }

// shopShelfStack is the first game's stack-key rule (DIV-322, DIV-4164):
// shopItemEqual, effect list included, over shopStackKey; an equal entry
// takes any units; an opened entry is a clone, sorted by t (nil: unsorted).
func shopShelfStack(t *mapload.Table) shopstock.Stack[ShopItem, shopStackKey] {
	return shopstock.Stack[ShopItem, shopStackKey]{
		Key: func(i ShopItem) shopStackKey {
			return shopStackKey{cityID: i.CityID, objectID: i.ObjectID, code: i.Code, price: i.Price}
		},
		Same: shopItemEqual,
		Add: func(entry, i ShopItem) ShopItem {
			entry.Count += i.Count
			return entry
		},
		Copy:  ShopItem.Clone,
		Order: func(items []ShopItem) { shopSortShelf(items, t) },
	}
}

// shopReturnStack files an item returned to a shelf: it joins the first cell
// of the same item, price aside (SHOP-162, DIV-322), written in that cell's
// stored form, else opens one where order puts it.
func shopReturnStack(order, table *mapload.Table) shopstock.Stack[ShopItem, struct{}] {
	stack := shopShelfStack(order)
	return shopstock.Stack[ShopItem, struct{}]{
		Key: func(ShopItem) struct{} { return struct{}{} },
		Same: func(item, incoming ShopItem) bool {
			return (incoming.CityID == 0 || item.CityID != incoming.CityID) && cityShelfJoins(item.Instance(), incoming.Instance(), table)
		},
		Add:   stack.Add,
		Copy:  stack.Copy,
		Order: stack.Order,
	}
}

// shopGuaranteedBooks is items with one book of each eligible spell the
// random picks missed, taking no draw (DIV-1025). The original puts one of
// each in before its picks, so only the count differs (SHOP-468).
func shopGuaranteedBooks(items, books []ShopItem, game rules.SpellGame) []ShopItem {
	for _, book := range books {
		spell, _ := book.Instance().BookSpell(game)
		found := false
		for _, item := range items {
			if got, ok := item.Instance().BookSpell(game); ok && got == spell {
				found = true
				break
			}
		}
		if !found {
			items = append(items, book.Clone())
		}
	}
	return items
}
