package sim

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
)

// ShopShelves is how many shelves a Shop has.
const ShopShelves = 4

const (
	maxShopCells = 65535
	maxShopUnits = 65535
)

// EmptyShopPlace reports whether a shelf entry of count units is a sold-out
// empty place (R2-ENGINE-6886, R2-ENGINE-6941).
func EmptyShopPlace[N ~int | ~int32 | ~int64 | ~uint32](count N) bool { return count <= 0 }

// validLists reports lists by ascending owner whose places are ascending places
// of their shelves.
func (s *ShopStock) validLists(keepEmpty bool) bool {
	if !keepEmpty && len(s.Lists) != 0 || len(s.Lists) > maxROM2Groups {
		return false
	}
	for i, l := range s.Lists {
		if i > 0 && l.Owner <= s.Lists[i-1].Owner {
			return false
		}
		for k, left := range l.Left {
			for j, at := range left {
				if at < 0 || at >= len(s.Shelves[k]) || j > 0 && at <= left[j-1] {
					return false
				}
			}
		}
	}
	return true
}

// ShopStock is one placed Shop of a session map: its goods, which every
// player's customers share, the units inside in the order they came in, and
// how many timed refills wait until it is empty (Shop +8; SHOP-LIFE-014,
// R2-ENGINE-4238). Town is the visit's.
type ShopStock struct {
	Structure StructureID
	Town      int `json:",omitempty"`
	Shelves   [ShopShelves][]ItemStack
	Guests    []EntityID `json:",omitempty"`
	// Tables are the goods the players inside hold on their tables, by Owner.
	Tables []ShopTable `json:",omitempty"`
	// Lists are the places each player's shelf lists leave out: those empty when
	// he entered (R2-ENGINE-6381). Only a game that keeps empty places has any.
	Lists  []ShopList `json:",omitempty"`
	Refill uint32     `json:",omitempty"`
	keep   bool       // the World's keepsEmptyShopPlaces, set on a copy
}

// ShopList is what one player's lists leave out, as ascending places of the
// shelves. A request's place counts in his list.
type ShopList struct {
	Owner uint32
	Left  [ShopShelves][]int
}

// ShopTable is the Shop's goods one player's table holds. They are off the
// shelves for every customer until he gives them back or leaves
// (R2-ENGINE-6381, SHOP-377).
type ShopTable struct {
	Owner uint32
	Cells []ShopCell
}

// ShopCell is units of one item on a shelf; At is the place a new cell takes.
type ShopCell struct {
	Shelf, At int
	Units     ItemStack
}

// ShopChange is what one deal does to a Shop's goods, the player's table put
// back first: Take leaves the shelves, Give joins the cell of the same item and
// price or opens one, and Table is what his table then takes off them, or as
// much of it as is left.
type ShopChange struct {
	Structure  StructureID
	Take, Give []ShopCell
	Table      []ShopCell
}

func (w *World) shopIndex(id StructureID) (int, bool) {
	return slices.BinarySearchFunc(w.shops, id, func(s ShopStock, id StructureID) int { return cmp.Compare(s.Structure, id) })
}

// editShop runs edit on the stock of Shop id, made empty when it has none. A
// copy of the World keeps the old slices, so edit replaces what it changes.
func (w *World) editShop(id StructureID, edit func(*ShopStock)) {
	i, ok := w.shopIndex(id)
	w.shops = slices.Clone(w.shops)
	if !ok {
		w.shops = slices.Insert(w.shops, i, ShopStock{Structure: id})
	}
	edit(&w.shops[i])
}

// ShopStock is a copy of Shop id's stock, false for a Shop nobody entered.
func (w *World) ShopStock(id StructureID) (ShopStock, bool) {
	i, ok := w.shopIndex(id)
	if !ok {
		return ShopStock{}, false
	}
	out := w.shops[i]
	out.Guests, out.Tables, out.Lists = slices.Clone(out.Guests), slices.Clone(out.Tables), slices.Clone(out.Lists)
	out.keep = w.game.keepsEmptyShopPlaces
	for i := range out.Lists {
		for k, left := range out.Lists[i].Left {
			out.Lists[i].Left[k] = slices.Clone(left)
		}
	}
	for i := range out.Tables {
		cells := slices.Clone(out.Tables[i].Cells)
		for j := range cells {
			cells[j].Units = cells[j].Units.Clone()
		}
		out.Tables[i].Cells = cells
	}
	for k := range out.Shelves {
		out.Shelves[k] = cloneStacks(out.Shelves[k])
	}
	return out, true
}

