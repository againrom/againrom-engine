package game

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// HERO-CADENCE-023/112/114 own +54/+58/+6c/+136 and the two
// intervening actor turns. The common deadline producer owns +138.
// No client animation frame is encoded here.
func projectSavedActorActions(state *SnapshotSAVDocument, world *sim.World, loaded *SnapshotSAVDocument) error {
	entities := world.Entities()
	byID := map[sim.EntityID]sim.Entity{}
	for _, e := range entities {
		byID[e.ID] = e
	}
	// A body joined to an original dead record has its words written by the
	// dead record.
	recorded := map[sim.EntityID]bool{}
	for _, d := range world.OriginalDeadActors() {
		recorded[d.ID] = true
	}
	boundaryIdleMotion, castMotion := map[sim.EntityID]bool{}, map[sim.EntityID]bool{}
	motions, _, _, _ := world.SavedActorMotions()
	for _, motion := range motions {
		if motion.Current && motion.ActorAction == 0 {
			boundaryIdleMotion[motion.Entity] = true
		}
		if motion.Current && (motion.ActorAction == 0xd || motion.ActorAction == 0xe) {
			castMotion[motion.Entity] = true
		}
	}
	boundaryIdleOrder := map[sim.EntityID]bool{}
	_, orders, _ := world.SavedGroups()
	for _, order := range orders {
		if order.Raw[9] == 0 {
			boundaryIdleOrder[order.Entity] = true
		}
	}
	// The World drops an attack target that names a body below the targetable
	// floor. Until the World advances past the restore, it holds the order
	// words the LOAD read, so a save before the first tick does not turn a
	// restored order into a half-cleared one.
	for _, b := range state.Actors {
		if b.Retired {
			continue
		}
		e, ok := byID[b.EntityID]
		if !ok {
			return fmt.Errorf("SAV action actor %d is absent", b.EntityID)
		}
		r := &state.Document.Objects[b.ObjectIndex-1]
		credit := uint32(0)
		var err error
		if e.HasKillCredit {
			credit, err = savedCurrentOrderActorKey(state, world, entities, e.KillCreditSource)
			if err != nil {
				return worldSaveUnsupportedf("actor %d credit: %v", e.ID, err)
			}
		} else if e.Alive() || e.Dying() || e.HealthOnly() {
			credit = loadedBodyReference(state, loaded, r, "U40")
		}
		// SAV-908 repairs this raw actor word on world LOAD; Effect+44 has
		// a different, omitted serializer and is deliberately not inferred.
		savedObjectSetValue(r, "U40", credit)
		savedObjectSetValue(r, "U48", uint32(uint8(e.KillCreditSpell)))
		if !e.Alive() && !e.Dying() && !e.HealthOnly() {
			if !recorded[e.ID] {
				writeBodyReferences(state.Document, r, e.BodyReferences)
			}
			if frozen := e.HeldOrder; frozen.Kind == sim.HeldOrderFrozen {
				mustSetRaw(r, "U58", binary.LittleEndian.AppendUint32(nil, frozen.Phase))
				savedObjectSetValue(r, "U136", frozen.Complete)
			}
			continue
		}
		bodyOrder := e.HeldOrder
		keepLoadedOrder := bodyOrder.Kind == sim.HeldOrderBody
		if keepLoadedOrder {
			body, present := byID[bodyOrder.Target]
			keepLoadedOrder = present && !body.OrdinaryTargetable() && (!e.HasAttackTarget || e.AttackPhase == sim.AttackReady) && !e.HasPendingAttackTarget && !e.Retreat.Known && e.PendingOrder.Kind == sim.PendingNone
		}
		if keepLoadedOrder {
			bodyKey, err := currentActionTargetKey(state, world, bodyOrder.Target, sim.AttackTargetUnit)
			if err != nil {
				return worldSaveUnsupportedf("actor %d restored order: %v", e.ID, err)
			}
			mustSetRaw(r, "U58", binary.LittleEndian.AppendUint32(nil, bodyOrder.Phase))
			savedObjectSetValue(r, "U5C", bodyKey)
			savedObjectSetValue(r, "U6C", bodyOrder.Countdown)
			savedObjectSetValue(r, "U136", bodyOrder.Complete)
		}
		key, phase, complete := uint32(0), uint32(0), uint32(0)
		// Between two strikes the order stands at progress 0 and its victim is
		// the queued one alone (UNIT-625).
		between := world.BetweenStrikes(e)
		if id, kind, ok := world.ActiveVictim(e); ok {
			key, err = currentActionTargetKey(state, world, id, kind)
			if err != nil && (between || !e.HasAttackTarget) {
				// The last one struck may have no record any more: no victim.
				key, err = 0, nil
			}
			if err != nil {
				return worldSaveUnsupportedf("actor %d attack: %v", e.ID, err)
			}
		}
		if !keepLoadedOrder && (e.HasAttackTarget || e.Retreat.Known) {
			switch e.AttackPhase {
			case sim.AttackReady:
			case sim.AttackCharging, sim.AttackCasting:
				phase = 5
			case sim.AttackRelaxing:
				phase = 7
			case sim.AttackBoundaryOne:
				complete = 1
			case sim.AttackBoundaryTwo:
			default:
				return worldSaveUnsupportedf("actor %d attack phase is unavailable", e.ID)
			}
			// HERO-DYINGTICK-145: the per-tick dying branch force-clears U50/U54
			// every dying tick and never reaches the order machine, so a dying
			// actor's own U54 is always its idle value here, not the attacking
			// one the alive arm below writes; the motion producer already holds
			// that field for a dying actor, and this write must not override it.
			if (e.Alive() || e.HealthOnly()) && e.Transit == 0 && !e.Turning() && !world.ActorMotionActive(e.ID) {
				action, progress := strikeWords(e, between, boundaryIdleMotion[e.ID] && boundaryIdleOrder[e.ID])
				// Between strikes only the last strike's own words are over:
				// a step or a parked actor keeps its action and progress.
				held, err := savedMotionRaw(r, "U54", 4)
				if err != nil {
					return err
				}
				if !between || binary.LittleEndian.Uint32(held) == 3 {
					mustSetRaw(r, "U54", binary.LittleEndian.AppendUint32(nil, action))
				}
				for i := range r.Raw {
					if r.Raw[i].Name == "U158" && (!between || r.Raw[i].Bytes[9] == 1) {
						r.Raw[i].Bytes[9] = progress
					}
				}
			}
		}
		// LOAD reads action 0xd/0xe at phase 7 as cast wait (DIV-3357). While
		// the imported cast action is the actor's current motion, that wait is
		// written back as the recovery it was read from: phase 7 and the
		// remaining wait as countdown.
		recovery := castMotion[e.ID] && (e.Alive() || e.HealthOnly()) && e.CastWait != 0 && !keepLoadedOrder &&
			!e.HasAttackTarget && !e.Retreat.Known && e.PendingOrder.Kind == sim.PendingNone
		if recovery {
			phase = 7
		}
		if e.Retreat.Known && e.Retreat.Complete {
			complete = 1
		}
		if !keepLoadedOrder {
			mustSetRaw(r, "U58", binary.LittleEndian.AppendUint32(nil, phase))
		}
		if e.Retreat.Known && (e.Alive() || e.HealthOnly()) {
			order, err := savedMotionRaw(r, "U158", 148)
			if err != nil {
				return err
			}
			retained := sim.SavedActorOrder{}
			copy(retained.Raw[:], order)
			current := sim.ProjectActorRetreatOrder(e, retained)
			mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, current.State))
			copy(order[2:4], current.Raw[2:4])
			copy(order[8:10], current.Raw[8:10])
			action := uint32(0)
			switch e.Retreat.Progress {
			case 0:
				if e.HasAttackTarget && e.AttackPhase != sim.AttackReady {
					action = 3
				}
			case 1:
				action = 3
			case 3:
				action = 1
			case 4:
				action = 0x1a
			}
			if e.Retreat.Progress != 2 {
				mustSetRaw(r, "U54", binary.LittleEndian.AppendUint32(nil, action))
			}
		}
		if !keepLoadedOrder {
			// An idle actor's residue holds its loaded order words until the
			// World runs an order; its target word may name a body the World
			// does not hold as an entity.
			if key == 0 && !e.HasAttackTarget && !e.Retreat.Known && e.HeldOrder.Kind == sim.HeldOrderResidue {
				key = loadedBodyReference(state, loaded, r, "U5C")
			}
			savedObjectSetValue(r, "U5C", key)
		}
		if e.HasPendingAttackTarget {
			pending, err := currentActionTargetKey(state, world, e.PendingAttackTarget, e.PendingAttackTargetKind)
			if err != nil {
				return worldSaveUnsupportedf("actor %d pending attack: %v", e.ID, err)
			}
			order, err := savedMotionRaw(r, "U158", 148)
			if err != nil {
				return err
			}
			binary.LittleEndian.PutUint32(order[0x0c:], pending)
		}
		// The wire timer is a byte. A wider native retained interval is
		// explicitly carried by Actions; never modulo-truncate its next tick.
		if !keepLoadedOrder {
			countdown := worldOrderCountdown(e)
			if recovery {
				countdown = uint32(uint8(e.CastWait))
			}
			if residue := e.HeldOrder; residue.Kind == sim.HeldOrderResidue {
				if complete == 0 {
					complete = residue.Complete
				}
				if countdown == 0 {
					countdown = residue.Countdown
				}
			}
			savedObjectSetValue(r, "U6C", countdown)
			savedObjectSetValue(r, "U136", complete)
		}
		if p := e.PendingOrder; p.Kind != sim.PendingNone {
			order, err := savedMotionRaw(r, "U158", 148)
			if err != nil {
				return err
			}
			writePendingWords(order, world, e)
			switch p.Kind {
			case sim.PendingPickup:
				mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, 2))
				if p.RowAdmitted {
					action := uint32(2)
					if order[9] == 3 {
						action = 1
					}
					mustSetRaw(r, "U54", binary.LittleEndian.AppendUint32(nil, action))
				}
			case sim.PendingPickupComplete:
				mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, 0xc))
				if p.RowAdmitted {
					mustSetRaw(r, "U54", binary.LittleEndian.AppendUint32(nil, 0))
				}
			case sim.PendingActorCast, sim.PendingCellCast:
				code := uint32(0xd)
				if p.Kind == sim.PendingCellCast {
					code = 0xe
				}
				mustSetRaw(r, "U50", binary.LittleEndian.AppendUint32(nil, code))
				target, err := currentActionTargetKey(state, world, p.Target, sim.AttackTargetUnit)
				if err != nil {
					return err
				}
				if p.Kind == sim.PendingCellCast {
					target = 0
				}
				refs, _ := savedObjectRefs(r, "Spells")
				spellKey, reach := uint32(0), byte(0)
				if p.Spell >= 1 && int(p.Spell) <= len(refs) && refs[p.Spell-1] != 0 {
					sr := &state.Document.Objects[refs[p.Spell-1]-1]
					spellKey, err = savedStructureValue(sr, "This")
					if err != nil {
						return err
					}
					value, err := savedStructureValue(sr, "S09")
					if err != nil {
						return err
					}
					reach = byte(value)
				}
				var raw [144]byte
				copy(raw[:], order)
				raw = sim.ProjectCastOrderOperands(raw, target, spellKey, p.X, p.Y, reach, p.Kind == sim.PendingCellCast)
				copy(order, raw[:])
				if p.RowAdmitted {
					if spellKey != 0 {
						savedObjectSetValue(r, "U44", spellKey)
					}
					x, y := p.X, p.Y
					if p.Kind == sim.PendingActorCast {
						x, y = byID[p.Target].X, byID[p.Target].Y
					}
					mustSetRaw(r, "U54", binary.LittleEndian.AppendUint32(nil, code))
					savedObjectSetValue(r, "U5C", target)
					savedObjectSetValue(r, "U60", uint32(uint8(x)))
					savedObjectSetValue(r, "U61", uint32(uint8(y)))
					savedObjectSetValue(r, "U64", spellKey)
				}
			}
		}
		if e.Alive() {
			keepLoadedActionLinks(state, loaded, world, entities, e, r,
				keepLoadedOrder || e.HasAttackTarget && !between || e.Retreat.Known || e.PendingOrder.Kind != sim.PendingNone)
		}
	}
	return nil
}

