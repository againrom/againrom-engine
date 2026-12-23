package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// attachedRepeatFormVersion carries each effect of a spell its actor already
// holds one of; the casting section keeps the first (DIV-1107).
const attachedRepeatFormVersion byte = 170

// attachedFirsts counts the records the casting section keeps.
func (w *World) attachedFirsts() int {
	n := 0
	for i := range w.attached {
		if !w.attachedRepeat(i) {
			n++
		}
	}
	return n
}

// putAttached writes e into the attachedRecordLen zero bytes of b.
func putAttached(b []byte, e ActiveEffect) {
	le := binary.LittleEndian
	le.PutUint32(b, uint32(e.Target))
	le.PutUint32(b[4:], uint32(e.Caster))
	if e.HasCaster {
		b[8] = 1
	}
	le.PutUint16(b[9:], e.Spell)
	b[11], b[12] = byte(e.Kind), byte(e.Mode)
	le.PutUint32(b[13:], uint32(e.Magnitude))
	le.PutUint16(b[17:], e.Remaining)
}

// readAttached reads attached effect n from the bytes putAttached wrote.
// Remaining zero is a valid transient state: Instant 30 can author it after
// the ordinary effect pass, and a save keeps it until the next pass.
func readAttached(row *spellRow, b []byte, spells []SpellRule, n int) (ActiveEffect, error) {
	le := binary.LittleEndian
	e := ActiveEffect{Target: EntityID(le.Uint32(b)), Caster: EntityID(le.Uint32(b[4:])), HasCaster: b[8] == 1,
		Spell: le.Uint16(b[9:]), Kind: EffectKind(b[11]), Mode: EffectMode(b[12]),
		Magnitude: int32(le.Uint32(b[13:])), Remaining: le.Uint16(b[17:])}
	if b[8] > 1 {
		return e, fmt.Errorf("sim: attached effect %d has invalid caster flag", n)
	}
	if e.Kind == EffectNone && !blankEffectRowOf(row, spells, e.Spell) || e.Spell == 0 && (e.HasCaster || e.Caster != 0 ||
		(e.Kind != EffectAbsorption && e.Kind != EffectHealthRegeneration && e.Kind != EffectManaRegeneration) ||
		(e.Mode != EffectDuration && e.Mode != EffectContinuous)) {
		return e, fmt.Errorf("sim: attached effect %d has an empty field", n)
	}
	return e, nil
}

func (w *World) appendAttachedRepeats(b []byte) []byte {
	ws := beginWrapper(b)
	for i, e := range w.attached {
		if w.attachedRepeat(i) {
			b = append(b, make([]byte, attachedRecordLen)...)
			putAttached(b[len(b)-attachedRecordLen:], e)
		}
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, attachedRepeatFormVersion)
}

func (w *World) unmarshalAttachedRepeats(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed repeated effect section") }
	env, ok := readWrapper(data, attachedRepeatFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%attachedRecordLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	attached := slices.Clone(next.attached)
	for ; len(s) > 0; s = s[attachedRecordLen:] {
		e, err := readAttached(next.spellRow(), s[:attachedRecordLen], next.spells, len(attached))
		if err != nil {
			return err
		}
		if !next.hasAttachedSpell(e.Target, e.Spell) {
			return fail()
		}
		attached = append(attached, e)
	}
	slices.SortStableFunc(attached, attachedOrder)
	next.attached = attached
	next.markAllSpeedSlowed()
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
