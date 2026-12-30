package secondshop

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// The hero's bag holds one item instance per unit (R2-ENGINE-403,
// R2-ENGINE-327, R2-ENGINE-414, R2-ENGINE-2670).
const (
	partWeapon   = 1
	partShield   = 2
	partMagic    = 0xe
	bookRow      = 0x80
	tagCastSpell = sim.ItemEffectCast
	tagTeach     = sim.ItemEffectTeach
	typeArmor    = 1
	typeShield   = 1
	typeWeapon   = 2
	typePotion   = 3
	typeScroll   = 4
	typeBook     = 5
)

// bookRowOf is the MagicItems row of the school book that teaches spell: rows
// 1 Air, 2 Water, 3 Fire, 4 Earth and 5 Astral (R2-ENGINE-5199). A spell no
// shop has a book of takes its neighbours' school; 0 is no spell.
func bookRowOf(spell int) int {
	switch {
	case spell < 1 || spell > bookSpells:
		return 0
	case spell <= 4:
		return 3
	case spell <= 9:
		return 2
	case spell <= 15:
		return 1
	case spell <= 19:
		return 4
	}
	return 5
}

// itemID packs material, kind, class and row (R2-ENGINE-2670).
func itemID(material, kind, class, row int) uint16 {
	return uint16((material&0xff)<<12 | (kind&0xff)<<8 | (class&0xff)<<5 | (row & 0xff))
}

type namedCollection interface {
	EntryName(i int) string
}

func (t Tables) magicType(row int) uint8 {
	if t.MagicItems == nil || row < 0 || row >= t.MagicItems.Len() {
		return 0
	}
	named, ok := t.MagicItems.(namedCollection)
	if !ok {
		return 0
	}
	return shopstock.MagicItemKind(named.EntryName(row))
}

// Instance is one unit of it as the bag holds it, or false when the item
// has no ID form: a part outside the equipment range or a row past 5 bits.
func (t Tables) Instance(it Item) (sim.ItemInstance, bool) {
	part := 0
	kind := typeOf(it.Table)
	switch it.Table {
	case Armor:
		part = t.Part(it)
	case Shield:
		part = partShield
	case Weapon:
		if t.Weapons != nil && it.Row >= t.Weapons.Len() {
			return sim.ItemInstance{}, false
		}
		part = partWeapon
	case Magic:
		if t.MagicItems != nil && it.Row >= t.MagicItems.Len() {
			return sim.ItemInstance{}, false
		}
		kind = t.magicType(it.Row)
	}
	return unit(it, part, kind)
}

// unit is Instance over the item's equipment part and type byte. The words
// the item holds, its own capacity among them, go with it.
func unit(it Item, part int, kind uint8) (sim.ItemInstance, bool) {
	out := sim.ItemInstance{Price: it.Price, Kind: kind, LoadedWord: it.LoadedWord}
	switch it.Table {
	case Armor, Shield, Weapon:
		if part < partWeapon || part >= partMagic || it.Row < 0 || it.Row > 0x1f || it.Class < 0 || it.Class > 7 || it.Material < 0 || it.Material > data.OwnMaterial(data.MaxOwnMaterial, 0xf) {
			return sim.ItemInstance{}, false
		}
		out.Code, out.Own = itemID(it.Material, part, it.Class, it.Row), data.OwnNumber(it.Material)
		if !enchantForm(out.Code, it.Effects) {
			return sim.ItemInstance{}, false
		}
		out.Effects = slices.Clone(it.Effects)
	case Magic:
		if it.Row < 0 || it.Row >= bookRow {
			return sim.ItemInstance{}, false
		}
		out.Code = itemID(0, partMagic, 0, it.Row)
	case Book:
		row := bookRowOf(it.Spell)
		if row == 0 {
			return sim.ItemInstance{}, false
		}
		out.Code = itemID(0, partMagic, 0, row)
		out.Effects = []sim.ItemEffect{{Kind: tagTeach, Operand: uint32(it.Spell)}}
	default:
		return sim.ItemInstance{}, false
	}
	return out, true
}

// typeOf is a table's +0x44 type byte (R2-ENGINE-333, R2-ENGINE-2670).
func typeOf(table Kind) uint8 {
	switch table {
	case Armor:
		return typeArmor
	case Shield:
		return typeShield
	case Weapon:
		return typeWeapon
	case Book:
		return typeBook
	}
	return 0
}

