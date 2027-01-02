package sim

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// ErrSaveSearchEnded is a caller's word to SaveForm that it looks no further.
var ErrSaveSearchEnded = errors.New("sim: the search for the part that does not save ended")

// SaveForm is the byte form a SAVE of w carries: MarshalBinary's own where the
// decoder reads it back and takes, if any, accepts it, and otherwise that of a
// copy of w put in order. SAVE is never refused for what the World holds
// (owner): the operands an order that ended left behind are dropped, since
// nothing reads them again, and a value the form cannot express is left out.
// left names each of them for the log. w is not written. The error is a World no
// copy of which decodes.
func (w *World) SaveForm(takes func(raw []byte) error) (raw []byte, left []string, err error) {
	if raw, err = w.decodedForm(w, takes); err == nil {
		return raw, nil, nil
	}
	left = append(left, err.Error())
	seen := map[string]bool{err.Error(): true}
	c, twice := w.pairedCopy()
	left = append(left, twice...)
	if raw, err = w.decodedForm(c, takes); err != nil {
		seen[err.Error()] = true
	}
	// The unit the fault names first, then every unit: what a unit with no
	// fault holds is written as it is.
	for _, all := range []bool{false, true} {
		for err != nil {
			next, cured := c.settledCopy(entitySettles, func(i int) bool { return all || namesUnit(err, i, c.entities[i].ID) })
			if len(cured) == 0 {
				break
			}
			left = append(left, cured...)
			c = next
			if raw, err = w.decodedForm(c, takes); err != nil && seen[err.Error()] {
				break
			} else if err != nil {
				seen[err.Error()] = true
			}
		}
	}
	for err != nil && !errors.Is(err, ErrSaveSearchEnded) {
		seen[err.Error()] = true
		next, what := w.leaveOut(c, err, seen, takes)
		if next == nil {
			return nil, left, err
		}
		left = append(left, fmt.Sprintf("%v: %s left out", err, what))
		c = next
		raw, err = w.decodedForm(c, takes)
	}
	return raw, left, err
}

// SaveView is w as a SAVE reads it: w itself, or a copy without the marks the
// decoder takes and a LOAD of the file does not. left names them.
func (w *World) SaveView() (v *World, left []string) {
	c, twice := w.pairedCopy()
	if v, left = c.settledCopy(loadSettles, func(int) bool { return true }); len(left)+len(twice) == 0 {
		return w, nil
	}
	return v, append(left, twice...)
}

// decodedForm is c's byte form, which decodes over w's carried inputs.
func (w *World) decodedForm(c *World, takes func([]byte) error) (raw []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			raw, err = nil, fmt.Errorf("sim: byte form: %v", r)
		}
	}()
	if raw, err = c.MarshalBinary(); err != nil {
		return nil, err
	}
	var v World
	v.CopyCarriedInputs(w)
	if err = v.UnmarshalBinary(raw); err != nil {
		return nil, err
	}
	if takes != nil {
		if err = takes(raw); err != nil {
			err = formRefused{err}
		}
	}
	return raw, err
}

// formRefused is an error of the taker of a form that decodes.
type formRefused struct{ error }

func (e formRefused) Unwrap() error { return e.error }

// entitySettle is one state of an entity the byte form does not hold, and what
// the saved copy holds in its place.
type entitySettle struct {
	fault func(w *World, i int) error
	cure  func(w *World, i int)
}

func ofEntity(fault func(Entity) error, cure func(*Entity)) entitySettle {
	return entitySettle{func(w *World, i int) error { return fault(w.entities[i]) }, func(w *World, i int) { cure(&w.entities[i]) }}
}

func when(bad func(w *World, e *Entity) bool, what string, cure func(*Entity)) entitySettle {
	return entitySettle{func(w *World, i int) error {
		if bad(w, &w.entities[i]) {
			return fmt.Errorf("%s", what)
		}
		return nil
	}, func(w *World, i int) { cure(&w.entities[i]) }}
}

