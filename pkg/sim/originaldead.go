package sim

import (
	"fmt"
	"slices"

	"againrom/pkg/intmath"
)

// DeadActorState keeps the independent scalars from SAV-DEADLOAD-126.
// A terminal state has Stage 5 and no entity in the gameplay population.
type DeadActorState struct {
	RuntimeID           uint32
	Cell                uint16
	FineX, FineY, Stage uint8
	HP                  int16
	Timer               int8
}

// OriginalDeadSource retains archive bindings. The death clock publishes its
// current HP and Stage here when it mutates them; loading alone does not.
type OriginalDeadSource struct {
	Identity, TerrainKey, OwnerKey uint32
	References                     [5]uint32
	ArchiveIndex                   archiveIndex
	MapUnitID                      uint16
	Class                          uint8 // SourceBinding class, including generated provenance
	ContainerPresent               bool
	ContainerTail                  [2]uint32
	State                          DeadActorState
	HeldWeapon                     OriginalDeadWeapon
	MaxHP                          int32
	MaxHPPresent                   bool
}

type DeadRaise struct {
	TypeID                                       uint16
	Facing                                       uint8
	Body, Reaction, Mind, Spirit, ToHit, Defence int16
}

type OriginalDeadActor struct {
	ID     EntityID
	Source OriginalDeadSource
	Raise  DeadRaise
}

// OriginalDeadRecord joins the retained binding to the current actor.
// Current is projected from a corpse entity while one exists; after removal
// (or for a MapUnitID 0 record, which never had one), its held tuple lives
// here and reserves its ID.
type OriginalDeadRecord struct {
	OriginalDeadActor
	Current DeadActorState
}

type originalDeadRecord struct {
	OriginalDeadActor
	deadRank uint32
	terminal DeadActorState // Stage 0: current state comes only from the entity
}

// deadStateFaultWithPosition checks a dead tuple. A body an entity still
// holds stands at any health a blow left it, past the word too (DIV-7020),
// until its death clock next runs.
func deadStateFaultWithPosition(s DeadActorState, b Bounds, allowFinePosition, held bool) error {
	hp := int64(s.HP)
	if s.Stage < 2 || s.Stage > 5 || s.Timer != 0 || !LifeBones.Holds(hp, 0, false) ||
		(s.Stage == 5 && (!LifeConsumed.Holds(hp, 0, false) || s.RuntimeID != 0)) ||
		(s.Stage < 5 && (s.RuntimeID == 0 || !held && LifeGone.Holds(hp, 0, false))) ||
		(!allowFinePosition && (s.FineX != 128 || s.FineY != 128)) ||
		int32(s.Cell&255) >= b.Width || int32(s.Cell>>8) >= b.Height {
		return fmt.Errorf("unsupported late-dead state: stage %d HP %d timer %d runtime %d cell %#x fine %d,%d", s.Stage, s.HP, s.Timer, s.RuntimeID, s.Cell, s.FineX, s.FineY)
	}
	return nil
}

// deadSourceFault checks a dead record. MapUnitID 0 is a unit that was never a
// map placement, such as a hired mercenary (SAV-DEADLOAD-125). held is that of
// deadStateFaultWithPosition.
func deadSourceFault(s OriginalDeadSource, b Bounds, held bool) error {
	if !s.MaxHPPresent && s.MaxHP != 0 {
		return fmt.Errorf("absent original dead maximum health carries state")
	}
	generated := (SourceBinding{Class: s.Class}).Generated()
	if s.Identity == 0 || s.Class < 1 || s.Class > GeneratedHumanBinding ||
		(!generated && s.ArchiveIndex == 0) || (generated && (s.ArchiveIndex != 0 || s.State.Stage != 5)) {
		return fmt.Errorf("invalid original dead identity/class")
	}
	if !s.ContainerPresent && s.ContainerTail != [2]uint32{} {
		return fmt.Errorf("absent original dead container carries tail")
	}
	weapon := s.HeldWeapon
	if !weapon.Present && weapon != (OriginalDeadWeapon{}) {
		return fmt.Errorf("absent original dead weapon carries state")
	}
	if weapon.Present && (s.Class != 1 || s.State.Stage != 5 || weapon.Identity == 0 || weapon.ArchiveIndex == 0 ||
		weapon.Identity == s.Identity || weapon.ArchiveIndex == s.ArchiveIndex) {
		return fmt.Errorf("unsupported original dead held-Weapon binding")
	}
	return deadStateFaultWithPosition(s.State, b, s.MapUnitID != 0, held)
}

// absorbedDead: health -10001 below stage 5, which no original writer stores
// (SAV-DEADLOAD-129, MAGIC-251); every LOAD holds it terminal (DIV-4281).
func absorbedDead(stage uint8, hp int32) bool {
	return stage >= uint8(DecayBones) && stage < consumedCorpseStage && hp == controlSpiritCorpseHP
}

