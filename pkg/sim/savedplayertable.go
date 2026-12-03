package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// SavedPlayerPreferenceLen is the width of a second-game Player's preference
// bytes, and savedPlayerGradeIDs the number of its kill-grade bytes.
const (
	SavedPlayerPreferenceLen = 36
	savedPlayerGradeIDs      = 2560
	maxSavedPlayerTables     = 256
)

// SavedPlayerTable is what a LOAD held in the record of a second-game Player
// other than the local one: the Nth of Slot, its preference bytes and each
// nonzero kill-grade byte by its place.
type SavedPlayerTable struct {
	Slot       uint32
	Nth        uint16 `json:",omitempty"`
	Preference []byte
	Grades     [][2]uint16 `json:",omitempty"`
}

func savedPlayerTableOrder(a, b SavedPlayerTable) int {
	if a.Slot != b.Slot {
		return int(int64(a.Slot) - int64(b.Slot))
	}
	return int(a.Nth) - int(b.Nth)
}

func validSavedPlayerTables(rows []SavedPlayerTable) error {
	if len(rows) > maxSavedPlayerTables {
		return fmt.Errorf("sim: %d loaded Player tables exceed their bound", len(rows))
	}
	for i, r := range rows {
		if i > 0 && savedPlayerTableOrder(rows[i-1], r) >= 0 || len(r.Preference) != SavedPlayerPreferenceLen {
			return fmt.Errorf("sim: loaded Player table %d is malformed", i)
		}
		for j, g := range r.Grades {
			if g[0] >= savedPlayerGradeIDs || g[1] == 0 || g[1] > 0xff || j > 0 && g[0] <= r.Grades[j-1][0] {
				return fmt.Errorf("sim: loaded Player table %d has a malformed grade", i)
			}
		}
	}
	return nil
}

func cloneSavedPlayerTables(rows []SavedPlayerTable) []SavedPlayerTable {
	out := slices.Clone(rows)
	for i := range out {
		out[i].Preference, out[i].Grades = slices.Clone(out[i].Preference), slices.Clone(out[i].Grades)
	}
	return out
}

// ImportSavedPlayerTables replaces the loaded Player tables.
func (w *World) ImportSavedPlayerTables(rows []SavedPlayerTable) error {
	rows = cloneSavedPlayerTables(rows)
	slices.SortFunc(rows, savedPlayerTableOrder)
	if err := validSavedPlayerTables(rows); err != nil {
		return err
	}
	w.savedPlayerTables = rows
	return nil
}

// SavedPlayerTables is the loaded Player tables, by slot.
func (w *World) SavedPlayerTables() []SavedPlayerTable {
	return cloneSavedPlayerTables(w.savedPlayerTables)
}

// HoldsFormation reports a slot the World holds a formation of.
func (w *World) HoldsFormation(slot uint32) bool { return slot < w.players() }

// ImportPlayerFormation sets the formation of a Player slot without a saved
// Player carrier; false for a slot the World holds no formation of.
func (w *World) ImportPlayerFormation(slot uint32, mode uint8) bool {
	if w.hasSavedFormations() || slot >= w.players() {
		return false
	}
	w.formations[slot] = mode
	return true
}

func appendSavedPlayerTables(b []byte, rows []SavedPlayerTable) []byte {
	b = append(b, byte(len(rows)-1))
	for _, r := range rows {
		b = binary.LittleEndian.AppendUint32(b, r.Slot)
		b = binary.LittleEndian.AppendUint16(b, r.Nth)
		b = append(b, r.Preference...)
		b = binary.LittleEndian.AppendUint16(b, uint16(len(r.Grades)))
		for _, g := range r.Grades {
			b = binary.LittleEndian.AppendUint16(b, g[0])
			b = append(b, byte(g[1]))
		}
	}
	return b
}

// decodeSavedPlayerTables reads rows from s and answers the bytes past them.
func decodeSavedPlayerTables(s []byte) ([]SavedPlayerTable, []byte, bool) {
	const fixed = 8 + SavedPlayerPreferenceLen
	if len(s) < 1 {
		return nil, nil, false
	}
	n := int(s[0]) + 1
	s = s[1:]
	var rows []SavedPlayerTable
	for range n {
		if len(s) < fixed {
			return nil, nil, false
		}
		r := SavedPlayerTable{Slot: binary.LittleEndian.Uint32(s), Nth: binary.LittleEndian.Uint16(s[4:]),
			Preference: slices.Clone(s[6 : fixed-2])}
		grades := int(binary.LittleEndian.Uint16(s[fixed-2:]))
		s = s[fixed:]
		if grades > savedPlayerGradeIDs || len(s) < 3*grades {
			return nil, nil, false
		}
		for range grades {
			r.Grades = append(r.Grades, [2]uint16{binary.LittleEndian.Uint16(s), uint16(s[2])})
			s = s[3:]
		}
		rows = append(rows, r)
	}
	return rows, s, validSavedPlayerTables(rows) == nil
}
