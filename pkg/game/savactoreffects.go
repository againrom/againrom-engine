package game

import (
	"againrom/pkg/savedclass"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/formats/sav"
	"againrom/pkg/intmath"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// Additive native metadata: nil means a predecessor did not restore actor
// attachments. Numeric Token keys are never identity. An expired exclusive
// child keeps its binding with ObjectIndex zero after explicit retirement.
type SnapshotSAVActorEffects struct {
	Version     uint32
	Rows        []SnapshotSAVActorEffect
	Unavailable string
}

type SnapshotSAVActorEffect struct {
	Entity      sim.EntityID
	Spell       uint16
	ObjectIndex archiveIndex
}

// actorEffectKey names effect Nth, from 0, among those of one spell on one
// actor: in the World's list, in the record's Effects and in Rows alike.
type actorEffectKey struct {
	Entity sim.EntityID
	Spell  uint16
	Nth    int
}

// actorEffectKeys hands out the keys of a list read in order.
type actorEffectKeys map[actorEffectKey]int

func (k actorEffectKeys) next(entity sim.EntityID, spell uint16) actorEffectKey {
	key := actorEffectKey{Entity: entity, Spell: spell}
	n := k[key]
	k[key]++
	key.Nth = n
	return key
}

// keys is the key of each row. A retired row stands behind the bound ones of
// its spell: an ended effect gives its place to the next one.
func (s *SnapshotSAVActorEffects) keys() []actorEffectKey {
	out, seen := make([]actorEffectKey, len(s.Rows)), actorEffectKeys{}
	for i, row := range s.Rows {
		out[i] = seen.next(row.Entity, row.Spell)
	}
	return out
}

func activeActorEffects(world *sim.World) map[actorEffectKey]sim.ActiveEffect {
	out, seen := map[actorEffectKey]sim.ActiveEffect{}, actorEffectKeys{}
	for _, e := range world.ActiveEffects() {
		out[seen.next(e.Target, e.Spell)] = e
	}
	return out
}

func originalActorEffect(game rules.SpellGame, value sim.SavedEffectObject, target sim.EntityID) (sim.ActiveEffect, error) {
	e := sim.ActiveEffect{Target: target, Spell: uint16(value.E0C), Magnitude: int32(int16(shopstock.OperandLow(value.Value.Operand))), Remaining: shopstock.OperandHigh(value.Value.Operand)}
	e.Mode = sim.EffectMode(value.Value.Mode)
	kinds := map[uint8]sim.EffectKind{6: sim.EffectHealth, 8: sim.EffectHealthRegeneration, 11: sim.EffectManaRegeneration, 16: sim.EffectAbsorption, 17: sim.EffectSpeed, 19: sim.EffectScanRange, 21: sim.EffectProtectionFire, 22: sim.EffectProtectionWater, 23: sim.EffectProtectionAir, 24: sim.EffectProtectionEarth, 38: sim.EffectInvisible, 39: sim.EffectBless, 40: sim.EffectCurse}
	e.Kind = kinds[value.Value.Kind]
	if value.Value.Kind == 0 {
		e.Kind = sim.BlankAttachmentKind(game, e.Spell)
	}
	// Other tag-0 rows stay blank, admitted only by the World's blank row.
	if value.Value.Mode == 0 || value.Value.Mode > 7 || e.Spell >= sim.SpellIDLimit || e.Kind == sim.EffectNone && (value.Value.Kind != 0 || e.Spell == 0) || e.Spell == 0 && (value.Value.Mode > 2 || e.Kind != sim.EffectHealthRegeneration && e.Kind != sim.EffectManaRegeneration && e.Kind != sim.EffectAbsorption) {
		return e, fmt.Errorf("unsupported actor Effect id%d/kind%d/mode%d", value.E0C, value.Value.Kind, value.Value.Mode)
	}
	return e, nil
}

// importOriginalActorEffects attaches the saved Effects (R2-ENGINE-5404). A
// partial state reads them through held and loads without any that do not bind.
func importOriginalActorEffects(ms *Mission, held *heldDocument) error {
	state := ms.savedDocument
	if state == nil {
		return nil
	}
	if state.Document != nil {
		return attachOriginalActorEffects(ms, state)
	}
	if held == nil || held.doc.World == nil {
		return nil
	}
	if view, err := heldActors(ms, state, held); err == nil {
		_ = attachOriginalActorEffects(ms, view)
	}
	return nil
}

func attachOriginalActorEffects(ms *Mission, state *SnapshotSAVDocument) error {
	metadata := &SnapshotSAVActorEffects{Version: 1}
	incoming := savedDocumentIncoming(state.Document)
	live := &liveEffectReader{doc: state.Document}
	var effects []sim.ActiveEffect
	for _, actor := range state.Actors {
		if actor.Retired {
			continue
		}
		refs, found := savedObjectRefs(&state.Document.Objects[actor.ObjectIndex-1], "Effects")
		if !found {
			return fmt.Errorf("actor %d lacks Effects references", actor.EntityID)
		}
		if retainedDeadEffectOwner(state.Document, actor.ObjectIndex, refs, false, live) {
			continue
		}
		for _, index := range refs {
			if index == 0 || int(index) > len(state.Document.Objects) {
				return fmt.Errorf("actor %d has invalid Effect reference", actor.EntityID)
			}
			if endedDeadEffect(state.Document, actor.ObjectIndex, index) {
				continue
			}
			value, err := savedEffectRecord(&state.Document.Objects[index-1])
			if err != nil {
				metadata.Unavailable = fmt.Sprintf("actor %d Effect%d: %v", actor.EntityID, index, err)
				continue
			}
			effect, err := originalActorEffect(ms.World.SpellGame(), value, actor.EntityID)
			if err == nil && effect.Kind == sim.EffectNone && !ms.World.BlankEffectRow(effect.Spell) {
				err = fmt.Errorf("unsupported actor Effect id%d/kind%d/mode%d", value.E0C, value.Value.Kind, value.Value.Mode)
			}
			if err != nil || incoming[index] != 1 {
				metadata.Unavailable = fmt.Sprintf("actor %d Effect%d requires shared/unsupported attachment lifecycle: %v", actor.EntityID, index, err)
				continue
			}
			effects = append(effects, effect)
			metadata.Rows = append(metadata.Rows, SnapshotSAVActorEffect{Entity: actor.EntityID, Spell: effect.Spell, ObjectIndex: index})
		}
	}
	if err := ms.World.ImportOriginalAttachedEffects(effects); err != nil {
		return err
	}
	state.ActorEffects = metadata
	return nil
}

// retainedDeadEffectOwner reports whether object, holding Effects refs, is a
// dead record whose Effects stay unexecuted (retainedDeadEffects): attached is
// false and the loaded supplement records no live attachment on it.
func retainedDeadEffectOwner(doc *sav.DocumentData, object archiveIndex, refs []archiveIndex, attached bool, live *liveEffectReader) bool {
	if len(refs) == 0 || attached {
		return false
	}
	_, ok := retainedDeadEffects(doc, object)
	return ok && !live.holds(object)
}

// liveEffectReader reads liveEffectObjects once, and only for a document
// that holds a dead record of the retained shape. A supplement it cannot read
// records no live attachment; LOAD refuses such a supplement on its own path,
// and a save point never refuses for it.
type liveEffectReader struct {
	doc  *sav.DocumentData
	read bool
	live map[archiveIndex]bool
}

func (r *liveEffectReader) holds(object archiveIndex) bool {
	if !r.read {
		r.live, _ = liveEffectObjects(r.doc)
		r.read = true
	}
	return r.live[object]
}

// liveEffectObjects names the actor records a native SAV records live
// attachments on: each EffectCasters target joined to its record through the
// supplement's actor bindings, the saved ID namespace the World restores. An
// original SAV records none.
func liveEffectObjects(doc *sav.DocumentData) (map[archiveIndex]bool, error) {
	a, err := readCurrentActions(doc)
	if err != nil || a == nil {
		return nil, err
	}
	targets := map[sim.EntityID]bool{}
	for _, c := range a.Actions.EffectCasters {
		targets[c.Target] = true
	}
	out := map[archiveIndex]bool{}
	for _, b := range a.Bindings {
		if !b.Structure && !b.Missing && b.Object != 0 && targets[b.ID] {
			out[b.Object] = true
		}
	}
	return out, nil
}

func cloneSavedActorEffects(src *SnapshotSAVActorEffects, doc *sav.DocumentData, actors []SnapshotSAVActor) (*SnapshotSAVActorEffects, error) {
	if src == nil {
		return nil, nil
	}
	if src.Version != 1 || doc == nil || len(src.Rows) > len(actors)*29+len(doc.Objects) || len(src.Unavailable) > 600 || strings.ContainsRune(src.Unavailable, 0) {
		return nil, fmt.Errorf("invalid saved actor-effect metadata")
	}
	byActor := map[sim.EntityID]archiveIndex{}
	for _, a := range actors {
		byActor[a.EntityID] = a.ObjectIndex
	}
	objects := map[archiveIndex]bool{}
	incoming := savedDocumentIncoming(doc)
	for _, row := range src.Rows {
		index, found := byActor[row.Entity]
		if !found || row.Spell >= sim.SpellIDLimit || int(row.ObjectIndex) > len(doc.Objects) {
			return nil, fmt.Errorf("invalid saved actor-effect identity")
		}
		if row.ObjectIndex == 0 {
			continue
		}
		if objects[row.ObjectIndex] || doc.Objects[row.ObjectIndex-1].Class != savedclass.EffectName {
			return nil, fmt.Errorf("aliased saved actor Effect")
		}
		objects[row.ObjectIndex] = true
		refs, _ := savedObjectRefs(&doc.Objects[index-1], "Effects")
		if !slices.Contains(refs, row.ObjectIndex) {
			return nil, fmt.Errorf("saved actor Effect lost owner edge")
		}
		if incoming[row.ObjectIndex] != 1 {
			return nil, fmt.Errorf("saved actor Effect acquired a shared owner")
		}
		id, err := savedStructureValue(&doc.Objects[row.ObjectIndex-1], "E0C")
		if err != nil || id != uint32(row.Spell) {
			return nil, fmt.Errorf("saved actor Effect ID differs")
		}
	}
	if src.Unavailable == "" {
		rowed := map[sim.EntityID]bool{}
		for _, row := range src.Rows {
			rowed[row.Entity] = true
		}
		live := &liveEffectReader{doc: doc}
		for _, actor := range actors {
			if actor.Retired {
				continue
			}
			refs, _ := savedObjectRefs(&doc.Objects[actor.ObjectIndex-1], "Effects")
			if retainedDeadEffectOwner(doc, actor.ObjectIndex, refs, rowed[actor.EntityID], live) {
				continue
			}
			for _, index := range refs {
				if !objects[index] && !endedDeadEffect(doc, actor.ObjectIndex, index) {
					return nil, fmt.Errorf("saved actor Effect lost its binding")
				}
			}
		}
	}
	return savedMetaClone(src)
}

func remapSavedActorEffects(state *SnapshotSAVDocument, permutation []archiveIndex) error {
	if state.ActorEffects == nil {
		return nil
	}
	for i := range state.ActorEffects.Rows {
		row := &state.ActorEffects.Rows[i]
		if int(row.ObjectIndex) >= len(permutation) || row.ObjectIndex != 0 && permutation[row.ObjectIndex] == 0 {
			return fmt.Errorf("actor effect binding unexpectedly retired")
		}
		row.ObjectIndex = permutation[row.ObjectIndex]
	}
	return nil
}

func validateSavedActorEffectsWorld(state *SnapshotSAVDocument, world *sim.World) error {
	if state == nil || state.ActorEffects == nil {
		return nil
	}
	active, keys := activeActorEffects(world), state.ActorEffects.keys()
	for i, row := range state.ActorEffects.Rows {
		e, found := active[keys[i]]
		if state.ActorEffects.Unavailable == "" {
			for _, actor := range state.Actors {
				if actor.EntityID != row.Entity {
					continue
				}
				mask, err := savedStructureValue(&state.Document.Objects[actor.ObjectIndex-1], "U144")
				if err != nil || keys[i].Nth == 0 && (mask&(uint32(1)<<row.Spell) != 0) != (row.ObjectIndex != 0) || found != (row.ObjectIndex != 0) {
					return fmt.Errorf("saved actor Effect mask/presence differs from current World")
				}
			}
		}
		if row.ObjectIndex == 0 {
			continue
		} // a later new cast is not this retired object
		value, err := savedEffectRecord(&state.Document.Objects[row.ObjectIndex-1])
		if err != nil {
			return err
		}
		want, err := originalActorEffect(world.SpellGame(), value, row.Entity)
		if err != nil || !found || e.Kind != want.Kind || e.Mode != want.Mode || int32(int16(intmath.Word(e.Magnitude))) != want.Magnitude && int32(int16(e.Magnitude)) != want.Magnitude || e.Remaining != want.Remaining {
			if state.ActorEffects.Unavailable != "" {
				continue
			}
			return fmt.Errorf("saved actor%d Effect%d differs from current World", row.Entity, row.ObjectIndex)
		}
	}
	return nil
}

func projectSavedActorEffects(state *SnapshotSAVDocument, world *sim.World) error {
	if state.ActorEffects == nil {
		// A predecessor may retain historic actor effects with no live timers.
		// Native LOAD never imports them. Name the gap only when an effect
		// exists on either side; effect-free predecessors remain byte-stable.
		present := len(world.ActiveEffects()) != 0
		active := map[sim.EntityID]bool{}
		for _, e := range world.ActiveEffects() {
			active[e.Target] = true
		}
		live := &liveEffectReader{doc: state.Document}
		for _, actor := range state.Actors {
			refs, _ := savedObjectRefs(&state.Document.Objects[actor.ObjectIndex-1], "Effects")
			present = present || len(refs) != 0 && !retainedDeadEffectOwner(state.Document, actor.ObjectIndex, refs, active[actor.EntityID], live)
		}
		if present {
			state.ActorEffects = &SnapshotSAVActorEffects{Version: 1, Unavailable: "legacy native actor effects have no exact current bindings"}
		}
		return nil
	}
	next, err := cloneSavedDocument(state)
	if err != nil {
		return err
	}
	actors := map[sim.EntityID]archiveIndex{}
	for _, a := range next.Actors {
		actors[a.EntityID] = a.ObjectIndex
	}
	active, rowOf := activeActorEffects(world), map[actorEffectKey]int{}
	for i, key := range next.ActorEffects.keys() {
		rowOf[key] = i
	}
	created, seen := false, actorEffectKeys{}
	for _, e := range world.ActiveEffects() {
		key := seen.next(e.Target, e.Spell)
		index, actor := actors[e.Target]
		at, held := rowOf[key]
		if !actor || held && next.ActorEffects.Rows[at].ObjectIndex != 0 {
			continue
		}
		record, err := newEffectAttachment(world.SpellGame(), e)
		if err != nil {
			next.ActorEffects.Unavailable = err.Error()
			continue
		}
		if len(next.Document.Objects) >= sav.MaxArchiveIndex {
			return fmt.Errorf("new actor Effect exceeds archive object limit")
		}
		next.Document.Objects = append(next.Document.Objects, record)
		child := archiveIndex(len(next.Document.Objects))
		owner := &next.Document.Objects[index-1]
		refs, _ := savedObjectRefs(owner, "Effects")
		savedObjectSetRefs(owner, "Effects", append(slices.Clone(refs), child), true)
		if held {
			next.ActorEffects.Rows[at].ObjectIndex = child
		} else {
			next.ActorEffects.Rows = append(next.ActorEffects.Rows, SnapshotSAVActorEffect{Entity: e.Target, Spell: e.Spell, ObjectIndex: child})
		}
		created = true
	}
	var retired []archiveIndex
	keys := next.ActorEffects.keys()
	for i := range next.ActorEffects.Rows {
		row := &next.ActorEffects.Rows[i]
		e, found := active[keys[i]]
		actor := &next.Document.Objects[actors[row.Entity]-1]
		mask, err := savedStructureValue(actor, "U144")
		if err != nil {
			return err
		}
		if !found && keys[i].Nth == 0 {
			mask &^= uint32(1) << row.Spell
			savedObjectSetValue(actor, "U144", mask)
		}
		if row.ObjectIndex == 0 {
			continue
		}
		if !found {
			refs, _ := savedObjectRefs(actor, "Effects")
			refs = slices.DeleteFunc(slices.Clone(refs), func(index archiveIndex) bool { return index == row.ObjectIndex })
			savedObjectSetRefs(actor, "Effects", refs, true)
			retired = append(retired, row.ObjectIndex)
			row.ObjectIndex = 0
			continue
		}
		current, err := newEffectAttachment(world.SpellGame(), e)
		if err != nil {
			state.ActorEffects.Unavailable = err.Error()
			return nil
		}
		for _, name := range []string{"T0C", "E0C", "E3C", "E3D", "E40"} {
			value, _ := savedStructureValue(&current, name)
			savedObjectSetValue(&next.Document.Objects[row.ObjectIndex-1], name, value)
		}
		if retained, _ := savedStructureValue(&next.Document.Objects[row.ObjectIndex-1], "T0E"); retained == 0 {
			value, _ := savedStructureValue(&current, "T0E")
			savedObjectSetValue(&next.Document.Objects[row.ObjectIndex-1], "T0E", value)
		}
		savedObjectSetValue(actor, "U144", mask|uint32(1)<<row.Spell)
	}
	for id, index := range actors {
		if stale := world.StaleBlowMarks(id); stale != 0 && index != 0 && int(index) <= len(next.Document.Objects) {
			actor := &next.Document.Objects[index-1]
			if mask, err := savedStructureValue(actor, "U144"); err == nil && mask&stale != 0 {
				savedObjectSetValue(actor, "U144", mask&^stale)
			}
		}
	}
	if len(retired) > 0 || created {
		doc, permutation, err := sav.RetireDocumentData(*next.Document, retired)
		if err != nil {
			return err
		}
		next.Document = &doc
		if err := remapSavedSackDocument(next, permutation); err != nil {
			return err
		}
	}
	var oldTarget, oldSpell uint32
	const oldCasterMarker = "current world SAV unavailable: actor %d effect %d caster persistence is not established; preserve this state in .ags"
	_, parseErr := fmt.Sscanf(next.ActorEffects.Unavailable, oldCasterMarker, &oldTarget, &oldSpell)
	obsolete := fmt.Sprintf(oldCasterMarker, oldTarget, oldSpell)
	if parseErr == nil && next.ActorEffects.Unavailable == obsolete {
		next.ActorEffects.Unavailable = ""
	}
	if err := validateSavedActorEffectsWorld(next, world); err != nil {
		return err
	}
	*state = *next
	return nil
}
