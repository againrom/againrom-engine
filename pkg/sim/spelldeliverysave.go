package sim

type SpellDeliverySaveState struct {
	Remaining                      uint16
	Released                       bool
	Attribution                    bool
	Target                         EntityID
	HasTarget                      bool
	Caster                         EntityID
	HasCaster                      bool
	FromX, FromY                   int32
	Area                           AreaSaveState
	AtCell                         bool
	Policy                         CurrentDeliveryPolicy `json:"-"`
	TransportStopped, ChildStopped bool                  `json:"-"`
}

// R2-ENGINE-7619. Only a boosted cloud needs an explicit payload.
func (w *World) blessedCloud(caster EntityID, rule SpellRule, power int32) *SavedEffect {
	if !spellArmOf(rule.arm()).poisonScaled || rule.Damaging || !w.sessionBlessed(indexOfEntity(w.entities, caster)) {
		return nil
	}
	src := deliveryPayloadSource(rule, power, -1)
	src.poisonBoost = true
	v := w.writeSavedPayload(src)
	return &v
}

// deliveryPayloadSource is the saved payload data of a queued delivery: the
// table damage or the point effect on target at the cast power.
func deliveryPayloadSource(rule SpellRule, power int32, target int) savedPayloadSource {
	return savedPayloadSource{spell: uint8(rule.ID), rule: rule, power: power, target: target, timedMask: 7}
}

func (w *World) deliveryArea(d spellDelivery) AreaSaveState {
	a := AreaSaveState{Key: cellKey(d.X, d.Y), Spell: d.Rule.ID, Radius: d.Rule.Radius, Mode: areaModeFor(d.Rule), Direction: areaDirection(d.FromX, d.FromY, d.X, d.Y)}
	if a.Mode == areaModeCloud {
		a.Remaining = spellDurationOf(w.spellRow(), w.rules, d.Rule, d.Power, durationArea) - 1
	}
	if d.Payload != nil {
		a.Payload = *d.Payload
	} else {
		a.Payload = w.writeSavedPayload(deliveryPayloadSource(d.Rule, d.Power, w.deliveryUnit(d)))
	}
	return a
}

func (w *World) NativeSpellDeliverySaveStates() []SpellDeliverySaveState {
	out := make([]SpellDeliverySaveState, 0, len(w.deliveries))
	for _, d := range w.deliveries {
		a := w.deliveryArea(d)
		if d.Current != nil {
			a = *d.Current
		} else if d.AtCell && areaRow(d.Rule.arm()).sacrifice {
			// Sacrifice constructs its payload from impact-time pools. The
			// queued table payload is not yet the effect that will be applied.
			a.Payload = w.writeSavedPayload(savedPayloadSource{spell: uint8(d.Rule.ID), bare: true})
		}
		a.Fine = d.AimFine
		p := CurrentDeliveryPolicy{BirthTick: d.BirthTick, FanHead: d.FanHead, Caster: d.Caster, HasCaster: d.HasCaster, Script: d.Script, Power: d.Power,
			DerivedArea: d.Current == nil, WholePair: d.Current == nil && d.Payload == nil && spellDamageExceedsPayload(w.spellRow(), w.rules, d.Rule, d.Power), Restorative: d.Rule.Restorative, Distribution: d.Rule.Distribution}
		if !a.Payload.IsDirectDamage() {
			school := d.Rule.School
			p.School = &school
		}
		if d.Released {
			p.Origin = &CellPoint{X: d.FromX, Y: d.FromY}
			timer := d.Remaining
			p.ReleasedTimer = &timer
		}
		if !SavedAreaPayloadSupported(w, &a.Payload) {
			p.Special = &CurrentDeliveryOperands{Damaging: d.Rule.Damaging, DamageMin: d.Rule.DamageMin, DamageMax: d.Rule.DamageMax, Kind: d.Rule.EffectKind,
				Mode: d.Rule.EffectMode, Magnitude: d.Rule.EffectMagnitude, Duration: d.Rule.EffectDuration, SpellDuration: d.Rule.SpellDuration}
		}
		target, atUnit := d.Target, !d.AtCell
		if d.TargetKind == AttackTargetStructure {
			structure := target
			p.Structure = &structure
			target, atUnit = 0, false
		}
		out = append(out, SpellDeliverySaveState{Remaining: d.Remaining, Released: d.Released, Attribution: d.AtCell || !d.Rule.Defensive, Target: target, HasTarget: atUnit, Caster: d.Caster, HasCaster: d.HasCaster, FromX: d.FromX, FromY: d.FromY, Area: a, AtCell: d.AtCell, Policy: p, TransportStopped: d.TransportStopped, ChildStopped: d.ChildStopped})
	}
	return out
}
