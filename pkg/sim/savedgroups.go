package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// SavedGroupReference is a source lookup result, not a native identity. Class
// is 0 for unresolved, 1 for Player and 2 for another archive object.
type SavedGroupReference struct {
	Key     uint32
	Archive archiveIndex
	Class   uint8
	Owner   uint32
}

// SavedGroupMember keeps unresolved archive membership visible. Entity is only
// meaningful when Bound; zero is itself a valid native entity ID.
type SavedGroupMember struct {
	Archive archiveIndex
	Entity  EntityID
	Bound   bool
}

type SavedGroup struct {
	ID               uint32
	ContainerID      uint32 // exact native Player container; zero means unknown
	OwnerID          uint32 // exact formation owner, independent of containment
	Selector         uint32
	Authored         bool // native command construction, not a restored original AI block
	Reference, Owner SavedGroupReference
	// AI excludes the replaced +4c list pointer. Its remaining raw numeric
	// fields remain intact; only named supported consumers interpret them.
	AI          [76]byte
	Words, Path []uint16
	Members     []SavedGroupMember
}

type SavedActorOrder struct {
	Entity   EntityID
	State    uint32
	Authored bool // typed native command target; never an imported raw pointer
	// Stage gates original order-key repair. EscortTarget is a separately
	// validated source-key binding, never a cast of Raw+10 to EntityID.
	RepairStage  uint8
	EscortTarget EntityID
	EscortBound  bool
	// Raw excludes the replaced +90 list pointer.
	Raw    [144]byte
	Patrol []uint16
	// Strike is the second game's blow record and pursuit stamp.
	Strike       SavedStrike
	FallenSlot   uint8
	FallenTarget EntityID
	// stoodDown marks a Move or Swarm 2 member whose state 1 walk a refusal
	// stood down to State 0xc (AI-649); only the setters clear it. LOAD
	// derives it from State 0xc in a Group at order 4 or 5.
	stoodDown bool
	// settled is the cell the far search took for a destination it could not
	// reach, 0 while the walk ends at the destination itself. The order keeps
	// the cell it asks for (MOVE-130, AI-1112).
	settled uint16
}

// walkCell is the cell the order's walk ends at.
func (o *SavedActorOrder) walkCell() cell {
	if o.settled != 0 {
		return unpackCell(o.settled)
	}
	return unpackCell(binary.LittleEndian.Uint16(o.Raw[10:]))
}

// setDestination stores the cell the order asks for.
func (o *SavedActorOrder) setDestination(packed uint16) {
	binary.LittleEndian.PutUint16(o.Raw[10:], packed)
	o.settled = 0
}

// stoodDownWalk reports whether o is a stood-down walk: marked and at the
// stand-down. Only then does the mark decide anything, and only then does
// the byte form carry it.
func (s *savedGroupState) stoodDownWalk(o *SavedActorOrder) bool {
	return o.stoodDown && s.atStandDown(o)
}

// atStandDown reports whether o is at State 0xc in a Group at order 4 or 5,
// the state a refusal stands a Move or Swarm 2 member down to.
func (s *savedGroupState) atStandDown(o *SavedActorOrder) bool {
	if o.State != uint32(actorStateAcquire) {
		return false
	}
	g := savedGroupForIn(s, o.Entity)
	return g != nil && (g.AI[0x20] == orderMove || g.AI[0x20] == orderSwarm2)
}

type savedGroupState struct {
	Groups            []SavedGroup
	Orders            []SavedActorOrder
	Players           []SavedGroupPlayer
	PlayersPresent    bool
	Formations        []SavedPlayerFormation
	FormationsPresent bool
	HighWater         uint32
	// fresh marks a registry constructGroups built that no import has
	// replaced. An import replaces it whole; the byte form omits it while it
	// equals the constructed one.
	fresh bool
	// native marks a constructed registry built from an older engine's
	// native Group records; the byte form always writes it.
	native bool
}

func (o *SavedActorOrder) authorNative() {
	o.Authored = true
	o.FallenSlot, o.FallenTarget = 0, 0
	o.RepairStage, o.EscortTarget, o.EscortBound = 0, 0, false
}

func (o *SavedActorOrder) clearDestination() {
	o.setDestination(0)
}

