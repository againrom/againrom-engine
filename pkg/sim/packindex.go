package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// PackIndex is a pack's insert index: where a thing that joins no equal stack
// enters it (ITEM-CONT-004). Zero is a new pack's value, which lies past every
// pack's end, so the thing goes last; k+1 is the place before element k.
type PackIndex uint32

// The index a new container holds: the first game's, and the second game's
// (ITEM-CONT-004, R2-ENGINE-402).
const (
	NewPackIndex       uint32 = 10000
	SecondNewPackIndex uint32 = 0x7fff
)

// PackIndexOf reads a container's index field.
func PackIndexOf(field uint32) PackIndex {
	if field == NewPackIndex || field == SecondNewPackIndex || field == ^uint32(0) {
		return 0
	}
	return PackIndex(field + 1)
}

// Field is the container's index field; fresh is the value of a new pack in
// the game that writes it.
func (p PackIndex) Field(fresh uint32) uint32 {
	if p == 0 {
		return fresh
	}
	return uint32(p) - 1
}

// Enter is where an add to a pack of n elements goes: the first element joins
// accepts, and true, or the insert place of a new element.
func (p PackIndex) Enter(n int, joins func(k int) bool) (at int, joined bool) {
	for k := range n {
		if joins(k) {
			return k, true
		}
	}
	return p.Place(n), false
}

// Place is where an add that joins no stack goes in a pack of n elements.
func (p PackIndex) Place(n int) int {
	if p == 0 {
		return n
	}
	return int(min(uint32(p)-1, uint32(n)))
}

// PackIndex is id's pack insert index.
func (w *World) PackIndex(id EntityID) PackIndex {
	if i := indexOfEntity(w.entities, id); i >= 0 {
		return w.packIndex(i)
	}
	return 0
}

// packIndex is actor i's pack insert index: its load record's container field,
// or the actor's own where it has no load record.
func (w *World) packIndex(i int) PackIndex {
	e := &w.entities[i]
	if e.ActorLoad.Present {
		return PackIndexOf(e.ActorLoad.InsertIndex)
	}
	if p := e.PendingOrder; e.PackIndex == 0 && p.Kind == PendingPickup && p.Slotted {
		return PackIndexOf(uint32(p.Slot))
	}
	return e.PackIndex
}

// carryInsertIndex is where an unmerged add goes in actor i's pack of n.
func (w *World) carryInsertIndex(i, n int) int { return w.packIndex(i).Place(n) }

// storeInsertIndex writes actor i's pack insert index, and that of its bound
// saved container, which mirrors it. Its writers are the acts the original
// stores it in: a map pickup order and an equip or use of a pack element
// (ITEM-248, UNIT-362).
func (w *World) storeInsertIndex(i int, index uint32) {
	e := &w.entities[i]
	if !e.ActorLoad.Present {
		e.PackIndex = PackIndexOf(index)
	} else if !e.ActorLoad.ContainerPresent {
		return
	} else {
		e.ActorLoad.InsertIndex = index
	}
	if w.savedObjects != nil {
		if c := w.savedObjects.container(w.savedPackOwner(i)); c != nil {
			c.InsertIndex = w.savedPackIndex(i)
		}
	}
}

// savedPackIndex is what actor i's bound saved container holds: the load
// record's field, or the actor's own index where there is no record.
func (w *World) savedPackIndex(i int) uint32 {
	if a := w.entities[i].ActorLoad; a.Present {
		return a.InsertIndex
	}
	return w.packIndex(i).Field(NewPackIndex)
}

// addingAt runs an act whose adds go before element index of actor i's pack,
// and leaves the stored index as it was: an explicit destination place is no
// store (UNIT-346, R2-ENGINE-405).
func (w *World) addingAt(i int, index uint32, act func()) {
	kept := w.savedPackIndex(i)
	w.storeInsertIndex(i, index)
	act()
	if w.entities[i].Alive() {
		w.storeInsertIndex(i, kept)
	}
}

// newPack gives actor i the index of a new container, the one an emptied body
// is left with (ITEM-DEATH-012, R2-ENGINE-5075).
func (w *World) newPack(i int) {
	e := &w.entities[i]
	e.PackIndex = 0
	if e.ActorLoad.Present {
		e.ActorLoad.ContainerPresent, e.ActorLoad.InsertIndex = true, NewPackIndex
	}
}

// addPlain is the add of an unbound item to actor i's stacks: it joins the
// first equal element, or enters at the insert index.
func (w *World) addPlain(i int, item ItemStack) int {
	if k := w.firstMergeableHeld(i, item); k >= 0 && w.carried[i][k].ObjectID == 0 {
		w.mergeLiveCount(i, k, item.Count)
		return k
	}
	index := w.carryInsertIndex(i, len(w.carried[i]))
	w.carried[i] = slices.Insert(w.carried[i], index, item.Clone())
	return index
}

// packIndexFormVersion carries the insert index of each pack without a load
// record that holds another than a new pack's. A World where none does writes
// no form and keeps its bytes.
const packIndexFormVersion byte = 160
const packIndexRecordLen = 8

func (e *Entity) ownPackIndex() PackIndex {
	if e.ActorLoad.Present {
		return 0
	}
	return e.PackIndex
}

func (w *World) appendPackIndexes(b []byte) []byte {
	ws := beginWrapper(b)
	le := binary.LittleEndian
	for k := range w.entities {
		if p := w.entities[k].ownPackIndex(); p != 0 {
			b = le.AppendUint32(b, uint32(w.entities[k].ID))
			b = le.AppendUint32(b, uint32(p))
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, packIndexFormVersion)
}

func (w *World) unmarshalPackIndexes(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed pack index section") }
	env, ok := readWrapper(data, packIndexFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%packIndexRecordLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.entities = slices.Clone(next.entities)
	le := binary.LittleEndian
	last := -1
	for ; len(s) > 0; s = s[packIndexRecordLen:] {
		i := indexOfEntity(next.entities, EntityID(le.Uint32(s)))
		if i <= last || le.Uint32(s[4:]) == 0 {
			return fail()
		}
		next.entities[i].PackIndex = PackIndex(le.Uint32(s[4:]))
		last = i
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
