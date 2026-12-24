package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// diaryRows is the length of the Units collection, which sizes the Player's
// Diary arrays.
func diaryRows(t *Table) int {
	if t == nil || t.Units == nil {
		return 0
	}
	return t.Units.Len()
}

// firstLookRow is the first Units row that shares row's type and face; zero when row is its own first or the table
// holds no pair for it. Rows of one look repeat only where a table lists a look
// twice.
func firstLookRow(t *Table, row int) uint16 {
	if t == nil || t.Units == nil || row <= 0 || row >= t.Units.Len() {
		return 0
	}
	typeID, face, ok := data.UnitKeyPair(t.Units.EntryParams(row))
	if !ok {
		return 0
	}
	if first := data.FindUnit(t.Units, typeID, face); first > 0 && first < row {
		return uint16(first)
	}
	return 0
}

// DiaryFold maps every named Units row that repeats an earlier row's type and
// face to the first row of that look. The first game's table has none.
func DiaryFold(t *Table) map[uint16]uint16 {
	if t == nil || t.Units == nil {
		return nil
	}
	var out map[uint16]uint16
	for row := 1; row < t.Units.Len() && row <= maxTokenRow; row++ {
		if t.Units.EntryName(row) == "" {
			continue
		}
		if first := firstLookRow(t, row); first != 0 {
			if out == nil {
				out = map[uint16]uint16{}
			}
			out[uint16(row)] = first
		}
	}
	return out
}

// diaryCounted maps every named Units row whose kills are counted under another
// row to that one: the first row of its server id, or of its look's when the
// row has none (R2-ENGINE-772, DIV-4990). The first game counts by look.
func diaryCounted(t *Table) map[uint16]uint16 {
	if t == nil || t.Units == nil {
		return nil
	}
	byID := map[int32]uint16{}
	keyed := func(row int) (int32, bool) {
		if t.ClassPlacementFields() || !serverKeyed(t, row) {
			return 0, false
		}
		return data.UnitServerID(t.Units.EntryParams(row))
	}
	var out map[uint16]uint16
	for row := 1; row < t.Units.Len() && row <= maxTokenRow; row++ {
		if t.Units.EntryName(row) == "" {
			continue
		}
		to := uint16(row)
		id, ok := keyed(row)
		if first := firstLookRow(t, row); !ok && first != 0 {
			to = first
			id, ok = keyed(int(first))
		}
		if held, taken := byID[id]; ok && taken {
			to = held
		} else if ok {
			byID[id] = to
		}
		if to != uint16(row) {
			if out == nil {
				out = map[uint16]uint16{}
			}
			out[uint16(row)] = to
		}
	}
	return out
}

// diaryUnits names the definition row and face each placement resolved to, keyed
// by the map unit id the placement carries.
func diaryUnits(units []alm.Unit, t *Table) map[uint16]sim.DiaryUnit {
	out := make(map[uint16]sim.DiaryUnit, len(units))
	// The Diary reads the first placement of an id whose row fits its byte; a
	// wider row stands for the id until such a placement follows.
	for _, u := range units {
		r := Resolve(u, t)
		if u.UnitID == 0 || !r.Found() || r.Index > maxTokenRow {
			continue
		}
		if held, taken := out[u.UnitID]; taken && (held.Row <= 255 || r.Index > 255) {
			continue
		}
		out[u.UnitID] = diaryUnit(t, r.Index, uint8(u.ClassSubID))
	}
	return out
}

func diaryUnit(t *Table, row int, face uint8) sim.DiaryUnit {
	key := row
	if first := firstLookRow(t, row); first != 0 {
		key = int(first)
	}
	return sim.DiaryUnit{Row: uint16(row), Face: face, NoServerKey: !serverKeyed(t, key)}
}

// diaryTypes names the Units row of each creature type a body made in play has,
// the row its SAVE record takes (unplacedUnitRow).
func diaryTypes(t *Table) map[int32]sim.DiaryUnit {
	out := map[int32]sim.DiaryUnit{}
	for i := 1; i < diaryRows(t); i++ {
		_, d, ok := unitRowDef(t.Units, i)
		if _, held := out[d.TypeID]; !ok || held {
			continue
		}
		if row, def, ok := unplacedUnitRow(t.Units, d.TypeID); ok && row <= maxTokenRow {
			out[d.TypeID] = diaryUnit(t, row, uint8(def.Face))
		}
	}
	return out
}

// serverKeyed reports whether Units row row states a server id in 1..0x9ff,
// the range a server-keyed Diary counts.
func serverKeyed(t *Table, row int) bool {
	if t == nil || t.Units == nil || row < 0 || row >= t.Units.Len() {
		return false
	}
	id, ok := data.UnitServerID(t.Units.EntryParams(row))
	return ok && uint16(id) >= 1 && uint16(id) <= 0x9ff
}
