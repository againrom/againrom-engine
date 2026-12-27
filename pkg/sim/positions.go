package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Slot is the command and hit-test number in the current catalogue. Key
// identifies the position across changes to the catalogue. Reference is the
// saved object the item is an occurrence of and Handle that occurrence.
type WearPosition[T any] struct {
	Key       string
	Slot      int
	Item      T
	Reference SavedObjectID `json:",omitempty"`
	Handle    uint64        `json:",omitempty"`
}
type Position = WearPosition[ItemInstance]

// lastWornSlot is the highest number of a place a character wears an item in.
const lastWornSlot = 255

func ClonePositions(in []Position) []Position {
	out := slices.Clone(in)
	for i := range out {
		out[i].Item = out[i].Item.Clone()
	}
	return out
}

// PlainPositions is in without the saved objects, for a world or a file that
// does not hold them.
func PlainPositions(in []Position) []Position {
	out := ClonePositions(in)
	for i := range out {
		out[i].Reference, out[i].Handle = 0, 0
	}
	return out
}

func SamePositions(a, b []Position) bool {
	return slices.EqualFunc(a, b, func(x, y Position) bool {
		return x.Key == y.Key && x.Reference == y.Reference && x.Slot == y.Slot && SameUnit(x.Item, y.Item, UnitStack) && x.Item.Price == y.Item.Price && x.Item.innMarked == y.Item.innMarked
	})
}

func Positioned(in []Position, slot int) ItemInstance {
	for _, p := range in {
		if p.Slot == slot {
			return p.Item.Clone()
		}
	}
	return ItemInstance{}
}

// PositionSlots includes empty entries for positions vacated since before.
func PositionSlots(before, now []Position) []Position {
	out := ClonePositions(now)
	for _, p := range before {
		if Positioned(now, p.Slot).Empty() {
			p.Item = ItemInstance{}
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b Position) int { return a.Slot - b.Slot })
	return out
}

func WithPosition(in []Position, p Position) []Position {
	out := make([]Position, 0, len(in)+1)
	for _, old := range in {
		if old.Slot != p.Slot && old.Key != p.Key {
			out = append(out, old)
		}
	}
	if !p.Item.Empty() {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Position) int { return a.Slot - b.Slot })
	if len(out) == 0 {
		return nil
	}
	return ClonePositions(out)
}

func (w *World) Positions(id EntityID) []Position { return ClonePositions(w.positions[id]) }

// SetPositions replaces what an actor wears in added places. An occurrence of
// a saved object the new list leaves out is released, and one the World does
// not hold is dropped from its item.
func (w *World) SetPositions(id EntityID, in []Position) bool {
	if len(in) == 0 && len(w.positions[id]) == 0 {
		return true
	}
	if indexOfEntity(w.entities, id) < 0 {
		return false
	}
	prev := EquipSlots
	keys := map[string]bool{}
	for _, p := range in {
		if p.Key == "" || keys[p.Key] || p.Slot <= prev || p.Slot > lastWornSlot || p.Item.Empty() || p.Item.ObjectID != 0 || p.Item.ValidateWeight() != nil || p.Item.SourceEquipment.Validate() != nil || len(p.Item.Effects) > 4096 {
			return false
		}
		keys[p.Key] = true
		prev = p.Slot
	}
	in, ok := w.ownPositionObjects(w.positions[id], in)
	if !ok {
		return false
	}
	w.positions = maps.Clone(w.positions)
	if len(in) == 0 {
		delete(w.positions, id)
		return true
	}
	if w.positions == nil {
		w.positions = make(map[EntityID][]Position)
	}
	w.positions[id] = in
	return true
}

