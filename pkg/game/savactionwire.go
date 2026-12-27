package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"encoding/binary"
	"fmt"
)

func currentActionTargetKey(state *SnapshotSAVDocument, w *sim.World, id sim.EntityID, kind sim.AttackTargetKind) (uint32, error) {
	if kind == sim.AttackTargetUnit {
		if _, ok := w.Entity(id); ok {
			return savedCurrentOrderActorKey(state, w, w.EntityView(), id)
		}
		return 0, nil // removed target: exact absent endpoint in the supplement
	}
	if kind != sim.AttackTargetStructure {
		return 0, fmt.Errorf("invalid current target class")
	}
	rows, _, _ := w.SavedStructures()
	if len(rows) == 0 {
		objects, err := currentStructureObjects(state.Document, w)
		if err != nil {
			return 0, err
		}
		if index := objects[id]; index != 0 && int(index) <= len(state.Document.Objects) {
			return savedStructureValue(&state.Document.Objects[index-1], "Identity")
		}
		return 0, nil
	}
	present := false
	for _, s := range rows {
		if sim.EntityID(s.ID) == id {
			present = true
			found := false
			for _, r := range state.Document.Objects {
				key, err := savedStructureValue(&r, "Identity")
				if err == nil && key == s.SourceKey {
					if found {
						return 0, fmt.Errorf("ambiguous structure target")
					}
					found = true
				}
			}
			if found && s.SourceKey != 0 {
				return s.SourceKey, nil
			}
		}
	}
	if !present {
		return 0, nil
	}
	return 0, fmt.Errorf("current structure target has no exact object")
}

// Authored orders already own their current raw scalar/ring operands. This
// pass translates only typed endpoints. Repair-stage and runtime scheduling
// differences remain in the supplement; they cannot leave stale target keys.
func projectNativeOrder(state *SnapshotSAVDocument, w *sim.World, entities []sim.Entity, index archiveIndex, o sim.SavedActorOrder) error {
	var e sim.Entity
	found := false
	for _, v := range entities {
		if v.ID == o.Entity {
			e, found = v, true
			break
		}
	}
	if !found {
		return fmt.Errorf("current order actor is absent")
	}
	if !e.Alive() && o.FallenSlot != 0 {
		key, err := currentActionTargetKey(state, w, o.FallenTarget, sim.AttackTargetUnit)
		if err != nil {
			return err
		}
		o = sim.ProjectActorOrderTargets(e, o, key, key)
		o.Authored = false
		return projectSavedOrderFields(&state.Document.Objects[index-1], o)
	}
	var attack, escort uint32
	var err error
	id, kind, requested := e.RequestedAttackTarget()
	if requested {
		attack, err = currentActionTargetKey(state, w, id, kind)
		if err != nil {
			return err
		}
	}
	if e.HasEscortTarget {
		escort, err = currentActionTargetKey(state, w, e.EscortTarget, sim.AttackTargetUnit)
		if err != nil {
			return err
		}
	}
	// A body's retained order still names the state it held alive. The dying
	// tick stores 0 there (UNIT-403), and death cleared the patrol.
	if !e.Alive() && !e.HealthOnly() && sim.LivingOnlyActorState(o.State) {
		o.State, o.Patrol = 0, nil
	}
	o = sim.ProjectActorOrderTargets(e, o, w.QueuedVictimWord(e, o, attack), escort)
	o = w.ProjectActorAcquireOrder(e, o)
	o = sim.ProjectActorRetreatOrder(e, o)
	o.Authored = false
	return projectSavedOrderFields(&state.Document.Objects[index-1], o)
}

// projectCrossingProgress writes progress 3, the step slot, into the order of
// each actor between two cell centres (UNIT-427, AI-1091). LOAD goes on with
// the crossing by it.
func projectCrossingProgress(state *SnapshotSAVDocument, w *sim.World) error {
	for _, b := range state.Actors {
		e, held := w.Entity(b.EntityID)
		if b.Retired || b.ObjectIndex == 0 || !held || !betweenCells(e) {
			continue
		}
		order, err := savedMotionRaw(&state.Document.Objects[b.ObjectIndex-1], "U158", 148)
		if err != nil {
			return err
		}
		writeCrossingProgress(order, e)
	}
	return nil
}

