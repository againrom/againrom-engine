package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// thingBase is the row a thing's base names in the item tables as the mods
// leave them, where an added row's name is its key.
func thingBase(r mod.ItemRow, t *mapload.Table) (*itemClass, int, error) {
	var found *itemClass
	row := 0
	for _, c := range []*itemClass{
		{name: "armour", base: t.Armors, shop: data.ArmorShopClass}, {name: "shield", base: t.Shields, shop: data.ShieldShopClass},
		{name: "weapon", base: t.Weapons, shop: data.WeaponShopClass},
	} {
		if n := c.lookup(r.Base); n != 0 {
			if found != nil {
				return nil, 0, itemFileError(r.Mod, r.File, r.BaseLine, "base %q names a row in more than one item table", r.Base)
			}
			found, row = c, n
		}
	}
	if found == nil {
		return nil, 0, itemFileError(r.Mod, r.File, r.BaseLine, "base %q is neither a row of the armour, shield or weapon table nor the key of an armour, shield or weapon row a loaded mod adds", r.Base)
	}
	return found, row, nil
}

// thingCode is the item code of a thing: its one tier and material of its
// base row.
func thingCode(r mod.ItemRow, t *mapload.Table) (data.ItemCode, *itemClass, error) {
	bad := func(line int, format string, args ...any) (data.ItemCode, *itemClass, error) {
		return 0, nil, itemFileError(r.Mod, r.File, line, format, args...)
	}
	class, row, err := thingBase(r, t)
	if err != nil {
		return 0, nil, err
	}
	shape := scaleIndex(t.Shapes, r.Tier, data.ShopShapes)
	if shape < 0 {
		return bad(r.Line, "tier %q is not one of %s", r.Tier, scaleNames(t.Shapes, data.ShopShapes))
	}
	material := materialPlace(t.Materials, r.Material)
	if material < 0 {
		return bad(r.Line, "material %q is not one of %s", r.Material, materialNames(t.Materials))
	}
	params := class.base.EntryParams(row)
	code := data.ComposeItemCode(material, class.shop(params), shape, row)
	own, items := false, mapload.RowItems(t, class.base.EntryName(row))
	for _, it := range items {
		if it.Treasure {
			continue
		}
		if own = it.ItemCode() == code || slices.Contains(data.OwnMaterialsOf(class.base, row, shape), material); own {
			break
		}
	}
	if !own && len(items) != 0 || class.name == "weapon" && t.HeldPairMissing(code) {
		return bad(r.Line, "base %q has no item of tier %q and material %q; a [[material]] row with allow = true gives it one. There is: %s", r.Base, r.Tier, r.Material,
			thingPairsThere(t, class, row, shape))
	}
	if class.name == "weapon" {
		var mask [data.ShopShapes]uint16
		mask[shape] = 1 << uint(data.BaseMaterial(material))
		if err := checkWeaponDamage(r.Mod, r.File, r.Line, "thing "+strconv.Quote(r.Key), nil, params, mask, t); err != nil {
			return 0, nil, err
		}
	}
	return code, class, nil
}

// thingPairs are the pairs row has: the mods' items of it, else its masks'.
func thingPairs(t *mapload.Table, class *itemClass, row int) [][2]int {
	var out [][2]int
	for _, it := range mapload.RowItems(t, class.base.EntryName(row)) {
		if !it.Treasure {
			c := it.ItemCode()
			out = append(out, [2]int{c.C(), c.A()})
		}
	}
	if len(out) == 0 {
		for shape, material := range data.RowPairs(class.base, row) {
			out = append(out, [2]int{shape, material})
		}
	}
	return out
}

// thingPairsThere names the materials of tier shape, else the tiers.
func thingPairsThere(t *mapload.Table, class *itemClass, row, shape int) string {
	var materials, tiers []string
	for _, p := range thingPairs(t, class, row) {
		if tier := t.Shapes.EntryName(p[0]); !slices.Contains(tiers, tier) {
			tiers = append(tiers, tier)
		}
		if name := t.Materials.EntryName(p[1]); p[0] == shape && !slices.Contains(materials, name) {
			materials = append(materials, name)
		}
	}
	if len(materials) == 0 {
		return "the tiers " + strings.Join(tiers, ", ")
	}
	return t.Shapes.EntryName(shape) + " " + strings.Join(materials, ", ")
}