// fallen reports an entity that holds no order of its own.
func (e *Entity) fallen() bool { return !e.Alive() && !e.HealthOnly() }

// loadSettles are the cures of what the decoder takes and a LOAD of the file
// does not.
var loadSettles = []entitySettle{
	when(func(w *World, e *Entity) bool { return e.blessPrepared > w.tick+1 }, "a mark of Bless yet to come", func(e *Entity) { e.blessPrepared = 0 }),
	when(func(w *World, e *Entity) bool {
		return e.teleportPrepared != 0 && (e.teleportPrepared > w.tick+1 || e.blessPrepared != 0)
	}, "a mark of Teleport yet to come", func(e *Entity) { e.teleportPrepared = 0 }),
}

// entitySettles are the cures in order: a later one reads what an earlier one
// left.
var entitySettles = []entitySettle{
	when(func(_ *World, e *Entity) bool { return int(e.victimKinds.n) > len(e.victimKinds.entries) }, "a list of kills past its end", func(e *Entity) { e.victimKinds.n = 0 }),
	{func(w *World, i int) error {
		e := &w.entities[i]
		if _, in := w.cellIndex(e.X, e.Y); !in && !e.OffMap {
			return fmt.Errorf("a place off the map")
		}
		return nil
	}, func(w *World, i int) {
		e := &w.entities[i]
		e.X, e.Y = min(max(e.X, 0), w.bounds.Width-1), min(max(e.Y, 0), w.bounds.Height-1)
	}},
	{func(w *World, i int) error {
		if w.entities[i].Owner > math.MaxUint16 {
			return fmt.Errorf("an owner no Player table has")
		}
		return nil
	}, func(w *World, i int) {
		w.entities[i].Owner = 0
		g := w.savedGroupFor(w.entities[i].ID)
		if g == nil {
			return
		}
		for _, m := range g.Members {
			if k := indexOfEntity(w.entities, m.Entity); m.Bound && k >= 0 && k != i && w.entities[k].Owner <= math.MaxUint16 {
				w.entities[i].Owner = w.entities[k].Owner
			}
		}
	}},
	when(func(w *World, e *Entity) bool {
		return e.HasKillCredit && indexOfEntity(w.entities, e.KillCreditSource) < 0 || !e.HasKillCredit && e.KillCreditSource != 0
	}, "a kill credit to an absent unit", (*Entity).clearKillCredit),
	ofEntity(attackFault, func(e *Entity) {
		e.AcquirePursuit, e.PursuitIdle = false, false
		e.AttackPhase, e.AttackCountdown = AttackReady, 0
		if attackFault(*e) != nil {
			e.clearActiveAttack()
		}
	}),
	when(func(w *World, e *Entity) bool {
		if !e.HasAttackTarget {
			return e.AttackTarget != 0 || e.AttackTargetKind != 0 || e.AttackPhase != AttackReady || e.AttackCountdown != 0
		}
		if e.AttackTargetKind == AttackTargetStructure {
			return indexOfStructure(w.structures, StructureID(e.AttackTarget)) < 0
		}
		return e.AttackTarget == e.ID || indexOfEntity(w.entities, e.AttackTarget) < 0 || e.fallen() && !e.Dying()
	}, "an attack order with no victim", (*Entity).clearActiveAttack),
	when(func(_ *World, e *Entity) bool { return !e.Domain.defined() }, "an undefined movement domain", func(e *Entity) { e.Domain = 0 }),
	when(func(_ *World, e *Entity) bool { return e.Stall >= stallLimit }, "a stall count at its limit", func(e *Entity) { e.Stall = stallLimit - 1 }),
	when(func(w *World, e *Entity) bool {
		return e.fallen() && (e.HasTarget || e.Transit != 0 || e.TransitTotal != 0 || e.GroupSpeed != 0 || w.orderState(e).recoveryWaiting() || e.Turning())
	}, "an order of a fallen unit", func(e *Entity) {
		e.clearTarget()
		e.clearTransit()
		e.clearGroupSpeed()
		e.clearTurn()
		e.CastWait = 0
	}),
	when(func(_ *World, e *Entity) bool {
		return !e.HasTarget && (e.Stall != 0 || e.Walk != (WalkRefresh{}))
	}, "the counts of an ended walk", (*Entity).dropWalk),
	ofEntity(transitFault, func(e *Entity) { e.Transit, e.TransitTotal = 0, 0; e.clearStride() }),
	ofEntity(strideFault, func(e *Entity) { e.Transit, e.TransitTotal = 0, 0; e.clearStride() }),
	ofEntity(turnFault, func(e *Entity) { e.TurnState = TurnState{}; e.clearTurn() }),
	ofEntity(decayFault, func(e *Entity) { e.Decay = decayLast }),
	when(func(_ *World, e *Entity) bool { return e.Alive() && e.Decay > DecayFallen }, "a body's stage on a living unit", (*Entity).clearDecay),
	when(func(_ *World, e *Entity) bool { return e.fallen() && e.Decay == DecayNone }, "a fallen unit with no stage", func(e *Entity) {
		e.Decay, e.Dwell, e.CorpseDecayed = DecayFallen, dwellOf(*e), false
	}),
	when(func(_ *World, e *Entity) bool { return e.Dwell != 0 && e.Decay != DecayFallen }, "a dwell that ran out", func(e *Entity) { e.Dwell = 0 }),
	ofEntity(patrolFault, settleActorState),
	ofEntity(escortResidueFault, func(e *Entity) { e.EscortOrder, e.EscortTurnPending = escortOrderNone, false }),
	ofEntity(regenFault, func(e *Entity) {
		if e.CurrentProfileBasis > ProfileNativeRetired {
			e.CurrentProfileBasis = ProfileNative
		}
		e.HealthHundredths, e.ManaHundredths = min(e.HealthHundredths, 99), min(e.ManaHundredths, 99)
	}),
	ofEntity(experienceFault, func(e *Entity) { e.XPSlot = 0 }),
	ofEntity(reachFault, func(e *Entity) { e.Reach = 1 }),
	ofEntity(speedModifierFault, func(e *Entity) { e.SpeedModifier = 0 }),
	ofEntity(bodyReferenceFault, func(e *Entity) { e.BodyReferences = [3]uint32{} }),
	when(func(_ *World, e *Entity) bool { h := *e; h.HeldOrder = heldOrder(h); return heldOrderFault(h) != nil }, "a held order out of its state",
		func(e *Entity) { e.HeldOrder = HeldOrder{} }),
	when(func(_ *World, e *Entity) bool { return !e.ActionClock.Known && e.ActionClock.End != 0 }, "a deadline of no action", func(e *Entity) { e.ActionClock = ActionClock{} }),
	when(func(_ *World, e *Entity) bool { return !validFlightRun(e.FlightRun) }, "an invalid flight release run", func(e *Entity) { e.FlightRun = FlightRun{} }),
	when(func(w *World, e *Entity) bool { return !w.admitsSpellID(int(e.AdmittedBookSpell)) }, "an unknown admitted spell", func(e *Entity) { e.AdmittedBookSpell = 0 }),
	when(func(w *World, e *Entity) bool { return e.Alive() && w.hasMissingTargetCast(e) }, "a cast at an absent unit", func(e *Entity) {
		if e.PendingOrder.Kind == PendingActorCast {
			e.PendingOrder = PendingOrder{}
		}
	}),
	{(*World).pendingAttackFaultAt, func(w *World, i int) { w.entities[i].clearPendingAttack() }},
	{(*World).searchFaultAt, func(w *World, i int) { w.entities[i].Pursuit = PursuitSearch{} }},
	{(*World).routeFaultAt, func(w *World, i int) { w.routes[i] = nil }},
}

