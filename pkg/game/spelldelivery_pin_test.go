package game

import (
	"encoding/binary"
	"testing"
)

// beforeActorTraversal peels the actor list order a World writes when it is
// not the identity order, as after a LOAD that seats the party.
func beforeActorTraversal(t *testing.T, form []byte) []byte {
	t.Helper()
	end := len(form)
	if end < 9 || form[0] != 101 {
		return form
	}
	span := uint64(binary.LittleEndian.Uint32(form[end-9:]))
	if string(form[end-4:]) != "TAC1" || span > uint64(end-9) {
		t.Fatal("invalid actor list fixture footer")
	}
	out := append([]byte(nil), form[:end-9-int(span)]...)
	out[0] = form[end-5]
	return out
}

func beforeSpellDelivery1183(t *testing.T, form []byte) []byte {
	t.Helper()
	out := beforeAutoHealing1191(t, form)
	if len(out) == 0 || out[0] != 95 {
		return out
	}
	n := int(binary.LittleEndian.Uint32(out[len(out)-4:]))
	if n > len(out)-4 {
		t.Fatal("invalid form95 fixture")
	}
	if n != 0 {
		raw := out[len(out)-4-n : len(out)-4]
		rows := int(binary.LittleEndian.Uint32(raw))
		if n != 12+rows*10 || binary.LittleEndian.Uint64(raw[4+rows*10:]) != 0 {
			t.Fatal("historical fixture has a paid or pending cast")
		}
	}
	out = out[:len(out)-4-n]
	out[0] = 94
	return out
}
