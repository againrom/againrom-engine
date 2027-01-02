package rules

// SkillToHit is what a level of the active skill adds to a Human's to-hit:
// three a level (HERO-DAMAGE-022). It wraps in 32 bits.
func SkillToHit(level int32) int32 { return 3 * level }

// SkillDamage is what a level of the active skill adds to a Human's damage
// base: a fifth of it, truncated toward zero (HERO-DAMAGE-022).
func SkillDamage(level int32) int32 { return level / 5 }
