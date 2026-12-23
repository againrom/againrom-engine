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

// ShopStock is one placed Shop of a session map: its goods, which every
// player's customers share, the units inside in the order they came in, and
// how many timed refills wait until it is empty (Shop +8; SHOP-LIFE-014,
// R2-ENGINE-4238). Town is the visit's.
type ShopStock struct {
	Structure StructureID
	Town      int `json:",omitempty"`
	Shelves   [ShopShelves][]ItemStack
	Guests    []EntityID `json:",omitempty"`
	Refill    uint32     `json:",omitempty"`
}

// ShopCell is units of one item on a shelf; At is the place a new cell takes.
type ShopCell struct {
	Shelf, At int
	Units     ItemStack
}

// ShopChange is what one deal does to a Shop's goods: Take leaves the shelves,
// Give joins the cell of the same item and price or opens one.
type ShopChange struct {
	Structure  StructureID
	Take, Give []ShopCell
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
	out.Guests = slices.Clone(out.Guests)
	for k := range out.Shelves {
		out.Shelves[k] = cloneStacks(out.Shelves[k])
	}
	return out, true
}

// StockShop puts newly drawn goods on Shop id's shelves; no refill waits then.
func (w *World) StockShop(id StructureID, shelves [ShopShelves][]ItemStack) {
	w.editShop(id, func(s *ShopStock) {
		s.Refill = 0
		for k := range shelves {
			s.Shelves[k] = nil
			for _, cell := range shelves[k] {
				if cell.Count != 0 {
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
	return slices.ContainsFunc(w.shops, func(s ShopStock) bool { return containsID(s.Guests, id) }) || w.AtShop(id)
}

func (w *World) leaveShops(gone ...EntityID) {
	for _, s := range w.shops {
		if slices.ContainsFunc(s.Guests, func(id EntityID) bool { return containsID(gone, id) }) {
			w.editShop(s.Structure, func(s *ShopStock) {
				s.Guests = slices.DeleteFunc(slices.Clone(s.Guests), func(id EntityID) bool { return containsID(gone, id) })
			})
		}
	}
}

// shopUnits is n units of s as a shelf holds them.
func shopUnits(s ItemStack, n uint32) ItemStack {
	item := s.Instance().WithInnMarked(false)
	item.ObjectID = 0
	return StackItem(item, n)
}

func (s ItemStack) validShopCell() bool {
	return s.ObjectID == 0 && s.Code != 0 && s.Count != 0 && s.Count <= maxShopUnits && len(s.Effects) <= 4096 && s.Instance().ValidateWeight() == nil
}

// changeShop applies a deal of hero to the goods the Shop holds now. It
// reports false, and the deal falls whole, when hero is no customer or a unit
// it takes is gone. A nil change holds.
func (w *World) changeShop(hero EntityID, c *ShopChange) bool {
	if c == nil {
		return true
	}
	at, ok := w.shopIndex(c.Structure)
	if !ok || !w.ShopCustomer(hero) {
		return false
	}
	shelves := w.shops[at].Shelves
	for k := range shelves {
		shelves[k] = slices.Clone(shelves[k])
	}
	for _, t := range c.Take {
		if t.Shelf < 0 || t.Shelf >= ShopShelves || !t.Units.validShopCell() {
			return false
		}
		cells, left := shelves[t.Shelf], t.Units.Count
		for i := range cells {
			if SameUnit(cells[i], t.Units, UnitPriced) {
				n := min(left, cells[i].Count)
				cells[i].Count -= n
				left -= n
			}
		}
		if left != 0 {
			return false
		}
		shelves[t.Shelf] = slices.DeleteFunc(cells, func(s ItemStack) bool { return s.Count == 0 })
	}
	for _, g := range c.Give {
		if g.Shelf < 0 || g.Shelf >= ShopShelves || !g.Units.validShopCell() {
			return false
		}
		cells := shelves[g.Shelf]
		i := slices.IndexFunc(cells, func(s ItemStack) bool { return SameUnit(s, g.Units, UnitPriced) })
		switch {
		case i >= 0 && cells[i].Count <= maxShopUnits-g.Units.Count:
			cells[i].Count += g.Units.Count
		case len(cells) >= maxShopCells:
			return false
		default:
			shelves[g.Shelf] = slices.Insert(cells, max(0, min(g.At, len(cells))), shopUnits(g.Units, g.Units.Count))
		}
	}
	for k := range shelves {
		if len(shelves[k]) == 0 {
			shelves[k] = nil
		}
	}
	w.editShop(c.Structure, func(s *ShopStock) { s.Shelves = shelves })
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
	for i, s := range shops {
		if i > 0 && s.Structure <= shops[i-1].Structure || len(s.Guests) > maxROM2Groups {
			return fail()
		}
		for _, cells := range s.Shelves {
			if len(cells) > maxShopCells || slices.ContainsFunc(cells, func(c ItemStack) bool { return !c.validShopCell() }) {
				return fail()
			}
		}
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.shops = shops
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
