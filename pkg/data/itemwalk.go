package data

import "iter"

// CatalogueRow is one named row of an armour, shield or weapon collection with
// what the item walks read of it: its parameters, the class its codes compose
// with and the material masks that say which (shape, material) pairs exist.
type CatalogueRow struct {
	Row    int
	Name   string
	Params []int32
	Class  int
	Masks  [ShopShapes]uint16
}

// CatalogueRows is the one walk of an item collection: every row from 1 that
// has a name, in row order. A collection that carries no mask block yields
// rows whose masks admit no pair. The shop candidate pool, the editor's item
// list and the best-gear picks all read the item catalogue through it.
func CatalogueRows(c Collection, class ShopClass) iter.Seq[CatalogueRow] {
	return func(yield func(CatalogueRow) bool) {
		if c == nil || class == nil {
			return
		}
		masks, _ := c.(MaskTable)
		for row := 1; row < c.Len(); row++ {
			name := c.EntryName(row)
			if name == "" {
				continue
			}
			p := c.EntryParams(row)
			r := CatalogueRow{Row: row, Name: name, Params: p, Class: class(p)}
			if masks != nil {
				r.Masks = ItemMasks(masks, row)
			}
			if !yield(r) {
				return
			}
		}
	}
}

// Pairs are the (shape, material) pairs the row's masks admit, shapes in
// order and materials in order within a shape.
func (r CatalogueRow) Pairs() iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		for shape, mask := range r.Masks {
			for material := range ShopMaterials {
				if mask&(1<<uint(material)) != 0 && !yield(shape, material) {
					return
				}
			}
		}
	}
}

// BuiltPairs are every (shape, material) pair the scale tables name, whatever
// the masks admit: the items the item tables can build, shapes in order and
// materials in order within a shape.
func BuiltPairs(shapes, materials ScaleTable) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		if shapes == nil || materials == nil {
			return
		}
		for shape := range shapes.Len() {
			for material := range materials.Len() {
				if !yield(shape, material) {
					return
				}
			}
		}
	}
}

// FirstPair is the first pair the row admits; (0, 0) when it admits none.
func (r CatalogueRow) FirstPair() (shape, material int) {
	for s, m := range r.Pairs() {
		return s, m
	}
	return 0, 0
}

// Code is the item code of the row at shape and material.
func (r CatalogueRow) Code(shape, material int) ItemCode {
	return ComposeItemCode(material, r.Class, shape, r.Row)
}

// MaterialDefence is the factor by which the material scales the protection
// and the defence of a piece: the material's rank among its table.
func MaterialDefence(materials ScaleTable, material int) float64 {
	return scale(materials, material, scaleDefenceSlot)
}

// ComposedItemName is the name the item tables compose for the code: the
// quality, material and row words, as an item cell spells it.
func ComposedItemName(c ItemCode, shapes, materials ScaleTable, weapons, shields, armors Collection) string {
	return codeItemName(c, shapes, ItemRows(c, weapons, shields, armors, materials))
}
