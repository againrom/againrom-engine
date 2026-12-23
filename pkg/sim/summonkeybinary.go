package sim

import "encoding/binary"

// summonKeyFormVersion carries the caster key of each summoned actor, which
// no entity record holds. A form without it holds no key, so every World this
// build wrote before it reads with every actor outside the summoned cap.
const summonKeyFormVersion byte = 131

var summonKeyRows = entityFact{version: summonKeyFormVersion, what: "summoned key", size: entityIndexLen + 4,
	held: func(w *World, i int) bool { return w.entities[i].summonKey != 0 },
	put: func(e *Entity, b []byte) []byte {
		return binary.LittleEndian.AppendUint32(b, uint32(e.summonKey))
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		e.summonKey = EntityID(binary.LittleEndian.Uint32(row))
		return e.summonKey != 0
	},
}.section()
