package mapload

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

var effectKinds = map[string]uint8{
	"price": 1, "body": 2, "mind": 3, "reaction": 4, "spirit": 5,
	"health": 6, "healthmax": 7, "healthregeneration": 8,
	"mana": 9, "manamax": 10, "manaregeneration": 11,
	"tohit": 12, "damagemin": 13, "damagemax": 14,
	"defence": 15, "absorbtion": 16, "speed": 17, "rotationspeed": 18,
	"scanrange": 19, "protection0": 20, "protectionfire": 21,
	"protectionwater": 22, "protectionair": 23, "protectionearth": 24,
	"protectionastral": 25, "fighterskill0": 26, "skillblade": 27,
	"skillaxe": 28, "skillbludgeon": 29, "skillpike": 30,
	"skillshooting": 31, "mageskill0": 32, "skillfire": 33,
	"skillwater": 34, "skillair": 35, "skillearth": 36,
	"skillastral": 37, "itemlore": 38, "magiclore": 39,
	"creaturelore": 40, "castspell": 41, "teachspell": 42,
	"damage": 43, "damagefire": 44, "damagewater": 45,
	"damageair": 46, "damageearth": 47, "damageastral": 48,
	"damagebonus": 49,
}

// ParseItemCell separates the first-brace item head from its ordered effect
// tail. Unknown keys, malformed elements and unknown spells reject only their
// own element. A numeric operand whose original CRT result is not established
// is reported instead of being assigned a value this implementation invented.
func ParseItemCell(cell string, table *Table) (head string, effects []sim.ItemEffect, rejected int, err error) {
	open := strings.IndexByte(cell, '{')
	if open < 0 {
		return strings.TrimRightFunc(cell, unicode.IsSpace), nil, 0, nil
	}
	head = strings.TrimRightFunc(cell[:open], unicode.IsSpace)
	tail := cell[open+1:]
	if close := strings.IndexByte(tail, '}'); close >= 0 {
		tail = tail[:close]
	}
	for _, raw := range strings.Split(tail, ",") {
		eq := strings.IndexByte(raw, '=')
		if eq < 0 {
			rejected++
			continue
		}
		kind, ok := effectKinds[strings.ToLower(strings.TrimSpace(raw[:eq]))]
		if !ok || kind == 0 {
			rejected++
			continue
		}
		effect, ok, parseErr := parseItemEffect(kind, raw[eq+1:], table)
		if parseErr != nil {
			return head, effects, rejected, parseErr
		}
		if !ok {
			rejected++
			continue
		}
		effects = append(effects, effect)
	}
	return head, effects, rejected, nil
}

func parseItemEffect(kind uint8, value string, table *Table) (sim.ItemEffect, bool, error) {
	operandText, suffix := value, ""
	if colon := strings.IndexByte(value, ':'); colon >= 0 {
		operandText, suffix = value[:colon], value[colon+1:]
	}
	mode, ticks, err := effectMode(suffix)
	if err != nil {
		return sim.ItemEffect{}, false, err
	}
	effect := sim.ItemEffect{Kind: kind, Mode: mode}
	switch {
	case kind <= 40 || kind == 49:
		n, ok, err := signedDecimalPrefix(operandText)
		if err != nil {
			return effect, false, fmt.Errorf("effect kind %d operand %q: %w", kind, operandText, err)
		}
		if !ok {
			return effect, false, fmt.Errorf("effect kind %d operand %q has an indeterminate original value", kind, operandText)
		}
		if mode == 0 || mode == 8 {
			if n < -1<<31 || n > 1<<31-1 {
				return effect, false, fmt.Errorf("effect kind %d operand %q is outside i32", kind, operandText)
			}
			effect.Operand = uint32(int32(n))
		} else {
			effect.Operand = shopstock.PackOperand(uint16(int16(n)), uint16(ticks))
		}
	case kind == 41:
		spell, ok := SpellIDByToken(table, operandText)
		if !ok {
			return effect, false, nil
		}
		power, err := unsignedPowerPrefix(suffix)
		if err != nil {
			return effect, false, err
		}
		effect.Operand = shopstock.PackCast(uint16(spell), int32(power))
	case kind == 42:
		spell, ok := SpellIDByToken(table, operandText)
		if !ok {
			return effect, false, nil
		}
		effect.Operand = shopstock.PackOperand(uint16(spell), uint16(ticks))
	case kind >= 43 && kind <= 48:
		dash := strings.IndexByte(operandText, '-')
		if dash < 0 {
			return effect, true, nil
		}
		low, lowOK, lowErr := signedDecimalPrefix(operandText[:dash])
		high, highOK, highErr := signedDecimalPrefix(operandText[dash+1:])
		if lowErr != nil || highErr != nil || !lowOK || !highOK {
			return effect, false, fmt.Errorf("effect kind %d range %q has an indeterminate original value", kind, operandText)
		}
		base := uint8(low)
		spread := uint8(high - int64(base))
		effect.Operand = shopstock.PackRange(base, spread, uint16(ticks))
	}
	return effect, true, nil
}

