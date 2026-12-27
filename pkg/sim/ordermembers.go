package sim

import "slices"

// orderListMax is the most units one order lists (AI-FANOUT-064).
const orderListMax = 253

// orderRuns marks the commands of one advance an order has taken: consumed
// ones are done, resolved ones are listed units whose order still runs.
type orderRuns struct{ consumed, resolved []bool }

func newOrderRuns(n int) *orderRuns {
	return &orderRuns{consumed: make([]bool, n), resolved: make([]bool, n)}
}

// ListsUnits reports a command kind whose commands list one player order's
// units: World resolves the units and the target itself, so an absent one
// still reaches it.
func ListsUnits(kind uint8) bool { return commandKinds[kind].ListsUnits() }

// SameOrder reports that commands a and b list units of one player's one order.
func SameOrder(a, b Command) bool {
	return ListsUnits(a.Kind) && a.Kind == b.Kind && a.Group == b.Group && a.Player == b.Player && a.X == b.X && a.Y == b.Y
}

// listedUnit is the entity index a player's order resolves command c to, or
// -1: no such unit, one in the dead state, or one the ordering player does not
// own (AI-1019, R2-ENGINE-2314). A command that names no player is any
// owner's. A fallen unit is in the dead state from its teardown on, not
// before. Retreat lists a living unit on the map alone.
func (w *World) listedUnit(c Command) int {
	i := indexOfEntity(w.entities, c.Entity)
	if i < 0 || !untornActor(&w.entities[i]) || c.Player != 0 && w.entities[i].Owner != c.Player {
		return -1
	}
	e := &w.entities[i]
	if c.Kind == KindGroupRetreat && (c.Player == 0 || c.Player >= w.players() || e.OffMap || !e.Alive()) {
		return -1
	}
	return i
}

// takesListedOrder reports a listed unit the order reaches: a fallen one is
// skipped, and so is a Defend member that is off the map or no Player's.
func (w *World) takesListedOrder(c Command, i int) bool {
	e := &w.entities[i]
	return e.Alive() && (c.Kind != KindGroupDefend || e.Owner != 0 && !e.OffMap)
}

// orderMembers resolves the order whose first listed unit is cmds[first]: the
// units of the commands in admits, in list order, each once. It answers false
// when the first one is unlisted, which ends the whole order; any other unit
// that takes none is skipped, its command consumed (AI-1019, R2-ENGINE-2314).
func (w *World) orderMembers(cmds []Command, first int, runs *orderRuns, admits func(Command) bool) (members []int, ok bool) {
	ok = w.listedUnit(cmds[first]) >= 0
	listed := 0
	for k := first; k < len(cmds); k++ {
		c := cmds[k]
		if runs.consumed[k] || runs.resolved[k] || !admits(c) {
			continue
		}
		listed++
		i := w.listedUnit(c)
		if !ok || i < 0 || listed > orderListMax || c.Player != cmds[first].Player || !w.takesListedOrder(c, i) {
			runs.consumed[k] = true
			continue
		}
		runs.resolved[k] = true
		if !containsIndex(members, i) {
			members = append(members, i)
		}
	}
	return members, ok
}

// resolveTargetOrder takes the order cmds[first] opens through the prologue
// every player order has: its listed units, then its target. Commands of one
// kind and tag at one target are one order. It reports an order that ends
// there, with no unit, or with no target (AI-1018).
func (w *World) resolveTargetOrder(cmds []Command, first int, runs *orderRuns, places packPlaces) bool {
	c := cmds[first]
	if !ListsUnits(c.Kind) || runs.resolved[first] {
		return false
	}
	found := indexOfEntity(w.entities, EntityID(uint32(c.X))) >= 0
	if c.Kind == KindAttackStructure {
		found = indexOfStructure(w.structures, StructureID(uint32(c.X))) >= 0
	}
	if c.Kind == KindCast && !found {
		_, found = w.heldCorpseCell(EntityID(uint32(c.X)), int64(c.Y))
	}
	if c.Kind == KindUseScroll && !found {
		if i := w.listedUnit(c); i >= 0 && c.findItemIn(w.carried[i], places) {
			if at := c.ItemPlace(); at >= 0 && at < len(w.carried[i]) {
				if spell, _, ok := itemCastSpell(w.carried[i][at].ItemInstance); ok {
					_, found = w.heldCorpseCell(EntityID(uint32(c.X)), int64(spell))
				}
			}
		}
	}
	ofOrder := func(n Command) bool { return n.Kind == c.Kind && n.Group == c.Group && n.X == c.X && n.Y == c.Y }
	members, ok := w.orderMembers(cmds, first, runs, ofOrder)
	if !ok {
		return true
	}
	if found {
		w.groupAttackOrder(cmds, first, members)
		return false
	}
	w.regroupWithoutTarget(members)
	for k := first; k < len(cmds); k++ {
		runs.consumed[k] = runs.consumed[k] || runs.resolved[k] && ofOrder(cmds[k])
	}
	return true
}

