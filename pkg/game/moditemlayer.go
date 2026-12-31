package game

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/vfs"
)

// itemRecordKind names an item record in a refusal and an override.
const itemRecordKind = "item"

// itemPair is one (tier, material) bit of a row's masks: the shape index and
// the material index.
type itemPair struct{ shape, material int }

// itemRecord is one record of the items layer step: a shipped armour, shield
// or weapon row, an armour or shield item a mod adds, or a weapon row a mod
// adds as a copy of a shipped one.
type itemRecord struct {
	key   string
	class *itemClass
	// row is the shipped row; zero for an added row until it takes one.
	row    int
	params []int32
	masks  [data.ShopShapes]uint16
	// added is the row a mod adds: an armour or shield item, a weapon row
	// copying the shipped row baseRow, or a treasure, which takes a row of
	// the carried items' table.
	added   *mod.ItemRow
	baseRow int
	// pairs are the [[material]] records that allow a pair, for its picture
	// and its shown name.
	pairs map[itemPair]mod.ItemRow
	// said is what a [[material]] record says of each pair of a mod's own
	// material, which no mask holds.
	said map[itemPair]bool
	// by is the last record of a mod that changed the masks or the damage of
	// a shipped weapon row; its zero value marks a row no mod touched there.
	by mod.Source
}

// adds reports that the record is an added row of kind k.
func (rec itemRecord) adds(k mod.ItemKind) bool { return rec.added != nil && rec.added.Kind == k }

// shippedItemKey is the layer key of a shipped row. An added key holds no
// space, so the two never meet.
func shippedItemKey(c *itemClass, name string) string { return c.name + " " + name }

// itemLayer0 is the shipped rows of the three tables, each keyed by its table
// and its name; a name a table holds twice keys its first row, the one a
// change by name reaches.
func itemLayer0(classes []*itemClass) []itemRecord {
	var out []itemRecord
	for _, c := range classes {
		for row := 1; row < c.base.Len(); row++ {
			name := c.base.EntryName(row)
			key := shippedItemKey(c, name)
			if c.lookup(name) != row {
				continue
			}
			out = append(out, itemRecord{key: key, class: c, row: row,
				params: slices.Clone(c.base.EntryParams(row)), masks: data.ItemMasks(maskTable(c.base), row)})
		}
	}
	return out
}

// itemModOrder is the load order of the mods that declare items: the order
// the loader read them in, else the order their records first appear.
func itemModOrder(items mod.ItemData) []string {
	var order []string
	seen := map[string]bool{}
	add := func(m string) {
		if !seen[m] {
			seen[m] = true
			order = append(order, m)
		}
	}
	for _, m := range items.Mods {
		add(m)
	}
	for _, k := range addedKinds {
		for _, r := range items.Of(k) {
			add(r.Mod)
		}
	}
	for _, c := range items.Changes {
		add(c.Mod)
	}
	for _, m := range items.Of(mod.ItemMaterial) {
		add(m.Mod)
	}
	return order
}

// addedKinds are the keyed kinds in the order the layer takes them.
var addedKinds = []mod.ItemKind{mod.ItemArmour, mod.ItemWeapon, mod.ItemTreasure, mod.ItemThing}

// holdWeaponRow is the one rule of which pairs an added weapon row held to
// tiers or materials has: the pairs of the base masks whose tier and material
// it names, a list left out not limiting. A mod's own material stands where
// its base material stands and is held only by its own name, so said states
// each of them. A named tier or material that takes part in no pair of the
// base row is refused.
func holdWeaponRow(base [data.ShopShapes]uint16, r mod.ItemRow, t *mapload.Table) (masks [data.ShopShapes]uint16, said map[itemPair]bool, err error) {
	if len(r.Tiers) == 0 && len(r.Materials) == 0 || t == nil || t.Shapes == nil || t.Materials == nil {
		return base, nil, nil
	}
	bad := func(line int, format string, args ...any) error {
		return itemFileError(r.Mod, r.File, line, "weapon row %q: "+format, append([]any{r.Key}, args...)...)
	}
	var tiers, materials, pool []int
	for _, name := range r.Tiers {
		shape := scaleIndex(t.Shapes, name, data.ShopShapes)
		if shape < 0 {
			return base, nil, bad(r.TiersLine, "tiers: tier %q is not one of %s", name, scaleNames(t.Shapes, data.ShopShapes))
		}
		tiers = append(tiers, shape)
	}
	if len(r.Tiers) == 0 {
		for shape := range data.ShopShapes {
			tiers = append(tiers, shape)
		}
	}
	keep := uint16(1<<data.ShopMaterials - 1)
	if len(r.Materials) != 0 {
		keep = 0
	}
	for _, name := range r.Materials {
		place := materialPlace(t.Materials, name)
		if place < 0 {
			return base, nil, bad(r.MaterialsLine, "materials: material %q is not one of %s", name, materialNames(t.Materials))
		}
		materials = append(materials, place)
		if place < data.ShopMaterials {
			keep |= 1 << uint(place)
		}
	}
	if pool = materials; len(pool) == 0 {
		for material := range data.ShopMaterials {
			pool = append(pool, material)
		}
	}
	has := func(shape, material int) bool { return base[shape]&(1<<uint(data.BaseMaterial(material))) != 0 }
	for i, name := range r.Tiers {
		if !slices.ContainsFunc(pool, func(m int) bool { return has(tiers[i], m) }) {
			return base, nil, bad(r.TiersLine, "tiers: the base row has no pair of tier %q among the materials", name)
		}
	}
	for i, name := range r.Materials {
		if !slices.ContainsFunc(tiers, func(shape int) bool { return has(shape, materials[i]) }) {
			return base, nil, bad(r.MaterialsLine, "materials: the base row has no pair of material %q among the tiers", name)
		}
	}
	for _, shape := range tiers {
		masks[shape] = base[shape] & keep
	}
	if len(materials) != 0 {
		said = map[itemPair]bool{}
		for material := range data.Materials(t.Materials) {
			for shape := range data.ShopShapes {
				if data.OwnNumber(material) != 0 {
					said[itemPair{shape, material}] = slices.Contains(materials, material) && slices.Contains(tiers, shape) && has(shape, material)
				}
			}
		}
	}
	return masks, said, nil
}