func (w *World) ownPositionObjects(old, in []Position) ([]Position, bool) {
	in = ClonePositions(in)
	if w.savedObjects == nil {
		return in, true
	}
	kept := map[uint64]bool{}
	for i := range in {
		p := &in[i]
		if p.Reference == 0 && p.Handle == 0 {
			continue
		}
		row, ok := w.savedObjects.Item(p.Reference)
		if !ok || kept[p.Handle] || !w.savedObjects.HasRoot(p.Reference, SavedObjectOwner{Kind: SavedOwnerSession, SessionHandle: p.Handle}) ||
			!w.sameObjectItem(row.Value.Instance(), p.Item) {
			p.Reference, p.Handle = 0, 0
			continue
		}
		marked := p.Item.innMarked
		p.Item = row.Value.Instance()
		p.Item.ObjectID, p.Item.innMarked = 0, marked
		kept[p.Handle] = true
	}
	r := w.savedObjects.Clone()
	freed := false
	for _, p := range old {
		row, ok := r.Item(p.Reference)
		if !ok || p.Handle == 0 || kept[p.Handle] || !r.HasRoot(p.Reference, SavedObjectOwner{Kind: SavedOwnerSession, SessionHandle: p.Handle}) {
			continue
		}
		if _, err := r.ImportExternal(p.Handle, row.Value); err != nil || r.Dispose(p.Reference) != nil {
			return nil, false
		}
		freed = true
	}
	if freed {
		w.savedObjects = r
	}
	return in, true
}

// sameObjectItem compares an object's value with the item worn as it, both as
// their constructor makes them.
func (w *World) sameObjectItem(object, worn ItemInstance) bool {
	object, worn = w.sourceConstructItem(object), w.sourceConstructItem(worn)
	object.innMarked, worn.innMarked = false, false
	return SameUnit(object, worn, UnitDeal)
}

// dressAdded puts on a created actor what its template wears in added places.
func (w *World) dressAdded(id EntityID, positions []Position) {
	if len(positions) > 0 && w.SetPositions(id, PlainPositions(positions)) {
		w.recomputeLoad(indexOfEntity(w.entities, id))
	}
}

func (w *World) SetPositionRule(rule func(EntityID, ItemInstance) (string, int)) {
	w.positionRule = rule
}

func (w *World) WornAt(id EntityID, slot int) ItemInstance {
	if slot > EquipSlots {
		return Positioned(w.positions[id], slot)
	}
	if i := indexOfEntity(w.entities, id); i >= 0 && slot > 0 {
		return w.equipment[i][slot-1].Clone()
	}
	return ItemInstance{}
}

// addedPlace is the added place the rule gives item on unit i, key empty for an
// item of the twelve slots and slot 0 for one the unit may not wear.
func (w *World) addedPlace(i int, item ItemInstance) (key string, slot int) {
	if w.positionRule == nil {
		return "", 0
	}
	return w.positionRule(w.entities[i].ID, item)
}

// wornItem is the item in a place of unit i, one of the twelve slots or an
// added one, with the saved object it is.
func (w *World) wornItem(i, slot int) ItemInstance {
	if slot <= EquipSlots {
		return w.equipment[i][slot-1].Clone()
	}
	for _, p := range w.positions[w.entities[i].ID] {
		if p.Slot == slot {
			if row, ok := w.savedObjects.Item(p.Reference); ok && p.Handle != 0 {
				return row.Value.Instance()
			}
			return p.Item.Clone()
		}
	}
	return ItemInstance{}
}

// clearWorn empties a place whose object has left it.
func (w *World) clearWorn(i, slot int) bool {
	if slot > EquipSlots {
		id := w.entities[i].ID
		return w.SetPositions(id, WithPosition(w.positions[id], Position{Slot: slot}))
	}
	w.equipment[i][slot-1] = ItemInstance{}
	return true
}