func cloneSavedGroups(s *savedGroupState) *savedGroupState {
	if s == nil {
		return nil
	}
	c := *s
	c.Groups, c.Orders, c.Players = slices.Clone(s.Groups), slices.Clone(s.Orders), slices.Clone(s.Players)
	c.Formations = slices.Clone(s.Formations)
	for i := range c.Groups {
		g := &c.Groups[i]
		g.Words, g.Path, g.Members = cloneNonEmpty(g.Words), cloneNonEmpty(g.Path), cloneNonEmpty(g.Members)
	}
	for i := range c.Orders {
		c.Orders[i].Patrol = cloneNonEmpty(c.Orders[i].Patrol)
	}
	return &c
}

// cloneNonEmpty copies s and gives every zero-length sequence the nil shape
// that the binary decoder produces, so an empty sequence has one
// representation however the registry was built.
func cloneNonEmpty[S ~[]E, E any](s S) S {
	if len(s) == 0 {
		return nil
	}
	return slices.Clone(s)
}

// SavedGroups returns detached current state. False marks an unfinished decode;
// an empty imported registry is present.
func (w *World) SavedGroups() ([]SavedGroup, []SavedActorOrder, bool) {
	s := cloneSavedGroups(w.savedGroups)
	if s == nil {
		return nil, nil, false
	}
	return s.Groups, s.Orders, true
}

// ImportOriginalGroups installs the Groups an original LOAD reads. They
// replace the World's registry whole: nothing of the constructed or stepped
// registry the mission World held before the LOAD carries over.
// Retreat can resume before the next group pass.
func (w *World) ImportOriginalGroups(groups []SavedGroup, orders []SavedActorOrder) error {
	prior := w.savedGroups
	w.savedGroups = nil
	if err := w.ImportSavedGroups(groups, orders); err != nil {
		w.savedGroups = prior
		return err
	}
	// An actor saved on a move order carries it on from the first sub-tick,
	// not from the next group pass (AI-1252). A move to the cell the actor
	// already holds stays for the group pass, so the saved order reads as saved.
	for k := range w.savedGroups.Orders {
		o := &w.savedGroups.Orders[k]
		i := indexOfEntity(w.entities, o.Entity)
		if i < 0 || !w.entities[i].Alive() || w.entities[i].OffMap || o.RepairStage != 0 {
			continue
		}
		if o.State == uint32(actorStateRetreat) && !o.Authored && o.Raw[8] <= 1 {
			if g := w.savedGroupFor(o.Entity); g != nil && w.savedRoute(g) == orderNone {
				w.restoreRetreat(i, o)
			}
		}
		if o.State == 1 && o.Raw[8] == 1 && !w.savedMoveParked(i, int32(o.Raw[10]), int32(o.Raw[11])) {
			w.savedMove(i, o)
		}
	}
	return nil
}

func (w *World) ImportSavedGroups(groups []SavedGroup, orders []SavedActorOrder) error {
	s := cloneSavedGroups(&savedGroupState{Groups: groups, Orders: orders})
	if prior := w.savedGroups; prior != nil && !prior.fresh { // Original import clears the registry before installing its replacement.
		s.Players, s.PlayersPresent, s.HighWater = slices.Clone(prior.Players), prior.PlayersPresent, prior.HighWater
		s.Formations, s.FormationsPresent = slices.Clone(prior.Formations), prior.FormationsPresent
		old := make(map[uint32]bool, len(prior.Groups))
		for _, g := range prior.Groups {
			old[g.ID] = true
		}
		for _, g := range s.Groups {
			if !old[g.ID] && g.ID <= prior.HighWater {
				return fmt.Errorf("sim: saved Group update reuses identity")
			}
		}
	}
	s.HighWater = max(s.HighWater, maxSavedGroupID(s.Groups))
	if err := savedGroupsFault(s, w.entities, w.originalDead); err != nil {
		return err
	}
	w.savedGroups = s
	for k := range s.Orders {
		o := &s.Orders[k]
		w.entities[indexOfEntity(w.entities, o.Entity)].attackNotice = attackNotice{}
		o.stoodDown = s.atStandDown(o)
	}
	return nil
}

