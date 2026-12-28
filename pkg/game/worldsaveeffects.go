package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/intmath"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// Unused Token fields use the existing constructor policy. Effect's
// complete serializer has no runtime caster field (SAV-EFFCHAIN-046). The
// Token head's T0C and the Effect's E0C are the one byte at +0x0c, written
// twice (SAV-TOKEN-034, SAV-EFFCHAIN-046).
func newEffectAttachment(game rules.SpellGame, e sim.ActiveEffect) (sav.DocumentRecordData, error) {
	row, ok := sim.AttachmentEffect(game, e)
	if !ok {
		return sav.DocumentRecordData{}, worldSaveUnsupportedf("actor %d effect %d has no complete Effect field constructor", e.Target, e.Spell)
	}
	back, err := originalActorEffect(game, row, e.Target)
	e.Caster, e.HasCaster = 0, false
	e.Magnitude = int32(int16(intmath.Word(e.Magnitude)))
	if err != nil || back != e {
		return sav.DocumentRecordData{}, worldSaveUnsupportedf("actor %d effect %d cannot reload its current fields", e.Target, e.Spell)
	}
	return savedCurrentEffectRecord(row), nil
}
