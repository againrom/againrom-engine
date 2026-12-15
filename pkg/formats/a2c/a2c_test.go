package a2c

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/bits"
	"reflect"
	"testing"

	"againrom/pkg/formats/itemrec"
)

// scrambled is a section body stored as the format page states it: byte i
// XORed with bits 16 to 23 of a register that starts as key | key << 16,
// shifts left one bit per byte and has key ORed back in after every 16th
// byte.
func scrambled(plain []byte, key uint16) []byte {
	out := make([]byte, len(plain))
	reg := uint32(key)<<16 | uint32(key)
	for i := range plain {
		out[i] = plain[i] ^ uint8(reg>>16&0xff)
		reg = reg << 1
		if i%16 == 15 {
			reg = reg | uint32(key)
		}
	}
	return out
}

// pageFile is a file with section A as the format page lays it out, followed
// by an empty B header: the magic, A's header, A's 52 scrambled bytes.
func pageFile(id0, id1 uint32, name string, key uint16) []byte {
	a := make([]byte, 52)
	binary.LittleEndian.PutUint32(a[0:], id0)
	binary.LittleEndian.PutUint32(a[4:], id1)
	copy(a[0x0c:0x2b], name)
	a[0x2c], a[0x2f] = 0x40, 4
	var sum uint32
	for _, c := range a {
		sum = sum*2 + uint32(c)
	}
	f := binary.LittleEndian.AppendUint32(nil, 0x04507989)
	f = binary.LittleEndian.AppendUint32(f, 0xAAAAAAAA)
	f = binary.LittleEndian.AppendUint32(f, 52)
	f = binary.LittleEndian.AppendUint16(f, 0)
	f = binary.LittleEndian.AppendUint16(f, key)
	f = binary.LittleEndian.AppendUint32(f, sum)
	f = append(f, scrambled(a, key)...)
	f = binary.LittleEndian.AppendUint32(f, 0x55555555)
	return append(f, make([]byte, 12)...)
}

func pageSum(plain []byte) uint32 {
	var sum uint32
	for _, c := range plain {
		sum = sum*2 + uint32(c)
	}
	return sum
}

// pageSection is a section as the format page lays it out, under the key
// the low 15 bits of its plain checksum give.
func pageSection(tag uint32, plain []byte) []byte {
	sum := pageSum(plain)
	key := uint16(sum & 0x7fff)
	f := binary.LittleEndian.AppendUint32(nil, tag)
	f = binary.LittleEndian.AppendUint32(f, uint32(len(plain)))
	f = binary.LittleEndian.AppendUint16(f, 0)
	f = binary.LittleEndian.AppendUint16(f, key)
	f = binary.LittleEndian.AppendUint32(f, sum)
	return append(f, scrambled(plain, key)...)
}

// newFile is a new character's file from the claims: the magic; A with the
// pair, the name and the unit byte; B's 2560 zero bytes as 20 repeat packets
// of 127 and one of 20; C's 72 zero bytes; E with money and the four
// statistics, each stored field the reader's chain solved by hand and a zero
// pad before each field whose key bit is set, in the reader's bit order.
func newFile(id1 uint32, name string, unit byte, stats [4]uint8) []byte {
	a := make([]byte, 0x34)
	binary.LittleEndian.PutUint32(a, 1)
	binary.LittleEndian.PutUint32(a[4:], id1)
	binary.LittleEndian.PutUint32(a[8:], 0x529c0291)
	copy(a[0x0c:], name)
	a[0x2c] = unit
	f := binary.LittleEndian.AppendUint32(nil, 0x04507989)
	f = append(f, pageSection(0xAAAAAAAA, a)...)
	b := binary.LittleEndian.AppendUint32(nil, 2560)
	for range 20 {
		b = append(b, 0xff, 0)
	}
	f = append(f, pageSection(0x55555555, append(b, 0x80|20, 0))...)
	f = append(f, pageSection(0x40A40A40, make([]byte, 72))...)

	plain := make([]byte, 0x34)
	binary.LittleEndian.PutUint32(plain[0x10:], 1000)
	copy(plain[0x14:], stats[:])
	sum := pageSum(plain)
	key := uint16(sum & 0x7fff)
	v5, v6, v7, v8 := stats[0], stats[1], stats[2], stats[3]
	var zero uint32
	stored := []uint32{0x1529251, zero - 0x13141516, zero - 0xabcdef, 0x17ff12aa, 1000 + 0x21524542,
		uint32(v5 - 1000*0x11&0xff), uint32(v6 - v5*3), uint32(v7 - v5 - v6*5), uint32(v8 - v5*7 - v7*9),
		0x10121974, 0, 0xdadedade, 0, 0, 0, 0}
	pads := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 14, 13, 9, 10, 11, 12, 13}
	f = binary.LittleEndian.AppendUint32(f, 0x41392521)
	f = binary.LittleEndian.AppendUint32(f, uint32(0x34+bits.OnesCount16(key)))
	f = binary.LittleEndian.AppendUint16(f, 0)
	f = binary.LittleEndian.AppendUint16(f, key)
	f = binary.LittleEndian.AppendUint32(f, sum)
	for i, s := range stored {
		if key&(1<<pads[i]) != 0 {
			f = append(f, 0)
		}
		if i >= 5 && i <= 8 {
			f = append(f, uint8(s))
		} else {
			f = binary.LittleEndian.AppendUint32(f, s)
		}
	}
	return f
}