// ShopStockFor is Shop id's stock as owner trades with it: the places of his
// lists, what his table holds back on them, and held lists that.
func (w *World) ShopStockFor(id StructureID, owner uint32) (out ShopStock, held []ShopCell, ok bool) {
	if out, ok = w.ShopStock(id); !ok {
		return out, nil, false
	}
	held = out.takeTable(owner)
	left := out.left(owner)
	for i, c := range held {
		n, _ := slices.BinarySearch(left[c.Shelf], c.At)
		held[i].At -= n
	}
	for k := range out.Shelves {
		for _, at := range slices.Backward(left[k]) {
			out.Shelves[k] = slices.Delete(out.Shelves[k], at, at+1)
		}
	}
	out.trim()
	return out, held, true
}

// left are the places owner's lists leave out.
func (s *ShopStock) left(owner uint32) [ShopShelves][]int {
	i := slices.IndexFunc(s.Lists, func(l ShopList) bool { return l.Owner == owner })
	if i < 0 {
		return [ShopShelves][]int{}
	}
	return s.Lists[i].Left
}

// place is t with At, a place of owner's list, counted on the shelf itself.
func (s *ShopStock) place(owner uint32, t ShopCell) ShopCell {
	if t.At >= 0 {
		for _, at := range s.left(owner)[t.Shelf] {
			if at <= t.At {
				t.At++
			}
		}
	}
	return t
}

// enter makes owner's lists from the shelves as they are now: the sold-out
// places are left out (R2-ENGINE-6381).
func (s *ShopStock) enter(owner uint32) {
	l, some := ShopList{Owner: owner}, false
	for k, cells := range s.Shelves {
		for i, c := range cells {
			if EmptyShopPlace(c.Count) {
				l.Left[k], some = append(l.Left[k], i), true
			}
		}
	}
	s.Lists = slices.DeleteFunc(slices.Clone(s.Lists), func(l ShopList) bool { return l.Owner == owner })
	if some {
		i, _ := slices.BinarySearchFunc(s.Lists, owner, func(l ShopList, o uint32) int { return cmp.Compare(l.Owner, o) })
		s.Lists = slices.Insert(s.Lists, i, l)
	}
}

// opened moves every kept place at or behind at on shelf k one further, for the
// place a new entry takes there. The stock owns all changed slices.
func (s *ShopStock) opened(k, at int) {
	for i := range s.Lists {
		left := s.Lists[i].Left[k]
		for j := range left {
			if left[j] >= at {
				left[j]++
			}
		}
	}
	for i := range s.Tables {
		cells := s.Tables[i].Cells
		for j := range cells {
			if cells[j].Shelf == k && cells[j].At >= at {
				cells[j].At++
			}
		}
	}
}

// takeTable puts owner's table back on the shelves, the last cell taken first,
// and answers what it held. s owns its shelves and tables.
func (s *ShopStock) takeTable(owner uint32) (held []ShopCell) {
	s.Tables = slices.DeleteFunc(s.Tables, func(t ShopTable) bool {
		if t.Owner == owner {
			held = t.Cells
		}
		return t.Owner == owner
	})
	for _, c := range slices.Backward(held) {
		s.give(c)
	}
	return held
}

// give puts g's units into the cell of the same item and price, or a new one.
func (s *ShopStock) give(g ShopCell) bool {
	cells := s.Shelves[g.Shelf]
	i := -1
	if s.keep && g.At >= 0 && g.At < len(cells) && SameUnit(cells[g.At], g.Units, UnitPriced) && cells[g.At].Count <= maxShopUnits-g.Units.Count {
		i = g.At
	} else {
		i = slices.IndexFunc(cells, func(c ItemStack) bool { return SameUnit(c, g.Units, UnitPriced) })
	}
	switch {
	case i >= 0 && cells[i].Count <= maxShopUnits-g.Units.Count:
		cells[i].Count += g.Units.Count
	case len(cells) >= maxShopCells:
		return false
	default:
		at := max(0, min(g.At, len(cells)))
		if s.keep {
			s.opened(g.Shelf, at)
		}
		s.Shelves[g.Shelf] = slices.Insert(cells, at, shopUnits(g.Units, g.Units.Count))
	}
	return true
}