// settleActorState drops what an order that ended left in e. A unit that left
// its patrol keeps the state it took, and a new patrol writes both ends of its
// ring, so the old ring decides nothing.
func settleActorState(e *Entity) {
	if !actorStateDefined(e.ActorState) || livingOnlyState(e.ActorState) && e.fallen() {
		e.ActorState = actorStateGuard
	}
	if e.ActorState == actorStatePickupComplete && patrolFault(*e) != nil {
		e.ActorState = actorStateAcquire
	}
	if escortState(e.ActorState) && !e.HasEscortTarget {
		e.ActorState = actorStateGuard
	}
	state := e.ActorState
	if state != actorStatePatrol {
		e.clearPatrol()
	}
	if !escortState(state) {
		e.clearEscort()
	}
	e.ActorState = state
	if e.PatrolLeg > patrolLegTail {
		e.PatrolLeg = patrolLegTail
	}
}

func (w *World) searchFaultAt(i int) error { return w.searchFault(w.entities[i]) }

// routeFaultAt names a route the decoder does not read: the walk of a unit with
// a destination and no route finds one again.
func (w *World) routeFaultAt(i int) error {
	r, e := w.routes[i], &w.entities[i]
	if len(r) == 0 {
		return nil
	}
	if !e.HasTarget || r[len(r)-1] != (cell{e.TargetX, e.TargetY}) {
		return fmt.Errorf("a route of an ended walk")
	}
	for k, c := range r {
		if _, in := w.cellIndex(c.x, c.y); !in || k > 0 && !neighbours(r[k-1], c) {
			return fmt.Errorf("a broken route")
		}
	}
	return nil
}

