package data

// PairKey is one pair of an item row: the tier (shape) and the material.
type PairKey struct{ Shape, Material int }

// PairNumbers are the numbers a mod states for one pair of a row, each
// overriding that pair alone. A nil number stays derived from the row's column
// by the tier and the material. NoShop keeps the pair out of the shop's
// candidates while every other reader still has it.
type PairNumbers struct {
	Price, Weight, Defence, Absorption, ManaCap *int32
	DamageMin, DamageMax, ToHit                 *int32
	NoShop                                      bool
}

// Empty reports that the pair states no number and stays in the shops.
func (n PairNumbers) Empty() bool { return n == PairNumbers{} }

// PriceOr is the pair's own price, else derived.
func (n PairNumbers) PriceOr(derived int32) int32 { return pairOr(n.Price, derived) }

// pairOr is the pair's own number when it states one, else the derived one.
func pairOr(own *int32, derived int32) int32 {
	if own != nil {
		return *own
	}
	return derived
}

// PairTable is a collection that holds the numbers a mod states for pairs.
type PairTable interface {
	PairNumbers(row, shape, material int) PairNumbers
}

// PairOf is the numbers the collection holds for the pair of row; the zero
// value for a collection that holds none.
func PairOf(c any, row, shape, material int) PairNumbers {
	if t, ok := c.(PairTable); ok {
		return t.PairNumbers(row, shape, material)
	}
	return PairNumbers{}
}

// PairPrice is the price of one unit of the pair of row: the pair's own, else
// the row's price column scaled by the tier and the material. It is the one
// place a code's base price is derived; the row must carry its price column.
func PairPrice(c Collection, row, shape, material int, shapes, materials ScaleTable) int32 {
	return pairOr(PairOf(c, row, shape, material).Price,
		ItemPrice(c.EntryParams(row)[itemPriceColumn], shapes, materials, shape, material))
}

// EquipmentPrice is PairPrice behind the one guard every caller shares: false
// where the collection is absent, the row is outside it or the row carries no
// price column.
func EquipmentPrice(c Collection, row, shape, material int, shapes, materials ScaleTable) (int32, bool) {
	if c == nil || row <= 0 || row >= c.Len() || len(c.EntryParams(row)) <= itemPriceColumn {
		return 0, false
	}
	return PairPrice(c, row, shape, material, shapes, materials), true
}

// CodeMagCap is the mana capacity of the item a code names: the pair's own,
// else the tier's and the material's.
func CodeMagCap(c ItemCode, shapes, materials ScaleTable, weapons, shields, armors Collection) int32 {
	var coll Collection
	switch c.Family() {
	case ItemWeapon:
		coll = weapons
	case ItemShield:
		coll = shields
	case ItemArmour:
		coll = armors
	}
	return pairOr(PairOf(coll, c.D(), c.C(), c.A()).ManaCap, ItemMagCap(shapes, materials, c.C(), c.A()))
}
