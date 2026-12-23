package mapload

import (
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// sessionMap reports a map for several players: its mode word above 1, as a
// signed number (R2-ENGINE-2651).
func sessionMap(m *alm.Map) bool { return m != nil && int32(m.Meta.Word70) > 1 }

// SelfMark is what the map gives the Self loop: the gate, type-0 dword 0x84
// above 1, and the slot of the first type-5 record, in file order, whose name
// is exactly Self, 0 for none (R2-ENGINE-4044).
func SelfMark(m *alm.Map) (runs bool, self uint32) {
	if self = playerNamed(m, "Self"); self == 0 {
		return false, 0
	}
	return sessionMap(m), self
}

// RosterMarks are the slots of the map Players a network seat's relations come
// from (R2-ENGINE-4864).
func RosterMarks(m *alm.Map) sim.RosterMarks {
	return sim.RosterMarks{Self: playerNamed(m, "Self"), Red: playerNamed(m, "Red"), Blue: playerNamed(m, "Blue")}
}

// playerNamed is the slot of the first type-5 record named exactly name, 0 for
// none.
func playerNamed(m *alm.Map, name string) uint32 {
	if m == nil {
		return 0
	}
	for i, g := range m.Groups {
		if g.Name == name {
			return uint32(i + 1)
		}
	}
	return 0
}

// Outposts is what the map gives the type-10 pass: the gate, type-0 dword
// 0x84 above 1 (R2-ENGINE-509); and the type-10 entries in file order.
// An entry names its action by position; the entry carries the action slot
// that position has (R2-ENGINE-1670), and none past the array.
func Outposts(m *alm.Map, t *Table) sim.OutpostMap {
	if m == nil {
		return sim.OutpostMap{Rule: sim.MapOutpostRule}
	}
	out := sim.OutpostMap{Runs: sessionMap(m), Rule: sim.MapOutpostRule}
	entries, _ := m.OutpostEntries()
	var actions []alm.ScriptNode
	if src, err := m.Script(); err == nil && len(entries) != 0 {
		actions = src.Actions
	}
	for _, e := range entries {
		entry := sim.OutpostEntry{Group: e.Group, Percent: e.Percent, Flags: e.Flags, Action: sim.OutpostNoAction}
		if slot, ok := actionSlot(actions, uint32(e.Action)); ok {
			entry.Action = slot
		}
		out.Entries = append(out.Entries, entry)
	}
	return out
}
