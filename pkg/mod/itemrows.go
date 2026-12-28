package mod

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/locale"
)

// ItemKind is the table of the items file an added row is read from.
type ItemKind uint8

const (
	ItemArmour ItemKind = iota // [[item]]: armour or shield
	ItemWeapon
	ItemTreasure
	ItemMaterial
	ItemThing // [[thing]]: a finished thing, one tier and material of a row
)

// MaxCastPower is the most power a [[thing]]'s spell has: the item panel and
// the character file hold one byte of it.
const MaxCastPower = 255
const MaxCastChance = 100

// itemKind is what the reader knows of one kind; strict refuses an empty
// string.
type itemKind struct {
	table    string
	required []string
	blank    ItemRow
	keyed    bool
	strict   bool
	keyWord  string
	field    func(r *ItemRow, p tomlPair, str func() (string, error), bad func(int, string, string, ...any) error) error
	check    func(r ItemRow, bad func(int, string, string, ...any) error) error
}

var itemKinds = [...]itemKind{
	ItemArmour: {table: "item", required: []string{"key", "name", "slot", "stand-in"}, blank: ItemRow{Suit: SuitAny},
		keyed: true, keyWord: "item key", field: (*ItemRow).armourField},
	ItemWeapon: {table: "weapon", required: []string{"key", "name", "base"},
		keyed: true, strict: true, keyWord: "key", field: (*ItemRow).weaponField},
	ItemTreasure: {table: "treasure", required: []string{"key", "name", "price", "sprite"},
		keyed: true, strict: true, keyWord: "key", field: (*ItemRow).treasureField},
	ItemMaterial: {table: "material", required: []string{"item", "tier", "material", "allow"},
		strict: true, field: (*ItemRow).materialField, check: forbiddenMaterial},
	ItemThing: {table: "thing", required: []string{"key", "name", "base", "tier", "material"},
		keyed: true, strict: true, keyWord: "key", field: (*ItemRow).thingField, check: thingSpell},
}

func (r *ItemRow) thingField(p tomlPair, str func() (string, error), bad func(int, string, string, ...any) error) error {
	var err error
	num := func(most int64) int32 {
		switch {
		case p.val.kind != tomlInt:
			err = bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
		case p.val.num < 1 || p.val.num > most:
			err = bad(p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, 1, most)
		}
		return int32(p.val.num)
	}
	switch p.key {
	case "base":
		r.BaseLine = p.line
		r.Base, err = str()
	case "tier":
		r.Tier, err = str()
	case "material":
		r.Material, err = str()
	case "bonus":
		r.BonusLine = p.line
		r.Bonus, err = str()
	case "spell":
		r.SpellLine = p.line
		r.Spell, err = str()
	case "power":
		r.Power = num(MaxCastPower)
	case "chance":
		r.Chance = num(MaxCastChance)
	case "price":
		r.Price = num(maxItemPrice)
	case "number":
		r.Place = num(ThingNumbers)
	default:
		return bad(p.line, "unknownkeys", "unknown key %q in [[%s]] (keys: %s)", p.key, "thing", "key, name, base, tier, material, bonus, spell, power, chance, price, number, sprite, doll_mfighter, doll_mmage, doll_ffighter, doll_fmage")
	}
	return err
}

// thingSpell refuses a spell without its power, and a power or a chance
// without a spell.
func thingSpell(r ItemRow, bad func(int, string, string, ...any) error) error {
	if r.Spell != "" && r.Power == 0 || r.Spell == "" && (r.Power != 0 || r.Chance != 0) {
		return bad(r.Line, "thingspell", "a spell needs its power, and power and chance need a spell")
	}
	return nil
}

func itemKindOf(table string) (ItemKind, bool) {
	for k, s := range itemKinds {
		if s.table == table {
			return ItemKind(k), true
		}
	}
	return 0, false
}

// Table is the items file's table of the kind.
func (k ItemKind) Table() string { return itemKinds[k].table }

// Keyed reports that a row of the kind has a key of its own.
func (k ItemKind) Keyed() bool { return itemKinds[k].keyed }

