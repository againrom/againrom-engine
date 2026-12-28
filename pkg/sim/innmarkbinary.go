package sim

import (
	"encoding/binary"
	"fmt"
)

// Form155 carries each item the Russian Inn enchant builder marked and where
// it stands; a kept dead body's row says its own. An unmarked World writes no form and keeps its bytes and hash.
const innMarkFormVersion byte = 155

const innMarkRecordLen = 9

// eachItemValue visits the World's items, then the saved objects' own values.
func (w *World) eachItemValue(visit func(itemPlace, *ItemInstance)) {
	w.eachOwnedItem(func(_ uint32, at itemPlace, item *ItemInstance) { visit(at, item) })
	if w.savedObjects != nil {
		for i := range w.savedObjects.Items {
			visit(itemPlace{itemOfSavedObject, uint32(i), 0}, &w.savedObjects.Items[i].Value.ItemInstance)
		}
	}
}

func (w *World) appendInnMarks(b []byte) []byte {
	ws := beginWrapper(b)
	le := binary.LittleEndian
	w.eachItemValue(func(at itemPlace, item *ItemInstance) {
		if item.innMarked {
			b = le.AppendUint32(le.AppendUint32(append(b, at.kind), at.a), at.b)
		}
	})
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
	// The rows stand in the walk's order, so a row out of order, named twice
	// or without an item is left over.
	next.eachItemValue(func(at itemPlace, item *ItemInstance) {
		if len(s) != 0 && at == (itemPlace{s[0], le.Uint32(s[1:]), le.Uint32(s[5:])}) {
			item.innMarked, s = true, s[innMarkRecordLen:]
		}
	})
	if len(s) != 0 {
		return fail()
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
