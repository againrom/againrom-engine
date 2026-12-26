package data

import (
	"maps"
	"slices"
)

// OverlayRow is one row of a RowOverlay: a row the base collection does not
// hold, or a replacement for one it does.
type OverlayRow struct {
	Name   string
	Params []int32
	// Strings are the row's trailing strings. A nil Strings keeps the base row's.
	Strings []string
	// Raw is the row's record bytes: the ten-byte block of five material masks
	// for an armour, shield or weapon row. A nil Raw keeps the base row's.
	Raw []byte
	// Doubles are the row's factors, for a tier or a material. A nil Doubles
	// keeps the base row's.
	Doubles []float64
	// Pairs are the numbers a mod states for single pairs of the row.
	Pairs map[PairKey]PairNumbers
	// Own are the pairs of the mods' own materials the row takes, by shape and
	// in the order of the table.
	Own [CodeShapes][]int
}

// CodeShapes is how many tiers an item code can name.
const CodeShapes = 8

// RowOverlay is a Collection that answers rows of a base collection except
// where an overlay row stands in. An overlay row past the end of the base
// extends it; the indices between the end and the overlay row answer as
// entries nothing was written to.
//
// It is also a MaskTable, so the shop pool reads the material masks of the
// overlay rows and of the base rows alike. The base is never changed.
type RowOverlay struct {
	base Collection
	rows map[int]OverlayRow
	n    int
	// past are the rows laid past the end of the lowest base, in order. A
	// mod's own materials lie far apart (OwnMaterial), so the walks of a table
	// step over the gaps by it.
	past []int
}

// NewRowOverlay lays rows over base. A negative index is ignored, and so is
// index 0 where base names nothing there: row 0 of a one-based collection stays
// empty, while the materials and the tiers begin at 0.
func NewRowOverlay(base Collection, rows map[int]OverlayRow) *RowOverlay {
	o := &RowOverlay{base: base, rows: map[int]OverlayRow{}}
	if base != nil {
		o.n = base.Len()
	}
	dense := denseLen(base)
	if under, ok := base.(*RowOverlay); ok {
		o.past = slices.Clone(under.past)
	}
	for i, r := range rows {
		if i < 0 || i == 0 && (dense == 0 || base.EntryName(0) == "") {
			continue
		}
		o.rows[i] = OverlayRow{Name: r.Name, Params: append([]int32(nil), r.Params...), Strings: slices.Clone(r.Strings), Raw: append([]byte(nil), r.Raw...), Doubles: slices.Clone(r.Doubles), Pairs: r.Pairs, Own: r.Own}
		if i+1 > o.n {
			o.n = i + 1
		}
		if i >= dense && !slices.Contains(o.past, i) {
			o.past = append(o.past, i)
		}
	}
	slices.Sort(o.past)
	return o
}

// denseLen is the length of the collection under every overlay of c.
func denseLen(c Collection) int {
	if o, ok := c.(*RowOverlay); ok {
		return denseLen(o.base)
	}
	if c == nil {
		return 0
	}
	return c.Len()
}

// scalePlaces are the places a tier or material table has entries at: how many
// stand from 0 on, and those past them.
func scalePlaces(t ScaleTable) (dense int, past []int) {
	if o, ok := t.(*RowOverlay); ok {
		return denseLen(o), o.past
	}
	if t == nil {
		return 0, nil
	}
	return t.Len(), nil
}

// WithPairPrice is c where the pair of row costs price: one overlay over c's
// base with c's own overlay rows.
func WithPairPrice(c Collection, row int, pair PairKey, price int32) Collection {
	r := OverlayRow{Name: c.EntryName(row), Params: c.EntryParams(row)}
	base, rows := c, map[int]OverlayRow{}
	if o, ok := c.(*RowOverlay); ok {
		base = o.base
		for i, own := range o.rows {
			rows[i] = own
		}
		if own, ok := rows[row]; ok {
			r = own
		}
	}
	pairs := map[PairKey]PairNumbers{}
	maps.Copy(pairs, r.Pairs)
	r.Pairs = pairs
	for shape := range ShopShapes {
		for material := range ShopMaterials {
			if n := PairOf(c, row, shape, material); !n.Empty() {
				r.Pairs[PairKey{shape, material}] = n
			}
		}
	}
	n := PairOf(c, row, pair.Shape, pair.Material)
	n.Price = &price
	r.Pairs[pair], rows[row] = n, r
	return NewRowOverlay(base, rows)
}

// Len is the base length, or one past the last overlay row.
func (o *RowOverlay) Len() int { return o.n }

func (o *RowOverlay) inBase(i int) bool { return o.base != nil && i >= 0 && i < o.base.Len() }

// EntryName is the overlay row's name, else the base row's, else empty.
func (o *RowOverlay) EntryName(i int) string {
	if r, ok := o.rows[i]; ok {
		return r.Name
	}
	if o.inBase(i) {
		return o.base.EntryName(i)
	}
	return ""
}

