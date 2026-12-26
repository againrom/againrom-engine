package sim

import (
	"encoding/binary"
	"slices"

	"againrom/pkg/intmath"
)

// purseFormVersion carries every actor's non-zero Purse. A World with none
// writes no form, so every World before a map authors a unit's gold keeps its
// bytes.
const purseFormVersion byte = 137

var purseRows = entityFact{version: purseFormVersion, what: "purse", size: entityIndexLen + 4,
	held: func(w *World, i int) bool { return w.entities[i].Purse != 0 },
	put:  func(e *Entity, b []byte) []byte { return binary.LittleEndian.AppendUint32(b, e.Purse) },
	take: func(_ *World, e *Entity, row []byte) bool {
		e.Purse = binary.LittleEndian.Uint32(row)
		return e.Purse != 0
	},
}.section()

// PurseWord projects a balance onto the signed Money field. A wider
// balance has the nearest endpoint as its ordinary value so a change
// to the word can invalidate the extended row.
func PurseWord(balance int64) uint32 { return uint32(intmath.Clamp32(balance)) }

// The World form and the SAVX policy share these rows. Each row names
// a native player slot and its full signed balance. A negative Money
// word from an older save needs no row.
const balanceFormVersion byte = 174
const balanceRowSize = 12

var balanceRows = formSection{
	version: balanceFormVersion, what: "player balance", size: balanceRowSize,
	write: func(w *World, b []byte) []byte {
		for slot, gold := range w.purses {
			if gold != int64(int32(gold)) {
				b = binary.LittleEndian.AppendUint32(b, uint32(slot))
				b = binary.LittleEndian.AppendUint64(b, uint64(gold))
			}
		}
		return b
	},
	read: func(w *World, rows []byte) bool {
		if len(rows)%balanceRowSize != 0 {
			return false
		}
		var next uint32
		players, _ := w.SavedGroupPlayers()
		for ; len(rows) != 0; rows = rows[balanceRowSize:] {
			slot := binary.LittleEndian.Uint32(rows)
			gold := int64(binary.LittleEndian.Uint64(rows[4:]))
			if slot < next || slot >= w.players() || gold == int64(int32(gold)) {
				return false
			}
			next = slot + 1
			// A Player edit takes precedence over its matching extension.
			// A slot without a Player has no ordinary word to compare.
			if w.Purse(slot) != PurseWord(gold) &&
				slices.ContainsFunc(players, func(p SavedGroupPlayer) bool { return p.Slot == slot }) {
				continue
			}
			w.purses[slot] = gold
		}
		return true
	},
}
