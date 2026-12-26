package sim

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/scriptprofile"
)

// widePlayersFormVersion carries a wider game's Player-indexed state past the
// first game's width: the relation's cells outside the first game's square in
// scriptprofile.OuterCellAt's order, then each playerVectors row from
// firstWidth on, in table order. A World whose such cells all hold their
// constructed values writes no form, so every World that names no Player past
// 49 keeps its bytes and its hash.
const widePlayersFormVersion byte = 148

// playerSlots is the view of a World's per-Player vectors a playerVector row
// reads and writes. The byte form's decoder builds one over arrays of its own
// before a World exists.
type playerSlots struct {
	purses     *[scriptprofile.MaxPlayers]int64
	formations *[scriptprofile.MaxPlayers]uint8
}

func (w *World) playerSlots() playerSlots {
	return playerSlots{purses: &w.purses, formations: &w.formations}
}

// playerVector describes one per-Player vector of the byte form: its width in
// bytes per Player, its writer and reader for Player i, and whether Player i
// holds the constructed value. Every carrier of the vector (the base form up
// to firstWidth, the wide Players form from it on, the current-world policy)
// goes through putRange, getRange and idleRange, so a new vector is one row.
type playerVector struct {
	width int
	put   func(s playerSlots, dst []byte, i int)
	get   func(s playerSlots, src []byte, i int)
	idle  func(s playerSlots, i int) bool
}

const (
	vectorPurse = iota
	vectorFormation
)

// playerVectors lists the vectors in the wide form's order.
var playerVectors = [...]playerVector{
	vectorPurse: {
		width: 4,
		put:   func(s playerSlots, dst []byte, i int) { binary.LittleEndian.PutUint32(dst, PurseWord(s.purses[i])) },
		get:   func(s playerSlots, src []byte, i int) { s.purses[i] = GoldFromWord(binary.LittleEndian.Uint32(src)) },
		idle:  func(s playerSlots, i int) bool { return s.purses[i] == 0 },
	},
	vectorFormation: {
		width: 1,
		put:   func(s playerSlots, dst []byte, i int) { dst[0] = s.formations[i] },
		get:   func(s playerSlots, src []byte, i int) { s.formations[i] = src[0] },
		idle:  func(s playerSlots, i int) bool { return s.formations[i] == formationDefault },
	},
}

// span is the bytes the vector takes for Players from through to-1.
func (v playerVector) span(from, to int) int { return v.width * max(to-from, 0) }

// putRange writes Players from through to-1 into dst, v.width bytes each.
func (v playerVector) putRange(s playerSlots, dst []byte, from, to int) {
	for i := from; i < to; i++ {
		v.put(s, dst[(i-from)*v.width:], i)
	}
}

// getRange reads Players from through to-1 out of src.
func (v playerVector) getRange(s playerSlots, src []byte, from, to int) {
	for i := from; i < to; i++ {
		v.get(s, src[(i-from)*v.width:], i)
	}
}

// idleRange reports whether every Player from through to-1 holds the
// constructed value.
func (v playerVector) idleRange(s playerSlots, from, to int) bool {
	for i := from; i < to; i++ {
		if !v.idle(s, i) {
			return false
		}
	}
	return true
}

func (w *World) appendWidePlayers(b []byte) []byte {
	n := int(w.players())
	if n <= firstWidth {
		return b
	}
	ws := beginWrapper(b)
	b = w.relations.appendOuter(b)
	used := slices.ContainsFunc(b[ws.at:], func(c byte) bool { return c != 0 })
	s := w.playerSlots()
	for _, v := range playerVectors {
		at := len(b)
		b = append(b, make([]byte, v.span(firstWidth, n))...)
		v.putRange(s, b[at:], firstWidth, n)
		used = used || !v.idleRange(s, firstWidth, n)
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
	cells := scriptprofile.OuterCellCount(n)
	want := cells
	for _, v := range playerVectors {
		want += v.span(firstWidth, n)
	}
	if n <= firstWidth || len(s) != want {
		return fail()
	}
	rel, ok := next.relations.withOuter(s[:cells])
	if !ok {
		return fail()
	}
	next.relations = rel
	slots, at := next.playerSlots(), cells
	for _, v := range playerVectors {
		v.getRange(slots, s[at:], firstWidth, n)
		at += v.span(firstWidth, n)
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
