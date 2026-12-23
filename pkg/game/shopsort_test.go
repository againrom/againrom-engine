package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// sortRow is one row of a synthetic collection carrying the two cells the
// shelf order reads: the wear-rule column, an armour's Slot and the AttackType
// of an added weapon.
type sortRow struct {
	name string
	slot int32
	suit int32
	atk  int32
}

type sortCollection []sortRow

func (c sortCollection) Len() int                    { return len(c) }
func (c sortCollection) EntryName(i int) string      { return c[i].name }
func (c sortCollection) EntryStrings(i int) []string { return nil }

func (c sortCollection) EntryParams(i int) []int32 {
	if c[i].name == "" {
		return nil
	}
	p := make([]int32, data.SutableForColumn+1)
	for j := range p {
		p[j] = -1
	}
	p[4] = c[i].slot
	p[data.SutableForColumn] = c[i].suit
	if c[i].atk != 0 {
		p[5] = c[i].atk
	}
	return p
}

// The two sutableFor cells the fixture uses, and the one an item usable by
// both classes carries.
const (
	sortFighter = 1
	sortMage    = 2
	sortBoth    = 3
)

// sortTable is a table holding one row per kind the order names.
func sortTable(t *testing.T) *mapload.Table {
	t.Helper()
	tbl := &mapload.Table{
		// The rows SHOP-260 groups by, each at its shipped place.
		Weapons: sortCollection{
			2:  {name: "sword", suit: sortFighter},
			9:  {name: "mace", suit: sortFighter},
			13: {name: "staff", suit: sortMage},
			15: {name: "spear", suit: sortFighter},
			18: {name: "axe", suit: sortFighter},
			20: {name: "bow", suit: sortFighter},
			27: {name: "plasma sword", suit: sortFighter, atk: data.SkillBlade},
			28: {name: "added axe", suit: sortFighter, atk: data.SkillAxe},
		},
		Shields: sortCollection{
			{},
			{name: "targe", slot: 2, suit: sortFighter},
		},
		Armors: sortCollection{
			{},
			{name: "helm", slot: 6, suit: sortFighter},
			{name: "mail", slot: 7, suit: sortFighter},
			{name: "cuirass", slot: 8, suit: sortFighter},
			{name: "bracers", slot: 9, suit: sortFighter},
			{name: "gauntlets", slot: 10, suit: sortFighter},
			{name: "boots", slot: 12, suit: sortFighter},
			{name: "hat", slot: 6, suit: sortMage},
			{name: "ring", slot: 4, suit: sortBoth},
			{name: "amulet", slot: 5, suit: sortBoth},
		},
	}
	return tbl
}

// weaponCode and shieldCode compose the code a shop candidate of each
// collection carries: field B is the class and field D is the row.
func weaponCode(row int) data.ItemCode { return data.ComposeItemCode(0, 1, 0, row) }
func shieldCode(row int) data.ItemCode { return data.ComposeItemCode(0, 2, 0, row) }

// armourCode is the same for an armour, whose field B is the row's own Slot
// (data.ArmorShopClass).
func armourCode(t *testing.T, tbl *mapload.Table, row int) data.ItemCode {
	t.Helper()
	slot := tbl.Armors.(sortCollection)[row].slot
	return data.ComposeItemCode(0, int(slot), 0, row)
}