// heldDeadState is the tuple a LOAD keeps: an absorbed body, and one past the
// ladder's end that no entity holds, is a finished body, with or without an id
// (R2-ENGINE-1825, R2-ENGINE-1765).
func heldDeadState(s DeadActorState, entity bool) DeadActorState {
	gone := !entity && s.Stage >= uint8(DecayBones) && s.Stage < consumedCorpseStage && LifeGone.Holds(int64(s.HP), 0, false)
	if gone || absorbedDead(s.Stage, int32(s.HP)) {
		s.Stage, s.HP, s.RuntimeID = consumedCorpseStage, controlSpiritCorpseHP, 0
	}
	return s
}

// ImportOriginalDeadActors validates the entire uniquely joined batch before
// touching the candidate. It bypasses death, drops, kill credit and RNG.
// A body with MapUnitID 0, or one naming a map unit no entity carries, stays
// without an entity and reserves its ID.
func (w *World) ImportOriginalDeadActors(batch []OriginalDeadActor, current ...EntityID) error {
	if w == nil || len(w.originalDead) != 0 {
		return fmt.Errorf("original dead import requires a fresh world")
	}
	currentIDs, err := currentActorIDs(current)
	if err != nil {
		return err
	}
	batch = slices.Clone(batch)
	for i := range batch {
		batch[i].Source.State = heldDeadState(batch[i].Source.State, currentIDs[batch[i].ID])
	}
	asBuilt := w.groupsAsConstructed()
	seenID, seenKey, seenMap, seenIndex := map[EntityID]bool{}, map[uint32]bool{}, map[uint16]bool{}, map[archiveIndex]bool{}
	for _, d := range batch {
		if err := deadSourceFault(d.Source, w.bounds, currentIDs[d.ID]); err != nil {
			return err
		}
		if seenID[d.ID] || seenKey[d.Source.Identity] || d.Source.ArchiveIndex != 0 && seenIndex[d.Source.ArchiveIndex] ||
			d.Source.MapUnitID != 0 && seenMap[d.Source.MapUnitID] {
			return fmt.Errorf("ambiguous original dead actor %d", d.ID)
		}
		seenID[d.ID], seenKey[d.Source.Identity], seenIndex[d.Source.ArchiveIndex] = true, true, true
		if d.Source.MapUnitID != 0 {
			seenMap[d.Source.MapUnitID] = true
		}
		if weapon := d.Source.HeldWeapon; weapon.Present {
			if seenKey[weapon.Identity] || seenIndex[weapon.ArchiveIndex] {
				return fmt.Errorf("ambiguous original dead held-Weapon identity")
			}
			seenKey[weapon.Identity], seenIndex[weapon.ArchiveIndex] = true, true
		}
		if currentIDs[d.ID] {
			i := indexOfEntity(w.entities, d.ID)
			if i < 0 || w.entities[i].Alive() || w.entities[i].OffMap || d.Source.MapUnitID == 0 || d.Source.State.Stage == 5 {
				return fmt.Errorf("current dead actor %d has no exact existing body", d.ID)
			}
			e, s := w.entities[i], d.Source.State
			if e.MapUnitID != d.Source.MapUnitID || !heldByWord(e.HP, uint16(s.HP)) || e.X != int32(s.Cell&255) || e.Y != int32(s.Cell>>8) {
				return fmt.Errorf("current dead actor %d differs from its ordinary body", d.ID)
			}
			continue
		}
		if w.unboundDead(d) {
			if indexOfEntity(w.entities, d.ID) >= 0 {
				return fmt.Errorf("original dead actor %d collides with a live entity", d.ID)
			}
			continue
		}
		// The fresh map may place a body dead (map 131 places five); the saved
		// tuple replaces it as it does a living one.
		i := indexOfEntity(w.entities, d.ID)
		if i < 0 || w.entities[i].OffMap || w.entities[i].MapUnitID != d.Source.MapUnitID {
			return fmt.Errorf("original dead actor %d has no unique map binding", d.ID)
		}
		if w.actorHasSavedItems(i) {
			return fmt.Errorf("original dead import cannot replace bound object ownership")
		}
	}
	for id := range currentIDs {
		if !seenID[id] {
			return fmt.Errorf("current dead actor %d has no retained row", id)
		}
	}
	var gone []EntityID
	var held bool
	for _, d := range batch {
		s := d.Source.State
		r := originalDeadRecord{OriginalDeadActor: d}
		r.Raise = DeadRaise{}
		if currentIDs[d.ID] {
			e := &w.entities[indexOfEntity(w.entities, d.ID)]
			e.Decay, e.Dwell, e.CorpseDecayed, e.SuppressCorpseLoot = DecayStage(s.Stage), 0, true, true
			w.settleCurrentBodyLoad(indexOfEntity(w.entities, d.ID))
			if r.Source.MaxHPPresent {
				e.MaxHP = r.Source.MaxHP
			}
			w.originalDead = append(w.originalDead, r)
			continue
		}
		if w.unboundDead(d) {
			r.terminal = s
			if r.heldBody() {
				r.Raise = d.Raise
				held = true
			}
			w.originalDead = append(w.originalDead, r)
			continue
		}
		i := indexOfEntity(w.entities, d.ID)
		e := &w.entities[i]
		e.X, e.Y = int32(s.Cell&255), int32(s.Cell>>8)
		e.HP, e.Decay, e.Dwell, e.CorpseDecayed = int32(s.HP), DecayStage(min(s.Stage, 4)), 0, true
		if d.Source.MaxHPPresent {
			e.MaxHP = d.Source.MaxHP
		}
		// Setting the late stage first makes clearFelled a cleanup only. It
		// cannot halve defence, arm a dwell, or enter the death/drop boundary.
		w.clearFelled(i)
		// The record names the killer (SAV-908); the map's placement does not.
		e.clearKillCredit()
		if killer, named := savedSourceActor(d.Source.References[4], w.entities, nil); named {
			e.KillCreditSource, e.HasKillCredit = killer, true
		}
		e.SuppressCorpseLoot = true
		e.GoldChance, e.TreasureMin, e.TreasureMax, e.DeathItem = 0, 0, 0, DeathItemRoll{}
		w.carried[i], w.equipment[i] = nil, [EquipSlots]ItemInstance{}
		syncWeaponItem(e, ItemInstance{})
		w.recomputeLoad(i)
		w.clearInvalidTargetReferences(d.ID)
		if s.Stage == 5 {
			r.terminal = s
			e.NativeBasis = NativeActorBasis{}
			gone = append(gone, d.ID)
		}
		w.originalDead = append(w.originalDead, r)
	}
	if len(gone) != 0 {
		w.remove(gone)
		// The loaded record is the body's source, not the map's placement.
		for _, id := range gone {
			w.dropDeadBody(id)
		}
	}
	if held {
		order := make([]EntityID, len(batch))
		for i, d := range batch {
			order[i] = d.ID
		}
		w.LoadDeadList(order)
	}
	if asBuilt {
		w.reconstructFreshGroups()
	}
	return nil
}