// take takes t's units, or as many as are left, off its shelf. The answer
// counts them and names the place of the first cell that gave. With keepEmpty,
// a sold-out place stays at count 0 and a request with At >= 0 takes there
// alone (R2-ENGINE-6886, R2-ENGINE-6941).
func (s *ShopStock) take(t ShopCell, keepEmpty bool) ShopCell {
	cells, left := s.Shelves[t.Shelf], t.Units.Count
	at := -1
	takeAt := func(i int) {
		if left == 0 || EmptyShopPlace(cells[i].Count) || !SameUnit(cells[i], t.Units, UnitPriced) {
			return
		}
		n := min(left, cells[i].Count)
		cells[i].Count -= n
		left -= n
		if at < 0 {
			at = i
		}
	}
	if keepEmpty && t.At >= 0 {
		if t.At < len(cells) {
			takeAt(t.At)
		}
	} else {
		for i := range cells {
			takeAt(i)
		}
	}
	if !keepEmpty {
		s.Shelves[t.Shelf] = slices.DeleteFunc(cells, func(c ItemStack) bool { return EmptyShopPlace(c.Count) })
	}
	t.At = at
	t.Units = shopUnits(t.Units, t.Units.Count-left)
	return t
}

func (c ShopCell) valid() bool {
	return c.Shelf >= 0 && c.Shelf < ShopShelves && c.Units.validShopEntry(false)
}

// trim makes an empty list the nil the World's bytes hold.
func (s *ShopStock) trim() {
	for k := range s.Shelves {
		if len(s.Shelves[k]) == 0 {
			s.Shelves[k] = nil
		}
	}
	if len(s.Tables) == 0 {
		s.Tables = nil
	}
	if len(s.Lists) == 0 {
		s.Lists = nil
	}
}

// shopGuest reports whether a unit of owner is inside s.
func (w *World) shopGuest(s ShopStock, owner uint32) bool {
	return slices.ContainsFunc(s.Guests, func(id EntityID) bool {
		i := indexOfEntity(w.entities, id)
		return i >= 0 && uint32(w.entities[i].Owner) == owner
	})
}

// StockShop puts newly drawn goods on Shop id's shelves; no refill waits then.
func (w *World) StockShop(id StructureID, shelves [ShopShelves][]ItemStack) {
	keepEmpty := w.game.keepsEmptyShopPlaces
	w.editShop(id, func(s *ShopStock) {
		s.Refill, s.Lists = 0, nil
		for k := range shelves {
			s.Shelves[k] = nil
			for _, cell := range shelves[k] {
				if !EmptyShopPlace(cell.Count) || keepEmpty && cell.Code != 0 {
					s.Shelves[k] = append(s.Shelves[k], shopUnits(cell, cell.Count))
				}
			}
		}
	})
}

// AgeShops is the session Shop tick: one more refill waits at every stock.
func (w *World) AgeShops() {
	w.shops = slices.Clone(w.shops)
	for i := range w.shops {
		w.shops[i].Refill++
	}
}

// ShopsToRefill are the Shops whose waiting refill may run: nobody is inside.
func (w *World) ShopsToRefill() []StructureID {
	var out []StructureID
	for _, s := range w.shops {
		if s.Refill > 0 && len(s.Guests) == 0 {
			out = append(out, s.Structure)
		}
	}
	return out
}

// ShopCustomer reports whether a Shop trades with the unit id: he is inside
// one, or stands near one (SHOP-213).
func (w *World) ShopCustomer(id EntityID) bool {
	return w.inShop(id) || w.AtShop(id)
}

func (w *World) inShop(id EntityID) bool {
	return slices.ContainsFunc(w.shops, func(s ShopStock) bool { return containsID(s.Guests, id) })
}

// leaveShops takes the units gone out of their Shops. The table of a player with
// nobody left inside goes back to the shelves.
func (w *World) leaveShops(gone ...EntityID) {
	for _, s := range w.shops {
		if !slices.ContainsFunc(s.Guests, func(id EntityID) bool { return containsID(gone, id) }) {
			continue
		}
		next, _ := w.ShopStock(s.Structure)
		next.Guests = slices.DeleteFunc(next.Guests, func(id EntityID) bool { return containsID(gone, id) })
		for _, t := range s.Tables {
			if !w.shopGuest(next, t.Owner) {
				next.takeTable(t.Owner)
			}
		}
		next.Lists = slices.DeleteFunc(next.Lists, func(l ShopList) bool { return !w.shopGuest(next, l.Owner) })
		// A sold-out piece leaves the stock with the last customer (R2-ENGINE-6381).
		if len(next.Guests) == 0 {
			for k := range next.Shelves {
				next.Shelves[k] = slices.DeleteFunc(next.Shelves[k], func(c ItemStack) bool { return EmptyShopPlace(c.Count) })
			}
		}
		next.trim()
		w.editShop(s.Structure, func(s *ShopStock) { *s = next })
	}
}

