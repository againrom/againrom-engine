package game

import (
	"againrom/pkg/intmath"
	"againrom/pkg/sim"
)

// The one deal core both games' shops trade through: four shelves of stock
// and the table the shop's items and the customer's items are put on. What
// differs between two shops is data, a shopRules value: the table's places,
// the buy guard, where an unpriced sale and an emptied shelf entry go, and
// how an item is counted, priced, shelved and merged.

// shopShelfCount is the shelves a shop holds in both games: the first
// game's four shelves, the second game's four categories (R2-ENGINE-374).
const shopShelfCount = 4

type shopSource[S ~int] struct {
	shelf S
	at    int
	count int64
}

type shopPlace[T any, S ~int] struct {
	ShopItem T
	Mine     bool
	From     S
	fromAt   int
	sources  []shopSource[S] // only for a mix of shelf cells, first source included
}

func (p shopPlace[T, S]) sameSource(other shopPlace[T, S], joinShelves bool) bool {
	return p.Mine == other.Mine && (p.Mine || joinShelves || p.From == other.From && p.fromAt == other.fromAt)
}

// joinStock records the incoming lot before replacing the total.
func (p *shopPlace[T, S]) joinStock(r shopRules[T, S], other shopPlace[T, S]) {
	if p.Mine || !r.joinShelves {
		return
	}
	if len(p.sources) == 0 {
		if p.From == other.From && p.fromAt == other.fromAt {
			return
		}
		p.sources = []shopSource[S]{{p.From, p.fromAt, r.count(p.ShopItem)}}
	}
	for i, src := range p.sources {
		if src.shelf == other.From && src.at == other.fromAt {
			p.sources[i].count += r.count(other.ShopItem)
			return
		}
	}
	p.sources = append(p.sources, shopSource[S]{other.From, other.fromAt, r.count(other.ShopItem)})
}

func (p *shopPlace[T, S]) setSources(sources []shopSource[S]) {
	p.From, p.fromAt = sources[0].shelf, sources[0].at
	p.sources = nil
	if len(sources) > 1 {
		p.sources = sources
	}
}

// splitSources gives the moved units the first n reservations.
func (p *shopPlace[T, S]) splitSources(moved *shopPlace[T, S], n int64) {
	if len(p.sources) == 0 {
		return
	}
	var taken []shopSource[S]
	for n > 0 {
		src := p.sources[0]
		src.count = min(src.count, n)
		taken = append(taken, src)
		n -= src.count
		p.sources[0].count -= src.count
		if p.sources[0].count == 0 {
			p.sources = p.sources[1:]
		}
	}
	moved.setSources(taken)
	p.setSources(p.sources)
}

// lots expands a visible place for shelf returns and World reservations.
func (p shopPlace[T, S]) lots(r shopRules[T, S]) []shopPlace[T, S] {
	if len(p.sources) == 0 {
		return []shopPlace[T, S]{p}
	}
	lots := make([]shopPlace[T, S], len(p.sources))
	for i, src := range p.sources {
		lots[i] = shopPlace[T, S]{From: src.shelf, fromAt: src.at, ShopItem: r.withCount(p.ShopItem, src.count)}
	}
	return lots
}

// shopDeal is a shop's stock and open deal.
type shopDeal[T any, S ~int] struct {
	shelves [shopShelfCount][]T
	table   []shopPlace[T, S]
}

// shopRules are one shop's buying and selling values.
type shopRules[T any, S ~int] struct {
	// places bounds the table; zero leaves it unbounded.
	places      int
	joinShelves bool
	// fallback is the shelf an item goes to when its own is out of range.
	fallback S

	count     func(T) int64
	price     func(T) int64
	withCount func(T, int64) T
	clone     func(T) T
	order     func([]T) []int
	// split divides a place's item into n units moved and the rest.
	split func(T, int64) (moved, rest T)
	// home is the shelf a shop-owned place returns to when the deal is
	// undone; shelve is the shelf a sold item goes to.
	home   func(shopPlace[T, S]) S
	shelve func(T) S
	// put files an item on a shelf: its merge and its order.
	put func([]T, T) []T
	// join lets a lot put on the table join an equal place of the same
	// side instead of opening a new one.
	join func(a, b T) bool
	// unsold names an item the sale leaves on the table; one of price 0
	// stays under any rules.
	unsold func(T) bool
	// unshelved names an item the sale takes and puts on no shelf, so the
	// shop never sells it.
	unshelved func(T) bool
}

// sells is the one check of a merchant's item: n units in stock and a purse
// that covers their price. A price below 0 pays the customer.
func (r shopRules[T, S]) sells(item T, n, purse int64) bool {
	cost := n * r.price(item)
	return n > 0 && n <= r.count(item) && (cost <= 0 || cost <= purse)
}

// sold reports a customer's place the sale takes.
func (r shopRules[T, S]) sold(p shopPlace[T, S]) bool {
	return p.Mine && r.price(p.ShopItem) != 0 && (r.unsold == nil || !r.unsold(p.ShopItem))
}

