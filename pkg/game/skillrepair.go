package game

import (
	"encoding/binary"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// repairNativeSkills raises each stored level below the level its experience
// holds in the table's game (sim.HeldSkillLevel).
func repairNativeSkills(skill *[data.SkillSlots]int32, xp [data.SkillSlots]int32, t *mapload.Table) bool {
	r, dialect := mapload.TableRules(t), tableDialect(t)
	repaired := false
	for i := 1; i < data.SkillSlots; i++ {
		if xp[i] <= 0 {
			continue
		}
		// A native school purchase stores the purchased rank's threshold plus one.
		if bought, err := rules.SchoolTrainedXP(skill[i]); skill[i] > 0 && err == nil && xp[i] == bought {
			continue
		}
		level := sim.HeldSkillLevel(dialect, r, xp[i])
		if skill[i] < level {
			skill[i], repaired = level, true
		}
	}
	return repaired
}

// repairedSkillLevel is the level a loaded slot holds. A slot whose stored
// experience lies above its stored level's band takes the level that
// experience implies in the table's game (sim.RepairedSkillLevel); every other
// slot is unchanged.
func repairedSkillLevel(level int32, xp uint32, t *mapload.Table) int32 {
	if xp > 1<<31-1 {
		return level
	}
	return sim.RepairedSkillLevel(tableDialect(t), mapload.TableRules(t), level, int32(xp))
}

// repairHeroSkills raises the six trained levels of a hero by the amount the
// saved level words are repaired. The test runs on the saved level word, the
// effective level, so a slot whose level is already above its experience band
// through an effect keeps its trained base.
func repairHeroSkills(skill *[data.SkillSlots]int32, saved [data.SkillSlots]uint16, xp [data.SkillSlots]uint32, t *mapload.Table) {
	for i := range skill {
		level := int32(int16(saved[i]))
		skill[i] += repairedSkillLevel(level, xp[i], t) - level
	}
}

// repairSourceSkills applies repairedSkillLevel to the attack-block and
// base-block level words of a source actor. The base word rises by the same
// amount as the attack word, so a later derive keeps their difference.
func repairSourceSkills(s *sim.SourceActor, t *mapload.Table) {
	if s.Class != 2 {
		return
	}
	for i := 0; i < data.SkillSlots; i++ {
		at := binary.LittleEndian.Uint16(s.Attack[2+2*i:])
		fixed := repairedSkillLevel(int32(int16(at)), s.SkillXP[i], t)
		if fixed == int32(int16(at)) {
			continue
		}
		base := int32(int16(binary.LittleEndian.Uint16(s.Base[2+2*i:])))
		// A live level below a trained level its experience agrees with is a
		// stored placement override (UNIT-PLACESKILL-086), not a lost rank.
		if int32(int16(at)) < base && repairedSkillLevel(base, s.SkillXP[i], t) == base {
			continue
		}
		binary.LittleEndian.PutUint16(s.Attack[2+2*i:], uint16(fixed))
		binary.LittleEndian.PutUint16(s.Base[2+2*i:], uint16(base+fixed-int32(int16(at))))
	}
}