func effectMode(suffix string) (uint8, uint16, error) {
	if suffix == "permanent" || suffix == "" {
		return 0, 0, nil
	}
	if suffix == "singleuse" {
		return 8, 0, nil
	}
	for _, candidate := range []struct {
		name string
		mode uint8
	}{{"charges", 4}, {"duration", 1}, {"continuous", 2}} {
		at := strings.Index(suffix, candidate.name)
		if at < 0 {
			continue
		}
		// One character behind the word is dropped, whatever it is.
		count, ok, err := signedDecimalPrefix(suffix[min(at+len(candidate.name)+1, len(suffix)):])
		if err != nil || !ok {
			return 0, 0, fmt.Errorf("effect mode %q has an indeterminate count", suffix)
		}
		return candidate.mode, uint16(count << 4), nil
	}
	return 0, 0, nil
}

func signedDecimalPrefix(s string) (int64, bool, error) {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	end := 0
	if end < len(s) && (s[end] == '+' || s[end] == '-') {
		end++
	}
	firstDigit := end
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == firstDigit {
		if s == "" {
			return 0, true, nil
		}
		return 0, false, nil
	}
	n, err := strconv.ParseInt(s[:end], 10, 64)
	if err != nil {
		return 0, false, err
	}
	return n, true, nil
}

func unsignedPowerPrefix(s string) (int64, error) {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	end := 0
	if end < len(s) && s[end] == '+' {
		end++
	}
	firstDigit := end
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == firstDigit {
		return 0, nil
	}
	n, err := strconv.ParseInt(s[:end], 10, 16)
	if err != nil {
		return 0, fmt.Errorf("cast power %q is outside i16", s[:end])
	}
	return n, nil
}

func itemPrice(code data.ItemCode, collection data.Collection, table *Table) int32 {
	if table == nil {
		return 0
	}
	price, _ := data.EquipmentPrice(collection, code.D(), code.C(), code.A(), table.Shapes, table.Materials)
	return price
}

func equipmentInstance(code data.ItemCode, effects []sim.ItemEffect, collection data.Collection, table *Table) sim.ItemInstance {
	item := sim.ItemInstance{
		Code: code.Word(), Own: code.Own(), Effects: append([]sim.ItemEffect(nil), effects...),
		Price: itemPrice(code, collection, table),
	}
	item.Kind = equipmentItemKind(code)
	if set, ok := thingPrice(code, effects, table); ok {
		item.Price = set
		return wholeOwnItem(item, table)
	}
	item.Price = storedItemPrice(item.Price, effects, itemClass(code), table)
	return wholeOwnItem(item, table)
}

// CodeOf is the whole code of an item: its word with its own material.
func CodeOf(item sim.ItemInstance) data.ItemCode { return data.WideCode(item.Code, item.Own) }

// wholeOwnItem is an item of a mod's own material with its weight and numbers,
// which no code table of the World holds for it; any other item as it is.
func wholeOwnItem(item sim.ItemInstance, t *Table) sim.ItemInstance {
	if item.Own == 0 {
		return item
	}
	return SourceConstructedItem(item, t)
}

// heldMaterial is c, without an own material no mod of t adds.
func (t *Table) heldMaterial(c data.ItemCode) data.ItemCode {
	if c.Own() != 0 && (t == nil || t.Materials == nil || c.A() >= t.Materials.Len() || t.Materials.EntryName(c.A()) == "") {
		if m, ok := MaterialItem(t, c.Own()); ok && m.MaterialPlace != 0 {
			return c.WithMaterial(m.MaterialPlace)
		}
		return data.ItemCode(c.Word())
	}
	return c
}

