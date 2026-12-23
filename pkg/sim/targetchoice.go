package sim

type targetRanking uint8

const (
	targetGroupScore targetRanking = iota
	targetTurn
	targetIdleDistance
	targetCover
	targetIdleReserve
	targetFirstEngaged
)

// acquireRange names the range a unit picks its own victims within.
type acquireRange uint8

const (
	// acquireAtReach: the unit's reach byte (AI-ACQUIRE-002).
	acquireAtReach acquireRange = iota
	// acquireAtAttack: its attack range (R2-ENGINE-1019, R2-ENGINE-2996).
	acquireAtAttack
)

var acquireRanges = [...]struct{ of func(w *World, i int) int64 }{
	acquireAtReach:  {of: func(w *World, i int) int64 { return int64(w.entities[i].Reach) }},
	acquireAtAttack: {of: (*World).attackRange},
}

type orderProfile struct {
	// acquires: the range a unit picks its own victims within.
	acquires acquireRange
	// turnsAtSwing: the unit turns to its victim at the swing, else on
	// arrival at its stop too (MAGIC-410, AI-414).
	turnsAtSwing bool
	// parksAtRest: a saved order parks only when no step is in progress.
	parksAtRest bool
	// standGroundScore: the stand-ground scorer folds only a ground candidate
	// of reach above one onto the immobile column, as the ordinary one does
	// (R2-ENGINE-1111; AI-REACH-072 folds any domain), and measures a wide body
	// of a player's member as any other (DIV-1651).
	standGroundScore bool
	primaryCells     bool
	// supportOrder admits L's order: programme 0x13 over member order 0x17.
	supportOrder bool
	// collectsAtPass: a collector looks for the next sack on the group pass
	// after a take (R2-ENGINE-3745), else at once (DIV-6571).
	collectsAtPass bool
	// keepsWaitingScroll leaves a scroll whose cast has not begun to its unit
	// through an order whose target is gone (R2-ENGINE-5044).
	keepsWaitingScroll bool
	// attackRegroup is the unit attack order's regroup, read at the prologue
	// and at each unit's step (AI-1111, AI-CMD-054).
	attackRegroup attackRegroupRule
}

// attackRegroupRule is the data of the attack order's regroup, read by the
// World's attack regroup methods (ordermembers.go). Both games move the
// order's resolved units into one fresh order-0 Group and reset each accepted
// member (R2-ENGINE-3810); the second game also regroups a unit by itself at
// its step.
type attackRegroupRule struct {
	// vetoRegroup puts a unit whose order the veto refuses alone into a new
	// Group.
	vetoRegroup bool
	// attachLeaveStates are the actor states whose attacker leaves its Group,
	// alone, at the attach arm; moveGroupLeaves adds an attacker of a Move
	// Group. Both empty, the attach arm regroups nothing.
	attachLeaveStates []uint8
	moveGroupLeaves   bool
	// leftOut selects the unit a group's attack order leaves out: the second
	// game's player mage whose attack range is below 2, whatever its book
	// holds (R2-ENGINE-2873).
	leftOut attackLeftOutRule
}

// chooseTarget ranks an ordered candidate population without changing it;
// targetFirstEngaged alone engages each in turn and takes the first that
// leaves the actor holding a victim.
func (w *World) chooseTarget(i int, candidates []int, order uint8, ranking targetRanking) int {
	row := targetRows[ranking]
	winner, best := -1, scoreSeed
	for _, ci := range candidates {
		if ci == i {
			continue
		}
		if row.key == nil {
			w.orderAttack(i, w.entities[ci].ID)
			if w.entities[i].HasAttackTarget {
				return ci
			}
			continue
		}
		cost, ok := row.key(w, i, ci, order)
		if !ok {
			continue
		}
		if cost < best || row.ties == tieLater && cost == best {
			winner, best = ci, cost
		}
	}
	return winner
}

// targetTie is which candidate an equal key keeps.
type targetTie uint8

const (
	tieFirst targetTie = iota
	tieLater
)

