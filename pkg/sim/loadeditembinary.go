package sim

import (
	"encoding/binary"

	"againrom/pkg/itemvalue"
)

// eachLoadedItem visits the loaded bytes of every Item value the World holds:
// the containers, then the saved objects' own values.
func (w *World) eachLoadedItem(visit func(uint32, *itemvalue.Bytes)) {
	var next uint32
	w.eachItemValue(func(o uint32, _ uint16, _ SavedObjectID, _ **NativeItemRecord, v *itemvalue.Bytes) {
		visit(o, v)
		next = o + 1
	})
	if w.savedObjects == nil {
		return
	}
	for i := range w.savedObjects.Items {
		visit(next+uint32(i), &w.savedObjects.Items[i].Value.LoadedWord)
	}
}

// loadedItemRows is each nonzero half of a loaded value, the loaded bytes and
// the own capacity, with its place in the visit.
func (w *World) loadedItemRows() (loaded, capacity [][2]uint32) {
	w.eachLoadedItem(func(o uint32, v *itemvalue.Bytes) {
		l, c := v.Halves()
		if l != 0 {
			loaded = append(loaded, [2]uint32{o, l})
		}
		if c != 0 {
			capacity = append(capacity, [2]uint32{o, c})
		}
	})
	return loaded, capacity
}

func appendLoadedItemRows(b []byte, rows [][2]uint32) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(len(rows)))
	for _, r := range rows {
		b = binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(b, r[0]), r[1])
	}
	return b
}

// readLoadedItemRows gives w's Items the rows of one half at the start of s
// and answers the bytes past them.
func (w *World) readLoadedItemRows(s []byte, capacity bool) ([]byte, bool) {
	if len(s) < 4 {
		return nil, false
	}
	n := uint64(binary.LittleEndian.Uint32(s))
	if s = s[4:]; n == 0 || n > uint64(len(s)/8) {
		return nil, false
	}
	rows, rest, whole := s[:8*n], s[8*n:], true
	w.eachLoadedItem(func(o uint32, v *itemvalue.Bytes) {
		if len(rows) != 0 && binary.LittleEndian.Uint32(rows) == o {
			l, c := v.Halves()
			if half := binary.LittleEndian.Uint32(rows[4:]); capacity {
				c = half
			} else {
				l = half
			}
			value, ok := itemvalue.Join(l, c)
			*v, rows, whole = value, rows[8:], whole && ok
		}
	})
	return rest, whole && len(rows) == 0
}
