package sim

import (
	"fmt"
	"slices"
)

type AreaSaveState struct {
	Key, Spell, Remaining          uint16
	Mode, Radius, Direction, Stage uint8
	Cells                          []uint16
	Payload                        SavedEffect
	Stopped                        bool
	Policy                         CurrentAreaPolicy
}

// NativeAreaSaveStates projects existing effects without applying a cast or
// changing its clock. Caster pointers have no original serialized field.
func (w *World) NativeAreaSaveStates() ([]AreaSaveState, error) {
	out := make([]AreaSaveState, 0, len(w.effects))
	for _, e := range w.effects {
		rule, ok := w.findSpell(uint32(e.Spell))
		if !ok {
			return nil, fmt.Errorf("sim: current area %d has no spell rule", e.Spell)
		}
		row := AreaSaveState{Key: e.Key, Spell: e.Spell, Remaining: e.Remaining,
			Mode: e.Mode, Radius: rule.Radius, Direction: e.Direction,
			Cells: append([]uint16(nil), e.Cells...), Policy: CurrentAreaPolicy{Power: e.Power, Caster: e.Caster, HasCaster: e.HasCaster, DerivedPayload: e.Current == nil}}
		if e.Mode == areaModeCloud {
			row.Policy.CloudPhase = e.Phase
		}
		if e.Mode == areaModeRing {
			row.Policy.RingLife = e.Remaining
			if ringStageDraws(w.spellArm(e.Spell)) {
				row.Policy.RingCells = slices.Clone(e.Cells)
			}
			phase := uint16(e.Phase) + 3 - uint16(ringStageDelay(w.spellArm(e.Spell)))
			row.Stage = uint8(phase / 3)
			row.Remaining = 2 - phase%3
		}
		payload := areaSavePayload(w, e, rule)
		row.Payload = payload
		if e.Current != nil {
			row.Payload, row.Radius, row.Stopped = e.Current.Payload, e.Current.Radius, e.Current.Stopped
		}
		out = append(out, row)
	}
	return out, nil
}

func OriginalEffectKind(kind EffectKind) uint8 {
	r, _ := effectNumberOfKind(kind)
	return r.Number
}

func areaSavePayload(w *World, e cellEffect, rule SpellRule) SavedEffect {
	parts := savedSpellParts{timedMask: 0xff}
	if rule.Damaging || e.DamageMin != 0 || e.DamageMax != 0 {
		base, spread := w.spellRow().damageUnder(w.rules, rule, areaPowerWord(e.Power))
		if e.DamageMin != 0 || e.DamageMax != 0 {
			base, spread = int64(e.DamageMin), int64(e.DamageMax-e.DamageMin)
		}
		parts.direct, parts.base, parts.spread, parts.school = true, clampByte(base), clampByte(spread), rule.School
	} else if !areaRow(w.spellArm(e.Spell)).inert {
		kind, magnitude, duration, mode := w.pointEffect(-1, rule, areaPowerWord(e.Power))
		parts.point, parts.kind, parts.magnitude, parts.duration, parts.mode = true, kind, magnitude, duration, mode
	}
	return savedSpellEffect(uint8(e.Spell), parts)
}
