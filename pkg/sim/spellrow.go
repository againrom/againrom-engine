package sim

import "againrom/pkg/rules"

// spellRow is how a game's spell rows run: the one place the two games'
// amount rolls, damage columns and arm rows differ. It holds values only;
// one roll body per amount reads them. spellRows is indexed by the World's
// spell game; no code asks a spell row which game it is from.
type spellRow struct {
	// spanFloor holds the spread of a 1..spread draw of Heal and Drain Life
	// at least this value: 0 lets a zero spread draw R(-1) and answer one
	// (MAGIC-302), 1 draws R(0) (R2-ENGINE-026).
	spanFloor int64
	// drainAstral: the Drain Life roll is scaled by the target's signed
	// Astral resistance with no bound (R2-ENGINE-2232).
	drainAstral bool
	// drainWord: the Drain Life roll keeps a signed 16-bit word.
	drainWord bool
	// drainCredits: every Drain Life hit that takes health stores the caster
	// and the spell as the victim's killer (R2-ENGINE-1767); the kill route
	// applies its own class, health and owner test.
	drainCredits bool
	// physicalStep: a direct-damage roll first runs the physical step on the
	// payload's empty pair and takes its draws, and a zero pair then draws
	// nothing more (MAGIC-301).
	physicalStep bool
	// clampUnresisted: a damage roll with no school is held at 0 too; else
	// only a resisted roll is (R2-ENGINE-1830).
	clampUnresisted bool
	// wholeColumns: columns above 255 stay whole, so a payload byte cannot
	// hold the pair.
	wholeColumns bool
	// poisonDivisor scales Poison Cloud's point magnitude by power/divisor+1.
	poisonDivisor int32
	// armRows: the arm table's second-game rows apply.
	armRows bool
	// durationWraps: the slow law's duration word keeps the low 16 bits of
	// its product, with no ceiling (R2-ENGINE-4046).
	durationWraps     bool
	pulseBeforeFreeze bool
	pulseAboveCeiling bool
}

// spellRows holds each game's spell row; every row names every column.
var spellRows = [rules.SpellGameSecond + 1]spellRow{
	rules.SpellGameFirst: {
		spanFloor:         0,
		drainAstral:       false,
		drainWord:         true,
		drainCredits:      false,
		physicalStep:      true,
		clampUnresisted:   true,
		wholeColumns:      true,
		poisonDivisor:     30,
		armRows:           false,
		durationWraps:     false,
		pulseBeforeFreeze: false,
		pulseAboveCeiling: true,
	},
	rules.SpellGameSecond: {
		spanFloor:         1,
		drainAstral:       true,
		drainWord:         false,
		drainCredits:      true,
		physicalStep:      false,
		clampUnresisted:   false,
		wholeColumns:      true,
		poisonDivisor:     45,
		armRows:           true,
		durationWraps:     true,
		pulseBeforeFreeze: true,
		pulseAboveCeiling: true,
	},
}

// fromOne is the row's 1..spread draw of Heal and Drain Life:
// 1 + R(max(spread, spanFloor) - 1).
func (s *spellRow) fromOne(w *World, spread int64) int64 {
	return 1 + int64(w.uniform(int32(max(spread, s.spanFloor))-1))
}

// healAmount rolls a healing cast's amount: base plus the 1..spread draw.
func (s *spellRow) healAmount(w *World, base, spread int64) int64 {
	return base + s.fromOne(w, spread)
}

// drainAmount rolls Drain Life's amount against the target ti before the cap.
func (s *spellRow) drainAmount(w *World, ti int, base, spread int64) int64 {
	return s.drainAfter(base+s.fromOne(w, spread), w.entities[ti].Protection[4])
}

// drainAfter is a Drain Life roll v after the row's Astral word astral and
// width: v*(100-astral)/100 truncated toward zero where drainAstral holds.
func (s *spellRow) drainAfter(v int64, astral int32) int64 {
	if s.drainAstral {
		v = scaleByResistance(v, int16(astral))
	}
	if s.drainWord {
		v = int64(int16(v))
	}
	return v
}

// creditDrain stores the caster ci and the spell as the killer of ti where
// the row's drain credits the kill.
func (s *spellRow) creditDrain(w *World, ci, ti int, rule SpellRule) {
	if !s.drainCredits {
		return
	}
	w.entities[ti].KillCreditSource, w.entities[ti].HasKillCredit = w.entities[ci].ID, true
	w.entities[ti].KillCreditSpell = int8(rule.ID)
}

// poisonOf is Poison Cloud's point magnitude at power under the row.
func (s *spellRow) poisonOf(mag, power int32) int32 {
	return poisonMagnitude(mag, power, s.poisonDivisor)
}

// spellRowOf is the row of the game g; a game with no row runs the first.
func spellRowOf(g rules.SpellGame) *spellRow {
	if int(g) < len(spellRows) {
		return &spellRows[g]
	}
	return &spellRows[rules.SpellGameFirst]
}

// spellRow is the row of the game this World runs.
func (w *World) spellRow() *spellRow { return spellRowOf(w.game.spellGame) }

// formSpellRow is the row of the game a decoded form names: the wrapper's
// profile, else the base form's first game.
func (w *World) formSpellRow() *spellRow {
	if w.formGame != nil {
		return spellRowOf(w.formGame.spellGame)
	}
	return spellRowOf(newGameProfile(ScriptROM1).spellGame)
}

// damageUnder is the damage pair a row rolls at power under the rule set r.
func (s *spellRow) damageUnder(r Rules, rule SpellRule, power int32) (base, spread int64) {
	f, ok := r.SpellFormulaAt(rules.FormulaDamage, rule.ID, power)
	if !ok {
		return SpellColumnDamage(rule.DamageMin, rule.DamageMax, power)
	}
	base = int64(rule.DamageMin) * int64(f) / 30
	return base, int64(rule.DamageMax)*int64(f)/30 - base
}

// wholeDamageColumns reports a row whose damage columns exceed a byte and
// stay whole.
func (s *spellRow) wholeDamageColumns(rule SpellRule) bool {
	return s.wholeColumns && (rule.DamageMin > 255 || rule.DamageMax > 255)
}

// second is the row's second-game arm difference, zero where the game runs
// no second-game arm rows.
func (s *spellRow) second(rule SpellRule) secondArmRow {
	if !s.armRows {
		return secondArmRow{}
	}
	return spellArmOf(rule.arm()).second
}
