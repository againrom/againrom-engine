package alm_test

import (
	"bytes"
	"reflect"
	"testing"

	"againrom/pkg/formats/alm"
)

func TestSecondGameDocumentKeepsPhysicalRecordsAndBytes(t *testing.T) {
	raw := rom2File(1600, 5, nil)
	doc, err := alm.OpenDocument(raw, alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(doc.Write(), raw) || !reflect.DeepEqual(doc.RecordTypeIDs(), rom2Order) {
		t.Fatal("physical records or bytes changed")
	}
	if len(doc.RecordPayload(0)) != 660 || len(doc.RecordPayload(1)) != 24 {
		t.Fatal("record positions follow declared rather than actual metadata size")
	}
	got, err := doc.Map()
	want, wantErr := alm.OpenFormat(raw, alm.SecondFormat)
	if err != nil || wantErr != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("document map differs: %v / %v", err, wantErr)
	}
	info, err := alm.OpenInfo(raw, alm.SecondFormat)
	if err != nil || info.Name != want.Name || info.Width != want.Width || info.Height != want.Height {
		t.Fatalf("catalogue info: %+v / %v", info, err)
	}
	raw[0] = 0
	if _, err := doc.Map(); err != nil {
		t.Fatal("caller changed retained document", err)
	}
}

var rom2Order = []uint32{0, 1, 2, 3, 5, 11, 4, 9, 8, 6, 7, 10, 12}

func rom2Meta(w, h, count5, count4, count6, c10 uint32, c11 [3]uint32, c12 uint32, name string) []byte {
	p := make([]byte, 660)
	copy(p[0x00:], le32(w))
	copy(p[0x04:], le32(h))
	copy(p[0x08:], lef32(testAngle))
	copy(p[0x1c:], le32(count5))
	copy(p[0x20:], le32(count4))
	copy(p[0x24:], le32(count6))
	copy(p[0x30:], le32(c10))
	for i, c := range c11 {
		copy(p[0x34+4*i:], le32(c))
	}
	copy(p[0x40:], le32(c12))
	copy(p[0x44:], []byte(name))
	copy(p[0x8c:], le32(0xaaaa0001))
	copy(p[0x90:], le32(0xaaaa0002))
	copy(p[0x94:], []byte("desc"))
	return p
}

func rom2Unit(x, y uint32, class int16, sub uint16, flags, serverID, owner uint32, hp int16, unitID uint16, group uint32) []byte {
	r := make([]byte, 48)
	copy(r[0x00:], le32(x))
	copy(r[0x04:], le32(y))
	copy(r[0x08:], le16(uint16(class)))
	copy(r[0x0a:], le16(sub))
	copy(r[0x0c:], le32(flags))
	copy(r[0x14:], le32(serverID))
	copy(r[0x18:], le32(owner))
	copy(r[0x24:], le16(uint16(hp)))
	copy(r[0x28:], le16(unitID))
	copy(r[0x2c:], le32(group))
	return r
}

func rom2File(version, tag uint32, mutate func(p map[uint32][]byte)) []byte {
	p := baseSections(4, 3, 0, 0, 2)
	p[0] = rom2Meta(4, 3, 0, 0, 2, 1, [3]uint32{1, 1, 1}, 2, "second")
	p[6] = concat(
		rom2Unit(5, 6, 9, 3, 0, 2000, 1, 120, 7, 41),
		rom2Unit(7, 8, 0, 0, 0x10, 901, 2, -1, 8, 42))
	p[10] = bytesN(16, 0x51)
	p[11] = bytesN(12+84+12, 0x52)
	p[12] = bytesN(28+2*28, 0x53)
	if mutate != nil {
		mutate(p)
	}
	blobs := make([][]byte, 0, len(rom2Order))
	for _, tid := range rom2Order {
		declared := uint32(len(p[tid]))
		if tid == 0 {
			declared = 644
		}
		blobs = append(blobs, concat(recordHdr(tag, 20, declared, tid, perMapConstBits), p[tid]))
	}
	return buildFile(fileHeader(almMagic, 20, 999, uint32(len(rom2Order)), version), blobs)
}

