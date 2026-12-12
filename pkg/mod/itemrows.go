package mod

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"againrom/pkg/locale"
)

// ItemMaterial allows or forbids one material for one tier of an armour,
// shield or weapon row: one bit of the row's five material masks
// (DAT-MATMASK-020). Item names the row as the item tables spell it, or the
// key of a weapon row a mod adds; Tier and Material are the names of the
// shape and material rows.
type ItemMaterial struct {
	Mod  string
	File string
	Line int
	// Dir is the mod's folder or RES file, set by the loader that read the file.
	Dir string

	Item     string
	Tier     string
	Material string
	Allow    bool
	// AllowLine is the line that sets allow.
	AllowLine int
	// Sprite is the PNG of the pair's inventory picture, relative to the mod
	// folder; empty when the install or the added row's base gives one.
	Sprite     string
	SpriteLine int
	// NameKey is the text key of the pair's shown name and Name its text; both
	// empty when the pair shows the name the item tables give it.
	NameKey  string
	Name     string
	NameLine int
}

// WeaponParam is one parameter of a weapon row a mod may set: its key, its
// column in the row and the bounds of its value.
type WeaponParam struct {
	Key      string
	Column   int
	Min, Max int64
}

// WeaponParams lists the weapon row parameters a mod may set. Each column's
// meaning is a pinned claim: price SHOP-103, weight ITEM-SCALE-017, the
// damage pair ITEM-DMGCOL-018, to-hit and defence ITEM-SCALE-017, range
// ITEM-221. Every other column keeps the base row's value.
var WeaponParams = []WeaponParam{
	{Key: "price", Column: 2, Min: 0, Max: maxItemPrice},
	{Key: "weight", Column: 3, Min: 0, Max: maxItemWeight},
	{Key: "damage-min", Column: 6, Min: 0, Max: 255},
	{Key: "damage-max", Column: 7, Min: 0, Max: 255},
	{Key: "to-hit", Column: 8, Min: 0, Max: 255},
	{Key: "defence", Column: 9, Min: 0, Max: 255},
	{Key: "range", Column: 11, Min: 1, Max: 255},
}

// WeaponParamValue is one parameter a weapon row sets, with its line.
type WeaponParamValue struct {
	WeaponParam
	Value int32
	Line  int
}

// WeaponRow is a weapon row a mod adds: a copy of the shipped row Base names,
// with the parameters it sets.
type WeaponRow struct {
	Mod  string
	File string
	Line int
	// Dir is the mod's folder or RES file, set by the loader that read the file.
	Dir string

	Key      string
	NameKey  string
	Name     string
	NameLine int
	Base     string
	BaseLine int
	Params   []WeaponParamValue
	// Sprite is the PNG of the row's inventory picture for every material and
	// tier; empty when each pair shows the base row's picture of that pair.
	Sprite     string
	SpriteLine int
}

// TreasureRow is a sell-only item a mod adds: a name, a price and an
// inventory picture. It is never worn or used, and no shop sells it.
type TreasureRow struct {
	Mod  string
	File string
	Line int
	// Dir is the mod's folder or RES file, set by the loader that read the file.
	Dir string

	Key      string
	NameKey  string
	Name     string
	NameLine int
	// Price is the value of one unit; a shop buys it for half, rounded up.
	Price int32
	// Sprite is the PNG of the inventory picture, relative to the mod folder.
	Sprite     string
	SpriteLine int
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
	name, ok := text(key)
	if !ok {
		return "", &ItemFileError{File: file, Line: line, Msg: fmt.Sprintf("text key %q is not in %s (nor in %s)", key, StringsFile(lang), StringsFile(locale.Fallback))}
	}
	if n := utf8.RuneCountInString(name); n == 0 || n > maxItemNameRunes {
		return "", &ItemFileError{File: file, Line: line, Msg: fmt.Sprintf("the text of %q has %d characters; an item name has 1 to %d", key, n, maxItemNameRunes)}
	}
	return name, nil
}