// Of is the rows of kind k, in load order.
func (d ItemData) Of(k ItemKind) []ItemRow {
	var out []ItemRow
	for _, r := range d.Rows {
		if r.Kind == k {
			out = append(out, r)
		}
	}
	return out
}

// Find is the place in Rows of the row of kind k keyed key, or -1.
func (d ItemData) Find(k ItemKind, key string) int {
	return slices.IndexFunc(d.Rows, func(r ItemRow) bool { return r.Kind == k && r.Key == key })
}

// Nth is the place in Rows of the n-th row of kind k from 0, or -1.
func (d ItemData) Nth(k ItemKind, n int) int {
	for i, r := range d.Rows {
		if r.Kind != k {
			continue
		}
		if n == 0 {
			return i
		}
		n--
	}
	return -1
}

func (r *ItemRow) materialField(p tomlPair, str func() (string, error), bad func(int, string, string, ...any) error) error {
	var err error
	switch p.key {
	case "item":
		r.Item, err = str()
	case "tier":
		r.Tier, err = str()
	case "material":
		r.Material, err = str()
	case "allow":
		if p.val.kind != tomlBool {
			err = bad(p.line, "mustbool", "%s must be true or false, not %s", "allow", p.val.kind)
		}
		r.Allow, r.AllowLine = p.val.flag, p.line
	case "shop":
		if p.val.kind != tomlBool {
			err = bad(p.line, "mustbool", "%s must be true or false, not %s", "shop", p.val.kind)
		}
		r.NoShop, r.ShopLine = !p.val.flag, p.line
	default:
		i := slices.IndexFunc(PairNumberKeys, func(k PairNumberKey) bool { return k.Key == p.key })
		if i < 0 {
			return bad(p.line, "unknownkeys", "unknown key %q in [[%s]] (keys: %s)", p.key, "material", "item, tier, material, allow, sprite, name, shop, doll_mfighter, doll_mmage, doll_ffighter, doll_fmage, "+pairNumberNames())
		}
		switch {
		case p.val.kind != tomlInt:
			err = bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
		case p.val.num < 0 || p.val.num > PairNumberKeys[i].Max:
			err = bad(p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, 0, PairNumberKeys[i].Max)
		default:
			r.Numbers = append(r.Numbers, PairNumber{Key: p.key, Value: int32(p.val.num), Line: p.line})
		}
	}
	return err
}

func pairNumberNames() string {
	names := make([]string, len(PairNumberKeys))
	for i, k := range PairNumberKeys {
		names[i] = k.Key
	}
	return strings.Join(names, ", ")
}

func forbiddenMaterial(r ItemRow, bad func(int, string, string, ...any) error) error {
	if !r.Allow && (r.Sprite != "" || r.NameKey != "" || r.Doll != [4]string{}) {
		return bad(r.AllowLine, "forbiddenmaterial", "a forbidden material takes no sprite, no doll layer and no name")
	}
	if !r.Allow && (len(r.Numbers) > 0 || r.NoShop) {
		return bad(r.AllowLine, "forbiddenmaterial", "a forbidden material takes no numbers and no shop")
	}
	return nil
}

func (r *ItemRow) weaponField(p tomlPair, str func() (string, error), bad func(int, string, string, ...any) error) error {
	if p.key == "base" {
		var err error
		r.BaseLine = p.line
		r.Base, err = str()
		return err
	}
	if p.key == "shop" {
		if p.val.kind != tomlBool {
			return bad(p.line, "mustbool", "%s must be true or false, not %s", "shop", p.val.kind)
		}
		r.NoShop, r.ShopLine = !p.val.flag, p.line
		return nil
	}
	if p.key == "tiers" || p.key == "materials" {
		list, err := weaponList(p, bad)
		if err != nil {
			return err
		}
		if p.key == "tiers" {
			r.Tiers, r.TiersLine = list, p.line
		} else {
			r.Materials, r.MaterialsLine = list, p.line
		}
		return nil
	}
	i := weaponParamIndex(p.key)
	if i < 0 {
		return bad(p.line, "weaponparam", "%q is not a weapon parameter a mod may set (keys: key, name, base, sprite, shop, tiers, materials, %s); every other parameter keeps the base row's value", p.key, weaponParamKeys())
	}
	v, err := weaponParamValue(WeaponParams[i], p, bad)
	r.Params = append(r.Params, v)
	return err
}

