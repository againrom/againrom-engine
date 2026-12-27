package sim

import (
	"encoding/binary"
	"slices"
)

// This file is the one reader of a unit for display. It returns plain values,
// changes nothing and draws nothing.

// ShownOrder names what an order makes a unit do, in one form for every
// language (owner).
type ShownOrder string

const (
	ShownStand   ShownOrder = "IDLE"
	ShownWalk    ShownOrder = "MOVE"
	ShownAttack  ShownOrder = "ATTACK"
	ShownCast    ShownOrder = "CAST"
	ShownScroll  ShownOrder = "SCROLL"
	ShownPickup  ShownOrder = "PICKUP"
	ShownCollect ShownOrder = "COLLECT"
	ShownUse     ShownOrder = "USE"
	ShownPatrol  ShownOrder = "PATROL"
	ShownRoam    ShownOrder = "ROAM"
	ShownDefend  ShownOrder = "DEFEND"
	ShownFollow  ShownOrder = "FOLLOW"
	ShownRetreat ShownOrder = "RETREAT"
	ShownSupport ShownOrder = "SUPPORT"
	ShownGuard   ShownOrder = "GUARD"
	ShownHold    ShownOrder = "HOLD"
	ShownMarch   ShownOrder = "SWARM"
	ShownDown    ShownOrder = "DOWN"
)

// ShownGoal is what an order aims at: nothing, a cell, a unit or a building.
type ShownGoal uint8

const (
	GoalNone ShownGoal = iota
	GoalCell
	GoalUnit
	GoalStructure
)

// UnitOrder is one order of a unit. ID names the unit or the building of the
// goal, X and Y the goal's cell now, Spell the spell of a cast.
type UnitOrder struct {
	Order ShownOrder
	Goal  ShownGoal
	ID    uint32
	X, Y  int32
	Spell uint16
}

// UnitPhase names what the unit is doing at this moment.
type UnitPhase string

const (
	PhaseStep     UnitPhase = "step"
	PhaseTurn     UnitPhase = "turn"
	PhaseStrike   UnitPhase = "strike"
	PhaseCast     UnitPhase = "cast"
	PhaseRest     UnitPhase = "rest"
	PhaseApproach UnitPhase = "approach"
)

// UnitWait names why an order of the unit does not run now.
type UnitWait string

const (
	WaitStone   UnitWait = "stone"
	WaitPass    UnitWait = "pass"
	WaitAsleep  UnitWait = "asleep"
	WaitNoWay   UnitWait = "noway"
	WaitMana    UnitWait = "mana"
	WaitBlocked UnitWait = "blocked"
	WaitNearest UnitWait = "nearest"
	WaitFar     UnitWait = "far"
	WaitBusy    UnitWait = "busy"
	WaitReach   UnitWait = "reach"
	WaitSearch  UnitWait = "search"
	WaitGone    UnitWait = "gone"
)

// UnitReadout is what a World holds about one unit beside its drawn state.
type UnitReadout struct {
	// Orders holds the act that runs first, then what is known to follow it, in
	// that order.
	Orders []UnitOrder
	// Phase lasts Left more steps, 0 for no count.
	Phase UnitPhase
	Left  int32
	// Wait is why the unit stands or its next order waits, with its count:
	// the steps to the group pass or the tries at a closed cell.
	Wait      UnitWait
	WaitCount int32
	// Programme is the order of the unit's group, "" for none.
	Programme ShownOrder
	MapUnitID uint16
	// Group is the group whose programme the unit follows, Placed the one the
	// map put it in.
	Group, Placed uint32
	// X, Y is the logical cell; HeldX, HeldY the second one a step or a body
	// felled in a step holds; FromX, FromY the one a step leaves.
	X, Y, HeldX, HeldY, FromX, FromY int32
	Held, Stepping                   bool
	// Heading is one of eight directions, 0 north and clockwise.
	Heading      int
	Sight, Reach uint8
}

// UnitOrders appends the orders of unit id to dst, the running act first. A
// unit off the map and an unknown one have none.
func (w *World) UnitOrders(id EntityID, dst []UnitOrder) []UnitOrder {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].OffMap {
		return dst
	}
	return w.appendUnitOrders(i, dst)
}