func newCharacter(id1 uint32, name string, unit byte, stats [4]uint8) Character {
	return Character{
		A:       A{ID0: 1, ID1: id1, ListKey: ListKeyAny, Name: []byte(name), Unit: unit},
		Kills:   make([]byte, KillsSize),
		Hotkeys: make([]byte, HotkeysSize),
		E:       E{Money: 1000, Base: stats},
	}
}

// A new character's file is the claims' layout byte for byte, and reads
// back as the character written.
func TestWriteNewCharacterMatchesTheClaimsFile(t *testing.T) {
	for _, tc := range []struct {
		id1   uint32
		name  string
		unit  byte
		stats [4]uint8
	}{{0, "Ranger", 0x40, [4]uint8{18, 22, 15, 25}}, {7, "Mage", 0xc0, [4]uint8{10, 14, 30, 26}}, {12, "X", 0, [4]uint8{1, 2, 3, 4}}} {
		in := newCharacter(tc.id1, tc.name, tc.unit, tc.stats)
		got, err := Write(in)
		if want := newFile(tc.id1, tc.name, tc.unit, tc.stats); err != nil || string(got) != string(want) {
			t.Fatalf("%s: write %x, %v\nwant  %x", tc.name, got, err, want)
		}
		if out, err := Read(got); err != nil || !reflect.DeepEqual(out, in) {
			t.Fatalf("%s: read %+v, %v", tc.name, out, err)
		}
	}
}

// Every section and every E field survives a write and a read, whatever key
// and pads the checksum gives; B's literal packets and long runs too.
func TestWriteThenReadEqualsTheInput(t *testing.T) {
	for seed := range 40 {
		in := Character{
			A:       A{ID0: uint32(seed), ID1: 0xfedcba98, ListKey: uint32(seed) * 0x01010101, Name: []byte("Ranger"), Unit: byte(seed)},
			Kills:   make([]byte, KillsSize),
			Hotkeys: []byte{1, 2, 3},
			Worn:    []byte{4, 5, byte(seed)},
			E: E{Player: [4]uint32{uint32(seed), 2, 3, 0xffffffff}, Money: uint32(seed) * 977, Base: [4]uint8{byte(seed), 2, 250, 4},
				Spells: 0x3ffffffe, Unit1C: 0x78, SkillXP: [5]uint32{uint32(seed), 6, 7, 8, 0x80000000}},
			Bag: []byte{byte(seed)},
		}
		in.A.Rest[6] = byte(seed)
		for i := range in.Kills {
			if i%300 < 200 {
				in.Kills[i] = byte(i * seed)
			}
		}
		b, err := Write(in)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := Read(b); err != nil || !reflect.DeepEqual(out, in) {
			t.Fatalf("seed %d: read %+v, %v\nwant %+v", seed, out, err, in)
		}
	}
}

