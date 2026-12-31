package sim

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/herokind"
	"againrom/pkg/scriptprofile"
)

// resolveSavedGroups answers the one saved Group a script selector names: of
// the Groups carrying it, the last in the Player-then-Group walk. The
// original's id-only map keeps the last Group inserted (AI-366) and LOAD
// rebuilds the lists in file order (SAV-1337), so after LOAD the later carrier
// wins whether it belongs to a later Player or to the same one (SAV-1338); the
// earlier is unreachable by selector. The walk order here is the order the
// document stores its Players and Groups in. A selector no Group carries names
// no Group: a count reads zero and a command changes nothing.
func (w *World) resolveSavedGroups(selector uint32) ([]*SavedGroup, error) {
	if selector == scriptprofile.PartyHeroesGroup {
		return w.transientGroup(selector, w.liveMainHeroes()), nil
	}
	if player, ok := w.game.scriptLimits().PlayerGroupOf(selector); ok {
		return w.transientGroup(selector, w.liveOf(player, nil)), nil
	}
	i := NamedGroup(len(w.savedGroups.Groups), func(i int) (int, bool) {
		g := &w.savedGroups.Groups[i]
		if g.Selector != selector {
			return 0, false
		}
		return w.savedWalkRank(g, i), true
	})
	if i < 0 {
		return nil, nil
	}
	found := &w.savedGroups.Groups[i]
	if _, ok := w.savedLiving(found); !ok {
		return nil, fmt.Errorf("saved Group selector %d has unmaterialized members", selector)
	}
	return []*SavedGroup{found}, nil
}

// NamedGroup is the index, of n Groups in the Player-then-Group walk, of the
// one a script's group number names, -1 for none: the binder keeps the last
// insert per number (AI-366), so the walk's last carrier wins. at gives the
// i-th Group's walk rank and whether it carries the number.
func NamedGroup(n int, at func(i int) (rank int, carries bool)) int {
	found, best := -1, 0
	for i := 0; i < n; i++ {
		if r, ok := at(i); ok && (found < 0 || r > best) {
			found, best = i, r
		}
	}
	return found
}

// SetMainHeroes names the entities the Main Heroes value resolves to: the
// party's permanent members, mercenaries left out. The session sets it from
// the party at mission entry, at LOAD and when a hero joins. leads are the ones
// the players started with, who stand first in a window's party.
func (w *World) SetMainHeroes(ids []EntityID, leads ...EntityID) {
	w.mainHeroes, w.leadHeroes = slices.Clone(ids), slices.Clone(leads)
}

func (w *World) IsMainHero(id EntityID) bool { return slices.Contains(w.mainHeroes, id) }

// StartingHero is the campaign's starting hero the hero class check reads:
// its kind, with Held false where the party has no starting hero.
type StartingHero struct {
	Kind herokind.Kind
	Held bool
}

// SetStartingHero names the starting hero the session derives from the party
// at mission entry and at LOAD.
func (w *World) SetStartingHero(h StartingHero) { w.startingHero = h }

var heroClasses = [scriptprofile.HeroClassCount]herokind.Set{
	scriptprofile.HeroClassFighter: herokind.Named(herokind.Fighter, ""),
	scriptprofile.HeroClassMage:    herokind.Named(herokind.Mage, ""),
}
var heroSexes = [scriptprofile.HeroSexCount]herokind.Set{
	scriptprofile.HeroSexMale:   herokind.Named("", herokind.Male),
	scriptprofile.HeroSexFemale: herokind.Named("", herokind.Female),
}

func (w *World) heroMatches(choices []herokind.Set, index int32) int32 {
	if w.startingHero.Held && index >= 0 && int(index) < len(choices) && choices[index].Holds(w.startingHero.Kind) {
		return 1
	}
	return 0
}

func (w *World) liveMainHero(e *Entity) bool {
	return e.Alive() && w.permanentHero(e)
}

// liveMainHeroes is the ascending ids of the living main heroes on the map
// whose owner is a human player.
func (w *World) liveMainHeroes() []EntityID {
	var out []EntityID
	for i := range w.entities {
		e := &w.entities[i]
		if !w.liveMainHero(e) {
			continue
		}
		out = insertAscending(out, e.ID)
	}
	return out
}