func savedGroupsFault(s *savedGroupState, entities []Entity, dead []originalDeadRecord) error {
	if s == nil {
		return nil
	}
	if err := savedGroupPlayersFault(s); err != nil {
		return err
	}
	if err := savedFormationsFault(s); err != nil {
		return err
	}
	ids, members, archives, orders := map[uint32]bool{}, map[EntityID]bool{}, map[archiveIndex]bool{}, map[EntityID]bool{}
	for _, g := range s.Groups {
		if g.ID == 0 || ids[g.ID] {
			return fmt.Errorf("sim: duplicate or zero saved Group identity %d", g.ID)
		}
		ids[g.ID] = true
		for _, ref := range []SavedGroupReference{g.Reference, g.Owner} {
			if ref.Class > 2 || ref.Class == 0 && (ref.Archive != 0 || ref.Owner != 0) || ref.Class == 2 && ref.Owner != 0 {
				return fmt.Errorf("sim: invalid saved Group reference")
			}
		}
		for _, m := range g.Members {
			if m.Archive != 0 && archives[m.Archive] {
				return fmt.Errorf("sim: repeated saved Group archive member %d", m.Archive)
			}
			if m.Archive != 0 {
				archives[m.Archive] = true
			}
			if !m.Bound {
				if m.Entity != 0 {
					return fmt.Errorf("sim: unbound Group member has native identity")
				}
				continue
			}
			if members[m.Entity] || indexOfEntity(entities, m.Entity) < 0 {
				return fmt.Errorf("sim: invalid saved Group member %d", m.Entity)
			}
			members[m.Entity] = true
		}
	}
	for _, o := range s.Orders {
		if orders[o.Entity] || indexOfEntity(entities, o.Entity) < 0 {
			return fmt.Errorf("sim: invalid saved actor order %d", o.Entity)
		}
		orders[o.Entity] = true
		if o.FallenSlot != 0 && !o.validFallenSlot() {
			return fmt.Errorf("sim: invalid fallen command for actor %d", o.Entity)
		}
		if o.EscortBound {
			if o.Authored || o.RepairStage != 0 || o.State != 8 && o.State != 0x11 || !savedEscortBindingValid(o, entities, dead) {
				return fmt.Errorf("sim: invalid saved escort binding for actor %d", o.Entity)
			}
		} else if o.EscortTarget != 0 {
			return fmt.Errorf("sim: unbound saved escort has native identity")
		}
	}
	return nil
}

func (w *World) savedGroupFor(id EntityID) *SavedGroup {
	return savedGroupForIn(w.savedGroups, id)
}

// savedGroupForIn is savedGroupFor's own membership scan, pulled out as a free
// function so a reader that has decoded state but no *World yet — the decode
// path's own pickup-completion check (pickupcompletion.go) among them — can
// run the identical lookup rather than a second copy of it that could drift.
func savedGroupForIn(s *savedGroupState, id EntityID) *SavedGroup {
	if s != nil {
		for i := range s.Groups {
			g := &s.Groups[i]
			for _, m := range g.Members {
				if m.Bound && m.Entity == id {
					return g
				}
			}
		}
	}
	return nil
}

func (w *World) savedGroupByID(id uint32) *SavedGroup {
	for i := range w.savedGroups.Groups {
		if w.savedGroups.Groups[i].ID == id {
			return &w.savedGroups.Groups[i]
		}
	}
	return nil
}

// savedGroupNear is savedGroupByID for a group listed at place at, where it
// stands until the list loses one before it.
func (w *World) savedGroupNear(at int, id uint32) *SavedGroup {
	if at < len(w.savedGroups.Groups) && w.savedGroups.Groups[at].ID == id {
		return &w.savedGroups.Groups[at]
	}
	return w.savedGroupByID(id)
}

func (w *World) groupRateEntity(e Entity) Entity {
	e.GroupSpeed = 0
	if g := w.savedGroupFor(e.ID); g != nil {
		e.GroupSpeed = g.AI[0x44]
	}
	return e
}

func (w *World) savedOrder(id EntityID) *SavedActorOrder {
	if w.savedGroups != nil { // Decode can read an order before the registry is constructed.
		if i, ok := w.walk.orderAt[id]; ok && i < len(w.savedGroups.Orders) && w.savedGroups.Orders[i].Entity == id {
			return &w.savedGroups.Orders[i]
		}
		for i := range w.savedGroups.Orders {
			if w.savedGroups.Orders[i].Entity == id {
				return &w.savedGroups.Orders[i]
			}
		}
	}
	return nil
}