// pairedCopy is w with every unit, building and spell once and one route, pack
// and worn set to each unit. twice names what it has less than w.
func (w *World) pairedCopy() (_ *World, twice []string) {
	c := *w
	c.entities = onceByID(w.entities, func(e Entity) EntityID { return e.ID }, "a unit", &twice)
	c.structures = onceByID(w.structures, func(s Structure) StructureID { return s.ID }, "a building", &twice)
	c.savedStructures = onceByID(w.savedStructures, func(s SavedStructure) StructureID { return s.ID }, "a loaded building", &twice)
	c.savedStructureCells = onceByID(w.savedStructureCells, func(s SavedStructureCell) uint16 { return s.Cell }, "a cell of a building", &twice)
	c.cellRecords = onceByID(w.cellRecords, func(s SavedActorCell) uint16 { return s.Cell }, "a cell of a unit", &twice)
	c.spells = onceByID(w.spells, func(s SpellRule) uint16 { return s.ID }, "a spell", &twice)
	if n := len(c.entities); len(twice) != 0 || len(c.routes) != n || len(c.carried) != n || len(c.equipment) != n {
		c.routes = append(slices.Clone(c.routes), make([][]cell, n)...)[:n]
		c.carried = append(slices.Clone(c.carried), make([][]ItemStack, n)...)[:n]
		c.equipment = append(slices.Clone(c.equipment), make([][EquipSlots]ItemInstance, n)...)[:n]
	}
	return &c, twice
}

// onceByID is rows with the first row of each ID; w's own storage where no ID
// is there twice.
func onceByID[T any, ID comparable](rows []T, id func(T) ID, what string, twice *[]string) []T {
	seen, out := make(map[ID]bool, len(rows)), rows[:0:0]
	for _, r := range rows {
		if k := id(r); seen[k] {
			*twice = append(*twice, fmt.Sprintf("%s %v is there twice", what, k))
		} else {
			seen[k], out = true, append(out, r)
		}
	}
	if len(out) == len(rows) {
		return rows
	}
	return out
}

// settledCopy is w with each entity i settled where of(i) holds, and what it held.
func (w *World) settledCopy(settles []entitySettle, of func(i int) bool) (*World, []string) {
	c := *w
	c.entities, c.routes = slices.Clone(w.entities), slices.Clone(w.routes)
	var cured []string
	for i := range c.entities {
		if !of(i) {
			continue
		}
		for _, r := range settles {
			if err := r.fault(&c, i); err != nil {
				r.cure(&c, i)
				cured = append(cured, fmt.Sprintf("entity %d: %v", c.entities[i].ID, err))
			}
		}
	}
	return &c, cured
}

