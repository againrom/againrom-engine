package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

func savedActorStateSupported(state uint32) bool {
	return state == 0 || state == 1 || state == 3 || state == 0xa || state == 0xb || state == 0xc
}

// rawRetreatRule is the rule for a raw original state 0x16 order.
type rawRetreatRule uint8

const (
	rawRetreatAdmitted rawRetreatRule = iota
	rawRetreatRefused
)

type rawRetreatRow struct {
	supported func() bool
	issue     func(w *World, i int, o SavedActorOrder) string
}

var rawRetreatRows = [...]rawRetreatRow{
	rawRetreatAdmitted: {supported: func() bool { return true }, issue: (*World).admittedRawRetreatIssue},
	rawRetreatRefused: {supported: func() bool { return false }, issue: func(_ *World, _ int, o SavedActorOrder) string {
		return fmt.Sprintf("actor %d state %d continuation unsupported", o.Entity, o.State)
	}},
}

func (w *World) savedActorOrderSupported(o SavedActorOrder) bool {
	return savedActorStateSupported(o.State) || o.State == 8 || o.State == 0x11 ||
		o.State == 0x16 && (o.Authored || rawRetreatRows[w.game.rawRetreat].supported())
}

func (w *World) savedRawRetreatIssue(i int, o SavedActorOrder) string {
	return rawRetreatRows[w.game.rawRetreat].issue(w, i, o)
}

func (w *World) admittedRawRetreatIssue(i int, o SavedActorOrder) string {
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
// carries no member order, the second game's actor reader yields none
// (DIV-4172), and LOAD keeps the state word its file holds until the Group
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
	state := uint32(actorStateGuard)
	if e.Owner == SelfSlot {
		state = uint32(actorStateAcquire)
	}
	w.savedGroups.Orders = append(w.savedGroups.Orders, constructedOrder(e, state))
	return &w.savedGroups.Orders[len(w.savedGroups.Orders)-1]
}

