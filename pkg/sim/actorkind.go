package sim

import "encoding/binary"

// actorKindFormVersion carries every actor's non-zero kind word and main
// skill. The first game's actors hold neither, so its Worlds write no form
// and keep their bytes.
const actorKindFormVersion byte = 139

// actorKindRows holds each actor's kind word and main skill.
var actorKindRows = entityFact{version: actorKindFormVersion, what: "actor kind", size: entityIndexLen + 6,
	held: func(w *World, i int) bool { return w.entities[i].KindWord != 0 || w.entities[i].MainSkill != 0 },
	put: func(e *Entity, b []byte) []byte {
		b = binary.LittleEndian.AppendUint16(b, e.KindWord)
		return binary.LittleEndian.AppendUint32(b, uint32(e.MainSkill))
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		e.KindWord, e.MainSkill = binary.LittleEndian.Uint16(row), int32(binary.LittleEndian.Uint32(row[2:]))
		return e.KindWord != 0 || e.MainSkill != 0
	},
}.section()
