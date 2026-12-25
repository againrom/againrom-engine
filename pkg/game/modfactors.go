package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// maxTiers is how many tiers an item code can name.
const maxTiers = 8

// factorScale is one of the two scales a mod changes the factors of: its table
// and how many of its entries an item code can name.
type factorScale struct {
	table *data.ScaleTable
	most  int
}

func factorScales(t *mapload.Table) map[string]factorScale {
	return map[string]factorScale{mod.MaterialFactors: {&t.Materials, data.ShopMaterials}, mod.TierFactors: {&t.Shapes, maxTiers}}
}

// entries are the names of the scale's entries, "" for one without.
func (s factorScale) entries() []string {
	var names []string
	for i := 0; *s.table != nil && i < (*s.table).Len() && i < s.most; i++ {
		names = append(names, (*s.table).EntryName(i))
	}
	return names
}

// setModFactors lays the factors the mods change over the install's materials
// and tiers: every reader of the two tables counts an item by them.
func (f *FrontEnd) setModFactors(d mod.FactorData) ([]mod.FactorRow, []mod.Override, error) {
	scales := factorScales(f.Table)
	named := func(scale string) []string {
		return slices.DeleteFunc(scales[scale].entries(), func(name string) bool { return name == "" })
	}
	rows, overrides, err := mod.MergeFactors(d, named(mod.MaterialFactors), named(mod.TierFactors))
	if err != nil {
		return nil, overrides, err
	}
	for name, s := range scales {
		set := map[int]map[int]float64{}
		for _, r := range rows {
			k, factors := r.Key(), map[int]float64{}
			for i := range mod.ItemFactors {
				if v, ok := r.Factor(i); ok {
					factors[i] = v
				}
			}
			if k.Scale == name {
				set[slices.Index(s.entries(), k.Name)] = factors
			}
		}
		if len(set) == 0 {
			continue
		}
		over, ok := data.WithFactors(*s.table, set)
		if !ok {
			return nil, overrides, noItemTables
		}
		*s.table = over
	}
	return rows, overrides, nil
}

// The places among mod.ItemFactors whose items have a bound of their own.
const (
	factorWeight = 1
	factorDamage = 2
	factorMana   = 6
)

// settleFactors runs once the items are applied: an item a changed factor
// takes past what the game can hold is refused at the factor, and the weapon a
// hero starts with, counted before any mod, is counted again.
func (f *FrontEnd) settleFactors(rows []mod.FactorRow) error {
	if len(rows) == 0 {
		return nil
	}
	t := f.Table
	for _, r := range rows {
		k := r.Key()
		entry := slices.Index(factorScales(t)[k.Scale].entries(), k.Name)
		for _, c := range []*itemClass{{name: "armour", base: t.Armors, shop: data.ArmorShopClass}, {name: "shield", base: t.Shields, shop: data.ShieldShopClass}, {name: "weapon", base: t.Weapons, shop: data.WeaponShopClass}} {
			if c.base == nil {
				continue
			}
			for row := 1; row < c.base.Len(); row++ {
				for _, p := range tableItems(t, c, row) {
					if k.Scale == mod.MaterialFactors && p.Material != entry || k.Scale == mod.TierFactors && p.Shape != entry {
						continue
					}
					if err := checkFactorItem(r, t, c, row, p); err != nil {
						return err
					}
				}
			}
		}
	}
	f.StartWeapon = resolved(resolveWeaponForSlot(false, false, t.Shapes, t.Materials, t.Weapons, PartySkillSlot()))
	return nil
}

// tableItems are the pairs of tier and material the table makes of the row. A
// tier past the five masks of a row takes the materials of all of them.
func tableItems(t *mapload.Table, c *itemClass, row int) []data.PairKey {
	masks := data.ItemMasks(maskTable(c.base), row)
	var all uint16
	for _, m := range masks {
		all |= m
	}
	var out []data.PairKey
	for shape := 0; shape < maxTiers && shape < t.Shapes.Len(); shape++ {
		mask := all
		if shape < data.ShopShapes {
			mask = masks[shape]
		}
		for material := 0; material < data.ShopMaterials && material < t.Materials.Len(); material++ {
			if mask&(1<<uint(material)) != 0 {
				out = append(out, data.PairKey{Shape: shape, Material: material})
			}
		}
	}
	return out
}

// checkFactorItem refuses the item of row at pair p whose weight, mana or fire
// and water damage a factor of r takes past its field. A number the pair
// states itself is not counted by the factors.
func checkFactorItem(r mod.FactorRow, t *mapload.Table, c *itemClass, row int, p data.PairKey) error {
	params, own := c.base.EntryParams(row), data.PairOf(c.base, row, p.Shape, p.Material)
	refuse := func(factor int, format string, args ...any) error {
		at := r.FactorSource(factor)
		args = append([]any{c.name, c.base.EntryName(row), t.Shapes.EntryName(p.Shape), t.Materials.EntryName(p.Material)}, args...)
		return itemFileError(at.Mod, at.File, at.Line, "%s row %q at tier %q material %q "+format, args...)
	}
	code := data.ComposeItemCode(p.Material, c.shop(params), p.Shape, row)
	if _, ok := r.Factor(factorWeight); ok && own.Weight == nil {
		w, _, err := data.ItemCodeWeight(code, t.Shapes, t.Materials, t.Armors, t.Shields, t.Weapons)
		if err == nil && w > mod.MaxItemLoad {
			return refuse(factorWeight, "weighs %d; an item weighs at most %d", w, mod.MaxItemLoad)
		}
	}
	if _, ok := r.Factor(factorMana); ok && own.ManaCap == nil {
		if m := data.ItemMagCap(t.Shapes, t.Materials, p.Shape, p.Material); m > mod.MaxItemLoad {
			return refuse(factorMana, "holds %d mana; an item holds at most %d", m, mod.MaxItemLoad)
		}
	}
	if _, ok := r.Factor(factorDamage); ok && c.name == "weapon" && (own.DamageMin == nil || own.DamageMax == nil) {
		if base, spread, fits := byteDamage(params, t, p.Shape, p.Material); !fits {
			return refuse(factorDamage, "strikes with base %d and spread %d; fire and water damage stay within 0..255", base, spread)
		}
	}
	return nil
}