// liveOf is the ascending ids of the live actors the owner holds: of those in
// only when only is set, else all of them, mercenaries included.
func (w *World) liveOf(owner uint32, only func(EntityID) bool) []EntityID {
	var out []EntityID
	for i := range w.entities {
		e := &w.entities[i]
		if e.Owner != owner || !e.Alive() || only != nil && !only(e.ID) {
			continue
		}
		out = insertAscending(out, e.ID)
	}
	return out
}

// transientGroup holds ids as one Group that no registry stores, for a
// selector the script gives a meaning beyond the authored groups (Main Heroes,
// a Player's group), for a count or a setter that stores nothing. It takes the formation owner of its first member's own
// Group so a move distributes as that Group's would; the words a setter writes
// into it are not kept, and no member belongs to it afterwards. No member
// names no Group.
func (w *World) transientGroup(selector uint32, ids []EntityID) []*SavedGroup {
	if len(ids) == 0 {
		return nil
	}
	g := &SavedGroup{Selector: selector, Authored: true}
	if own := w.savedGroupFor(ids[0]); own != nil {
		g.ContainerID, g.OwnerID, g.Reference, g.Owner = own.ContainerID, own.OwnerID, own.Reference, own.Owner
	}
	for _, id := range ids {
		g.Members = append(g.Members, SavedGroupMember{Entity: id, Bound: true})
	}
	return []*SavedGroup{g}
}

// savedWalkRank orders saved Groups as the original's list walk visits them:
// by the position of the containing Player when the document names Players,
// then by the Group's position in the document.
func (w *World) savedWalkRank(g *SavedGroup, index int) int {
	if w.savedGroups.PlayersPresent {
		for k, p := range w.savedGroups.Players {
			if p.ID == g.ContainerID {
				return (k+1)*(len(w.savedGroups.Groups)+1) + index
			}
		}
	}
	return index
}

// A refused current count cannot let a stale register fire a trigger. The
// refusal does not modify either its register or any dependent trigger latch.
func (w *World) savedTriggerBlocked(t ScriptTrigger) bool {
	if w.script == nil {
		return false
	}
	for _, c := range w.script.checks {
		if c.Op != ScriptCheckGroupCount || !c.HasGroup {
			continue
		}
		if _, err := w.resolveSavedGroups(c.Group); err == nil {
			continue
		}
		for _, p := range t.conditions() {
			if p.Used && (p.Left == c.Register || p.Right == c.Register) {
				return true
			}
		}
	}
	for _, index := range t.actions() {
		if index < 0 || int(index) >= len(w.script.instants) {
			continue
		}
		in := w.script.instants[index]
		if !in.HasGroup {
			continue
		}
		// A sub-command outside opcode 6's ten cases returns without acting
		// (TRIG-GROUP-005); it does not block its trigger.
		if _, err := w.resolveSavedGroups(in.Group); err != nil {
			return true
		}
	}
	return false
}

func (w *World) ensureSavedOrder(i int) *SavedActorOrder {
	if o := w.savedOrder(w.entities[i].ID); o != nil {
		return o
	}
	o := SavedActorOrder{Entity: w.entities[i].ID, Authored: true}
	n := w.entities[i].attackNotice
	binary.LittleEndian.PutUint16(o.Raw[0x58:], n.Cell)
	o.Raw[0x5a] = n.Scans
	w.entities[i].attackNotice = attackNotice{}
	w.savedGroups.Orders = append(w.savedGroups.Orders, o)
	return &w.savedGroups.Orders[len(w.savedGroups.Orders)-1]
}

// A tactical setter changes the actor after constructing its order-none
// Group. Keep that current native order in the SAV dispatcher too; retained
// source keys never become native escort identities. Action progress remains
// owned by the entity and is not cancelled by this synchronization.
func (w *World) syncSavedActorCommand(i int) *SavedActorOrder {
	e := w.entities[i]
	o := w.ensureSavedOrder(i)
	o.State, o.Patrol = uint32(e.ActorState), nil
	o.authorNative()
	o.Raw[0x70] = e.EscortRange
	return o
}