// betweenCells is a living actor on the map between two cell centres.
func betweenCells(e sim.Entity) bool {
	return e.Alive() && !e.OffMap && e.Transit != 0 && e.Stride.Present
}

// writeCrossingProgress is the step slot of one order.
func writeCrossingProgress(order []byte, e sim.Entity) {
	if betweenCells(e) && order[9] == 0 {
		order[9] = 3
	}
}

// castOrderWords are the words a cast that runs or is armed keeps in its caster's
// Order: the pending kind +8, the progress +9, the wind-up step +0x15, the
// operands and the retain byte +0x60.
type castOrderWords struct {
	kind, step            uint8
	armed, retain, atCell bool
	repeats               bool // the order itself repeats its cast (SAV-1786)
	target, spell         uint32
	x, y                  int32
	reach                 uint8
}

func (c castOrderWords) put(w *sim.World, caster sim.Entity, raw [144]byte) [144]byte {
	raw[8], raw[9], raw[0x15] = c.kind, 2, c.step
	// An armed cast is an order that has not installed its cast.
	if c.armed {
		raw[9] = 0
	}
	raw = sim.ProjectCastOrderOperands(raw, c.target, c.spell, c.x, c.y, c.reach, c.atCell)
	if c.retain || c.repeats {
		// MAGIC-253: manual walks clear the flag; selectors keep 1.
		raw[0x60] = 1
		if !w.KeepsCastRetain() && c.armed && !caster.HasAttackTarget && !c.repeats {
			raw[0x60] = 0
		}
	}
	return raw
}

