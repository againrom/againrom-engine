package sim

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
)

// DeadBody is the whole of a dead actor the World holds as no entity, kept
// until the mission ends: the actor as he stood when his body left the field,
// the items he still wore and carried with their object identity, and the
// effects of his dead record. Nothing in play reads it: it drops no loot,
// takes no blow and returns no entity. SAVE writes the actor's record from it.
//
// A body still on the field is an entity; its row holds only what the entity
// does not: the effects its teardown ended and, for a loaded dead record,
// the record's items.
type DeadBody struct {
	ID       EntityID
	Body     *BodyEntity
	Worn     [EquipSlots]ItemInstance
	Carried  []ItemStack
	Children []ItemChildren
	Effects  []BodyEffect
	// InnMarked is the places (ItemChildren.Place) of the items that carry the
	// Inn's enchant mark. The items say it; formedBody writes the list.
	InnMarked []uint32
	// Positions is what the body wears in the places a mod adds. The dead
	// record of twelve places does not hold it.
	Positions []Position `json:",omitempty"`
	// form is the row's bytes in the World's form. A row never changes once
	// stored, so they are made once.
	form []byte
}

// BodyEntity is a departed actor without references into the World.
type BodyEntity Entity

func (e BodyEntity) MarshalJSON() ([]byte, error) { return sparseJSON(e) }
func (b DeadBody) MarshalJSON() ([]byte, error)   { return sparseJSON(b) }

// ItemChildren is the identity of the objects a kept item owns: the Token of
// each of its effects, in order, and the key of its weapon's Spell. Place is
// the equipment slot, or EquipSlots plus the position in the container.
type ItemChildren struct {
	Place   uint32
	Effects []SavedObjectToken
	Spell   uint32
}

// BodyEffect is one Effect of a dead record. Nothing runs it. A zero Identity
// is an effect no document has named yet.
type BodyEffect struct {
	Token SavedObjectToken
	Value ItemEffect
	Spell uint8
}

// EffectEnded is the mode bit the effect timer sets when it ends an effect
// (MAGIC-304, R2-ENGINE-695).
const EffectEnded uint8 = 0x80

const (
	maxBodyCarried = 65535
	maxBodyCount   = 65535
	maxBodyEffects = 65535
	// addedBodyPlace is InnMarked's number of the first added place.
	addedBodyPlace uint32 = 1 << 24
)

// Clone returns a copy that shares no slice or pointer with b.
func (b DeadBody) Clone() DeadBody {
	b.Worn = cloneEquipment(b.Worn)
	b.Carried = slices.Clone(b.Carried)
	for i := range b.Carried {
		b.Carried[i] = b.Carried[i].Clone()
	}
	b.Children = slices.Clone(b.Children)
	for i := range b.Children {
		b.Children[i].Effects = slices.Clone(b.Children[i].Effects)
	}
	b.Effects = slices.Clone(b.Effects)
	b.InnMarked = slices.Clone(b.InnMarked)
	b.Positions = ClonePositions(b.Positions)
	if len(b.Positions) == 0 {
		b.Positions = nil
	}
	if b.Body != nil {
		body := *b.Body
		b.Body = &body
	}
	b.form = nil
	return b
}

func (b DeadBody) empty() bool {
	return b.Body == nil && len(b.Carried) == 0 && len(b.Effects) == 0 && !b.wears()
}

func (b DeadBody) wears() bool {
	return !equipmentItemsEmpty(b.Worn) || len(b.Positions) != 0
}

// HoldsItems reports whether the body's dead record holds anything: a worn
// thing of the twelve places or a carried one.
func (b DeadBody) HoldsItems() bool { return !equipmentItemsEmpty(b.Worn) || len(b.Carried) != 0 }

// ChildrenAt is the identity of the objects owned by the item at place.
func (b DeadBody) ChildrenAt(place uint32) (ItemChildren, bool) {
	for _, c := range b.Children {
		if c.Place == place {
			return c, true
		}
	}
	return ItemChildren{}, false
}