// equipmentItemKind is the stored kind of an equipment code: 2 for a weapon, 1
// for a shield or an armour, 0 for any other code.
func equipmentItemKind(code data.ItemCode) uint8 {
	switch code.Family() {
	case data.ItemWeapon:
		return 2
	case data.ItemShield, data.ItemArmour:
		return 1
	}
	return 0
}

// equipmentCollection is the table collection that defines an equipment code's
// row, nil for any other code.
func equipmentCollection(code data.ItemCode, table *Table) data.Collection {
	switch code.Family() {
	case data.ItemWeapon:
		return table.Weapons
	case data.ItemShield:
		return table.Shields
	case data.ItemArmour:
		return table.Armors
	}
	return nil
}

// itemClass is the cast-pricing class of code's equipment part.
func itemClass(code data.ItemCode) shopstock.ItemClass {
	switch code.Family() {
	case data.ItemShield:
		return shopstock.ItemShield
	case data.ItemArmour:
		return shopstock.ItemArmor
	}
	return shopstock.ItemWeapon
}

// itemPriceRow is the effect-price row of the table's edition, the first
// game's for an edition that names none.
func itemPriceRow(table *Table) shopstock.ItemPriceRow {
	if row, ok := shopstock.ItemPriceRows[TableEdition(table).ItemPrices]; ok {
		return row
	}
	return shopstock.FirstItemPrice
}

// storedItemPrice prices base and effects through the shared effect-price rule
// in the row of the table's edition.
func storedItemPrice(base int32, effects []sim.ItemEffect, class shopstock.ItemClass, table *Table) int32 {
	var magic, spells shopstock.Params
	if table != nil {
		if table.Magic != nil {
			magic = table.Magic
		}
		if table.Spells != nil {
			spells = table.Spells
		}
	}
	return int32(shopstock.EffectsPrice(int64(base), effects, class, magic, spells, itemPriceRow(table)))
}

func baseItemPrice(code data.ItemCode, table *Table) (int32, bool) {
	if table == nil {
		return 0, false
	}
	collection := equipmentCollection(code, table)
	if code.Family() == data.ItemCarried {
		row := int(uint8(code)) // ITEM-CODE-029: class 14 uses the whole low byte.
		if table.MagicItems == nil || row <= 0 || row >= table.MagicItems.Len() {
			return 0, false
		}
		params := table.MagicItems.EntryParams(row)
		if len(params) == 0 {
			return 0, false
		}
		return params[0], true
	}
	if table.Shapes == nil || table.Materials == nil {
		return 0, false
	}
	return data.EquipmentPrice(collection, code.D(), code.C(), code.A(), table.Shapes, table.Materials)
}

// SpellBookCost reads the one installed Spells cell used as a readable
// book's stored value. A missing row or a row too short to carry slot 21 is
// not a zero-price book: it is an incomplete table and reports no answer.
func SpellBookCost(spell uint16, table *Table) (int32, bool) {
	if table == nil || table.Spells == nil || spell == 0 || int(spell) >= table.Spells.Len() {
		return 0, false
	}
	params := table.Spells.EntryParams(int(spell))
	if len(params) <= 21 {
		return 0, false
	}
	return params[21], true
}

// RepriceItemInstance recomputes an item's stored value from its live base row
// and complete ordered effect list. An incomplete table preserves the stored
// value instead of replacing it with a guessed zero.
func RepriceItemInstance(item sim.ItemInstance, table *Table) int32 {
	if set, ok := thingPrice(CodeOf(item), item.Effects, table); ok {
		return set
	}
	if item.Kind == 5 {
		if len(item.Effects) == 0 {
			return 0
		}
		price, ok := SpellBookCost(shopstock.OperandLow(item.Effects[0].Operand), table)
		if !ok {
			return item.Price
		}
		return price
	}
	base, ok := baseItemPrice(CodeOf(item), table)
	if !ok {
		return item.Price
	}
	if item.Kind == 3 || item.Kind == 4 && itemPriceRow(table).RowScrolls {
		return base // ITEM-MAGVAL-090: ordinary MagicItems keep their row value.
	}
	if item.Kind == 4 {
		var value int32
		for _, e := range item.Effects {
			if e.Kind != 41 || table.Spells == nil {
				continue
			}
			id, _ := shopstock.CastSpell(shopstock.OperandLow(e.Operand))
			spell := int(int16(id))
			if spell < 0 || spell >= table.Spells.Len() {
				continue
			}
			params := table.Spells.EntryParams(spell)
			if len(params) <= 20 {
				continue
			}
			term, ok := shopstock.ScrollValue(params[20], shopstock.OperandPower(e.Operand))
			if !ok {
				continue
			}
			value = intmath.Clamp32(int64(value) + term) // ITEM-191, DIV-7073
		}
		if value != 0 {
			return value
		}
		return base
	}
	return storedItemPrice(base, item.Effects, itemClass(CodeOf(item)), table)
}