// The document's existing actor bindings provide the map. An unresolved raw
// attribution key becomes null (SAV-908); no archive ordinal, ALM ID or
// Token.Reference substitutes for it. The action decoder admits physical
// phases only. Other original actions retain their existing admission policy.
func importSavedActorActions(ms *Mission, state *SnapshotSAVDocument) error {
	if state == nil || state.Document == nil {
		return nil
	}
	keys := savedActorKeysOf(state)
	if keys.err != nil {
		return keys.err
	}
	if keys.repeated {
		return fmt.Errorf("SAV action actor key is ambiguous")
	}
	byIDForTargeting := map[sim.EntityID]sim.Entity{}
	for _, e := range ms.World.Entities() {
		byIDForTargeting[e.ID] = e
	}
	var batch []sim.OriginalActorAction
	held := map[sim.EntityID]sim.HeldOrder{}
	bodyKeys := keys.BodyNames(ms.World.OriginalDeadActors())
	// A dead actor's order words stay as loaded: no order machine runs on it.
	// A late corpse has no action record; its frozen words are read here.
	freeze := func(id sim.EntityID, phase, complete uint32) {
		if e, ok := byIDForTargeting[id]; ok && !e.Alive() && !e.Dying() && !e.HealthOnly() && (phase != 0 || complete != 0) {
			held[id] = sim.HeldOrder{Kind: sim.HeldOrderFrozen, Phase: phase, Complete: complete}
		}
	}
	for i := range state.Document.Objects {
		r := &state.Document.Objects[i]
		key, err := savedStructureValue(r, "Identity")
		body, ok := bodyKeys[key]
		if err != nil || !ok || r.Class != "Human" && r.Class != "Unit" {
			continue
		}
		phase, err := savedMotionRaw(r, "U58", 4)
		if err != nil {
			return err
		}
		complete, _ := savedStructureValue(r, "U136")
		freeze(body, binary.LittleEndian.Uint32(phase), complete)
	}
	// A book cast in its wind-up names its Spell object by key (U64); the
	// Spell's S08 is the spell id.
	spellIDs := map[uint32]uint32{}
	for i := range state.Document.Objects {
		r := &state.Document.Objects[i]
		if r.Class != "Spell" {
			continue
		}
		key, err := savedStructureValue(r, "This")
		id, idErr := savedStructureValue(r, "S08")
		if err == nil && idErr == nil && key != 0 {
			spellIDs[key] = id
		}
	}
	var bookCasts []sim.OriginalBookCast
	took := map[sim.EntityID]bool{}
	for _, b := range state.Actors {
		r := &state.Document.Objects[b.ObjectIndex-1]
		value := func(name string) uint32 { v, _ := savedStructureValue(r, name); return v }
		a := sim.OriginalActorAction{Entity: b.EntityID, CreditSpell: int8(value("U48"))}
		a.Credit, a.HasCredit = keys.Resolve(value("U40"))
		// LOAD maps the credit through every registered object, a body's
		// included (SAV-908); a body the World holds as an entity keeps it.
		if body, ok := bodyKeys[value("U40")]; ok && !a.HasCredit {
			_, entity := byIDForTargeting[body]
			a.Credit, a.HasCredit = body, entity
		}
		// HERO-DYINGTICK-145/AI-332: a dying (Stage != 0) record's order block
		// is not special-cased by LOAD. Order::Serialize copies its own fixed
		// block through one raw archive read/write pair regardless of stage,
		// so a dying actor's attack target/phase/countdown restore exactly the
		// same way an alive one's do; the per-tick dying branch that never
		// reaches the order machine is why they hold the frozen value in the
		// first place, not a reason for this reader to skip them.
		actionRaw, err := savedMotionRaw(r, "U54", 4)
		if err != nil {
			return err
		}
		phaseRaw, err := savedMotionRaw(r, "U58", 4)
		if err != nil {
			return err
		}
		order, err := savedMotionRaw(r, "U158", 148)
		if err != nil {
			return err
		}
		stateRaw, err := savedMotionRaw(r, "U50", 4)
		if err != nil {
			return err
		}
		switch v := binary.LittleEndian.Uint32(stateRaw); v {
		case 3, 8, 0xa, 0xb, 0xc, 0x11, 0x17:
			// savedActorStateSupported's own raw order-state set (1, 3, 8, 0xa,
			// 0xb, 0xc; savedgroupsai.go) is a DIFFERENT enum from sim's own
			// Entity.ActorState (world.go): the two agree at engage(3),
			// defend(8), patrol(0xa), guard(0xb) and acquire(0xc), but
			// ActorState has no code 1 at all (pickup-completion is 2, never
			// reached by this raw continuation field) — actorStateDefined
			// rejects it and the native encoder refuses on that account
			// (ActorRegistry1111/game0001.sav, CurrentWorldProjectileRefusal1170,
			// entity 8/56 witnessed with raw U50=1). Forwarding raw 1 here was
			// carrying the wrong enum's membership across; omit it so that raw
			// state leaves ActorState at its no-override zero value instead.
			a.ActorState, a.PostX, a.PostY = uint8(v), int32(order[0]), int32(order[1])
		}
		action, phase := binary.LittleEndian.Uint32(actionRaw), binary.LittleEndian.Uint32(phaseRaw)
		freeze(b.EntityID, phase, value("U136"))
		// A book cast in recovery keeps its countdown; the caster starts no
		// cast before it ends (MAGIC-CADENCE-126, DIV-3357).
		if (action == 0xd || action == 0xe) && phase == 7 && value("U6C") <= 255 {
			a.CastWait = sim.RecoverySteps(uint8(value("U6C")))
		}
		// State 13 or 14 in sub-phase 5 with no item in U68 is a book cast
		// counting down to its release at a unit or a cell (SAV-1807).
		borrow, _ := savedObjectRefs(r, "U68")
		if id, known := spellIDs[value("U64")]; (action == 0xd || action == 0xe) && phase == 5 && known && id <= 0xffff &&
			value("U6C") <= 255 && !slices.ContainsFunc(borrow, func(ref uint16) bool { return ref != 0 }) {
			c := sim.OriginalBookCast{Entity: b.EntityID, Spell: uint16(id), AtCell: action == 0xe,
				Retained: (order[8] == 8 || order[8] == 9) && binary.LittleEndian.Uint32(order[0x60:]) != 0, Countdown: uint8(value("U6C"))}
			aimed := c.AtCell
			if c.AtCell {
				c.X, c.Y = int32(value("U60")), int32(value("U61"))
			} else {
				c.Target, aimed = keys.Resolve(value("U5C"))
			}
			if aimed {
				bookCasts = append(bookCasts, c)
			}
		}
		// A cast not yet begun starts from the order's own operands
		// (SAV-1807), and so does one whose way was refused, by its command
		// state. A scroll's order names no Spell.
		command := binary.LittleEndian.Uint32(stateRaw)
		refused := savedCastRefused(command, action, order) && !slices.ContainsFunc(borrow, func(ref uint16) bool { return ref != 0 })
		if id, known := spellIDs[binary.LittleEndian.Uint32(order[0x30:])]; (savedCastWaits(order) || refused) && known && id <= 0xffff {
			c := sim.OriginalBookCast{Entity: b.EntityID, Spell: uint16(id), AtCell: order[8] == 9, Ordered: true, Refused: refused}
			if refused {
				c.AtCell = command == 0xe
			}
			aimed := c.AtCell
			if c.AtCell {
				c.X, c.Y = int32(order[0x3c]), int32(order[0x3d])
			} else {
				c.Target, aimed = keys.Resolve(binary.LittleEndian.Uint32(order[0x28:]))
			}
			if aimed {
				bookCasts = append(bookCasts, c)
			}
		}
		// A move order (state 1, order+8 1) carries the key of the last victim in
		// its order+0c, and the saved step goes on as saved: no attack is
		// restored from it (AI-1252, SAV-1638).
		movesOnly := binary.LittleEndian.Uint32(stateRaw) == 1 && order[8] == 1
		victims := savedVictimsOf(ms.World, keys, bodyKeys, byIDForTargeting, b.EntityID, r, order, binary.LittleEndian.Uint32(stateRaw))
		a.Struck, a.HasStruck, a.Stands = victims.struck, victims.hasStruck, victims.stands
		if victims.strikes && (action == 0xd || action == 0xe) {
			action = 3 // the executor's next pass stores it from progress 1 (AI-354)
		}
		if !movesOnly && !victims.between && (action == 0 || action == 1 || action == 2 || action == 3) {
			a.Target, a.HasTarget = keys.Resolve(value("U5C"))
			if s, ok := savedVictimStructure(ms.World, value("U5C")); ok && !a.HasTarget {
				a.Target, a.TargetKind, a.HasTarget = s, sim.AttackTargetStructure, true
			}
			if body, ok := bodyKeys[value("U5C")]; ok && !a.HasTarget {
				// The word maps to a dead actor of the file as to a living one
				// (SAV-1262): the strike goes on. A body the World holds no
				// entity for keeps the order's words alone.
				if _, a.HasTarget = byIDForTargeting[body]; a.HasTarget {
					a.Target = body
				} else if phase == 5 || phase == 7 {
					holdBodyOrder(held, byIDForTargeting, b.EntityID, body, phase, value("U6C"), value("U136"))
				}
			}
			if a.HasTarget && a.TargetKind == sim.AttackTargetUnit && a.Target == b.EntityID {
				// A boundary-phase idle actor (AreaDamage1164/1111/1170 corpus
				// fixtures, witnessed at full HP with U54=U58=U6C=0) carries its
				// own Identity key back in U5C: this raw record's null-target
				// convention is self-reference, not the omitted 0 that "SAV
				// action actor key is ambiguous" above already reserves.
				// sim.ImportOriginalActorActions treats target==self as
				// definitionally invalid (never a real attack), so this parses
				// as no restored target rather than a hard load failure.
				a.HasTarget = false
			}
			if a.HasTarget {
				if source, ok := byIDForTargeting[b.EntityID]; !ok || (!source.Alive() && !source.Dying()) {
					// HERO-DYINGTICK-145's frozen-order window is bounded by
					// Dying() itself: projectSavedActorActions stops updating
					// U54/U58/U5C/U6C/U158 the same tick a source leaves it
					// (its own !Alive()&&!Dying() gate), so a record for a
					// source that has decayed past that point carries only a
					// stale leftover from an earlier stage, not a continuing
					// order. sim.ImportOriginalActorActions refuses such a
					// source outright rather than silently drop it, so this
					// reader normalises it first, the same way a self-
					// reference already is above.
					a.HasTarget = false
				}
			}
			if a.HasTarget && a.TargetKind == sim.AttackTargetUnit {
				// A victim past -10 keeps its attacker until his AI slot.
				_, a.HasTarget = byIDForTargeting[a.Target]
			}
			if a.HasTarget {
				countdown := value("U6C")
				if phase == 7 && countdown <= 255 {
					countdown = uint32(sim.RecoverySteps(uint8(countdown)))
				}
				a.Phase, a.Countdown, a.HasTarget = originalAttackCycle(phase, value("U136"), action, order[9], countdown)
				if a.Phase == sim.AttackCharging && savedWeaponCastBorrow(state.Document, r) {
					a.Phase = sim.AttackCasting
				}
			}
		}
		// R2-ENGINE-4089: a strike recovery with no victim goes on too, and the
		// unit takes its next order after it.
		if action == 3 && phase == 7 && !a.HasTarget && value("U6C") <= 255 {
			a.CastWait = sim.RecoverySteps(uint8(value("U6C")))
		}
		took[b.EntityID] = a.HasTarget
		switch {
		case !victims.hasQueued || a.HasTarget && victims.queued == a.Target && victims.queuedKind == a.TargetKind:
		case a.HasTarget && a.Phase != sim.AttackReady && order[9] == 1:
			a.PendingAttackTarget, a.PendingAttackTargetKind, a.HasPendingAttackTarget = victims.queued, victims.queuedKind, true
		case !movesOnly:
			// At order progress 0 the order's victim is the queued one, and so
			// it is behind a cast; a strike on it starts from its first phase.
			a.Target, a.TargetKind, a.HasTarget, a.Phase, a.Countdown = victims.queued, victims.queuedKind, true, sim.AttackReady, 0
			a.Stored = command == 3 && order[8] == 0
		}
		if command == 2 && action != 0xd && action != 0xe && a.CastWait == 0 && !a.HasPendingAttackTarget {
			a.Pickup, a.PickupX, a.PickupY = true, int32(order[0x0a]), int32(order[0x0b])
		}
		batch = append(batch, a)
	}
	if err := ms.World.ImportOriginalActorActions(batch); err != nil {
		return err
	}
	for i := range state.Actors {
		state.Actors[i].tookTarget = took[state.Actors[i].EntityID]
	}
	ms.World.ImportOriginalBookCasts(bookCasts)
	if err := holdOrderResidues(state, ms.World, held); err != nil {
		return err
	}
	rows := make([]sim.HeldOrderRecord, 0, len(held))
	for _, e := range ms.World.Entities() {
		if o, ok := held[e.ID]; ok {
			rows = append(rows, sim.HeldOrderRecord{ID: e.ID, Order: o})
		}
	}
	if err := ms.World.RestoreHeldOrders(rows); err != nil {
		return err
	}
	// A body keeps its order words as loaded; its dead record takes them
	// when it is retired. A body joined to an original dead record already
	// carries them there.
	recorded := map[sim.EntityID]bool{}
	for _, d := range ms.World.OriginalDeadActors() {
		recorded[d.ID] = true
	}
	var bodies []sim.BodyReferenceRecord
	for _, b := range state.Actors {
		if e, ok := byIDForTargeting[b.EntityID]; ok && !e.Alive() && !e.Dying() && !e.HealthOnly() && !recorded[b.EntityID] {
			bodies = append(bodies, sim.BodyReferenceRecord{ID: b.EntityID, References: bodyRecordReferences(state.Document, &state.Document.Objects[b.ObjectIndex-1])})
		}
	}
	return ms.World.RestoreBodyReferences(bodies)
}

