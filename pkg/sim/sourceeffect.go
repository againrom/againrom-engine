package sim

// Source attachments retain nominal operands. They are not delta buckets
// adjusted to make a native clamped arithmetic inverse. Each attach/removal
// runs in an isolated candidate.
func (w *World) attachSourceEffect(ti int, caster EntityID, rule SpellRule, kind EffectKind, magnitude int32, duration uint16, mode EffectMode) bool {
	if areaRow(rule.arm()).poison && mode&EffectContinuous != 0 {
		return w.attachEffect(w.entities[ti].ID, caster, rule, kind, magnitude, duration, mode)
	}
	if !w.sightOnly(kind, rule.ID) && !w.sourceMutationReady(ti) {
		return false
	}
	n, stood := w.sourceMutationCopy(ti), w.entities[ti].HP
	// apply lands magnitude and returns the one the record keeps: what a
	// duration takes it gives back.
	apply := func(kind EffectKind, magnitude int32, spell uint16, mode EffectMode) (int32, bool) {
		landed := n.effectHarm(caster, ti, kind, magnitude, spell, stood)
		_, ok := n.applyEffectDeltaMode(ti, kind, landed, 0, spell, false)
		if mode&EffectContinuous != 0 {
			landed = magnitude
		}
		return landed, ok
	}
	unapply := func(index int) bool {
		e := n.attached[index]
		if e.Mode&EffectContinuous == 0 {
			if _, ok := n.applyEffectDeltaMode(ti, e.Kind, -e.Magnitude, 0, e.Spell, false); !ok {
				return false
			}
		}
		return true
	}
	remove := func(index int) bool {
		if !unapply(index) {
			return false
		}
		n.attached = append(n.attached[:index], n.attached[index+1:]...)
		return true
	}
	return n.attachEffectTransaction(ti, caster, rule, kind, magnitude, duration, mode, effectAttachmentAdapter{
		unapply: unapply,
		remove:  remove,
		apply: func(index int) bool {
			// attachEffect's renewal on the source operands (R2-ENGINE-986).
			e := n.attached[index]
			kept, ok := apply(e.Kind, e.Magnitude, e.Spell, e.Mode)
			n.attached[index].Magnitude = kept
			return ok
		},
		applyBeforeInsert: func(kind EffectKind, magnitude int32) (int32, bool) {
			return apply(kind, magnitude, rule.ID, mode)
		},
		commit: func(clearFelled bool) *World {
			*w = n
			if clearFelled {
				w.clearFelled(ti)
			}
			return w
		},
	})
}