// departedEntity is the actor without references into the World.
func departedEntity(e Entity) Entity {
	e.attackNotice = attackNotice{}
	e.AreaHitCount = 0
	e.CellMoveWord = 0
	if e.spentCorpse() {
		e.DeathItem = DeathItemRoll{}
	}
	// A removed body is off the dead list, as the LOAD that restores it leaves it.
	e.deadRank = 0
	// A departed body carries no runtime id.
	e.SourceBinding.RuntimeID = 0
	e.NativeBasis = NativeActorBasis{}
	e.clearKillCredit()
	e.clearAttack()
	e.clearPendingAttack()
	e.HasEscortTarget, e.EscortTarget = false, 0
	e.Pursuit.Held, e.Pursuit.Victim = false, 0
	if e.PendingOrder.Kind == PendingActorCast {
		e.PendingOrder = PendingOrder{}
	}
	if e.HeldOrder.Kind == HeldOrderBody {
		e.HeldOrder = HeldOrder{}
	}
	return e
}

// DeadBodies returns the kept bodies in ID order.
func (w *World) DeadBodies() []DeadBody {
	out := make([]DeadBody, len(w.deadBodies))
	for i, b := range w.deadBodies {
		out[i] = b.Clone()
	}
	return out
}

// bodyItem is a held item as a body keeps it. A registered object leaves the
// registry with its actor, so its record, and the identity of the objects it
// owns, move onto the item.
func (w *World) bodyItem(item ItemInstance) (ItemInstance, ItemChildren) {
	item = item.Clone()
	var owned ItemChildren
	if item.ObjectID != 0 {
		item.NativeRecord = nil
		if row := w.savedObjects.item(item.ObjectID); row != nil {
			token := row.Token
			token.T1C = 0 // the price is an item field of its own
			item.NativeRecord = &NativeItemRecord{Class: item.SourceEquipment.Class, Token: token, F45: row.F45, F46: row.F46, F47: row.F47, F48: row.F48}
			for _, id := range row.Effects {
				for _, effect := range w.savedObjects.Effects {
					if effect.ID == id {
						owned.Effects = append(owned.Effects, effect.Token)
					}
				}
			}
			for _, spell := range w.savedObjects.Spells {
				if row.Spell != 0 && spell.ID == row.Spell {
					owned.Spell = spell.This
				}
			}
		}
	}
	item.ObjectID, item.LoadedWord = 0, 0
	return item, owned
}

// bodyHoldings is what entity i wears and carries, as a body keeps it. A
// stack wider than one record's count is split as the SAV writer splits it;
// the first part keeps the identity. A body's record has the twelve worn
// places alone, so what an added place holds is in its pack.
func (w *World) bodyHoldings(i int) DeadBody {
	b := DeadBody{ID: w.entities[i].ID}
	hold := func(item ItemInstance, place int) ItemInstance {
		item, owned := w.bodyItem(item)
		if len(owned.Effects) != 0 || owned.Spell != 0 {
			owned.Place = uint32(place)
			b.Children = append(b.Children, owned)
		}
		return item
	}
	for slot, item := range Worn(&w.equipment[i]) {
		if !item.Empty() {
			b.Worn[slot] = hold(item, slot)
		}
	}
	for _, p := range w.positions[b.ID] {
		p.Item, _ = w.bodyItem(w.wornItem(i, p.Slot))
		p.Reference, p.Handle = 0, 0
		b.Positions = append(b.Positions, p)
	}
	for _, st := range w.carried[i] {
		if st.Empty() || len(b.Carried) >= maxBodyCarried {
			continue
		}
		b.Carried = append(b.Carried, splitBodyStack(StackItem(hold(st.Instance(), EquipSlots+len(b.Carried)), st.Count))...)
	}
	return b
}

