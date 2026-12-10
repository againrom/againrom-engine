package sim

import (
	"encoding/binary"
	"fmt"
)

const blessMarkFormVersion byte = 152
const blessMarkRecordLen = 12

// appendBlessMarks writes each unit's Bless mark while it still pauses the
// support level; a mark past blessPauseTicks decides nothing and is left out.
func (w *World) appendBlessMarks(b []byte) []byte {
	ws := beginWrapper(b)
	le := binary.LittleEndian
	for i := range w.entities {
		if w.blessPaused(i) {
			b = le.AppendUint32(b, uint32(i))
			b = le.AppendUint64(b, w.entities[i].blessPrepared-1)
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, blessMarkFormVersion)
}

func (w *World) unmarshalBlessMarks(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed Bless mark section") }
	env, ok := readWrapper(data, blessMarkFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%blessMarkRecordLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	entities := append([]Entity(nil), next.entities...)
	le := binary.LittleEndian
	prior := int64(-1)
	for at := 0; at < len(s); at += blessMarkRecordLen {
		index, tick := le.Uint32(s[at:]), le.Uint64(s[at+4:])
		if int64(index) <= prior || uint64(index) >= uint64(len(entities)) || tick > next.tick || next.tick-tick > blessPauseTicks {
			return fail()
		}
		prior = int64(index)
		entities[index].blessPrepared = tick + 1
	}
	next.entities = entities
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