// New player-command Groups follow this build's explicit native authoring
// policy. They do not pretend to reconstruct unnamed original ctor fields.
func (w *World) commandSavedGroup(members []int, order uint8, ordered cell) {
	for _, i := range members {
		w.noteActorMotionOrder(w.entities[i].ID)
	}
	// An actor no Player owns joins no command Group; the order still ends
	// its patrol or escort, as for every member.
	members = slices.DeleteFunc(slices.Clone(members), func(i int) bool {
		if w.entities[i].Owner != 0 {
			return false
		}
		w.entities[i].CommandGroup = 0
		w.entities[i].clearPatrol()
		w.clearEscort(i)
		w.syncSavedOrderState(i)
		return true
	})
	w.newSavedCommandGroup(members, commandIssueRow(order), groupValues{order: order, commanded: ordered}, true, w.savedCommandContainer(members), true)
}

// A script ordering selected actors gives them their own command Group.
func (w *World) commandScriptMembers(members []int) (uint32, bool) {
	if len(members) == 0 || !w.newSavedCommandGroup(members, rowCommandIssue, groupValues{}, true, w.savedCommandContainer(members), true) {
		return 0, false
	}
	g := w.savedGroupFor(w.entities[members[0]].ID)
	if g == nil {
		return 0, false
	}
	w.replaceMemberDestinations(members)
	return g.Selector, true
}

// allocSavedGroup is the one allocator of a new registry group's identity: the
// next id above the high-water mark and every listed id, the container, and the
// owner under saved formations. It refuses, changing nothing, when the id space
// is exhausted (unreachable in play). clearEmpty first drops the container's
// first empty Group, as a command Group does.
func (w *World) allocSavedGroup(g *SavedGroup, container uint32, clearEmpty bool) bool {
	high := max(w.savedGroups.HighWater, maxSavedGroupID(w.savedGroups.Groups))
	if high == ^uint32(0) {
		return false
	}
	if clearEmpty {
		w.removeFirstEmptySavedGroup(container)
	}
	g.ID = high + 1
	w.savedGroups.HighWater = g.ID
	g.ContainerID = container
	if w.hasSavedFormations() {
		g.OwnerID = container
	}
	return true
}

func (w *World) newSavedCommandGroup(members []int, row groupOrder, v groupValues, resetOrder bool, container uint32, cleanup bool) bool {
	if len(members) == 0 {
		return false
	}
	selector := w.freeSavedSelector()
	if selector == 0 {
		return false
	}
	g := SavedGroup{Selector: selector, Authored: true}
	if !w.allocSavedGroup(&g, container, cleanup) {
		return false
	}
	row.words |= wordActive
	v.active = 1
	setGroupWords(w, &g, members, row, v)
	for _, i := range members {
		e := &w.entities[i]
		w.detachSavedMember(e.ID)
		g.Members = append(g.Members, SavedGroupMember{Archive: e.SourceBinding.ArchiveIndex, Entity: e.ID, Bound: true})
		g.Owner = SavedGroupReference{Class: 1, Owner: e.Owner}
		e.CommandGroup = selector
		if resetOrder {
			w.resetCommandOrder(i, v.order, v.commanded)
		}
	}
	w.appendSavedCommandGroup(g)
	w.syncSourceGroupSelectors()
	return true
}

// resetCommandOrder is what a new command Group does to each member's own
// order: the patrol and the escort end, the state follows the order, and the
// saved order starts from the member's cell and the ordered cell. Stand Ground
// and Guard store no destination and leave the old word idle (AI-351, AI-450,
// R2-ENGINE-6148).
func (w *World) resetCommandOrder(i int, order uint8, ordered cell) {
	e := &w.entities[i]
	e.clearPatrol()
	w.clearEscort(i)
	if order == orderStandGround || e.ActorState == actorStateSupport {
		// The Stand Ground setter stores state 0xc for every member (AI-351);
		// a new command Group ends L's order the same way.
		e.ActorState, e.Retreat = actorStateAcquire, RetreatContinuation{}
	}
	o := w.ensureSavedOrder(i)
	o.State, o.Patrol = uint32(e.ActorState), nil
	if e.Alive() && (order == orderMove || order == orderSwarm2) {
		o.State = 1 // The Move and Swarm setters store it (AI-648).
	}
	o.authorNative()
	binary.LittleEndian.PutUint32(o.Raw[0x50:], 0)
	binary.LittleEndian.PutUint16(o.Raw[:], uint16(e.X)|uint16(e.Y)<<8)
	if order == orderStandGround || order == orderGuard {
		o.settled = 0
		return
	}
	o.setDestination(packedCell(ordered.x, ordered.y))
}