// weaponList reads tiers or materials: a non-empty list of unique non-blank
// strings.
func weaponList(p tomlPair, bad func(int, string, string, ...any) error) ([]string, error) {
	if p.val.kind != tomlArray {
		return nil, bad(p.line, "muststrarr", "%s must be a list of strings, not %s", p.key, p.val.kind)
	}
	if len(p.val.list) == 0 {
		return nil, bad(p.line, "nonempty", "%s must not be empty", p.key)
	}
	var out []string
	seen := map[string]bool{}
	for _, v := range p.val.list {
		if v.kind != tomlString {
			return nil, bad(p.line, "holdsnotstr", "%s must hold strings only, not %s", p.key, v.kind)
		}
		if strings.TrimSpace(v.str) == "" {
			return nil, bad(p.line, "weapon.entryempty", "%s holds a blank entry", p.key)
		}
		if seen[v.str] {
			return nil, bad(p.line, "weapon.entrytwice", "%s names %q twice", p.key, v.str)
		}
		seen[v.str] = true
		out = append(out, v.str)
	}
	return out, nil
}

// weaponParamValue is the value pair p gives parameter wp: an integer within
// its bounds, or one of its words; another value is refused at p's line.
func weaponParamValue(wp WeaponParam, p tomlPair, bad func(int, string, string, ...any) error) (WeaponParamValue, error) {
	out := WeaponParamValue{WeaponParam: wp, Line: p.line}
	switch {
	case wp.Flag:
		if p.val.kind != tomlBool {
			return out, bad(p.line, "mustbool", "%s must be true or false, not %s", p.key, p.val.kind)
		}
		out.Value = wp.Words[0].Value
		if p.val.flag {
			out.Value = wp.Words[1].Value
		}
	case wp.Words != nil:
		var words []string
		for _, w := range wp.Words {
			words = append(words, w.Word)
		}
		i := slices.IndexFunc(wp.Words, func(w WeaponWord) bool { return p.val.kind == tomlString && w.Word == p.val.str })
		if i < 0 {
			shown := p.val.kind.String()
			if p.val.kind == tomlString {
				shown = fmt.Sprintf("%q", p.val.str)
			}
			return out, bad(p.line, "choice", "%s is %s; use %s", p.key, shown, strings.Join(words, ", "))
		}
		out.Value = wp.Words[i].Value
	case p.val.kind != tomlInt:
		return out, bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
	case p.val.num < wp.Min || p.val.num > wp.Max:
		return out, bad(p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, wp.Min, wp.Max)
	default:
		out.Value = int32(p.val.num)
	}
	return out, nil
}

func (r *ItemRow) treasureField(p tomlPair, _ func() (string, error), bad func(int, string, string, ...any) error) error {
	switch {
	case p.key != "price":
		return bad(p.line, "unknownkeys", "unknown key %q in [[%s]] (keys: %s)", p.key, "treasure", "key, name, price, sprite")
	case p.val.kind != tomlInt:
		return bad(p.line, "mustint", "%s must be an integer, not %s", "price", p.val.kind)
	case p.val.num < 1 || p.val.num > maxItemPrice:
		return bad(p.line, "range", "%s is %d; use %d to %d", "price", p.val.num, 1, maxItemPrice)
	}
	r.Price = int32(p.val.num)
	return nil
}

// WeaponParam is one parameter of a weapon row a mod may set: its key, its
// column in the row and the bounds of its value, or the words it is written
// with. A flag's words are false and true, written bare.
type WeaponParam struct {
	Key      string
	Column   int
	Min, Max int64
	Words    []WeaponWord
	Flag     bool
}

// WeaponWord is a word a parameter is written with and the value it stores.
type WeaponWord struct {
	Word  string
	Value int32
}

