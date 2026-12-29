package sim

import (
	"encoding/binary"
	"fmt"
)

func savedActorStateSupported(state uint32) bool {
	return state == 0 || state == 1 || state == 3 || state == 0xa || state == 0xb || state == 0xc
}

// savedActorOrderSupported reports a saved order state the engine continues.
// A raw original Retreat state 0x16 is admitted in both games as a Retreat
// with its saved command block values (R2-ENGINE-2874).
func (w *World) savedActorOrderSupported(o SavedActorOrder) bool {
	return savedActorStateSupported(o.State) || o.State == 8 || o.State == 0x11 || o.State == 0x16
}

// savedRawRetreatIssue is why a raw state 0x16 order is not admitted, or "".
func (w *World) savedRawRetreatIssue(i int, o SavedActorOrder) string {
	if o.RepairStage != 0 {
		return fmt.Sprintf("actor %d retreat repair skipped by source stage %d", o.Entity, o.RepairStage)
	}
	if w.entities[i].Owner == 0 {
		return fmt.Sprintf("actor %d retreat lacks an owning player", o.Entity)
	}
	if o.Raw[9] > 4 {
		return fmt.Sprintf("actor %d retreat progress %d continuation unsupported", o.Entity, o.Raw[9])
	}
	return ""
}

func savedEscortBindingValid(o SavedActorOrder, entities []Entity, dead []originalDeadRecord) bool {
	key := binary.LittleEndian.Uint32(o.Raw[0x10:])
	i := indexOfEntity(entities, o.EscortTarget)
	if key == 0 || i < 0 || o.EscortTarget == o.Entity {
		return false
	}
	// Already-admitted late corpses have a separate source record. Their
	// current presence and exact identity matter, not MapUnitID or stage of
	// the target. The repairing actor's stage is checked by the caller.
	matches := map[EntityID]bool{}
	for _, e := range entities {
		s := e.SourceBinding
		if s.ActorClass() >= 1 && s.ActorClass() <= 3 && s.Identity == key {
			matches[e.ID] = true
		}
	}
	for _, d := range dead {
		if d.Source.Identity == key && d.Source.Class >= 1 && d.Source.Class <= 3 && indexOfEntity(entities, d.ID) >= 0 {
			matches[d.ID] = true
		}
	}
	return len(matches) == 1 && matches[o.EscortTarget]
}

// constructMissingOrders gives a member of an older engine's registry, or of
// a second-game registry, the order the stance setter builds
// (constructedOrder) when its Group's order needs one: an older engine SAV
// carries no member order, the second game's actor reader yields none,
// and LOAD keeps the state word its file holds until the Group
// first decides.
func (w *World) constructMissingOrders(g *SavedGroup, members []int) {
	if !w.buildsMissingOrders(g) {
		return
	}
	for _, i := range members {
		w.constructMissingOrder(i)
	}
}

// buildsMissingOrders reports whether g's order needs a member order that
// constructMissingOrders builds.
func (w *World) buildsMissingOrders(g *SavedGroup) bool {
	order := w.savedRoute(g)
	return (w.savedGroups.native || w.game.groupRoute.constructsForOlderRegistry) && (order == 0 || order == 1 || order == 4 || order == 5 || order == 0x11)
}

// constructMissingOrder gives member i of a Group that buildsMissingOrders
// the stance setter's order when it holds none and a Player owns it, and
// answers the member's order.
func (w *World) constructMissingOrder(i int) *SavedActorOrder {
	e := w.entities[i]
	if o := w.savedOrder(e.ID); o != nil || e.Owner == 0 {
		return o
	}
	state := w.constructedState(e)
	// The Move and Swarm setters store state 1 (AI-648, R2-ENGINE-2310). At
	// 0xc a LOAD would read the walk as one a refusal has stood down.
	if e.Alive() && state == uint32(actorStateAcquire) && w.walksAtStateOne(i) {
		state = 1
	}
	w.savedGroups.Orders = append(w.savedGroups.Orders, constructedOrder(e, state))
	return &w.savedGroups.Orders[len(w.savedGroups.Orders)-1]
}