// savePart is one part of a World a SAVE can do without: size says how many
// pieces it has, and drop takes the pieces from lo up to hi off a copy, whose
// storage it replaces and never writes.
type savePart struct {
	name string
	size func(w *World) int
	drop func(w *World, lo, hi int)
	// ofUnit: its pieces are the units.
	ofUnit bool
}

func listPart[T any](name string, at func(*World) *[]T) savePart {
	return savePart{name, func(w *World) int { return len(*at(w)) }, func(w *World, lo, hi int) {
		s := at(w)
		*s = slices.Delete(slices.Clone(*s), lo, hi)
	}, false}
}

func valuePart(name string, drop func(*World)) savePart {
	return savePart{name, func(*World) int { return 1 }, func(w *World, _, _ int) { drop(w) }, false}
}

func groupPart[T any](name string, at func(*savedGroupState) *[]T) savePart {
	return savePart{name, func(w *World) int { return len(*at(w.savedGroups)) }, func(w *World, lo, hi int) {
		g := *w.savedGroups
		s := at(&g)
		*s = slices.Delete(slices.Clone(*s), lo, hi)
		g.fresh = false
		w.savedGroups = &g
	}, false}
}

func entityPart(name string, drop func(w *World, i int)) savePart {
	return savePart{name, func(w *World) int { return len(w.entities) }, func(w *World, lo, hi int) {
		w.entities, w.routes = slices.Clone(w.entities), slices.Clone(w.routes)
		w.carried, w.equipment = slices.Clone(w.carried), slices.Clone(w.equipment)
		for i := lo; i < hi; i++ {
			drop(w, i)
		}
	}, true}
}

// unnumberThings drops the loaded records of the things and the numbers that
// name them.
func (w *World) unnumberThings() {
	w.savedObjects = nil
	w.carried, w.equipment, w.sacks = slices.Clone(w.carried), slices.Clone(w.equipment), slices.Clone(w.sacks)
	for i := range w.carried {
		w.carried[i] = slices.Clone(w.carried[i])
		for k := range w.carried[i] {
			w.carried[i][k].ObjectID = 0
		}
	}
	for i := range w.equipment {
		for slot := range w.equipment[i] {
			w.equipment[i][slot].ObjectID = 0
		}
	}
	for i := range w.sacks {
		w.sacks[i].ObjectID, w.sacks[i].ItemInstances = 0, slices.Clone(w.sacks[i].ItemInstances)
		for k := range w.sacks[i].ItemInstances {
			w.sacks[i].ItemInstances[k].ObjectID = 0
		}
	}
}

// packPart is the stacks of every pack, unit by unit.
var packPart = savePart{"a thing in a pack", func(w *World) (n int) {
	for _, s := range w.carried {
		n += len(s)
	}
	return n
}, func(w *World, lo, hi int) {
	w.carried = slices.Clone(w.carried)
	n := 0
	for i, s := range w.carried {
		from, to := min(max(lo-n, 0), len(s)), min(max(hi-n, 0), len(s))
		if from < to {
			w.carried[i] = slices.Delete(slices.Clone(s), from, to)
		}
		n += len(s)
	}
}, false}

// wornPart is every slot of every unit.
var wornPart = savePart{"a worn thing", func(w *World) int { return len(w.equipment) * EquipSlots }, func(w *World, lo, hi int) {
	w.equipment = slices.Clone(w.equipment)
	for n := lo; n < hi; n++ {
		w.equipment[n/EquipSlots][n%EquipSlots] = ItemInstance{}
	}
}, false}

