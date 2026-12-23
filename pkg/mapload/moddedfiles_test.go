package mapload

import (
	"encoding/binary"
	"math"
	"reflect"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/reg"
	"againrom/pkg/formats/res"
)

// The rarer forms of an archive, a registry, an old map and an item effect that
// a file from another tool may hold.
func TestFilesFromOtherToolsOpen(t *testing.T) {
	le := binary.LittleEndian

	// An archive whose node table follows the header: a file with another flag
	// bit, and a deleted one.
	const nodes, data = 2, 24 + 2*32
	pack := make([]byte, data+4)
	le.PutUint32(pack, 0x31415926)
	le.PutUint32(pack[0x0c:], 0x80000000)
	le.PutUint32(pack[0x14:], nodes)
	for i, kind := range []uint32{0x02, 0x40000000} {
		rec := pack[24+32*i:]
		le.PutUint32(rec[4:], data)
		le.PutUint32(rec[8:], 4)
		le.PutUint32(rec[12:], kind)
		rec[16] = byte('a' + i)
	}
	copy(pack[data:], "DATA")
	a, err := res.OpenBytes(pack)
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Entries(); len(got) != 1 || got[0].Path != "a" {
		t.Fatalf("entries %+v, want the one live file", got)
	}

	// String and double arrays, a deleted record and a one-number list.
	heap := le.AppendUint32(nil, 2)
	heap = append(heap, "x\x00yz\x00"...)
	floats := uint32(len(heap))
	heap = append(le.AppendUint64(heap, math.Float64bits(1.5)), 0)
	r, err := reg.Parse(synth.RegRaw(0, 1, 0, 5, []synth.RegRawNode{
		{Name: []byte("s"), Kind: 0x01, Data: 1, Size: 4},
		{Name: []byte("names"), Kind: 0x08, Size: floats},
		{Name: []byte("sizes"), Kind: 0x0a, Data: floats, Size: 9},
		{Name: []byte("gone"), Kind: 0x40000002, Data: 7},
		{Name: []byte("one"), Kind: 0x02, Data: 0x12345681},
	}, heap))
	if err != nil {
		t.Fatal(err)
	}
	sec := r.Section("s")
	if got := sec.Child("names").Strs; !reflect.DeepEqual(got, []string{"x", "yz"}) {
		t.Errorf("string array %q", got)
	}
	if got := sec.Child("sizes").Floats; !reflect.DeepEqual(got, []float64{1.5}) {
		t.Errorf("double array %v", got)
	}
	if sec.Child("gone") != nil {
		t.Error("a deleted record is found")
	}
	if got, ok := r.GetIntArray("s", "one"); !ok || !reflect.DeepEqual(got, []int32{0x81}) {
		t.Errorf("one-number list %v %v", got, ok)
	}

	// A map below version 951: its unit record lacks nine bytes.
	const version = 900
	full := synth.ALM(synth.ALMOptions{Width: 16, Height: 16,
		Units: []synth.ALMUnit{{Owner: 1, UnitID: 42, DefID: 9}}})
	old := append([]byte(nil), full[:alm.FileHeaderSize]...)
	le.PutUint32(old[alm.FileFormatVersion:], version)
	for at := alm.FileHeaderSize; at < len(full); {
		head := full[at : at+alm.RecordHeaderSize]
		body := full[at+alm.RecordHeaderSize:][:le.Uint32(head[alm.RecordPayloadSize:])]
		at += alm.RecordHeaderSize + len(body)
		if le.Uint32(head[alm.RecordTypeID:]) == alm.TypeUnits {
			// The definition, the two words and the byte are left out.
			body = slices.Concat(body[:alm.UnitDefinition], body[alm.UnitOwner:alm.UnitHealthMax],
				body[alm.UnitBody:alm.UnitAbsorption], body[alm.UnitFacing:])
		}
		n := len(old)
		old = append(append(old, head...), body...)
		le.PutUint32(old[n+alm.RecordPayloadSize:], uint32(len(body)))
	}
	m, err := alm.Open(old)
	if err != nil {
		t.Fatal(err)
	}
	if u := m.Units[0]; alm.UnitRecordSize(version) != 61 || u.Owner != 1 || u.UnitID != 42 || u.DefID != 0 {
		t.Errorf("unit read as %+v", u)
	}

	// One character behind the word of an effect mode is dropped.
	for suffix, ticks := range map[string]uint16{"duration 1": 16, "duration=20": 320, "duration20": 0, "charges1": 0} {
		if _, got, err := effectMode(suffix); err != nil || got != ticks {
			t.Errorf("%q: %d %v, want %d", suffix, got, err, ticks)
		}
	}
}
