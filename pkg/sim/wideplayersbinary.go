package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// widePlayersFormVersion carries a wider game's Player-indexed state past the
// first game's width: the relation's cells outside the first game's square in
// appendOuter's order, then each Player's purse from firstWidth on, then each
// Player's formation mode from firstWidth on. A World whose such cells all
// hold their constructed values writes no form, so every World that names no
// Player past 49 keeps its bytes and its hash.
const widePlayersFormVersion byte = 148

func (w *World) appendWidePlayers(b []byte) []byte {
	n := int(w.players())
	if n <= firstWidth {
		return b
	}
	ws := beginWrapper(b)
	b = w.relations.appendOuter(b)
	used := slices.ContainsFunc(b[ws.at:], func(c byte) bool { return c != 0 })
	for _, p := range w.purses[firstWidth:n] {
		b = binary.LittleEndian.AppendUint32(b, p)
		used = used || p != 0
	}
	for _, m := range w.formations[firstWidth:n] {
		b = append(b, m)
		used = used || m != formationDefault
	}
	if !used {
		return b[:ws.at]
	}
	return endWrapper(b, ws, widePlayersFormVersion)
}

func (w *World) unmarshalWidePlayers(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed wide Players section") }
	env, ok := readWrapper(data, widePlayersFormVersion)
	if !ok {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	s, n := env.section(), int(next.players())
	cells := n*n - relationLen
	if n <= firstWidth || len(s) != cells+5*(n-firstWidth) {
		return fail()
	}
	rel, ok := next.relations.withOuter(s[:cells])
	if !ok {
		return fail()
	}
	next.relations = rel
	at := cells
	for i := firstWidth; i < n; i++ {
		next.purses[i] = binary.LittleEndian.Uint32(s[at:])
		at += 4
	}
	copy(next.formations[firstWidth:n], s[at:])
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