// savedVictims is what LOAD reads of a living actor's two victim words, the
// active actor+0x5c and the queued ord+0x0c (UNIT-625, R2-ENGINE-5580). A word that
// names no targetable actor gives no victim; the record's order bytes keep a
// queued number.
type savedVictims struct {
	// queued is the victim of a pending order 5, 6 or 2, or of the state 3
	// that writes order 5 for it.
	queued     sim.EntityID
	queuedKind sim.AttackTargetKind
	hasQueued  bool
	// struck is the active word's actor.
	struck    sim.EntityID
	hasStruck bool
	// strikes reports a running strike, order progress 1.
	strikes bool
	// between reports that no strike runs, so the active word starts none.
	between bool
	// stands reports pending order 6.
	stands bool
}

func savedVictimsOf(w *sim.World, keys *savedActorKeys, bodies savedActorNames, byID map[sim.EntityID]sim.Entity, id sim.EntityID, r *sav.DocumentRecordData, order []byte, state uint32) savedVictims {
	var v savedVictims
	stage, err := savedStructureValue(r, "Stage")
	source := byID[id]
	if err != nil || stage > uint32(sim.DecayFallen) || !source.Alive() {
		return v
	}
	active, _ := savedStructureValue(r, "U5C")
	if v.struck, v.hasStruck = keys.Resolve(active); !v.hasStruck {
		// The word also maps to a dead actor of the file (SAV-1262).
		v.struck, v.hasStruck = bodies[active]
	}
	_, held := byID[v.struck]
	v.hasStruck = v.hasStruck && held
	v.strikes, v.stands = order[9] == 1, order[8] == 6
	// A retreat's strike runs on past its order's progress (AI-365).
	v.between = !v.strikes && state != 0x16
	attacks := order[8] == 5 || order[8] == 6 || order[8] == 2 || order[8] == 0 && state == 3
	if !attacks {
		return v
	}
	key := binary.LittleEndian.Uint32(order[0x0c:])
	if s, ok := savedVictimStructure(w, key); ok && !keys.Holds(key) {
		v.queued, v.queuedKind, v.hasQueued = s, sim.AttackTargetStructure, true
		return v
	}
	v.queued, v.hasQueued = keys.Resolve(key)
	_, held = byID[v.queued]
	v.hasQueued = v.hasQueued && held && v.queued != id
	return v
}

