package sim

import (
	"fmt"
	"slices"
)

// ImportOriginalAttachedEffects restores already-applied actor attachments.
// MAGIC-CONSUME-144: LOAD restores the remaining counter and modified actor;
// it neither attaches again nor derives. Existing native serialization and
// the normal timer own all subsequent state. The caster was not serialized.
// Several effects of one spell on one actor keep the given order.
func (w *World) ImportOriginalAttachedEffects(effects []ActiveEffect) error {
	if len(w.attached) != 0 {
		return fmt.Errorf("sim: invalid original attachment population")
	}
	next := make([]ActiveEffect, len(effects))
	for i, effect := range effects {
		ti := indexOfEntity(w.entities, effect.Target)
		if ti < 0 || w.entities[ti].SourceBinding.Class == 0 || effect.HasCaster || effect.Caster != 0 || !w.admitsSpellID(int(effect.Spell)) || effect.Kind < EffectHealth && !(effect.Kind == EffectNone && w.blankEffectRow(effect.Spell)) || effect.Kind > EffectManaRegeneration || effect.Mode == 0 || effect.Mode > 7 || effect.Magnitude != int32(int16(effect.Magnitude)) {
			return fmt.Errorf("sim: invalid original attachment %d", i)
		}
		if err := w.entities[ti].SourceBinding.Validate(w.entities[ti]); err != nil {
			return err
		}
		if effect.Spell == 0 && (effect.Mode > 2 || effect.Kind != EffectHealthRegeneration && effect.Kind != EffectManaRegeneration && effect.Kind != EffectAbsorption) {
			return fmt.Errorf("sim: unsupported original potion attachment %d", i)
		}
		next[i] = ActiveEffect(effect)
	}
	slices.SortStableFunc(next, attachedOrder)
	w.attached = next
	w.markAllSpeedSlowed()
	return nil
}