func (d *shopDeal[T, S]) full(r shopRules[T, S]) bool {
	return r.places > 0 && len(d.table) >= r.places
}

func (d *shopDeal[T, S]) shelf(r shopRules[T, S], shelf S) []T {
	items := d.shelves[shelf]
	shown := d.shownIndex(r, shelf)
	out := make([]T, len(shown))
	for i, j := range shown {
		out[i] = r.clone(items[j])
	}
	return out
}

// shownIndex lists the entries of shelf in shown order as indexes into the
// stored entries. An entry with no units keeps its place as
// an empty cell (SHOP-463, R2-ENGINE-5740).
func (d *shopDeal[T, S]) shownIndex(r shopRules[T, S], shelf S) []int {
	items := d.shelves[shelf]
	var order []int
	if r.order != nil {
		order = r.order(items)
	}
	out := make([]int, 0, len(items))
	for i := range items {
		j := i
		if order != nil {
			j = order[i]
		}
		out = append(out, j)
	}
	return out
}

// removeFromShelf takes n units of entry i off shelf. The returned item
// holds what moved: n, or the whole entry, which then stays with no units as
// an empty cell that gives nothing.
func (d *shopDeal[T, S]) removeFromShelf(r shopRules[T, S], shelf S, i int, n int64) (T, bool) {
	var zero T
	if n <= 0 || shelf < 0 || int(shelf) >= shopShelfCount || i < 0 || i >= len(d.shelves[shelf]) {
		return zero, false
	}
	items := d.shelves[shelf]
	shown := d.shownIndex(r, shelf)
	if i >= len(shown) {
		return zero, false
	}
	i = shown[i]
	item := r.clone(items[i])
	have := r.count(item)
	if sim.EmptyShopPlace(have) {
		return zero, false
	}
	if n >= have {
		items = append([]T(nil), items...)
		items[i] = r.withCount(items[i], 0)
		d.shelves[shelf] = items
		return item, true
	}
	items = append([]T(nil), items...)
	items[i] = r.withCount(items[i], have-n)
	d.shelves[shelf] = items
	return r.withCount(item, n), true
}

func (d *shopDeal[T, S]) addPlace(r shopRules[T, S], p shopPlace[T, S]) {
	for i := range d.table {
		if d.table[i].sameSource(p, r.joinShelves) && r.join(d.table[i].ShopItem, p.ShopItem) {
			d.table[i].joinStock(r, p)
			d.growPlace(r, i, r.count(p.ShopItem))
			return
		}
	}
	d.table = append(d.table, p)
}

// growPlace adds n units to place i.
func (d *shopDeal[T, S]) growPlace(r shopRules[T, S], i int, n int64) bool {
	if i < 0 || i >= len(d.table) || n <= 0 {
		return false
	}
	d.table[i].ShopItem = r.withCount(d.table[i].ShopItem, r.count(d.table[i].ShopItem)+n)
	return true
}

// takeOffTable moves up to n units off place i; the returned place holds
// what moved.
func (d *shopDeal[T, S]) takeOffTable(r shopRules[T, S], i int, n int64) (shopPlace[T, S], bool) {
	if i < 0 || i >= len(d.table) || n <= 0 {
		return shopPlace[T, S]{}, false
	}
	place := d.table[i]
	if n >= r.count(place.ShopItem) {
		place.ShopItem = r.clone(place.ShopItem)
		d.table = append(d.table[:i:i], d.table[i+1:]...)
		return place, true
	}
	d.table[i].splitSources(&place, n)
	moved, rest := r.split(place.ShopItem, n)
	place.ShopItem, d.table[i].ShopItem = r.clone(moved), rest
	return place, true
}

// returnToShelf files item on shelf by the shop's put.
func (d *shopDeal[T, S]) returnToShelf(r shopRules[T, S], shelf S, item T) {
	if shelf < 0 || int(shelf) >= shopShelfCount {
		shelf = r.fallback
	}
	d.shelves[shelf] = r.put(d.shelves[shelf], item)
}

// clearTable undoes the deal: the shop's places return to their home
// shelves and the customer's come back to the caller. No coin moves.
func (d *shopDeal[T, S]) clearTable(r shopRules[T, S]) []T {
	var mine []T
	for _, place := range d.table {
		if place.Mine {
			mine = append(mine, r.clone(place.ShopItem))
			continue
		}
		for _, lot := range place.lots(r) {
			d.returnToShelf(r, r.home(lot), lot.ShopItem)
		}
	}
	d.table = nil
	return mine
}

// buyTotal is the shop's places' cost, sum of quantity x unit price.
func (d *shopDeal[T, S]) buyTotal(r shopRules[T, S]) int64 {
	var total int64
	for _, place := range d.table {
		if !place.Mine {
			total += r.count(place.ShopItem) * r.price(place.ShopItem)
		}
	}
	return total
}