// SavedGroupIssues names operations that cannot currently be executed. Raw
// values and membership remain saveable; a new supported player order can
// replace an unsupported continuation without discarding the source Group.
func (w *World) SavedGroupIssues() []string {
	var out []string
	selectors := map[uint32]int{}
	for _, g := range w.savedGroups.Groups {
		selectors[g.Selector]++
	}
	for _, g := range w.savedGroups.Groups {
		if selectors[g.Selector] > 1 {
			if _, err := w.resolveSavedGroups(g.Selector); err != nil {
				out = append(out, fmt.Sprintf("Group %d: %v", g.ID, err))
			}
		}
		if w.hasSavedFormations() && g.OwnerID == 0 && (g.AI[0x20] == orderMove || g.AI[0x20] == orderSwarm2) {
			out = append(out, fmt.Sprintf("Group %d: formation movement lacks an exact Player owner", g.ID))
		}
		for _, m := range g.Members {
			if !m.Bound {
				out = append(out, fmt.Sprintf("Group %d: member archive %d is unmaterialized", g.ID, m.Archive))
			}
		}
		if issue := w.savedPrimaryIssue(&g); issue != "" {
			out = append(out, fmt.Sprintf("Group %d: %s", g.ID, issue))
		}
	}
	for _, o := range w.savedGroups.Orders {
		if !w.savedActorOrderSupported(o) && !w.supportState(o.State) {
			out = append(out, fmt.Sprintf("actor %d: saved state %d continuation unsupported", o.Entity, o.State))
		}
		if o.State == 0x16 && !o.Authored {
			if i := indexOfEntity(w.entities, o.Entity); i >= 0 {
				if issue := w.savedRawRetreatIssue(i, o); issue != "" {
					out = append(out, issue)
				}
			}
		}
		if o.State == 0xa && w.patrolCursorLost(&o) {
			out = append(out, fmt.Sprintf("actor %d: patrol cursor is absent from ring and map", o.Entity))
		}
	}
	if w.script != nil {
		for _, c := range w.script.checks {
			if c.Op == ScriptCheckGroupCount && c.HasGroup {
				if _, err := w.resolveSavedGroups(c.Group); err != nil {
					out = append(out, "count: "+err.Error())
				}
			}
		}
		for _, in := range w.script.instants {
			if in.Op == ScriptInstantFormation && in.HasPlayer && w.hasSavedFormations() && w.triggerFormation(in.Player) == nil {
				out = append(out, fmt.Sprintf("formation trigger: Player+08 %d is absent", in.Player))
			}
			if !in.HasGroup {
				continue
			}
			if _, err := w.resolveSavedGroups(in.Group); err != nil {
				out = append(out, "command: "+err.Error())
			}
		}
	}
	var unique []string
	for _, issue := range out {
		if !slices.Contains(unique, issue) {
			unique = append(unique, issue)
		}
	}
	return unique
}

func (w *World) detachSavedMember(id EntityID) {
	w.detachTerminalRegistry(id, false)
	w.dropSavedMembers(map[EntityID]bool{id: true})
}

func (w *World) dropSavedMembers(ids map[EntityID]bool) {
	for i := range w.savedGroups.Groups {
		g := &w.savedGroups.Groups[i]
		g.Members = slices.DeleteFunc(g.Members, func(m SavedGroupMember) bool { return m.Bound && ids[m.Entity] })
	}
}

// walkSavedMembers re-finds the dispatched identity in CURRENT membership.
// Removal ends this stage; an appended successor participates. No snapshot
// sort substitutes for SAV-GRPMUTATE-569's local successor rule.
func (w *World) walkSavedMembers(g *SavedGroup, dispatch func(int)) {
	w.walkAllMembers(g, func(i int) {
		if !w.entities[i].clearingPath() && !w.motionActive(w.entities[i].ID) {
			dispatch(i)
		}
	})
}

// walkAllMembers is walkSavedMembers with the members a loaded step still
// carries.
func (w *World) walkAllMembers(g *SavedGroup, dispatch func(int)) {
	if len(g.Members) == 0 {
		return
	}
	id := g.ID
	at := 0
	m := g.Members[0]
	for {
		if !m.Bound {
			return
		}
		i := indexOfEntity(w.entities, m.Entity)
		if i < 0 {
			return
		}
		dispatch(i)
		g = w.savedGroupByID(id)
		if g == nil {
			return
		}
		if at >= len(g.Members) || !g.Members[at].Bound || g.Members[at].Entity != m.Entity {
			at = slices.IndexFunc(g.Members, func(v SavedGroupMember) bool { return v.Bound && v.Entity == m.Entity })
		}
		if at < 0 || at+1 == len(g.Members) {
			return
		}
		at++
		m = g.Members[at]
	}
}