// itemPatches turns the mods' item records into layer patches, mod by mod in
// load order and, within a mod, added items, added weapon rows, changes, then
// materials. A record that names no row it may reach is refused here.
func itemPatches(items mod.ItemData, classes []*itemClass, t *mapload.Table) ([]mod.Patch[string, itemRecord], error) {
	armors, shields, weapons := classes[0], classes[1], classes[2]
	var patches []mod.Patch[string, itemRecord]
	// added is the mod that first added each key, so far in load order;
	// own are the kinds of the added armour and weapon rows among them.
	added := map[string]string{}
	own := map[string]mod.ItemKind{}
	for _, id := range itemModOrder(items) {
		for _, k := range addedKinds {
			for _, r := range items.Of(k) {
				if r.Mod != id {
					continue
				}
				made := itemRecord{key: r.Key, added: &r}
				switch k {
				case mod.ItemArmour:
					made.class = armors
					if r.SlotNo == 2 {
						made.class = shields
					}
				case mod.ItemWeapon:
					base := weapons.lookup(r.Base)
					if base == 0 {
						return nil, itemFileError(r.Mod, r.File, r.BaseLine, "base %q: the weapon table has no row named %q", r.Base, r.Base)
					}
					masks, said, err := holdWeaponRow(data.ItemMasks(maskTable(weapons.base), base), r, t)
					if err != nil {
						return nil, err
					}
					made.params = withParams(weapons.base.EntryParams(base), r.Params)
					made.class, made.masks, made.said, made.baseRow = weapons, masks, said, base
				}
				patches = append(patches, mod.Patch[string, itemRecord]{Source: mod.Source{Mod: r.Mod, File: r.File, Line: r.Line}, Key: r.Key,
					Fields: []mod.PatchField{{Name: "row", Line: r.Line}},
					Apply: func(rec *itemRecord) {
						*rec = made
						rec.params = slices.Clone(made.params)
					}})
				if _, ok := added[r.Key]; !ok {
					added[r.Key] = r.Mod
				}
				if k == mod.ItemTreasure || k == mod.ItemThing {
					delete(own, r.Key)
				} else {
					own[r.Key] = k
				}
			}
		}
		for _, c := range items.Changes {
			if c.Mod != id {
				continue
			}
			if _, own := added[c.Item]; own {
				if c.Defence != nil || c.Absorption != nil || c.Weight != nil || c.Price != nil || len(c.Params) != 0 || c.Off == nil {
					return nil, itemFileError(c.Mod, c.File, c.Line, "%q is a row a mod adds; a change of it sets off only, its numbers are in its own row", c.Item)
				}
				patches = append(patches, mod.Patch[string, itemRecord]{Source: mod.Source{Mod: c.Mod, File: c.File, Line: c.Line}, Key: c.Item,
					Fields: []mod.PatchField{{Name: mod.OffField, Line: c.Line}}, Off: *c.Off})
				continue
			}
			p, err := itemChangePatch(c, classes, t)
			if err != nil {
				return nil, err
			}
			patches = append(patches, p)
		}
		for _, m := range items.Of(mod.ItemMaterial) {
			if m.Mod != id {
				continue
			}
			p, err := itemMaterialPatch(m, classes, t, own)
			if err != nil {
				return nil, err
			}
			patches = append(patches, p)
		}
	}
	return patches, nil
}

// itemRowKey is the layer key of the shipped row a change or a material
// names, refusing a name no table or more than one table holds.
func itemRowKey(modID, file string, line int, name string, classes []*itemClass) (string, *itemClass, error) {
	var found *itemClass
	var key string
	for _, cl := range classes {
		if row := cl.lookup(name); row != 0 {
			if found != nil {
				return "", nil, itemFileError(modID, file, line, "%q names a row in more than one item table", name)
			}
			found = cl
			key = shippedItemKey(cl, cl.base.EntryName(row))
		}
	}
	if found == nil {
		return "", nil, itemFileError(modID, file, line, "no row named %q in the armour, shield or weapon table", name)
	}
	return key, found, nil
}

// itemChangePatch is a change of a shipped row: one field per number it sets,
// and off when it switches the row.
func itemChangePatch(c mod.ItemChange, classes []*itemClass, t *mapload.Table) (mod.Patch[string, itemRecord], error) {
	key, cl, err := itemRowKey(c.Mod, c.File, c.Line, c.Item, classes)
	if err != nil {
		return mod.Patch[string, itemRecord]{}, err
	}
	if cl.name == "weapon" && (c.Defence != nil || c.Absorption != nil) {
		return mod.Patch[string, itemRecord]{}, itemFileError(c.Mod, c.File, c.Line, "%q is a weapon; a change sets its price, weight and %s, not defence or absorption", c.Item, changeParamKeys())
	}
	for _, p := range c.Params {
		if cl.name != "weapon" && p.Key != "for" {
			return mod.Patch[string, itemRecord]{}, itemFileError(c.Mod, c.File, p.Line, "%q is an item of the %s table; %s is a weapon's key, and a change sets its defence, absorption, weight, price and for", c.Item, cl.name, p.Key)
		}
	}
	if cl.name == "weapon" {
		row := cl.lookup(c.Item)
		params := withParams(cl.base.EntryParams(row), c.Params)
		if err := checkWeaponDamage(c.Mod, c.File, c.Line, "weapon row "+strconv.Quote(c.Item), c.Params, params, data.ItemMasks(maskTable(cl.base), row), t); err != nil {
			return mod.Patch[string, itemRecord]{}, err
		}
	}
	type set struct {
		field string
		a     data.ItemAttr
		v     int32
	}
	var sets []set
	var fields []mod.PatchField
	for _, s := range []struct {
		field string
		a     data.ItemAttr
		v     *int32
	}{{"price", data.AttrPrice, c.Price}, {"weight", data.AttrWeight, c.Weight}, {"defence", data.AttrDefence, c.Defence}, {"absorption", data.AttrAbsorption, c.Absorption}} {
		if s.v != nil {
			sets = append(sets, set{s.field, s.a, *s.v})
			fields = append(fields, mod.PatchField{Name: s.field, Line: c.Line})
		}
	}
	for _, p := range c.Params {
		fields = append(fields, mod.PatchField{Name: p.Key, Line: p.Line})
	}
	off := false
	if c.Off != nil {
		off = *c.Off
		fields = append(fields, mod.PatchField{Name: mod.OffField, Line: c.Line})
	}
	return mod.Patch[string, itemRecord]{Source: mod.Source{Mod: c.Mod, File: c.File, Line: c.Line}, Key: key, Fields: fields, Off: off,
		Apply: func(rec *itemRecord) {
			for _, s := range sets {
				rec.params = data.WithReferenceColumn(rec.params, t.Shapes, t.Materials, s.a, s.v)
			}
			rec.params = withParams(rec.params, c.Params)
			for _, p := range c.Params {
				if p.Key == "damage-min" || p.Key == "damage-max" {
					rec.by = mod.Source{Mod: c.Mod, File: c.File, Line: p.Line}
				}
			}
		}}, nil
}