// appendUnitOrders lists the act in hand, then what the executors take after
// it. An order no executor will take and one already listed are left out.
func (w *World) appendUnitOrders(i int, dst []UnitOrder) []UnitOrder {
	e := &w.entities[i]
	if !e.Alive() {
		return append(dst, UnitOrder{Order: ShownDown})
	}
	first := len(dst)
	add := func(o UnitOrder) {
		if !slices.Contains(dst[first:], o) {
			dst = append(dst, o)
		}
	}
	s, p := w.orderState(e), e.PendingOrder
	var book bookCast
	if s.book != castNone {
		book = w.bookCasts[s.bookAt]
	}
	// A retained cast order comes again before the caster strikes or walks on.
	retained := s.booked() && book.Retained
	striking := s.strike && e.HasAttackTarget
	ordered := w.castShown(ShownCast, book.order())

	switch {
	case s.charging() || s.book == castRecovering:
		add(w.castShown(ShownCast, book.flight()))
	case s.scrollBegun():
		add(w.scrollShown(s.scrollAt))
	case striking:
		add(w.attackShown(e.AttackTarget, e.AttackTargetKind))
	}
	if p.IsCastRow() && p.RowAdmitted {
		add(w.pendingShown(p))
	}
	if retained {
		add(ordered)
	}
	if s.scrollPending() {
		add(w.scrollShown(s.scrollAt))
	}
	use, using := w.structureUseIndex(e.ID)
	if e.HasAttackTarget && !striking && !retained && !s.scrollPending() && p.Kind == PendingNone && !e.HasTarget && !using && !w.idledPick(i) {
		add(w.attackShown(e.AttackTarget, e.AttackTargetKind))
	}
	if e.HasPendingAttackTarget && !retained && e.PendingAttackRow != QueuedIdles {
		add(w.attackShown(e.PendingAttackTarget, e.PendingAttackTargetKind))
	}
	// The scroll's marker is its record's; the release marker orders nothing.
	if p.Kind != PendingNone && p.Kind != PendingRelease && !(p.Kind == PendingScroll && s.scrollPending()) {
		add(w.pendingShown(p))
	}
	if k, ok := w.queuedScrollIndex(e.ID); ok {
		add(w.scrollShown(k))
	}
	if using {
		add(w.structureShown(ShownUse, w.structureUses[use].Structure))
	}

	// The walk of an approach, a pick-up or a standing state is a part of it,
	// and one to the unit's own cell behind a strike only ends the strike.
	patrols := e.ActorState == actorStatePatrol
	escorts := (e.ActorState == actorStateDefend || e.ActorState == actorStateFollow) && e.HasEscortTarget
	retreats := e.ActorState == actorStateRetreat
	if e.HasTarget && !patrols && !escorts && !retreats && !using && !s.approaching() && s.scroll != scrollReserved &&
		p.Kind != PendingPickup && !(striking && e.TargetX == e.X && e.TargetY == e.Y) {
		to := w.askedCell(e)
		add(UnitOrder{Order: ShownWalk, Goal: GoalCell, X: to.x, Y: to.y})
	}
	if s.refused() && !w.refusedCastEnded(i, book) {
		add(ordered)
	}
	switch {
	case patrols:
		w.addPatrol(i, add)
	case escorts:
		o := ShownDefend
		if e.ActorState == actorStateFollow {
			o = ShownFollow
		}
		add(w.unitShown(o, e.EscortTarget))
	case retreats && p.Kind == PendingNone:
		if e.HasTarget {
			add(UnitOrder{Order: ShownRetreat, Goal: GoalCell, X: e.TargetX, Y: e.TargetY})
		}
		if e.Retreat.Pending {
			add(UnitOrder{Order: ShownRetreat, Goal: GoalCell, X: e.Retreat.X, Y: e.Retreat.Y})
		}
		if !e.HasTarget && !e.Retreat.Pending {
			add(UnitOrder{Order: ShownRetreat})
		}
	case e.ActorState == actorStateSupport:
		add(UnitOrder{Order: ShownSupport})
	}
	if len(dst) == first || len(dst) == first+1 && striking && p.Kind == PendingRelease {
		add(UnitOrder{Order: ShownStand})
	}
	return dst
}

// askedCell is the cell the walk of e was ordered to; the walk itself may end
// at a nearer one (SavedActorOrder.settled).
func (w *World) askedCell(e *Entity) cell {
	if o := w.savedOrder(e.ID); o != nil && o.settled != 0 && o.walkCell() == (cell{x: e.TargetX, y: e.TargetY}) {
		return unpackCell(binary.LittleEndian.Uint16(o.Raw[10:]))
	}
	return cell{x: e.TargetX, y: e.TargetY}
}