// validBagType accepts R2-ENGINE-2670 types and old-save 0 on shields, magic
// and books.
func validBagType(table Kind, kind uint8) bool {
	switch table {
	case Armor:
		return kind == typeArmor
	case Shield:
		return kind == typeShield || kind == 0
	case Weapon:
		return kind == typeWeapon
	case Magic:
		return kind == 0 || kind == typePotion || kind == typeScroll || kind == typeBook
	case Book:
		return kind == typeBook || kind == 0
	}
	return false
}

// itemOf reads the shop item in is, quantity 1 with no price or effect: its
// ID's, or for a school's row the book its first teach effect names.
func itemOf(in sim.ItemInstance) (Item, bool) {
	it, ok := idItem(in.Code)
	if !ok || it.Table != Magic {
		if in.Own != 0 {
			it.Material = data.OwnMaterial(int(in.Own), it.Material)
		}
		return it, ok
	}
	at := slices.IndexFunc(in.Effects, func(e sim.ItemEffect) bool { return e.Kind == tagTeach && e.Mode == 0 })
	if at >= 0 && in.Effects[at].Operand <= bookSpells {
		if spell := int(in.Effects[at].Operand); it.Row != 0 && it.Row == bookRowOf(spell) {
			return Item{Table: Book, Spell: spell, Count: 1}, true
		}
	}
	return it, ok
}

// oldBook reports the ID older saves of this engine give a shop book: row bit
// 7 over the spell, with type 0.
func oldBook(in sim.ItemInstance) bool {
	it, ok := idItem(in.Code)
	return ok && it.Table == Book
}

// idItem reads an item ID as the shop item it names, quantity 1 with no
// price or effect, or false when it names none: a part outside 1..14, or a
// magic item or book with material bits. A row with bit 7 is a book of an
// older save.
func idItem(code uint16) (Item, bool) {
	it := Item{Count: 1}
	switch part := int(code>>8) & 0xf; {
	case part == partMagic && code&bookRow != 0:
		it.Table, it.Spell = Book, int(code&(bookRow-1))
		return it, code>>12 == 0
	case part == partMagic:
		it.Table, it.Row = Magic, int(code&0xff)
		return it, code>>12 == 0
	case part == partWeapon:
		it.Table = Weapon
	case part == partShield:
		it.Table = Shield
	case part > partShield && part < partMagic:
		it.Table = Armor
	default:
		return Item{}, false
	}
	it.Material, it.Class, it.Row = int(code>>12), int(code>>5)&7, int(code)&0x1f
	return it, true
}

// ItemOfID is the shop item an item ID names, quantity 1 with no price or
// effect, or false when the ID names none.
func ItemOfID(code uint16) (Item, bool) { return idItem(code) }

// MagicRow is the magic table row a magic item's ID names, the row an Item
// holds at +0xc (R2-ENGINE-403), or false when the ID names no magic item.
func MagicRow(code uint16) (int, bool) {
	it, ok := idItem(code)
	return it.Row, ok && it.Table == Magic
}

// Unit is a worn item as the bag holds it: the shop item its ID names, at
// its price and, for equipment, with its effects of the enchant's form,
// written by Instance's rule. A
// unit Instance writes is its own Unit, an older save's book takes its
// school's ID; an ID that names no shop item is kept as it is.
func Unit(in sim.ItemInstance) sim.ItemInstance {
	if _, ok := FromInstance(in); ok && !oldBook(in) {
		return in.Clone()
	}
	it, ok := itemOf(in)
	if !ok {
		return in.Clone()
	}
	it.Price = in.Price
	if !signedPrice(it.Table) {
		it.Price = max(0, in.Price)
	}
	if it.Table != Magic && it.Table != Book {
		// An item casts its first spell; a second one is not kept.
		_, _, cast := in.CastSpell()
		effects, _ := data.ItemCode(in.Code).SplitThingMark(in.Effects)
		for _, e := range effects {
			switch {
			case e.Mode != 0 || e.Kind == sim.ItemEffectEmpty || e.Kind == tagTeach:
			case e.Kind != tagCastSpell:
				it.Effects = append(it.Effects, e)
			case cast:
				cast = false
				if shopstock.OperandPower(e.Operand) > 0 {
					it.Effects = append(it.Effects, e)
				}
			}
		}
		it.Effects = append(it.Effects, in.Effects[len(effects):]...)
	}
	kind := typeOf(it.Table)
	if it.Table == Magic && magicPayloadKind(in) != 0 {
		kind = in.Kind
	}
	if out, ok := unit(it, int(in.Code>>8)&0xf, kind); ok {
		out.LoadedWord = in.LoadedWord
		out = out.WithInnMarked(in.InnMarked()).WithHandMark(in.HandMark())
		return out
	}
	return in.Clone()
}

