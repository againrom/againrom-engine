package sim

import (
	"slices"

	"againrom/pkg/rules"
)

const (
	ruleClearPath             = rules.ClearingPath
	clearTries                = 10
	clearStrike               = clearTries + 1
	clearFriend               = clearStrike + directions
	clearLimit                = clearFriend + directions
	clearPathFormVersion byte = 182
)

func (e *Entity) clearingPath() bool { return e.ClearPath >= clearStrike }
func (e *Entity) clearingAlly() bool { return e.ClearPath >= clearFriend }

var clearPathRows = entityFact{
	version: clearPathFormVersion, what: "clear path", size: entityIndexLen + 1,
	held: func(w *World, i int) bool { return w.entities[i].ClearPath != 0 },
	put:  func(e *Entity, b []byte) []byte { return append(b, e.ClearPath) },
	take: func(_ *World, e *Entity, row []byte) bool {
		e.ClearPath = row[0]
		return e.ClearPath != 0 && e.ClearPath < clearLimit
	},
}.section()

type clearProbe struct {
	at   cell
	body int
}

func (w *World) clearCount(s *routeScratch, i, layer int, x, y int32) int32 {
	b := s.bodies[i]
	if b.loaded {
		if w.currentSlotOwns(b.id, layer, x, y) {
			return 1
		}
		return 0
	}
	var count int32
	if b.layer == layer {
		for _, c := range b.at[:b.n] {
			if footprintsOverlap(x, y, 0, c.x, c.y, b.side) {
				count++
			}
		}
	}
	return count
}

func (w *World) clearDiscount(s *routeScratch, i, layer int, x, y int32) (int32, bool, bool) {
	e := &w.entities[i]
	n := w.clearCount(s, i, layer, x, y)
	if s.claims[i].covers(e.ID, x, y) && !w.currentSlotOwns(e.ID, layer, x, y) {
		n++
	}
	key, ok := savedPlaneKey(x, y)
	if !ok || n == 0 {
		return n, false, true
	}
	owns := false
	if c := w.motionCell(key); c != nil {
		entry := motionSlot(c, layer)
		owns = entry.Bound && entry.Entity == e.ID
		if cellSlotTaken(*entry) && !owns {
			return 0, false, false
		}
	}
	if f := w.footprintSlot(key, layer); f != nil && (f.Bound || f.Key != 0) && (!f.Bound || f.Entity != e.ID) {
		return 0, false, false
	}
	if c, held := e.heldCell(); held && e.Stride.felled() && footprintsOverlap(x, y, 0, c.x, c.y, e.TokenSize) {
		owns = true
	}
	return n, owns || w.ownsSavedFootprint(e.ID, layer, key), true
}

func (w *World) clearBlocker(s *routeScratch, i int, head cell) int {
	a := &w.entities[i]
	probe := clearProbe{body: -1}
	if cellOf(a).chebyshevTo(head) != 1 || !w.terrainOpenSize(a.Domain, a.TokenSize, head.x, head.y) ||
		w.cellsOpenExcept(s, i, head.x, head.y, a.TokenSize, true, &probe) {
		return -1
	}
	layer := a.Domain.layer()
	for j := range w.entities {
		if j == i {
			continue
		}
		if other := &w.entities[j]; !a.clearingPath() && other.clearingPath() {
			k := indexOfEntity(w.entities, other.AttackTarget)
			if k >= 0 && w.clearCount(s, k, layer, probe.at.x, probe.at.y) > 0 {
				return -1
			}
		}
		if w.clearCount(s, j, layer, probe.at.x, probe.at.y) > 0 {
			if probe.body >= 0 {
				return -1
			}
			probe.body = j
		}
	}
	if probe.body < 0 {
		return -1
	}
	b := &w.entities[probe.body]
	if !b.Restorable() || b.Undying || b.Decay != DecayFallen || b.CorpseDecayed || b.OffMap || b.Domain.layer() != layer ||
		!w.withinAttackRange(i, probe.body) || !w.blowInReach(*a, *b) || w.targetVetoed(i, probe.body) ||
		!w.actorSeesEntity(i, probe.body) || !w.cellsOpenExcept(s, i, head.x, head.y, a.TokenSize, true, &probe) {
		return -1
	}
	return probe.body
}

func (w *World) clearFighter(i int) bool {
	a := &w.entities[i]
	if !a.Alive() || a.OffMap || a.Reach != 1 || a.WeaponSpell != 0 || a.Transit != 0 || a.HasEscortTarget ||
		a.PendingOrder.Kind != PendingNone || a.Retreat.Known || skillMage(*a) || w.armsDamage(*a) || !w.computerControlledUnit(*a) ||
		w.HumanOwner(a.Owner) || w.savedGroupFor(a.ID) == nil {
		return false
	}
	if m := w.motionFor(a.ID); m != nil && m.Current && (!m.Position.centred() || w.motionActive(a.ID)) {
		return false
	}
	o := w.orderState(a)
	return !w.castHolds(i, waitCastAction) && !o.approaching() && !o.refused()
}