// sellTotal is the sale's places as the cells show them: sum of
// quantity x (P+1)/2.
func (d *shopDeal[T, S]) sellTotal(r shopRules[T, S]) int64 {
	var total int64
	for _, place := range d.table {
		if r.sold(place) {
			total += shopHalfUp(r.price(place.ShopItem)) * r.count(place.ShopItem)
		}
	}
	return total
}

// saleSum is sum, a sale's payout, with the next place credited. It stops at
// the 32-bit ends, where the original turns it negative (DIV-7386). There is
// no other compare, so it goes below 0 (SHOP-263, R2-ENGINE-4298).
func saleSum(sum, credit int64) int64 { return int64(intmath.Clamp32(sum + credit)) }

// shopSellCredit is one place's sale credit, trunc(q x P x 0.5 + 0.5) of the
// whole product.
func shopSellCredit[T any, S ~int](r shopRules[T, S], item T) int64 {
	return (r.count(item)*r.price(item) + 1) / 2
}

// sellPayout is what a sale credits: trunc(quantity x price / 2 + 1/2) a
// place, below 0 for a negative price.
func (d *shopDeal[T, S]) sellPayout(r shopRules[T, S]) int64 {
	var total int64
	for _, place := range d.table {
		if r.sold(place) {
			total = saleSum(total, shopSellCredit(r, place.ShopItem))
		}
	}
	return total
}

// shopHalfUp is the sell rule (SHOP-SELL-010): (n+1)/2 with truncating
// division, which is ceil(n/2) for a non-negative n and clamps nothing.
func shopHalfUp[N int32 | int64](n N) N { return (n + 1) / 2 }

// buy settles the shop's places in table order against purse. It is sent only
// when its total is non-zero and the purse covers each place in turn.
// A later negative price can hide a shortfall at an earlier place.
func (d *shopDeal[T, S]) buy(r shopRules[T, S], purse int64) (bought []T, spend int64, ok bool) {
	total := d.buyTotal(r)
	if total == 0 || purse < total {
		return nil, 0, false
	}
	left := purse
	kept := make([]shopPlace[T, S], 0, len(d.table))
	for _, place := range d.table {
		if place.Mine {
			kept = append(kept, place)
			continue
		}
		n := r.count(place.ShopItem)
		if !r.sells(place.ShopItem, n, left) {
			return nil, 0, false
		}
		left -= n * r.price(place.ShopItem)
		bought = append(bought, place.ShopItem)
	}
	d.table = kept
	return bought, purse - left, true
}

// sell settles the customer's places: each the sale takes credits its payout
// and goes to the shelf shelve names; one of price 0 stays (SHOP-161,
// R2-ENGINE-2339), as does an unsold one. A sale of total 0 alone
// refuses: no compare reads the purse (SHOP-263, R2-ENGINE-5507).
func (d *shopDeal[T, S]) sell(r shopRules[T, S]) (paid int64, ok bool) {
	if d.sellTotal(r) == 0 {
		return 0, false
	}
	kept := make([]shopPlace[T, S], 0, len(d.table))
	for _, place := range d.table {
		if !r.sold(place) {
			kept = append(kept, place)
			continue
		}
		paid = saleSum(paid, shopSellCredit(r, place.ShopItem))
		if r.unshelved == nil || !r.unshelved(place.ShopItem) {
			d.returnToShelf(r, r.shelve(place.ShopItem), place.ShopItem)
		}
	}
	d.table = kept
	return paid, true
}

// dropEmptied removes the shelf entries left with no units, the customer's
// leaving.
func (d *shopDeal[T, S]) dropEmptied(r shopRules[T, S]) {
	for c := range d.shelves {
		var kept []T
		for _, it := range d.shelves[c] {
			if !sim.EmptyShopPlace(r.count(it)) {
				kept = append(kept, it)
			}
		}
		d.shelves[c] = kept
	}
}

// settle is the one SAVE policy for an open deal: a SAV is written with
// the deal settled and the live deal stays open. It runs on the capture's
// own copy of the deal and walks the table from its last place: a shop
// place goes back on the shelf it came off, a customer place to its owner
// through back, which may take the place off the table itself.
func (d *shopDeal[T, S]) settle(r shopRules[T, S], back func(index int, item T) error) error {
	for len(d.table) != 0 {
		index := len(d.table) - 1
		place := d.table[index]
		if !place.Mine {
			d.table = d.table[:index]
			for _, lot := range place.lots(r) {
				shelf := lot.From
				if shelf < 0 || int(shelf) >= shopShelfCount {
					shelf = r.fallback
				}
				d.shelves[shelf] = append(d.shelves[shelf], r.clone(lot.ShopItem))
			}
			continue
		}
		if err := back(index, place.ShopItem); err != nil {
			return err
		}
		d.table = d.table[:min(index, len(d.table))]
	}
	return nil
}
