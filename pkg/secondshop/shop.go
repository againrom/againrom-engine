// Package secondshop holds the second game's shop rules: the assortment
// record, candidate admission, the stock fill, prices, the sale credit and the
// buy, sell and undo settlements. It reads the second game's data.bin
// collections through a narrow interface and draws through a rand() source the
// caller supplies, so one seed replays a fill exactly.
package secondshop

import (
	"againrom/pkg/data"
	"againrom/pkg/formats/itempkt"
	"againrom/pkg/intmath"
	"againrom/pkg/shopitem"
	"againrom/pkg/shopstock"
)

// Collection is the slice of a data.bin collection the rules read.
type Collection interface {
	Len() int
	EntryParams(i int) []int32
	EntryRaw(i int) []byte
	EntryDoubles(i int) []float64
}

// Tables are the second game's data.bin collections the shop reads. Shapes
// are the item classes, Materials the materials and Magic the effect table,
// data.bin group B (R2-ENGINE-264, R2-ENGINE-711).
type Tables struct {
	Shapes, Materials, Armors, Shields, Weapons, MagicItems, Spells, Magic Collection
	// Stocked are the items mods put in the shop: one unit each, filed by
	// placement into every stock a fill draws.
	Stocked      []Item
	ItemRecords  map[uint16]itempkt.Record
	TemplateCode func(uint16) uint16
	// Rolls is the launch's count multiplier for a shop fill; its zero value
	// is off.
	Rolls Rolls
}

// Rolls is the count multiplier of a shop fill: each rolled category rolls
// Factor times, the further rolls drawing on Source's generator. A Factor of
// zero or one is off.
type Rolls struct {
	Factor int
	Source func() shopstock.Source
}

// Rand answers one rand() value in 0..32767.
type Rand func() int

// Intn is (rand()*n)>>15, the draw's index over n candidates.
func (r Rand) Intn(n int) int { return (r() * n) >> 15 }

// Category is one 0x14-byte category entry of an assortment record
// (R2-ENGINE-263).
type Category struct {
	Min, Max, Draws, Bound int32
	Mask                   uint32
}

// Record is one location's assortment record: four categories.
type Record [4]Category

// Mask bits (R2-ENGINE-264).
const (
	kindWeapon   = 0x400000
	kindShield   = 0x800000
	kindArmor    = 0x1000000
	kindMagic    = 0x4000000
	kindStaff    = 0x8000000
	bitEnchanted = 1 << 29
	// bitHalfEnchant with bitEnchanted enchants a unit only on a draw of
	// rand(100), Intn(101), above 50 (R2-ENGINE-264, R2-ENGINE-941).
	bitHalfEnchant  = 1 << 28
	halfEnchantDraw = 101
	halfEnchantPass = 50
	classShift      = 15
	classCount      = 7
	materialBits    = 15
)

// The data.bin columns the rules read, as parameter-array slots: the price of
// an equipment row, its body part, a weapon's attack type and its use word,
// whose bit 0 is the fighter's, a magic item's price, a spell's enchant base
// and its book price, and an effect's point cost (R2-ENGINE-264, R2-ENGINE-265, R2-ENGINE-267,
// R2-ENGINE-327, R2-ENGINE-710, R2-ENGINE-711).
const (
	colPrice     = 2
	colPart      = 4
	colAttack    = 5
	colWeaponUse = 15
	colMagic     = 0
	colEnchant   = 20
	colBook      = 21
	colCost      = 0
)

// The nine-double slots of a class or material record: the price factor and
// the level factor: column 2 and column 8 (R2-ENGINE-332). The focused test
// reproduces every admitted population and price the claims give with them.
const (
	factorPrice = 2
	factorLevel = 8
)

// materialOfBit maps a mask material bit to its material: bits 0..12 are
// materials 0..12, bit 13 material 14 and bit 14 material 15.
func materialOfBit(bit int) int {
	if bit >= 13 {
		return bit + 1
	}
	return bit
}