// shopUnits is n units of s as a shelf holds them.
func shopUnits(s ItemStack, n uint32) ItemStack {
	item := s.Instance().WithInnMarked(false)
	item.ObjectID, item.kit = 0, 0
	return StackItem(item, n)
}

func (s ItemStack) validShopEntry(allowEmpty bool) bool {
	return s.ObjectID == 0 && s.Code != 0 && (allowEmpty || !EmptyShopPlace(s.Count)) && s.Count <= maxShopUnits && len(s.Effects) <= 4096 && s.Instance().ValidateWeight() == nil
}

// changeShop applies a deal of hero to the goods the Shop holds now. It
// reports false, and the deal falls whole, when hero is no customer or a unit
// it takes is gone. A nil change holds.
func (w *World) changeShop(hero EntityID, c *ShopChange) bool {
	if c == nil {
		return true
	}
	next, ok := w.ShopStock(c.Structure)
	i := indexOfEntity(w.entities, hero)
	if !ok || i < 0 || !w.ShopCustomer(hero) {
		return false
	}
	owner, keepEmpty := uint32(w.entities[i].Owner), w.game.keepsEmptyShopPlaces
	next.takeTable(owner)
	for _, t := range c.Take {
		if !t.valid() || next.take(next.place(owner, t), keepEmpty).Units.Count != t.Units.Count {
			return false
		}
	}
	for _, g := range c.Give {
		if !g.valid() || !loadedWordJoins(g.Units) || !next.give(next.place(owner, g)) {
			return false
		}
	}
	table, inside := ShopTable{Owner: owner}, w.shopGuest(next, owner)
	for _, t := range c.Table {
		if !t.valid() {
			return false
		}
		if !inside {
			break
		}
		if t = next.take(next.place(owner, t), keepEmpty); t.Units.Count != 0 {
			table.Cells = append(table.Cells, t)
		}
	}
	if len(table.Cells) != 0 {
		at, _ := slices.BinarySearchFunc(next.Tables, owner, func(t ShopTable, o uint32) int { return cmp.Compare(t.Owner, o) })
		next.Tables = slices.Insert(next.Tables, at, table)
	}
	next.trim()
	w.editShop(c.Structure, func(s *ShopStock) { *s = next })
	return true
}

// shopStockFormVersion carries the Shops of a session map. A World with none
// writes no form.
const shopStockFormVersion byte = 169

func (w *World) appendShopStocks(b []byte) []byte {
	if len(w.shops) == 0 {
		return b
	}
	ws := beginWrapper(b)
	raw, _ := json.Marshal(w.shops)
	return endWrapper(append(b, raw...), ws, shopStockFormVersion)
}

func (w *World) unmarshalShopStocks(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed Shop stock section") }
	env, ok := readWrapper(data, shopStockFormVersion)
	if !ok {
		return fail()
	}
	shops, err := currentROM2Rows[ShopStock](env.section(), maxROM2Groups)
	if err != nil || len(shops) == 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	keepEmpty := next.game.keepsEmptyShopPlaces
	for i, s := range shops {
		if i > 0 && s.Structure <= shops[i-1].Structure || len(s.Guests) > maxROM2Groups {
			return fail()
		}
		for _, cells := range s.Shelves {
			if len(cells) > maxShopCells || slices.ContainsFunc(cells, func(c ItemStack) bool { return !c.validShopEntry(keepEmpty) }) {
				return fail()
			}
		}
		for j, t := range s.Tables {
			if j > 0 && t.Owner <= s.Tables[j-1].Owner || len(t.Cells) == 0 || slices.ContainsFunc(t.Cells, func(c ShopCell) bool { return !c.valid() || c.At < 0 }) {
				return fail()
			}
		}
	}
	for _, s := range shops {
		if !s.validLists(keepEmpty) {
			return fail()
		}
	}
	next.shops = shops
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
