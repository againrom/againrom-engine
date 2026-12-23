package sim

import "encoding/binary"

const cellMoveWordFormVersion byte = 151

var cellMoveWordRows = entityFact{version: cellMoveWordFormVersion, what: "cell move word", size: entityIndexLen + 4,
	held: func(w *World, i int) bool { return w.entities[i].CellMoveWord != 0 },
	put: func(e *Entity, b []byte) []byte {
		return binary.LittleEndian.AppendUint32(b, uint32(e.CellMoveWord))
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		word := binary.LittleEndian.Uint32(row)
		e.CellMoveWord = uint16(word)
		return word != 0 && word <= 0xffff
	},
}.section()
