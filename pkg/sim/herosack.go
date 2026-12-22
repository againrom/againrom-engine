package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// heroSackFormVersion carries the ground sacks a session hero's death added
// to. A World with none writes no form, so older bytes keep their hash.
const heroSackFormVersion byte = 159

func (w *World) appendHeroSacks(b []byte) []byte {
	ws := beginWrapper(b)
	for i, s := range w.sacks {
		if s.heroes {
			b = binary.LittleEndian.AppendUint32(b, uint32(i))
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, heroSackFormVersion)
}

func (w *World) unmarshalHeroSacks(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed hero sack section") }
	env, ok := readWrapper(data, heroSackFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%4 != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.sacks = slices.Clone(next.sacks)
	for ; len(s) != 0; s = s[4:] {
		i := binary.LittleEndian.Uint32(s)
		if uint64(i) >= uint64(len(next.sacks)) {
			return fail()
		}
		next.sacks[i].heroes = true
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