// constructedState is the order code the stance setter gives a member.
func (w *World) constructedState(e Entity) uint32 {
	if w.HumanOwner(e.Owner) {
		return uint32(actorStateAcquire)
	}
	return uint32(actorStateGuard)
}

// This is an operation admission check, not a whole-file LOAD refusal. In
// particular absent order payloads on dead members do not invent live state.
func (w *World) savedPrimaryIssue(g *SavedGroup) string {
	if !w.groupAwake(g) {
		return ""
	}
	members, complete := w.savedLiving(g)
	if !complete {
		return "primary dispatch has unmaterialized members"
	}
	order := w.savedRoute(g)
	if order == orderSwarm && (int32(g.AI[10]) >= w.bounds.Width || int32(g.AI[11]) >= w.bounds.Height) {
		return "Swarm destination is outside map"
	}
	needsOrder := order == 0 || order == 1 || order == 4 || order == 5 || order == 0x11
	for _, i := range members {
		o := w.savedOrder(w.entities[i].ID)
		if needsOrder && o == nil {
			return fmt.Sprintf("actor %d has no order payload for order %d", w.entities[i].ID, order)
		}
		if o == nil {
			continue
		}
		if order == 1 || order == 0 && (o.State == 0xb || o.State == 0xa && binary.LittleEndian.Uint32(o.Raw[4:]) == 0) {
			if int32(o.Raw[0]) >= w.bounds.Width || int32(o.Raw[1]) >= w.bounds.Height {
				return fmt.Sprintf("actor %d guard post is outside map", o.Entity)
			}
		}
		if order == 0 && !w.savedActorOrderSupported(*o) {
			return fmt.Sprintf("actor %d state %d continuation unsupported", o.Entity, o.State)
		}
		if order == 0 && o.State == 0x16 && !o.Authored {
			if issue := w.savedRawRetreatIssue(i, *o); issue != "" {
				return issue
			}
		}
		if order == 0 && o.State == 3 && !o.Authored {
			if o.RepairStage != 0 {
				return fmt.Sprintf("actor %d engagement repair skipped by source stage %d", o.Entity, o.RepairStage)
			}
			if _, ok := w.savedEngagementTarget(*o); !ok {
				return fmt.Sprintf("actor %d engagement source-key has no distinct materialized target", o.Entity)
			}
		}
		if order == 0 && (o.State == 8 || o.State == 0x11) {
			e := w.entities[i]
			if !o.Authored && o.RepairStage != 0 {
				return fmt.Sprintf("actor %d escort repair skipped by source stage %d", o.Entity, o.RepairStage)
			}
			if !o.Authored && (!o.EscortBound || !savedEscortBindingValid(*o, w.entities, w.originalDead)) {
				return fmt.Sprintf("actor %d escort source-key has no validated materialized target", o.Entity)
			}
			if o.Authored && (!e.HasEscortTarget || indexOfEntity(w.entities, e.EscortTarget) < 0 || e.EscortTarget == e.ID) {
				return fmt.Sprintf("actor %d has no validated native escort target", o.Entity)
			}
		}
		if order == 0 && o.State == 0xa && w.patrolCursorLost(o) {
			return fmt.Sprintf("actor %d patrol cursor is absent from ring and map", o.Entity)
		}
		if order == 4 || order == 5 || order == 0x11 || order == 0 && o.State == 1 {
			if int32(o.Raw[10]) >= w.bounds.Width || int32(o.Raw[11]) >= w.bounds.Height {
				return fmt.Sprintf("actor %d destination is outside map", o.Entity)
			}
		}
		if order == 0 && o.State == 0xa {
			for _, cell := range o.Patrol {
				if int32(cell&255) >= w.bounds.Width || int32(cell>>8) >= w.bounds.Height {
					return fmt.Sprintf("actor %d patrol cell is outside map", o.Entity)
				}
			}
		}
	}
	if order == 0x11 && w.savedRoamReroll(g, members) && len(w.savedRoamCells(g)) == 0 {
		return "Roam has no admissible 20-cell step"
	}
	return ""
}

