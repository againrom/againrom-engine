package sim

import "againrom/pkg/intmath"

// AttackTargetKind tags the handle stored in Entity.AttackTarget. Unit and
// structure handles overlap, including zero. The zero tag preserves old saves.
type AttackTargetKind uint8

const (
	AttackTargetUnit AttackTargetKind = iota
	AttackTargetStructure
)

// physicalTarget is the owner-directed admission/lifetime policy (DIV-547). UNIT-STRUCTORDER-062 proves the conditional pointer path, not all
// class admissions; UNIT-STRUCTSTOP-066 leaves destruction scheduling Unknown.
func (s Structure) physicalTarget() bool {
	return int16(s.Field42) > 0 && s.Width > 0 && s.Height > 0 && s.Attach&1 != 0
}

func (w *World) attackStructure(e Entity) (Structure, bool) {
	i := indexOfStructure(w.structures, StructureID(e.AttackTarget))
	if i < 0 || !w.structures[i].physicalTarget() {
		return Structure{}, false
	}
	return w.structures[i], true
}

// struckStructure is the Building e's cycle stands on: one that stands, or a
// ruin until the cycle loaded on it has run through its recovery.
func (w *World) struckStructure(e Entity) (Structure, bool) {
	if s, ok := w.attackStructure(e); ok || e.AttackPhase == AttackReady {
		return s, ok
	}
	i := indexOfStructure(w.structures, StructureID(e.AttackTarget))
	if i < 0 {
		return Structure{}, false
	}
	return w.structures[i], true
}

// Building's combat token is one, independent of its blocking rectangle
// (UNIT-STRUCTREACH-063). This adapter carries geometry only, never identity,
// health, equipment or a place in the unit list.
func structurePosition(s Structure) Entity { return Entity{X: s.Col, Y: s.Row, TokenSize: 1} }

func (w *World) approachStructure(scratch *routeScratch, i int) {
	s, ok := w.struckStructure(w.entities[i])
	if !ok {
		w.entities[i].clearActiveAttack()
		w.restAt(scratch, i)
		return
	}
	if !s.physicalTarget() {
		return // the recovery of the last blow is stood out where it fell
	}
	if InStructureReach(w.entities[i], s) {
		w.turnToStructure(i, s)
		w.restAt(scratch, i)
		return
	}
	// The anchor is a static obstruction, unlike an occupied unit cell. Choose
	// a reachable firing position inside combat reach, not the footprint edge.
	// Preserve that destination during the walk. This bounded deterministic
	// routing policy is ours; original multi-cell approach success is Unknown.
	a := w.entities[i]
	if a.HasTarget {
		at := a
		at.X, at.Y = a.TargetX, a.TargetY
		if InStructureReach(at, s) && w.open(scratch, terrainRelation, i, at.X, at.Y) {
			return
		}
	}
	reaches := func(at cell) bool {
		e := a
		e.X, e.Y = at.x, at.y
		return InStructureReach(e, s)
	}
	if w.approachCell(scratch, i, cell{s.Col, s.Row}, structureAttackRadius(a), reaches) {
		return
	}
	// A completely unreachable target cannot run an eternal ready cycle.
	w.entities[i].clearAttack()
	w.restAt(scratch, i)
}

// Inverting the whole-cell strike predicate gives Reach + floor(TokenSize/2)
// for a size-one target. Reach alone omits valid firing cells for large actors.
// Keep the bounds wide, then still test exact reach and the complete footprint.
func structureAttackRadius(a Entity) int64 {
	return int64(a.Reach) + int64(max(1, a.TokenSize))/2
}

// InStructureReach is also the presentation's read-only reach predicate.
func InStructureReach(a Entity, s Structure) bool {
	return structureStrikeDistance(a, s) <= int32(a.Reach)
}

func structureStrikeDistance(a Entity, s Structure) int32 {
	return strikeDistanceFrom(structureReachSource, nil, a, structurePosition(s))
}

