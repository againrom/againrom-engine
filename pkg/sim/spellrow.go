package sim

import (
	"math"

	"againrom/pkg/rules"
)

type blankAttachment struct {
	spell uint16
	kind  EffectKind
}

// spellRow is how a game's spell rows run: the one place the two games'
// amount rolls and arm rows differ. It holds values only;
// one roll body per amount reads them. spellRows is indexed by the World's
// spell game; no code asks a spell row which game it is from.
type spellRow struct {
	blankAttachments [3]blankAttachment
	blankPayloads    bool
	// spanFloor holds the spread of a 1..spread draw of Heal and Drain Life
	// at least this value: 0 lets a zero spread draw R(-1) and answer one
	// (MAGIC-302), 1 draws R(0) (R2-ENGINE-026).
	spanFloor int64
	// drainAstral: the Drain Life roll is scaled by the target's signed
	// Astral resistance with no bound (R2-ENGINE-2232).
	drainAstral bool
	// drainCredits: every Drain Life hit that takes health stores the caster
	// and the spell as the victim's killer (R2-ENGINE-1767); the kill route
	// applies its own class, health and owner test.
	drainCredits bool
	// poisonDivisor scales Poison Cloud's point magnitude by power/divisor+1.
	poisonDivisor int32
	// armRows: the arm table's second-game rows apply.
	armRows bool
	// Light and Darkness reach the derive only in the second game (UNIT-786, R2-ENGINE-7100).
	lightDerives bool
	// potionKeepsLarger: a second timed potion leaves the larger strength and
	// the larger time (R2-ENGINE-1169); else its own (MAGIC-CONSUME-143).
	potionKeepsLarger bool
	// playerHealsFliers: a player mage's automatic Heal may take a flier.
	playerHealsFliers bool
	// playerHealAsksPeriod: a player mage's automatic Heal passes over a unit
	// with no health regeneration period (AI-789; R2-ENGINE-1793 has no test).
	playerHealAsksPeriod bool
}

// spellRows holds each game's spell row; every row names every column.
var spellRows = [rules.SpellGameSecond + 1]spellRow{
	rules.SpellGameFirst: {
		blankPayloads:    false,
		blankAttachments: [3]blankAttachment{{15, EffectInvisible}, {23, EffectBless}, {27, EffectCurse}},
		spanFloor:        0,
		drainAstral:      false,
		drainCredits:     false,
		poisonDivisor:    30,
		armRows:          false,
		lightDerives:     false,

		potionKeepsLarger: false,
		playerHealsFliers: false,

		playerHealAsksPeriod: true,
	},
	rules.SpellGameSecond: {
		blankPayloads:    true,
		blankAttachments: [3]blankAttachment{{12, EffectInvisible}, {20, EffectBless}, {28, EffectCurse}},
		spanFloor:        1,
		drainAstral:      true,
		drainCredits:     true,
		poisonDivisor:    45,
		armRows:          true,
		lightDerives:     true,

		potionKeepsLarger: true,
		playerHealsFliers: true,

		playerHealAsksPeriod: false,
	},
}

// fromOne is the row's 1..spread draw of Heal and Drain Life:
// 1 + R(max(spread, spanFloor) - 1).
func (s *spellRow) fromOne(roll drawBound, spread int64) int64 {
	return 1 + int64(roll(int32(max(spread, s.spanFloor))-1))
}

// healAmount rolls a healing cast's amount: base plus the 1..spread draw.
func (s *spellRow) healAmount(w *World, base, spread int64) int64 {
	return base + s.fromOne(w.uniform, spread)
}

// drainAmount rolls Drain Life's amount against the target ti before the cap.
func (s *spellRow) drainAmount(roll drawBound, astral int32, base, spread int64) int64 {
	return s.drainAfter(base+s.fromOne(roll, spread), astral)
}

// drainAfter is a Drain Life roll v after the row's Astral word astral,
// v*(100-astral)/100 truncated toward zero where drainAstral holds, held at
// the ends of the signed 16-bit word the original keeps it in.
func (s *spellRow) drainAfter(v int64, astral int32) int64 {
	if s.drainAstral {
		v = scaleByResistance(v, int16(astral))
	}
	return max(math.MinInt16, min(v, math.MaxInt16))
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
	if rule.pairFixed {
		return int64(rule.DamageMin), int64(rule.DamageMax) - int64(rule.DamageMin)
	}
	f, ok := r.SpellFormulaAt(rules.FormulaDamage, rule.ID, power)
	if !ok {
		return SpellColumnDamage(rule.DamageMin, rule.DamageMax, power)
	}
	base = int64(rule.DamageMin) * int64(f) / 30
	return base, int64(rule.DamageMax)*int64(f)/30 - base
}

// blessWhole reports a pair that a mod's numbers make, which the session's
// Bless multiplies whole: a column or the pair above a byte, or a damage
// table's entry at power. Any other keeps the original's 8 bits (DIV-3002).
func (s *spellRow) blessWhole(r Rules, rule SpellRule, power int32) bool {
	if rule.pairFixed {
		return rule.fixedBlessWhole
	}
	if _, tabled := r.SpellFormulaAt(rules.FormulaDamage, rule.ID, power); tabled || rule.DamageMin > 255 || rule.DamageMax > 255 {
		return true
	}
	base, spread := s.damageUnder(r, rule, power)
	return base > 255 || spread > 255
}

// second is the row's second-game arm difference, zero where the game runs
// no second-game arm rows.
func (s *spellRow) second(rule SpellRule) secondArmRow {
	if !s.armRows {
		return secondArmRow{}
	}
	return spellArmOf(rule.arm()).second
}