func splitBodyStack(st ItemStack) []ItemStack {
	var out []ItemStack
	item := st.Instance()
	for count := st.Count; count != 0; {
		part := min(count, uint32(maxBodyCount))
		out = append(out, StackItem(item, part))
		item.NativeRecord = nil
		count -= part
	}
	return out
}

// keepDeadBody stores entity i's body when its removal left a terminal row
// with one. It runs after the terminal row is written and before the entity
// leaves the slices. held is what he wore and carried, read before his item
// objects left the registry.
func (w *World) keepDeadBody(i int, held DeadBody) {
	e := w.entities[i]
	if !w.leavesDeadBody(e.ID) {
		w.dropDeadBody(e.ID)
		return
	}
	if at, ok := w.deadBodyAt(e.ID); ok {
		// A corpse of a loaded record holds its items here.
		prior := w.deadBodies[at]
		held.Effects = slices.Clone(prior.Effects)
		if !held.HoldsItems() {
			held.Worn, held.Carried, held.Children = prior.Worn, prior.Carried, prior.Children
		}
		if len(held.Positions) == 0 {
			held.Positions = ClonePositions(prior.Positions)
		}
	}
	for _, effect := range w.attached {
		if effect.Target == e.ID && !w.game.decay.ends(effect) {
			if row, ok := AttachmentEffect(w.SpellGame(), effect); ok {
				held.Effects = append(held.Effects, BodyEffect{Token: row.Token, Value: row.Value, Spell: row.E0C})
			}
		}
	}
	body := BodyEntity(departedEntity(e))
	held.Body = &body
	w.storeDeadBody(held)
}

// ends reports whether the death pass ends e and takes it out of the body's
// list: every effect in the first game (MAGIC-942), a timed one in the second,
// which leaves the others as they stand (R2-ENGINE-786, R2-ENGINE-1790).
func (l decayLadder) ends(e ActiveEffect) bool { return l.endsEvery || effectIsTimed(e.Mode) }

// BlankAttachmentKind resolves a zero kind by spell (MAGIC-899, R2-ENGINE-024).
func BlankAttachmentKind(game rules.SpellGame, spell uint16) EffectKind {
	for _, a := range spellRowOf(game).blankAttachments {
		if a.spell == spell {
			return a.kind
		}
	}
	return EffectNone
}

// AttachmentEffect is the Effect object of an attachment, without identity;
// false is one no Effect record can hold.
func AttachmentEffect(game rules.SpellGame, e ActiveEffect) (SavedEffectObject, bool) {
	kind := OriginalEffectKind(e.Kind)
	if kind == 0 && e.Kind != EffectNone || e.Mode == 0 || e.Mode&^(EffectDuration|EffectContinuous|EffectCharges) != 0 {
		return SavedEffectObject{}, false
	}
	row := SavedEffectObject{E0C: uint8(e.Spell), Value: ItemEffect{Kind: kind, Mode: uint8(e.Mode), Operand: shopstock.PackOperand(intmath.Word(e.Magnitude), e.Remaining)}}
	row.Token.T0C = row.E0C
	attaches := AreaArmAttaches(e.Spell)
	switch e.Spell { // MAGIC-899
	case 5, 10, 15, 16, 18, 20, 22, 23, 24, 27, 28:
		attaches = true
	}
	if attaches {
		row.Token.T0E = 2*e.Spell + 8
	}
	if BlankAttachmentKind(game, e.Spell) == e.Kind {
		row.Value.Kind = 0
	}
	return row, true
}

func (w *World) deadBodyAt(id EntityID) (int, bool) {
	return slices.BinarySearchFunc(w.deadBodies, id, func(b DeadBody, id EntityID) int { return cmp.Compare(b.ID, id) })
}

