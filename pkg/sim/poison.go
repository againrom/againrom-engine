package sim

import (
	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// ANIM-074: Token8 uses its own direct HP writer. The signed water protection
// is not clamped, and zero protection bypasses the rounding conversion.
func poisonDamage(magnitude, protection int32) int64 {
	damage := -int64(magnitude)
	if protection != 0 {
		damage = (damage*(100-int64(protection)) + 50) / 100
	}
	return damage
}

// poisonMagnitudeUnder is rule's health change a pulse at power before Water
// protection: the row's own scaling, or a mod's magnitude formula. times
// multiplies it before the cut to a whole number.
func poisonMagnitudeUnder(row *spellRow, r Rules, rule SpellRule, power, times int32) int32 {
	if m, ok := magnitudeUnder(r, rule, int32(uint8(power))); ok {
		return intmath.Clamp32(int64(m) * int64(times))
	}
	return row.poisonOf(intmath.Clamp32(int64(rule.EffectMagnitude)*int64(times)), power)
}

// StruckEffect is what a weapon's effect on the struck unit alone comes to:
// the health one pulse takes from a unit with no protection, and the ticks it
// lasts.
func StruckEffect(game rules.SpellGame, r Rules, rule SpellRule, power int32) (loss int64, ticks uint16) {
	row := spellRowOf(game)
	return poisonDamage(poisonMagnitudeUnder(row, r, rule, power, 1), 0), spellDurationOf(row, r, rule, power, durationEffect)
}

// applyPoisonAttachment puts one poison tick on the target. The tick tests no
// health of the target (MAGIC-399, ANIM-074, MAGIC-454): a fallen unit keeps
// losing health below zero until the record runs out or the body is torn
// down, where every attachment of the body expires (expireBodyAttachments).
func (w *World) applyPoisonAttachment(index, target int) {
	effect := w.attached[index]
	defer w.quietly(effect.Script)()
	damage := poisonDamage(effect.Magnitude, w.entities[target].Protection[1])
	// The caster is read before the write: his own poison may fell him.
	caster, listens := -1, w.rules.Listens(rules.Damage)
	if listens || w.rules.Listens(rules.BeforeDamage) {
		caster = w.effectCaster(&effect)
	}
	damage, _ = w.dealt(caster, target, harm{lossPoison, effect.Spell, poisonDamage(effect.Magnitude, 0), damage})
	if damage == 0 {
		return
	}
	// This branch does not invoke the potion/derive dispatcher or cap HP at
	// MaxHP. The ordinary presentation delta sees no hit for a computed zero.
	before := w.entities[target].HP
	previous := w.entities[target]
	waits := previous.readyForTeardown()
	w.entities[target].setCurrentHealth(intmath.Clamp32(int64(before) - damage))
	if listens || w.scripted.facts.running.on {
		w.noteLoss(caster, target, &previous, lossPoison, effect.Spell)
	}
	w.reportHealthMessage(previous, target)
	w.awardPoisonTick(index, target, damage)
	if w.rules.Listens(rules.Experience) {
		target = indexOfEntity(w.entities, previous.ID)
		if target < 0 {
			return
		}
	}
	// A dying body this raises above 0 takes no reset of a heal: it keeps its
	// dying mark, halved defence, countdown and pending order, and its next
	// tick runs that order (UNIT-699).
	w.clearMoved(target, waits)
}