// savedLiving is the members of g that act in its pass: living, on the map and
// not held by Stone. It answers false for a member with no unit.
func (w *World) savedLiving(g *SavedGroup) ([]int, bool) {
	var out []int
	for _, m := range g.Members {
		if !m.Bound {
			return nil, false
		}
		i := indexOfEntity(w.entities, m.Entity)
		if i < 0 {
			return nil, false
		}
		if w.entities[i].Alive() && !w.entities[i].OffMap && !w.stoneCursed(i) {
			out = append(out, i)
		}
	}
	return out, true
}

// savedMoveParked reports whether a move order's actor already stands parked
// on the cell the order names; the group pass then turns the order into a guard.
func (w *World) savedMoveParked(i int, x, y int32) bool {
	e := w.entities[i]
	return e.X == x && e.Y == y && w.restsOnCell(e)
}

func (w *World) savedMove(i int, o *SavedActorOrder) {
	to := o.walkCell()
	x, y := to.x, to.y
	if x >= w.bounds.Width || y >= w.bounds.Height {
		return
	}
	e := &w.entities[i]
	if w.savedMoveParked(i, x, y) {
		w.clearOrder(i)
		o.Raw[8] = 0xb
		w.acquireStanding(i)
		return
	}
	w.cancelTurnForTargetChange(i, x, y)
	if !e.HasTarget || e.TargetX != x || e.TargetY != y {
		w.clearOrder(i)
	}
	// The walk takes the place of the order's victim; a loaded cycle runs out
	// first (AI-649).
	e.clearPendingAttack()
	if e.HasAttackTarget && e.AttackPhase == AttackReady {
		e.clearAttack()
	}
	e.TargetX, e.TargetY, e.HasTarget = x, y, true
	o.Raw[8] = 1
}

// patrolCursorLost reports a patrol cursor with nowhere to walk to: no node of
// its ring and no cell of the map.
func (w *World) patrolCursorLost(o *SavedActorOrder) bool {
	return !slices.Contains(o.Patrol, binary.LittleEndian.Uint16(o.Raw[2:])) && (int32(o.Raw[2]) >= w.bounds.Width || int32(o.Raw[3]) >= w.bounds.Height)
}

// savedPatrol walks to a cursor that is no node of its ring too, and stands on
// that cell, where the original reads address 0 (SAV-1858). The order is clear
// before the guard, whose idle order lets the patrol go on (AI-POST-042,
// R2-ENGINE-1624).
func (w *World) savedPatrol(i int, o *SavedActorOrder) {
	if w.patrolCursorLost(o) {
		return
	}
	e := &w.entities[i]
	o.Raw[8] = 0
	if binary.LittleEndian.Uint32(o.Raw[4:]) != 0 {
		binary.LittleEndian.PutUint16(o.Raw[:], uint16(e.X)|uint16(e.Y)<<8)
		binary.LittleEndian.PutUint32(o.Raw[4:], 0)
		w.latchPost(i)
	}
	e.PostX, e.PostY = int32(o.Raw[0]), int32(o.Raw[1])
	w.savedGuard(i, o)
	if o.Raw[8] != 0 && o.Raw[8] != 0xb {
		return
	}
	binary.LittleEndian.PutUint32(o.Raw[4:], 1)
	cursor := binary.LittleEndian.Uint16(o.Raw[2:])
	if ring := blockPatrolRing(o); ring.onNode(cellOf(e)) {
		cursor = o.Patrol[ring.next()]
		binary.LittleEndian.PutUint16(o.Raw[2:], cursor)
	} else if ring.at < 0 && cursor == uint16(e.X)|uint16(e.Y)<<8 {
		return
	}
	o.setDestination(cursor)
	w.savedMove(i, o)
}

// patrolTailReach is the Chebyshev distance below which an empty route
// moves a patrol on to its next point (R2-ENGINE-1624).
const patrolTailReach = 3

