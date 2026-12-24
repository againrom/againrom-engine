package game

import (
	"encoding/binary"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// TestSavedCastsOfReadsEachStageOfACast: a saved unit's cast at a cell is read
// at every stage its record can hold it. Controls: a unit with no cast, a cast
// that names an item and one whose Spell the file does not hold read as none.
func TestSavedCastsOfReadsEachStageOfACast(t *testing.T) {
	const key = 0x5000
	cast := func(c sim.OriginalBookCast) []sim.OriginalBookCast {
		c.Entity, c.Spell, c.AtCell = 7, 3, true
		return []sim.OriginalBookCast{c}
	}
	ordered := func(c sim.OriginalBookCast) []sim.OriginalBookCast {
		c.X, c.Y = 21, 22
		return cast(c)
	}
	running := func(c sim.OriginalBookCast) []sim.OriginalBookCast {
		c.X, c.Y = 31, 32
		return cast(c)
	}
	for _, tc := range []struct {
		name                          string
		command, action, phase, count uint32
		kind, progress                byte
		spell                         uint32
		item                          bool
		want                          []sim.OriginalBookCast
		wait                          uint16
	}{
		{name: "no cast", command: 1, spell: key},
		{name: "ordered, not read by the group pass", command: 0xe, spell: key, want: ordered(sim.OriginalBookCast{Stored: true})},
		{name: "refused, a victim in reach", command: 0xe, action: 3, kind: 6, progress: 1, spell: key, want: ordered(sim.OriginalBookCast{Ordered: true, Refused: true})},
		{name: "prepared", command: 0xe, kind: 9, spell: key, want: ordered(sim.OriginalBookCast{Ordered: true})},
		{name: "prepared, the caster steps", command: 0xe, action: 1, kind: 9, progress: 3, spell: key, want: ordered(sim.OriginalBookCast{Ordered: true})},
		{name: "begun, not tried", command: 0xe, action: 0xe, kind: 9, progress: 2, spell: key, want: running(sim.OriginalBookCast{Ordered: true})},
		{name: "in its wind-up", command: 0xe, action: 0xe, phase: 5, count: 9, kind: 9, progress: 2, spell: key, want: running(sim.OriginalBookCast{Countdown: 9})},
		{name: "in its recovery", command: 0xe, action: 0xe, phase: 7, count: 4, kind: 9, progress: 2, spell: key, wait: 4},
		{name: "a scroll's", command: 0xe, kind: 0, spell: key, item: true},
		{name: "a Spell the file does not hold", command: 0xe, kind: 9, spell: key + 1},
	} {
		order := make([]byte, 0xb8)
		order[8], order[9], order[0x3c], order[0x3d] = tc.kind, tc.progress, 21, 22
		binary.LittleEndian.PutUint32(order[0x30:], tc.spell)
		r := &sav.DocumentRecordData{Class: "Human", Values: []sav.DocumentValueData{
			{Name: "U60", Value: 31}, {Name: "U61", Value: 32}, {Name: "U64", Value: tc.spell}, {Name: "U6C", Value: tc.count}, {Name: "U136"}}}
		if tc.item {
			r.RefSlots = []sav.DocumentRefsData{{Name: "U68", Objects: []uint16{12}}}
		}
		casts, wait := savedCastsOf(r, 7, tc.command, tc.action, tc.phase, order, nil, map[uint32]uint32{key: 3})
		if !slices.Equal(casts, tc.want) || wait != tc.wait {
			t.Errorf("%s: read %+v and a recovery of %d, want %+v and %d", tc.name, casts, wait, tc.want, tc.wait)
		}
	}
}
