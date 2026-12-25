package sim

// spellFinishesBody is the ordinary damage population allowed to name a body
// in the 0 through -9 finishing band. Heal has its own restorative admission
// below; buffs and every other support row remain forbidden on a body.
func spellFinishesBody(rule SpellRule) bool {
	return rule.Damaging || spellArmOf(rule.arm()).drain ||
		rule.EffectKind == EffectHealth && rule.EffectMagnitude < 0
}

// spellTargetable is the rule of an automatic choice. Control Spirit's more
// specific bones-only gate is pointEffectRefusal; this predicate only preserves
// its explicit corpse route.
func spellTargetable(target Entity, rule SpellRule) bool {
	if spellArmOf(rule.arm()).controlSpirit {
		return true
	}
	if !target.OrdinaryTargetable() {
		return false
	}
	if rule.Restorative {
		return target.restorativeTargetable()
	}
	return target.Alive() || spellFinishesBody(rule)
}

// spellActsOn is the rule of a cast's release and application: a body takes
// every spell but Heal and Drain Life until its teardown (MAGIC-872,
// R2-ENGINE-3819), and a unit off the map what reachesUnit says.
func (w *World) spellActsOn(target Entity, rule SpellRule) bool {
	if !w.reachesUnit(&target) {
		return false
	}
	if spellTargetable(target, rule) {
		return true
	}
	return !rule.Restorative && !spellArmOf(rule.arm()).drain && untornActor(&target)
}

// spellOrderable is the rule of a cast order: it tests no health, so it takes
// any body until its teardown, also one its spell then leaves as it is
// (MAGIC-340, MAGIC-541).
func (w *World) spellOrderable(target Entity, rule SpellRule) bool {
	return spellTargetable(target, rule) || untornActor(&target)
}

// spellIDTargetable applies spellActsOn to a stored pending id. An unknown
// row is retained while its target is alive for backward compatibility, but it
// cannot claim a body as a support-or-damage guess. The explicit Control Spirit
// id remains retained even when its table is supplied later by a caller.
func (w *World) spellIDTargetable(target Entity, spell uint32) bool {
	if w.spellIDTakesBody(int64(spell)) {
		return true
	}
	rule, ok := w.findSpell(spell)
	if !ok {
		return target.Alive()
	}
	return w.spellActsOn(target, rule)
}

// standDownFromBodies closes the AI slot for every attacker still holding a
// victim past -10: until this slot he pursues and strikes the body (AI-374,
// AI-636, AI-1114, R2-ENGINE-1925, R2-ENGINE-2911).
func (w *World) standDownFromBodies() {
	for i := range w.entities {
		e := &w.entities[i]
		if !e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit || e.HasPendingAttackTarget || e.PendingOrder.Kind != PendingNone {
			continue
		}
		if ti := indexOfEntity(w.entities, e.AttackTarget); ti >= 0 && !w.entities[ti].OrdinaryTargetable() {
			w.releaseFromBody(i)
		}
	}
}

// clearInvalidTargetReferences removes every action that can no longer name
// target. Attack and pursuit survive through -9. From -10 on a queued victim is
// dropped, an active one stays until the attacker's AI slot
// (standDownFromBodies), a cast order stays while spellOrderable takes the body,
// and an unpaid wind-up and a script cast while spellActsOn does. A player's
// own cast (handCast) and a paid wind-up run to their release (MAGIC-949,
// MAGIC-540, DIV-3161). Control Spirit retains its separate corpse route.
func (w *World) clearInvalidTargetReferences(target EntityID) {
	ti := indexOfEntity(w.entities, target)
	if ti < 0 {
		return
	}
	targetState := w.entities[ti]
	for i := range w.entities {
		if !targetState.OrdinaryTargetable() && w.entities[i].HasPendingAttackTarget && w.entities[i].PendingAttackTargetKind == AttackTargetUnit && w.entities[i].PendingAttackTarget == target {
			w.entities[i].clearPendingAttack()
		}
	}

	books, walkers := w.bookCasts[:0], []bookCast(nil)
	for _, cast := range w.bookCasts {
		// A lost target ends the wind-up aimed at it, or else the order.
		f := cast.order()
		if cast.Phase == bookCharging {
			f = cast.flight()
		}
		if !f.AtCell && f.Target == target {
			rule, known := w.findSpell(uint32(f.Spell))
			drop := !w.spellIDTargetable(targetState, uint32(f.Spell))
			if known {
				if drop = !rule.Restorative && !spellTargetable(targetState, rule); drop {
					if cast.Phase == bookCharging {
						drop = !w.spellActsOn(targetState, rule)
					} else {
						drop = !w.spellOrderable(targetState, rule)
					}
				}
			}
			if drop && !cast.Paid && !w.handCast(indexOfEntity(w.entities, cast.Caster), cast) {
				switch cast.Phase {
				case bookApproach:
					walkers = append(walkers, cast)
				case bookRelaxing:
					if ci := indexOfEntity(w.entities, cast.Caster); ci >= 0 {
						w.entities[ci].CastWait = cast.relaxSteps()
					}
				}
				continue
			}
		}
		books = append(books, cast)
	}
	w.bookCasts = books
	// A caster walking to its lost target's cell stands; a pursuer's attack
	// order ended above.
	for _, c := range walkers {
		if ci := indexOfEntity(w.entities, c.Caster); ci >= 0 && !w.castApproachPursues(w.entities[ci]) {
			w.standCaster(ci, c)
		}
	}

	scripts := w.casts[:0]
	for _, cast := range w.casts {
		if cast.AtUnit && cast.Target == target && !w.spellIDTargetable(targetState, uint32(cast.Spell)) {
			continue
		}
		scripts = append(scripts, cast)
	}
	w.casts = scripts
}

// normaliseTargetReferences accepts old forms whose references were legal when
// written, then removes every action that cannot run under the current target
// state. It deliberately preserves attack finishing and Control Spirit.
func (w *World) normaliseTargetReferences() {
	for i := range w.entities {
		if !w.entities[i].Alive() {
			w.clearInvalidTargetReferences(w.entities[i].ID)
		}
	}
}
