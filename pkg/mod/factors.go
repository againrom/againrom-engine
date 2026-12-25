package mod

import (
	"fmt"
	"slices"
	"strings"
)

// ItemFactors are the keys of the seven factors a material and a tier scale
// their items by, in the order the games hold them (ITEM-LADDER-019).
var ItemFactors = [...]string{"price", "weight", "damage", "to-hit", "defence", "absorption", "mana"}

// MaxFactor is the most a factor may be: a counted number stops at 2147483647,
// so a larger factor would change nothing. What an item's weight and mana
// capacity, and a fire or water weapon's damage, may reach is checked on the
// items themselves, where both factors and the row are known.
const MaxFactor = 2147483647

// MaxItemLoad is the most an item may weigh and the most mana it may hold: an
// item keeps both in signed 16-bit fields.
const MaxItemLoad = maxItemWeight

// The two scales an item's numbers go by, and the keys that name their rows.
const (
	MaterialFactors = "material"
	TierFactors     = "tier"
)

// FactorKey names one entry of one scale by its name in the install's table.
type FactorKey struct{ Scale, Name string }

func (k FactorKey) String() string { return fmt.Sprintf("of %s %q", k.Scale, k.Name) }

// FactorRow is what a mod changes of one material or one tier of the item
// tables: every item of it is scaled by the factors its Fields name.
type FactorRow struct {
	RowHead

	// Material or Tier is the entry's name; the other is empty.
	Material, Tier string
	Factors        [len(ItemFactors)]float64
	// from is where each factor of a merged record stands, its mod among the
	// mods that change the entry.
	from [len(ItemFactors)]Source
}

// NewFactorRow is a row of the entry k with no factor yet.
func NewFactorRow(k FactorKey) FactorRow {
	if k.Scale == TierFactors {
		return FactorRow{Tier: k.Name}
	}
	return FactorRow{Material: k.Name}
}

// Key is the entry the row changes.
func (r FactorRow) Key() FactorKey {
	if r.Tier != "" {
		return FactorKey{TierFactors, r.Tier}
	}
	return FactorKey{MaterialFactors, r.Material}
}

// FactorData is the factor rows the mods declare, in load order.
type FactorData struct {
	Rows  []FactorRow
	Order Precedence
}

// Empty reports whether no mod changes a factor.
func (d FactorData) Empty() bool { return len(d.Rows) == 0 }

// factorKind is the factors kind: [[factor]] rows named by material or tier.
var factorKind = rowKind[FactorKey, FactorRow]{
	table:    "factor",
	id:       FactorRow.Key,
	head:     func(r *FactorRow) *RowHead { return &r.RowHead },
	rows:     func(d *Data) *[]FactorRow { return &d.Factors.Rows },
	decimals: true,
	fields:   factorFields(),
	row: func(r *FactorRow, _ []FactorRow) error {
		switch {
		case (r.Material == "") == (r.Tier == ""):
			return r.bad("", "factorname", "[[factor]] must name one material or one tier")
		case len(r.Fields) == 0:
			return r.bad("", "changesnothing", "[[%s]] %v changes nothing", "factor", r.Key())
		}
		return nil
	},
}

func factorFields() []kindField[FactorRow] {
	material := textField(MaterialFactors, func(r *FactorRow) *string { return &r.Material })
	tier := textField(TierFactors, func(r *FactorRow) *string { return &r.Tier })
	material.key, tier.key = true, true
	out := []kindField[FactorRow]{material, tier}
	for i, key := range ItemFactors {
		f := decimalField(key, MaxFactor, func(r *FactorRow) *float64 { return &r.Factors[i] })
		f.lay = func(to *FactorRow, r FactorRow) {
			to.Factors[i], to.from[i] = r.Factors[i], Source{Mod: r.Mod, File: r.File, Line: r.FieldLine(key)}
			to.SetField(key)
		}
		out = append(out, f)
	}
	return out
}

// Factor is the factor at place i of ItemFactors when the row sets it.
func (r FactorRow) Factor(i int) (float64, bool) { return r.Factors[i], r.sets(ItemFactors[i]) }

// FactorSource is where the factor at place i of a merged record stands.
func (r FactorRow) FactorSource(i int) Source { return r.from[i] }

// SetFactor makes v the factor at place i, refused outside its bounds.
func (r *FactorRow) SetFactor(i int, v float64) error {
	if err := checkDecimal(v, MaxFactor, func(id, format string, args ...any) error {
		return refuseWords(id, format, append([]any{ItemFactors[i]}, args...)...)
	}); err != nil {
		return err
	}
	r.Factors[i] = v
	r.SetField(ItemFactors[i])
	return nil
}

// ClearFactor leaves the factor at place i to the install.
func (r *FactorRow) ClearFactor(i int) {
	r.Factors[i] = 0
	r.Fields = slices.DeleteFunc(slices.Clone(r.Fields), func(f PatchField) bool { return f.Name == ItemFactors[i] })
}

// ParseFactors reads data/factors.toml of the mod id.
func ParseFactors(id, file string, data []byte) (FactorData, error) {
	list, err := factorKind.parse(id, file, data)
	return FactorData{Rows: list}, err
}

// MergeFactors is the factor rows of the set after the layer step over the
// install's materials and tiers; a row that names none of them is refused at
// its line.
func MergeFactors(d FactorData, materials, tiers []string) ([]FactorRow, []Override, error) {
	names := map[string][]string{MaterialFactors: materials, TierFactors: tiers}
	var base []FactorRow
	for scale, list := range names {
		for _, name := range list {
			base = append(base, NewFactorRow(FactorKey{scale, name}))
		}
	}
	for _, r := range d.Rows {
		if k := r.Key(); !slices.Contains(names[k.Scale], k.Name) {
			return nil, nil, refuseSource(Source{Mod: r.Mod, File: r.File, Line: r.Line}, "no"+k.Scale,
				k.Scale+" %q is not one of %s", k.Name, strings.Join(names[k.Scale], ", "))
		}
	}
	return factorKind.merge(d.Rows, d.Order, base...)
}
