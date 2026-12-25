package sim

import "math"

// sourceHasDefinition is the simulation's canonical counterpart of the
// original source-definition pointer. A nonzero TypeID is a resolved actor
// definition; zero is the unresolved/plain constructor state.
func sourceHasDefinition(e Entity) bool { return e.TypeID != 0 }

// resolveDamageAttribution is the shared damage resolver's pre-envelope
// writer. Missing source or definition retains history. A resolved source with
// no owner clears only the pointer. An owned source becomes the credit; a mage
// carries the damage kind while a fighter writes zero.
func (w *World) resolveDamageAttribution(ci, ti int, damageKind int8) {
	if ci < 0 || ci >= len(w.entities) || ti < 0 || ti >= len(w.entities) {
		return
	}
	source := &w.entities[ci]
	target := &w.entities[ti]
	if !sourceHasDefinition(*source) {
		return
	}
	if source.Owner == 0 {
		target.clearKillCredit()
		return
	}
	target.KillCreditSource = source.ID
	target.HasKillCredit = true
	if skillMage(*source) {
		target.KillCreditSpell = damageKind
	} else {
		target.KillCreditSpell = 0
	}
}

// blowKind is the damage kind a blow hands the resolver: the attacker's live
// element kind, 1..5 for a Fire..Astral triple and 0 with none, so a mage's
// blow kill trains the School of that Spells row (MAGIC-639, R2-ENGINE-3567).
// A worn element of 0-0 damage counts too; the worn things name it.
func (w *World) blowKind(ai int) int8 {
	if d := w.entities[ai].SecondaryDamage; d != (SecondaryDamage{}) {
		return int8(d.Selector) + 1
	}
	kind := int8(0)
	if ai < len(w.equipment) {
		for _, worn := range w.equipment[ai] {
			for _, e := range worn.Effects {
				if e.Kind >= 44 && e.Kind <= 48 {
					kind = int8(e.Kind - 43)
				}
			}
		}
	}
	return kind
}

// pointAttribution is the non-Defensive PointEffect tail. Drain Life builds no
// point envelope and bypasses it. Definition loss clears prior credit; an
// ownerless but still defined caster retains it. The tail then runs the blow
// hook with the caster, whether or not the child did damage (MAGIC-643, AI-650,
// R2-ENGINE-1578).
func (w *World) pointAttribution(ci, ti int, rule SpellRule) {
	if spellArmOf(rule.arm()).drain || rule.Defensive || ci < 0 || ci >= len(w.entities) || ti < 0 || ti >= len(w.entities) {
		return
	}
	source := &w.entities[ci]
	target := &w.entities[ti]
	if rule.HealHostile && source.Owner != target.Owner && w.hostileTo(source, target) {
		return
	}
	if !sourceHasDefinition(*source) {
		target.KillCreditSource = 0
		target.HasKillCredit = false
		return
	}
	if source.Owner == 0 {
		return
	}
	target.KillCreditSource = source.ID
	target.HasKillCredit = true
	w.tailSpell(target, rule)
	w.flipOnBlow(ci, ti, blowDirect)
}

// areaAttribution is the distinct AreaEffect tail. Wall of Earth and Light do
// not reach it. Every canonical movement domain maps to the original nonzero
// byte range (our zero value is ground, not the original null domain), so the
// unsigned nonzero gate admits all three defined Domain values. Unlike point,
// either definition or owner loss clears prior credit. The second game's
// Darkness otherwise leaves the credit as it was (R2-ENGINE-985).
func (w *World) areaAttribution(ci, ti int, rule SpellRule) {
	if areaRow(rule.arm()).unattributed || ci < 0 || ci >= len(w.entities) || ti < 0 || ti >= len(w.entities) {
		return
	}
	if uint8(w.entities[ti].Domain)+1 == 0 { // unsigned gate; custom 0xff wraps to zero
		return
	}
	source := &w.entities[ci]
	target := &w.entities[ti]
	if !sourceHasDefinition(*source) || source.Owner == 0 {
		target.KillCreditSource = 0
		target.HasKillCredit = false
		return
	}
	if w.game.areaKeepsCredit && areaRow(rule.arm()).keepsCredit {
		return
	}
	target.KillCreditSource = source.ID
	target.HasKillCredit = true
	w.tailSpell(target, rule)
}

// tailSpell is the kill spell a point or area tail writes over the
// resolver's kind: the spell id, in both games (MAGIC-637, MAGIC-638,
// R2-ENGINE-3565, R2-ENGINE-3566).
func (w *World) tailSpell(target *Entity, rule SpellRule) {
	target.KillCreditSpell = int8(rule.ID)
}

// awardKill pays and counts the death of torn-down body i, once, after every
// award for a blow.
func (w *World) awardKill(i int) {
	w.innEscortDeath(w.entities[i])
	w.innKillDeath(w.entities[i])
	w.recordDiaryKill(i)
	w.payKill(i)
	w.processKillCredit(i)
	reached := w.scoreKill(i)
	w.dropRune(i)
	if reached {
		w.endArenaRound(RoundScoreReached)
	}
}

// payKill gives the player of a living hero-typed killer gold for a creature
// killed on a map for several players: as much as its experience value, beside
// what falls to the ground. A person's death and a kill by a creature pay
// nothing (R2-ENGINE-6587). A mod may give a creature a value below 1, which
// pays nothing, or one the purse has no room for.
func (w *World) payKill(ti int) {
	dead := &w.entities[ti]
	award := dead.ExperienceValue()
	if !w.build.SessionMap || !dead.HasKillCredit || dead.holdsHumanExperienceValue() || award < 1 {
		return
	}
	ci := indexOfEntity(w.entities, dead.KillCreditSource)
	if ci < 0 {
		return
	}
	if killer := &w.entities[ci]; InPersistBand(killer.TypeID) && killer.InLife(LifeNonNegative) {
		w.creditMoney(killer.Owner, min(uint32(award), math.MaxUint32-w.Purse(killer.Owner)))
	}
}

func (w *World) processKillCredit(ti int) {
	target := &w.entities[ti]
	if target.Owner == 0 || !target.HasKillCredit {
		return
	}
	ci := indexOfEntity(w.entities, target.KillCreditSource)
	if ci < 0 {
		return
	}
	// The award is called for a killer whose health is not below zero
	// (HERO-XPKILL-203, R2-ENGINE-1158). In the second game a non-mage is paid
	// only with spell 0; a mage's kill with spell 0 names no skill, so the
	// award refuses it, and the call still counts the victim's kind
	// (R2-ENGINE-1157). A mage's spell with no row makes no call.
	award := w.game.skillAward
	mage := skillMage(w.entities[ci])
	if !w.entities[ci].InLife(LifeNonNegative) || award.spellNeedsMage && !mage && target.KillCreditSpell != 0 {
		return
	}
	named := int32(0)
	if mage && target.KillCreditSpell != 0 {
		id := int32(target.KillCreditSpell)
		if id <= 0 {
			return
		}
		rule, ok := w.findSpell(uint32(id))
		if !ok {
			return
		}
		named = int32(rule.School)
	}
	w.awardSkill(ci, named, int64(target.ExperienceValue())/2, ti)
	w.countVictimKind(ci, ti)
}
