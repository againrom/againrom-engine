package sav

import (
	"bytes"
	"reflect"
	"testing"
)

// The city document and the record walk share one array codec: raw bytes the
// city reader takes decode to the values the city writer puts back.
func TestDiaryArraysRoundTripThroughBothPaths(t *testing.T) {
	d := diaryArrays{dwords: []uint32{0, 7, 0xffffffff}, words: []uint16{1024, 3}}
	dw, w := d.encode()
	if len(dw) != 12 || len(w) != 4 {
		t.Fatalf("encoded %d/%d bytes", len(dw), len(w))
	}
	if got := decodeDiaryArrays(dw, w); !reflect.DeepEqual(got, d) {
		t.Fatalf("decoded %+v, want %+v", got, d)
	}
}

// A city document read by the programme walker is written back byte for byte
// by the programme step writer, with its diaries carried by the shared codec.
func TestCitySaveRoundTripsThroughTheProgramme(t *testing.T) {
	source := cityTestSource(t)
	f, err := Open(source)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := parseCityDocument(f.Body)
	if err != nil {
		t.Fatal(err)
	}
	doc.players[0].player.diary = cityDiary{diaryArrays: diaryArrays{dwords: []uint32{0, 7}, words: []uint16{1024, 3}}, reference: 5}
	body, err := serializeCityDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	again, err := parseCityDocument(body)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.players[0].player.diary, doc.players[0].player.diary) {
		t.Fatalf("diary read back as %+v", again.players[0].player.diary)
	}
	rewritten, err := serializeCityDocument(again)
	if err != nil || !bytes.Equal(rewritten, body) {
		t.Fatalf("city document rewrote differently: %v", err)
	}
}

func TestAssembleFileWritesHeaderLabelAndTailsInOrder(t *testing.T) {
	blob := []byte{1, 2, 3}
	out := assembleFile(Magic, 0x1234, blob, []byte("name"), []byte{9}, []byte{8, 7})
	if string(out[:4]) != Magic || int(u32(out, 4)) != headerLen+len(blob) || u32(out, 8) != 0x1234 || int(u32(out, 12)) != len(blob) {
		t.Fatalf("header % x", out[:headerLen])
	}
	if !bytes.Equal(out[headerLen:headerLen+3], blob) {
		t.Fatal("blob moved")
	}
	region := out[headerLen+3 : headerLen+3+labelLen]
	if string(region[:4]) != "name" || bytes.Count(region[4:], []byte{0}) != labelLen-4 {
		t.Fatal("label region not zero padded")
	}
	if !bytes.Equal(out[headerLen+3+labelLen:], []byte{9, 8, 7}) {
		t.Fatalf("tail % x", out[headerLen+3+labelLen:])
	}
	long := assembleFile(Magic, 1, nil, make([]byte, labelLen+9))
	if len(long) != headerLen+labelLen {
		t.Fatalf("an over-long label grew the file to %d", len(long))
	}
}