// unboundDead is a loaded body with no entity to join: it was never a map
// unit, or the installed map placed no such unit and d's ID is free.
func (w *World) unboundDead(d OriginalDeadActor) bool {
	if d.Source.MapUnitID == 0 {
		return true
	}
	return indexOfEntity(w.entities, d.ID) < 0 && !mapUnitCarried(w.entities, d.Source.MapUnitID)
}

func mapUnitCarried(entities []Entity, id uint16) bool {
	return slices.ContainsFunc(entities, func(e Entity) bool { return e.MapUnitID == id })
}

// originalCorpseEntity reports whether id is the entity of a loaded dead
// record whose body is still held: a corpse of decay stage 2..4.
func (w *World) originalCorpseEntity(id EntityID) bool {
	for _, r := range w.originalDead {
		if r.ID == id && r.terminal.Stage == 0 {
			return indexOfEntity(w.entities, id) >= 0
		}
	}
	return false
}

func (w *World) OriginalDeadActors() []OriginalDeadRecord {
	out := make([]OriginalDeadRecord, 0, len(w.originalDead))
	for _, r := range w.originalDead {
		current := r.terminal
		if current.Stage == 0 {
			i := indexOfEntity(w.entities, r.ID)
			if i >= 0 {
				e := w.entities[i]
				current = r.Source.State
				current.HP, current.Stage = int16(intmath.Word(e.HP)), uint8(e.Decay)
				current.Cell = uint16(e.Y)<<8 | uint16(e.X)
				r.Source.MaxHP, r.Source.MaxHPPresent = e.MaxHP, true
			}
		}
		out = append(out, OriginalDeadRecord{r.OriginalDeadActor, current})
	}
	return out
}

func (w *World) syncOriginalDeadState(e Entity, beforeHP int32, beforeStage DecayStage) {
	if beforeHP == e.HP && beforeStage == e.Decay {
		return
	}
	for i := range w.originalDead {
		r := &w.originalDead[i]
		if r.ID == e.ID && r.terminal.Stage == 0 {
			w.publishBody(r, e)
		}
	}
}

// publishStruckBodies writes what this tick's blows and spells left of each
// body still held as an entity into its dead record, the one SAVE writes.
func (w *World) publishStruckBodies() {
	for i := range w.originalDead {
		r := &w.originalDead[i]
		if at := indexOfEntity(w.entities, r.ID); at >= 0 && r.terminal.Stage == 0 {
			w.publishBody(r, w.entities[at])
		}
	}
}