// savedVictimStructure is the structure a victim word names: LOAD maps the word
// to the Building as it maps it to a unit (UNIT-649).
func savedVictimStructure(w *sim.World, key uint32) (sim.EntityID, bool) {
	rows, _, _ := w.SavedStructures()
	for _, s := range rows {
		if key != 0 && s.SourceKey == key {
			return sim.EntityID(s.ID), true
		}
	}
	return 0, false
}

// originalAttackCycle maps a targeted order's sub-phase U58, completion byte
// U136, action word U54, progress ord+9 and countdown U6C to the World's
// attack phase and count; ok is false for a sub-phase the World has no arm
// for. Phase 0 never reads U6C, so a byte left there is stale and a boundary
// owes nothing (HERO-CROSSHOLD-146, HERO-CADENCE-112).
func originalAttackCycle(phase, complete, action uint32, progress byte, countdown uint32) (sim.AttackPhase, int32, bool) {
	switch phase {
	case 5:
		return sim.AttackCharging, int32(countdown), true
	case 7:
		return sim.AttackRelaxing, int32(countdown), true
	case 0:
		if complete != 0 {
			return sim.AttackBoundaryOne, 0, true
		}
		if action == 0 && progress == 0 {
			return sim.AttackBoundaryTwo, 0, true
		}
		return sim.AttackReady, int32(countdown), true
	}
	return sim.AttackReady, int32(countdown), false
}

