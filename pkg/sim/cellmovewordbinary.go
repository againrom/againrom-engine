package sim

import (
	"encoding/binary"
	"fmt"
)

const cellMoveWordFormVersion byte = 151
const cellMoveWordRecordLen = 8

func (w *World) appendCellMoveWords(b []byte) []byte {
	ws := beginWrapper(b)
	le := binary.LittleEndian
	for i, e := range w.entities {
		if e.CellMoveWord != 0 {
			b = le.AppendUint32(b, uint32(i))
			b = le.AppendUint32(b, uint32(e.CellMoveWord))
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, cellMoveWordFormVersion)
}

func (w *World) unmarshalCellMoveWords(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed cell move word section") }
	env, ok := readWrapper(data, cellMoveWordFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%cellMoveWordRecordLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	entities := append([]Entity(nil), next.entities...)
	le := binary.LittleEndian
	prior := int64(-1)
	for at := 0; at < len(s); at += cellMoveWordRecordLen {
		index, word := le.Uint32(s[at:]), le.Uint32(s[at+4:])
		if int64(index) <= prior || uint64(index) >= uint64(len(entities)) || word == 0 || word > 0xffff {
			return fail()
		}
		prior = int64(index)
		entities[index].CellMoveWord = uint16(word)
	}
	next.entities = entities
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