// A shelf runs SHOP-154's keys: the fighter flag set first, then the code's
// kind nibble, for weapons SHOP-260's row group, then price. A ring for both classes
// stands before a fighter helm, weapons before shields, a dearer helm before a
// cheaper mail, and a mage staff and hat after every flagged element, so the
// owner's former class, kind and price order, or a sort on price first, fails.
func TestShelfRunsCheapestFirstInsideEachGroup(t *testing.T) {
	tbl := sortTable(t)

	// want is the answer, labelled so a failure names the element that moved.
	type named struct {
		label string
		item  ShopItem
	}
	want := []named{
		{"sword 39", ShopItem{Code: weaponCode(2), Price: 39, Count: 1}},
		{"axe 38", ShopItem{Code: weaponCode(18), Price: 38, Count: 1}},
		{"added axe 41", ShopItem{Code: weaponCode(28), Price: 41, Count: 1}},
		{"spear 37", ShopItem{Code: weaponCode(15), Price: 37, Count: 1}},
		{"mace 36", ShopItem{Code: weaponCode(9), Price: 36, Count: 1}},
		{"bow 35", ShopItem{Code: weaponCode(20), Price: 35, Count: 1}},
		{"plasma sword 34", ShopItem{Code: weaponCode(27), Price: 34, Count: 1}},
		{"shield 40", ShopItem{Code: shieldCode(1), Price: 40, Count: 1}},
		{"ring 20", ShopItem{Code: armourCode(t, tbl, 8), Price: 20, Count: 1}},
		{"ring 700", ShopItem{Code: armourCode(t, tbl, 8), Price: 700, Count: 1}},
		{"amulet 10", ShopItem{Code: armourCode(t, tbl, 9), Price: 10, Count: 1}},
		{"helm 100", ShopItem{Code: armourCode(t, tbl, 1), Price: 100, Count: 1}},
		{"helm 200", ShopItem{Code: armourCode(t, tbl, 1), Price: 200, Count: 1}},
		{"mail 90", ShopItem{Code: armourCode(t, tbl, 2), Price: 90, Count: 1}},
		{"cuirass 80", ShopItem{Code: armourCode(t, tbl, 3), Price: 80, Count: 1}},
		{"bracers 70", ShopItem{Code: armourCode(t, tbl, 4), Price: 70, Count: 1}},
		{"gauntlets 60", ShopItem{Code: armourCode(t, tbl, 5), Price: 60, Count: 1}},
		{"boots 50", ShopItem{Code: armourCode(t, tbl, 6), Price: 50, Count: 1}},
		{"mage staff 800", ShopItem{Code: weaponCode(13), Price: 800, Count: 1}},
		{"mage hat 30", ShopItem{Code: armourCode(t, tbl, 7), Price: 30, Count: 1}},
		{"mage hat 900", ShopItem{Code: armourCode(t, tbl, 7), Price: 900, Count: 1}},
	}

	// The input is the reverse of the answer.
	items := make([]ShopItem, 0, len(want))
	for i := len(want) - 1; i >= 0; i-- {
		items = append(items, want[i].item)
	}

	shopSortShelf(items, tbl)

	label := func(item ShopItem) string {
		for _, w := range want {
			if w.item.Code == item.Code && w.item.Price == item.Price {
				return w.label
			}
		}
		return "an element the fixture never made"
	}
	for i := range want {
		if got := label(items[i]); got != want[i].label {
			t.Errorf("position %d holds %q, want %q", i, got, want[i].label)
		}
	}
}

// Elements equal on all four keys keep the order they already had, which is
// what makes a shelf reproducible from its seed (DIV-4164).
func TestShelfSortIsStableOnEqualPrices(t *testing.T) {
	tbl := sortTable(t)
	items := []ShopItem{
		{Code: armourCode(t, tbl, 1), Price: 10, Count: 1},
		{Code: armourCode(t, tbl, 1), Price: 10, Count: 2},
		{Code: armourCode(t, tbl, 1), Price: 10, Count: 3},
	}
	shopSortShelf(items, tbl)
	for i, item := range items {
		if item.Count != int32(i+1) {
			t.Fatalf("position %d holds count %d, want %d: equal prices were reordered",
				i, item.Count, i+1)
		}
	}
}

