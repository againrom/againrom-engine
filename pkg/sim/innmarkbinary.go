package sim

import (
	"encoding/binary"
	"fmt"
)

// Form155 carries each item the Russian Inn enchant builder marked and where
// it stands. An unmarked World writes no form and keeps its bytes and hash.
const innMarkFormVersion byte = 155

const innMarkRecordLen = 9

const (
	innMarkSack byte = iota + 1
	innMarkCarried
	innMarkWorn
	innMarkScroll
	innMarkSavedObject
	innMarkBodyWorn
	innMarkBodyCarried
)

type innMarkPlace struct {
	kind byte
	a, b uint32
}

func innMarkBefore(x, y innMarkPlace) bool {
	if x.kind != y.kind {
		return x.kind < y.kind
	}
	if x.a != y.a {
		return x.a < y.a
	}
	return x.b < y.b
}

func (w *World) appendInnMarks(b []byte) []byte {
	ws := beginWrapper(b)
	le := binary.LittleEndian
	record := func(kind byte, a, c int) {
		b = append(b, kind)
		b = le.AppendUint32(b, uint32(a))
		b = le.AppendUint32(b, uint32(c))
	}
	for i := range w.sacks {
		for j, item := range w.sacks[i].ItemInstances {
			if item.innMarked {
				record(innMarkSack, i, j)
			}
		}
	}
	for i := range w.carried {
		for j, stack := range w.carried[i] {
			if stack.innMarked {
				record(innMarkCarried, i, j)
			}
		}
	}
	for i := range w.equipment {
		for j, item := range w.equipment[i] {
			if item.innMarked {
				record(innMarkWorn, i, j)
			}
		}
	}
	for i, c := range w.scrollCasts {
		if c.Item.innMarked {
			record(innMarkScroll, i, 0)
		}
	}
	if w.savedObjects != nil {
		for i, item := range w.savedObjects.Items {
			if item.Value.innMarked {
				record(innMarkSavedObject, i, 0)
			}
		}
	}
	for i, body := range w.passiveBodies {
		for j, item := range body.Worn {
			if item.innMarked {
				record(innMarkBodyWorn, i, j)
			}
		}
		for j, stack := range body.Carried {
			if stack.innMarked {
				record(innMarkBodyCarried, i, j)
			}
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, innMarkFormVersion)
}

func (w *World) unmarshalInnMarks(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed Inn enchant mark section") }
	env, ok := readWrapper(data, innMarkFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%innMarkRecordLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	le := binary.LittleEndian
	var prior innMarkPlace
	for at := 0; at < len(s); at += innMarkRecordLen {
		place := innMarkPlace{kind: s[at], a: le.Uint32(s[at+1:]), b: le.Uint32(s[at+5:])}
		if place.kind < innMarkSack || place.kind > innMarkBodyCarried || at > 0 && !innMarkBefore(prior, place) {
			return fail()
		}
		prior = place
		a, c := int(place.a), int(place.b)
		switch place.kind {
		case innMarkSack:
			if a >= len(next.sacks) || c >= len(next.sacks[a].ItemInstances) {
				return fail()
			}
			next.sacks[a].ItemInstances[c].innMarked = true
		case innMarkCarried:
			if a >= len(next.carried) || c >= len(next.carried[a]) {
				return fail()
			}
			next.carried[a][c].innMarked = true
		case innMarkWorn:
			if a >= len(next.equipment) || c >= EquipSlots {
				return fail()
			}
			next.equipment[a][c].innMarked = true
		case innMarkScroll:
			if a >= len(next.scrollCasts) || c != 0 {
				return fail()
			}
			next.scrollCasts[a].Item.innMarked = true
		case innMarkSavedObject:
			if next.savedObjects == nil || a >= len(next.savedObjects.Items) || c != 0 {
				return fail()
			}
			next.savedObjects.Items[a].Value.innMarked = true
		case innMarkBodyWorn:
			if a >= len(next.passiveBodies) || c >= EquipSlots {
				return fail()
			}
			next.passiveBodies[a].Worn[c].innMarked = true
		case innMarkBodyCarried:
			if a >= len(next.passiveBodies) || c >= len(next.passiveBodies[a].Carried) {
				return fail()
			}
			next.passiveBodies[a].Carried[c].innMarked = true
		}
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