// patrolRefusedTail is the order-0xa tail for an empty route: the latch is
// set, the activity cleared, and the patrol point advances only when the
// actor stands within patrolTailReach of it; farther away it stays and the
// next patrol entry walks to the same point (R2-ENGINE-1624). An authored
// patrol keeps its point as PatrolLeg, a loaded one in its order block. A
// member of a roam Group (programme 17) with no route walks to the Group's
// point instead.
func (w *World) patrolRefusedTail(i int) {
	e := &w.entities[i]
	native := w.nativePatrol(i)
	var o *SavedActorOrder
	var ring patrolRing
	if native {
		ring = entityPatrolRing(e)
	} else {
		o = w.savedOrder(e.ID)
		if o == nil || o.State != uint32(actorStatePatrol) {
			return
		}
		binary.LittleEndian.PutUint32(o.Raw[4:], 1)
		o.Raw[8] = 0
		ring = blockPatrolRing(o)
		if g := w.savedGroupFor(e.ID); g != nil && g.AI[0x20] == orderRoam && len(ring.nodes) == 0 {
			// Programme 17 holds one shared point for the group and no route
			// of its own: the member walks to it and, standing there, takes
			// the idle step, no guard step (R2-ENGINE-4347). savedRoam
			// moves the point on.
			o.setDestination(binary.LittleEndian.Uint16(g.AI[10:]))
			w.savedMove(i, o)
			return
		}
	}
	next, moved := patrolTailNext(cellOf(e), ring.nodes, ring.at)
	if native {
		if moved {
			e.PatrolLeg = uint8(next)
		}
		w.setPatrolLatch(i, true)
		w.syncNativePatrol(i)
		return
	}
	if moved {
		binary.LittleEndian.PutUint16(o.Raw[2:], o.Patrol[next])
	}
}

// patrolTailNext is the empty-route rule for one ring: the patrol moves on to
// the next node only when the actor stands within patrolTailReach of its
// current node. at is that node's index, or -1 when it is not in the ring.
func patrolTailNext(from cell, ring []cell, at int) (int, bool) {
	if at < 0 || from.chebyshevTo(ring[at]) >= patrolTailReach {
		return at, false
	}
	return (at + 1) % len(ring), true
}

func (w *World) savedActorDispatch(i int) {
	if _, using := w.structureUseIndex(w.entities[i].ID); using || w.entities[i].PendingOrder.Kind == PendingPickup {
		return
	}
	o := w.savedOrder(w.entities[i].ID)
	if o == nil || !w.entities[i].Alive() || w.entities[i].OffMap {
		return
	}
	if w.retryRefusedCast(i) {
		return
	}
	noteActorState(o.Entity, uint8(o.State))
	switch o.State {
	case 1:
		w.savedMove(i, o)
	case 3:
		w.savedEngage(i, o)
	case 0xa:
		w.savedPatrol(i, o)
	case 0xb:
		w.savedGuard(i, o)
	case 0xc:
		w.savedAcquire(i, o)
	case 0x16:
		if !o.Authored && !w.restoreRetreat(i, o) {
			return
		}
		w.armRetreat(i)
		if w.entities[i].HasTarget {
			w.syncSavedDestination(i)
		}
	case 8, 0x11:
		if w.entities[i].OffMap || w.castHolds(i, waitCastAction) || w.stoneCursed(i) {
			return
		}
		if !o.Authored {
			if o.RepairStage != 0 || !o.EscortBound || !savedEscortBindingValid(*o, w.entities, w.originalDead) {
				return
			}
			e := &w.entities[i]
			e.EscortTarget, e.HasEscortTarget, e.EscortRange = o.EscortTarget, true, o.Raw[0x70]
			e.ActorState = uint8(o.State)
		}
		ti := indexOfEntity(w.entities, w.entities[i].EscortTarget)
		if ti < 0 || ti == i {
			return
		}
		if w.standDownTerminalEscort(i, ti) {
			return
		}
		// The branch compares the stored byte, including zero. Its stop
		// operand alone falls back to ScanRange (AI-DEFEND-111/FOLLOW-112).
		closing := cellOf(&w.entities[i]).chebyshevTo(cellOf(&w.entities[ti])) > int64(o.Raw[0x70])
		switch {
		case o.State == 8:
			w.armDefend(i)
			closing = w.entities[i].HasTarget && w.entities[i].EscortOrder == escortOrderClose
		case closing:
			w.escortClose(i, ti)
		default:
			w.armFollow(i)
		}
		if w.entities[i].HasTarget {
			w.syncSavedDestination(i)
		}
		if closing {
			o.Raw[8], o.Raw[0x14] = 4, o.Raw[0x70]
			if g := w.savedGroupFor(o.Entity); o.Authored && g != nil && !g.Authored {
				target := w.currentActionKey(w.entities[i].EscortTarget, AttackTargetUnit)
				binary.LittleEndian.PutUint32(o.Raw[0x10:], target)
				binary.LittleEndian.PutUint32(o.Raw[0x18:], target)
			}
			if o.Raw[0x14] == 0 {
				o.Raw[0x14] = w.entities[i].ScanRange
			}
		} else if w.entities[i].EscortOrder == escortOrderIdle {
			o.Raw[8] = 0xb
		}
	}
}

