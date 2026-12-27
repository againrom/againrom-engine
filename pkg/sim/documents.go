package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// A mod's document registers are Againrom's own state: the original has
// none. A register is one folder item, its code Code; its entries are the
// ones the register declares, and the World holds which of them the folder
// carries, how often the player closed the register's documents screen and
// which entries he scrolled to. The state is the register's and not the
// folder object's: an entry added reaches the register wherever its folder
// lies.

// MaxDocumentRegisters and MaxDocumentEntries bound a register's id and an
// entry's id within its register.
const (
	MaxDocumentRegisters = 64
	MaxDocumentEntries   = 64
)

// DocumentRegister is one register a World holds. Declared is its entries in
// the register's order; Held the entries its folder carries and Read those
// the player saw, each in that order; Opened counts the closes of its
// documents screen.
type DocumentRegister struct {
	ID       int32
	Code     uint16
	Declared []int32
	Held     []int32
	Read     []int32
	Opened   int32
}

func (r DocumentRegister) clone() DocumentRegister {
	r.Declared, r.Held, r.Read = slices.Clone(r.Declared), slices.Clone(r.Held), slices.Clone(r.Read)
	return r
}

// inOrder is list with id added in the declared order; list unchanged when
// it holds id or the register does not declare it.
func (r DocumentRegister) inOrder(list []int32, id int32) ([]int32, bool) {
	if slices.Contains(list, id) || !slices.Contains(r.Declared, id) {
		return list, false
	}
	out := make([]int32, 0, len(list)+1)
	for _, d := range r.Declared {
		if d == id || slices.Contains(list, d) {
			out = append(out, d)
		}
	}
	return out, true
}

// validDocumentRegisters refuses ids outside the bounds or out of order, a
// folder code of 0, and a held or read entry its register does not declare.
func validDocumentRegisters(list []DocumentRegister) error {
	prior := int32(0)
	for _, r := range list {
		if r.ID <= prior || r.ID > MaxDocumentRegisters {
			return fmt.Errorf("sim: register %d is outside 1..%d, twice or out of order", r.ID, MaxDocumentRegisters)
		}
		prior = r.ID
		if r.Code == 0 || r.Opened < 0 || len(r.Declared) > MaxDocumentEntries {
			return fmt.Errorf("sim: register %d has no folder code or a bad count", r.ID)
		}
		for i, e := range r.Declared {
			if e < 1 || e > MaxDocumentEntries || slices.Contains(r.Declared[:i], e) {
				return fmt.Errorf("sim: register %d declares entry %d twice or out of range", r.ID, e)
			}
		}
		for _, sub := range [][]int32{r.Held, r.Read} {
			at := -1
			for _, e := range sub {
				i := slices.Index(r.Declared, e)
				if i <= at {
					return fmt.Errorf("sim: register %d holds entry %d it does not declare, or out of order", r.ID, e)
				}
				at = i
			}
		}
	}
	return nil
}

// SeatDocumentRegisters makes list the registers w holds, sorted by id; nil
// holds none. A list validDocumentRegisters refuses leaves w unchanged.
func (w *World) SeatDocumentRegisters(list []DocumentRegister) error {
	sorted := make([]DocumentRegister, 0, len(list))
	for _, r := range list {
		sorted = append(sorted, r.clone())
	}
	slices.SortStableFunc(sorted, func(a, b DocumentRegister) int { return int(a.ID) - int(b.ID) })
	if err := validDocumentRegisters(sorted); err != nil {
		return err
	}
	if len(sorted) == 0 {
		sorted = nil
	}
	w.documents = sorted
	return nil
}

// DocumentRegisters is a copy of the registers w holds, by id.
func (w *World) DocumentRegisters() []DocumentRegister {
	if len(w.documents) == 0 {
		return nil
	}
	out := make([]DocumentRegister, len(w.documents))
	for i, r := range w.documents {
		out[i] = r.clone()
	}
	return out
}

// DocumentRegisterOf is the register whose folder has code, if w holds one.
func (w *World) DocumentRegisterOf(code uint16) (DocumentRegister, bool) {
	for _, r := range w.documents {
		if r.Code == code {
			return r.clone(), true
		}
	}
	return DocumentRegister{}, false
}

func (w *World) documentIndex(id int32) int {
	return slices.IndexFunc(w.documents, func(r DocumentRegister) bool { return r.ID == id })
}

// editDocument applies edit to a copy of register id, so a World copy that
// shares the list keeps its own; an id w does not hold takes no edit.
func (w *World) editDocument(id int32, edit func(*DocumentRegister) bool) {
	i := w.documentIndex(id)
	if i < 0 {
		return
	}
	r := w.documents[i].clone()
	if !edit(&r) {
		return
	}
	list := slices.Clone(w.documents)
	list[i] = r
	w.documents = list
}

// addDocumentEntry is the trigger's add: the entry reaches the register; an
// entry it holds already or does not declare changes nothing.
func (w *World) addDocumentEntry(register, entry int32) {
	w.editDocument(register, func(r *DocumentRegister) bool {
		held, ok := r.inOrder(r.Held, entry)
		r.Held = held
		return ok
	})
}