// This is an operation admission check, not a whole-file LOAD refusal. In
// particular absent order payloads on dead members do not invent live state.
func (w *World) savedPrimaryIssue(g *SavedGroup) string {
	if g.AI[0x45] == 0 && !w.safeMode {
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
		if order == 0 && o.State == 0xa && !slices.Contains(o.Patrol, binary.LittleEndian.Uint16(o.Raw[2:])) {
			return fmt.Sprintf("actor %d patrol cursor is absent from ring", o.Entity)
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
	case w.engageRefused(i, true) && e.PursuitIdle:
		o.Raw[8] = 0
	case e.HasAttackTarget:
		o.Raw[8] = 5
		if e.AcquirePursuit && w.game.orders.idleRanking == targetIdleDistance {
			*o = ProjectActorAcquireOrder(e, *o)
		}
	case humanArmRules[w.game.groupRoute.humanArm].zeroes(w, e):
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
		binary.LittleEndian.PutUint16(o.Raw[10:], binary.LittleEndian.Uint16(o.Raw[:]))
		w.savedMove(i, o)
	case guardAcquire:
		w.savedAcquire(i, o)
	}
}

// AI-MOVE-023's group arm has its own arrival/acquire latch. The actor-state
// move and Patrol's issue-move do not run this group-level latch protocol.
func (w *World) savedGroupMove(i int, o *SavedActorOrder, move bool) {
	e := w.entities[i]
	// An order that was never sent anywhere holds the constructor's zero
	// destination (SAV-1220); the member acquires where it stands rather than
	// walking to cell (0, 0) (DIV-2894).
	if o.Raw[10] == 0 && o.Raw[11] == 0 {
		w.savedAcquire(i, o)
		return
	}
	if e.X == int32(o.Raw[10]) && e.Y == int32(o.Raw[11]) && e.Transit == 0 && attackReachRules[w.game.orders.attackReach].parked(w, e) && binary.LittleEndian.Uint32(o.Raw[0x50:]) == 0 {
		w.stopWalkOrder(i, true)
	} else {
		w.claimLatch(i, o)
	}
	if binary.LittleEndian.Uint32(o.Raw[0x50:]) != 0 {
		w.savedAcquire(i, o)
		return
	}
	// The arm re-issues the move to every unlatched member (AI-649). Without
	// a rate byte this build sends only an idle one, a refused walk: a pick-up
	// or a fight stays inside the Move Group here, not in the original.
	idle := arrived(e) && !e.HasAttackTarget && e.PendingOrder.Kind == PendingNone
	if g := w.savedGroupFor(e.ID); move && !idle && (g == nil || g.AI[0x44] == 0) {
		return
	}
	w.savedMove(i, o)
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
	w.walkSavedMembers(g, func(i int) {
		if _, using := w.structureUseIndex(w.entities[i].ID); using {
			return
		}
		if !w.entities[i].Alive() || w.entities[i].OffMap || w.stoneCursed(i) {
			return
		}
		o := w.savedOrder(w.entities[i].ID)
		// The stance decision leaves a victim a player's attack order named
		// alone, and takes a unit whose ordered victim is gone back at guard.
		ordered := &w.entities[i]
		if holdsOrderedVictim(*ordered) || holdsOrderedStructure(*ordered) {
			return
		}
		if ordered.Owner == SelfSlot && ordered.ActorState == actorStateEngage && !ordered.HasAttackTarget {
			ordered.ActorState = actorStateGuard
			if o != nil {
				o.State = uint32(actorStateGuard)
			}
		}
		if order == orderMove || order == orderSwarm2 && len(cands) == 0 {
			w.savedGroupMove(i, o, order == orderMove)
			return
		}
		human := w.playerControlledUnit(w.entities[i])
		if guard && stamps && o != nil && w.strikeWindow(i, o) {
			// Guard B's cases 1 and 2 precede the target case (R2-ENGINE-844).
			w.holdStrikeWindow(i, o, human)
			return
		}
		at := -1
		if uint8(len(cands)) != 0 && uint8(len(members)) != 0 {
			at = w.chooseTarget(i, cands, order, targetGroupScore)
		}
		if at >= 0 && w.engageRefused(i, false) {
			// The engage refuses outright and writes nothing (AI-GUARD-007).
		} else if at >= 0 {
			w.orderAttack(i, w.entities[at].ID)
			if o != nil {
				o.Raw[8] = 5
			}
		} else if order == orderSwarm {
			current := w.savedGroupByID(id)
			e := &w.entities[i]
			x, y := int32(current.AI[10]), int32(current.AI[11])
			if !arrived(*e) || e.X != x || e.Y != y {
				w.cancelTurnForTargetChange(i, x, y)
				w.clearOrder(i)
				if escortState(e.ActorState) {
					w.clearEscort(i)
				}
				e.clearAttackBetweenCycles()
				e.TargetX, e.TargetY, e.HasTarget = x, y, true
				w.syncSavedDestination(i)
			} else if !human {
				// On its cell with nothing assigned the order byte is idle (AI-910).
				w.releaseAttack(i)
				if o != nil {
					o.Raw[8] = 0xb
				}
			}
		} else if (order == orderStandGround || order == orderSwarm2 && w.healArmRules(w.entities[i])) && human && !underCommand(w.entities[i]) {
			// A participant's member takes the one heal arm, else the pending
			// order 0, not the idle turn (AI-349, AI-353, AI-1113); order 3 stands it,
			// order 5 stores nothing more. The word stays 0 under a heal: the
			// cast's own writer projects it. A member walking to a cell it was
			// sent to keeps its walk, as in a native group's decision (aiGroups).
			if !(w.healArmRules(w.entities[i]) && w.idleHealArm(i)) && order == orderStandGround {
				w.standDown(i)
			}
			if o != nil {
				o.Raw[8] = 0
			}
		} else {
			// Release is keyed to the member's actual owner, not a containing
			// Player or the possibly null/discordant saved Group owner lookup.
			if !human {
				w.releaseAttack(i)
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
				}
			}
		}
	})
	if roam {
		setGroupWords(w, w.savedGroupByID(id), members, rowRoamCount, groupValues{})
	} else if order == orderSwarm2 && len(cands) == 0 {
		w.resumeSavedSwarm(w.savedGroupByID(id), members)
	}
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

// resumeSavedSwarm is resumeSwarm over a registry Group: the idle members of a
// commanded Swarm 2 Group that sees nothing walk on toward the Group's
// commanded cell (AI +0x0a, +0x0b) through the group move writer, and a member
// within formationSpread of it counts as arrived (DIV-1517).
func (w *World) resumeSavedSwarm(g *SavedGroup, members []int) {
	to := cell{x: int32(g.AI[10]), y: int32(g.AI[11])}
	var idle []int
	for _, mi := range members {
		e := w.entities[mi]
		if e.Alive() && !e.OffMap && arrived(e) && !e.HasAttackTarget && cellOf(&e).chebyshevTo(to) > formationSpread {
			idle = append(idle, mi)
		}
	}
	if len(idle) > 0 {
		w.issueSavedGroupDestination(g, idle, to)
	}
}
