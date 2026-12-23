package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// sackOrderFormVersion carries the order the ground sacks of a session map were
// laid in. A World with none laid writes no form, so older bytes keep their hash.
const sackOrderFormVersion byte = 166

// sackOrderLen is one laid sack: its uint32 index and its uint32 place.
const sackOrderLen = 8

func (w *World) appendSackOrder(b []byte) []byte {
	ws := beginWrapper(b)
	for i, s := range w.sacks {
		if s.laid != 0 {
			b = binary.LittleEndian.AppendUint32(b, uint32(i))
			b = binary.LittleEndian.AppendUint32(b, s.laid)
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, sackOrderFormVersion)
}

func (w *World) unmarshalSackOrder(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed sack order section") }
	env, ok := readWrapper(data, sackOrderFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%sackOrderLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.sacks = slices.Clone(next.sacks)
	for ; len(s) != 0; s = s[sackOrderLen:] {
		i := binary.LittleEndian.Uint32(s)
		if uint64(i) >= uint64(len(next.sacks)) {
			return fail()
		}
		next.sacks[i].laid = binary.LittleEndian.Uint32(s[4:])
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