func (w *World) savedAcquire(i int, o *SavedActorOrder) {
	w.acquireStanding(i)
	if o == nil {
		return
	}
	e := w.entities[i]
	switch {
	case w.engageRefused(i, true) && w.orderRow(e) == QueuedIdles:
		o.Raw[8] = 0
	case e.HasAttackTarget && e.PendingOrder.Kind != PendingRelease:
		o.Raw[8] = 5
		*o = w.ProjectActorAcquireOrder(e, *o)
	// A player's unit with nothing to attack holds no prepared order
	// (AI-349, R2-ENGINE-1200).
	case w.playerControlledUnit(e):
		o.Raw[8] = 0
	default:
		o.Raw[8] = 0xb
	}
}

// Guard's spatial query is around the POST, not the current actor cell.
// The native entity traversal/engage/scoring policies remain the build's
// existing deterministic substitutes for original actor-list chronology.
func (w *World) savedGuard(i int, o *SavedActorOrder) {
	e := &w.entities[i]
	if binary.LittleEndian.Uint16(o.Raw[:]) == 0 {
		binary.LittleEndian.PutUint16(o.Raw[:], uint16(e.X)|uint16(e.Y)<<8)
	}
	e.PostX, e.PostY = int32(o.Raw[0]), int32(o.Raw[1])
	switch w.guardDecide(i) {
	case guardEngaged:
		o.Raw[8] = 5
	case guardReturn:
		o.setDestination(binary.LittleEndian.Uint16(o.Raw[:]))
		w.savedMove(i, o)
	case guardAcquire:
		w.savedAcquire(i, o)
	}
}

// AI-MOVE-023's group arm has its own arrival/acquire latch. The actor-state
// move and Patrol's issue-move do not run this group-level latch protocol.
func (w *World) savedGroupMove(id uint32, i int, o *SavedActorOrder) {
	e := w.entities[i]
	// An order that was never sent anywhere holds the constructor's zero
	// destination (SAV-1220); the member acquires where it stands rather than
	// walking to cell (0, 0).
	if o.Raw[10] == 0 && o.Raw[11] == 0 {
		w.savedAcquire(i, o)
		return
	}
	if cellOf(&e) == o.walkCell() && e.Transit == 0 && w.restsOnCell(e) && binary.LittleEndian.Uint32(o.Raw[0x50:]) == 0 {
		w.stopWalkOrder(i, true)
	} else {
		w.claimLatch(i, o)
	}
	if binary.LittleEndian.Uint32(o.Raw[0x50:]) != 0 {
		w.savedAcquire(i, o)
		return
	}
	// The arm re-issues the move to every unlatched member (AI-649). A cast, or
	// the second game's pick-up, stands in a Move Group, so its own walk goes
	// on (AI-1223). The last step of a walk has
	// no target left; the next pass sends a member it leaves short.
	last := e.Transit != 0 && !e.HasTarget && !e.HasAttackTarget
	if last || e.PendingOrder.Kind != PendingNone || w.orderStateAt(i).approaching() {
		return
	}
	if w.besideHeldGoal(id, i, o) {
		w.savedAcquire(i, o)
		return
	}
	w.savedMove(i, o)
}

