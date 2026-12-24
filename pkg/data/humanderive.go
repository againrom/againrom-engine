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

// DeriveHuman is the one Human derive (HERO-ORDER-014). Every Human goes
// through it: native heroes, the party, rearm and placed persons through
// Hero.Recompute, original-SAV, source-backed and town Humans through
// HumanState. Its steps: the two pools with a
// truncation between products (HERO-HP-005, HERO-MP-006), sight and capacity
// (HERO-SIGHT-007), speed (SAV-1116, rules.HumanSpeed), the damage pair and
// to-hit, the skill restore (DIV-2217), defence and protection, the fold of
// the modifier terms and the final clamps. A mod formula attaches here.
func DeriveHuman(in HumanInput) (HumanOutput, error) {
	out := HumanOutput{Stat: in.Stat}
	body, reaction, mind, spirit := out.Stat[0], out.Stat[1], out.Stat[2], out.Stat[3]
	growth := logBase11(float64(in.Experience)/poolXPDivisor + 1)
	pool := func(base, stat int32, multiplier float64) (int32, error) {
		v, err := humanFTOL(float64(base) + float64(growth*multiplier))
		if err != nil {
			return 0, err
		}
		return humanFTOL(float64(v) * (pow11(stat)/poolGrowthDivisor + 1))
	}
	healthMultiplier, manaMultiplier := float64(1), float64(classMult)
	if in.Fighter {
		healthMultiplier, manaMultiplier = classMult, 1
	}
	var err error
	if base := intmath.Clamp32(int64(body) * int64(healthMultiplier)); base != 0 {
		if out.HealthMax, err = pool(base, body, healthMultiplier); err != nil {
			return out, err
		}
	}
	if in.ManaPool {
		if out.ManaMax, err = pool(intmath.Clamp32(int64(spirit)*classMult), spirit, manaMultiplier); err != nil {
			return out, err
		}
	}
	if out.Sight, err = humanFTOL(((float64(mind)+float64(reaction))/float64(sightDivisor) + float64(sightBase)) * 256); err != nil {
		return out, err
	}
	if in.Sight != 0 {
		out.Sight = in.Sight << 8
	}
	out.Capacity = intmath.Clamp32(int64(body)*capacityMultiplier + capacityAddend)
	out.BaseSpeed = HumanBaseSpeed(reaction, in.Rider)
	if in.Speed != 0 {
		out.BaseSpeed = in.Speed
	}
	speed, kept, ok := rules.HumanSpeed(int16(intmath.Word(out.BaseSpeed)), int16(intmath.Word(in.Terms.Speed)), in.Load, out.Capacity)
	if !ok {
		return out, fmt.Errorf("Human derive would divide by zero capacity")
	}
	out.Speed, out.SpeedModifier = int32(speed), int32(kept)
	damage, err := humanFTOL(pow11(body) / damageDivisor)
	if err != nil {
		return out, err
	}
	toHit, err := humanFTOL((pow11(body) + pow11(reaction)) / toHitDivisor)
	if err != nil {
		return out, err
	}
	out.DamageBase, out.DamageSpread = damage, damage
	out.Skill[SkillGeneral] = in.Skill[SkillGeneral]
	for i := SkillGeneral + 1; i < SkillSlots; i++ {
		out.Skill[i] = rules.EffectiveSkillWord(in.Skill[i], in.Terms.SkillBonus[i], in.TrainingCap, in.SkillsUnfloored)
	}
	if in.Active > SkillGeneral && in.Active < SkillSlots {
		level := out.Skill[in.Active]
		toHit = intmath.Add32(toHit, skillToHitMult*level)
		out.DamageBase = intmath.Add32(out.DamageBase, level/skillDamageDiv)
	}
	t := in.Terms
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
	out.ToHit = intmath.Add32(toHit, t.ToHit)
	out.DamageBase = max(0, intmath.Add32(out.DamageBase, t.DamageBase))
	out.DamageSpread = max(0, intmath.Add32(out.DamageSpread, t.DamageSpread))
	out.Defence = max(0, intmath.Add32(reaction/defenceDivisor, t.Defence))
	out.Absorption = max(0, t.Absorption)
	for i := range out.Protection {
		out.Protection[i] = max(0, min(rules.HumanProtectionCeiling(spirit), intmath.Add32(spirit/spiritHalfDivisor, t.Protection[i])))
		out.Resistance[i] = t.Resistance[i]
	}
	return out, nil
}
