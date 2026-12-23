package sim

import "encoding/binary"

const blessMarkFormVersion byte = 152

// blessMarkRows writes each unit's Bless mark while it still pauses the
// support level; a mark past blessPauseTicks decides nothing and is left out.
var blessMarkRows = entityFact{version: blessMarkFormVersion, what: "Bless mark", size: entityIndexLen + 8,
	held: (*World).blessPaused,
	put: func(e *Entity, b []byte) []byte {
		return binary.LittleEndian.AppendUint64(b, e.blessPrepared-1)
	},
	take: func(next *World, e *Entity, row []byte) bool {
		tick := binary.LittleEndian.Uint64(row)
		e.blessPrepared = tick + 1
		return tick <= next.tick && next.tick-tick <= blessPauseTicks
	},
}.section()
