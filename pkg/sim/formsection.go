package sim

import (
	"encoding/binary"
	"fmt"
)

// formSection is a World form wrapper whose section is rows of one size: the
// one codec of that frame. A World with no row writes no form and keeps its
// bytes and hash. A section is a value of this type and a row of formWrappers.
type formSection struct {
	version byte
	what    string // names the section in its refusal
	size    int    // bytes of a row
	// write appends the rows the World holds.
	write func(w *World, b []byte) []byte
	// read puts the rows into next, the World of the wrapped form, and
	// refuses rows that write cannot have written.
	read func(next *World, rows []byte) bool
}

func (s formSection) appendRows(w *World, b []byte) []byte {
	ws := beginWrapper(b)
	if b = s.write(w, b); len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, s.version)
}

func (s formSection) unmarshalRows(w *World, data []byte, proof formProof) error {
	malformed := func() error { return fmt.Errorf("malformed %s section", s.what) }
	env, ok := readWrapper(data, s.version)
	rows := env.section()
	if !ok || len(rows) == 0 || len(rows)%s.size != 0 {
		return malformed()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	if !s.read(&next, rows) || !next.marshalsTo(data, proof) {
		return malformed()
	}
	*w = next
	return nil
}

// entityIndexLen is the uint32 entity index each row of an entityFact begins
// with.
const entityIndexLen = 4

// entityFact is one fact of the entities as a form section: a row for each
// entity that holds it, indices ascending, the index and then the fact.
type entityFact struct {
	version byte
	what    string
	size    int // bytes of a row, the index included
	held    func(w *World, i int) bool
	// put appends the fact and take reads it back, refusing a value put does
	// not write. A mark, whose row is the index alone, has no put.
	put  func(e *Entity, b []byte) []byte
	take func(next *World, e *Entity, row []byte) bool
}

func (f entityFact) section() formSection {
	return formSection{f.version, f.what, f.size, f.write, f.read}
}

func (f entityFact) write(w *World, b []byte) []byte {
	for i := range w.entities {
		if !f.held(w, i) {
			continue
		}
		b = binary.LittleEndian.AppendUint32(b, uint32(i))
		if f.put != nil {
			b = f.put(&w.entities[i], b)
		}
	}
	return b
}

func (f entityFact) read(next *World, rows []byte) bool {
	next.entities = append([]Entity(nil), next.entities...)
	prior := int64(-1)
	for ; len(rows) != 0; rows = rows[f.size:] {
		index := binary.LittleEndian.Uint32(rows)
		if int64(index) <= prior || uint64(index) >= uint64(len(next.entities)) ||
			!f.take(next, &next.entities[index], rows[entityIndexLen:f.size]) {
			return false
		}
		prior = int64(index)
	}
	return true
}