// syncSourceGroupSelectors keeps each inline-Group actor's retained selector
// where LOAD reads it back: the selector of the Group now holding the source
// Group's identity, else the binding of the Group the actor stands in. A
// command moves actors between Groups and may delete an emptied one, which
// changes both.
func (w *World) syncSourceGroupSelectors() {
	gone := map[uint32]bool{}
	for i := range w.entities {
		e := &w.entities[i]
		if e.SourceBinding.GroupIndex == 0 {
			continue
		}
		var held *SavedGroup
		for at := range w.savedGroups.Groups {
			if w.savedGroups.Groups[at].ID == e.SourceBinding.GroupIndex {
				held = &w.savedGroups.Groups[at]
				break
			}
		}
		if held == nil {
			gone[e.SourceBinding.GroupIndex] = true
			continue
		}
		e.SourceBinding.GroupSelector = held.Selector
	}
	// A deleted source Group rebinds as SAVE's prune of an empty one does.
	w.rebindDroppedSourceGroups(gone)
}

func (w *World) handOverSaved(i int, player uint32) {
	// PARTY-JOIN-025 constructs directly in the destination Player. Clean up
	// only spent command Groups there, including on a return to any earlier
	// owner. Imported empty Groups keep their relative order and identities.
	w.dropSpentCommandGroups(player)
	if !w.newSavedCommandGroup([]int{i}, rowCommandIssue, groupValues{order: orderStandGround}, false, w.uniqueSavedPlayerSlot(player), false) {
		return
	}
	w.entities[i].Owner = player
	w.inheritAutoHealing(i)
	w.savedGroupFor(w.entities[i].ID).Owner = SavedGroupReference{Class: 1, Owner: player}
	w.standScriptedUnit(i, actorStateAcquire, keepOrderDestination)
}

// dropSpentCommandGroups drops the empty Groups commands left with player.
func (w *World) dropSpentCommandGroups(player uint32) {
	owner := SavedGroupReference{Class: 1, Owner: player}
	w.savedGroups.Groups = slices.DeleteFunc(w.savedGroups.Groups, func(g SavedGroup) bool {
		return g.Authored && len(g.Members) == 0 && g.Owner == owner
	})
}

func (w *World) freeSavedSelector() uint32 {
	taken := make(map[uint32]bool, len(w.savedGroups.Groups))
	for _, g := range w.savedGroups.Groups {
		taken[g.Selector] = true
	}
	limits := w.game.scriptLimits()
	floor := w.commandFloor(taken)
	for id := floor; ; {
		if !taken[id] && !limits.ReservedGroup(id) {
			return id
		}
		id++
		if id == 0 {
			id = 1
		}
		if id == floor {
			return 0
		}
	}
}

// savedMoveGroup reports whether id stands in a saved group whose order is
// Move. AI-CMD-054's attack order writes the group order to zero; left at
// Move, the group's arrival arm would end the attack on arrival.
func (w *World) savedMoveGroup(id EntityID) bool {
	g := w.savedGroupFor(id)
	return g != nil && g.AI[0x20] == orderMove
}

func (e Entity) ComputerMove(w *World) bool {
	return w.savedMoveGroup(e.ID) && w.computerControlledUnit(e)
}

// setFormationOffset stores a member's displacement from its group's centre,
// one signed word per axis, as the formation arm does before it adds the low
// bytes (MOVE-216, R2-ENGINE-2311).
func (o *SavedActorOrder) setFormationOffset(dx, dy int32) {
	binary.LittleEndian.PutUint16(o.Raw[0x24:], uint16(dx))
	binary.LittleEndian.PutUint16(o.Raw[0x26:], uint16(dy))
}

// syncSavedDestination writes the entity's destination to its saved order,
// which keeps the cell it asks for while the walk is still its own, and clears
// the static-refusal latch word.
func (w *World) syncSavedDestination(i int) { w.syncSavedWalk(i, false) }

