package data

import "slices"

// RowEdit changes cells of one row of a collection: parameter slots, and
// trailing strings by position. An absent entry leaves the cell as it is.
type RowEdit struct {
	Params map[int]int32
	Cells  map[int]string
}

// NewEditedRows lays edits, keyed by row index, over base: each edited row is
// an overlay row of the base row's name and cells with the edit applied, so
// the length, the names and every other row stay. An index outside the base,
// a negative slot and a parameter slot past the row's width are ignored; a
// string position past the row's strings extends them with empty strings.
func NewEditedRows(base Collection, edits map[int]RowEdit) *RowOverlay {
	rows := map[int]OverlayRow{}
	for i, edit := range edits {
		if base == nil || i < 1 || i >= base.Len() {
			continue
		}
		r := OverlayRow{Name: base.EntryName(i), Params: slices.Clone(base.EntryParams(i)), Strings: slices.Clone(base.EntryStrings(i))}
		for slot, v := range edit.Params {
			if slot >= 0 && slot < len(r.Params) {
				r.Params[slot] = v
			}
		}
		for pos, v := range edit.Cells {
			if pos < 0 {
				continue
			}
			for len(r.Strings) <= pos {
				r.Strings = append(r.Strings, "")
			}
			r.Strings[pos] = v
		}
		rows[i] = r
	}
	return NewRowOverlay(base, rows)
}

// The Humans parameter slots that name a person's class and figure, and the
// positions of the ten equipment cells a Humans row carries after its
// parameters: the weapon, the shield, then eight armour and jewellery cells.
const (
	HumanSlotTypeID = 16
	HumanSlotFace   = 17
	HumanSlotGender = 18

	HumanCellWeapon    = 0
	HumanCellShield    = 1
	HumanCellArmour    = 2
	HumanCellCount     = 10
	HumanSlotsRequired = HumanSlotGender + 1
)