// AI-ORDER-039/MAGIC-221 own the live order-8/9 endpoints and Spell range.
// MAGIC-CADENCE-126/127 own cast state d/e, phase5/7 and completion. The
// native one-shot/payment/retry scheduler is separately typed, not inferred
// by executing an original callback at SAVE or LOAD.
func projectCurrentCastWire(state *SnapshotSAVDocument, w *sim.World) error {
	actions := w.Actions()
	actors := map[sim.EntityID]archiveIndex{}
	for _, b := range state.Actors {
		if !b.Retired {
			actors[b.EntityID] = b.ObjectIndex
		}
	}
	items := savedObjectIndices(state.Objects)
	for _, e := range w.Entities() {
		index := actors[e.ID]
		if index == 0 {
			continue
		}
		r := &state.Document.Objects[index-1]
		if spell := e.AdmittedBookSpell; int(spell) > sim.BookIDs {
			// A spell past the book's slots has no Spell record.
			savedObjectSetValue(r, "U44", 0)
		} else if spell != 0 {
			refs, _ := savedObjectRefs(r, "Spells")
			if int(spell) <= len(refs) && refs[spell-1] != 0 && int(refs[spell-1]) <= len(state.Document.Objects) {
				key, err := savedStructureValue(&state.Document.Objects[refs[spell-1]-1], "This")
				if err != nil {
					return err
				}
				savedObjectSetValue(r, "U44", key)
			}
		}
		// ITEM-CASTSTATE-056: U68 is an archive borrow, U64 a reminted
		// Spell key. An active weapon cast borrows its current held object.
		if e.HasAttackTarget && e.AttackPhase == sim.AttackCasting && !e.PendingOrder.RowAdmitted {
			equipped, _ := w.EquippedItems(e.ID)
			item := items[equipped[0].ObjectID]
			if item != 0 {
				refs, _ := savedObjectRefs(&state.Document.Objects[item-1], "WeaponSpell")
				if len(refs) == 1 && refs[0] != 0 {
					key, err := savedStructureValue(&state.Document.Objects[refs[0]-1], "This")
					if err != nil {
						return err
					}
					savedObjectSetValue(r, "U64", key)
					savedObjectSetRefs(r, "U68", []archiveIndex{item}, false)
					mustSetRaw(r, "U54", binary.LittleEndian.AppendUint32(nil, 0xd))
				}
			}
		}
	}
	// operands are the target key, the Spell key and the Spell's range of one
	// cast's operands, for the actor fields or for the order block.
	operands := func(r *sav.DocumentRecordData, target sim.EntityID, atCell bool, spell uint16, book bool) (uint32, uint32, byte, error) {
		key := uint32(0)
		if !atCell {
			var err error
			key, err = savedCurrentOrderActorKey(state, w, w.EntityView(), target)
			if err != nil {
				// A target removed during the same tick is explicitly absent in
				// the continuation, not a dangling numeric pointer in the wire.
				if _, ok := w.Entity(target); ok {
					return 0, 0, 0, err
				}
			}
		}
		spellKey := uint32(0)
		rangeByte := byte(0)
		if book {
			refs, _ := savedObjectRefs(r, "Spells")
			if spell >= 1 && int(spell) <= len(refs) && refs[spell-1] != 0 {
				sr := &state.Document.Objects[refs[spell-1]-1]
				var err error
				spellKey, err = savedStructureValue(sr, "This")
				if err != nil {
					return 0, 0, 0, err
				}
				rangeValue, err := savedStructureValue(sr, "S09")
				if err != nil {
					return 0, 0, 0, err
				}
				rangeByte = byte(rangeValue)
			}
		}
		return key, spellKey, rangeByte, nil
	}
	// write projects one cast: the actor fields from the cast in flight f
	// (AI-1093), the order block from the order's own operands.
	write := func(caster, target sim.EntityID, atCell bool, x, y int32, spell uint16, f sim.ActorCast, remaining, phase, progress uint8, complete bool, book, retain, repeats bool) error {
		index := actors[caster]
		if index == 0 {
			return fmt.Errorf("current cast has no caster object")
		}
		r := &state.Document.Objects[index-1]
		key, spellKey, rangeByte, err := operands(r, target, atCell, spell, book)
		if err != nil {
			return err
		}
		flightKey, flightSpellKey := key, spellKey
		if f.Target != target || f.AtCell != atCell || f.Spell != spell {
			if flightKey, flightSpellKey, _, err = operands(r, f.Target, f.AtCell, f.Spell, book); err != nil {
				return err
			}
		}
		stateCode := uint32(0xd)
		// An armed cast has not installed its spell, so the actor's selection
		// stays the spell it last admitted, which U44 already carries.
		if book && spellKey != 0 && phase != sim.BookPhaseApproach {
			savedObjectSetValue(r, "U44", spellKey)
		}
		if f.AtCell {
			stateCode = 0xe
		}
		// A book cast's pending kind is the one its order holds, armed
		// approach included (MAGIC-569).
		inner := sim.CastOrderKind(atCell)
		if book {
			inner = w.PendingCastKind(caster)
		}
		wirePhase := uint32(0)
		if phase == 1 {
			wirePhase = 5
		}
		if phase == 2 {
			wirePhase = 7
		}
		// The caster of an armed cast stays in its walking state.
		armed := book && phase == sim.BookPhaseApproach
		if !armed {
			mustSetRaw(r, "U54", binary.LittleEndian.AppendUint32(nil, stateCode))
			mustSetRaw(r, "U58", binary.LittleEndian.AppendUint32(nil, wirePhase))
			savedObjectSetValue(r, "U5C", flightKey)
			savedObjectSetValue(r, "U60", uint32(uint8(f.X)))
			savedObjectSetValue(r, "U61", uint32(uint8(f.Y)))
			savedObjectSetValue(r, "U64", flightSpellKey)
			// Native consumables are detached reservations, not the researched
			// weapon-borrow route. Their complete current object/child graph lives
			// in the typed supplement (DIV-1369); never retain an obsolete borrow.
			savedObjectSetRefs(r, "U68", []archiveIndex{0}, false)
			savedObjectSetValue(r, "U6C", uint32(remaining))
			savedObjectSetValue(r, "U136", 0)
			if complete {
				savedObjectSetValue(r, "U136", 1)
			}
		}
		order, err := savedMotionRaw(r, "U158", 148)
		if err != nil {
			return err
		}
		e, _ := w.Entity(caster)
		raw := castOrderWords{kind: inner, step: progress, armed: armed, retain: retain, repeats: repeats, atCell: atCell,
			target: key, spell: spellKey, x: x, y: y, reach: rangeByte}.put(w, e, [144]byte(order))
		copy(order, raw[:])
		if e.Retreat.Known {
			current := sim.ProjectActorRetreatOrder(e, sim.SavedActorOrder{Raw: raw})
			mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, current.State))
			copy(order[8:12], current.Raw[8:12])
		}
		return nil
	}
	// refused projects a cast order whose way was refused: the command state 13
	// or 14 and the operands stay, the pending kind and the actor's action are
	// those of the order that runs beside it (AI-1296, R2-ENGINE-3687).
	refused := func(c sim.BookContinuation) error {
		index := actors[c.Caster]
		if index == 0 {
			return fmt.Errorf("refused cast has no caster object")
		}
		r := &state.Document.Objects[index-1]
		key, spellKey, _, err := operands(r, c.Target, c.AtCell, c.Spell, true)
		if err != nil {
			return err
		}
		order, err := savedMotionRaw(r, "U158", 148)
		if err != nil {
			return err
		}
		stateCode := uint32(0xd)
		if c.AtCell {
			stateCode = 0xe
		}
		mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, stateCode))
		var raw [144]byte
		copy(raw[:], order)
		raw = sim.ProjectRefusedCastOperands(raw, key, spellKey, c.X, c.Y, c.AtCell)
		copy(order, raw[:])
		return nil
	}
	for _, c := range actions.Books {
		caster, _ := w.Entity(c.Caster)
		if c.Phase == sim.BookPhaseRefused {
			if err := refused(c); err != nil {
				return err
			}
			continue
		}
		f := sim.OrderCast(c.Target, c.X, c.Y, c.Spell, c.AtCell)
		if c.Flight != nil {
			f = *c.Flight
		}
		if err := write(c.Caster, c.Target, c.AtCell, c.X, c.Y, c.Spell, f, c.Remaining, c.Phase, c.Progress, c.Complete, true,
			c.Retained && creatureHoldsSlots(caster), c.Repeats); err != nil {
			return err
		}
	}
	var scrollKeys []uint32
	for i, c := range actions.Scrolls {
		if c.Queued {
			// A waiting scroll owns no order; the action continuation carries it.
			continue
		}
		id, _, ok := sim.ScrollSpell(c.Item)
		if !ok {
			return fmt.Errorf("current reservation is not a scroll")
		}
		if e, ok := w.Entity(c.Caster); ok && e.PendingOrder.Kind == sim.PendingScroll {
			index := actors[c.Caster]
			if index == 0 {
				return fmt.Errorf("pending scroll has no caster object")
			}
			r := &state.Document.Objects[index-1]
			savedObjectSetRefs(r, "U68", []archiveIndex{items[c.Item.ObjectID]}, false)
			stateCode, target := uint32(0xd), uint32(0)
			if c.AtCell {
				stateCode = 0xe
			} else {
				var err error
				target, err = savedCurrentOrderActorKey(state, w, w.EntityView(), c.Target)
				if err != nil {
					return err
				}
			}
			mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, stateCode))
			order, err := savedMotionRaw(r, "U158", 148)
			if err != nil {
				return err
			}
			rule, _ := w.Spell(uint32(id))
			var raw [144]byte
			copy(raw[:], order)
			raw = sim.ProjectCastOrderOperands(raw, target, 0, c.X, c.Y, rule.MaxRange, c.AtCell)
			copy(order, raw[:])
			order[8] = 0
			if e.PendingOrder.RowAdmitted {
				order[8], order[9] = sim.CastOrderKind(c.AtCell), 2
				mustSetRaw(r, "U54", binary.LittleEndian.AppendUint32(nil, stateCode))
				if c.AtCell {
					// The install stands the order down, sets its latch and
					// leaves the actor's old target (AI-1261, R2-ENGINE-543).
					mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, 0xc))
					order[8], order[0x15] = 0, 0
					binary.LittleEndian.PutUint32(order[0x50:], 1)
					binary.LittleEndian.PutUint32(order[0x60:], 0)
				} else {
					savedObjectSetValue(r, "U5C", target)
				}
				savedObjectSetValue(r, "U60", uint32(uint8(c.X)))
				savedObjectSetValue(r, "U61", uint32(uint8(c.Y)))
				savedObjectSetValue(r, "U64", 0)
			}
			continue
		}
		phase := uint8(0)
		if c.Started {
			phase = 1
		}
		f := sim.OrderCast(c.Target, c.X, c.Y, id, c.AtCell)
		if c.Started && i+1 < len(actions.Scrolls) && actions.Scrolls[i+1].Caster == c.Caster && actions.Scrolls[i+1].Held {
			q := actions.Scrolls[i+1]
			next, _, ok := sim.ScrollSpell(q.Item)
			if !ok {
				return fmt.Errorf("invalid held scroll")
			}
			if scrollKeys == nil {
				var err error
				scrollKeys, err = sav.ReserveDocumentKeys(*state.Document, len(actions.Scrolls))
				if err != nil {
					return err
				}
			}
			index := actors[c.Caster]
			if index == 0 {
				return fmt.Errorf("held scroll has no caster")
			}
			r := &state.Document.Objects[index-1]
			hand, _ := savedObjectRefs(r, "U68")
			if err := write(c.Caster, q.Target, q.AtCell, q.X, q.Y, next, f, c.Remaining, phase, 0, false, false, false, false); err != nil {
				return err
			}
			savedObjectSetRefs(r, "U68", hand, false)
			savedObjectSetValue(r, "U64", scrollKeys[i])
			savedObjectSetValue(r, "U44", 0)
			code := uint32(0xd)
			if q.AtCell {
				code = 0xe
			}
			mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, code))
			if q.BeforeRestore {
				mustSetRaw(r, "U54", make([]byte, 4))
			}
			order, err := savedMotionRaw(r, "U158", 148)
			if err != nil {
				return err
			}
			order[8], order[0x5c] = 0, 1
			if c.AtCell {
				order[0x5c] = 0
			}
			binary.LittleEndian.PutUint32(order[0x30:], scrollKeys[i+1])
			continue
		}
		if err := write(c.Caster, c.Target, c.AtCell, c.X, c.Y, id, f, c.Remaining, phase, 0, false, false, false, false); err != nil {
			return err
		}
	}
	return nil
}

