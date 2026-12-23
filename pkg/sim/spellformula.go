package sim

import "againrom/pkg/rules"

type SpellFormulaSet = rules.SpellFormulaSet

const (
	FormulaPower     = rules.FormulaPower
	FormulaDamage    = rules.FormulaDamage
	FormulaRange     = rules.FormulaRange
	FormulaDuration  = rules.FormulaDuration
	FormulaMagnitude = rules.FormulaMagnitude
)

func spellPowerUnder(r Rules, rule SpellRule, level, mind int32) int32 {
	if v, ok := r.SpellFormulaAt(rules.FormulaPower, rule.ID, level+mind); ok {
		return v
	}
	return spellPower(level, mind)
}

// SpellPowerOf is the power a cast of rule takes at school skill level and
// Mind under the rule set r: the row's power table when it has one, else
// level plus Mind less 30 held to 0..255 (MAGIC-POWER-004, R2-ENGINE-020,
// DIV-2221).
func SpellPowerOf(r Rules, rule SpellRule, level, mind int32) int32 {
	return spellPowerUnder(r, rule, level, mind)
}

// SpellDamagePair is the damage interval a cast at power rolls in: the base
// and the base plus the spread, a negative spread read as zero as the
// damage and heal resolvers read it.
func SpellDamagePair(game rules.SpellGame, r Rules, rule SpellRule, power int32) (minimum, maximum int64) {
	base, spread := spellRowOf(game).damageUnder(r, rule, power)
	return base, base + max(spread, 0)
}

// spellDamageExceedsPayload reports a pair the two bytes of a saved payload do
// not hold: the cast in flight keeps its row and power in place of them.
func spellDamageExceedsPayload(s *spellRow, r Rules, rule SpellRule, power int32) bool {
	if !rule.Damaging {
		return false
	}
	base, spread := s.damageUnder(r, rule, power)
	return base > 255 || spread > 255
}

// pointMagnitude is the magnitude rule's effect takes at power under the rule
// set r: its magnitude table where the arm reads one, else the arm's own.
// Magnitudes read the power's low byte; Poison reads the signed word.
func (s *spellRow) pointMagnitude(r Rules, rule SpellRule, power int32) int32 {
	arm, low := spellArmOf(rule.arm()), int32(uint8(power))
	mag, reads := rule.EffectMagnitude, arm.formulaMagnitude
	if arm.own.kind != EffectNone {
		mag, reads = 1, arm.own.scaled
		if reads {
			mag = ownScaledMagnitude(low)
		}
	} else {
		if arm.magnitude != nil {
			mag = arm.magnitude(mag, low)
		}
		if arm.poisonScaled {
			return poisonMagnitudeUnder(s, r, rule, power)
		}
	}
	if m, ok := magnitudeUnder(r, rule, low); ok && reads {
		return m
	}
	return mag
}

// SpellFormulaCast is the number a cast of rule takes at index of formula
// table f under the rule set r: the power at that sum of skill and Mind, or
// at that power the damage interval, the range, the duration in ticks or the
// magnitude. A single number is both ends of the interval. Heal and Drain Life
// roll from one above their base (fromOne).
func SpellFormulaCast(game rules.SpellGame, r Rules, rule SpellRule, f rules.SpellFormula, index int32) (lo, hi int64) {
	s := spellRowOf(game)
	var v int64
	switch f {
	case FormulaPower:
		v = int64(SpellPowerOf(r, rule, index, 0))
	case FormulaDamage:
		lo, hi = SpellDamagePair(game, r, rule, index)
		if rule.Restorative || spellArmOf(rule.arm()).drain && !rule.Damaging {
			lo++
		}
		return lo, max(lo, hi)
	case FormulaRange:
		v = spellRangeUnder(r, rule, index)
	case FormulaDuration:
		v = int64(spellLastingTicksUnder(s, r, rule, index))
	case FormulaMagnitude:
		v = int64(s.pointMagnitude(r, rule, index))
	}
	return v, v
}

// OwnSpellFormula is rule's own law as entries of table f, for a reader to set
// beside a mod's: the entry nearest the law, which rounding can leave a point
// off. A table keeps the law itself by rules.OwnEntry.
func OwnSpellFormula(game rules.SpellGame, rule SpellRule, f rules.SpellFormula) []int32 {
	lo, hi, entries := rules.FormulaBounds(f)
	out := make([]int32, entries)
	ticks := int64(0)
	if f == FormulaDuration {
		if spellArmOf(rule.arm()).durationLaw != lawFastThree && rule.SpellDuration <= 0 {
			rule.SpellDuration = 1
		}
		ticks = int64(rule.SpellDuration) * 16
		if spellArmOf(rule.arm()).durationLaw == lawFastThree {
			ticks = 3 * 16
		}
	}
	for i := range out {
		v, _ := SpellFormulaCast(game, Rules{}, rule, f, int32(i))
		switch f {
		case FormulaDamage:
			v = int64(i) + 30
		case FormulaRange:
			v -= int64(rule.MaxRange)
		case FormulaDuration:
			v = (v*1000 + ticks - 1) / ticks
		}
		out[i] = int32(max(int64(lo), min(v, int64(hi))))
	}
	return out
}

func magnitudeUnder(r Rules, rule SpellRule, power int32) (int32, bool) {
	return r.SpellFormulaAt(rules.FormulaMagnitude, rule.ID, power)
}

func (w *World) rangeSpan(rule SpellRule) (lo, hi int64) {
	lo, hi = 255, 0
	for p := int32(0); p <= spellPowerMax; p++ {
		v := spellRangeOf(w.rules, rule, p, rangeCast)
		lo, hi = min(lo, v), max(hi, v)
	}
	return lo, hi
}