// thingPairWarnings warns of a thing its base row has no item of.
func thingPairWarnings(t *mapload.Table, d mod.ItemData) (warnings mod.Warnings) {
	for _, r := range d.Rows {
		if t == nil || r.Kind != mod.ItemThing {
			continue
		}
		class, row, err := thingBase(r, t)
		if err != nil {
			continue
		}
		shape, material := scaleIndex(t.Shapes, r.Tier, data.ShopShapes), materialPlace(t.Materials, r.Material)
		pairs := thingPairs(t, class, row)
		if shape < 0 || material < 0 || len(pairs) == 0 || slices.Contains(pairs, [2]int{shape, material}) ||
			slices.Contains(data.OwnMaterialsOf(class.base, row, shape), material) {
			continue
		}
		there := thingPairsThere(t, class, row, shape)
		warnings = append(warnings, mod.Refuse("editor.mod.warn.thingpair",
			itemFileError(r.Mod, r.File, r.Line, "base %q has no item of tier %q and material %q. There is: %s", r.Base, r.Tier, r.Material, there),
			r.File, r.Line, r.Base, r.Tier, r.Material, there))
	}
	return warnings
}

// buildThings makes the things of rows, in load order, over the tables of t
// the mods' other item rows already changed. A thing's name goes into names
// under its face; the pictures it is shown with are returned. holds reports
// that the install or a mod holds the icon of a code.
func buildThings(rows []mod.ItemRow, t *mapload.Table, names data.ItemNames, pictures map[string][]byte,
	shown func(modID, file string, line int, name string) (string, error), holds func(data.ItemCode) bool) (*mapload.Things, []pairPicture, error) {
	if len(rows) == 0 {
		return nil, nil, nil
	}
	things := &mapload.Things{}
	var pics []pairPicture
	free := func(c data.ItemCode) bool {
		_, named := names[c]
		return !named && !holds(c)
	}
	for _, r := range rows {
		code, class, err := thingCode(r, t)
		if err != nil {
			return nil, nil, err
		}
		if r.Spell != "" && class.name != "weapon" {
			return nil, nil, itemFileError(r.Mod, r.File, r.SpellLine, "%s %q casts no spell; a spell goes on a weapon", class.name, r.Base)
		}
		// The spell and the bonuses are read apart, so that a refusal names the
		// line of the one it refuses.
		effects, err := mapload.ThingEffects("", r.Spell, int(r.Power), int(r.Chance), t)
		if err != nil {
			return nil, nil, itemFileError(r.Mod, r.File, r.SpellLine, "%v", err)
		}
		bonuses, err := mapload.ThingEffects(r.Bonus, "", 0, 0, t)
		if err != nil {
			return nil, nil, itemFileError(r.Mod, r.File, r.BonusLine, "%v", err)
		}
		effects = append(effects, bonuses...)
		name, err := shown(r.Mod, r.File, r.NameLine, r.Name)
		if err != nil {
			return nil, nil, err
		}
		x, err := things.Add(mapload.Thing{Mod: r.Mod, Key: r.Key, Code: code, Effects: effects, Price: r.Price, Name: name}, int(r.Place), free)
		if err != nil {
			return nil, nil, itemFileError(r.Mod, r.File, r.Line, "thing %q: %v", r.Key, err)
		}
		names[x.Face] = name
		if len(effects) == 0 && r.Price != 0 {
			// A thing with no magic is every item of its pair, so its price is
			// the pair's own, which each reader of a price asks.
			table := map[string]*data.Collection{"armour": &t.Armors, "shield": &t.Shields, "weapon": &t.Weapons}[class.name]
			*table = data.WithPairPrice(*table, code.D(), data.PairKey{Shape: code.C(), Material: code.A()}, r.Price)
		}
		p := pairPicture{src: mod.Source{Mod: r.Mod, File: r.File, Line: r.Line}, what: fmt.Sprintf("thing %q", r.Key),
			code: x.Face, from: []data.ItemCode{code}, sheets: append([]data.ItemCode{code}, class.pairCodes(code.D())...)}
		if r.Sprite != "" {
			if p.icon, err = modItemSprite(r.Mod, r.File, r.SpriteLine, r.Dir, r.Sprite, pictures); err != nil {
				return nil, nil, err
			}
		}
		if p.doll, err = modItemDolls(r, pictures, p.doll); err != nil {
			return nil, nil, err
		}
		pics = append(pics, p)
	}
	return things, pics, nil
}