func itemEquipmentCodes(items [sim.EquipSlots]sim.ItemInstance) (codes [sim.EquipSlots]uint16) {
	for i := range items {
		codes[i] = items[i].Code
	}
	return codes
}

func itemInstanceCodes(items []sim.ItemInstance) []uint16 {
	if len(items) == 0 {
		return nil
	}
	codes := make([]uint16, len(items))
	for i := range items {
		codes[i] = items[i].Code
	}
	return codes
}

func itemEquipmentEmpty(items [sim.EquipSlots]sim.ItemInstance) bool {
	for _, item := range items {
		if !item.Empty() {
			return false
		}
	}
	return true
}

func cloneItemInstances(items []sim.ItemInstance) []sim.ItemInstance {
	if len(items) == 0 {
		return nil
	}
	out := make([]sim.ItemInstance, len(items))
	for i := range items {
		out[i] = items[i].Clone()
	}
	return out
}

func cloneItemEquipment(items [sim.EquipSlots]sim.ItemInstance) (out [sim.EquipSlots]sim.ItemInstance) {
	for i := range items {
		out[i] = items[i].Clone()
	}
	return out
}

// armourRowCode is code c with the place its Armors row states: the class of
// an authored code chooses only what is made, and the place where an armour is
// worn and its picture are the row's (ITEM-PICT-051, ITEM-ARMSLOT-031). A row
// that states no armour place leaves c.
func armourRowCode(c data.ItemCode, table *Table) data.ItemCode {
	if shapes, materials, armors, ok := table.armorItems(); ok {
		if a, err := data.ArmorFromCode(c, shapes, materials, armors); err == nil && a.Code.Family() == data.ItemArmour {
			return a.Code
		}
	}
	return c
}

// ItemInstanceFromCode constructs the complete base object named by a packed
// code. Equipment price uses its shape/material scale; class 14 uses its signed
// MagicItems value and name-derived kind. A thing's face makes the thing.
func ItemInstanceFromCode(code uint16, table *Table) sim.ItemInstance {
	return MakeItem(data.ItemCode(code), table)
}

// MakeItem is ItemInstanceFromCode for a whole code. An own material no loaded
// mod has leaves the item of its base.
func MakeItem(c data.ItemCode, table *Table) sim.ItemInstance {
	c = table.heldMaterial(c)
	if table != nil {
		if x, ok := table.Mods.Things.Faced(c); ok {
			return equipmentInstance(x.Code, x.Effects, equipmentCollection(x.Code, table), table)
		}
	}
	c = armourRowCode(c, table)
	item := sim.PlainItem(c.Word())
	item.Own = c.Own()
	item.Kind = equipmentItemKind(c)
	if table == nil {
		return item
	}
	if c.Family().Equipment() {
		item.Price = itemPrice(c, equipmentCollection(c, table), table)
		return wholeOwnItem(item, table)
	}
	row := int(uint8(c))
	if c.Family() != data.ItemCarried || table.MagicItems == nil || row <= 0 || row >= table.MagicItems.Len() {
		return item
	}
	name := table.MagicItems.EntryName(row)
	if kind := shopstock.MagicItemKind(name); kind != 0 {
		item.Kind = kind
	}
	params := table.MagicItems.EntryParams(row)
	if len(params) > 0 {
		item.Price = params[0]
	}
	if item.Kind == 3 || item.Kind == 4 {
		// The installed Effects string owns a potion's payload and a
		// scroll's spell (R2-ENGINE-711). Reuse the ordered item grammar; an
		// indeterminate operand leaves this item unusable instead of
		// constructing a partly applied one.
		values := table.MagicItems.EntryStrings(row)
		if len(values) > 0 {
			_, effects, rejected, err := ParseItemCell("{"+values[0]+"}", table)
			if err == nil && rejected == 0 {
				item.Effects = effects
			}
		}
	}
	return item
}