// EntryParams is the overlay row's parameters, else the base row's, else nil.
func (o *RowOverlay) EntryParams(i int) []int32 {
	if r, ok := o.rows[i]; ok {
		return r.Params
	}
	if o.inBase(i) {
		return o.base.EntryParams(i)
	}
	return nil
}

// EntryStrings is the overlay row's trailing strings when it gives some, else
// the base row's; an overlay row past the base has none but its own.
func (o *RowOverlay) EntryStrings(i int) []string {
	if r, ok := o.rows[i]; ok && r.Strings != nil {
		return r.Strings
	}
	if o.inBase(i) {
		return o.base.EntryStrings(i)
	}
	return nil
}

// EntryRaw is the overlay row's record bytes when it gives some, else the base
// row's when the base is a MaskTable, else nil.
func (o *RowOverlay) EntryRaw(i int) []byte {
	if r, ok := o.rows[i]; ok && len(r.Raw) != 0 {
		return append([]byte(nil), r.Raw...)
	}
	if m, ok := o.base.(MaskTable); ok && o.inBase(i) {
		return m.EntryRaw(i)
	}
	return nil
}

// EntryDoubles is the overlay row's doubles when it gives some, else the base
// row's when the base has them, else nil. The second game's shop reads every
// collection through this method, so an overlay without it is no table there.
func (o *RowOverlay) EntryDoubles(i int) []float64 {
	if r, ok := o.rows[i]; ok && r.Doubles != nil {
		return r.Doubles
	}
	if d, ok := o.base.(interface{ EntryDoubles(int) []float64 }); ok && o.inBase(i) {
		return d.EntryDoubles(i)
	}
	return nil
}

// Base is the collection the overlay lies over: the install's own rows.
func (o *RowOverlay) Base() Collection { return o.base }

// InstallScale is the scale beneath the mods' factors: t itself where no mod
// changed one.
func InstallScale(t ScaleTable) ScaleTable {
	if o, ok := t.(*RowOverlay); ok {
		if base, ok := o.base.(ScaleTable); ok {
			return base
		}
	}
	return t
}

// WithFactors is the scale t where the entries that set names take the factors
// it gives, by their place among the seven an item is counted by; the others
// stay as t holds them. False for a table no row can be laid over.
func WithFactors(t ScaleTable, set map[int]map[int]float64) (ScaleTable, bool) {
	base, ok := t.(Collection)
	if !ok {
		return t, false
	}
	rows := map[int]OverlayRow{}
	for i, factors := range set {
		d := slices.Clone(t.EntryDoubles(i))
		for at, f := range factors {
			if firstFactorSlot+at >= len(d) {
				return t, false
			}
			d[firstFactorSlot+at] = f
		}
		rows[i] = OverlayRow{Name: base.EntryName(i), Params: base.EntryParams(i), Doubles: d}
	}
	return NewRowOverlay(base, rows), true
}

// OwnMaterialEntry is a material a mod adds: its number, the shipped material
// it starts from and the key item names spell it by.
type OwnMaterialEntry struct {
	Number, Base int
	Key          string
}

// WithOwnMaterials is the materials t with the entries of own past the shipped
// ones, each with the factors its base has in the install. False for a table no
// row can be laid over.
func WithOwnMaterials(t ScaleTable, own []OwnMaterialEntry) (ScaleTable, bool) {
	base, ok := t.(Collection)
	if !ok {
		return t, false
	}
	rows := map[int]OverlayRow{}
	for _, m := range own {
		rows[OwnMaterial(m.Number, m.Base)] = OverlayRow{Name: m.Key, Params: base.EntryParams(m.Base), Doubles: slices.Clone(InstallScale(t).EntryDoubles(m.Base))}
	}
	return NewRowOverlay(base, rows), true
}

// OwnMaterialsOf are the mods' own materials row of c takes at shape.
func OwnMaterialsOf(c Collection, row, shape int) []int {
	if o, ok := c.(*RowOverlay); ok && shape >= 0 && shape < CodeShapes {
		if r, ok := o.rows[row]; ok {
			return r.Own[shape]
		}
		return OwnMaterialsOf(o.base, row, shape)
	}
	return nil
}

// Factor is factor at of entry i of t, by the same place.
func Factor(t ScaleTable, i, at int) float64 { return scale(t, i, firstFactorSlot+at) }

// firstFactorSlot is where a tier's and a material's seven factors begin:
// price, weight, damage, to-hit, defence, absorption and magic capacity stand
// one after another (ITEM-LADDER-019).
const firstFactorSlot = scalePriceSlot

// BaseLen is the number of rows of the collection the overlay lies over.
func (o *RowOverlay) BaseLen() int {
	if o.base == nil {
		return 0
	}
	return o.base.Len()
}

// PairNumbers is the numbers the overlay row, else the base, holds for the pair.
func (o *RowOverlay) PairNumbers(row, shape, material int) PairNumbers {
	if r, ok := o.rows[row]; ok {
		return r.Pairs[PairKey{shape, material}]
	}
	if o.inBase(row) {
		return PairOf(o.base, row, shape, material)
	}
	return PairNumbers{}
}

var _ MaskTable = (*RowOverlay)(nil)
var _ PairTable = (*RowOverlay)(nil)