// keptEntityFields are the fields of an entity that say which unit it is and
// where: no SAVE leaves one out of a unit it writes.
var keptEntityFields = []string{"ID", "X", "Y", "HP", "MaxHP", "Owner", "Class", "TypeID", "MapUnitID", "Humanoid"}

// saveParts is every part of a World a SAVE can leave out, what is missed least
// first.
func saveParts() []savePart {
	parts := []savePart{
		{"a register past the script's", func(w *World) int { return len(w.scriptVars) }, func(w *World, _, n int) {
			w.scriptVars = w.scriptVars[:len(w.scriptVars)-n]
		}, false},
		entityPart("a waiting order", func(w *World, i int) { w.entities[i].PendingOrder = PendingOrder{} }),
		entityPart("a held order", func(w *World, i int) { w.entities[i].HeldOrder = HeldOrder{} }),
		entityPart("an attack", func(w *World, i int) { w.entities[i].clearAttack() }),
		entityPart("a retreat", func(w *World, i int) {
			w.entities[i].Retreat, w.entities[i].ActorState = RetreatContinuation{}, actorStateGuard
			settleActorState(&w.entities[i])
		}),
		entityPart("a walk", func(w *World, i int) {
			e := &w.entities[i]
			e.clearTarget()
			e.clearTurn()
			e.Transit, e.TransitTotal = 0, 0
			e.clearStride()
			w.routes[i] = nil
		}),
		listPart("a cast", func(w *World) *[]bookCast { return &w.bookCasts }),
		listPart("a scroll in use", func(w *World) *[]ScrollCast { return &w.scrollCasts }),
		listPart("a script's cast", func(w *World) *[]scriptCast { return &w.casts }),
		listPart("a spell in flight", func(w *World) *[]spellDelivery { return &w.deliveries }),
		listPart("a use of a building", func(w *World) *[]StructureUse { return &w.structureUses }),
		listPart("a building's spell", func(w *World) *[]BuildingCaster { return &w.buildingCasters }),
		listPart("an outpost", func(w *World) *[]Outpost { return &w.outposts }),
		listPart("a visitor", func(w *World) *[]EntityID { return &w.visitors }),
		listPart("a raised dialogue", func(w *World) *[]RaisedDialogue { return &w.dialogues }),
		listPart("a walker", func(w *World) *[]moverRecord { return &w.movers }),
		listPart("a scorched cell", func(w *World) *[]uint16 { return &w.scorchedCells }),
		listPart("the order of the effects", func(w *World) *[]WorldEffectRef { return &w.effectOrder }),
		valuePart("the graph of the spells", func(w *World) { w.savedSpellGraph = nil }),
		valuePart("the shots", func(w *World) { w.savedProjectiles = SavedProjectiles{} }),
		listPart("a loaded spell effect", func(w *World) *[]SavedSpellEffect { return &w.savedSpellEffects }),
		listPart("an effect on a cell", func(w *World) *[]cellEffect { return &w.effects }),
		listPart("an effect on a unit", func(w *World) *[]ActiveEffect { return &w.attached }),
		valuePart("the effects of the map", func(w *World) { w.savedWorldEffects = nil }),
		valuePart("the loaded motions", func(w *World) { w.savedMotion = nil }),
		groupPart("an order of a loaded unit", func(g *savedGroupState) *[]SavedActorOrder { return &g.Orders }),
		groupPart("a formation", func(g *savedGroupState) *[]SavedPlayerFormation { return &g.Formations }),
		groupPart("a player of the groups", func(g *savedGroupState) *[]SavedGroupPlayer { return &g.Players }),
		groupPart("a group", func(g *savedGroupState) *[]SavedGroup { return &g.Groups }),
		valuePart("the groups", func(w *World) { w.savedGroups = w.constructedGroups(true) }),
		listPart("a group's order", func(w *World) *[]groupAI { return &w.groups }),
		listPart("a cell of the loaded units", func(w *World) *[]SavedActorCell { return &w.cellRecords }),
		listPart("a loaded cell", func(w *World) *[]SavedCellRecord { return &w.savedCellRecords }),
		listPart("a cell of the order of cells", func(w *World) *[]uint16 { return &w.cellChain }),
		listPart("a cell's effects", func(w *World) *[]cellTail { return &w.cellTails }),
		listPart("a loaded command", func(w *World) *[]SavedCommand { return &w.savedCommands }),
		listPart("a loaded player table", func(w *World) *[]SavedPlayerTable { return &w.savedPlayerTables }),
		listPart("a diary", func(w *World) *[]SavedDiary { return &w.savedDiaries }),
		valuePart("the planes of the cells", func(w *World) { w.savedCellPlanes = nil }),
		valuePart("the loaded buildings", func(w *World) { w.hasSavedStructures, w.savedStructures, w.savedStructureCells = false, nil, nil }),
		listPart("a number given back", func(w *World) *[]pooledUnit { return &w.reuse }),
		listPart("a number of no object", func(w *World) *[]uint16 { return &w.runtimeOrphans }),
		listPart("a body", func(w *World) *[]DeadBody { return &w.deadBodies }),
		listPart("a gone unit's rest", func(w *World) *[]CurrentTerminalActor { return &w.currentTerminalActors }),
		listPart("a gone unit's basis", func(w *World) *[]NativeActorBasisRecord { return &w.removedNativeBases }),
		listPart("a loaded body", func(w *World) *[]originalDeadRecord { return &w.originalDead }),
		valuePart("the number for a new unit", func(w *World) { w.entityIDFloor = 0 }),
		valuePart("the loaded numbers of the players", func(w *World) { w.currentPlayers = nil }),
		valuePart("the settings of the players", func(w *World) {
			zero := World{}
			w.formations, w.autoHealing, w.autoCastSetting, w.leaves = zero.formations, zero.autoHealing, zero.autoCastSetting, zero.leaves
		}),
		valuePart("the inn", func(w *World) { w.inn = innRecords{} }),
		listPart("a shop's stock", func(w *World) *[]ShopStock { return &w.shops }),
		listPart("a set of weapons", func(w *World) *[]handSet { return &w.handSets }),
		listPart("a picture of a hero", func(w *World) *[]MissionDoll { return &w.missionDolls }),
		listPart("a document", func(w *World) *[]DocumentRegister { return &w.documents }),
		listPart("a live setting", func(w *World) *[]LiveSetting { return &w.liveSettings }),
		listPart("a value of a mod", func(w *World) *[]ScriptGlobal { return &w.globals }),
		listPart("a cell of the script", func(w *World) *[]ScriptCell { return &w.scriptCells }),
		valuePart("the added places", func(w *World) { w.positions = nil }),
		valuePart("the documents of the sacks", func(w *World) { w.sackDocuments = SackDocuments{} }),
		valuePart("the starting hero", func(w *World) { w.startingHero = StartingHero{} }),
		valuePart("the points", func(w *World) { w.score = sessionScore{} }),
		valuePart("the clock of the session", func(w *World) { w.hasSessionClock, w.fullTick = false, 0 }),
		valuePart("the loaded records of the things", (*World).unnumberThings),
		listPart("the weight of a thing", func(w *World) *[]ItemWeight { return &w.itemWeights }),
		packPart, wornPart,
		listPart("a sack", func(w *World) *[]Sack { return &w.sacks }),
	}
	t := reflect.TypeFor[Entity]()
	for k := range t.NumField() {
		if f := t.Field(k); f.IsExported() && !slices.Contains(keptEntityFields, f.Name) {
			parts = append(parts, entityPart("the "+f.Name+" of a unit", func(w *World, i int) {
				reflect.ValueOf(&w.entities[i]).Elem().Field(k).SetZero()
			}))
		}
	}
	parts = append(parts, entityPart("all but the person of a unit", func(w *World, i int) {
		was := reflect.ValueOf(w.entities[i])
		w.entities[i] = Entity{}
		for _, name := range keptEntityFields {
			reflect.ValueOf(&w.entities[i]).Elem().FieldByName(name).Set(was.FieldByName(name))
		}
		w.entities[i].ActorState, w.entities[i].Reach = actorStateGuard, 1
		if w.entities[i].fallen() {
			w.entities[i].Decay = DecayFallen
		}
		w.routes[i] = nil
	}))
	return append(parts, savePart{"a unit", func(w *World) int { return len(w.entities) }, func(w *World, lo, hi int) {
		// A form that decodes gives a copy of its own, which the unit leaves
		// with all that names it.
		if raw, err := w.decodedForm(w, nil); err == nil {
			var ids []EntityID
			for _, e := range w.entities[lo:hi] {
				ids = append(ids, e.ID)
			}
			var v World
			v.CopyCarriedInputs(w)
			if v.UnmarshalBinary(raw) == nil {
				v.takeUnits(ids, nil)
				*w = v
				return
			}
		}
		w.entities, w.routes = slices.Delete(slices.Clone(w.entities), lo, hi), slices.Delete(slices.Clone(w.routes), lo, hi)
		w.carried, w.equipment = slices.Delete(slices.Clone(w.carried), lo, hi), slices.Delete(slices.Clone(w.equipment), lo, hi)
	}, true})
}