// publishBody writes body e's health, stage and kill credit into its dead
// record r. LOAD maps the credit word to the unit it names, and to none where
// it names nobody (SAV-908): such a word stays as loaded.
func (w *World) publishBody(r *originalDeadRecord, e Entity) {
	if r.Source.MapUnitID != 0 {
		r.Source.State.HP, r.Source.State.Stage = int16(intmath.Word(e.HP)), uint8(e.Decay)
	}
	credit := &r.Source.References[4]
	if e.HasKillCredit {
		if key := w.currentActionKey(e.KillCreditSource, AttackTargetUnit); key != 0 {
			*credit = key
		}
	} else if _, named := savedSourceActor(*credit, w.entities, nil); named {
		*credit = 0
	}
}

// retireOriginalDead keeps the dead record of a body that leaves the World, so
// a later SAVE cannot write the unit back alive.
func (w *World) retireOriginalDead(id EntityID) {
	found := false
	for i := range w.originalDead {
		r := &w.originalDead[i]
		if r.ID != id {
			continue
		}
		found = true
		if r.terminal.Stage != 0 {
			continue
		}
		r.terminal = r.Source.State
		if ei := indexOfEntity(w.entities, id); ei >= 0 {
			e := w.entities[ei]
			w.publishBody(r, e)
			r.terminal.Cell = uint16(e.Y)<<8 | uint16(e.X)
			r.Source.MaxHP, r.Source.MaxHPPresent = e.MaxHP, true
		}
		r.terminal.Stage, r.terminal.HP, r.terminal.RuntimeID = 5, -10001, 0
		if r.Source.MapUnitID != 0 {
			r.Source.State = r.terminal
		}
	}
	if found {
		return
	}
	ei := indexOfEntity(w.entities, id)
	if ei < 0 {
		return
	}
	e := w.entities[ei]
	if e.SourceBinding.Class == 0 {
		if e.InLife(LifeGone) {
			var worn uint16
			for slot, item := range Worn(&w.equipment[ei]) {
				if !item.Empty() {
					worn |= 1 << slot
				}
			}
			row := CurrentTerminalActor{
				ID: id, Cell: uint16(e.Y)<<8 | uint16(e.X), HP: e.HP, Stage: uint8(e.Decay), MapUnitID: e.MapUnitID, Worn: worn,
				MaxHP: e.MaxHP, MaxHPPresent: true,
			}
			w.currentTerminalActors = append(w.currentTerminalActors, w.game.decay.finished(row))
			slices.SortFunc(w.currentTerminalActors, func(a, b CurrentTerminalActor) int {
				if a.ID < b.ID {
					return -1
				}
				if a.ID > b.ID {
					return 1
				}
				return 0
			})
		}
		return
	}
	if e.SourceBinding.Identity == 0 {
		return
	}
	state := DeadActorState{Cell: uint16(e.Y)<<8 | uint16(e.X), FineX: 128, FineY: 128, Stage: 5, HP: -10001}
	source := OriginalDeadSource{Identity: e.SourceBinding.Identity, ArchiveIndex: e.SourceBinding.ArchiveIndex,
		MaxHP: e.MaxHP, MaxHPPresent: true,
		MapUnitID: e.MapUnitID, Class: e.SourceBinding.Class, OwnerKey: e.SourceBinding.GroupOwnerKey,
		ContainerPresent: e.ActorLoad.ContainerPresent,
		ContainerTail:    [2]uint32{e.ActorLoad.InsertIndex, uint32(e.ActorLoad.Accumulator)}, State: state,
		References: deadReferences(e)}
	if m := w.motionFor(id); m != nil {
		source.TerrainKey = m.Position.TerrainKey
		if e.Decay < DecayBones || !e.InLife(LifeGone) {
			m.Position.Cell, m.Position.PackedCell = state.Cell, state.Cell
			m.Position.FineX, m.Position.FineY = state.FineX, state.FineY
		}
	}
	w.originalDead = append(w.originalDead, originalDeadRecord{OriginalDeadActor: OriginalDeadActor{ID: id, Source: source}, terminal: state})
}

// NextEntityID is above every extant, imported dead or reserved identity.
// A removed actor can never be minted as a different actor. This query does
// not consume the returned ID; a caller must publish its record before asking
// for another. false means the EntityID space is exhausted.
func (w *World) NextEntityID() (EntityID, bool) {
	next := w.entityIDFloor
	if len(w.entities) > 0 {
		next = max(next, uint64(w.entities[len(w.entities)-1].ID)+1)
	}
	for _, r := range w.originalDead {
		next = max(next, uint64(r.ID)+1)
	}
	for _, r := range w.currentTerminalActors {
		next = max(next, uint64(r.ID)+1)
	}
	if next >= entityIDLimit {
		return 0, false
	}
	return EntityID(next), true
}