// withParams is a copy of the row parameters p with each value of params in
// its column; a short row is widened with the empty cell.
func withParams(p []int32, params []mod.WeaponParamValue) []int32 {
	out := slices.Clone(p)
	for _, v := range params {
		for len(out) <= v.Column {
			out = append(out, -1)
		}
		out[v.Column] = v.Value
	}
	return out
}

// changeParamKeys are the keys of mod.ChangeParams, for a refusal.
func changeParamKeys() string {
	var keys []string
	for _, p := range mod.ChangeParams() {
		keys = append(keys, p.Key)
	}
	return strings.Join(keys, ", ")
}

// itemMaterialPatch is one mask bit of a shipped row or of an armour, shield
// or weapon row a mod loaded so far adds: the field "<tier> <material>". The
// reference pair of an added armour or shield row is the row's own item,
// which no material record sets.
func itemMaterialPatch(m mod.ItemRow, classes []*itemClass, t *mapload.Table, own map[string]mod.ItemKind) (mod.Patch[string, itemRecord], error) {
	bad := func(line int, format string, args ...any) error {
		return itemFileError(m.Mod, m.File, line, format, args...)
	}
	key := m.Item
	kind, added := own[m.Item]
	weapon := kind == mod.ItemWeapon
	if !added {
		var err error
		var class *itemClass
		if key, class, err = itemRowKey(m.Mod, m.File, m.Line, m.Item, classes); err != nil {
			return mod.Patch[string, itemRecord]{}, bad(m.Line, "%q is neither a row of the armour, shield or weapon table nor the key of an armour, shield or weapon row this mod or one it loads after adds", m.Item)
		}
		weapon = class.name == "weapon"
	}
	for _, n := range m.Numbers {
		for _, k := range mod.PairNumberKeys {
			if k.Key == n.Key && (k.Weapon && !weapon || k.Armour && weapon) {
				return mod.Patch[string, itemRecord]{}, bad(n.Line, "%s is not a number of %s", n.Key, map[bool]string{true: "a weapon pair", false: "an armour or shield pair"}[weapon])
			}
		}
	}
	shape := scaleIndex(t.Shapes, m.Tier, data.ShopShapes)
	if shape < 0 {
		return mod.Patch[string, itemRecord]{}, bad(m.Line, "tier %q is not one of %s", m.Tier, scaleNames(t.Shapes, data.ShopShapes))
	}
	material := materialPlace(t.Materials, m.Material)
	if material < 0 {
		return mod.Patch[string, itemRecord]{}, bad(m.Line, "material %q is not one of %s", m.Material, materialNames(t.Materials))
	}
	if added && kind == mod.ItemArmour && shape == data.ModItemShape && material == data.ModItemMaterial {
		return mod.Patch[string, itemRecord]{}, bad(m.Line, "tier %q material %q of %q is the item the row itself makes; a [[change]] with off switches it", m.Tier, m.Material, m.Item)
	}
	pair := itemPair{shape, material}
	return mod.Patch[string, itemRecord]{Source: mod.Source{Mod: m.Mod, File: m.File, Line: m.Line}, Key: key,
		Fields: []mod.PatchField{{Name: t.Shapes.EntryName(shape) + " " + t.Materials.EntryName(material), Line: m.AllowLine}},
		Apply: func(rec *itemRecord) {
			var bit uint16
			if material < data.ShopMaterials {
				bit = 1 << uint(material)
			} else {
				rec.said = maps.Clone(rec.said)
				if rec.said == nil {
					rec.said = map[itemPair]bool{}
				}
				rec.said[pair] = m.Allow
			}
			pairs := make(map[itemPair]mod.ItemRow, len(rec.pairs)+1)
			for k, v := range rec.pairs {
				pairs[k] = v
			}
			if m.Allow {
				rec.masks[shape] |= bit
				pairs[pair] = m
			} else {
				rec.masks[shape] &^= bit
				delete(pairs, pair)
			}
			rec.pairs = pairs
			rec.by = mod.Source{Mod: m.Mod, File: m.File, Line: m.Line}
		}}, nil
}

// checkPairDamage refuses a pair whose own damage-min is above its damage-max.
func checkPairDamage(pairs map[itemPair]mod.ItemRow) error {
	for _, m := range pairs {
		lo, okLo := m.Number("damage-min")
		hi, okHi := m.Number("damage-max")
		if okLo && okHi && lo > hi {
			return itemFileError(m.Mod, m.File, m.Line, "damage-min %d is above damage-max %d", lo, hi)
		}
	}
	return nil
}

// pairNumbersOf is the numbers a [[material]] row states for its pair.
func pairNumbersOf(m mod.ItemRow) data.PairNumbers {
	n := data.PairNumbers{NoShop: m.NoShop}
	for _, v := range m.Numbers {
		val := v.Value
		for key, dst := range map[string]**int32{"price": &n.Price, "weight": &n.Weight, "defence": &n.Defence, "absorption": &n.Absorption,
			"mana": &n.ManaCap, "damage-min": &n.DamageMin, "damage-max": &n.DamageMax, "to-hit": &n.ToHit} {
			if key == v.Key {
				*dst = &val
			}
		}
	}
	return n
}

// pairNumberTable is the numbers of the pairs that state any, or nil.
func pairNumberTable(pairs map[itemPair]mod.ItemRow) map[data.PairKey]data.PairNumbers {
	var out map[data.PairKey]data.PairNumbers
	for k, m := range pairs {
		if n := pairNumbersOf(m); !n.Empty() {
			if out == nil {
				out = map[data.PairKey]data.PairNumbers{}
			}
			out[data.PairKey{Shape: k.shape, Material: k.material}] = n
		}
	}
	return out
}

// shopless is pairs with every pair of the row, those of the mods' own
// materials among them, kept out of the shops.
func shopless(pairs map[data.PairKey]data.PairNumbers, own [data.CodeShapes][]int) map[data.PairKey]data.PairNumbers {
	out := make(map[data.PairKey]data.PairNumbers, data.ShopShapes*data.ShopMaterials)
	keep := func(shape, material int) {
		k := data.PairKey{Shape: shape, Material: material}
		n := pairs[k]
		n.NoShop = true
		out[k] = n
	}
	for shape := range data.ShopShapes {
		for material := range data.ShopMaterials {
			keep(shape, material)
		}
	}
	for shape, materials := range own {
		for _, material := range materials {
			keep(shape, material)
		}
	}
	return out
}

// scaleIndex is the index of the entry of s named name among its first n
// entries, or -1.
func scaleIndex(s data.ScaleTable, name string, n int) int {
	for i := 0; i < s.Len() && i < n; i++ {
		if data.SameName(s.EntryName(i), name) {
			return i
		}
	}
	return -1
}

