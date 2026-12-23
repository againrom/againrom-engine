package sim

import "encoding/binary"

const areaHitFormVersion byte = 141

var areaHitRows = entityFact{version: areaHitFormVersion, what: "area hit count", size: entityIndexLen + 4,
	held: func(w *World, i int) bool { return w.entities[i].AreaHitCount != 0 },
	put: func(e *Entity, b []byte) []byte {
		return binary.LittleEndian.AppendUint32(b, uint32(e.AreaHitCount))
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		e.AreaHitCount = int32(binary.LittleEndian.Uint32(row))
		return e.AreaHitCount != 0
	},
}.section()
