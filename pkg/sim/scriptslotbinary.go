package sim

import (
	"encoding/binary"
	"fmt"
)

// scriptSlotFormVersion carries the second game's source action slot of each
// compiled instant, which the script section's instant record does not hold.
// A form without it reads every slot as 0, which no Pointer names.
const scriptSlotFormVersion byte = 129

// appendScriptSlots writes one int32 slot per instant after the instant
// count; a World whose instants all have slot 0 writes no form.
func (w *World) appendScriptSlots(b []byte) []byte {
	if w.script == nil {
		return b
	}
	slots := w.script.pendingSlots
	if len(w.script.instants) != 0 {
		slots = slots[:0:0]
		for _, in := range w.script.instants {
			slots = append(slots, in.Slot)
		}
	}
	if !hasScriptSlots(slots) {
		return b
	}
	ws := beginWrapper(b)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(slots)))
	for _, s := range slots {
		b = binary.LittleEndian.AppendUint32(b, uint32(s))
	}
	return endWrapper(b, ws, scriptSlotFormVersion)
}

func hasScriptSlots(slots []int32) bool {
	for _, s := range slots {
		if s != 0 {
			return true
		}
	}
	return false
}

func (w *World) unmarshalScriptSlots(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed script slot section") }
	env, ok := readWrapper(data, scriptSlotFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) < 4 {
		return fail()
	}
	n := uint64(binary.LittleEndian.Uint32(s))
	if uint64(len(s)) != 4+4*n {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	if next.script == nil || !next.script.Dialect().HoldsScriptState() {
		return fail()
	}
	if w.script != nil && w.script.deferSlots && len(next.script.instants) == 0 && n != 0 {
		// An extended program is read by the section that wraps this one;
		// the slots wait for it, and it proves the canonical form.
		slots := make([]int32, n)
		for i := range slots {
			slots[i] = int32(binary.LittleEndian.Uint32(s[4+4*i:]))
			if slots[i] < 0 {
				return fail()
			}
		}
		held := *next.script
		held.pendingSlots = slots
		next.script = &held
		*w = next
		return nil
	}
	if uint64(len(next.script.instants)) != n {
		return fail()
	}
	instants := append([]ScriptInstant(nil), next.script.instants...)
	for i := range instants {
		slot := int32(binary.LittleEndian.Uint32(s[4+4*i:]))
		if slot < 0 {
			return fail()
		}
		instants[i].Slot = slot
	}
	script, err := newScript(ScriptROM2, next.script.checks, instants, next.script.triggers)
	if err != nil {
		return err
	}
	next.script = script
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