// readCurrentCastFlights is the LOAD half of write: each installed book cast
// takes its cast in flight from its caster's actor fields (AI-1093), the
// action word U54, the target key U5C, the cell U60/U61 and the Spell key U64
// through the caster's own book. Fields that name the order's own operands,
// or that do not resolve, leave the cast following its order.
func readCurrentCastFlights(state *SnapshotSAVDocument, a *currentActionData) error {
	doc := state.Document
	keys := savedActorKeysOf(state)
	objects := map[sim.EntityID]archiveIndex{}
	for _, b := range state.Actors {
		if b.Retired || b.ObjectIndex == 0 || int(b.ObjectIndex) > len(doc.Objects) {
			continue
		}
		objects[b.EntityID] = b.ObjectIndex
	}
	for i := range a.Actions.Books {
		c := &a.Actions.Books[i]
		c.Flight = nil
		if c.Phase == sim.BookPhaseApproach || c.Phase == sim.BookPhaseRefused || objects[c.Caster] == 0 {
			continue
		}
		r := &doc.Objects[objects[c.Caster]-1]
		action, err := savedMotionRaw(r, "U54", 4)
		if err != nil {
			return err
		}
		value := func(name string) uint32 { v, _ := savedStructureValue(r, name); return v }
		code := binary.LittleEndian.Uint32(action)
		f := sim.ActorCast{X: int32(value("U60")), Y: int32(value("U61")), AtCell: code == 0xe}
		if code != 0xd && code != 0xe {
			continue
		}
		if !f.AtCell {
			target, ok := keys.Resolve(value("U5C"))
			if !ok {
				continue
			}
			f.Target = target
		}
		refs, _ := savedObjectRefs(r, "Spells")
		for j, ref := range refs {
			if ref == 0 || int(ref) > len(doc.Objects) {
				continue
			}
			if key, err := savedStructureValue(&doc.Objects[ref-1], "This"); err == nil && key != 0 && key == value("U64") {
				f.Spell = uint16(j + 1)
				break
			}
		}
		// The record keeps the cell in a byte, so the order is narrowed to it here.
		order := sim.OrderCast(c.Target, c.X, c.Y, c.Spell, c.AtCell)
		order.X, order.Y = int32(uint8(order.X)), int32(uint8(order.Y))
		if f.Spell == 0 || f == order {
			continue
		}
		c.Flight = &f
	}
	return nil
}