// savedCastWaits reports an order of kind 8 or 9 at progress 0 or 3: a cast not
// yet begun (SAV-1807).
func savedCastWaits(order []byte) bool {
	return (order[8] == 8 || order[8] == 9) && (order[9] == 0 || order[9] == 3)
}

// savedCastRefused reports a cast order between a refused way and the pass
// that asks for it again: command state 13 or 14 with no cast pending and none
// running (AI-1296).
func savedCastRefused(command, action uint32, order []byte) bool {
	return (command == 0xd || command == 0xe) && action != 0xd && action != 0xe &&
		(order[8] == 0 || order[8] == 6) && order[9] <= 1
}

// holdOrderResidues keeps the completion and countdown bytes of a living
// actor in sub-phase 0 where they differ from the words the World writes for
// it: no order cycle reads them before a charge start overwrites them
// (HERO-CROSSHOLD-146, HERO-CADENCE-112). A book cast that runs writes both
// words itself; one that waits has written neither.
func holdOrderResidues(state *SnapshotSAVDocument, w *sim.World, held map[sim.EntityID]sim.HeldOrder) error {
	var books map[uint16]uint32
	if !w.ResidueOverBookCasts() {
		books, _ = currentCastObjects(state.Document)
	}
	byID := map[sim.EntityID]sim.Entity{}
	for _, e := range w.Entities() {
		byID[e.ID] = e
	}
	for _, b := range state.Actors {
		e, ok := byID[b.EntityID]
		if _, taken := held[b.EntityID]; b.Retired || !ok || taken || !e.Alive() {
			continue
		}
		r := &state.Document.Objects[b.ObjectIndex-1]
		if books[b.ObjectIndex] != 0 {
			order, err := savedMotionRaw(r, "U158", 148)
			if err != nil {
				return err
			}
			if !savedCastWaits(order) {
				continue
			}
		}
		phase, err := savedMotionRaw(r, "U58", 4)
		if err != nil {
			return err
		}
		complete, err := savedStructureValue(r, "U136")
		if err != nil {
			return err
		}
		countdown, err := savedStructureValue(r, "U6C")
		if err != nil {
			return err
		}
		if binary.LittleEndian.Uint32(phase) != 0 {
			continue
		}
		residue := sim.HeldOrder{Kind: sim.HeldOrderResidue}
		if worldOrderComplete(e) == 0 {
			residue.Complete = complete
		}
		// A raised dying body's word is its dying countdown (UNIT-699).
		if e.AttackCountdown <= 0 && e.Decay != sim.DecayFallen {
			residue.Countdown = countdown
		}
		if residue.Complete != 0 || residue.Countdown != 0 {
			held[b.EntityID] = residue
		}
	}
	return nil
}