func TestSecondGameMapDecodes(t *testing.T) {
	for _, tag := range []uint32{5, 7} {
		m, err := alm.OpenFormat(rom2File(1300, tag, nil), alm.SecondFormat)
		if err != nil {
			t.Fatalf("tag %d: %v", tag, err)
		}
		if m.Width != 4 || m.Height != 3 || m.Name != "second" || m.Description != "desc" {
			t.Errorf("tag %d: header %dx%d %q %q", tag, m.Width, m.Height, m.Name, m.Description)
		}
		if m.Meta.Count10 != 1 || m.Meta.Count11 != [3]uint32{1, 1, 1} || m.Meta.Count12 != 2 ||
			m.Meta.Extra != [2]uint32{0xaaaa0001, 0xaaaa0002} {
			t.Errorf("tag %d: counts %+v", tag, m.Meta)
		}
		if len(m.Units) != 2 {
			t.Fatalf("tag %d: %d units", tag, len(m.Units))
		}
		u := m.Units[0]
		if u.X != 5 || u.Y != 6 || u.ClassID != 9 || u.ClassSubID != 3 || u.ServerID != 2000 || u.Owner != 1 ||
			u.CurrentHP != 120 || !u.HasCurrentHP || u.UnitID != 7 || u.GroupID != 41 {
			t.Errorf("tag %d: unit 0 = %+v", tag, u)
		}
		v := m.Units[1]
		if v.Flags != 0x10 || v.ServerID != 901 || v.HasCurrentHP {
			t.Errorf("tag %d: unit 1 = %+v", tag, v)
		}
		for i, n := range []int{16, 108, 84} {
			if len(m.Extension[i]) != n {
				t.Errorf("tag %d: extension %d is %d bytes, want %d", tag, 10+i, len(m.Extension[i]), n)
			}
		}
	}
	// The lists are read by their counts: below zero is none, and bytes after
	// the last record's list are never reached; a record between two others
	// with a wrong size is refused (R2-ASSET-129).
	meta := func(c10, c12 uint32) []byte { return rom2Meta(4, 3, 0, 0, 2, c10, [3]uint32{1, 1, 1}, c12, "second") }
	for _, tc := range []struct {
		name     string
		c10, c12 uint32
		b10, b12 int
		n10, n12 int
	}{
		{"count below zero", ^uint32(0), 2, 0, 84, 0, 84},
		{"last record longer", 1, 1, 16, 84, 16, 56},
		{"inner record longer", 1, 2, 32, 84, -1, 0},
		{"last record shorter", 1, 3, 16, 84, -1, 0},
	} {
		m, err := alm.OpenFormat(rom2File(1300, 5, func(p map[uint32][]byte) {
			p[0], p[10], p[12] = meta(tc.c10, tc.c12), bytesN(tc.b10, 0x51), bytesN(tc.b12, 0x53)
		}), alm.SecondFormat)
		if (err != nil) != (tc.n10 < 0) {
			t.Errorf("%s: %v", tc.name, err)
		} else if err == nil && (len(m.Extension[0]) != tc.n10 || len(m.Extension[2]) != tc.n12) {
			t.Errorf("%s: lists of %d and %d bytes, want %d and %d", tc.name, len(m.Extension[0]), len(m.Extension[2]), tc.n10, tc.n12)
		}
	}
	// Equal health words author a creature's pair and none of a person's.
	m, err := alm.OpenFormat(rom2File(1300, 5, func(p map[uint32][]byte) {
		for _, rec := range [][]byte{p[6][:48], p[6][48:]} {
			copy(rec[0x24:], le16(90))
			copy(rec[0x26:], le16(90))
		}
	}), alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	if c, p := m.Units[0], m.Units[1]; c.CurrentHP != 90 || c.Tail.HealthMax != 90 || p.HasCurrentHP || p.Tail.HealthMax != 0 {
		t.Errorf("creature %d of %d, person authored %v of %d", c.CurrentHP, c.Tail.HealthMax, p.HasCurrentHP, p.Tail.HealthMax)
	}
}

func TestSecondGameVersionRange(t *testing.T) {
	for _, v := range []uint32{1300, 1600} {
		if _, err := alm.OpenFormat(rom2File(v, 5, nil), alm.SecondFormat); err != nil {
			t.Errorf("version %d: %v", v, err)
		}
	}
	for _, v := range []uint32{1001, 1299, 1601} {
		if _, err := alm.OpenFormat(rom2File(v, 5, nil), alm.SecondFormat); err == nil {
			t.Errorf("version %d accepted", v)
		}
	}
}

func TestSecondGameRefusesWhatItCannotWalk(t *testing.T) {
	for name, mutate := range map[string]func(p map[uint32][]byte){
		"a short unit record": func(p map[uint32][]byte) { p[6] = p[6][:80] },
		"an extension size off its count": func(p map[uint32][]byte) {
			p[12] = p[12][:len(p[12])-1]
		},
		"a type-0 shorter than its span": func(p map[uint32][]byte) { p[0] = p[0][:632] },
	} {
		if _, err := alm.OpenFormat(rom2File(1300, 5, mutate), alm.SecondFormat); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFirstGameReaderRefusesSecondGameMap(t *testing.T) {
	openReject(t, rom2File(1300, 5, nil))
	openReject(t, rom2File(1300, 7, nil))
}

func TestSecondGameOpenInfoReadsLevelWord88(t *testing.T) {
	raw := rom2File(1600, 5, func(p map[uint32][]byte) {
		copy(p[0][0x80:], le32(0xdead))
		copy(p[0][0x84:], le32(4))
		copy(p[0][alm.SecondMetaLevel:], le32(7))
	})
	info, err := alm.OpenInfo(raw, alm.FormatOf(raw))
	if err != nil {
		t.Fatal(err)
	}
	if info.Word70 != 4 || info.Word74 != 7 {
		t.Fatalf("Word70=%d Word74=%d, want 4, 7", info.Word70, info.Word74)
	}
}