// namesUnit reports whether the first number in the words of err is that of
// unit i: its place or its ID.
func namesUnit(err error, i int, id EntityID) bool {
	words := strings.FieldsFunc(err.Error(), func(r rune) bool { return r < '0' || r > '9' })
	return len(words) != 0 && (words[0] == strconv.Itoa(i) || words[0] == strconv.FormatUint(uint64(id), 10))
}

// leaveOut is c without the least part that ends fault, and the part's name:
// the first part whose loss lets the form decode, else the first whose loss
// leaves a fault not seen before, each cut down to the pieces that do it. It is
// nil when no part bears on the fault.
func (w *World) leaveOut(c *World, fault error, seen map[string]bool, takes func([]byte) error) (*World, string) {
	said := func(err error) string {
		if err == nil {
			return ""
		}
		return err.Error()
	}
	// A form that decodes is not given up for one that does not.
	decodes := errors.As(fault, new(formRefused))
	try := func(p savePart, lo, hi int) (_ *World, what string) {
		defer func() {
			if r := recover(); r != nil {
				what = said(fault)
			}
		}()
		d := *c
		p.drop(&d, lo, hi)
		_, err := w.decodedForm(&d, takes)
		if err != nil && decodes && !errors.As(err, new(formRefused)) {
			return &d, said(fault)
		}
		return &d, said(err)
	}
	parts := saveParts()
	// The unit the fault names loses one field, or all but what it is.
	for i := range c.entities {
		if !namesUnit(fault, i, c.entities[i].ID) {
			continue
		}
		for _, p := range parts {
			if !p.ofUnit {
				continue
			}
			d, err := try(p, i, i+1)
			if err == ErrSaveSearchEnded.Error() {
				return nil, ""
			}
			if err == "" || err != said(fault) && !seen[err] && !namesUnit(errors.New(err), i, c.entities[i].ID) {
				return d, p.name
			}
		}
	}
	var best *World
	var what savePart
	var left string
	for _, p := range parts {
		n := p.size(c)
		if n == 0 {
			continue
		}
		d, err := try(p, 0, n)
		if err == ErrSaveSearchEnded.Error() {
			return nil, ""
		}
		if err == "" || best == nil && err != said(fault) && !seen[err] {
			best, what, left = d, p, err
			if err == "" {
				break
			}
		}
	}
	if best == nil {
		return nil, ""
	}
	for lo, hi := 0, what.size(c); hi-lo > 1; {
		mid := (lo + hi) / 2
		if d, err := try(what, lo, mid); err == left {
			best, hi = d, mid
		} else if d, err := try(what, mid, hi); err == left {
			best, lo = d, mid
		} else {
			break
		}
	}
	return best, what.name
}
