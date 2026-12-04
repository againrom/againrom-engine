package data

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestHumanBlockCodecRoundTripTouchesOnlyItsBytes(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for n := 0; n < 200; n++ {
		raw := make([]byte, 70)
		r.Read(raw)
		a := ReadHumanAttack(raw[18:])
		d := ReadHumanDefence(raw[42:])
		out := bytes.Clone(raw)
		a.Put(out[18:])
		d.Put(out[42:])
		if !bytes.Equal(out, raw) {
			t.Fatalf("round trip moved bytes: %x != %x", out, raw)
		}
		long := bytes.Repeat([]byte{0xee}, 40)
		a.Put(long)
		if long[HumanAttackSize] != 0xee || ReadHumanAttack(long) != a || a.Bytes() != [HumanAttackSize]byte(long[:HumanAttackSize]) {
			t.Fatal("attack write left its 24 bytes")
		}
		long = bytes.Repeat([]byte{0xee}, 40)
		d.Put(long)
		if long[HumanDefenceSize] != 0xee || ReadHumanDefence(long) != d || d.Bytes() != [HumanDefenceSize]byte(long[:HumanDefenceSize]) {
			t.Fatal("defence write left its 22 bytes")
		}
	}
}