// magicPayloadKind is the bag type of a mission-held magic item whose effects
// are a potion payload or a scroll's spell, else 0.
func magicPayloadKind(in sim.ItemInstance) uint8 {
	switch in.Kind {
	case typePotion:
		probe := in
		probe.Price = 0
		if sim.UsablePotion(probe) {
			return in.Kind
		}
	case typeScroll:
		if _, _, cast := in.CastSpell(); cast {
			return in.Kind
		}
	}
	return 0
}

// MissionUnit is bag unit u as a mission holds it (DIV-4191): the item the
// engine's decoder writes for u's ID, with u's price, and with u's effects
// when it has any. A bought potion or scroll thus takes the type and payload
// one the mission places has. The decoder is the caller's
// (mapload.ItemInstanceFromCode over the install's table), as this package
// reads no install table.
func MissionUnit(u sim.ItemInstance, decode func(code uint16) sim.ItemInstance) sim.ItemInstance {
	out := decode(u.Code)
	out.Code, out.Own, out.Price, out.LoadedWord = u.Code, u.Own, u.Price, u.LoadedWord
	out = out.WithInnMarked(u.InnMarked()).WithHandMark(u.HandMark())
	if len(u.Effects) != 0 {
		out.Effects = slices.Clone(u.Effects)
	}
	if it, ok := FromInstance(u); ok && it.Table == Book {
		out.Kind = u.Kind
	}
	return out
}

// KeptUnit is the bag unit a unit of a hero's pack comes home as, or false
// when the bag would lose part of it. A bag unit comes as it is. Any other
// unit comes as Unit(in) when MissionUnit turns that back into in's ID,
// type, price and effects; the weight and equipment a mission derives from
// the ID do not count. It refuses a unit bound to a saved object or a native
// record, a magic item or book at a price below 0, and one whose effects or
// type the mission form does not reproduce. A potion or scroll with no
// effects, as a save written before the decoder gave a scroll its spell holds
// it, comes as its bag form, which holds none either.
func KeptUnit(in sim.ItemInstance, decode func(code uint16) sim.ItemInstance) (sim.ItemInstance, bool) {
	if in.ObjectID != 0 || in.NativeRecord != nil {
		return sim.ItemInstance{}, false
	}
	out := Unit(in)
	if _, ok := FromInstance(in); ok && oldBook(in) {
		return out, true
	}
	it, ok := FromInstance(out)
	if !ok {
		return sim.ItemInstance{}, false
	}
	back := MissionUnit(out, decode)
	if it.Table == Magic {
		out.Kind = back.Kind
	}
	if it.Table == Magic && len(in.Effects) == 0 && (in.Kind == typePotion || in.Kind == typeScroll) {
		back.Effects = nil
	}
	if sim.SameUnit(back, in, sim.UnitForm) {
		return out, true
	}
	if _, ok := FromInstance(in); ok && (it.Table != Magic || in.Kind == 0) {
		return in.Clone(), true
	}
	return sim.ItemInstance{}, false
}

// signedPrice reports whether table k's price can be below 0: equipment's
// can, by a negative size sum (R2-ENGINE-2337).
func signedPrice(k Kind) bool { return k == Armor || k == Shield || k == Weapon }

// FileBagUnit reports whether a hero piece read from an original save is a bag
// unit: FromInstance's form, except an original shield at type byte 1, which a
// town LOAD keeps in the hero's pack.
func FileBagUnit(in sim.ItemInstance) bool {
	if it, ok := idItem(in.Code); ok && it.Table == Shield && in.Kind == typeShield {
		return false
	}
	_, ok := FromInstance(in)
	return ok
}