// bitOfMaterial is materialOfBit's inverse, -1 for a material without a bit.
func bitOfMaterial(material int) int {
	for bit := range materialBits {
		if materialOfBit(bit) == material {
			return bit
		}
	}
	return -1
}

// ownMaterials are the mods' own materials a row takes in a class.
func ownMaterials(c Collection, row, class int) []int {
	if rows, ok := c.(data.Collection); ok {
		return data.OwnMaterialsOf(rows, row, class)
	}
	return nil
}

// Kind is an item's table.
type Kind = shopitem.Table

const (
	Armor Kind = iota + 1
	Shield
	Weapon
	Magic
	Book
)

// Item is one stock entry or one item in a deal; Price is the unit price P
// (R2-ENGINE-267).
type Item = shopitem.Item

// stackable is the item virtual +0x50 rule (R2-ENGINE-265, R2-ENGINE-800):
// nonzero for a potion or scroll (types 3 and 4), else nonzero exactly when
// the effect list is empty. A book takes the placement's stackable path
// whatever this answers (R2-ENGINE-709), so it is false here.
func stackable(a Item) bool {
	switch a.Table {
	case Book:
		return false
	case Magic:
		return a.Kind == typePotion || a.Kind == typeScroll || scroll(a) || len(a.Effects) == 0
	}
	return len(a.Effects) == 0
}

// EffectPrice is the one surcharge an item's ordinary effects add, S being
// the sum of their sizes: trunc((1.5^(S/70)+1)*S*50), the first
// multiplication in that order (R2-ENGINE-1764, R2-ENGINE-1824). A sum past
// the price cap returns the cap, which the total reaches whatever the base.
func EffectPrice(s int) int64 {
	return shopstock.PointsMarkup(int64(s), shopstock.SecondItemPrice.Cap)
}

// SpellEffectPrice is the price of an enchanted spell of base c20 at level L:
// trunc(10*c20*2^(ln(1+L/30)/ln 1.2)) (R2-ENGINE-265).
func SpellEffectPrice(c20 int32, level int) int64 {
	return shopstock.SpellPrice(c20, int32(level))
}

func param(c Collection, row, col int) int32 {
	if c == nil || row <= 0 || row >= c.Len() {
		return -1
	}
	p := c.EntryParams(row)
	if col >= len(p) {
		return -1
	}
	return p[col]
}

func factor(c Collection, row, slot int) float64 {
	if c == nil || row < 0 || row >= c.Len() {
		return 0
	}
	d := c.EntryDoubles(row)
	if slot >= len(d) {
		return 0
	}
	return d[slot]
}

func (t Tables) equipment(k Kind) Collection {
	switch k {
	case Armor:
		return t.Armors
	case Shield:
		return t.Shields
	case Weapon:
		return t.Weapons
	}
	return nil
}

// basePrice is column2 x material factor x class factor through the shared
// item price formula: the product truncated, and rounded to the unit price. A
// price a mod gives the pair stands for both, as in the first game's pool.
func (t Tables) basePrice(it Item) (value, price int32) {
	p, shape, material := param(t.equipment(it.Table), it.Row, colPrice), factor(t.Shapes, it.Class, factorPrice), factor(t.Materials, it.Material, factorPrice)
	own := data.PairOf(t.equipment(it.Table), it.Row, it.Class, it.Material)
	return own.PriceOr(shopstock.ScaledValue(p, shape, material)), own.PriceOr(shopstock.ScaledPrice(p, shape, material))
}

// Part is an equipment row's body part, the item code's slot field.
func (t Tables) Part(it Item) int { return int(param(t.equipment(it.Table), it.Row, colPart)) }

// NameKey is the key of the item's line in the shipped item-name table
// (R2-ENGINE-267, R2-ENGINE-2670): equipment material<<12 | kind<<8 |
// class<<5 | row, a magic item 0x0e00 | row. A book has none.
func (t Tables) NameKey(it Item) (uint16, bool) {
	switch it.Table {
	case Armor:
		return itemID(it.Material&0xf, t.Part(it)&0xf, it.Class&0x7, it.Row&0x1f), true
	case Shield:
		return itemID(it.Material&0xf, partShield, it.Class&0x7, it.Row&0x1f), true
	case Weapon:
		return itemID(it.Material&0xf, partWeapon, it.Class&0x7, it.Row&0x1f), true
	case Magic:
		return itemID(0, partMagic, 0, it.Row), true
	}
	return 0, false
}