// addPatrol gives the nodes in the order the unit walks them: the executor
// looks its cursor up by cell, so a repeated cell leads on from its first place
// in the ring. A cursor off the ring is walked to and stood on.
func (w *World) addPatrol(i int, add func(UnitOrder)) {
	e, o := &w.entities[i], w.savedOrder(w.entities[i].ID)
	to := func(order ShownOrder, c cell) {
		add(UnitOrder{Order: order, Goal: GoalCell, X: c.x, Y: c.y})
	}
	r := entityPatrolRing(e)
	if o != nil && !w.nativePatrol(i) {
		if g := w.savedGroupFor(e.ID); g != nil && g.AI[0x20] == orderRoam && len(o.Patrol) == 0 {
			to(ShownRoam, unpackCell(binary.LittleEndian.Uint16(g.AI[10:])))
			return
		}
		r = blockPatrolRing(o)
		if r.at < 0 {
			if c := unpackCell(binary.LittleEndian.Uint16(o.Raw[2:])); c != cellOf(e) && !w.patrolCursorLost(o) {
				to(ShownPatrol, c)
			} else {
				add(UnitOrder{Order: ShownPatrol})
			}
			return
		}
	}
	at := r.at
	if r.onNode(cellOf(e)) {
		at = r.next()
	}
	for range r.nodes {
		at = slices.Index(r.nodes, r.nodes[at])
		to(ShownPatrol, r.nodes[at])
		at = (at + 1) % len(r.nodes)
	}
}

func (w *World) unitShown(o ShownOrder, id EntityID) UnitOrder {
	out := UnitOrder{Order: o, Goal: GoalUnit, ID: uint32(id)}
	if t := indexOfEntity(w.entities, id); t >= 0 {
		out.X, out.Y = w.entities[t].X, w.entities[t].Y
		return out
	}
	return UnitOrder{Order: o}
}

func (w *World) structureShown(o ShownOrder, id StructureID) UnitOrder {
	if t := indexOfStructure(w.structures, id); t >= 0 {
		return UnitOrder{Order: o, Goal: GoalStructure, ID: uint32(id), X: w.structures[t].Col, Y: w.structures[t].Row}
	}
	return UnitOrder{Order: o}
}

func (w *World) attackShown(id EntityID, kind AttackTargetKind) UnitOrder {
	if kind == AttackTargetStructure {
		return w.structureShown(ShownAttack, StructureID(id))
	}
	return w.unitShown(ShownAttack, id)
}

func (w *World) castShown(o ShownOrder, c ActorCast) UnitOrder {
	out := UnitOrder{Order: o, Goal: GoalCell, X: c.X, Y: c.Y}
	if !c.AtCell {
		out = w.unitShown(o, c.Target)
	}
	out.Spell = c.Spell
	return out
}

func (w *World) scrollShown(k int) UnitOrder {
	c := &w.scrollCasts[k]
	spell, _, _ := itemCastSpell(c.Item)
	return w.castShown(ShownScroll, OrderCast(c.Target, c.X, c.Y, uint16(spell), c.AtCell))
}

func (w *World) pendingShown(p PendingOrder) UnitOrder {
	if p.IsCastRow() {
		return w.castShown(ShownCast, OrderCast(p.Target, p.X, p.Y, p.Spell, p.Kind == PendingCellCast))
	}
	switch p.Kind {
	case PendingPickup:
		return UnitOrder{Order: ShownPickup, Goal: GoalCell, X: p.X, Y: p.Y}
	case PendingPickupComplete:
		return UnitOrder{Order: ShownPickup}
	case PendingCollect:
		// Its cell is the last sack's; the next one is not chosen yet.
		return UnitOrder{Order: ShownCollect}
	case PendingScroll:
		return UnitOrder{Order: ShownScroll}
	}
	return UnitOrder{Order: ShownStand}
}