// applyDocumentRead is the documents screen's close: entry 0 counts one
// close of the register's screen, any other marks that held entry read.
func (w *World) applyDocumentRead(register, entry int32) {
	w.editDocument(register, func(r *DocumentRegister) bool {
		if entry == 0 {
			r.Opened++
			return true
		}
		if !slices.Contains(r.Held, entry) {
			return false
		}
		read, ok := r.inOrder(r.Read, entry)
		r.Read = read
		return ok
	})
}

// documentRead is the entry-read check's value: 1 once the player saw it.
func (w *World) documentRead(register, entry int32) int32 {
	if i := w.documentIndex(register); i >= 0 && slices.Contains(w.documents[i].Read, entry) {
		return 1
	}
	return 0
}

// documentOpened is the register-opened check's value: the closes so far.
func (w *World) documentOpened(register int32) int32 {
	if i := w.documentIndex(register); i >= 0 {
		return w.documents[i].Opened
	}
	return 0
}

// itemInWorld reports an item of code in any container of the World
// (eachOwnedItem) or with a body that left the field, whose bag a script
// still reaches (scriptBag).
func (w *World) itemInWorld(code uint16) bool {
	var held []ItemInstance
	w.eachOwnedItem(func(_ uint32, _ itemPlace, item *ItemInstance) { held = append(held, *item) })
	for _, e := range w.entities {
		for _, p := range w.positions[e.ID] {
			held = append(held, p.Item)
		}
	}
	for _, s := range w.sacks {
		for _, c := range s.Items {
			held = append(held, ItemInstance{Code: c})
		}
	}
	for _, b := range w.deadBodies {
		for _, item := range Worn(&b.Worn) {
			held = append(held, item)
		}
		for _, s := range b.Carried {
			held = append(held, s.ItemInstance)
		}
	}
	return ItemAmong(code, held)
}

// ItemAmong reports an item of code in any of the groups. It is the one test
// of whether a register's folder already exists: the trigger's gift asks it of
// the World's holdings, a start gift of the holdings of the characters,
// records and ground a mission starts with.
func ItemAmong(code uint16, groups ...[]ItemInstance) bool {
	for _, g := range groups {
		if slices.ContainsFunc(g, func(it ItemInstance) bool { return it.Code == code }) {
			return true
		}
	}
	return false
}

// giveDocumentFolder is the trigger's gift: the register's folder goes into
// the unit's bag as the create-item action puts an item there, unless the
// folder already lies anywhere in the world.
func (w *World) giveDocumentFolder(in ScriptInstant, obs *castObs) {
	i := w.documentIndex(in.Args[0])
	if i < 0 || w.itemInWorld(w.documents[i].Code) {
		return
	}
	gift := in
	gift.Op, gift.Item, gift.HasItem = ScriptInstantAddItem, w.documents[i].Code, true
	w.runInstantObserved(gift, obs)
}

// documentFormVersion carries the registers a World holds.
const documentFormVersion byte = 154

// appendDocuments is the outermost wrapper: the registers w holds, written
// only when it holds one, so a World without registers keeps its bytes.
func (w *World) appendDocuments(b []byte) []byte {
	if len(w.documents) == 0 {
		return b
	}
	ws := beginWrapper(b)
	le := binary.LittleEndian
	for _, r := range w.documents {
		b = le.AppendUint32(b, uint32(r.ID))
		b = le.AppendUint32(b, uint32(r.Code))
		b = le.AppendUint32(b, uint32(r.Opened))
		for _, list := range [][]int32{r.Declared, r.Held, r.Read} {
			b = le.AppendUint32(b, uint32(len(list)))
			for _, e := range list {
				b = le.AppendUint32(b, uint32(e))
			}
		}
	}
	return endWrapper(b, ws, documentFormVersion)
}

func (w *World) unmarshalDocuments(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed document-register section") }
	env, ok := readWrapper(data, documentFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	le := binary.LittleEndian
	word := func() (uint32, bool) {
		if len(s) < 4 {
			return 0, false
		}
		v := le.Uint32(s)
		s = s[4:]
		return v, true
	}
	var list []DocumentRegister
	for len(s) > 0 {
		if len(list) == MaxDocumentRegisters {
			return fail()
		}
		id, ok1 := word()
		code, ok2 := word()
		opened, ok3 := word()
		if !ok1 || !ok2 || !ok3 || code > 0xffff {
			return fail()
		}
		r := DocumentRegister{ID: int32(id), Code: uint16(code), Opened: int32(opened)}
		for _, dst := range []*[]int32{&r.Declared, &r.Held, &r.Read} {
			n, ok := word()
			if !ok || n > MaxDocumentEntries || int(n)*4 > len(s) {
				return fail()
			}
			var out []int32
			for range n {
				v, _ := word()
				out = append(out, int32(v))
			}
			*dst = out
		}
		list = append(list, r)
	}
	if len(list) == 0 || validDocumentRegisters(list) != nil {
		return fail()
	}
	next.documents = list
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
