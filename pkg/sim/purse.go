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

// GoldFromWord reads signed gold from a Player, character or ground record.
func GoldFromWord(word uint32) int64 { return int64(int32(word)) }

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

const sackGoldFormVersion byte = 175
const sackGoldRowSize = 16

// Ground order is (Y, X). The same cell identifies a sack before and after
// a save binds it to an object. An edited ordinary gold field wins.
var sackGoldRows = formSection{
	version: sackGoldFormVersion, what: "sack gold", size: sackGoldRowSize,
	write: func(w *World, b []byte) []byte {
		for _, s := range w.sacks {
			if s.Gold != int64(int32(s.Gold)) {
				b = binary.LittleEndian.AppendUint32(b, uint32(s.X))
				b = binary.LittleEndian.AppendUint32(b, uint32(s.Y))
				b = binary.LittleEndian.AppendUint64(b, uint64(s.Gold))
			}
		}
		return b
	},
	read: func(w *World, rows []byte) bool {
		if len(rows) == 0 {
			return true
		}
		if len(rows)%sackGoldRowSize != 0 || len(rows)/sackGoldRowSize > len(w.sacks) {
			return false
		}
		w.sacks = slices.Clone(w.sacks)
		if w.savedObjects != nil {
			objects := *w.savedObjects
			objects.Sacks = slices.Clone(objects.Sacks)
			w.savedObjects = &objects
		}
		next := 0
		for ; len(rows) != 0; rows = rows[sackGoldRowSize:] {
			x := int32(binary.LittleEndian.Uint32(rows))
			y := int32(binary.LittleEndian.Uint32(rows[4:]))
			gold := int64(binary.LittleEndian.Uint64(rows[8:]))
			i := w.savedGroundIndex(x, y)
			if i < next || gold == int64(int32(gold)) {
				return false
			}
			next = i + 1
			s := &w.sacks[i]
			if s.Gold != GoldFromWord(PurseWord(gold)) {
				continue
			}
			if s.ObjectID != 0 {
				row := w.savedObjects.sack(s.ObjectID)
				if row == nil || row.Retired || row.Gold != s.Gold {
					return false
				}
				row.Gold = gold
			}
			s.Gold = gold
		}
		return true
	},
}