// CommandOrder is the order a command gives its unit; ok is false for a
// command that orders none, as an item moved in the pack.
func (w *World) CommandOrder(c Command) (o UnitOrder, ok bool) {
	id := EntityID(uint32(c.X))
	toCell := func(o ShownOrder) (UnitOrder, bool) {
		return UnitOrder{Order: o, Goal: GoalCell, X: c.X, Y: c.Y}, true
	}
	switch c.Kind {
	case KindMoveTo, KindGroupMoveTo:
		return toCell(ShownWalk)
	case KindGroupSwarmTo:
		return toCell(ShownMarch)
	case KindGroupPatrolTo:
		return toCell(ShownPatrol)
	case KindPickUp:
		return toCell(ShownPickup)
	case KindPickUpUnderfoot:
		return UnitOrder{Order: ShownPickup}, true
	case KindAttack:
		return w.unitShown(ShownAttack, id), true
	case KindAttackStructure:
		return w.structureShown(ShownAttack, StructureID(id)), true
	case KindUseStructure:
		return w.structureShown(ShownUse, StructureID(id)), true
	case KindGroupDefend:
		return w.unitShown(ShownDefend, id), true
	case KindCast:
		return w.castShown(ShownCast, OrderCast(id, 0, 0, uint16(c.Y), false)), true
	case KindCastAt:
		return w.castShown(ShownCast, OrderCast(0, c.X, c.Y, c.Spell, true)), true
	case KindUseScroll, KindUseScrollAt:
		return w.castShown(ShownScroll, OrderCast(id, c.X, c.Y, 0, c.Kind == KindUseScrollAt)), true
	case KindGroupRetreat:
		return UnitOrder{Order: ShownRetreat}, true
	case KindGroupStance:
		if o := programmeShown(uint8(c.X)); o != "" {
			return UnitOrder{Order: o}, true
		}
	}
	return UnitOrder{}, false
}

// programmeShown is a group's programme byte as an order.
func programmeShown(order uint8) ShownOrder {
	switch order {
	case orderGuard:
		return ShownGuard
	case orderSwarm, orderSwarm2:
		return ShownMarch
	case orderStandGround:
		return ShownHold
	case orderMove:
		return ShownWalk
	case orderRoam:
		return ShownRoam
	case programmeSupport:
		return ShownSupport
	}
	return ""
}

// UnitReadout reads unit id.
func (w *World) UnitReadout(id EntityID) (UnitReadout, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return UnitReadout{}, false
	}
	e := &w.entities[i]
	r := UnitReadout{Orders: w.UnitOrders(id, nil), MapUnitID: e.MapUnitID, Group: effectiveGroup(e), Placed: e.Group, X: e.X, Y: e.Y,
		Heading: FacingDir(e.Facing), Sight: e.ScanRange, Reach: e.Reach}
	if c, ok := e.heldCell(); ok {
		r.Held, r.HeldX, r.HeldY = true, c.x, c.y
		r.Stepping, r.FromX, r.FromY = e.stepping(), int32(e.Stride.FromX), int32(e.Stride.FromY)
	} else if x, y, ok := w.LoadedStepEnd(id); ok && (cell{x: int32(x), y: int32(y)}) != cellOf(e) {
		r.Held, r.HeldX, r.HeldY = true, int32(x), int32(y)
		r.Stepping, r.FromX, r.FromY = true, e.X, e.Y
	}
	// A group keeps the walk after it arrived, so a walk shows as its units' own
	// orders alone.
	if g := w.savedGroupFor(id); g != nil && g.AI[0x20] != orderMove {
		r.Programme = programmeShown(w.savedRoute(g))
	}
	if e.Alive() && !e.OffMap {
		r.Phase, r.Left = w.unitPhase(i)
		r.Wait, r.WaitCount = w.unitWait(i, r)
	}
	return r, true
}

func (w *World) unitPhase(i int) (UnitPhase, int32) {
	e := &w.entities[i]
	switch s := w.orderState(e); {
	case s.charging():
		return PhaseCast, int32(w.bookCasts[s.bookAt].Remaining)
	case s.book == castRecovering:
		return PhaseRest, int32(w.bookCasts[s.bookAt].Remaining)
	case s.wait:
		return PhaseRest, int32(e.CastWait)
	case s.scrollBegun():
		return PhaseCast, int32(w.scrollCasts[s.scrollAt].Remaining)
	case e.AttackPhase == AttackCharging:
		return PhaseStrike, e.AttackCountdown
	case e.AttackPhase == AttackCasting:
		return PhaseCast, e.AttackCountdown
	case s.strike:
		return PhaseRest, e.AttackCountdown
	case e.Transit != 0:
		return PhaseStep, int32(e.Transit)
	case w.savedStepActive(e.ID):
		return PhaseStep, 0
	case e.TurnRemaining != 0 || s.step: // a loaded turn has no count
		return PhaseTurn, int32(e.TurnRemaining)
	case s.approaching() && !w.castStands(i):
		return PhaseApproach, 0
	}
	return "", 0
}

