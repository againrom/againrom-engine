package sim

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/intmath"
)

const nativeBasisFormVersion byte = 109
const nativeBasisRecordLen = 107

// nativeBasisWideBody marks a record whose Body exceeds its word. The whole
// Bodies follow the records, four bytes each, in record order.
const nativeBasisWideBody byte = 16

func (w *World) appendNativeActorBases(b []byte) []byte {
	rows := slices.Clone(w.removedNativeBases)
	rows = slices.DeleteFunc(rows, func(row NativeActorBasisRecord) bool { return !row.Basis.hasCoreValues() })
	for _, e := range w.entities {
		if e.NativeBasis.hasCoreValues() {
			rows = append(rows, NativeActorBasisRecord{ID: e.ID, Basis: e.NativeBasis})
		}
	}
	if len(rows) == 0 {
		return b
	}
	slices.SortFunc(rows, func(a, b NativeActorBasisRecord) int { return cmp.Compare(a.ID, b.ID) })
	ws := beginWrapper(b)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(rows)))
	var bodies []byte
	for _, row := range rows {
		v := row.Basis
		flag := byte(0)
		if v.BasePresent {
			flag |= 1
		}
		if v.ModifierPresent {
			flag |= 2
		}
		if v.BodyPresent {
			flag |= 4
		}
		if v.BodyKnown {
			flag |= 8
		}
		word := intmath.Word(v.Body)
		if int32(int16(word)) != v.Body {
			flag |= nativeBasisWideBody
			bodies = binary.LittleEndian.AppendUint32(bodies, uint32(v.Body))
		}
		b = binary.LittleEndian.AppendUint32(b, uint32(row.ID))
		b = append(b, flag)
		b = binary.LittleEndian.AppendUint32(b, v.BaseKnown)
		b = append(b, v.Base[:]...)
		b = binary.LittleEndian.AppendUint64(b, v.ModifierKnown)
		b = append(b, v.Modifier[:]...)
		b = binary.LittleEndian.AppendUint16(b, word)
	}
	b = append(b, bodies...)
	return endWrapper(b, ws, nativeBasisFormVersion)
}

func (w *World) unmarshalNativeActorBases(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed native actor basis") }
	env, ok := readWrapper(data, nativeBasisFormVersion)
	span := uint64(len(env.section()))
	if !ok || span < 4+nativeBasisRecordLen {
		return fail()
	}
	start := env.start
	count := uint64(binary.LittleEndian.Uint32(data[start:]))
	if count == 0 || count > 65535 || span < 4+nativeBasisRecordLen*count {
		return fail()
	}
	bodies := data[start+4+nativeBasisRecordLen*int(count) : start+int(span)]
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	if count > uint64(len(next.entities)+len(next.originalDead)+len(next.currentTerminalActors)) {
		return fail()
	}
	rows := make([]NativeActorBasisRecord, int(count))
	for n := range rows {
		at := start + 4 + nativeBasisRecordLen*n
		flag := data[at+4]
		if flag == 0 || flag & ^(15|nativeBasisWideBody) != 0 {
			return fail()
		}
		body := int32(int16(binary.LittleEndian.Uint16(data[at+105:])))
		if flag&nativeBasisWideBody != 0 {
			if len(bodies) < 4 {
				return fail()
			}
			body, bodies = int32(binary.LittleEndian.Uint32(bodies)), bodies[4:]
		}
		v := NativeActorBasis{BasePresent: flag&1 != 0, ModifierPresent: flag&2 != 0, BodyPresent: flag&4 != 0, BodyKnown: flag&8 != 0,
			BaseKnown: binary.LittleEndian.Uint32(data[at+5:]), ModifierKnown: binary.LittleEndian.Uint64(data[at+33:]),
			Body: body}
		copy(v.Base[:], data[at+9:at+33])
		copy(v.Modifier[:], data[at+41:at+105])
		rows[n] = NativeActorBasisRecord{EntityID(binary.LittleEndian.Uint32(data[at:])), v}
	}
	if len(bodies) != 0 || next.RestoreNativeActorBases(rows) != nil {
		return fail()
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