// storeDeadBody puts b in ID order in place of the row of its ID; an empty
// row leaves none. The rows are shared by copies of the World, so the list is
// copied and a stored row is never written again.
func (w *World) storeDeadBody(b DeadBody) {
	w.dropDeadBody(b.ID)
	if b.empty() {
		return
	}
	at, _ := w.deadBodyAt(b.ID)
	w.deadBodies = slices.Insert(slices.Clone(w.deadBodies), at, formedBody(b))
}

func (w *World) dropDeadBody(id EntityID) {
	if _, held := w.deadBodyAt(id); held {
		w.deadBodies = slices.DeleteFunc(slices.Clone(w.deadBodies), func(b DeadBody) bool { return b.ID == id })
	}
}

// formedBody is b as its bytes give it back, with those bytes: a stored row
// holds nothing the World's form does not.
func formedBody(b DeadBody) DeadBody {
	b.InnMarked = nil
	for slot, item := range Worn(&b.Worn) {
		if item.innMarked {
			b.InnMarked = append(b.InnMarked, uint32(slot))
		}
	}
	for i, st := range b.Carried {
		if st.innMarked {
			b.InnMarked = append(b.InnMarked, uint32(EquipSlots+i))
		}
	}
	for i, p := range b.Positions {
		if p.Item.innMarked {
			b.InnMarked = append(b.InnMarked, addedBodyPlace+uint32(i))
		}
	}
	raw, err := json.Marshal(b)
	var out DeadBody
	if err != nil || json.Unmarshal(raw, &out) != nil {
		out = b.Clone()
		raw = nil
	}
	out.markInnItems()
	out.form = raw
	return out
}

// markInnItems marks the items InnMarked lists. A place with no item marks
// nothing.
func (b *DeadBody) markInnItems() {
	for _, place := range b.InnMarked {
		if place < EquipSlots {
			b.Worn[place].innMarked = !b.Worn[place].Empty()
		} else if i := int(place - EquipSlots); i < len(b.Carried) {
			b.Carried[i].innMarked = true
		} else if i := int(place) - int(addedBodyPlace); i >= 0 && i < len(b.Positions) {
			b.Positions[i].Item.innMarked = true
		}
	}
}

// leavesDeadBody is a row whose body the original keeps: a retained original
// dead actor at its terminal stage, or a departed native actor that does not
// leave its body at teardown.
func (w *World) leavesDeadBody(id EntityID) bool {
	for _, row := range w.currentTerminalActors {
		if row.ID == id {
			return !row.LeavesNoBody()
		}
	}
	return slices.ContainsFunc(w.originalDead, func(row originalDeadRecord) bool { return row.ID == id && row.terminal.Stage != 0 })
}

// RestoreBodyPositions gives the kept body of id what it wore in added places,
// which its dead record does not hold. It changes nothing on refusal.
func (w *World) RestoreBodyPositions(id EntityID, positions []Position) error {
	row := DeadBody{ID: id}
	if at, ok := w.deadBodyAt(id); ok {
		row = w.deadBodies[at].Clone()
	}
	row.Positions = PlainPositions(positions)
	next := *w
	next.storeDeadBody(row)
	if err := next.deadBodiesFault(); err != nil {
		return err
	}
	w.deadBodies = next.deadBodies
	return nil
}