// unitWait is the first reason, the strongest one before, that holds an order
// of unit i. A cause the World does not hold is not guessed.
func (w *World) unitWait(i int, r UnitReadout) (UnitWait, int32) {
	e, p := &w.entities[i], w.entities[i].PendingOrder
	lead := r.Orders[0].Order
	still := r.Phase == "" || r.Phase == PhaseApproach
	switch {
	case w.stoneHeld(i):
		return WaitStone, 0
	case p.Stored && w.groupSleeps(i):
		return WaitAsleep, 0
	case p.Stored:
		return WaitPass, w.stepsToGroupPass()
	case still && p.Kind == PendingCollect:
		return WaitSearch, w.stepsToGroupPass()
	case still && p.Kind == PendingPickup && e.X == p.X && e.Y == p.Y && !w.sackAt(p.X, p.Y):
		return WaitGone, w.stepsToGroupPass()
	case r.Phase == PhaseStep && e.HasTarget && w.askedCell(e) != (cell{x: e.TargetX, y: e.TargetY}):
		return WaitNearest, 0
	case r.Phase == PhaseStep || r.Phase == PhaseTurn:
		if p.Kind != PendingNone && p.Kind != PendingPickup || e.HasPendingAttackTarget {
			return WaitBusy, 0
		}
		return "", 0
	case !still:
		if len(r.Orders) > 1 {
			return WaitBusy, 0
		}
		return "", 0
	}
	s := w.orderState(e)
	switch {
	case lead == ShownStand && w.walkRefused(e):
		return WaitNoWay, 0
	case lead == ShownStand:
		return "", 0
	case lead == ShownAttack && w.strikeWithheld(i):
		return WaitReach, 0
	case lead == ShownAttack && e.PursuitIdle:
		// A guard between two blows holds its victim the same way.
		if g := w.savedGroupFor(e.ID); g != nil && w.game.groupRoute.runsRecentBlow(g.AI[0x20]) {
			return "", 0
		}
		return WaitNoWay, 0
	case lead == ShownCast && s.refused():
		return WaitNoWay, 0
	case w.groupSleeps(i):
		return WaitAsleep, 0
	case s.book == castWaiting:
		c := &w.bookCasts[s.bookAt]
		if rule, ok := w.bookSpell(*e, uint32(c.Spell)); ok && int64(rule.ManaCost) > int64(e.Mana) {
			return WaitMana, 0
		}
	case e.HasTarget && e.Stall != 0:
		return WaitBlocked, int32(e.Stall)
	case lead == ShownAttack && e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && len(w.routes[i]) == 0 && !w.victimInReach(*e):
		return WaitFar, 0
	case e.HasTarget && w.askedCell(e) != (cell{x: e.TargetX, y: e.TargetY}):
		return WaitNearest, 0
	}
	return "", 0
}

// walkRefused reports a unit whose last walk a refusal ended short of the cell
// it was ordered to.
func (w *World) walkRefused(e *Entity) bool {
	o := w.savedOrder(e.ID)
	return o != nil && o.stoodDown && unpackCell(binary.LittleEndian.Uint16(o.Raw[10:])) != (cell{x: e.X, y: e.Y})
}

// stepsToGroupPass is the number of steps to the one that reads the stored
// orders, 1 for the next step.
func (w *World) stepsToGroupPass() int32 {
	phase := tickClocks[w.game.tickClock].phase(w)
	return (scriptPassPhase-phase+scriptCycle)%scriptCycle + 1
}

// SackContents is the count of things and the gold of the sack on a cell.
func (w *World) SackContents(x, y int32) (items int, gold int64, ok bool) {
	i := w.savedGroundIndex(x, y)
	if i < 0 {
		return 0, 0, false
	}
	s := &w.sacks[i]
	return max(len(s.ItemInstances), len(s.Items)), s.Gold, true
}

// TriggerReadout is what a World holds about one trigger of its program.
type TriggerReadout struct {
	// Once is a trigger that fires one time. Fired is one that has fired; of
	// a trigger that fires each time, one whose last pass fired it. Skipped is
	// one no pass runs.
	Once, Fired, Skipped bool
}

// TriggerReadout reads trigger t of the World's program.
func (w *World) TriggerReadout(t ScriptTrigger) TriggerReadout {
	return TriggerReadout{Once: t.Once, Fired: w.ScriptLatched(t.Latch), Skipped: t.Inert || w.savedTriggerBlocked(t)}
}