// besideHeldGoal reports that a computer's Move member stands next to the cell
// its order and its Group's both name while that cell is closed to it, in a
// game whose arm then plans in the same pass. The member is not latched and
// the order keeps the cell, so the first pass that finds it open sends the
// member on to it (R2-ENGINE-5463, R2-ENGINE-6292).
func (w *World) besideHeldGoal(id uint32, i int, o *SavedActorOrder) bool {
	e := &w.entities[i]
	if !w.game.groupRoute.plansBesideGoal || !w.computerControlledUnit(*e) || e.Transit != 0 || !w.restsOnCell(*e) {
		return false
	}
	if g := w.savedGroupByID(id); g == nil || g.AI[10] != o.Raw[10] || g.AI[11] != o.Raw[11] {
		return false
	}
	return w.besideClosedCell(nil, i, unpackCell(binary.LittleEndian.Uint16(o.Raw[10:])))
}

func (w *World) savedRoamReroll(g *SavedGroup, members []int) bool {
	var far int64
	dst := cell{x: int32(g.AI[10]), y: int32(g.AI[11])}
	for _, i := range members {
		if d := cellOf(&w.entities[i]).chebyshevTo(dst); d > far {
			far = d
		}
	}
	return far < 10 || g.AI[0x15] > 50
}

