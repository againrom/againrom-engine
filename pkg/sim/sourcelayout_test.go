package sim

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"reflect"
	"testing"
)

func randomLayoutValue(rng *rand.Rand, v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(rng.Intn(2) == 1)
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(rng.Uint64()))
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(rng.Uint64())
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			randomLayoutValue(rng, v.Index(i))
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			randomLayoutValue(rng, v.Field(i))
		}
	default:
		panic("unexpected kind " + v.Kind().String())
	}
}

// sourceBindingLayout is SourceBinding as its 35 bytes hold it: the token
// row's low byte.
type sourceBindingLayout struct {
	Class                                    uint8
	ArchiveIndex                             uint16
	Identity, RuntimeID                      uint32
	TokenRow                                 uint8
	TypeID                                   uint16
	Face, ClassFlags                         uint8
	DisplayBacking                           uint32
	GroupIndex, GroupSelector, GroupOwnerKey uint32
	GroupOwnerSlot                           uint16
	GroupOwnerResolved                       bool
}

func layoutOfBinding(s SourceBinding) sourceBindingLayout {
	return sourceBindingLayout{s.Class, uint16(s.ArchiveIndex), s.Identity, s.RuntimeID, uint8(s.TokenRow), s.TypeID, s.Face, s.ClassFlags,
		s.DisplayBacking, s.GroupIndex, s.GroupSelector, s.GroupOwnerKey, s.GroupOwnerSlot, s.GroupOwnerResolved}
}

func bindingOfLayout(l sourceBindingLayout) SourceBinding {
	return SourceBinding{l.Class, archiveIndex(l.ArchiveIndex), l.Identity, l.RuntimeID, uint16(l.TokenRow), l.TypeID, l.Face, l.ClassFlags,
		l.DisplayBacking, l.GroupIndex, l.GroupSelector, l.GroupOwnerKey, l.GroupOwnerSlot, l.GroupOwnerResolved}
}

// The field-by-field source codecs write and read exactly what
// encoding/binary writes and reads, over every field and over arbitrary bytes.
// The whole numbers past the fields end each type and are no part of its
// layout.
func TestSourceLayoutsMatchEncodingBinary(t *testing.T) {
	if n := binary.Size(SourceEquipment{}) - 4*int(ItemNumbers); n != sourceEquipmentLen {
		t.Fatalf("SourceEquipment encodes to %d bytes, layout has %d", n, sourceEquipmentLen)
	}
	if n := binary.Size(SourceActor{}) - 4*int(SourceNumbers); n != sourceActorLen {
		t.Fatalf("SourceActor encodes to %d bytes, layout has %d", n, sourceActorLen)
	}
	if n := binary.Size(sourceBindingLayout{}); n != sourceBindingLen {
		t.Fatalf("SourceBinding encodes to %d bytes, layout has %d", n, sourceBindingLen)
	}
	rng := rand.New(rand.NewSource(7))
	for n := 0; n < 500; n++ {
		var sb SourceBinding
		randomLayoutValue(rng, reflect.ValueOf(&sb).Elem())
		wantB := make([]byte, sourceBindingLen)
		_, _ = binary.Encode(wantB, binary.LittleEndian, layoutOfBinding(sb))
		gotB := make([]byte, sourceBindingLen)
		putSourceBinding(gotB, &sb)
		if !bytes.Equal(gotB, wantB) {
			t.Fatalf("SourceBinding %+v: %x, want %x", sb, gotB, wantB)
		}
		rawB := make([]byte, sourceBindingLen)
		rng.Read(rawB)
		for _, b := range [][]byte{wantB, rawB} {
			var x sourceBindingLayout
			var y SourceBinding
			randomLayoutValue(rng, reflect.ValueOf(&y).Elem())
			_, _ = binary.Decode(b, binary.LittleEndian, &x)
			getSourceBinding(b, &y)
			if bindingOfLayout(x) != y {
				t.Fatalf("SourceBinding read %+v, want %+v", y, x)
			}
		}

		var e SourceEquipment
		randomLayoutValue(rng, reflect.ValueOf(&e).Elem())
		want := make([]byte, binary.Size(e))
		_, _ = binary.Encode(want, binary.LittleEndian, e)
		want = want[:sourceEquipmentLen]
		got := make([]byte, sourceEquipmentLen)
		putSourceEquipment(got, &e)
		if !bytes.Equal(got, want) {
			t.Fatalf("SourceEquipment %+v: %x, want %x", e, got, want)
		}
		raw := make([]byte, sourceEquipmentLen)
		rng.Read(raw)
		for _, b := range [][]byte{want, raw} {
			var x, y SourceEquipment
			randomLayoutValue(rng, reflect.ValueOf(&y).Elem())
			_, _ = binary.Decode(append(bytes.Clone(b), make([]byte, 4*int(ItemNumbers))...), binary.LittleEndian, &x)
			getSourceEquipment(b, &y)
			y.Wide = x.Wide
			if x != y {
				t.Fatalf("SourceEquipment read %+v, want %+v", y, x)
			}
		}

		var a SourceActor
		randomLayoutValue(rng, reflect.ValueOf(&a).Elem())
		want = make([]byte, binary.Size(a))
		_, _ = binary.Encode(want, binary.LittleEndian, a)
		want = want[:sourceActorLen]
		got = make([]byte, sourceActorLen)
		putSourceActor(got, &a)
		if !bytes.Equal(got, want) {
			t.Fatalf("SourceActor %+v: %x, want %x", a, got, want)
		}
		raw = make([]byte, sourceActorLen)
		rng.Read(raw)
		for _, b := range [][]byte{want, raw} {
			var x, y SourceActor
			randomLayoutValue(rng, reflect.ValueOf(&y).Elem())
			_, _ = binary.Decode(append(bytes.Clone(b), make([]byte, 4*int(SourceNumbers))...), binary.LittleEndian, &x)
			getSourceActor(b, &y)
			y.Wide = x.Wide
			if x != y {
				t.Fatalf("SourceActor read %+v, want %+v", y, x)
			}
		}
	}
}