func itemClass(k Kind) shopstock.ItemClass {
	switch k {
	case Armor:
		return shopstock.ItemArmor
	case Shield:
		return shopstock.ItemShield
	case Weapon:
		return shopstock.ItemWeapon
	}
	return 0
}

// Price is the unit price P of an item (R2-ENGINE-267): equipment
// trunc(base product + 0.5) plus its effects' prices, capped at 19999999, or
// the value of its first tag 1 effect; a magic item its column 0, a book its
// spell's column 21, neither capped (R2-ENGINE-2335).
func (t Tables) Price(it Item) int64 {
	var p int64
	switch it.Table {
	case Armor, Shield, Weapon:
		_, unit := t.basePrice(it)
		var magic, spells shopstock.Params
		if t.Magic != nil {
			magic = t.Magic
		}
		if t.Spells != nil {
			spells = t.Spells
		}
		return shopstock.EffectsPrice(int64(unit), it.Effects, itemClass(it.Table), magic, spells, shopstock.SecondItemPrice)
	case Magic:
		p = int64(param(t.MagicItems, it.Row, colMagic))
	case Book:
		p = int64(param(t.Spells, it.Spell, colBook))
	}
	return p
}

// levelProduct is trunc(material level x class level), the enchant level
// field (R2-ENGINE-265, R2-ENGINE-327), or the capacity a mod states for the
// item's shape and material.
func (t Tables) levelProduct(it Item) int {
	if own, ok := shopitem.PairCapacity(t.equipment(it.Table), it.Row, it.Class, it.Material); ok {
		return int(own)
	}
	return int(factor(t.Materials, it.Material, factorLevel) * factor(t.Shapes, it.Class, factorLevel))
}

// armorExcluded are the (class, material, row) armour triples admission
// refuses (R2-ENGINE-264, R2-ENGINE-327).
var armorExcluded = [][3]int{{0, 0, 2}, {0, 1, 2}, {6, 4, 6}}

// bookSkipped are the spells admission builds no book for (R2-ENGINE-264).
var bookSkipped = map[int]bool{9: true, 14: true, 15: true, 24: true, 28: true, 29: true}

// Book and scroll row arithmetic (R2-ENGINE-264, R2-ENGINE-327): spells
// 1..29, phase-two MagicItems row i+5 or i+34, potions rows 69..74.
const (
	bookSpells   = 29
	scrollOffset = 5
	superOffset  = 34
	potionFirst  = 69
	potionLast   = 74
)

// Candidates are the items category c admits from the tables
// (R2-ENGINE-264). The magic kind's phase-two rows take one of two rows per
// spell, chosen per fill by rnd; a nil rnd takes the first.
func (t Tables) Candidates(c Category, rnd Rand) []Item {
	var out []Item
	enchanted := c.Mask&bitEnchanted != 0
	inRange := func(price int64) bool {
		return price >= int64(c.Min) && price <= int64(c.Max)
	}
	admit := func(it Item, price int64) bool {
		if enchanted {
			return intmath.Pow(float64(c.Min), 0.4) <= float64(t.levelProduct(it))
		}
		return inRange(price)
	}
	type table struct {
		kind Kind
		bit  uint32
		keep func(row int) bool
	}
	tables := []table{
		{Armor, kindArmor, nil},
		{Shield, kindShield, nil},
		{Weapon, kindWeapon, func(row int) bool { return param(t.Weapons, row, colWeaponUse)&1 != 0 }},
	}
	if enchanted {
		tables = append(tables, table{Weapon, kindStaff, func(row int) bool { return param(t.Weapons, row, colWeaponUse)&1 == 0 }})
	}
	for _, tb := range tables {
		if c.Mask&tb.bit == 0 {
			continue
		}
		t.eachPiece(tb.kind, c.Mask, tb.keep, func(it Item) {
			if tb.kind == Armor && excluded(it.Class, data.BaseMaterial(it.Material), it.Row) {
				return
			}
			if value, _ := t.basePrice(it); admit(it, int64(value)) {
				out = append(out, it)
			}
		})
	}
	// The magic admission keeps books and scrolls by price, enchanted or
	// not (R2-ENGINE-941).
	if c.Mask&kindMagic != 0 {
		for s := 1; s <= bookSpells; s++ {
			it := Item{Table: Book, Spell: s}
			if !bookSkipped[s] && inRange(t.Price(it)) {
				out = append(out, it)
			}
		}
		for i := 1; i <= bookSpells; i++ {
			row := i + scrollOffset
			if rnd != nil && (rnd()*2)>>15 != 0 {
				row = i + superOffset
			}
			it := Item{Table: Magic, Row: row}
			if inRange(t.Price(it)) {
				out = append(out, it)
			}
		}
	}
	return out
}