func (w *World) savedGroupPass(obs *castObs) { w.savedGroupPassTraced(obs, nil) }

func (w *World) savedGroupPassTraced(obs *castObs, withdrawals *withdrawalObs) {
	// This build visits the registry in retained LOAD/append order. Original
	// first-loaded global chronology is not established by the local claim.
	// A dispatch that takes its own Group out of the list ends that Player's
	// walk (SESS-199).
	type listed struct{ id, player uint32 }
	walk := make([]listed, len(w.savedGroups.Groups))
	for gi, g := range w.savedGroups.Groups {
		walk[gi] = listed{g.ID, g.ContainerID}
	}
	var last listed
	var ended []uint32
	for gi, at := range walk {
		if last.player != 0 && w.savedGroupNear(gi-1, last.id) == nil {
			ended = append(ended, last.player)
		}
		last = listed{}
		g := w.savedGroupNear(gi, at.id)
		if g == nil || slices.Contains(ended, at.player) || !w.groupAwake(g) {
			continue
		}
		last = at
		id := at.id
		if len(g.Members) == 0 {
			setGroupWords(w, g, nil, rowOrder, groupValues{order: 0xff})
		}
		order := w.savedRoute(g)
		members, complete := w.savedLiving(g)
		if !complete {
			w.walkAllMembers(g, func(i int) {
				if w.entities[i].clearingPath() {
					return
				}
				w.patrolArm(i)
				w.computerSupportArm(i)
				w.patrolWithdrawal(i, withdrawals)
			})
			continue
		}
		w.constructMissingOrders(g, members)
		if w.savedPrimaryIssue(g) != "" {
			// Refuse the whole primary operation before changing any member.
			// The independently supported common tail still runs below.
			w.walkAllMembers(g, func(i int) {
				if w.entities[i].clearingPath() {
					return
				}
				w.patrolArm(i)
				w.computerSupportArm(i)
			})
		} else if order == 0 || order == 0xff {
			w.walkAllMembers(g, func(i int) {
				if w.entities[i].clearingPath() {
					return
				}
				defer w.computerSupportArm(i)
				if order == 0 && w.nativePatrol(i) {
					w.patrolArm(i)
				} else if w.motionActive(w.entities[i].ID) {
					return
				} else if order == 0 {
					w.savedActorDispatch(i)
				} else if w.entities[i].Alive() && !w.entities[i].OffMap {
					w.savedAcquire(i, w.savedOrder(w.entities[i].ID))
				}
			})
		} else if (len(members) > 0 || order == orderGuard) && (validGroupOrder(order) || order == 0x11) {
			if order == 0x11 {
				w.savedRoam(g, members)
				order = orderSwarm2
			}
			w.savedDecision(g, order, obs)
		} else if order == programmeSupport && w.game.orders.supportOrder {
			w.supportPass(g)
		}
		// Every byte reaches a fresh current-head withdrawal stage.
		w.savedWithdrawalTail(w.savedGroupByID(id), withdrawals)
	}
}

// savedWithdrawalTail is the dispatch's common withdrawal stage over one
// Group's current members.
func (w *World) savedWithdrawalTail(g *SavedGroup, withdrawals *withdrawalObs) {
	w.walkAllMembers(g, func(i int) {
		if w.nativePatrol(i) {
			w.patrolWithdrawal(i, withdrawals)
			return
		}
		if w.motionActive(w.entities[i].ID) {
			return
		}
		before := w.entities[i]
		w.withdrawalActor(i, withdrawals)
		if after := w.entities[i]; after.HasTarget && (after.TargetX != before.TargetX || after.TargetY != before.TargetY || !before.HasTarget) {
			// The flee walk keeps the static-refusal latch (AI-661, AI-1112).
			w.syncSavedWalk(i, true)
		}
	})
}
