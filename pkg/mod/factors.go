package mod

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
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
// tables, or a material it adds: every item of it is scaled by the factors its
// Fields name.
type FactorRow struct {
	RowHead

	// Material or Tier is the entry's name; the other is empty.
	Material, Tier string
	// Added is the key of a material the row adds, Material being empty then:
	// Base is the game's material it starts from and NameKey the text key of
	// its shown word, whose forms Words holds (materialWords).
	Added, Base, NameKey string
	Words                []string
	Factors              [len(ItemFactors)]float64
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
	return FactorKey{MaterialFactors, cmp.Or(r.Added, r.Material)}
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
		case r.Added != "" && (r.Material != "" || r.Tier != ""), r.Added == "" && (r.Material == "") == (r.Tier == ""):
			return r.bad("", "factorname", "[[factor]] must name one material or one tier")
		case r.Added != "" && (r.Base == "" || r.NameKey == ""), r.Added == "" && (r.Base != "" || r.NameKey != ""):
			return r.bad("", "factoradds", "[[factor]] adds a material by key, name and base together")
		case len(r.Fields) == 0:
			return r.bad("", "changesnothing", "[[%s]] %v changes nothing", "factor", r.Key())
		}
		return nil
	},
}

func factorFields() []kindField[FactorRow] {
	material := textField(MaterialFactors, func(r *FactorRow) *string { return &r.Material })
	tier := textField(TierFactors, func(r *FactorRow) *string { return &r.Tier })
	added := nameField("key", func(r *FactorRow) *string { return &r.Added })
	name := textField("name", func(r *FactorRow) *string { return &r.NameKey })
	base := textField("base", func(r *FactorRow) *string { return &r.Base })
	material.key, tier.key, added.key = true, true, true
	// The row of a mod that changes an added material keeps what adds it.
	added.lay = func(to *FactorRow, r FactorRow) { to.Added = cmp.Or(r.Added, to.Added) }
	name.lay = func(to *FactorRow, r FactorRow) { to.NameKey, to.Words = r.NameKey, r.Words }
	out := []kindField[FactorRow]{material, tier, added, name, base}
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

// FactorSource is where the factor at place i of a merged record stands: the
// row itself for one an added material takes from its base.
func (r FactorRow) FactorSource(i int) Source {
	if r.from[i].File == "" {
		return Source{Mod: r.Mod, File: r.File, Line: r.Line}
	}
	return r.from[i]
}

// materialForms is how many forms of its word a material may show: with a
// masculine, a feminine, a neuter and a plural noun.
const materialForms = 4

// materialWords is the forms of a material's shown word a text gives, one or
// up to materialForms parted by '|'.
func materialWords(file string, line int, key string, text func(string) (string, bool), lang string) ([]string, error) {
	whole, err := itemTextUpTo(file, line, key, text, lang, materialForms*(maxItemNameRunes+1))
	if err != nil {
		return nil, err
	}
	words := strings.Split(whole, "|")
	for i, w := range words {
		words[i] = strings.TrimSpace(w)
		if n := utf8.RuneCountInString(words[i]); n == 0 || n > maxItemNameRunes || len(words) > materialForms {
			return nil, badAt(file, line, "factorforms", "the text of %q must be one word or up to %d forms parted by '|', each of 1 to %d characters", key, materialForms, maxItemNameRunes)
		}
	}
	return words, nil
}

// readFactors is the kind's reader with the shown words of the materials the
// mod adds.
func readFactors(r DataReader, d *Data, rel string, src []byte) error {
	list, err := factorKind.parse(r.Mod, rel, src)
	if err != nil {
		return err
	}
	for i := range list {
		if f := &list[i]; f.Added != "" {
			look, err := r.text()
			if err != nil {
				return err
			}
			if f.Words, err = materialWords(rel, f.FieldLine("name"), f.NameKey, look, r.Lang); err != nil {
				return err
			}
		}
	}
	d.Factors.Rows = append(d.Factors.Rows, list...)
	return nil
}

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

// AddedMaterials are the rows that add a material, in load order: the place of
// a row among them is the number its items hold.
func (d FactorData) AddedMaterials() []FactorRow {
	return slices.DeleteFunc(slices.Clone(d.Rows), func(r FactorRow) bool { return r.Added == "" })
}

// MergeFactors is the factor rows of the set after the layer step over the
// install's materials and tiers and the materials the mods add; a row that
// names none of them is refused at its line.
func MergeFactors(d FactorData, materials, tiers []string) ([]FactorRow, []Override, error) {
	install := materials
	materials = slices.Clone(materials)
	for _, r := range d.AddedMaterials() {
		at := Source{Mod: r.Mod, File: r.File, Line: r.Line}
		if slices.Contains(materials, r.Added) {
			return nil, nil, refuseSource(at, "factortwice", "material %q is there already; a row of material = %q changes it", r.Added, r.Added)
		}
		if !slices.Contains(install, r.Base) {
			at.Line = r.FieldLine("base")
			return nil, nil, refuseSource(at, "nomaterial", "material %q is not one of %s", r.Base, strings.Join(install, ", "))
		}
		materials = append(materials, r.Added)
	}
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
