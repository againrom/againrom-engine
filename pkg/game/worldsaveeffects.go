package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/intmath"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// DIV-1185: unused Token fields use the existing constructor policy. Effect's
// complete serializer has no runtime caster field (SAV-EFFCHAIN-046). The
// Token head's T0C and the Effect's E0C are the one byte at +0x0c, written
// twice (SAV-TOKEN-034, SAV-EFFCHAIN-046).
func newEffectAttachment(e sim.ActiveEffect) (sav.DocumentRecordData, error) {
	kind := sim.OriginalEffectKind(e.Kind)
	if kind == 0 && e.Kind != sim.EffectNone || e.Mode == 0 || e.Mode&^(sim.EffectDuration|sim.EffectContinuous|sim.EffectCharges) != 0 {
		return sav.DocumentRecordData{}, worldSaveUnsupportedf("actor %d effect %d has no complete Effect field constructor", e.Target, e.Spell)
	}
	row := sim.SavedEffectObject{E0C: uint8(e.Spell), Value: sim.ItemEffect{Kind: kind, Mode: uint8(e.Mode), Operand: shopstock.PackOperand(intmath.Word(e.Magnitude), e.Remaining)}}
	row.Token.T0C = row.E0C
	attaches := sim.AreaArmAttaches(e.Spell)
	switch e.Spell { // MAGIC-899
	case 5, 10, 15, 16, 18, 20, 22, 23, 24, 27, 28:
		attaches = true
	}
	if attaches {
		row.Token.T0E = 2*e.Spell + 8
	}
	if kind := blankEffectKinds[e.Spell]; kind != sim.EffectNone && kind == e.Kind {
		row.Value.Kind = 0
	}
	back, err := originalActorEffect(row, e.Target)
	e.Caster, e.HasCaster = 0, false
	e.Magnitude = int32(int16(intmath.Word(e.Magnitude)))
	if err != nil || back != e {
		return sav.DocumentRecordData{}, worldSaveUnsupportedf("actor %d effect %d cannot reload its current fields", e.Target, e.Spell)
	}
	return savedCurrentEffectRecord(row), nil
}