// wearItem puts item in a place. In an added place its object, in flight till
// then, stays an occurrence as a session root of the saved graph.
func (w *World) wearItem(i, slot int, item ItemInstance) bool {
	if slot <= EquipSlots {
		if !w.putWornObject(i, slot, item) {
			return false
		}
		w.equipment[i][slot-1] = item.Clone()
		return true
	}
	key, at := w.addedPlace(i, item)
	if key == "" || at != slot {
		return false
	}
	p, id := Position{Key: key, Slot: slot, Item: item.Clone()}, w.entities[i].ID
	if item.ObjectID != 0 {
		handle, err := w.savedObjects.ReserveExternal(item.ObjectID)
		if err != nil {
			return false
		}
		p.Reference, p.Handle, p.Item.ObjectID = item.ObjectID, handle, 0
	}
	return w.SetPositions(id, WithPosition(w.positions[id], p))
}

// PositionReservations is every saved object an added place holds, with the
// handle of its occurrence.
func (w *World) PositionReservations() []SavedExternalItem {
	var out []SavedExternalItem
	for _, e := range w.entities {
		for _, p := range w.positions[e.ID] {
			if row, ok := w.savedObjects.Item(p.Reference); ok && p.Handle != 0 {
				out = append(out, SavedExternalItem{Handle: p.Handle, ID: p.Reference, Value: row.Value})
			}
		}
	}
	return out
}

// settlePositions drops from each added place an object the World's graph,
// replaced as a whole, does not hold for it.
func (w *World) settlePositions() {
	w.positions = maps.Clone(w.positions)
	for id, list := range w.positions {
		if w.savedObjects != nil {
			w.positions[id], _ = w.ownPositionObjects(nil, list)
			continue
		}
		list = ClonePositions(list)
		for i := range list {
			list[i].Reference, list[i].Handle = 0, 0
		}
		w.positions[id] = list
	}
}

// ReleaseIdleSessions gives up each session occurrence of a saved object that
// neither a scroll being cast nor an added place holds.
func (w *World) ReleaseIdleSessions() error {
	if w.savedObjects == nil {
		return nil
	}
	held := map[uint64]bool{}
	for _, c := range w.scrollCasts {
		held[c.Reservation] = true
	}
	for _, p := range w.PositionReservations() {
		held[p.Handle] = true
	}
	r := w.savedObjects.Clone()
	for _, root := range w.savedObjects.ItemRoots {
		if root.Owner.Kind != SavedOwnerSession || held[root.Owner.SessionHandle] {
			continue
		}
		row, _ := r.Item(root.ID)
		if _, err := r.ImportExternal(root.Owner.SessionHandle, row.Value); err != nil {
			return err
		}
		if err := r.Dispose(root.ID); err != nil {
			return err
		}
	}
	w.savedObjects = r
	return nil
}

const positionFormVersion byte = 179

type positionRecord struct {
	ID    EntityID
	Worn  []Position
	Marks []int `json:",omitempty"`
}

func (w *World) appendPositions(b []byte) []byte {
	if len(w.positions) == 0 {
		return b
	}
	var rows []positionRecord
	for _, e := range w.entities {
		if list := w.positions[e.ID]; len(list) > 0 {
			r := positionRecord{ID: e.ID, Worn: list}
			for i, p := range list {
				if p.Item.innMarked {
					r.Marks = append(r.Marks, i)
				}
			}
			rows = append(rows, r)
		}
	}
	ws := beginWrapper(b)
	data, err := json.Marshal(rows)
	if err != nil {
		panic(err)
	}
	return endWrapper(append(b, data...), ws, positionFormVersion)
}

func (w *World) unmarshalPositions(data []byte, proof formProof) error {
	fail := fmt.Errorf("malformed wear positions")
	env, ok := readWrapper(data, positionFormVersion)
	var rows []positionRecord
	if !ok || json.Unmarshal(env.section(), &rows) != nil || len(rows) == 0 {
		return fail
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	for _, r := range rows {
		for _, i := range r.Marks {
			if i < 0 || i >= len(r.Worn) {
				return fail
			}
			r.Worn[i].Item.innMarked = true
		}
		if len(r.Worn) == 0 || len(next.positions[r.ID]) != 0 || !next.SetPositions(r.ID, r.Worn) {
			return fail
		}
	}
	if !next.marshalsTo(data, proof) {
		return fail
	}
	*w = next
	return nil
}