// eachPiece visits the equipment pieces of kind whose class and material the
// mask holds and the row admits; keep, when given, chooses the rows.
func (t Tables) eachPiece(kind Kind, mask uint32, keep func(row int) bool, visit func(Item)) {
	coll := t.equipment(kind)
	if coll == nil {
		return
	}
	for row := 1; row < coll.Len(); row++ {
		if keep != nil && !keep(row) {
			continue
		}
		raw := coll.EntryRaw(row)
		for class := 0; class < classCount; class++ {
			if mask&(1<<(classShift+class)) == 0 {
				continue
			}
			word := data.MaskOf(raw, class)
			for bit := 0; bit < materialBits; bit++ {
				if m := materialOfBit(bit); mask&(1<<bit) != 0 && word&(1<<m) != 0 && !data.PairOf(coll, row, class, m).NoShop {
					visit(Item{Table: kind, Row: row, Class: class, Material: m})
				}
			}
			// A mod's own material goes where the mask admits its base.
			for _, m := range ownMaterials(coll, row, class) {
				if bit := bitOfMaterial(data.BaseMaterial(m)); bit >= 0 && mask&(1<<bit) != 0 && !data.PairOf(coll, row, class, m).NoShop {
					visit(Item{Table: kind, Row: row, Class: class, Material: m})
				}
			}
		}
	}
}

// scroll is whether it is a scroll: a MagicItems row i+5 or i+34 of a spell
// i in 1..29.
func scroll(it Item) bool {
	return it.Table == Magic && it.Row > scrollOffset && it.Row <= superOffset+bookSpells
}

func excluded(class, material, row int) bool {
	for _, x := range armorExcluded {
		if x == [3]int{class, material, row} {
			return true
		}
	}
	return false
}

// NewGameRecords are the assortment records of locations 0..3 a new game
// writes: record 1 for town 1 (R2-ENGINE-263) and record 2 for town 2
// (R2-ENGINE-330); records 0 and 3 stay zero (R2-ENGINE-329) and admit nothing.
var NewGameRecords = [4]Record{
	1: {
		{Min: 0, Max: 1500, Draws: 100, Bound: 2, Mask: 0x1381cc03},
		{Min: 0, Max: 1500, Draws: 100, Bound: 2, Mask: 0x10418103},
		{Min: 0, Max: 1500, Draws: 20, Bound: 1, Mask: 0x28018100},
		{Min: 0, Max: 1500, Draws: 20, Bound: 1, Mask: 0x04000000},
	},
	2: {
		{Min: 0, Max: 5000, Draws: 100, Bound: 2, Mask: 0x1383c305},
		{Min: 0, Max: 5000, Draws: 20, Bound: 1, Mask: 0x2bc3c304},
		{Min: 0, Max: 5000, Draws: 20, Bound: 1, Mask: 0x04000000},
		{Min: 0, Max: 5000, Draws: 100, Bound: 2, Mask: 0x10438305},
	},
}
