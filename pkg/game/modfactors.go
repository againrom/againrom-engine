package game

import (
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/itemvalue"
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

// place is the place of the entry name in the scale, -1 for none.
func (s factorScale) place(name string) int {
	if *s.table == nil {
		return -1
	}
	if s.most == data.ShopMaterials {
		return materialPlace(*s.table, name)
	}
	return scaleIndex(*s.table, name, s.most)
}

// materialPlace is the place of a material of t, one a mod adds among them.
func materialPlace(t data.ScaleTable, name string) int {
	for i := range data.Materials(t) {
		if data.SameName(t.EntryName(i), name) {
			return i
		}
	}
	return -1
}

// hasMaterial reports that place is one of the materials of t.
func hasMaterial(t data.ScaleTable, place int) bool {
	for i := range data.Materials(t) {
		if i == place {
			return true
		}
	}
	return false
}

// materialNames lists the materials of t, those the mods add among them.
func materialNames(t data.ScaleTable) string {
	var names []string
	for i := range data.Materials(t) {
		if name := t.EntryName(i); name != "" {
			names = append(names, strconv.Quote(name))
		}
	}
	return strings.Join(names, ", ")
}

func factorName(names []string, name string) (string, bool) {
	for _, n := range names {
		if data.SameName(n, name) {
			return n, true
		}
	}
	return name, false
}

// setModFactors lays the materials the mods add and the factors they change
// over the install's materials and tiers: every reader of the two tables
// counts an item by them.
func (f *FrontEnd) setModFactors(d mod.FactorData) ([]mod.FactorRow, []mod.Override, error) {
	scales := factorScales(f.Table)
	named := func(scale string) (names []string) {
		s := scales[scale]
		for i := 0; *s.table != nil && i < (*s.table).Len() && i < s.most; i++ {
			if name := (*s.table).EntryName(i); name != "" {
				names = append(names, name)
			}
		}
		return names
	}
	// Merge by the spelling in the table so both spellings edit one record.
	materials, tiers := named(mod.MaterialFactors), named(mod.TierFactors)
	all := slices.Clone(materials)
	d.Rows = slices.Clone(d.Rows)
	for i := range d.Rows {
		r := &d.Rows[i]
		if r.Added != "" {
			r.Added, _ = factorName(all, r.Added)
			r.Base, _ = factorName(materials, r.Base)
			all = append(all, r.Added)
		}
	}
	for i := range d.Rows {
		r := &d.Rows[i]
		r.Material, _ = factorName(all, r.Material)
		r.Tier, _ = factorName(tiers, r.Tier)
	}
	rows, overrides, err := mod.MergeFactors(d, materials, tiers)
	if err != nil {
		return nil, overrides, err
	}
	if own := addedMaterials(d.AddedMaterials(), f.Table, 0); len(own) > 0 {
		if last := own[len(own)-1]; last.number > data.MaxOwnMaterial {
			return nil, overrides, itemFileError(last.row.Mod, last.row.File, last.row.Line, "the mods add more than %d materials", data.MaxOwnMaterial)
		}
		over, ok := layOwn(f.Table.Materials, own)
		if !ok {
			return nil, overrides, noItemTables
		}
		f.Table.Materials = over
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
				set[s.place(k.Name)] = factors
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
		entry := factorScales(t)[k.Scale].place(k.Name)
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

// tableItems are the pairs of tier and material the row admits. A
// named row that admits none, as the Flame Thrower of a creature, is judged by
// the item its bare name makes: the common one of no material.
func tableItems(t *mapload.Table, c *itemClass, row int) []data.PairKey {
	var out []data.PairKey
	for shape, material := range data.RowPairs(c.base, row) {
		if shape < t.Shapes.Len() && material < t.Materials.Len() {
			out = append(out, data.PairKey{Shape: shape, Material: material})
		}
	}
	if none := data.ShopMaterials - 1; len(out) == 0 && c.base.EntryName(row) != "" && none < t.Materials.Len() {
		out = append(out, data.PairKey{Material: none})
	}
	return out
}

// checkFactorItem refuses the item of row at pair p whose weight, mana or fire
// and water damage a factor of r takes past its field; of an added material
// the factors of its base too. A number the pair states itself is not counted
// by the factors.
func checkFactorItem(r mod.FactorRow, t *mapload.Table, c *itemClass, row int, p data.PairKey) error {
	params, own := c.base.EntryParams(row), data.PairOf(c.base, row, p.Shape, p.Material)
	judged := func(factor int) bool { _, set := r.Factor(factor); return set || r.Added != "" }
	refuse := func(factor int, format string, args ...any) error {
		at := r.FactorSource(factor)
		args = append([]any{c.name, c.base.EntryName(row), t.Shapes.EntryName(p.Shape), t.Materials.EntryName(p.Material)}, args...)
		return itemFileError(at.Mod, at.File, at.Line, "%s row %q at tier %q material %q "+format, args...)
	}
	code := data.ComposeItemCode(p.Material, c.shop(params), p.Shape, row)
	if judged(factorWeight) && own.Weight == nil {
		_, _, err := data.ItemCodeWeight(code, t.Shapes, t.Materials, t.Armors, t.Shields, t.Weapons)
		if w := data.ScaledWeight(params, p.Shape, p.Material, t.Shapes, t.Materials); err == nil && w > itemvalue.MaxMeasure {
			return refuse(factorWeight, "weighs %d; an item weighs at most %d", w, itemvalue.MaxMeasure)
		}
	}
	if judged(factorMana) && own.ManaCap == nil {
		if m := data.ItemMagCap(t.Shapes, t.Materials, p.Shape, p.Material); m > itemvalue.MaxMeasure {
			return refuse(factorMana, "holds %d mana; an item holds at most %d", m, itemvalue.MaxMeasure)
		}
	}
	if judged(factorDamage) && c.name == "weapon" && (own.DamageMin == nil || own.DamageMax == nil) {
		if base, spread, fits := byteDamage(params, t, p.Shape, p.Material); !fits {
			return refuse(factorDamage, "strikes with base %d and spread %d; fire and water damage stay within 0..255", base, spread)
		}
	}
	return nil
}