// FromInstance reads one bag unit back as a shop item of quantity 1 with the
// words it holds, or false when the instance is not one Instance writes.
func FromInstance(in sim.ItemInstance) (Item, bool) {
	it, ok := itemOf(in)
	if !ok || !validBagType(it.Table, in.Kind) || in.Price < 0 && !signedPrice(it.Table) || in.ObjectID != 0 || in.NativeRecord != nil || in.WeightPresent || in.Weight != 0 || in.SourceEquipment != (sim.SourceEquipment{}) {
		return Item{}, false
	}
	it.Price, it.LoadedWord = in.Price, in.LoadedWord
	switch it.Table {
	case Book:
		return it, oldBook(in) == (in.Kind == 0) && len(in.Effects) == 1 && in.Effects[0] == (sim.ItemEffect{Kind: tagTeach, Operand: uint32(it.Spell)})
	case Magic:
		return it, len(in.Effects) == 0
	}
	if !enchantForm(in.Code, in.Effects) {
		return Item{}, false
	}
	it.Effects = slices.Clone(in.Effects)
	return it, true
}

// enchantForm is whether effects are an equipment unit's in the bag: effects
// of mode 0, one castspell at a level above 0 at most. The enchant gives
// one to three (R2-ENGINE-711); the bag is the Unit's item list and an Item
// holds its whole Effect list (R2-ENGINE-402, R2-ENGINE-403), so a unit a map
// or a mod gave more, such as the Gold Crown 0x46c6's five, is a bag unit too.
func enchantForm(code uint16, effects []sim.ItemEffect) bool {
	effects, _ = data.ItemCode(code).SplitThingMark(effects)
	casts := 0
	for _, e := range effects {
		if e.Kind == tagCastSpell {
			casts++
		}
		if e.Mode != 0 || e.Kind == sim.ItemEffectEmpty || e.Kind == tagTeach || casts > 1 || e.Kind == tagCastSpell && shopstock.OperandHigh(e.Operand) == 0 {
			return false
		}
	}
	return true
}

// Units is it as bag units: Quantity instances of one unit each.
func (t Tables) Units(it Item) ([]sim.ItemInstance, bool) {
	unit, ok := t.Instance(it)
	if !ok || it.Count < 0 {
		return nil, false
	}
	out := make([]sim.ItemInstance, it.Count)
	for i := range out {
		out[i] = unit.Clone()
	}
	return out, true
}

// Stacks is a bag as shop items: units merge into the first equal item by
// Stacking, in the order they first appear. It is false when a unit is
// not one Instance writes.
func Stacks(bag []sim.ItemInstance) ([]Item, bool) {
	out, _, ok := stacks(bag)
	return out, ok
}

// stacks is Stacks with the stack each unit went to.
func stacks(bag []sim.ItemInstance) ([]Item, []int, bool) {
	var out []Item
	at := make([]int, len(bag))
	for k, in := range bag {
		it, ok := FromInstance(in)
		if !ok {
			return nil, nil, false
		}
		at[k] = shopstock.Find(out, Stacking, it)
		if at[k] < 0 {
			at[k] = len(out)
		}
		out = insert(out, it)
	}
	return out, at, true
}

// TakeUnits removes every unit of stack i of bag, as Stacks numbers them,
// and answers the bag left, the units taken and the stack they make.
func TakeUnits(bag []sim.ItemInstance, i int) (left, taken []sim.ItemInstance, stack Item, ok bool) {
	all, at, ok := stacks(bag)
	if !ok || i < 0 || i >= len(all) {
		return bag, nil, Item{}, false
	}
	for k, in := range bag {
		if at[k] == i {
			taken = append(taken, in.Clone())
		} else {
			left = append(left, in.Clone())
		}
	}
	return left, taken, all[i], true
}

// Stocked reads a mod item's code as one unit of a shop item at price, of
// the type byte its table takes, so the item's Table is its category; false
// when the code names no item in the bag's form.
func Stocked(code uint16, price int32) (Item, bool) {
	it, ok := idItem(code)
	if !ok {
		return Item{}, false
	}
	return FromInstance(sim.ItemInstance{Code: code, Kind: typeOf(it.Table), Price: price})
}
