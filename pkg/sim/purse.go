package sim

import "encoding/binary"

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
