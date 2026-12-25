package mod

import (
	"fmt"
	"slices"
	"strings"
)

// RowGear is what a mission row gives one character to wear and carry, the
// same for a party member and an adjust entry: Weapon and Shield name the
// weapon and shield cells of a person's row and Armour his eight armour
// cells in order; Wear names items the game sorts into those cells and he
// wears over what the cells give him; Pack items go into his pack. A nil
// cell, a nil Armour and an empty list set nothing; an empty name is an
// empty cell.
type RowGear struct {
	Weapon *string
	Shield *string
	Armour []string
	Pack   []string `json:",omitempty"`
	Wear   []string `json:",omitempty"`
}

// GearKeys are the keys of a row's gear, in the order the mission file
// writes them.
var GearKeys = []string{"weapon", "shield", "armour", "pack", "wear"}

// readGear reads key of a party member or an adjust entry into g; false
// for a key that is no gear key. A refusal names the key.
func readGear(g *RowGear, key string, v tomlValue) (bool, error) {
	switch key {
	case "weapon", "shield":
		if v.kind != tomlString {
			return true, refuseWords("muststr", "%s must be a string, not %s", key, v.kind)
		}
		s := v.str
		if key == "weapon" {
			g.Weapon = &s
		} else {
			g.Shield = &s
		}
	case "armour":
		if v.kind != tomlArray {
			return true, refuseWords("armourarr", "armour must be an array of item names, not %s", v.kind)
		}
		if len(v.list) > maxGuestArmour {
			return true, refuseWords("armourmax", "armour names %d items; a row holds %d", len(v.list), maxGuestArmour)
		}
		g.Armour = []string{}
		for _, a := range v.list {
			if a.kind != tomlString {
				return true, refuseWords("armourstr", "armour holds %s; use item names as strings", a.kind)
			}
			g.Armour = append(g.Armour, a.str)
		}
	case "pack", "wear":
		items, err := adjustItems(v)
		if err != nil {
			return true, refuseWords("field", "%s: %v", key, err)
		}
		if key == "pack" {
			g.Pack = items
		} else {
			g.Wear = items
		}
	default:
		return false, nil
	}
	return true, nil
}

// fields are the gear's key = value pairs as the mission file writes them
// in table; str quotes a string under the field name it is checked by.
func (g RowGear) fields(table string, str func(field, s string) string) ([]string, error) {
	var out []string
	for _, c := range []struct {
		key   string
		value *string
	}{{"weapon", g.Weapon}, {"shield", g.Shield}} {
		if c.value != nil {
			out = append(out, c.key+" = "+str(table+"."+c.key, *c.value))
		}
	}
	for _, l := range []struct {
		key   string
		items []string
	}{{"armour", g.Armour}, {"pack", g.Pack}, {"wear", g.Wear}} {
		if l.items == nil || l.key != "armour" && len(l.items) == 0 {
			continue
		}
		q, err := writeStringList(l.items)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s.%s: %w", table, l.key, err), err, table+"."+l.key)
		}
		out = append(out, l.key+" = "+q)
	}
	return out, nil
}

// Names are the item names g gives, the empty cells left out.
func (g RowGear) Names() []string {
	var out []string
	for _, c := range []*string{g.Weapon, g.Shield} {
		if c != nil {
			out = append(out, *c)
		}
	}
	out = append(append(append(out, g.Armour...), g.Wear...), g.Pack...)
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

// NamesMaterial reports that one of names is an item of the material a mod
// adds under key, which stands as a word of its own in an item's name.
func NamesMaterial(names []string, key string) bool {
	return slices.ContainsFunc(names, func(s string) bool { return slices.Contains(strings.Fields(s), key) })
}

// Clone is g with its own cells and lists.
func (g RowGear) Clone() RowGear {
	for _, p := range []**string{&g.Weapon, &g.Shield} {
		if *p != nil {
			v := **p
			*p = &v
		}
	}
	if g.Armour != nil {
		g.Armour = append([]string{}, g.Armour...)
	}
	g.Pack, g.Wear = slices.Clone(g.Pack), slices.Clone(g.Wear)
	return g
}
