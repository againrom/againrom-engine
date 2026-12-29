package game

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/base"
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
			if !recorded[e.ID] || e.HeldOrder.Kind == sim.HeldOrderFrozen {
				writeFrozenOrder(r, e.HeldOrder)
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
		key, phase, complete := uint32(0), uint32(0), worldOrderComplete(world, e)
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
		// LOAD reads action 0xd/0xe at phase 7 as cast wait. While
		// the imported cast action is the actor's current motion, that wait is
		// written back as the recovery it was read from: phase 7 and the
		// remaining wait as countdown. A caster who stands after his Teleport
		// recovers in action 0 (SAV-1254).
		recovery := (world.NativeMovers() || castMotion[e.ID] || boundaryIdleMotion[e.ID]) && (e.Alive() || e.HealthOnly()) && e.CastWait != 0 && !keepLoadedOrder &&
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
			copy(order[8:12], current.Raw[8:12])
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

// savedActionBlock selects the Unit block holding the order, progress,
// victims and spell slots. A physical wind-up byte of zero in the second
// game lasts 256 steps (R2-ENGINE-2918, R2-ENGINE-5580, R2-ENGINE-5934).
func savedActionBlock(doc *sav.DocumentData, r *sav.DocumentRecordData) ([]byte, error) {
	name, width := recordRulesFor(base.Game(doc.Game).Edition(), missionRecord).profile.CreatureSpellBlock()
	return savedMotionRaw(r, name, width)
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
	return importBoundActorActions(ms, state, keys)
}

// importBoundActorActions reads active and queued victims independently.
// Only the complete document requires every actor to have a unique key.
func importBoundActorActions(ms *Mission, state *SnapshotSAVDocument, keys *savedActorKeys) error {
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
	spells := savedCastSourcesOf(state.Document)
	buildings := savedVictimStructures(ms.World)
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
		// LOAD retains the strike while dying. Only the Group still updates the pending order (HERO-DYINGTICK-145, AI-332).
		actionRaw, err := savedMotionRaw(r, "U54", 4)
		if err != nil {
			return err
		}
		phaseRaw, err := savedMotionRaw(r, "U58", 4)
		if err != nil {
			return err
		}
		order, err := savedActionBlock(state.Document, r)
		if err != nil {
			return err
		}
		stateRaw, err := savedMotionRaw(r, "U50", 4)
		if err != nil {
			return err
		}
		switch v := binary.LittleEndian.Uint32(stateRaw); v {
		case 3, 8, 0xa, 0xb, 0xc, 0x11, 0x17:
			if v == secondStoodState && ms.World.NativeMovers() && slices.Contains(ms.Start.IDs, b.EntityID) {
				break
			}
			a.ActorState, a.PostX, a.PostY = uint8(v), int32(order[0]), int32(order[1])
		}
		action, phase := binary.LittleEndian.Uint32(actionRaw), binary.LittleEndian.Uint32(phaseRaw)
		freeze(b.EntityID, phase, value("U136"))
		command := binary.LittleEndian.Uint32(stateRaw)
		casts, wait := savedCastsOf(r, b.EntityID, command, action, phase, order, keys, spells)
		bookCasts, a.CastWait = append(bookCasts, casts...), wait
		// A move order (state 1, order+8 1) carries the key of the last victim in
		// its order+0c, and the saved step goes on as saved: no attack is
		// restored from it (AI-1252, SAV-1638).
		movesOnly := binary.LittleEndian.Uint32(stateRaw) == 1 && order[8] == 1
		victims := savedVictimsOf(buildings, keys, bodyKeys, byIDForTargeting, b.EntityID, r, order, binary.LittleEndian.Uint32(stateRaw))
		a.Struck, a.StruckKind = victims.struck, victims.struckKind
		a.HasStruck, a.Stands = victims.hasStruck, victims.stands
		if victims.strikes && (action == 0xd || action == 0xe) {
			action = 3 // the executor's next pass stores it from progress 1 (AI-354)
		}
		if !(phase == 5 && order[9] == 2 && (command == 0xd || command == 0xe)) && !movesOnly && !victims.between && (action == 0 || action == 1 || action == 2 || action == 3) {
			a.Target, a.HasTarget = keys.Resolve(value("U5C"))
			if s, ok := buildings[value("U5C")]; ok && !a.HasTarget {
				a.Target, a.TargetKind, a.HasTarget = sim.EntityID(s), sim.AttackTargetStructure, true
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
				// An idle actor can name itself in U5C. It has no attack target.
				a.HasTarget = false
			}
			if a.HasTarget {
				if source, ok := byIDForTargeting[b.EntityID]; !ok || (!source.Alive() && !source.Dying()) {
					// After the dying window the frozen attack words are stale (HERO-DYINGTICK-145).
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
				if a.Phase == sim.AttackCharging && a.Countdown == 0 {
					a.Countdown = recordRulesFor(base.Game(state.Document.Game).Edition(), missionRecord).zeroCharge
				}
			}
		}
		// R2-ENGINE-4089: a strike recovery with no victim goes on too, and the
		// unit takes its next order after it. So does the recovery of a caster
		// a Teleport left standing in his acquire order (SAV-1254).
		if (action == 3 || action == 0 && (command == 12 || ms.World.NativeMovers())) && phase == 7 && !a.HasTarget && value("U6C") <= 255 {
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
			bodies = append(bodies, sim.BodyReferenceRecord{ID: b.EntityID, References: loadedBodyWords(state.Document, &state.Document.Objects[b.ObjectIndex-1])})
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
	// struck is the active word's value.
	struck     sim.EntityID
	struckKind sim.AttackTargetKind
	hasStruck  bool
	// strikes reports a running strike, order progress 1.
	strikes bool
	// between reports that no strike runs, so the active word starts none.
	between bool
	// stands reports pending order 6.
	stands bool
}

func savedVictimsOf(buildings map[uint32]sim.StructureID, keys *savedActorKeys, bodies savedActorNames, byID map[sim.EntityID]sim.Entity, id sim.EntityID, r *sav.DocumentRecordData, order []byte, state uint32) savedVictims {
	var v savedVictims
	stage, err := savedStructureValue(r, "Stage")
	source := byID[id]
	if err != nil || stage > uint32(sim.DecayFallen) || !source.Alive() {
		return v
	}
	resolve := func(key uint32) (sim.EntityID, sim.AttackTargetKind, bool) {
		if s, ok := buildings[key]; ok && !keys.Holds(key) {
			return sim.EntityID(s), sim.AttackTargetStructure, true
		}
		target, ok := keys.Resolve(key)
		_, held := byID[target]
		return target, sim.AttackTargetUnit, ok && held
	}
	active, _ := savedStructureValue(r, "U5C")
	if v.struck, v.struckKind, v.hasStruck = resolve(active); !v.hasStruck {
		// The word also maps to a dead actor of the file (SAV-1262).
		v.struck, v.hasStruck = bodies[active]
		_, held := byID[v.struck]
		v.hasStruck = v.hasStruck && held
	}
	v.strikes, v.stands = order[9] == 1, order[8] == 6
	// A retreat's strike runs on past its order's progress (AI-365).
	v.between = !v.strikes && state != 0x16
	attacks := order[8] == 5 || order[8] == 6 || order[8] == 2 || order[8] == 0 && state == 3
	if !attacks {
		return v
	}
	key := binary.LittleEndian.Uint32(order[0x0c:])
	v.queued, v.queuedKind, v.hasQueued = resolve(key)
	if v.queuedKind == sim.AttackTargetUnit && v.queued == id {
		v.hasQueued = false
	}
	return v
}

// savedVictimStructures is the structure each victim word can name: LOAD maps
// the word to the Building as it maps it to a unit (UNIT-649).
func savedVictimStructures(w *sim.World) map[uint32]sim.StructureID {
	rows, _, _ := w.SavedStructures()
	named := make(map[uint32]sim.StructureID, len(rows))
	for _, s := range rows {
		if _, ok := named[s.SourceKey]; !ok && s.SourceKey != 0 {
			named[s.SourceKey] = s.ID
		}
	}
	return named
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

// writeFrozenOrder writes a body's order phase and completion from the World.
// A body that holds no frozen order is written with none, whatever its record
// held while it lived.
func writeFrozenOrder(r *sav.DocumentRecordData, o sim.HeldOrder) {
	if o.Kind != sim.HeldOrderFrozen {
		o = sim.HeldOrder{}
	}
	mustSetRaw(r, "U58", binary.LittleEndian.AppendUint32(nil, o.Phase))
	savedObjectSetValue(r, "U136", o.Complete)
}

// settleLoadedOrderWords reads the order words of the bodies and the idle
// actors of an engine save again on the finished World. The first import meets
// a current actor before its decay stage, attack and cast wait are restored,
// so it takes a body for a dying actor and misses what an attack leaves over.
func settleLoadedOrderWords(ms *Mission) error {
	state, w := ms.savedDocument, ms.World
	byID, recorded := map[sim.EntityID]sim.Entity{}, map[sim.EntityID]bool{}
	for _, e := range w.Entities() {
		byID[e.ID] = e
	}
	for _, d := range w.OriginalDeadActors() {
		recorded[d.ID] = true
	}
	held := map[sim.EntityID]sim.HeldOrder{}
	var bodies []sim.BodyReferenceRecord
	for _, b := range state.Actors {
		e, ok := byID[b.EntityID]
		if b.Retired || !ok {
			continue
		}
		if e.HeldOrder.Kind == sim.HeldOrderBody {
			held[e.ID] = e.HeldOrder
		}
		if e.Alive() || e.Dying() || e.HealthOnly() || recorded[e.ID] {
			continue
		}
		r := &state.Document.Objects[b.ObjectIndex-1]
		phase, err := savedMotionRaw(r, "U58", 4)
		if err != nil {
			return err
		}
		o := sim.HeldOrder{Kind: sim.HeldOrderFrozen, Phase: binary.LittleEndian.Uint32(phase)}
		if o.Complete, _ = savedStructureValue(r, "U136"); o.Phase != 0 || o.Complete != 0 {
			held[e.ID] = o
		}
		bodies = append(bodies, sim.BodyReferenceRecord{ID: e.ID, References: loadedBodyWords(state.Document, r)})
	}
	if err := holdOrderResidues(state, w, held); err != nil {
		return err
	}
	var rows []sim.HeldOrderRecord
	for _, e := range w.Entities() {
		if o, ok := held[e.ID]; ok && o.Kind != sim.HeldOrderBody {
			rows = append(rows, sim.HeldOrderRecord{ID: e.ID, Order: o})
		}
	}
	if err := w.ReplaceOrderResidues(rows); err != nil {
		return err
	}
	return w.RestoreBodyReferences(bodies)
}

// holdOrderResidues keeps the completion and countdown bytes of a living
// actor in sub-phase 0 where they differ from the words the World writes for
// it: no order cycle reads them before a charge start overwrites them
// (HERO-CROSSHOLD-146, HERO-CADENCE-112). A book cast that runs writes both
// words itself; one that waits has written neither.
func holdOrderResidues(state *SnapshotSAVDocument, w *sim.World, held map[sim.EntityID]sim.HeldOrder) error {
	var books map[archiveIndex]uint32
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
			order, err := savedActionBlock(state.Document, r)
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
		if worldOrderComplete(w, e) == 0 || complete > 1 && !e.HasAttackTarget && !e.Retreat.Known {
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
func worldOrderComplete(w *sim.World, e sim.Entity) uint32 {
	if !e.HasAttackTarget && !e.Retreat.Known && e.CastWait == 0 {
		return w.IdleCompletion()
	}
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