// worldOrderComplete and worldOrderCountdown are the completion and countdown
// bytes the World's own attack and retreat state give an actor.
func worldOrderComplete(e sim.Entity) uint32 {
	if (e.HasAttackTarget || e.Retreat.Known) && e.AttackPhase == sim.AttackBoundaryOne || e.Retreat.Known && e.Retreat.Complete {
		return 1
	}
	return 0
}

// A count of RecoverySteps(0) writes the byte 0 it lasts as (R2-ENGINE-3040).
func worldOrderCountdown(e sim.Entity) uint32 {
	if e.AttackCountdown == int32(sim.RecoverySteps(0)) {
		return 0
	}
	return uint32(min(max(e.AttackCountdown, 0), 255))
}

// strikeWords are the action and the order's progress +9 of an actor with an
// attack target that stands: 3 and 1 while a strike runs, 0 and 0 between two.
func strikeWords(e sim.Entity, between, idle bool) (action uint32, progress byte) {
	if between || e.AttackPhase == sim.AttackBoundaryTwo || e.AttackPhase == sim.AttackBoundaryOne && idle {
		return 0, 0
	}
	return 3, 1
}

// writePendingWords writes the pending order's kind +8, progress +9 and own
// words. A cast's operands are its writer's.
func writePendingWords(order []byte, w *sim.World, e sim.Entity) {
	p := e.PendingOrder
	order[8] = 0
	switch p.Kind {
	case sim.PendingPickup:
		binary.LittleEndian.PutUint16(order[0xa:], uint16(uint8(p.X))|uint16(uint8(p.Y))<<8)
		if p.RowAdmitted {
			order[8], order[9] = 7, 0
			if e.Transit != 0 || w.ActorMotionActive(e.ID) {
				order[9] = 3
			}
		}
	case sim.PendingPickupComplete:
		binary.LittleEndian.PutUint32(order[0x50:], 1)
		if p.RowAdmitted {
			order[9] = 0
		}
	case sim.PendingActorCast, sim.PendingCellCast:
		if p.RowAdmitted {
			order[8], order[9] = sim.CastOrderKind(p.Kind == sim.PendingCellCast), 2
		}
	}
}

// holdBodyOrder keeps a live actor's order on a body the World does not
// target until the World advances.
func holdBodyOrder(held map[sim.EntityID]sim.HeldOrder, byID map[sim.EntityID]sim.Entity, id, body sim.EntityID, phase, countdown, complete uint32) {
	if e, ok := byID[id]; ok && (e.Alive() || e.Dying() || e.HealthOnly()) {
		held[id] = sim.HeldOrder{Kind: sim.HeldOrderBody, Target: body, Phase: phase, Countdown: countdown, Complete: complete}
	}
}