// RestoreDeadBodies adopts the bodies a LOAD read from dead records. A row
// replaces the row of the same ID; an empty row removes it. It changes
// nothing on refusal.
func (w *World) RestoreDeadBodies(rows []DeadBody) error {
	if w == nil {
		return fmt.Errorf("sim: dead body restore has no world")
	}
	next := *w
	for _, r := range rows {
		r = r.Clone()
		for slot := range Worn(&r.Worn) {
			r.Worn[slot].ObjectID, r.Worn[slot].LoadedWord = 0, 0
		}
		for i := range r.Carried {
			r.Carried[i].ObjectID, r.Carried[i].LoadedWord = 0, 0
		}
		for i := range r.Positions {
			r.Positions[i].Item.ObjectID, r.Positions[i].Item.LoadedWord = 0, 0
		}
		if r.Body != nil {
			body := BodyEntity(departedEntity(Entity(*r.Body)))
			r.Body = &body
		}
		next.storeDeadBody(r)
	}
	if err := next.deadBodiesFault(); err != nil {
		return err
	}
	w.deadBodies = next.deadBodies
	// A row states the body beside it, which the next SAVE writes: its worn
	// places, and the maximum when the save named no record.
	for i := range w.currentTerminalActors {
		row := &w.currentTerminalActors[i]
		if at := slices.IndexFunc(w.deadBodies, func(b DeadBody) bool { return b.ID == row.ID && b.Body != nil }); at >= 0 {
			if !row.MaxHPPresent {
				row.MaxHP, row.MaxHPPresent = w.deadBodies[at].Body.MaxHP, true
			}
			row.Worn = 0
			for slot, item := range Worn(&w.deadBodies[at].Worn) {
				if !item.Empty() {
					row.Worn |= 1 << slot
				}
			}
		}
	}
	// A corpse entity holds nothing of its own: the row is its contents.
	for _, r := range rows {
		if i := indexOfEntity(w.entities, r.ID); i >= 0 && w.originalCorpseEntity(r.ID) {
			w.carried[i], w.equipment[i] = nil, [EquipSlots]ItemInstance{}
			syncWeaponItem(&w.entities[i], ItemInstance{})
			w.recomputeLoad(i)
		}
	}
	return nil
}

func bodyItemFault(item ItemInstance) bool {
	return item.ObjectID != 0 || item.Code == 0 || item.ValidateWeight() != nil
}

func (w *World) deadBodiesFault() error {
	if len(w.deadBodies) == 0 {
		return nil
	}
	leaves, corpses := map[EntityID]bool{}, map[EntityID]bool{}
	for _, row := range w.currentTerminalActors {
		leaves[row.ID] = !row.LeavesNoBody()
	}
	for _, row := range w.originalDead {
		leaves[row.ID] = leaves[row.ID] || row.terminal.Stage != 0
		corpses[row.ID] = row.terminal.Stage == 0
	}
	for n, b := range w.deadBodies {
		if n > 0 && b.ID <= w.deadBodies[n-1].ID || b.empty() || len(b.Carried) > maxBodyCarried || len(b.Effects) > maxBodyEffects {
			return fmt.Errorf("sim: invalid dead body %d", b.ID)
		}
		if i := indexOfEntity(w.entities, b.ID); i >= 0 {
			if b.Body != nil || b.HoldsItems() && !corpses[b.ID] || !w.entities[i].Dead() {
				return fmt.Errorf("sim: dead body %d is still on the field", b.ID)
			}
		} else if !leaves[b.ID] {
			return fmt.Errorf("sim: dead body %d has no terminal row", b.ID)
		}
		if b.Body != nil && b.Body.ID != b.ID {
			return fmt.Errorf("sim: dead body %d holds another actor", b.ID)
		}
		for _, item := range Worn(&b.Worn) {
			if !item.Empty() && bodyItemFault(item) {
				return fmt.Errorf("sim: invalid worn item on dead body %d", b.ID)
			}
		}
		for k, p := range b.Positions {
			if p.Key == "" || p.Slot <= EquipSlots || p.Slot > lastWornSlot || k > 0 && p.Slot <= b.Positions[k-1].Slot ||
				p.Item.Empty() || bodyItemFault(p.Item) {
				return fmt.Errorf("sim: invalid added worn item on dead body %d", b.ID)
			}
		}
		for _, st := range b.Carried {
			if st.Count == 0 || st.Count > maxBodyCount || bodyItemFault(st.Instance()) {
				return fmt.Errorf("sim: invalid carried item on dead body %d", b.ID)
			}
		}
	}
	return nil
}
