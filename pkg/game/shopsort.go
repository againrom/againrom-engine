package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// The first game's SHOP-154 profile uses the row's suitability for the flag and
// SHOP-260's weapon group. Equal items keep their order (DIV-4164).

// shopItemOrder holds a code's first three keys.
type shopItemOrder struct {
	class int
	kind  int
	group int
}

// shopSortShelf leaves a shelf unchanged without its definition table.
func shopSortShelf(items []ShopItem, t *mapload.Table) {
	if t == nil {
		return
	}
	shopstock.ShelfOrder[ShopItem]{
		Flag:  func(it ShopItem) bool { return shopOrderOf(it.Code, t).class == shopFlagFighter },
		Kind:  func(it ShopItem) int { return it.Code.Class() },
		Group: func(it ShopItem) int { return shopWeaponGroup(it.Code, t) },
		Price: func(it ShopItem) int64 { return int64(it.Price) },
	}.Sort(items)
}

// shopStackShelf folds every repeated item into one element carrying the
// count, and returns the shortened shelf (owner, `DIV-322`).
//
// Two lots fold only when code and unit price agree, as on the table
// (shopFindMinePlace). The original folds display rows instead and shows the same quantity
// (SHOP-DUP-028, Medium). Complete-equal instances fold, effect list included.
//
// The first occurrence keeps its position.
func shopStackShelf(items []ShopItem) []ShopItem {
	if len(items) < 2 {
		return items
	}
	return shopstock.Insert(make([]ShopItem, 0, len(items)), shopShelfStack(nil), items...)
}

// shopStackKey holds the fields shopItemEqual requires to agree, so only
// elements sharing a key are compared and a long shelf stacks in linear time.
type shopStackKey struct {
	cityID, objectID sim.SavedObjectID
	code             data.ItemCode
	price            int32
}

// The two flag ranks: the fighter flag set, then everything else.
const (
	shopFlagFighter = iota
	shopFlagNone
)

// shopOrderOf is one item code's flag, kind and weapon group.
func shopOrderOf(c data.ItemCode, t *mapload.Table) shopItemOrder {
	suit, known := data.SuitabilityFromCode(c, t.Weapons, t.Shields, t.Armors)
	o := shopItemOrder{class: shopFlagRank(suit, known), kind: c.Class()}
	if c.Family() == data.ItemWeapon {
		o.group = shopWeaponGroup(c, t)
	}
	return o
}

// shopFlagRank is whether the row sets the fighter bit. An item for both
// classes sets it; a code this build reaches no row for does not.
func shopFlagRank(s data.Suitability, known bool) int {
	if known && s.Fighter {
		return shopFlagFighter
	}
	return shopFlagNone
}

// shopLastWeaponRow is the last row of the shipped EN and RU weapon tables.
const shopLastWeaponRow = 27

// shopWeaponGroup is a weapon code's group: swords, axes, pikes, clubs, bows,
// then every other shipped row, the staves among them (SHOP-260). A row a mod
// adds stands with its AttackType's kind (DIV-4164).
func shopWeaponGroup(c data.ItemCode, t *mapload.Table) int {
	row := c.D()
	kind, _ := data.AttackTypeFromCode(c, t.Weapons)
	if row <= shopLastWeaponRow {
		kind = 0
	}
	switch {
	case row >= 1 && row <= 6 || kind == data.SkillBlade:
		return 1
	case row >= 18 && row <= 19 || kind == data.SkillAxe:
		return 2
	case row >= 15 && row <= 17 || kind == data.SkillPike:
		return 3
	case row >= 7 && row <= 12 || kind == data.SkillBludgen:
		return 5
	case row >= 20 && row <= 22 || kind == data.SkillShoot:
		return 6
	}
	return 7
}