// completePotion is item with the effects its code's row gives a potion where
// it states none, as the second game's draws hold it, so that it joins the
// potions of that row (DIV-369). An unstated price is the row's too.
func completePotion(item sim.ItemInstance, table *Table) sim.ItemInstance {
	if len(item.Effects) != 0 {
		return item
	}
	if full := ItemInstanceFromCode(item.Code, table); full.Kind == 3 {
		item.Kind, item.Effects = full.Kind, full.Effects
		item.TakeStatedPrice(full.Price)
	}
	return item
}

func resolveWeaponCell(cell string, table *Table) (data.Weapon, sim.ItemInstance, error) {
	head, code, effects, err := itemHead(cell, table)
	if err != nil {
		return data.Weapon{}, sim.ItemInstance{}, err
	}
	shapes, materials, weapons, ok := table.items()
	if !ok {
		return data.Weapon{}, sim.ItemInstance{}, fmt.Errorf("item table is incomplete")
	}
	var w data.Weapon
	if code != 0 {
		w, err = data.WeaponFromCode(code, shapes, materials, weapons)
	} else {
		w, err = data.ResolveWeapon(head, shapes, materials, weapons)
	}
	if err != nil {
		return data.Weapon{}, sim.ItemInstance{}, err
	}
	if name, power, _ := ItemWeaponSpell(sim.ItemInstance{Effects: effects}, table); name != "" {
		w.SpellName, w.SpellPower = name, power
	}
	return w, sourceWeaponItem(equipmentInstance(w.Code, effects, table.Weapons, table), w, table), nil
}

func resolveShieldCell(cell string, table *Table) (data.Shield, sim.ItemInstance, error) {
	head, code, effects, err := itemHead(cell, table)
	if err != nil {
		return data.Shield{}, sim.ItemInstance{}, err
	}
	shapes, materials, shields, ok := table.shieldItems()
	if !ok {
		return data.Shield{}, sim.ItemInstance{}, fmt.Errorf("shield table is incomplete")
	}
	var s data.Shield
	if code != 0 {
		s, err = data.ShieldFromCode(code, shapes, materials, shields)
	} else {
		s, err = data.ResolveShield(head, shapes, materials, shields)
	}
	if err != nil {
		return data.Shield{}, sim.ItemInstance{}, err
	}
	return s, sourceDefenceItem(equipmentInstance(s.Code, effects, table.Shields, table), sim.SourceShield, 0, s.Defence, s.Absorption, s.Weight), nil
}

func resolveArmorCell(cell string, table *Table) (data.Armor, sim.ItemInstance, error) {
	head, code, effects, err := itemHead(cell, table)
	if err != nil {
		return data.Armor{}, sim.ItemInstance{}, err
	}
	shapes, materials, armors, ok := table.armorItems()
	if !ok {
		return data.Armor{}, sim.ItemInstance{}, fmt.Errorf("armor table is incomplete")
	}
	var a data.Armor
	if code != 0 {
		a, err = data.ArmorFromCode(code, shapes, materials, armors)
	} else {
		a, err = data.ResolveArmor(head, shapes, materials, armors)
	}
	if err != nil {
		return data.Armor{}, sim.ItemInstance{}, err
	}
	return a, sourceDefenceItem(equipmentInstance(a.Code, effects, table.Armors, table), sim.SourceArmor, uint8(a.Slot), a.Defence, a.Absorption, a.Weight), nil
}

// MagicItemRowHolds reports that code is a carried item whose table row name,
// English in every install, holds one of words. It is a rule's test, not a
// name to show.
func MagicItemRowHolds(t *Table, code data.ItemCode, words ...string) bool {
	row := int(uint8(code))
	if code.Family() != data.ItemCarried || t == nil || t.MagicItems == nil || row >= t.MagicItems.Len() {
		return false
	}
	name := t.MagicItems.EntryName(row)
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(name, w) })
}