func (w *World) clearEnemy(i, j int) bool {
	return j >= 0 && j != i && w.entities[j].Living() && w.standingFoe(w.entities[i].Owner, &w.entities[j]) &&
		!w.invisibleToActor(i, j) && !w.targetVetoed(i, j)
}

func (w *World) offerClearPath(s *routeScratch, i, enemy int, head cell) bool {
	a := &w.entities[i]
	d := w.rules.Decision(ruleClearPath)
	if w.ruleCalls[ruleClearPath] >= d.Calls || !w.attackerRefusable(i) || a.PursuitIdle || a.Turning() ||
		a.HasPendingAttackTarget || a.AttackTarget != w.entities[enemy].ID ||
		!w.clearFighter(i) || !w.clearEnemy(i, enemy) {
		return false
	}
	j := w.clearBlocker(s, i, head)
	if j < 0 {
		return false
	}
	b := &w.entities[j]
	ally := w.ownOrAllied(a, b)
	if b.ClearPath >= clearTries || !ally && !w.hostileTo(a, b) || slices.Contains(s.clearOffers, b.ID) {
		return false
	}
	s.clearOffers = append(s.clearOffers, b.ID)
	event := rules.Event{By: new(int), Tick: w.tick, Hero: ruleUnit(a), NoHero: true, Enemy: ruleUnit(&w.entities[enemy]), Fallen: ruleUnit(b), Ally: ally}
	answer := w.askRule(ruleClearPath, d, event, nil)
	if answer != 1 {
		return false
	}
	if d.Trace != nil {
		d.Trace(event, answer, 0)
	}
	// The script may have changed the fighter: his sight must still find the body.
	if w.scripted.acted && (w.removedNow(a.ID) || w.removedNow(w.entities[enemy].ID) || w.scripted.felled > 0 && !w.entities[enemy].Living() || w.clearBlocker(s, i, head) != j) || !w.attachAttack(i, b.ID, AttackTargetUnit, false) {
		return false
	}
	a.ClearPath = clearStrike + uint8(FacingDir(cellHeading(a.X, a.Y, head.x, head.y)))
	if ally {
		a.ClearPath += directions
	}
	a.PendingAttackTarget, a.HasPendingAttackTarget = w.entities[enemy].ID, true
	b.ClearPath++
	return true
}

func (w *World) keepClearPath(s *routeScratch, i int) bool {
	a := &w.entities[i]
	if !a.HasAttackTarget || a.AttackTargetKind != AttackTargetUnit || !a.HasPendingAttackTarget ||
		a.PendingAttackTargetKind != AttackTargetUnit || a.PendingAttackRow != QueuedWalks ||
		a.PursuitIdle || a.AcquirePursuit || !w.clearEnemy(i, indexOfEntity(w.entities, a.PendingAttackTarget)) {
		return false
	}
	// Only carried strikes can conflict. A fresh offer already excluded other holders.
	if !slices.Contains(s.clearOffers, a.AttackTarget) {
		if slices.Contains(s.clearStrikes, a.AttackTarget) {
			return false
		}
		s.clearStrikes = append(s.clearStrikes, a.AttackTarget)
	}
	if a.AttackPhase == AttackBoundaryTwo || a.AttackPhase == AttackCasting || !w.clearFighter(i) {
		return false
	}
	j := indexOfEntity(w.entities, a.AttackTarget)
	if j < 0 {
		return false
	}
	b := &w.entities[j]
	if b.ClearPath == 0 || b.clearingPath() {
		return false
	}
	// The blow itself can put the body beyond healing. Keep its recovery.
	if a.AttackPhase == AttackRelaxing || a.AttackPhase == AttackBoundaryOne {
		return !b.Alive() && !b.OffMap && b.Decay == DecayFallen && !b.CorpseDecayed
	}
	offset := stepOf[(a.ClearPath-clearStrike)%directions]
	return w.clearBlocker(s, i, cell{a.X + offset[0], a.Y + offset[1]}) == j &&
		(a.clearingAlly() && w.ownOrAllied(a, b) || !a.clearingAlly() && w.hostileTo(a, b))
}

func (w *World) endClearPath(i int) {
	a := &w.entities[i]
	a.clearActiveAttack()
	if !w.clearEnemy(i, indexOfEntity(w.entities, a.PendingAttackTarget)) {
		a.clearPendingAttack()
	}
}

func (w *World) resetClearPath(i int) {
	b := &w.entities[i]
	if b.ClearPath == 0 {
		return
	}
	b.ClearPath = 0
	for k := range w.entities {
		if a := &w.entities[k]; a.clearingPath() && a.AttackTarget == b.ID {
			w.endClearPath(k)
		}
	}
}
