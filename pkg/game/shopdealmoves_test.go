package game

import (
	"slices"

	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
)

// The page trades through the goods its row holds. These moves act on a deal
// alone, for a test that builds one without a page.

// TakeFromShelf moves n units of element i onto the table in a new place.
func (s *Shop) TakeFromShelf(shelf ShopShelf, i int, n int32) bool {
	if s == nil {
		return false
	}
	return s.takeFromShelf(s.rules(), shelf, i, int64(n))
}

// RemoveFromShelf takes n units of element i off the shelf.
func (s *Shop) RemoveFromShelf(shelf ShopShelf, i int, n int32) (ShopItem, bool) {
	if s == nil {
		return ShopItem{}, false
	}
	return s.removeFromShelf(s.rules(), shelf, i, int64(n))
}

// PutOnTable puts a customer's item on the table in a new place.
func (s *Shop) PutOnTable(item ShopItem) bool {
	return s != nil && s.putOnTable(s.rules(), item)
}

// GrowTablePlace adds n units to table place i.
func (s *Shop) GrowTablePlace(i int, n int32) bool {
	return s != nil && s.growPlace(s.rules(), i, int64(n))
}

// TakeOffTable moves up to n units off place i.
func (s *Shop) TakeOffTable(i int, n int32) (ShopPlace, bool) {
	if s == nil {
		return ShopPlace{}, false
	}
	return s.takeOffTable(s.rules(), i, int64(n))
}

// ClearTable sends every place home and answers the customer's items.
func (s *Shop) ClearTable() []ShopItem {
	if s == nil {
		return nil
	}
	return s.clearTable(s.rules())
}

// growOwnedTablePlace joins incoming and its owners to table place index.
func (s *Shop) growOwnedTablePlace(index int, incoming ShopItem) bool {
	if !s.GrowTablePlace(index, incoming.Count) {
		return false
	}
	s.table[index].ShopItem.Owners = append(slices.Clone(s.table[index].ShopItem.Owners), incoming.Owners...)
	return true
}

// take moves one unit of entry i of the shown category into the purchase.
func (s *Shop) take(i int) bool {
	return s.takeFromShelf(s.rules(), ShopShelf(s.category), i, 1)
}

// offer moves the bag's stack i, every unit of it, into the sale.
func (s *Shop) offer(bag *[]sim.ItemInstance, i int) bool {
	left, taken, stack, ok := secondshop.TakeUnits(*bag, i)
	if !ok {
		return false
	}
	item, ok := secondShopItem(s.tables, stack)
	if ok && len(taken) != 0 {
		item.LoadedWord = taken[0].LoadedWord
		item.InnMarked = taken[0].InnMarked()
	}
	if !ok || !s.putOnTable(s.rules(), item) {
		return false
	}
	*bag = left
	return true
}

// takeFromShelf moves n units of entry i onto the table in a new place.
func (d *shopDeal[T, S]) takeFromShelf(r shopRules[T, S], shelf S, i int, n int64) bool {
	if d.full(r) || n <= 0 {
		return false
	}
	moved, ok := d.removeFromShelf(r, shelf, i, n)
	if !ok {
		return false
	}
	d.addPlace(r, shopPlace[T, S]{ShopItem: moved, From: shelf})
	return true
}

// putOnTable puts a customer's item on the table; a full table refuses.
func (d *shopDeal[T, S]) putOnTable(r shopRules[T, S], item T) bool {
	if d.full(r) || r.count(item) <= 0 {
		return false
	}
	d.addPlace(r, shopPlace[T, S]{ShopItem: r.clone(item), Mine: true})
	return true
}

// saleBinding is the member's binding a sale record belongs to.
func (s *originalCitySaveState) saleBinding(id string) *originalCityBinding {
	if s == nil || s.unavailable != nil {
		return nil
	}
	for i := range s.bindings {
		if s.bindings[i].partyID == id && !s.bindings[i].setAside {
			return &s.bindings[i]
		}
	}
	return nil
}
