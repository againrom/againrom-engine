package data

import (
	"fmt"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// HumanTerms are the additive terms of a Human's modifier block: worn items,
// the weapon's additive part and standing effects (HERO-MOD-016). Sight is in
// 1/256 cell.
type HumanTerms struct {
	Speed, Capacity, HealthMax, ManaMax, Sight           int32
	SkillBonus                                           [SkillSlots]int32
	ToHit, DamageBase, DamageSpread, Defence, Absorption int32
	Protection, Resistance                               [5]int32
}

// HumanInput is everything the Human derive reads. Stat holds Body,
// Reaction, Mind and Spirit with their items; each counts in full.
// Skill holds the live General level in slot 0 and the trained levels
// in slots 1 to 5. Two inputs differ by route: Rider (a stored Human's type
// word, a native Human's Profile.Rider) and the sight term's sub-cell part,
// which only a stored modifier carries.
type HumanInput struct {
	Stat                     [4]int32
	Skill                    [SkillSlots]int32
	Active                   int32
	Experience               int32
	Fighter, ManaPool, Rider bool
	Load                     int32
	TrainingCap              int32
	SkillsUnfloored          bool
	Terms                    HumanTerms
	// Speed and Sight are an authored base speed and whole-cell sight that
	// replace the derived ones before the terms add; 0 derives each.
	Speed, Sight int32
	// HealthMax is an authored maximum health that replaces the derived one
	// after the terms add; 0 derives it. ManaMax does the same for mana.
	HealthMax, ManaMax int32
}

// HumanOutput is the derived block. Sight is in 1/256 cell; its high byte is
// the whole-cell radius. BaseSpeed is the unencumbered speed before the
// modifier; Speed is the derived word and SpeedModifier the modifier the
// derive keeps. Every other number is whole, past the original's words and
// bytes too (DIV-7018).
type HumanOutput struct {
	Stat                     [4]int32
	HealthMax, ManaMax       int32
	Sight, Capacity          int32
	BaseSpeed                int32
	Speed, SpeedModifier     int32
	Skill                    [SkillSlots]int32
	ToHit                    int32
	DamageBase, DamageSpread int32
	Defence, Absorption      int32
	Protection, Resistance   [5]int32
}

// HumanBaseSpeed is the unencumbered speed: Reaction below 12, else
// Reaction/5 + 12, plus the rider term (HERO-SPEED-008).
func HumanBaseSpeed(reaction int32, rider bool) int32 {
	speed := reaction
	if reaction >= speedBranch {
		speed = reaction/speedDivisor + speedBranch
	}
	if rider {
		speed += RiderSpeedBonus
	}
	return speed
}

// humanOwn is a Human's own numbers: what the formulas give from the
// statistics, experience and skill, before any term adds to them.
type humanOwn struct {
	health, mana             int32
	sight, capacity          int32
	speed                    int32
	damageBase, damageSpread int32
	toHit                    int32
	defence, armour          int32
	protection               int32
}

// humanOwnNumbers fills the own numbers from the input and the effective
// level of the active skill, 0 for none.
func humanOwnNumbers(in HumanInput, level int32) (humanOwn, error) {
	var own humanOwn
	body, reaction, mind, spirit := in.Stat[0], in.Stat[1], in.Stat[2], in.Stat[3]
	growth := humanGrowth(in.Experience)
	health, err := humanHealth(body, growth, in.Fighter)
	if err != nil {
		return own, err
	}
	own.health = health
	if own.mana, err = humanMana(spirit, growth, in.ManaPool, in.Fighter); err != nil {
		return own, err
	}
	own.sight = humanSight(mind, reaction, in.Sight)
	own.capacity = humanCapacity(body)
	own.speed = humanSpeed(reaction, in.Rider, in.Speed)
	if own.damageBase, own.damageSpread, err = humanDamage(body, level); err != nil {
		return own, err
	}
	if own.toHit, err = humanToHit(body, reaction, level); err != nil {
		return own, err
	}
	own.defence, own.armour = humanDefence(reaction), humanArmour()
	own.protection = humanProtection(spirit)
	return own, nil
}

// humanSkills restores the skill block: General passes through and the
// trained slots are held to the training cap plus their bonus (DIV-2217).
func humanSkills(in HumanInput) [SkillSlots]int32 {
	skills := [SkillSlots]int32{SkillGeneral: in.Skill[SkillGeneral]}
	for i := SkillGeneral + 1; i < SkillSlots; i++ {
		skills[i] = rules.EffectiveSkillWord(in.Skill[i], in.Terms.SkillBonus[i], in.TrainingCap, in.SkillsUnfloored)
	}
	return skills
}

// humanActiveLevel is the effective level of the active skill, 0 for none.
func humanActiveLevel(skills [SkillSlots]int32, active int32) int32 {
	if active <= SkillGeneral || active >= SkillSlots {
		return 0
	}
	return skills[active]
}

// humanGrowth is the experience's growth term, the logarithm both pools take.
func humanGrowth(experience int32) float64 {
	return logBase11(float64(experience)/poolXPDivisor + 1)
}

// humanPool adds a pool's growth term to its base and scales by the stat's,
// truncating between the two products (HERO-HP-005, HERO-MP-006).
func humanPool(base, stat int32, growth, multiplier float64) (int32, error) {
	v, err := humanFTOL(float64(base) + float64(growth*multiplier))
	if err != nil {
		return 0, err
	}
	return humanFTOL(float64(v) * (pow11(stat)/poolGrowthDivisor + 1))
}

// humanHealth is the health pool: Body's arm, doubled when the fighter flag
// is set; a zero base stays zero (HERO-HP-005).
func humanHealth(body int32, growth float64, fighter bool) (int32, error) {
	multiplier := float64(1)
	if fighter {
		multiplier = classMult
	}
	base := intmath.Clamp32(int64(body) * int64(multiplier))
	if base == 0 {
		return 0, nil
	}
	return humanPool(base, body, growth, multiplier)
}

// humanMana is the mana pool, present only with a mana column: Spirit's arm,
// doubled when the fighter flag is clear (HERO-MP-006).
func humanMana(spirit int32, growth float64, manaPool, fighter bool) (int32, error) {
	if !manaPool {
		return 0, nil
	}
	multiplier := float64(classMult)
	if fighter {
		multiplier = 1
	}
	return humanPool(intmath.Clamp32(int64(spirit)*classMult), spirit, growth, multiplier)
}

// humanSight is the sight word in 1/256 cell: the authored whole-cell sight
// when one is set, else the stat word (HERO-SIGHT-007).
func humanSight(mind, reaction, authored int32) int32 {
	if authored != 0 {
		return authored << 8
	}
	return rules.SightSubCells(mind, reaction)
}

// humanCapacity is the carry capacity: Body times ten plus one, capped
// (HERO-SIGHT-007).
func humanCapacity(body int32) int32 {
	return intmath.Clamp32(int64(body)*capacityMultiplier + capacityAddend)
}

// humanSpeed is the own speed: the authored base when one is set, else
// HumanBaseSpeed (HERO-SPEED-008).
func humanSpeed(reaction int32, rider bool, authored int32) int32 {
	if authored != 0 {
		return authored
	}
	return HumanBaseSpeed(reaction, rider)
}

// humanDamage is the damage pair: Body's power over twenty truncated, plus
// the active level's fifth on the base (HERO-DAMAGE-022, DIV-7018).
func humanDamage(body, level int32) (base, spread int32, err error) {
	damage, err := humanFTOL(pow11(body) / damageDivisor)
	if err != nil {
		return 0, 0, err
	}
	return intmath.Add32(damage, level/skillDamageDiv), damage, nil
}

// humanToHit is the own to-hit: Body's and Reaction's powers over five
// truncated, plus three a level of the active skill (HERO-DAMAGE-022).
func humanToHit(body, reaction, level int32) (int32, error) {
	toHit, err := humanFTOL((pow11(body) + pow11(reaction)) / toHitDivisor)
	if err != nil {
		return 0, err
	}
	return intmath.Add32(toHit, skillToHitMult*level), nil
}

// humanDefence is the own defence: Reaction over three.
func humanDefence(reaction int32) int32 { return reaction / defenceDivisor }

// humanArmour is the own armour: every point of it is a term's.
func humanArmour() int32 { return 0 }

// humanProtection is the own protection: Spirit halved, one number for the
// five schools.
func humanProtection(spirit int32) int32 { return spirit / spiritHalfDivisor }

// DeriveHuman is the one Human derive (HERO-ORDER-014). Every Human goes
// through it: native heroes, the party, rearm and placed persons through
// Hero.Recompute, original-SAV, source-backed and town Humans through
// HumanState. Its steps: the effective skills, the own numbers, the terms
// added to them — the speed's overload through rules.HumanSpeed (SAV-1116) —
// and the clamps. A mod formula attaches here.
func DeriveHuman(in HumanInput) (HumanOutput, error) {
	out := HumanOutput{Stat: in.Stat}
	skills := humanSkills(in)
	// The block a failed derive returns holds the fields filled before the
	// error; Hero.recompute reads it past the error.
	own, err := humanOwnNumbers(in, humanActiveLevel(skills, in.Active))
	if err != nil {
		out.HealthMax = own.health
		return out, err
	}
	t := in.Terms
	out.HealthMax, out.ManaMax = own.health, own.mana
	out.Sight, out.Capacity, out.BaseSpeed = own.sight, own.capacity, own.speed
	speed, kept, ok := rules.HumanSpeed(int16(intmath.Word(own.speed)), int16(intmath.Word(t.Speed)), in.Load, own.capacity)
	if !ok {
		return out, fmt.Errorf("Human derive would divide by zero capacity")
	}
	out.Speed, out.SpeedModifier, out.Skill = int32(speed), int32(kept), skills
	out.HealthMax = intmath.Add32(out.HealthMax, t.HealthMax)
	if in.HealthMax != 0 {
		out.HealthMax = in.HealthMax
	}
	out.ManaMax = intmath.Add32(out.ManaMax, t.ManaMax)
	if in.ManaMax != 0 {
		out.ManaMax = in.ManaMax
	}
	out.Sight = intmath.Add32(out.Sight, t.Sight)
	out.Capacity = intmath.Add32(out.Capacity, t.Capacity)
	out.ToHit = intmath.Add32(own.toHit, t.ToHit)
	out.DamageBase = max(0, intmath.Add32(own.damageBase, t.DamageBase))
	out.DamageSpread = max(0, intmath.Add32(own.damageSpread, t.DamageSpread))
	out.Defence = max(0, intmath.Add32(own.defence, t.Defence))
	out.Absorption = max(0, intmath.Add32(own.armour, t.Absorption))
	ceiling := rules.HumanProtectionCeiling(in.Stat[3])
	for i := range out.Protection {
		out.Protection[i] = max(0, min(ceiling, intmath.Add32(own.protection, t.Protection[i])))
		out.Resistance[i] = t.Resistance[i]
	}
	return out, nil
}
