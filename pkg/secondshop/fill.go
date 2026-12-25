package secondshop

import (
	"fmt"
	"slices"

	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// Stock is the four category lists of one shop.
type Stock [4][]Item

// castSpells are the spells an enchanted cast draws from, a mage's item's and
// a fighter's (R2-ENGINE-265, R2-ENGINE-711).
var castSpells = [2][]uint16{{1, 10, 11, 18, 26, 5, 16}, {18, 26}}

// R2-ENGINE-941: stop above ten failures per draw or at a book timeout.
// Books enter at quantity 2 (R2-ENGINE-265).
const (
	bookRetries    = 1000
	failuresFactor = 10
	bookQuantity   = 2
)

// stackOf is the stack-table row a kept unit of it is drawn at: a scroll's,
// or any other stacking unit's; none for a unit that does not stack.
func stackOf(it Item) (shopstock.StackKind, bool) {
	if scroll(it) {
		return shopstock.ScrollStack, true
	}
	return shopstock.UnitStack, stackable(it)
}

// filling is Stacking as a fill joins a pick to an equal entry. A sale and a
// mod's stocked item join by Stacking.
var filling = shopstock.Filling(Stacking, stackOf)

func fill(list []Item, items ...Item) []Item { return shopstock.Insert(list, filling, items...) }

// Fill draws a stock from record r (R2-ENGINE-265) through the shared
// generator.
func (t Tables) Fill(r Record, rnd Rand) Stock {
	var s Stock
	copy(s[:], shopstock.Generate(t.Profile(r, rnd), rnd))
	return s
}

// Profile is record r as the shared generator's profile (R2-ENGINE-265).
// Each category admits its candidates; the magic category first takes each
// admitted book at quantity 2 and the six potions; each draw then picks a
// candidate, redrawing a book; an enchanted category enchants its pick and
// drops a price outside the range. Failures above ten times its draws end
// it (R2-ENGINE-941); Sort orders it (R2-ENGINE-710). Mods' stocked items then
// join the stock by placement; they take no draw. With Rolls above one, each
// category that took items rolls again that many items Factor-1 times on
// Rolls' own generator, ends each roll by the same failure bound and joins
// the further items into its list; the lead items, mods' stocked items and a
// death's list are not rolled again.
func (t Tables) Profile(r Record, rnd Rand) shopstock.Profile[Item, Item] {
	p := shopstock.Profile[Item, Item]{Repeat: effectRepeat}
	for _, cat := range r {
		p.Categories = append(p.Categories, t.category(cat, rnd))
	}
	p.Place = func(stock [][]Item) {
		for _, it := range t.Stocked {
			c := Place(r, it)
			stock[c] = insert(stock[c], it)
		}
	}
	p.Multiplier = shopstock.Multiplier[Item]{
		Factor: t.Rolls.Factor,
		Source: t.Rolls.Source,
		Join: func(_ int, list, more []Item) []Item {
			list = fill(list, more...)
			t.sortFill(list)
			return list
		},
	}
	return p
}

// category is cat as the shared generator's category: the one draw of a
// shop's category and of a death's item list.
func (t Tables) category(cat Category, rnd Rand) shopstock.Category[Item, Item] {
	return shopstock.Category[Item, Item]{
		Candidates: func(shopstock.Source) []Item { return t.Candidates(cat, rnd) },
		Lead:       func(cands []Item, src shopstock.Source) []Item { return t.lead(cat, cands, src) },
		Count:      func(shopstock.Source) int { return int(cat.Draws) },
		Bound:      shopstock.Bound{Failures: func(n int) int { return failuresFactor * n }},
		Again:      shopstock.Bound{Failures: func(n int) int { return failuresFactor * n }},
		Redraw:     func(it Item) bool { return it.Table == Book },
		Redraws:    bookRetries,
		Make:       func(it Item, src shopstock.Source) (Item, bool) { return t.make(it, cat, src) },
		Insert:     fill,
		Finish: func(list []Item, _ shopstock.Source) []Item {
			t.sortFill(list)
			return list
		},
	}
}

// The death item draw's record (R2-ENGINE-940): 100 draws at bound 1.
const (
	deathDraws = 100
	deathBound = 1
)

// DeathItems is the list a death's item draw generates (R2-ENGINE-941): the
// shop draw of one category {least, most, 100 draws, bound 1, mask} on rnd,
// without the mods' stocked items, each entry one unit as the bag holds it.
// An entry with no bag form is a zero item in its place. A nonzero use drops,
// after the draw, each armour, shield, weapon, Magic or Book whose row use word
// holds none of its bits (R2-ENGINE-3970); the draws are the same.
func (t Tables) DeathItems(least, most int32, mask uint32, use uint8, rnd Rand) []sim.ItemInstance {
	cat := Category{Min: least, Max: most, Draws: deathDraws, Bound: deathBound, Mask: mask}
	p := shopstock.Profile[Item, Item]{Repeat: effectRepeat, Categories: []shopstock.Category[Item, Item]{t.category(cat, rnd)}}
	list := shopstock.Generate(p, rnd)[0]
	if use != 0 {
		list = slices.DeleteFunc(slices.Clone(list), func(it Item) bool { return !t.usableBy(it, use) })
	}
	out := make([]sim.ItemInstance, len(list))
	for i, it := range list {
		if unit, ok := t.Instance(it); ok {
			out[i] = unit
		}
	}
	return out
}

// sackKinds are the kinds of a random sack's item classes and the first row of
// each: bare hands, the ring and the amulet never lie in one (R2-ENGINE-6882).
var sackKinds = [...]struct {
	kind  Kind
	first int
}{shopstock.SackWeapon: {Weapon, 2}, shopstock.SackArmour: {Armor, 3}, shopstock.SackShield: {Shield, 1}, shopstock.SackMagic: {Magic, 1}}

// sackPieces admits every class and material.
const sackPieces = 1<<(classShift+classCount) - 1

// SackItem is one item of a random sack (R2-ENGINE-5809): the MagicItems rows
// are the books and the first eight scrolls.
func (t Tables) SackItem(least, most int32, rnd Rand) (sim.ItemInstance, bool) {
	it, ok := shopstock.SackItem(least, most, rnd, func(class shopstock.SackClass) func() (Item, int32) {
		kind, first := sackKinds[class].kind, sackKinds[class].first
		draw := func() Item { return Item{Table: Magic, Row: first + rnd.Intn(shopstock.SackMagicRows)} }
		if kind != Magic {
			if draw = t.sackPiece(kind, first, rnd); draw == nil {
				return nil
			}
		}
		return func() (Item, int32) {
			it := draw()
			it.Count, it.Price = 1, int32(t.Price(it))
			return it, it.Price
		}
	})
	if !ok {
		return sim.ItemInstance{}, false
	}
	return t.Instance(it)
}

// sackPiece draws a piece as the original does: a row, then a class, then a
// material, each again until the row has it, and all three again for Weapon
// rows 13 and 14 (R2-ENGINE-6882). It is nil for a table without a piece. The
// mods' own materials of the row and class stand past the game's.
func (t Tables) sackPiece(kind Kind, first int, rnd Rand) func() Item {
	rows, classes, pieces, fits := map[int]bool{}, map[[2]int]bool{}, map[[3]int]bool{}, false
	refused := func(row int) bool { return kind == Weapon && (row == 13 || row == 14) }
	t.eachPiece(kind, sackPieces, func(row int) bool { return row >= first }, func(it Item) {
		rows[it.Row], classes[[2]int{it.Row, it.Class}], pieces[[3]int{it.Row, it.Class, it.Material}] = true, true, true
		fits = fits || !refused(it.Row)
	})
	if !fits {
		return nil
	}
	until := func(from, n int, has func(int) bool) int {
		for {
			if v := from + rnd.Intn(n); has(v) {
				return v
			}
		}
	}
	return func() Item {
		for {
			row := until(first, t.equipment(kind).Len()-first, func(row int) bool { return rows[row] })
			class := until(0, classCount+1, func(class int) bool { return classes[[2]int{row, class}] })
			own := ownMaterials(t.equipment(kind), row, class)
			at := func(m int) int {
				if m >= materialBits+2 {
					return own[m-materialBits-2]
				}
				return m
			}
			material := at(until(0, materialBits+2+len(own), func(m int) bool { return pieces[[3]int{row, class, at(m)}] }))
			if !refused(row) {
				return Item{Table: kind, Row: row, Class: class, Material: material}
			}
		}
	}
}

// lead preloads a nonempty magic category: books at 2, six potions at 51..100.
func (t Tables) lead(cat Category, cands []Item, src shopstock.Source) []Item {
	if cat.Mask&kindMagic == 0 {
		return nil
	}
	var list []Item
	for _, it := range cands {
		if it.Table == Book {
			it.Count, it.Price = bookQuantity, int32(t.Price(it))
			list = append(list, it)
		}
	}
	for row := potionFirst; row <= potionLast; row++ {
		it := Item{Table: Magic, Row: row, Count: shopstock.PotionStack.Draw(src, 0)}
		it.Price = int32(t.Price(it))
		list = append(list, it)
	}
	return list
}

// make is one drawn unit of it (R2-ENGINE-941). An enchanted category
// enchants it, with bit 28 too only on a rand(100) above 50, and refuses a
// price outside the range, a unit left plain too. A kept unit that stacks
// draws its quantity in stackOf's range.
func (t Tables) make(it Item, cat Category, src shopstock.Source) (Item, bool) {
	checked := cat.Mask&bitEnchanted != 0
	enchant := checked
	if checked && cat.Mask&bitHalfEnchant != 0 {
		enchant = src.Intn(halfEnchantDraw) > halfEnchantPass
	}
	it.Count = 1
	if enchant {
		base := t.enchantBase(it, cat)
		effects, left, ok := t.enchant().Apply(base, src)
		if !ok {
			return it, false
		}
		it.Effects = effects
		it.LoadedWord = it.LoadedWord.WithCapacity(uint16(left)).Settled(uint16(base.Capacity))
	}
	p := t.Price(it)
	it.Price = int32(p)
	if checked && (p < int64(cat.Min) || p > int64(cat.Max)) {
		return it, false
	}
	if k, ok := stackOf(it); ok {
		it.Count = k.Draw(src, cat.Bound)
	}
	return it, true
}

// enchant is the second game's rules for the one enchant (R2-ENGINE-711):
// the group B table, whose columns hold a slot's weights as the first
// game's Magic table does, the spells a cast draws from, each effect's
// points priced on their own, the price cap, and a cast's level within the
// item's level field (R2-ENGINE-265). The value of an ordinary effect, the
// add rule, the weighted cast budget (100x mage, 10x fighter) and the
// effect-repeat rule are the first game's; the repeat is R2-ENGINE-5856.
func (t Tables) enchant() shopstock.Enchant {
	e := shopstock.Enchant{
		CastSpells:     castSpells,
		CastPriceTimes: [2]int64{100, 10},
		Row:            shopstock.SecondItemPrice,
		CastInCapacity: true,
		Repeat:         effectRepeat,
	}
	if t.Magic != nil {
		e.Effects = t.Magic
	}
	if t.Spells != nil {
		e.Spells = t.Spells
	}
	return e
}

// effectRepeat is the effect-repeat rule the enchant applies in both games: a
// repeated kind takes the held entry's place (R2-ENGINE-5856).
const effectRepeat = shopstock.RepeatReplace

// enchantBase is it as the enchant starts it (R2-ENGINE-711): price P, the
// level field as its capacity, the category's maximum as the ceiling, its
// body part as the slot and its row's fighter bit; a weapon no fighter
// wields takes its one cast.
func (t Tables) enchantBase(it Item, cat Category) shopstock.Base {
	fighter := t.fighter(it)
	return shopstock.Base{Price: int32(t.Price(it)), Capacity: int32(t.levelProduct(it)), Ceiling: cat.Max,
		Slot: t.Part(it), Fighter: fighter, Forced: !fighter && it.Table == Weapon, Class: itemClass(it.Table)}
}

// usableBy is whether the item's row parameter 15 holds a bit of use: 1 the
// fighter's, 2 the mage's (R2-ENGINE-3970, R2-ENGINE-4468). A row without
// that column leaves the item in the list.
func (t Tables) usableBy(it Item, use uint8) bool {
	switch it.Table {
	case Armor, Shield, Weapon:
		return param(t.equipment(it.Table), it.Row, colWeaponUse)&int32(use) != 0
	case Magic:
		return param(t.MagicItems, it.Row, colWeaponUse)&int32(use) != 0
	case Book:
		return param(t.Spells, it.Spell, colWeaponUse)&int32(use) != 0
	}
	return true
}

// fighter is whether an equipment row sets the fighter bit, bit 0 of its use
// word (R2-ENGINE-710, R2-ENGINE-711).
func (t Tables) fighter(it Item) bool {
	use := param(t.equipment(it.Table), it.Row, colWeaponUse)
	return use > 0 && use&1 != 0
}

// sortFill supplies the server order that the client permutes among equal
// keys. Magic lists retain draw order where the server's slots are Unknown.
func (t Tables) sortFill(list []Item) {
	for _, it := range list {
		if it.Table == Magic || it.Table == Book {
			return
		}
	}
	shopstock.SortBy(list, func(it Item) []int64 {
		switch it.Table {
		case Armor, Shield, Weapon:
			fighter := int64(1)
			if t.fighter(it) {
				fighter = 0
			}
			return []int64{fighter, int64(it.Row), int64(it.Price)}
		}
		return []int64{1, 0, int64(it.Price)}
	}, true)
}

// stackKey is the item but its quantity and price.
type stackKey struct {
	table                       Kind
	row, class, material, spell int
	effects                     string
}

// Stacking is the second game's stack-key rule (R2-ENGINE-265,
// R2-ENGINE-266): the key is the item but its quantity and price; an equal
// entry takes a stackable item, a quantity-0 placeholder any; no order.
var Stacking = shopstock.Stack[Item, stackKey]{
	Key: func(it Item) stackKey {
		return stackKey{it.Table, it.Row, it.Class, it.Material, it.Spell, fmt.Sprint(it.Effects)}
	},
	Takes: func(entry, it Item) bool { return stackable(it) || entry.Count == 0 },
	Add: func(entry, it Item) Item {
		entry.Count += it.Count
		return entry
	},
}

func insert(list []Item, items ...Item) []Item { return shopstock.Insert(list, Stacking, items...) }
