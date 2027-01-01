package sim

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/rules"
)

// ownIndex is the insert index the sack itself holds: none where its object
// row's container does.
func (s Sack) ownIndex() PackIndex {
	if s.ObjectID != 0 {
		return 0
	}
	return s.Index
}

// sackIndex is s's insert index over its elements, wherever it is held: a
// bound sack's container counts its items, each a stack of units.
func (w *World) sackIndex(s Sack) PackIndex {
	if s.ObjectID == 0 {
		return s.Index
	}
	c := w.savedObjects.container(SavedObjectOwner{Kind: SavedOwnerSack, Object: s.ObjectID})
	if c == nil || PackIndexOf(c.InsertIndex) == 0 {
		return 0
	}
	units := PackIndexOf(c.InsertIndex)
	for k, id := range c.Items {
		if uint32(k) < c.InsertIndex && id != 0 {
			units += PackIndex(w.savedObjects.item(id).Value.Count) - 1
		}
	}
	return SackUnitIndex(units, s.ItemInstances, w.SpellGame())
}

// pourPack is pourSack of a whole pack whose insert index is index: a new
// sack adopts the pack's container, index and all; a sack already there
// takes the units one by one at its own (ITEM-256, UNIT-362).
func (w *World) pourPack(x, y int32, gold int64, items []ItemInstance, index PackIndex) {
	if j, fresh := w.pourSack(x, y, gold, items); fresh {
		w.sacks[j].Index = index
	}
}

// addToSack is s's units with items added through its container's one add. An
// index past every end appends the units as they come. In a bound sack each
// unbound unit is a place of its own.
func (w *World) addToSack(s Sack, items []ItemInstance) []ItemInstance {
	c := w.savedObjects.container(SavedObjectOwner{Kind: SavedOwnerSack, Object: s.ObjectID})
	bound := s.ObjectID != 0 && c != nil
	index := s.ownIndex()
	if bound {
		index = PackIndexOf(c.InsertIndex)
	}
	switch {
	case index == 0:
		return append(slices.Clone(s.ItemInstances), cloneItems(items)...)
	case !bound:
		return AddToPack(s.ItemInstances, index, w.SpellGame(), cloneItems(items)...)
	}
	var places [][]ItemInstance
	for _, unit := range s.ItemInstances {
		if n := len(places); unit.ObjectID != 0 && n > 0 && places[n-1][0].ObjectID == unit.ObjectID {
			places[n-1] = append(places[n-1], unit)
			continue
		}
		places = append(places, []ItemInstance{unit})
	}
	for _, unit := range cloneItems(items) {
		k, joins := index.Enter(len(places), func(k int) bool {
			return places[k][0].ObjectID == 0 && CanMergeItemValues(places[k][0], unit, w.SpellGame())
		})
		if joins {
			k++
		}
		places = slices.Insert(places, k, []ItemInstance{unit})
	}
	return slices.Concat(places...)
}

// groundByValue reports the second game, where a thing on the ground is told by
// its value alone, whether or not savedObjects numbers the things of its units:
// a thing laid or poured gives its number up (unnumbered), and so does a sack
// that takes one (unnumberSack). So a mission played on and one a LOAD by the
// records gives, without numbers, hold the same sacks: a stackable thing joins
// the first equal entry, any other enters at the insert index (R2-ENGINE-402).
func (w *World) groundByValue() bool { return w.SpellGame() == rules.SpellGameSecond }

// unnumbered is the units of item, taken from its holder, without the number,
// whose registry row it disposes of. The value keeps all that a LOAD by the
// records reads of the thing.
func (w *World) unnumbered(item ItemStack) ([]ItemInstance, bool) {
	if item.ObjectID != 0 {
		if w.savedObjects.Dispose(item.ObjectID) != nil {
			return nil, false
		}
		item.ObjectID = 0
	}
	return expandItems([]ItemStack{item}), true
}

// unnumberSack takes the numbers off sack j and off its things in the second
// game, where a file of an older build gave them. The gold, the order, the
// insert index, the runtime id and the cell stay.
func (w *World) unnumberSack(j int) {
	s := &w.sacks[j]
	if s.ObjectID == 0 || !w.groundByValue() {
		return
	}
	r := w.savedObjects.Clone()
	next := *s
	next.ObjectID, next.ItemInstances = 0, cloneItems(s.ItemInstances)
	w.keepSackRuntimeID(&next, *s)
	for k := range next.ItemInstances {
		next.ItemInstances[k].ObjectID = 0
	}
	if r.DiscardSack(s.ObjectID, s.Gold) == nil {
		*s, w.savedObjects = next, r
	}
}

// layByHand pours what a unit puts down by an order. A thing with a number
// joins the first of the sack it equals (putGroundObjectAt, ITEM-256); a unit
// without one does the same here and lies in the same order.
func (w *World) layByHand(x, y int32, items []ItemInstance) {
	j := w.savedGroundIndex(x, y)
	if j >= 0 {
		w.unnumberSack(j)
	}
	if w.savedObjects != nil && !w.groundByValue() || j < 0 || w.sacks[j].ownIndex() != 0 {
		w.pourSack(x, y, 0, items)
		return
	}
	units := AddToPack(w.sacks[j].ItemInstances, 0, w.SpellGame(), cloneItems(items)...)
	j, _ = w.pourSack(x, y, 0, items)
	w.sacks[j].ItemInstances, w.sacks[j].Items = units, itemCodes(units)
}

// SackRecordIndex is the index field of a saved record of ground sack s that
// lists each unit as an item of its own.
func (w *World) SackRecordIndex(s Sack) uint32 {
	index := s.ownIndex()
	items, err := sackItems(s)
	if index == 0 || err != nil {
		return FreshPackIndex(w.SpellGame())
	}
	elements := PackElements(items, w.SpellGame())
	n := index.Place(len(elements))
	return index.Field(0) + uint32(len(slices.Concat(elements[:n]...))-n)
}

// SackUnitIndex is the insert index over units' elements in game of an index
// that counts the units themselves, as a saved record's does.
func SackUnitIndex(index PackIndex, units []ItemInstance, game rules.SpellGame) PackIndex {
	if index == 0 {
		return 0
	}
	n := index.Place(len(units))
	return index - PackIndex(n) + PackIndex(len(PackElements(units[:n], game)))
}

// sackIndexFormVersion carries the insert index of each sack without an object
// row that holds another than a new container's. A World where none does
// writes no form and keeps its bytes.
const sackIndexFormVersion byte = 164

func (w *World) appendSackIndexes(b []byte) []byte {
	ws := beginWrapper(b)
	le := binary.LittleEndian
	for i, s := range w.sacks {
		if index := s.ownIndex(); index != 0 {
			b = le.AppendUint32(b, uint32(i))
			b = le.AppendUint32(b, uint32(index))
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, sackIndexFormVersion)
}

func (w *World) unmarshalSackIndexes(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed sack index section") }
	env, ok := readWrapper(data, sackIndexFormVersion)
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
	next.sacks = slices.Clone(next.sacks)
	le := binary.LittleEndian
	for ; len(s) > 0; s = s[packIndexRecordLen:] {
		i := le.Uint32(s)
		if uint64(i) >= uint64(len(next.sacks)) {
			return fail()
		}
		next.sacks[i].Index = PackIndex(le.Uint32(s[4:]))
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