// groupAttackOrder is the attack order's prologue: its resolved units leave
// their Groups for one fresh order-0 Group, in list order, through the command
// Group builder, with no order reset; the Groups they leave stay listed
// (AI-1111, AI-CMD-033). The order step resets and gives state 3 or 0xc to the
// units it accepts; a unit it refuses keeps its state. Before a unit attack
// every member gets its parked scroll back. A staffless healer the order leaves
// out of the order keeps its Group and its state (DIV-1736).
func (w *World) groupAttackOrder(cmds []Command, first int, members []int) {
	c := cmds[first]
	if c.Kind != KindAttack && c.Kind != KindAttackStructure {
		return
	}
	grouped := slices.Clone(members)
	if c.Kind == KindAttack {
		if attackedTogether(cmds, first) {
			grouped = slices.DeleteFunc(grouped, w.stafflessHealer)
		}
		w.returnMemberScrolls(grouped)
	}
	for _, i := range grouped {
		w.noteActorMotionOrder(w.entities[i].ID)
	}
	grouped = slices.DeleteFunc(grouped, func(i int) bool { return w.entities[i].Owner == 0 })
	w.newSavedCommandGroup(grouped, rowCommandIssue, groupValues{}, false, w.savedCommandContainer(grouped), true)
}

// returnMemberScrolls is the part of the group reset that opens a unit attack
// order with a victim which clears command +0x38: a scroll parked by an
// earlier order is back in its pack, whether or not the member later takes the
// order (AI-490, AI-1018, R2-ENGINE-2313).
func (w *World) returnMemberScrolls(members []int) {
	for _, i := range members {
		if !w.orderStateAt(i).scrollBegun() {
			w.cancelScroll(i)
		}
	}
}

// resetAttackMember ends the patrol and escort of a unit the attack step
// accepts and starts its saved order afresh, as a command Group does for its
// members.
func (w *World) resetAttackMember(i int) {
	w.resetCommandOrder(i, orderNone, cell{})
}

// regroupAttackVeto puts a unit whose attack order the veto refuses alone into
// a new Group, when the order's rule says so.
func (w *World) regroupAttackVeto(i int) {
	if w.game.orders.attackRegroup.vetoRegroup {
		w.commandGroup([]int{i}, orderNone, cell{})
	}
}

// regroupAttackAttach puts an attacker alone into a new Group when its actor
// state is one the order's rule lists, or it belongs to a Move Group the rule
// names.
func (w *World) regroupAttackAttach(i int) {
	r := w.game.orders.attackRegroup
	e := &w.entities[i]
	if slices.Contains(r.attachLeaveStates, e.ActorState) || r.moveGroupLeaves && w.savedMoveGroup(e.ID) {
		w.commandGroup([]int{i}, orderNone, cell{})
	}
}

// groupHoldsStateOne reports an actor whose Move or Swarm 2 Group alone holds
// its state 1: its own order is the standing one the setter found, neither an
// order of its own since nor the stop of an ended walk.
func (w *World) groupHoldsStateOne(i int) bool {
	o := w.savedOrder(w.entities[i].ID)
	if o != nil && o.State != uint32(actorStateGuard) && (o.State != uint32(actorStateAcquire) || w.walkLatched(i)) {
		return false
	}
	return w.walksAtStateOne(i)
}

// regroupWithoutTarget is what an order whose target is in neither list leaves:
// the listed units stand in one new Group of order 0 and a scroll parked by an
// earlier order is back in its pack, or under keepsWaitingScroll still read. No
// setter runs, so each unit keeps its own state and walk (AI-1018,
// R2-ENGINE-2313). A Move or Swarm member's state 1 was in its
// Group's order byte alone, so its own order takes it before the Group goes:
// state 1 walks to the same cell (AI-521).
func (w *World) regroupWithoutTarget(members []int) {
	var owned []int
	for _, i := range members {
		if w.groupHoldsStateOne(i) {
			w.ensureSavedOrder(i).State = 1
		}
		if !w.game.orders.keepsWaitingScroll && !w.orderStateAt(i).scrollBegun() {
			w.cancelScroll(i)
		}
		if w.entities[i].Owner != 0 {
			w.entities[i].clearGroupSpeed()
			owned = append(owned, i)
		}
	}
	w.newSavedCommandGroup(owned, rowCommandIssue, groupValues{}, false, w.savedCommandContainer(owned), true)
}
