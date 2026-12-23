package sim

import (
	"encoding/binary"
	"fmt"
)

const nativeItemFormVersion byte = 113
const nativeItemRecordLen = 47

func (w *World) nativeItemsFault() (fault error) {
	w.eachOwnedItem(func(_ uint32, _ itemPlace, i *ItemInstance) {
		if v := i.NativeRecord; v != nil && (i.Code == 0 || i.ObjectID != 0 || v.Class > SourceShield || v.Token.T1C != 0) {
			fault = fmt.Errorf("sim: native Item record has no unregistered item owner")
		}
	})
	return
}

func (w *World) appendNativeItemRecords(b []byte) []byte {
	ws := beginWrapper(b)
	w.eachOwnedItem(func(o uint32, _ itemPlace, i *ItemInstance) {
		if i.NativeRecord == nil {
			return
		}
		b = binary.LittleEndian.AppendUint32(b, o)
		b, _ = binary.Append(b, binary.LittleEndian, *i.NativeRecord)
	})
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, nativeItemFormVersion)
}

func (w *World) unmarshalNativeItemRecords(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed native Item record span") }
	env, ok := readWrapper(data, nativeItemFormVersion)
	span := uint64(len(env.section()))
	if !ok || span == 0 || span%nativeItemRecordLen != 0 {
		return fail()
	}
	start := env.start
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	for at := start + nativeItemRecordLen; at < env.end; at += nativeItemRecordLen {
		if binary.LittleEndian.Uint32(data[at:]) <= binary.LittleEndian.Uint32(data[at-nativeItemRecordLen:]) {
			return fail()
		}
	}
	at := start
	next.eachOwnedItem(func(o uint32, _ itemPlace, i *ItemInstance) {
		if at == env.end || binary.LittleEndian.Uint32(data[at:]) != o {
			return
		}
		if i.Code == 0 || i.ObjectID != 0 {
			return
		}
		var value NativeItemRecord
		_, _ = binary.Decode(data[at+4:at+nativeItemRecordLen], binary.LittleEndian, &value)
		i.NativeRecord = &value
		at += nativeItemRecordLen
	})
	if at != env.end {
		return fail()
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