// targetRow is one ranking's data: the key a candidate ranks by and whether it
// is a candidate at all, and which candidate an equal key keeps. A row without
// a key engages each candidate in turn instead.
type targetRow struct {
	key  func(w *World, i, ci int, order uint8) (int32, bool)
	ties targetTie
}

var targetRows = [...]targetRow{
	targetGroupScore: {key: func(w *World, i, ci int, order uint8) (int32, bool) {
		return w.candidateCost(i, ci, order), true
	}},
	targetTurn: {ties: tieLater, key: func(w *World, i, ci int, _ uint8) (int32, bool) {
		return facingArc(w.entities[i].Facing, w.headingBetween(w.entities[i], w.entities[ci])), true
	}},
	targetCover: {key: func(w *World, i, ci int, _ uint8) (int32, bool) {
		if w.targetVetoed(i, ci) {
			return 0, false
		}
		return int32(w.targetEdgeDistance(w.entities[i], w.entities[ci])), true
	}},
	targetIdleDistance: {ties: tieLater, key: func(w *World, i, ci int, _ uint8) (int32, bool) {
		if w.candidateCost(i, ci, orderGuard) == scoreSeed {
			return 0, false
		}
		return w.idleKey(i, ci, true)
	}},
	targetIdleReserve: {ties: tieLater, key: func(w *World, i, ci int, _ uint8) (int32, bool) {
		return w.idleKey(i, ci, false)
	}},
	targetFirstEngaged: {},
}

// idleKey is the idle rankings' key: edge distance, a flier one cell farther
// for a walker when fliers count, then the turn arc below it; nothing past the
// actor's reach ranks.
func (w *World) idleKey(i, ci int, fliersFarther bool) (int32, bool) {
	m, c := w.entities[i], w.entities[ci]
	d := int32(w.targetEdgeDistance(m, c))
	if fliersFarther && lawDomain(c.Domain) == 3 && lawDomain(m.Domain) != 3 {
		d++
	}
	if int64(d) > w.acquireReach(i) {
		return 0, false
	}
	return d<<8 + facingArc(m.Facing, w.headingBetween(m, c)), true
}

// standingFoe is the admission every foe population asks: on the map, in the
// ordinary targeting law, and hostile to owner.
func (w *World) standingFoe(owner uint32, c *Entity) bool {
	return !c.OffMap && c.OrdinaryTargetable() && w.relations.Hostile(owner, c.Owner)
}

// foeSweep is the data of one foe candidate list: whose foes, the walk order,
// and the tests a list adds around the standing admission. A nil test admits
// every entity.
type foeSweep struct {
	owner uint32
	// traversal walks the actor traversal order instead of entity order.
	traversal bool
	// skip runs before the admission and may carry state across the walk.
	skip func(ci int, c *Entity) bool
	// keep runs after the admission: centre and radius, sight, exclusions.
	keep func(ci int, c *Entity) bool
	// dead sends an admitted entity to the second list instead of the first.
	dead func(ci int, c *Entity) bool
}

// foeCandidates is the one foe candidate builder: it walks the entities once,
// admits each through standingFoe and returns the first list and the dead
// list, both in walk order.
func (w *World) foeCandidates(s foeSweep) (live, dead []int) {
	visit := func(ci int) {
		c := &w.entities[ci]
		if s.skip != nil && s.skip(ci, c) || !w.standingFoe(s.owner, c) || s.keep != nil && !s.keep(ci, c) {
			return
		}
		if s.dead != nil && s.dead(ci, c) {
			dead = append(dead, ci)
		} else {
			live = append(live, ci)
		}
	}
	if !s.traversal {
		for ci := range w.entities {
			visit(ci)
		}
		return live, dead
	}
	for _, id := range w.actorTraversalIDs() {
		if ci := indexOfEntity(w.entities, id); ci >= 0 {
			visit(ci)
		}
	}
	return live, dead
}

// targetEdgeDistance uses the current position operands (R2-ENGINE-1106).
func (w *World) targetEdgeDistance(a, b Entity) uint8 {
	ax, ay := w.actorCentre(a)
	bx, by := w.actorCentre(b)
	return edgeDistanceAt(ax, ay, bx, by, footprintSide(a.TokenSize), footprintSide(b.TokenSize))
}
