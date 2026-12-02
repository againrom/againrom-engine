package sim

// HumanExperienceValue is ITEM-ARMFOLD-033's actor+0x1c value: one percent
// of the five class-skill experience counters. General is excluded.
func HumanExperienceValue(xp [skillSlots]int32) int32 {
	var total int64
	for i := 1; i < len(xp); i++ {
		total += int64(xp[i])
	}
	return int32(total / 100)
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