// A shop with no item table leaves a shelf exactly as it is. The dearer
// element stands first, so a price sort would move it.
func TestShelfSortWithNoTableChangesNothing(t *testing.T) {
	items := []ShopItem{
		{Code: 0x0112, Price: 99, Count: 1},
		{Code: 0x0611, Price: 1, Count: 1},
	}
	before := append([]ShopItem(nil), items...)
	shopSortShelf(items, nil)
	for i := range items {
		if !shopItemStateEqual(items[i], before[i]) {
			t.Fatalf("position %d moved with no table: %+v, want %+v", i, items[i], before[i])
		}
	}
}

// An item returned to a shelf lands in its group rather than at the end: the
// fighter flag set first, then by kind, inside a kind cheapest first and after
// an element it ties with on every key. The ring for both classes is kind 4 and
// stands first; the mage hats stand last.
//
// THE SYNTHETIC POOL ADMITS NOTHING — sortCollection carries no material mask
// block — so Generate leaves three empty shelves and this measures
// returnToShelf alone. What Generate itself produces is measured against the
// install by cmd/shopdump, which no test may read (golden rule 2).
func TestReturnedItemLandsInOrder(t *testing.T) {
	tbl := sortTable(t)
	s := NewShop(1000)
	s.Generate(tbl, 3)
	if got := len(s.Shelf(ShelfArmour)); got != 0 {
		t.Fatalf("the fixture pool drew %d armour elements, want 0", got)
	}

	// An element joins its equal whatever its price, so each has its own effects.
	cheapHelm := ShopItem{Code: armourCode(t, tbl, 1), Price: 5, Count: 1,
		Effects: []sim.ItemEffect{{Kind: 3, Operand: 1}}}
	helm := ShopItem{Code: armourCode(t, tbl, 1), Price: 500, Count: 1}
	enchantedHelm := ShopItem{Code: armourCode(t, tbl, 1), Price: 500, Count: 1,
		Effects: []sim.ItemEffect{{Kind: 3, Operand: 4}}}
	cheapBoots := ShopItem{Code: armourCode(t, tbl, 6), Price: 5, Count: 1}
	hat := ShopItem{Code: armourCode(t, tbl, 7), Price: 500, Count: 1}
	dearHat := ShopItem{Code: armourCode(t, tbl, 7), Price: 900, Count: 1,
		Effects: []sim.ItemEffect{{Kind: 3, Operand: 1}}}
	ring := ShopItem{Code: armourCode(t, tbl, 8), Price: 1, Count: 1}

	for _, item := range []ShopItem{cheapHelm, dearHat, ring, hat, helm, cheapBoots, enchantedHelm} {
		s.returnToShelf(ShelfArmour, item)
	}

	got := s.Shelf(ShelfArmour)
	want := []ShopItem{ring, cheapHelm, helm, enchantedHelm, cheapBoots, hat, dearHat}
	if len(got) != len(want) {
		t.Fatalf("shelf holds %d, want %d", len(got), len(want))
	}
	for i := range want {
		if !shopItemStateEqual(got[i], want[i]) {
			t.Errorf("position %d holds code %#x at %d with effects %v, want code %#x at %d with effects %v",
				i, uint16(got[i].Code), got[i].Price, got[i].Effects,
				uint16(want[i].Code), want[i].Price, want[i].Effects)
		}
	}
}

// The armour shelf opens on shields, cheapest first, before the helms: kind 2
// stands before every armour slot.
func TestArmourShelfOpensOnShields(t *testing.T) {
	tbl := sortTable(t)
	items := []ShopItem{
		{Code: armourCode(t, tbl, 1), Price: 10, Count: 1},
		{Code: shieldCode(1), Price: 90, Count: 1},
		{Code: shieldCode(1), Price: 30, Count: 1},
	}
	shopSortShelf(items, tbl)
	if items[0].Code != shieldCode(1) || items[0].Price != 30 || items[1].Price != 90 || items[2].Code == shieldCode(1) {
		t.Fatalf("shelf order = %+v, want the shields cheapest first, then the helm", items)
	}
}
