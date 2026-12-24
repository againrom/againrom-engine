package sim

import "fmt"

// CurrentProfileBasis records authority, not an original process pointer.
// Retirement is persistent: a later native load never reinstates the old
// source sheet from a construction-time roster cache (DIV-738).
type CurrentProfileBasis uint8

const (
	ProfileNative CurrentProfileBasis = iota
	ProfileOriginalCurrent
	ProfileNativeRetired
)

// OriginalActorProfile contains only consumed current fields. Periods and
// percentages are signed words; fractional state is the entire saved byte.
// Pools have their own final import; equipment, books, skill progress and
// incoming orders are not part of this mutation.
type OriginalActorProfile struct {
	ID                                   EntityID
	ProfileBasis                         *CurrentProfileBasis
	Reaction, Mind, Spirit               int16
	ToHit, Defence, Absorption           int16
	DamageBase, DamageSpread             int32
	XPSlot                               uint8
	SecondBase, SecondSpread             uint8
	SecondaryDamage                      SecondaryDamage
	Protection                           [5]int16
	Resistance                           [5]uint8
	HealthPeriod, ManaPeriod             int16
	HealthRegeneration, ManaRegeneration int16
	HealthHundredths, ManaHundredths     uint8
	Corpse                               *OriginalCorpseWords
}

// OriginalCorpseWords are the words a corpse's own record gives it, as it
// imports no motion and no equipment.
type OriginalCorpseWords struct {
	Reach, AttackCharge, AttackRelax uint8
	Mana, MaxMana                    uint16
	Skill                            [skillSlots]int16
	Mover                            [MoverLen]byte
}

// ImportOriginalActorProfiles validates the complete batch before its first
// write. Assigning source current values must not replay effects, refresh a
// spellbook, recompute a template, consume RNG, or advance any action clock.
func (w *World) ImportOriginalActorProfiles(batch []OriginalActorProfile) error {
	at, err := joinActors(w, "original current profile", batch, func(p OriginalActorProfile) EntityID { return p.ID })
	if err != nil {
		return err
	}
	for k, p := range batch {
		if !w.entities[at[k]].livingOrDying() && !w.originalCorpseEntity(p.ID) {
			return fmt.Errorf("original current profile: entity %d is not living, dying or a corpse", p.ID)
		}
		if p.ProfileBasis != nil && *p.ProfileBasis > ProfileNativeRetired {
			return fmt.Errorf("original current profile: entity %d invalid arithmetic policy %d", p.ID, *p.ProfileBasis)
		}
		if p.XPSlot >= skillSlots {
			return fmt.Errorf("original current profile: entity %d unsupported active skill %d", p.ID, p.XPSlot)
		}
		if err := secondaryDamageFault(p.SecondaryDamage); err != nil {
			return fmt.Errorf("original current profile: entity %d: %w", p.ID, err)
		}
	}
	for k, p := range batch {
		e := &w.entities[at[k]]
		e.CurrentProfileBasis = ProfileOriginalCurrent
		if p.ProfileBasis != nil {
			e.CurrentProfileBasis = *p.ProfileBasis
		}
		e.Reaction, e.Mind, e.Spirit = int32(p.Reaction), int32(p.Mind), int32(p.Spirit)
		e.ToHit, e.Defence, e.Absorption = int32(p.ToHit), int32(p.Defence), int32(p.Absorption)
		e.DamageBase, e.DamageSpread, e.XPSlot = p.DamageBase, p.DamageSpread, p.XPSlot
		e.SecondBase, e.SecondSpread, e.SecondaryDamage = p.SecondBase, p.SecondSpread, p.SecondaryDamage
		for i := range p.Protection {
			e.Protection[i] = int32(p.Protection[i])
		}
		e.Resistance = p.Resistance
		e.HealthRegenPeriod, e.ManaRegenPeriod = int32(p.HealthPeriod), int32(p.ManaPeriod)
		e.HealthRegeneration, e.ManaRegeneration = int32(p.HealthRegeneration), int32(p.ManaRegeneration)
		e.HealthHundredths, e.ManaHundredths = p.HealthHundredths, p.ManaHundredths
		e.liftActiveSkillTerms()
		if c := p.Corpse; c != nil {
			e.Reach, e.AttackCharge, e.AttackRelax = c.Reach, int32(c.AttackCharge), int32(c.AttackRelax)
			e.Mana, e.MaxMana = int32(c.Mana), int32(c.MaxMana)
			for i, v := range c.Skill {
				e.Skill[i] = int32(v)
			}
			w.adoptMovers(&savedActorMotionState{Motions: []SavedActorMotion{{Entity: p.ID, Mover: c.Mover}}})
		}
	}
	return nil
}

func (e *Entity) retireCurrentProfile() {
	if e.CurrentProfileBasis == ProfileOriginalCurrent {
		e.CurrentProfileBasis = ProfileNativeRetired
	}
}
