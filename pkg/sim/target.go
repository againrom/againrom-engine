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

// spellActsOn is the rule of a cast's release and application (MAGIC-872):
// where the game says so, a body takes every spell but Heal and Drain Life
// until its teardown.
func (w *World) spellActsOn(target Entity, rule SpellRule) bool {
	if spellTargetable(target, rule) {
		return true
	}
	return w.game.spellsActOnBodies && !rule.Restorative && !spellArmOf(rule.arm()).drain && untornActor(&target)
}

// spellOrderable is the rule of a cast order: it takes what the spell acts
// on, and ends at health -10 as an attack order does (DIV-2018).
func (w *World) spellOrderable(target Entity, rule SpellRule) bool {
	return spellTargetable(target, rule) || target.OrdinaryTargetable() && w.spellActsOn(target, rule)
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

// endAttackOrder stands attacker i down from its unit attack order.
func (w *World) endAttackOrder(i int) {
	w.entities[i].clearActiveAttack()
	w.clearOrder(i)
	if _, _, pending := w.entities[i].RequestedAttackTarget(); !w.game.nativeTargetOrders && w.entities[i].Alive() && !pending && !w.entities[i].PendingOrder.IsCastRow() {
		w.stopTargetOrder(i)
	}
}

// endAttackOnBody ends attacker i's order after a swing landed on body ti:
// when the original stands the swing down is Unknown, so the engine does.
func (w *World) endAttackOnBody(i, ti int) {
	if w.game.blow.landsOnBody && !w.entities[ti].OrdinaryTargetable() {
		w.endAttackOrder(i)
	}
}

// windUpLandsOnBody reports a swing already counting down that the build lets
// land on a body another fighter took to -10 (blowRule.landsOnBody).
func (w *World) windUpLandsOnBody(a Entity) bool {
	return w.game.blow.landsOnBody && a.AttackPhase == AttackCharging && a.AttackCountdown > 0
}

// clearInvalidTargetReferences removes every action that can no longer name
// target. Attack, pursuit and the cast orders spellOrderable takes survive
// through -9. From -10 on, a cast in its wind-up and a script cast stay while
// spellActsOn takes the body. Control Spirit retains its separate corpse route.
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
		if !w.entities[i].HasAttackTarget || w.entities[i].AttackTargetKind != AttackTargetUnit || w.entities[i].AttackTarget != target {
			continue
		}
		if targetState.OrdinaryTargetable() || w.windUpLandsOnBody(w.entities[i]) {
			continue
		}
		w.endAttackOrder(i)
	}

	books, walkers := w.bookCasts[:0], []EntityID(nil)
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
				drop = castPayRules[w.game.castPay].dropsTarget(targetState, rule)
				if drop {
					if cast.Phase == bookCharging {
						drop = !w.spellActsOn(targetState, rule)
					} else {
						drop = !w.spellOrderable(targetState, rule)
					}
				}
			}
			if drop {
				if cast.Phase == bookApproach {
					walkers = append(walkers, cast.Caster)
				}
				continue
			}
		}
		books = append(books, cast)
	}
	w.bookCasts = books
	// A caster walking to its lost target's cell stands; a pursuer's attack
	// order ended above.
	for _, id := range walkers {
		if ci := indexOfEntity(w.entities, id); ci >= 0 && !w.castApproachPursues(w.entities[ci]) {
			w.standCaster(ci)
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