// syncSavedWalk is syncSavedDestination, the latch word kept with latched.
func (w *World) syncSavedWalk(i int, latched bool) {
	e := w.entities[i]
	o := w.ensureSavedOrder(i)
	if e.HasTarget {
		if o.walkCell() != (cell{x: e.TargetX, y: e.TargetY}) {
			o.setDestination(packedCell(e.TargetX, e.TargetY))
		}
		o.Raw[8] = 1
	}
	if !latched {
		binary.LittleEndian.PutUint32(o.Raw[0x50:], 0)
	}
	if g := w.savedGroupFor(e.ID); g != nil && g.Authored && g.AI[0x44] == 0 && e.GroupSpeed != 0 {
		setGroupWords(w, g, nil, rowSpeed, groupValues{speed: e.GroupSpeed})
	}
}

// settleSavedDestination records in a registry order that its walk to from ends
// at to, the cell the far search settled on, so the Group dispatch does not
// issue the walk again. The order's own destination stays the one asked for.
func (w *World) settleSavedDestination(id EntityID, from, to cell) {
	if from == to {
		return
	}
	if o := w.savedOrder(id); o != nil && o.walkCell() == from {
		if o.settled = packedCell(to.x, to.y); o.settled == binary.LittleEndian.Uint16(o.Raw[10:]) {
			o.settled = 0
		}
	}
}

func (w *World) syncSavedPost(i int) {
	e := w.entities[i]
	o := w.ensureSavedOrder(i)
	binary.LittleEndian.PutUint16(o.Raw[:], uint16(e.PostX)|uint16(e.PostY)<<8)
}

func (w *World) setSavedPatrol(members []int, point cell) {
	x, y := w.bounds.clamp(point.x, point.y, mapCells)
	for _, i := range members {
		w.clearOrder(i)
		e := &w.entities[i]
		w.retainCycleForState(i)
		e.clearPatrol()
		w.clearEscort(i)
		e.clearGroupSpeed()
		e.ActorState = actorStatePatrol
		e.PatrolHeadX, e.PatrolHeadY, e.PatrolTailX, e.PatrolTailY = e.X, e.Y, x, y
		e.PatrolLeg = patrolLegTail
		w.latchPost(i)
		o := w.ensureSavedOrder(i)
		o.State = 0xa
		o.authorNative()
		patrolOrderFields(o, *e, true)
		o.Raw[8] = 0
	}
}

const (
	fallenPost    = 1
	fallenVictim  = 0xc
	fallenSubject = 0x10
)

func (o SavedActorOrder) validFallenSlot() bool {
	return o.FallenSlot == fallenPost || o.FallenSlot == fallenVictim || o.FallenSlot == fallenSubject
}

func (w *World) fallenScriptOrder(i int, target EntityID, stop bool, span uint8) {
	e := &w.entities[i]
	o := w.ensureSavedOrder(i)
	o.authorNative()
	o.State, o.Patrol, o.settled = 0, nil, 0
	w.syncSavedHold(i, scriptDwell)
	w.noteCommandOrder(e.ID)
	if stop {
		w.latchPost(i)
		binary.LittleEndian.PutUint16(o.Raw[:], packedCell(e.X, e.Y))
		o.FallenSlot = fallenPost
		return
	}
	o.FallenSlot, o.FallenTarget = fallenVictim, target
	if span != 0 {
		o.FallenSlot, o.Raw[0x70] = fallenSubject, span
	}
}