var savedRoamDirections = [8]cell{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

func (w *World) savedRoamCells(g *SavedGroup) []cell {
	var out []cell
	for _, d := range savedRoamDirections {
		c := cell{x: int32(g.AI[10]) + 20*d.x, y: int32(g.AI[11]) + 20*d.y}
		if c.x >= 8 && c.y >= 8 && c.x <= w.bounds.Width-9 && c.y <= w.bounds.Height-9 {
			out = append(out, c)
		}
	}
	return out
}

func (w *World) savedRoam(g *SavedGroup, members []int) {
	dst, counter, ok := w.rollRoamCell(cell{int32(g.AI[10]), int32(g.AI[11])}, members, g.AI[0x15])
	if ok {
		setGroupWords(w, g, members, rowRoamStep, groupValues{commanded: dst, roam: counter})
	}
	// Swarm2 evaluation follows; its Move fallback reads actor destinations.
}

// endDrawnCast is the idle order the pass writes over a computer's member with
// no victim: the cast he drew ends as begun and is not repeated (AI-763,
// R2-ENGINE-7516). An escort's Heal and a repeating order are no draws of a
// victim and stay.
func (w *World) endDrawnCast(i int) {
	e := &w.entities[i]
	if s := w.orderState(e); s.book != castNone && !w.bookCasts[s.bookAt].Repeats && !escortState(e.ActorState) {
		w.endRetainedCast(i)
	}
}

func (w *World) savedDecision(g *SavedGroup, order uint8, obs *castObs) {
	members, complete := w.savedLiving(g)
	guard := order == orderGuard
	if !complete || len(members) == 0 && !guard {
		return
	}
	if guard {
		w.guardGeometry(g)
	}
	if len(members) == 0 {
		w.guardLatch(g)
		return
	}
	ag := aiGroup{group: g.ID, owner: w.entities[members[0]].Owner, members: members}
	cands := w.clipCircle(order, w.storedCircle(g), w.candidates(ag))
	if guard {
		// The latch block follows the clip; Guard's scoring draws nothing, so
		// its draw precedes every engage as AI-741 orders them.
		w.guardLatch(g)
	}
	cands = w.withEngagedFoes(ag.owner, members, order, cands)
	id := g.ID
	roam := g.AI[0x20] == 0x11
	stamps := w.game.groupRoute.runsStampWindow(g.AI[0x20])
	recent := w.game.groupRoute.runsRecentBlow(g.AI[0x20])
	pick := func(i int) int {
		if uint8(len(cands)) == 0 {
			return -1
		}
		return w.chooseTarget(i, cands, order, targetGroupScore)
	}
	w.walkSavedMembers(g, func(i int) {
		defer w.computerSupportArm(i)
		if _, using := w.structureUseIndex(w.entities[i].ID); using {
			return
		}
		o := w.savedOrder(w.entities[i].ID)
		if e := &w.entities[i]; !e.Alive() && !e.OffMap && !terminalRegistryActor(e) {
			// The arm tests no health: a computer's dying member with no
			// victim takes the idle order too, and never acts on it (AI-332,
			// R2-ENGINE-1696).
			if o != nil && order == orderSwarm2 && uint8(len(cands)) != 0 && w.computerControlledUnit(*e) &&
				pick(i) < 0 {
				o.Raw[8] = 0xb
			}
			return
		}
		if !w.entities[i].Alive() || w.entities[i].OffMap || w.stoneCursed(i) {
			return
		}
		// The stance decision leaves a victim a player's attack order named
		// alone, and takes a unit whose ordered victim is gone back at guard.
		ordered := &w.entities[i]
		if w.holdsOrderedVictim(*ordered) || w.holdsOrderedStructure(*ordered) {
			return
		}
		if w.HumanOwner(ordered.Owner) && ordered.ActorState == actorStateEngage && !ordered.HasAttackTarget {
			ordered.ActorState = actorStateGuard
			if o != nil {
				o.State = uint32(actorStateGuard)
			}
		}
		if order == orderMove || order == orderSwarm2 && len(cands) == 0 {
			w.savedGroupMove(id, i, o)
			return
		}
		human := w.playerControlledUnit(w.entities[i])
		if guard && stamps && o != nil && w.strikeWindow(i, o) {
			// Guard B's cases 1 and 2 precede the target case (R2-ENGINE-844).
			w.holdStrikeWindow(i, o, human)
			return
		}
		at := -1
		if uint8(len(members)) != 0 {
			at = pick(i)
		}
		if order == orderSwarm2 && w.waitsForMana(i) {
			// He waits while the list holds an enemy, and the order keeps his
			// cell for the pass that sees none.
			if w.entities[i].PendingOrder.Kind == PendingNone && !w.orderStateAt(i).approaching() {
				w.standDown(i)
			}
			if o != nil {
				o.Raw[8] = 0
			}
			return
		}
		if at >= 0 && w.engageRefused(i, false) {
			// The refused engage is the standing acquisition: with nobody in
			// reach the walk ends, and the mage heals or holds no order
			// (AI-GUARD-007, AI-886, AI-349).
			w.savedAcquire(i, o)
			if e := w.entities[i]; !e.HasAttackTarget && w.healArmRules(e) {
				w.idleHealArm(i)
			}
		} else if at >= 0 {
			w.dropWaitingHeal(i)
			w.orderAttack(i, w.entities[at].ID)
			if o != nil {
				o.Raw[8] = 5
			}
		} else if e := &w.entities[i]; order == orderSwarm && (!arrived(*e) || !w.standsOnOrder(i, order, w.savedGroupByID(id), o)) {
			current := w.savedGroupByID(id)
			x, y := int32(current.AI[10]), int32(current.AI[11])
			w.cancelTurnForTargetChange(i, x, y)
			w.clearOrder(i)
			if escortState(e.ActorState) {
				w.clearEscort(i)
			}
			e.clearAttackBetweenCycles()
			e.TargetX, e.TargetY, e.HasTarget = x, y, true
			w.syncSavedDestination(i)
		} else if order == orderSwarm && !human {
			// On its cell with nothing assigned the order byte is idle (AI-910).
			w.releaseAttack(i)
			w.endDrawnCast(i)
			if o != nil {
				o.Raw[8] = 0xb
			}
		} else if human && (order == orderStandGround || order == orderSwarm2) && e.HasTarget && !e.HasAttackTarget && w.healArmRules(*e) && w.idleHealArm(i) {
			// The heal arm reads no walk (AI-383): the Heal replaces it.
			if o != nil {
				o.Raw[8] = 0
			}
		} else if human && order == orderSwarm2 && w.marchesOn(i) {
			// Foes in sight, none of them his to strike: he stands, and the
			// order keeps his cell for the pass that sees nothing
			// (AI-SWARM2GATE-107, AI-1113, R2-ENGINE-1420).
			w.standDown(i)
			if o != nil {
				o.Raw[8] = 0
			}
		} else if human && !underCommand(*e) && (order == orderStandGround || w.healArmRules(*e) && w.standsOnOrder(i, order, w.savedGroupByID(id), o)) {
			// A participant's member takes the one heal arm, else the pending
			// order 0, not the idle turn (AI-349, AI-353, AI-1113, AI-1294);
			// order 3 stands it, the others store nothing more. The word stays
			// 0 under a heal: the cast's own writer projects it.
			if !(w.healArmRules(w.entities[i]) && w.idleHealArm(i)) && order == orderStandGround {
				w.standDown(i)
			}
			if o != nil {
				o.Raw[8] = 0
			}
		} else if order != orderSwarm {
			// Release is keyed to the member's actual owner, not a containing
			// Player or the possibly null/discordant saved Group owner lookup.
			if !human {
				w.releaseAttack(i)
				w.endDrawnCast(i)
			}
			if o != nil {
				o.Raw[8] = 0xb
			}
			if order == orderGuard && o != nil {
				e := &w.entities[i]
				e.PostX, e.PostY = int32(o.Raw[0]), int32(o.Raw[1])
				if recent && w.strikeRecent(i, o) {
					w.walkToCell(i, int32(o.Strike.Away&0xff), int32(o.Strike.Away>>8), false)
				} else {
					w.walkHome([]int{i})
				}
				if e.HasTarget {
					w.syncSavedDestination(i)
				} else if !e.HasAttackTarget && e.X == e.PostX && e.Y == e.PostY && !w.standsOnOrder(i, order, nil, o) {
					// The last step to the post still runs, and the order
					// stays the walk until its centre (AI-776).
					o.setDestination(packedCell(e.PostX, e.PostY))
					o.Raw[8] = 1
				}
			}
		}
	})
	if roam {
		setGroupWords(w, w.savedGroupByID(id), members, rowRoamCount, groupValues{})
	}
}

// marchesOn reports a member on the walk of its Group's order alone: no
// victim, no pick-up or other pending order, no cast on its way.
func (w *World) marchesOn(i int) bool {
	e := &w.entities[i]
	return e.HasTarget && !e.HasAttackTarget && e.PendingOrder.Kind == PendingNone && !w.orderStateAt(i).approaching()
}

// standsOnOrder reports a member on the cell its Group's order keeps it at:
// the centre of the post's cell under Guard, the order's cell under Swarm
// (AI-520, AI-776, AI-1294, R2-ENGINE-1420). The other orders name no cell.
func (w *World) standsOnOrder(i int, order uint8, g *SavedGroup, o *SavedActorOrder) bool {
	e := &w.entities[i]
	switch order {
	case orderGuard:
		return o != nil && e.X == int32(o.Raw[0]) && e.Y == int32(o.Raw[1]) && e.Transit == 0 && !w.savedStepActive(e.ID)
	case orderSwarm:
		return e.X == int32(g.AI[10]) && e.Y == int32(g.AI[11])
	}
	return true
}

// guardGeometry is live Guard's first act (AI-739, AI-RADFREEZE-075): over
// every member the Group's list holds, the whole-cell mean at +0x24 and its
// cell at +0x28, then the widest spread, sight and sum at +0x2a..+0x2c. The
// walk has no living test, and a dying member stays in the list until its
// teardown (TRIG-REAP-017). A zero low-byte count leaves the old geometry.
func (w *World) guardGeometry(g *SavedGroup) {
	var members []int
	for _, m := range g.Members {
		if i := indexOfEntity(w.entities, m.Entity); i >= 0 {
			members = append(members, i)
		}
	}
	setGroupWords(w, g, members, rowLiveGeometry, groupValues{})
}

// guardLatch is live Guard's latch block (AI-741, AI-GUARD-021), the
// setter's radiusLatch.
func (w *World) guardLatch(g *SavedGroup) {
	setGroupWords(w, g, nil, rowLiveLatch, groupValues{})
}