// Read refuses an unknown tag, a missing E, a broken E and a run past B's
// stated length; Write refuses a name with no room for its NUL.
func TestReadRefusesBrokenSections(t *testing.T) {
	good, err := Write(newCharacter(1, "Ranger", 0x40, [4]uint8{18, 22, 15, 25}))
	if err != nil {
		t.Fatal(err)
	}
	magic := binary.LittleEndian.AppendUint32(nil, 0x04507989)
	a := pageSection(0xAAAAAAAA, make([]byte, 0x34))
	broken := append([]byte(nil), good...)
	broken[len(broken)-1] ^= 1
	long := binary.LittleEndian.AppendUint32(nil, 4)
	long = append(long, 0x85, 0)
	for _, tc := range []struct {
		name string
		b    []byte
		want error
	}{
		{"unknown tag", append(append(append([]byte(nil), magic...), a...), pageSection(0x12345678, []byte{1})...), ErrTag},
		{"no E", append(append([]byte(nil), magic...), a...), ErrMissing},
		{"broken E", broken, ErrBody},
		{"run past B", append(append(append([]byte(nil), magic...), a...), pageSection(0x55555555, long)...), ErrBody},
	} {
		if _, err := Read(tc.b); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, err := Write(Character{A: A{Name: []byte("Thirty-two letters fill the box!")}}); !errors.Is(err, ErrName) {
		t.Errorf("full name: %v", err)
	}
}

func TestReadIdentityDecodesAPageFile(t *testing.T) {
	id, err := ReadIdentity(pageFile(138639, 3133657, "Ranger", 0x5a3c))
	if err != nil {
		t.Fatal(err)
	}
	if id.ID0 != 138639 || id.ID1 != 3133657 || string(id.Name) != "Ranger" {
		t.Fatalf("identity %d %d %q", id.ID0, id.ID1, id.Name)
	}
}

// The list keeps a file whose A +8 is the owner key or one of the two values
// it replaces by the key, and leaves out every other (R2-ENGINE-1840,
// R2-SESSION-778).
func TestListedUnderKeepsTheOwnerKeyAndTheTwoFilledValues(t *testing.T) {
	for _, tc := range []struct {
		key, own uint32
		want     bool
	}{
		{ListKeyAny, SessionKey, true}, {ListKeyFilled, SessionKey, true}, {0, SessionKey, true},
		{7, SessionKey, false}, {7, 7, true}, {ListKeyAny, 7, true}, {0, 7, false},
	} {
		c := newCharacter(3, "Ranger", 0x40, [4]uint8{18, 22, 15, 25})
		c.A.ListKey = tc.key
		b, err := Write(c)
		if err != nil {
			t.Fatal(err)
		}
		id, err := ReadIdentity(b)
		if err != nil {
			t.Fatal(err)
		}
		if got := id.ListedUnder(tc.own) == nil; got != tc.want || id.ListKey != tc.key {
			t.Errorf("key %#x under %#x: listed %v, want %v", tc.key, tc.own, got, tc.want)
		}
	}
}

func TestReadIdentityRefusesBadMagicChecksumAndSize(t *testing.T) {
	good := pageFile(1, 2, "Ranger", 0x7fff)
	magic := append([]byte(nil), good...)
	magic[0] ^= 1
	sum := append([]byte(nil), good...)
	sum[16] ^= 1
	body := append([]byte(nil), good...)
	body[20+51] ^= 0x10
	long := append([]byte(nil), good...)
	binary.LittleEndian.PutUint32(long[8:], uint32(len(long)))
	for _, tc := range []struct {
		name string
		b    []byte
		want error
	}{
		{"magic", magic, ErrMagic},
		{"stored checksum", sum, ErrBody},
		{"last body byte", body, ErrBody},
		{"length past the file", long, ErrBody},
		{"short header", good[:12], ErrSection},
		{"short body", good[:20+40], ErrBody},
		{"empty", nil, ErrMagic},
	} {
		if _, err := ReadIdentity(tc.b); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

// A section A outside ASize is refused by the list's read and the whole read
// with the same error, and a valid file gives both the same identity.
func TestReadIdentityAndReadShareSectionA(t *testing.T) {
	magic := binary.LittleEndian.AppendUint32(nil, Magic)
	for _, n := range []int{NameEnd, ASize - 1, ASize + 1} {
		b := append(append([]byte(nil), magic...), pageSection(TagA, make([]byte, n))...)
		_, errI := ReadIdentity(b)
		_, errR := Read(b)
		if errI == nil || !errors.Is(errR, errI) {
			t.Errorf("length %d: ReadIdentity %v, Read %v", n, errI, errR)
		}
	}
	good, err := Write(newCharacter(7, "Ranger", 0x40, [4]uint8{18, 22, 15, 25}))
	if err != nil {
		t.Fatal(err)
	}
	id, err := ReadIdentity(good)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Read(good)
	if err != nil {
		t.Fatal(err)
	}
	if id.ID0 != c.A.ID0 || id.ID1 != c.A.ID1 || !bytes.Equal(id.Name, c.A.Name) {
		t.Errorf("identity %v, A %v", id, c.A)
	}
}

// An item with effects takes the 0x20 form: flags, price and its pairs; it
// reads back with its effects and a count of 1. An item whose effects need
// more than fifteen units is written with the effects that fit.
func TestItemRecordsKeepEffectsAndFitTheirUnits(t *testing.T) {
	fx := []itemrec.Effect{{Tag: 0x20, Value: 5}, {Tag: itemrec.TagCast, Value: 7, Extra: 9}}
	body, err := EncodeItems([]Item{{Word: 0x1234, Count: 1, Price: 300, Effects: fx}})
	if want := []byte{0x34, 0x12, 0x33, 0x2c, 1, 0, 0, 0x20, 5, 0x29, 7, 0x32, 9}; err != nil || !bytes.Equal(body[ListHeaderSize:], want) {
		t.Fatalf("body %x, %v; want %x", body, err, want)
	}
	got, err := DecodeItems(body)
	if err != nil || len(got) != 1 || got[0].Price != 300 || got[0].Count != 1 || !reflect.DeepEqual(got[0].Effects, fx) {
		t.Fatalf("read %+v, %v", got, err)
	}
	var many []itemrec.Effect
	for range 20 {
		many = append(many, itemrec.Effect{Tag: 0x21, Value: 1})
	}
	if body, err = EncodeItems([]Item{{Word: 0x1234, Count: 1, Effects: many}}); err != nil {
		t.Fatal(err)
	}
	if got, err = DecodeItems(body); err != nil || len(got[0].Effects) != maxUnits {
		t.Fatalf("read %+v, %v; want %d effects", got, err, maxUnits)
	}
}