func (w *World) cmdSavedGroupOrder(in ScriptInstant) {
	if !in.HasGroup {
		return
	}
	groups, err := w.resolveSavedGroups(in.Group)
	if err != nil {
		return
	}
	order := in.Args[0]
	if order == subCommandDefend || order == subCommandFollow || order == subCommandAttack {
		if !in.HasUnit || indexOfEntity(w.entities, in.Unit) < 0 {
			return
		}
		if order == subCommandDefend {
			w.cmdGroupEscort(in, actorStateDefend)
		} else if order == subCommandFollow {
			w.cmdGroupEscort(in, actorStateFollow)
		} else {
			made := w.scripted.spawned
			w.cmdGroupAttack(in)
			if w.scripted.spawned != made {
				groups, _ = w.resolveSavedGroups(in.Group)
			}
		}
		for _, g := range groups {
			for _, i := range w.scriptOrdered(g) {
				e := w.entities[i]
				if !e.Alive() {
					continue
				}
				o := w.ensureSavedOrder(i)
				o.authorNative()
				o.State = uint32(e.ActorState)
				o.Patrol = nil
				o.Raw[8] = 0
				o.Raw[0x70] = e.EscortRange
				if order == subCommandAttack && e.HasAttackTarget {
					o.Raw[0x14] = uint8(e.Reach)
				}
				binary.LittleEndian.PutUint16(o.Raw[:], uint16(e.PostX)|uint16(e.PostY)<<8)
			}
		}
		return
	}
	for _, g := range groups {
		members := w.scriptOrdered(g)
		// The order keeps one byte per axis (TRIG-GROUPBOUNDS-136, R2-ENGINE-1314).
		point := cell{x: byteAxis(in.Args[1], w.bounds.Width), y: byteAxis(in.Args[2], w.bounds.Height)}
		switch order {
		case 1, 3, subCommandDwell:
			if !w.game.groupRoute.runsGroupOrder(order) {
				break
			}
			row, v := rowOrder, groupValues{order: uint8(order)}
			if order == 1 || order == subCommandDwell {
				row, v = rowScriptGuard, groupValues{order: scriptGuardProgramme(order), guardRange: uint8(in.Args[1])}
			}
			setGroupWords(w, g, members, row, v)
			for _, i := range members {
				w.latchPost(i)
				w.syncSavedPost(i)
			}
			if order == 3 {
				w.standScriptedMembers(members, scriptStand)
			} else {
				w.standScriptedMembers(members, scriptDwell)
			}
		case 2, 4, 5:
			x, y := w.bounds.clamp(point.x, point.y, mapCells)
			setGroupWords(w, g, members, rowOrderToCell, groupValues{order: uint8(order), commanded: cell{x, y}})
			if order == 4 || order == 5 {
				w.walkAtStateOne(members)
				w.issueSavedGroupDestination(g, members, cell{x, y})
			}
		case subCommandPatrol:
			setGroupWords(w, g, members, rowOrder, groupValues{order: orderNone})
			w.setSavedPatrol(w.standingOf(members), point)
		}
	}
}

// walkAtStateOne is the Move and Swarm 2 setters' command state (AI-648):
// each member walks at state 1, so a member a refusal stood down walks at
// state 1 again.
func (w *World) walkAtStateOne(members []int) {
	for _, i := range members {
		if o := w.savedOrder(w.entities[i].ID); o != nil {
			o.stoodDown = false
		}
	}
}

// scriptOrdered is the members of g a script's order reaches. The setters test
// no member: one off the map, one Stone holds and one who has fallen take it
// into their own order, until the fallen one's teardown (TRIG-GRPARM-047,
// AI-1017, AI-332, R2-ENGINE-1696). The absent and the held carry it out later;
// a fallen one's own turn drops it, and healed he follows his Group.
func (w *World) scriptOrdered(g *SavedGroup) []int {
	var out []int
	for _, m := range g.Members {
		if i := indexOfEntity(w.entities, m.Entity); m.Bound && i >= 0 && untornActor(&w.entities[i]) {
			out = append(out, i)
		}
	}
	return out
}

// standingOf is the living of members: those who act on an order of their own.
func (w *World) standingOf(members []int) []int {
	return slices.DeleteFunc(slices.Clone(members), func(i int) bool { return !w.entities[i].Alive() })
}

func (w *World) stopSavedGroupMembers(group uint32) []int {
	groups, err := w.resolveSavedGroups(group)
	if err != nil {
		return nil
	}
	var stopped []int
	for _, g := range groups {
		members := w.scriptOrdered(g)
		setGroupWords(w, g, members, rowOrder, groupValues{order: orderNone})
		for _, i := range members {
			if !w.entities[i].Alive() {
				stopped = append(stopped, i)
				continue
			}
			w.clearOrder(i)
			w.retainCycleForState(i)
			w.entities[i].clearGroupSpeed()
			w.entities[i].clearPatrol()
			w.clearEscort(i)
			stopped = append(stopped, i)
		}
	}
	return stopped
}