// checkWeaponDamage refuses a weapon row a mod adds or changes, named row,
// whose damage-min exceeds its damage-max, or, for a fire or water weapon,
// whose scaled base or spread leaves 0..255 on an allowed pair: the second
// component has bytes only. set are the parameters the record sets.
func checkWeaponDamage(modID, file string, line int, row string, set []mod.WeaponParamValue, params []int32, masks [data.ShopShapes]uint16, t *mapload.Table) error {
	if len(params) <= 7 {
		return nil
	}
	lo, hi := params[6], params[7]
	for _, p := range set {
		if p.Key == "damage-min" || p.Key == "damage-max" {
			line = p.Line
		}
	}
	if lo > hi {
		return itemFileError(modID, file, line, "%s: damage-min is %d and damage-max is %d; damage-min must not exceed damage-max", row, lo, hi)
	}
	// The row is judged by the install's factors; what a mod's own factor does
	// to it is refused at the factor (settleFactors).
	install := &mapload.Table{Shapes: data.InstallScale(t.Shapes), Materials: data.InstallScale(t.Materials)}
	for shape := 0; shape < data.ShopShapes && shape < t.Shapes.Len(); shape++ {
		for material := 0; material < data.ShopMaterials && material < t.Materials.Len(); material++ {
			if masks[shape]&(1<<uint(material)) == 0 {
				continue
			}
			if base, spread, fits := byteDamage(params, install, shape, material); !fits {
				return itemFileError(modID, file, line, "%s: damage-min %d and damage-max %d scale to base %d and spread %d at tier %q material %q; both must stay within 0..255",
					row, lo, hi, base, spread, t.Shapes.EntryName(shape), t.Materials.EntryName(material))
			}
		}
	}
	return nil
}

// byteDamage is the damage of a weapon row at tier shape and material; fits is
// false for a fire or water weapon whose damage leaves the byte the game keeps
// each half in.
func byteDamage(params []int32, t *mapload.Table, shape, material int) (base, spread int32, fits bool) {
	if len(params) <= 7 || params[5] != 11 && params[5] != 12 {
		return 0, 0, true
	}
	base, spread = data.WeaponDamageScaled(t.Shapes, t.Materials, shape, material, params[6], params[7])
	return base, spread, base >= 0 && base <= 255 && spread >= 0 && spread <= 255
}

// pairPicture is the inventory picture of one pair a mod allows: the sprite
// the mod gives, else the install's icon of the code itself, else the
// first icon of from: the same pair of the shipped row an added weapon row
// copies, or the pairs an own material borrows from. A pair with none of them
// is refused at src. Sheets are the
// pairs whose figure sheets the pair is worn with (HERO-APPEAR-051), on each
// figure the first the install holds one of: the copied pair of an added
// weapon row, and the shipped pairs of the row of a pair a mod adds to it.
type pairPicture struct {
	src    mod.Source
	what   string
	code   data.ItemCode
	icon   []byte
	from   []data.ItemCode
	sheets []data.ItemCode
	// doll is the pair's own figure layer on each figure of mod.DollFigures,
	// in the game's sheet format; nil keeps the borrowed layer there.
	doll [4][]byte
}

// pairCodes are the codes of the pairs the table allows its row, by tier and
// then by material.
func (c *itemClass) pairCodes(row int) []data.ItemCode {
	var out []data.ItemCode
	masks := data.ItemMasks(maskTable(c.base), row)
	for shape := 0; shape < data.ShopShapes; shape++ {
		for material := 0; material < data.ShopMaterials; material++ {
			if masks[shape]&(1<<uint(material)) != 0 {
				out = append(out, data.ComposeItemCode(material, c.shop(c.base.EntryParams(row)), shape, row))
			}
		}
	}
	return out
}

