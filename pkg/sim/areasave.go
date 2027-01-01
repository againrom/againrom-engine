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
	// Fine is where in the cell Key the area was aimed.
	Fine AimFine `json:",omitempty"`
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
			Mode: e.Mode, Radius: rule.Radius, Direction: e.Direction, Fine: e.Fine,
			Cells: append([]uint16(nil), e.Cells...), Policy: CurrentAreaPolicy{Power: e.Power, Caster: e.Caster, HasCaster: e.HasCaster, Script: e.Script, DerivedPayload: e.Current == nil,
				WholePair: e.Current == nil && spellDamageExceedsPayload(w.spellRow(), w.rules, rule, areaPowerWord(e.Power))}}
		if e.Mode == areaModeCloud {
			row.Policy.CloudPhase = e.Phase
			if !layerSpell(w.spellArm(e.Spell)) {
				row.Policy.RingCells = append([]uint16(nil), e.Cells...)
			}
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
		payload := w.writeSavedPayload(w.areaPayloadSource(e, rule))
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

// areaPayloadSource is the saved payload data of a standing area: an explicit
// damage pair replaces the table damage, and an inert area carries no point
// effect.
func (w *World) areaPayloadSource(e cellEffect, rule SpellRule) savedPayloadSource {
	s := savedPayloadSource{spell: uint8(e.Spell), rule: rule, power: areaPowerWord(e.Power), target: -1, timedMask: 0xff,
		inert: areaRow(w.spellArm(e.Spell)).inert}
	if e.DamageMin != 0 || e.DamageMax != 0 {
		s.damage, s.base, s.spread = true, int64(e.DamageMin), int64(e.DamageMax-e.DamageMin)
	}
	return s
}
