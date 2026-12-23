package sim

import "againrom/pkg/intmath"

// SkillExperienceTotal reads actor +0x130. A fresh Human has only its six
// skill counters until a producer needs to retain an independent aggregate.
func (e Entity) SkillExperienceTotal() uint32 {
	if e.ActorLoad.Source.Class != 0 {
		return e.ActorLoad.Source.Experience
	}
	if e.NativeBasis.ScalarIsKnown(ScalarU130) {
		return e.NativeBasis.Scalars[ScalarU130]
	}
	var total uint32
	for _, xp := range e.SkillXP {
		total += uint32(xp)
	}
	return total
}

// HumanExperienceValue is ITEM-ARMFOLD-033's actor+0x1c value: one percent
// of the five class-skill experience counters. General is excluded.
func HumanExperienceValue(xp [skillSlots]int32) int32 {
	var total int64
	for i := 1; i < len(xp); i++ {
		total += int64(xp[i])
	}
	return intmath.Clamp32(total / 100)
}

// ExperienceValue returns the stored victim valuation (HERO-216, R2-ENGINE-2258).
func (e Entity) ExperienceValue() int32 {
	return e.XPValue
}

func (e Entity) holdsHumanExperienceValue() bool {
	return e.Humanoid || e.ActorLoad.Source.Class == 2
}

// refreshExperienceValue updates a Human's stored valuation from class-skill XP.
func (e *Entity) refreshExperienceValue() {
	if e.holdsHumanExperienceValue() {
		e.XPValue = HumanExperienceValue(e.SkillXP)
	}
}
