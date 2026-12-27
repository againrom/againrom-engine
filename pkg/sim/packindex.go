package sim

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/rules"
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

// FreshPackIndex is the index field of a new container of game.
func FreshPackIndex(game rules.SpellGame) uint32 {
	if game == rules.SpellGameSecond {
		return SecondNewPackIndex
	}
	return NewPackIndex
}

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
// is left with (ITEM-DEATH-012, R2-ENGINE-5075), and script action 20 too.
func (w *World) newPack(i int) {
	e := &w.entities[i]
	e.PackIndex = 0
	if e.ActorLoad.Present {
		e.ActorLoad.ContainerPresent, e.ActorLoad.InsertIndex = true, FreshPackIndex(w.SpellGame())
	}
}

// addPlain is the add of an unbound item to actor i's stacks: it joins the
// first equal element, or enters at the insert index.
func (w *World) addPlain(i int, item ItemStack) int {
	if k := w.firstMergeableHeld(i, item); k >= 0 && w.carried[i][k].ObjectID == 0 {
		w.mergeLiveCount(i, k, item)
		return k
	}
	index := w.carryInsertIndex(i, len(w.carried[i]))
	w.carried[i] = slices.Insert(w.carried[i], index, item.Clone())
	return index
}

// PackElements is the units of a flat pack by element, those one pack cell
// holds in game (CanMergeItemValues), in the order the elements stand.
func PackElements(items []ItemInstance, game rules.SpellGame) [][]ItemInstance {
	var out [][]ItemInstance
	// Joined units share a code: compare only with the elements of that code.
	byCode := map[uint16][]int{}
	for at, end := 0, 0; at < len(items); at = end {
		item := items[at]
		end = at + 1
		for end < len(items) && items[end].Code == item.Code && SameUnit(item, items[end], UnitStack) {
			end++
		}
		found := -1
		for _, k := range byCode[item.Code] {
			if packAccepts(out[k], item, game) {
				found = k
				break
			}
		}
		if found < 0 {
			found = len(out)
			byCode[item.Code] = append(byCode[item.Code], found)
			out = append(out, nil)
		} else {
			settlePackPrice(out[found], item.Price)
		}
		offset := len(out[found])
		out[found] = append(out[found], items[at:end]...)
		if offset > 0 && item.Price == 0 && out[found][0].Price != 0 {
			for i := offset; i < len(out[found]); i++ {
				out[found][i].TakeStatedPrice(out[found][0].Price)
			}
		}
	}
	return out
}

func packAccepts(element []ItemInstance, item ItemInstance, game rules.SpellGame) bool {
	first := element[0]
	if !CanMergeItemValues(first, item, game) {
		return false
	}
	// A bare code can head a cell with an effectless potion. Only a
	// potion takes the first stated price, so check behind a bare head.
	if first.Kind != 3 && item.Price != 0 && (item.Kind == 3 || first.Price != item.Price) {
		return !slices.ContainsFunc(element[1:], func(held ItemInstance) bool {
			return !CanMergeItemValues(held, item, game)
		})
	}
	return true
}

func settlePackPrice(element []ItemInstance, price int32) {
	was := element[0].Price
	element[0].TakeStatedPrice(price)
	if element[0].Price != was {
		for i := 1; i < len(element); i++ {
			element[i].TakeStatedPrice(price)
		}
	}
}

// AddToPack is a flat pack with units added as the World's add does it: each
// joins the first element it equals, whose price and fields stay
// (ITEM-MERGE-129), or enters at the insert index at.
func AddToPack(items []ItemInstance, at PackIndex, game rules.SpellGame, units ...ItemInstance) []ItemInstance {
	elements := PackElements(items, game)
	for _, u := range units {
		k, joined := at.Enter(len(elements), func(k int) bool { return packAccepts(elements[k], u, game) })
		if joined {
			settlePackPrice(elements[k], u.Price)
			form := elements[k][0].Clone()
			form.ObjectID = u.ObjectID
			elements[k] = append(elements[k], form)
			continue
		}
		elements = slices.Insert(elements, k, []ItemInstance{u})
	}
	return slices.Concat(elements...)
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