// WeaponParams lists the weapon row parameters a mod may set. Each column's
// meaning is a pinned claim: price SHOP-103, weight ITEM-SCALE-017, the
// damage pair ITEM-DMGCOL-018, to-hit and defence ITEM-SCALE-017, range
// ITEM-221; the kind (the skill a melee kind trains, 11 and 12 the fire and
// water arms), swing, rest and two hands (2, which takes the shield off)
// ITEM-WEAPCOL-021; for whom ITEM-220. Every other column keeps the base
// row's value.
var WeaponParams = []WeaponParam{
	{Key: "price", Column: 2, Min: 0, Max: maxItemPrice},
	{Key: "weight", Column: 3, Min: 0, Max: maxItemWeight},
	{Key: "damage-min", Column: 6, Min: 0, Max: maxItemNumber},
	{Key: "damage-max", Column: 7, Min: 0, Max: maxItemNumber},
	{Key: "to-hit", Column: 8, Min: 0, Max: maxItemNumber},
	{Key: "defence", Column: 9, Min: 0, Max: maxItemNumber},
	{Key: "range", Column: 11, Min: 1, Max: 255},
	{Key: "kind", Column: 5, Words: []WeaponWord{{"blade", 1}, {"axe", 2}, {"bludgeon", 3}, {"pike", 4}, {"shooting", 5}, {"fire", 11}, {"water", 12}}},
	{Key: "two-handed", Column: 14, Flag: true, Words: []WeaponWord{{"false", -1}, {"true", 2}}},
	{Key: "for", Column: 15, Words: []WeaponWord{{"any", SuitAny}, {"fighter", SuitFighter}, {"mage", SuitMage}}},
	{Key: "swing", Column: 12, Min: 1, Max: 255},
	{Key: "rest", Column: 13, Min: 1, Max: 255},
}

// Text is the value as the items file writes it: its word, bare for a flag
// and quoted otherwise, or its number.
func (v WeaponParamValue) Text() string {
	for _, w := range v.Words {
		if w.Value == v.Value && v.Flag {
			return w.Word
		}
		if w.Value == v.Value {
			q, _ := writeString(w.Word)
			return q
		}
	}
	return strconv.Itoa(int(v.Value))
}

// ChangeParams are the parameters a [[change]] of a shipped row sets as a
// weapon row does: every weapon parameter but price, weight and defence,
// whose change keys are the item's own. Only for applies to an armour or
// shield row.
func ChangeParams() []WeaponParam {
	return slices.DeleteFunc(slices.Clone(WeaponParams), func(p WeaponParam) bool {
		return p.Key == "price" || p.Key == "weight" || p.Key == "defence"
	})
}

// WeaponParamValue is one parameter a weapon row sets, with its line.
type WeaponParamValue struct {
	WeaponParam
	Value int32
	Line  int
}

func weaponParamKeys() string {
	keys := make([]string, len(WeaponParams))
	for i, p := range WeaponParams {
		keys[i] = p.Key
	}
	return strings.Join(keys, ", ")
}

func weaponParamIndex(key string) int {
	for i, p := range WeaponParams {
		if p.Key == key {
			return i
		}
	}
	return -1
}

// itemText is the shown name a text key gives, refused when the key is absent
// or its text is not 1 to maxItemNameRunes characters.
func itemText(file string, line int, key string, text func(string) (string, bool), lang string) (string, error) {
	return itemTextUpTo(file, line, key, text, lang, maxItemNameRunes)
}

func itemTextUpTo(file string, line int, key string, text func(string) (string, bool), lang string, most int) (string, error) {
	name, ok := text(key)
	if !ok {
		return "", badAt(file, line, "textabsent", "text key %q is not in %s (nor in %s)", key, StringsFile(lang), StringsFile(locale.Other(lang)))
	}
	if n := utf8.RuneCountInString(name); n == 0 || n > most {
		return "", badAt(file, line, "item.namelength", "the text of %q has %d characters; an item name has 1 to %d", key, n, most)
	}
	return name, nil
}