// releaseStructureSpell ends a weapon cast at a Building without mana. A
// damaging Spell waits in the world's list as at a unit, then takes the Building
// rule's damage (MAGIC-516, MAGIC-531, MAGIC-939, R2-ENGINE-5642, R2-ENGINE-6251);
// another Spell does nothing. An area Spell falls on its cell (MAGIC-571).
func (w *World) releaseStructureSpell(ai int, rule SpellRule, obs *castObs) {
	a := w.entities[ai]
	si := indexOfStructure(w.structures, StructureID(a.AttackTarget))
	if si < 0 || flightWithoutSpeedRefusal(rule) != "" {
		return
	}
	s := &w.structures[si]
	power := a.WeaponSpellLevel
	if rule.Area {
		rule.itemCast = true
		if !spellApplicable(rule) {
			return
		}
		if _, landed := w.landCast(castSource{ci: ai, caster: a.ID, hasCaster: true, fromX: a.X, fromY: a.Y},
			rule, power, -1, s.Col, s.Row, obs); !landed {
			return
		}
		if ai = indexOfEntity(w.entities, a.ID); ai < 0 {
			return
		}
	} else if rule.Damaging && rule.TargetsUnit && int16(s.Field42) > 0 {
		power = min(max(power, 0), spellPowerMax)
		if rule.Delivery == 0 {
			w.applyStructureSpell(s, rule, power)
		} else {
			w.queueSpellDelivery(spellDelivery{Target: EntityID(s.ID), TargetKind: AttackTargetStructure, Caster: a.ID, HasCaster: true,
				FromX: a.X, FromY: a.Y, X: s.Col, Y: s.Row, Rule: rule, Power: power, Released: rule.Delivery == 1})
		}
	}
	w.markSpellEffect(ai, rule.ID)
	obs.recordAt(w, ai, rule, s.Col, s.Row)
	if obs != nil {
		obs.casts[len(obs.casts)-1].Weapon = true
	}
	w.endFallenStructureAttacks(si)
}

// Physical blows subtract a word (UNIT-STRUCTDAMAGE-064,
// UNIT-STRUCTDELIVERY-065).
func (w *World) resolveStructureBlow(ai int) {
	a := w.entities[ai]
	si := indexOfStructure(w.structures, StructureID(a.AttackTarget))
	if si < 0 || !a.Alive() || !InStructureReach(a, w.structures[si]) {
		return
	}
	s := &w.structures[si]
	if s.MaxHealth == 0 || a.SecondaryDamage.Spread == 0 || int16(s.Field42) <= 0 {
		return
	}
	damage := int32(a.SecondaryDamage.Base) + w.uniform(int32(a.SecondaryDamage.Spread)) - 5
	if damage <= 0 {
		return
	}
	w.removeBuildingCastersOn(s, damage)
	s.Field42 = intmath.Word(intmath.Add32(int32(int16(s.Field42)), -damage))
	w.endFallenStructureAttacks(si)
}

// endFallenStructureAttacks keeps the HP-to-ruin policy: it ends every attack
// on a fallen structure that has no cycle loaded, and no blow takes health
// from a ruin. A loaded cycle keeps its victim through the blow and its
// recovery, which follow on every path (HERO-198, R2-ENGINE-1262), and ends
// where the next one would load (advanceAttack). Original whole-world teardown
// is Unknown.
func (w *World) endFallenStructureAttacks(si int) {
	if int16(w.structures[si].Field42) > 0 {
		return
	}
	target := EntityID(w.structures[si].ID)
	for i := range w.entities {
		e := &w.entities[i]
		if e.HasPendingAttackTarget && e.PendingAttackTargetKind == AttackTargetStructure && e.PendingAttackTarget == target {
			e.clearPendingAttack()
		}
		if e.HasAttackTarget && e.AttackPhase == AttackReady && e.AttackTargetKind == AttackTargetStructure && e.AttackTarget == target {
			e.clearActiveAttack()
			w.clearOrder(i)
		}
	}
}