// pairPicturesOf names the pairs of rec a mod allows and lists their
// pictures: every pair of bits, and every pair whose [[material]] gives a
// sprite. rowSprite is the sprite of every pair of an added weapon row.
func pairPicturesOf(rec itemRecord, bits [data.ShopShapes]uint16, t *mapload.Table, rowSprite []byte, pictures map[string][]byte,
	shown func(modID, file string, line int, name string) (string, error), names data.ItemNames) ([]pairPicture, error) {
	var out []pairPicture
	var siblings []data.ItemCode
	if rec.added == nil {
		siblings = rec.class.pairCodes(rec.row)
	}
	for shape := 0; shape < data.ShopShapes; shape++ {
		for material := 0; material < data.ShopMaterials; material++ {
			pair, has := rec.pairs[itemPair{shape, material}]
			newBit := bits[shape]&(1<<uint(material)) != 0
			if !newBit && !has {
				continue
			}
			code := data.ComposeItemCode(material, rec.class.shop(rec.params), shape, rec.row)
			p := pairPicture{code: code, icon: rowSprite,
				what: fmt.Sprintf("%s row %q tier %q material %q", rec.class.name, rowName(rec), t.Shapes.EntryName(shape), t.Materials.EntryName(material))}
			if rec.adds(mod.ItemWeapon) {
				p.src = mod.Source{Mod: rec.added.Mod, File: rec.added.File, Line: rec.added.Line}
				p.from = []data.ItemCode{data.ComposeItemCode(material, rec.class.shop(rec.params), shape, rec.baseRow)}
				p.sheets = p.from
			} else if newBit {
				p.sheets = siblings
			}
			if has {
				p.src = mod.Source{Mod: pair.Mod, File: pair.File, Line: pair.Line}
				if pair.Name != "" {
					name, err := shown(pair.Mod, pair.File, pair.NameLine, pair.Name)
					if err != nil {
						return nil, err
					}
					names[code] = name
				}
				if pair.Sprite != "" {
					icon, err := modItemSprite(pair.Mod, pair.File, pair.SpriteLine, pair.Dir, pair.Sprite, pictures)
					if err != nil {
						return nil, err
					}
					p.icon = icon
				}
				var err error
				if p.doll, err = modItemDolls(pair, pictures, p.doll); err != nil {
					return nil, err
				}
			}
			if newBit || p.icon != nil || slices.ContainsFunc(p.doll[:], func(b []byte) bool { return b != nil }) {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// rowName is the name a mod spells a record's row with.
func rowName(rec itemRecord) string {
	if rec.adds(mod.ItemWeapon) || rec.adds(mod.ItemArmour) {
		return rec.key
	}
	return rec.class.base.EntryName(rec.row)
}

// modItemSprite is the inventory picture a mod's PNG gives, in the game's
// icon format. A path pictures holds is read from there, not from dir.
func modItemSprite(modID, file string, line int, dir, rel string, pictures map[string][]byte) ([]byte, error) {
	return modItemPicture(modID, file, line, "sprite", dir, rel, pictures, modIconSprite)
}

// modItemDolls is the figure layers row r gives, in the game's sheet format,
// over own: a figure r gives none keeps own's.
func modItemDolls(r mod.ItemRow, pictures map[string][]byte, own [4][]byte) ([4][]byte, error) {
	for i, rel := range r.Doll {
		if rel == "" {
			continue
		}
		sheet, err := modItemPicture(r.Mod, r.File, r.DollLine[i], mod.DollKey(i), r.Dir, rel, pictures, encodeDollSheet)
		if err != nil {
			return own, err
		}
		own[i] = sheet
	}
	return own, nil
}

// modItemPicture reads the PNG of a mod item row's key and makes it the
// game's picture by encode. A path pictures holds is read from there, not
// from dir.
func modItemPicture(modID, file string, line int, key, dir, rel string, pictures map[string][]byte, encode func([]byte) ([]byte, error)) ([]byte, error) {
	clean, err := mod.ItemSprite.Path(rel)
	png, held := pictures[clean]
	if err == nil && !held {
		png, _, err = mod.ItemSprite.ReadIn(dir, rel)
	}
	if err != nil {
		return nil, mod.WithWords(itemFileError(modID, file, line, "%s %q: %v", key, rel, err), err)
	}
	picture, err := encode(png)
	if err != nil {
		return nil, itemFileError(modID, file, line, "%s %q: %v", key, rel, err)
	}
	return picture, nil
}

// servePairPictures serves the pictures of the pairs the mods allow, and
// refuses a pair whose picture neither the mod nor the install gives. A pair
// is worn on each figure with the first of its sheets pairs' figure sheets the
// install holds, the second sheet too where its slot has one.
func servePairPictures(files *modFiles, pictures []pairPicture) error {
	fs := files.fs
	for _, p := range pictures {
		icon := graphicsPrefix + data.ItemIconPath(p.code)
		layers := []func(data.FigureDir, data.ItemCode) string{data.ItemFigureLayerPath}
		if data.HasItemFigureSecondaryLayer(p.code.B()) {
			layers = append(layers, data.ItemFigureSecondaryLayerPath)
		}
		for di, dir := range []data.FigureDir{data.FigureDirManFighter, data.FigureDirManMage, data.FigureDirWomanFighter, data.FigureDirWomanMage} {
			for li, layer := range layers {
				own := p.doll[di]
				if li > 0 {
					own = nil
				}
				if len(p.sheets) == 0 && own == nil {
					break
				}
				read := func() ([]byte, error) {
					if own != nil {
						return own, nil
					}
					var err error
					for _, c := range p.sheets {
						var b []byte
						if b, err = fs.ReadFile(graphicsPrefix + layer(dir, c)); err == nil {
							return b, nil
						}
					}
					return nil, err
				}
				if err := files.serve(modFileEntry{mod: p.src.Mod, file: p.src.File, address: graphicsPrefix + layer(dir, p.code), read: read}); err != nil {
					return err
				}
			}
		}
		from := slices.IndexFunc(p.from, func(c data.ItemCode) bool { return installHas(fs, graphicsPrefix+data.ItemIconPath(c)) })
		switch {
		case p.icon != nil:
			if err := files.serveBytes(p.src.Mod, p.src.File, icon, p.icon); err != nil {
				return err
			}
			continue
		case installHas(fs, icon):
			continue
		case from >= 0:
			from := graphicsPrefix + data.ItemIconPath(p.from[from])
			if err := files.serve(modFileEntry{mod: p.src.Mod, file: p.src.File, address: icon,
				read: func() ([]byte, error) { return fs.ReadFile(from) }}); err != nil {
				return err
			}
			continue
		}
		return p.src.Errorf("%s has no inventory picture: the install holds none at %s and the mod gives no sprite", p.what, icon)
	}
	return nil
}

func installHas(fs *vfs.FS, address string) bool {
	_, err := fs.ReadFile(address)
	return err == nil
}

func scaleNames(s data.ScaleTable, n int) string {
	var names []string
	for i := 0; i < s.Len() && i < n; i++ {
		if name := s.EntryName(i); name != "" {
			names = append(names, fmt.Sprintf("%q", name))
		}
	}
	return strings.Join(names, ", ")
}

// setModItems builds the item tables the mods declare. Their item records merge
// through mod.Merge over layer 0, the shipped rows with their material masks,
// and each row a mod named is written: a shipped one as an overlay row, an
// added one in the lowest free row of its table, in load order. Names go into
// the item-name table, pictures into the file system the game reads pictures
// from; the save writer and the shop learn the added codes through the table's
// mod context. Each document register adds its folder: a treasure row of price
// 0 named by the register, with its icon or the stock one.
//
// materials are the ones the mods add: each row takes them where it takes their
// base, and their pairs are named and pictured last (ownMaterialPairs).
func (f *FrontEnd) setModItems(items mod.ItemData, materials ...mod.FactorRow) ([]mod.Override, error) {
	t := f.Table
	own := addedMaterials(materials, t, 0)
	docs := t.Mods.Documents
	armors := &itemClass{name: "armour", base: t.Armors, shop: data.ArmorShopClass, rows: map[int]data.OverlayRow{}, counter: mapload.ModItemCounterArmor}
	shields := &itemClass{name: "shield", base: t.Shields, shop: data.ShieldShopClass, rows: map[int]data.OverlayRow{}, counter: mapload.ModItemCounterShield}
	weapons := &itemClass{name: "weapon", base: t.Weapons, shop: data.WeaponShopClass, rows: map[int]data.OverlayRow{}, counter: mapload.ModItemCounterWeapon}
	classes := []*itemClass{armors, shields, weapons}

	positions, overrides, err := items.PositionTable()
	if err != nil {
		return nil, err
	}
	patches, err := itemPatches(items, classes, t)
	if err != nil {
		return nil, err
	}
	ownersOf := map[string]string{}
	for _, p := range patches {
		if _, ok := ownersOf[p.Key]; !ok {
			ownersOf[p.Key] = p.Mod
		}
	}
	l, err := mod.Merge(itemRecordKind, itemLayer0(classes), func(r itemRecord) string { return r.key }, patches, items.Order, nil)
	if err != nil {
		return nil, err
	}

	added := ownMaterialItems(own)
	allowed := map[*itemClass]map[int]map[itemPair]mod.ItemRow{armors: {}, shields: {}, weapons: {}}
	var codes []mapload.ModItemCode
	var addedRows []mod.ItemRow
	var addedCodes []data.ItemCode
	names := make(data.ItemNames, len(t.Names)+len(items.Rows))
	for k, v := range t.Names {
		names[k] = v
	}
	selector := f.textSelector()
	shown := func(modID, file string, line int, name string) (string, error) {
		// Panels draw the install's byte alphabet, not UTF-8.
		s, err := encodeSaveLabel(name, selector)
		if err != nil {
			return "", itemFileError(modID, file, line, "the name %q cannot be drawn by this install: %v", name, err)
		}
		return s, nil
	}
	type picture struct {
		row    mod.ItemRow
		code   data.ItemCode
		in     data.ItemCode
		figure data.ItemCode
		icon   []byte
		doll   [4][]byte
	}
	var pictures []picture
	var pairPictures []pairPicture
	var treasureIcons []treasureIcon
	var things []mod.ItemRow
	var heldWeaponRows map[int]bool
	carried := map[int]data.OverlayRow{}
	next := modItemNumbers{mapload.ModItemCounterCarried: 1}
	for _, class := range classes {
		next[class.counter] = class.base.Len()
	}
	if t.MagicItems != nil {
		next[mapload.ModItemCounterCarried] = max(t.MagicItems.Len(), 1)
	}
	bodies, addedWeapons := f.Bodies, 0
	for _, rec := range l.Records {
		if _, named := l.Named[rec.key]; !named {
			continue
		}
		if r := rec.added; r != nil && r.Kind != mod.ItemTreasure && slices.ContainsFunc(own, func(m ownMaterial) bool { return m.row.Added == r.Key }) {
			return nil, itemFileError(r.Mod, r.File, r.Line, "key %q is the key of a material a mod adds; an item name could mean either", r.Key)
		}
		switch {
		case rec.adds(mod.ItemArmour):
			r := *rec.added
			class := rec.class
			row, ok := next.take(class.counter)
			if !ok {
				return nil, itemFileError(r.Mod, r.File, r.Line, "no free row: the %s table holds %d rows, the most an item code names, and every one is in use", class.name, maxItemRow+1)
			}
			in, inRow, err := resolveStandIn(r, class, t)
			if err != nil {
				return nil, err
			}
			code := data.ComposeItemCode(data.ModItemMaterial, r.SlotNo, data.ModItemShape, row)
			class.rows[row] = data.OverlayRow{
				Name:   r.Key,
				Params: data.NewModRowParams(t.Shapes, t.Materials, r.SlotNo, int(r.Suit), r.Price, r.Weight, r.Defence, r.Absorption),
				Raw:    data.ModRowRaw(),
			}
			line := r.NameLine
			if line == 0 {
				line = r.Line
			}
			if names[code], err = shown(r.Mod, r.File, line, r.Name); err != nil {
				return nil, err
			}
			p := picture{row: r, code: code, in: in, figure: in}
			if r.Figure != "" {
				if p.figure, err = resolveFigure(r, armors, t); err != nil {
					return nil, err
				}
			}
			if r.Sprite != "" {
				if p.icon, err = modItemSprite(r.Mod, r.File, r.SpriteLine, r.Dir, r.Sprite, items.Pictures); err != nil {
					return nil, err
				}
			}
			if p.doll, err = modItemDolls(r, items.Pictures, p.doll); err != nil {
				return nil, err
			}
			pictures = append(pictures, p)
			// The row states its numbers by the install's common iron; a mod's
			// factor of either then scales the item like any other of it.
			stated := data.ItemPrice(class.rows[row].Params[2], data.InstallScale(t.Shapes), data.InstallScale(t.Materials), data.ModItemShape, data.ModItemMaterial)
			if stated != r.Price {
				return nil, itemFileError(r.Mod, r.File, r.Line, "the item table cannot state price %d for this item; it holds %d", r.Price, stated)
			}
			price := data.ItemPrice(class.rows[row].Params[2], t.Shapes, t.Materials, data.ModItemShape, data.ModItemMaterial)
			added = append(added, mapload.ModItem{
				Mod: r.Mod, Key: r.Key, Code: uint16(code), Row: uint8(row), StandInCode: uint16(in), StandInRow: uint8(inRow),
				Price: price, Stock: r.Stock, Position: positions[r.Position],
			})
			codes = append(codes, mapload.ModItemCode{Counter: class.counter, Code: uint16(code), Key: r.Key, Mod: ownersOf[rec.key]})
			addedRows, addedCodes = append(addedRows, r), append(addedCodes, code)
			// Each pair the mod's material records allow is an item of the
			// row: its masks let shops roll it, it is worn as the row's item
			// is, and a save holds the row's stand-in for it.
			raw := data.ItemMaskRaw(rec.masks)
			takes := rec.ownPairs(raw, t)
			allowed[class][row] = rec.pairs
			class.rows[row] = data.OverlayRow{Name: r.Key, Params: class.rows[row].Params, Raw: raw, Pairs: pairNumberTable(rec.pairs), Own: takes}
			for shape := 0; shape < data.ShopShapes; shape++ {
				for material := 0; material < data.ShopMaterials; material++ {
					if rec.masks[shape]&(1<<uint(material)) == 0 {
						continue
					}
					pair := rec.pairs[itemPair{shape, material}]
					c := data.ComposeItemCode(material, r.SlotNo, shape, row)
					names[c] = names[code]
					if pair.Name != "" {
						names[c], err = shown(pair.Mod, pair.File, pair.NameLine, pair.Name)
					}
					if err != nil {
						return nil, err
					}
					pp := p
					pp.code = c
					if pair.Sprite != "" {
						if pp.icon, err = modItemSprite(pair.Mod, pair.File, pair.SpriteLine, pair.Dir, pair.Sprite, items.Pictures); err != nil {
							return nil, err
						}
					}
					if pp.doll, err = modItemDolls(pair, items.Pictures, pp.doll); err != nil {
						return nil, err
					}
					pictures = append(pictures, pp)
					added = append(added, mapload.ModItem{
						Mod: r.Mod, Key: r.Key, Code: uint16(c), Row: uint8(row), StandInCode: uint16(in), StandInRow: uint8(inRow),
						Price: pairNumbersOf(pair).PriceOr(data.ItemPrice(class.rows[row].Params[2], t.Shapes, t.Materials, shape, material)), Position: positions[r.Position],
					})
				}
			}
		case rec.adds(mod.ItemWeapon):
			w := *rec.added
			row, ok := next.take(weapons.counter)
			if !ok {
				return nil, itemFileError(w.Mod, w.File, w.Line, "no free row: the weapon table holds %d rows, the most an item code names, and every one is in use", maxItemRow+1)
			}
			if err := checkWeaponDamage(w.Mod, w.File, w.Line, "weapon row "+strconv.Quote(w.Key), w.Params, rec.params, rec.masks, t); err != nil {
				return nil, err
			}
			rec.row = row
			bodies = bodies.WithAddedRow(rec.row, rec.baseRow)
			addedWeapons++
			if len(w.Tiers) != 0 || len(w.Materials) != 0 {
				if heldWeaponRows == nil {
					heldWeaponRows = map[int]bool{}
				}
				heldWeaponRows[row] = true
			}
			if err := checkPairDamage(rec.pairs); err != nil {
				return nil, err
			}
			pairs, raw := pairNumberTable(rec.pairs), data.ItemMaskRaw(rec.masks)
			takes := rec.ownPairs(raw, t)
			if w.NoShop {
				pairs = shopless(pairs, takes)
			}
			allowed[weapons][rec.row] = rec.pairs
			weapons.rows[rec.row] = data.OverlayRow{Name: rec.key, Params: rec.params, Raw: raw, Pairs: pairs, Own: takes}
			codes = append(codes, mapload.ModItemCode{Counter: weapons.counter,
				Code: uint16(data.ComposeItemCode(0, rec.class.shop(rec.params), 0, rec.row)), Key: w.Key, Mod: ownersOf[rec.key]})
			name, err := shown(w.Mod, w.File, w.NameLine, w.Name)
			if err != nil {
				return nil, err
			}
			var sprite []byte
			if w.Sprite != "" {
				if sprite, err = modItemSprite(w.Mod, w.File, w.SpriteLine, w.Dir, w.Sprite, items.Pictures); err != nil {
					return nil, err
				}
			}
			for shape := 0; shape < data.ShopShapes && shape < t.Shapes.Len(); shape++ {
				for material := 0; material < data.ShopMaterials && material < t.Materials.Len(); material++ {
					code := data.ComposeItemCode(material, rec.class.shop(rec.params), shape, rec.row)
					names[code] = name
					added = append(added, mapload.ModItem{Mod: w.Mod, Key: w.Key, Code: uint16(code), Row: uint8(rec.row),
						StandInCode: uint16(data.ComposeItemCode(material, rec.class.shop(rec.params), shape, rec.baseRow)), StandInRow: uint8(rec.baseRow),
						Price: pairNumbersOf(rec.pairs[itemPair{shape, material}]).PriceOr(data.ItemPrice(rec.params[2], t.Shapes, t.Materials, shape, material))})
				}
			}
			pics, err := pairPicturesOf(rec, rec.masks, t, sprite, items.Pictures, shown, names)
			if err != nil {
				return nil, err
			}
			pairPictures = append(pairPictures, pics...)
		case rec.adds(mod.ItemTreasure):
			r := *rec.added
			if t.MagicItems == nil {
				return nil, itemFileError(r.Mod, r.File, r.Line, "the install has no carried item table for a treasure")
			}
			row, ok := next.take(mapload.ModItemCounterCarried)
			if !ok {
				return nil, itemFileError(r.Mod, r.File, r.Line, "no free row: the carried item table holds rows up to %d, and every one a treasure may take is in use", maxTreasureRow)
			}
			code := treasureCode(row)
			carried[row] = data.OverlayRow{Name: r.Key, Params: []int32{r.Price}}
			if names[code], err = shown(r.Mod, r.File, r.NameLine, r.Name); err != nil {
				return nil, err
			}
			icon, err := modItemSprite(r.Mod, r.File, r.SpriteLine, r.Dir, r.Sprite, items.Pictures)
			if err != nil {
				return nil, err
			}
			treasureIcons = append(treasureIcons, treasureIcon{row: r, code: code, icon: icon})
			added = append(added, mapload.ModItem{Mod: r.Mod, Key: r.Key, Code: uint16(code), Row: uint8(code), StandInCode: uint16(code),
				Price: r.Price, Treasure: true})
			codes = append(codes, mapload.ModItemCode{Counter: mapload.ModItemCounterCarried, Code: uint16(code), Key: r.Key, Mod: ownersOf[rec.key]})
		case rec.adds(mod.ItemThing):
			things = append(things, *rec.added)
		default:
			shipped := data.ItemMasks(maskTable(rec.class.base), rec.row)
			if rec.masks == shipped && slices.Equal(rec.params, rec.class.base.EntryParams(rec.row)) && len(rec.pairs) == 0 && len(rec.said) == 0 {
				continue
			}
			// The final masks and damage of a shipped weapon row a mod
			// changed: a pair the masks allow must scale within a byte.
			if rec.class.name == "weapon" && rec.by.File != "" {
				name := rec.class.base.EntryName(rec.row)
				if err := checkWeaponDamage(rec.by.Mod, rec.by.File, rec.by.Line, "weapon row "+strconv.Quote(name), nil, rec.params, rec.masks, t); err != nil {
					return nil, err
				}
			}
			if err := checkPairDamage(rec.pairs); err != nil {
				return nil, err
			}
			row := data.OverlayRow{Name: rec.class.base.EntryName(rec.row), Params: rec.params, Pairs: pairNumberTable(rec.pairs)}
			raw := rowRaw(rec.class.base, rec.row)
			if rec.masks != shipped {
				row.Raw = data.ItemMaskRaw(rec.masks)
				if len(raw) > len(row.Raw) {
					row.Raw = append(row.Raw, raw[len(row.Raw):]...)
				}
				raw = row.Raw
			}
			row.Own = rec.ownPairs(raw, t)
			allowed[rec.class][rec.row] = rec.pairs
			rec.class.rows[rec.row] = row
			var bits [data.ShopShapes]uint16
			for s := range bits {
				bits[s] = rec.masks[s] &^ shipped[s]
			}
			pics, err := pairPicturesOf(rec, bits, t, nil, items.Pictures, shown, names)
			if err != nil {
				return nil, err
			}
			pairPictures = append(pairPictures, pics...)
		}
	}
	var folderIcons []treasureIcon
	for _, r := range docs.Registers {
		if t.MagicItems == nil {
			return nil, itemFileError(r.Mod, r.File, r.Line, "the install has no carried item table for a register's folder")
		}
		row, ok := next.take(mapload.ModItemCounterCarried)
		if !ok {
			return nil, itemFileError(r.Mod, r.File, r.Line, "no free row for the folder of register %d: the carried item table holds rows up to %d", r.ID, maxTreasureRow)
		}
		key := mapload.FolderKey(r.ID)
		code := treasureCode(row)
		carried[row] = data.OverlayRow{Name: key, Params: []int32{0}}
		if names[code], err = shown(r.Mod, r.File, r.Line, r.Name); err != nil {
			return nil, err
		}
		if err := checkRegisterLook(r); err != nil {
			return nil, err
		}
		for _, e := range r.Entries {
			if _, err := entryPage(e, selector); err != nil {
				return nil, itemFileError(r.Mod, r.File, e.Line, "entry %d: %v", e.ID, err)
			}
		}
		var icon []byte
		if r.IconBytes != nil {
			if icon, err = modIconSprite(r.IconBytes); err != nil {
				return nil, itemFileError(r.Mod, r.File, r.Line, "icon %q: %v", r.Icon, err)
			}
		}
		folderIcons = append(folderIcons, treasureIcon{row: mod.ItemRow{Mod: r.Mod, File: r.File}, code: code, icon: icon})
		added = append(added, mapload.ModItem{Mod: r.Mod, Key: key, Code: uint16(code), Row: uint8(code), StandInCode: uint16(code),
			Treasure: true, Register: r.ID})
		codes = append(codes, mapload.ModItemCode{Counter: mapload.ModItemCounterCarried, Code: uint16(code), Key: key, Mod: r.Mod})
	}
	// A shipped row switched off keeps its shipped numbers and allows no
	// pair, so no shop rolls it; an item of it a save holds still loads.
	for _, rec := range itemLayer0(classes) {
		if _, off := l.Off[rec.key]; off {
			rec.class.rows[rec.row] = data.OverlayRow{Name: rec.class.base.EntryName(rec.row), Params: rec.params, Raw: data.ItemMaskRaw([data.ShopShapes]uint16{})}
		}
	}

	overlay := func(c *itemClass) data.Collection {
		if len(own) > 0 {
			layOwnMaterials(c, t)
		}
		if len(c.rows) == 0 {
			return c.base
		}
		return data.NewRowOverlay(c.base, c.rows)
	}
	t.Armors, t.Shields, t.Weapons = overlay(armors), overlay(shields), overlay(weapons)
	if len(carried) > 0 {
		t.MagicItems = data.NewRowOverlay(t.MagicItems, carried)
	}

	for i, r := range addedRows {
		if err := checkItemNumbers(r, addedCodes[i], t); err != nil {
			return nil, err
		}
	}
	t.Names = names
	t.Mods.Items = append(t.Mods.Items[:0:0], added...)
	t.Mods.ItemCodes = append(t.Mods.ItemCodes[:0:0], codes...)
	t.Mods.HeldWeaponRows = heldWeaponRows
	t.Mods.WearPositions = positions
	var ownPictures []pairPicture
	for _, c := range []*itemClass{{name: "armour", base: t.Armors, shop: data.ArmorShopClass}, {name: "shield", base: t.Shields, shop: data.ShieldShopClass}, {name: "weapon", base: t.Weapons, shop: data.WeaponShopClass}} {
		if len(own) == 0 {
			break
		}
		from := map[string]*itemClass{"armour": armors, "shield": shields, "weapon": weapons}[c.name]
		pics, err := f.ownMaterialPairs(c, own, allowed[from], items.Pictures, shown)
		if err != nil {
			return nil, err
		}
		ownPictures = append(ownPictures, pics...)
	}
	holds := func(c data.ItemCode) bool {
		return f.Archives != nil && f.Archives.Containers != nil && installHas(f.Archives.Containers, graphicsPrefix+data.ItemIconPath(c))
	}
	var thingPictures []pairPicture
	if t.Mods.Things, thingPictures, err = buildThings(things, t, names, items.Pictures, shown, holds); err != nil {
		return nil, err
	}
	if addedWeapons > 0 {
		f.Bodies, t.Mods.Bodies = bodies, bodies
	}

	if f.Archives != nil && f.Archives.Containers != nil {
		files := f.modFileLayer(mod.Precedence{}, nil)
		fs := files.fs
		if err := servePairPictures(files, pairPictures); err != nil {
			return nil, err
		}
		if addedWeapons > 0 {
			if err := f.setBodyList(bodies); err != nil {
				return nil, err
			}
		}
		for _, p := range treasureIcons {
			if err := files.serveBytes(p.row.Mod, p.row.File, graphicsPrefix+data.ItemIconPath(p.code), p.icon); err != nil {
				return nil, err
			}
		}
		stock := graphicsPrefix + data.ItemIconPath(data.QuestDocumentCode)
		for _, p := range folderIcons {
			if p.icon != nil {
				if err := files.serveBytes(p.row.Mod, p.row.File, graphicsPrefix+data.ItemIconPath(p.code), p.icon); err != nil {
					return nil, err
				}
				continue
			}
			if err := files.serve(modFileEntry{mod: p.row.Mod, file: p.row.File, address: graphicsPrefix + data.ItemIconPath(p.code), read: func() ([]byte, error) { return fs.ReadFile(stock) }}); err != nil {
				return nil, err
			}
		}
		for _, p := range pictures {
			icon := graphicsPrefix + data.ItemIconPath(p.code)
			if p.icon != nil {
				if err := files.serveBytes(p.row.Mod, p.row.File, icon, p.icon); err != nil {
					return nil, err
				}
			} else {
				from := graphicsPrefix + data.ItemIconPath(p.in)
				if err := files.serve(modFileEntry{mod: p.row.Mod, file: p.row.File, address: icon, read: func() ([]byte, error) { return fs.ReadFile(from) }}); err != nil {
					return nil, err
				}
			}
			for di, dir := range []data.FigureDir{data.FigureDirManFighter, data.FigureDirManMage, data.FigureDirWomanFighter, data.FigureDirWomanMage} {
				other := counterpartDir(dir)
				for li, paths := range [][3]string{
					{data.ItemFigureLayerPath(dir, p.code), data.ItemFigureLayerPath(dir, p.figure), data.ItemFigureLayerPath(other, p.figure)},
					{data.ItemFigureSecondaryLayerPath(dir, p.code), data.ItemFigureSecondaryLayerPath(dir, p.figure), data.ItemFigureSecondaryLayerPath(other, p.figure)},
				} {
					from, alt := graphicsPrefix+paths[1], ""
					if p.row.Figure != "" {
						alt = graphicsPrefix + paths[2]
					}
					own := p.doll[di]
					if li > 0 {
						own = nil
					}
					read := func() ([]byte, error) {
						if own != nil {
							return own, nil
						}
						b, err := fs.ReadFile(from)
						if err != nil && alt != "" {
							b, err = fs.ReadFile(alt)
						}
						return b, err
					}
					if err := files.serve(modFileEntry{mod: p.row.Mod, file: p.row.File, address: graphicsPrefix + paths[0], read: read}); err != nil {
						return nil, err
					}
				}
			}
		}
		// An own material and then a thing borrow the pictures of their base, a
		// mod's row among them.
		if err := servePairPictures(files, append(ownPictures, thingPictures...)); err != nil {
			return nil, err
		}
	}
	return append(l.Overrides, overrides...), nil
}
