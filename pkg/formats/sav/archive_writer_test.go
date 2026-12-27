package sav

import (
	"againrom/pkg/formats/bytecursor"
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

func readArchive1115(t *testing.T, b []byte, n int, retain bool) []*Record {
	t.Helper()
	w := &walker{Cursor: bytecursor.Cursor{B: b}, next: 1, classes: map[Index]string{}, objects: map[Index]*Record{}, retainGraph: retain}
	var roots []*Record
	for i := 0; i < n; i++ {
		r, err := w.object(0)
		if err != nil {
			t.Fatal(err)
		}
		roots = append(roots, r)
	}
	if w.Off != len(b) {
		t.Fatalf("reader stopped at %d of %d", w.Off, len(b))
	}
	return roots
}

func TestArchive1115SparseAliasesDetachedAndReminted(t *testing.T) {
	s := newStream()
	s.obj("Sack") // class1, object2
	s.token(0x1413, 23, 42, 70, 0, 0)
	s.u32(0x11223344)
	s.u32(4)
	s.null()
	s.item(wantPiece{class: "Weapon", code: 0x2345, row: 3, stack: 2})
	weaponIndex := s.classes["Weapon"] + 1
	s.backref(weaponIndex)
	s.null()
	s.u32(0x44556677)
	s.u32(0x8899aabb)
	s.null()
	s.backref(2)
	expected := append([]byte(nil), s.b...)
	roots := readArchive1115(t, s.b, 3, true)
	if len(roots[0].Refs["Contents"]) != 2 {
		t.Fatal("compact projection changed")
	}
	refs := roots[0].RefSlots["Contents"]
	if len(refs) != 4 || refs[0] != nil || refs[3] != nil || refs[1] != refs[2] {
		t.Fatal("sparse alias lost")
	}
	roots = detachArchiveRecords(roots)
	clear(s.b)
	if roots[0] != roots[2] || roots[0].Off != 0 || roots[0].End != 0 || roots[0].Index != 0 {
		t.Fatal("source coordinates retained or alias lost")
	}
	got, err := serializeArchiveReferences(roots)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, expected) {
		t.Fatal("detached graph did not reconstruct literal archive")
	}
	// New root order changes archive indices. The original indices and source
	// bytes are unavailable; both container aliases must name the new object.
	weapon := roots[0].RefSlots["Contents"][1]
	got, err = serializeArchiveReferences([]*Record{weapon, roots[0], weapon})
	if err != nil {
		t.Fatal(err)
	}
	reloaded := readArchive1115(t, got, 3, true)
	if reloaded[0] != reloaded[2] || reloaded[1].RefSlots["Contents"][1] != reloaded[0] || reloaded[1].RefSlots["Contents"][2] != reloaded[0] {
		t.Fatal("reminted alias mismatch")
	}
	weapon.Value["F42"] = 7
	changed, err := serializeArchiveReferences([]*Record{weapon})
	if err != nil {
		t.Fatal(err)
	}
	if readArchive1115(t, changed, 1, true)[0].Value["F42"] != 7 {
		t.Fatal("writer ignored changed named value")
	}
}

func TestArchive1115PlayerGroupsBooksAndInlineDiary(t *testing.T) {
	f := &File{Body: (walkFixture{mapName: "10.alm", mission: 10, groups: 2, chars: []wantChar{
		{name: "one", runtimeID: 1, journal: 2, book: func(s *stream) {
			s.u8(1)
			s.u32(0x12345678)
			s.u32(4)
			s.null()
			s.obj("Spell")
			idx := s.next - 1
			s.u8(6)
			s.u8(9)
			s.u8(10)
			s.u16(0x0c0c)
			s.u32(0xb0000006)
			s.backref(idx)
		}},
		{name: "two", runtimeID: 2, journal: -1},
	}}).body()}
	if err := f.readHead(); err != nil {
		t.Fatal(err)
	}
	w := &walker{Cursor: bytecursor.Cursor{B: f.Body, Off: f.Head.End}, next: 1, classes: map[Index]string{}, objects: map[Index]*Record{}, retainGraph: true}
	p, err := w.object(0)
	if err != nil {
		t.Fatal(err)
	}
	expected := append([]byte(nil), f.Body[f.Head.End:w.Off]...)
	roots := detachArchiveRecords([]*Record{p})
	clear(f.Body)
	got, err := serializeArchiveReferences(roots)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, expected) {
		t.Fatal("Player/Group/inline Diary programme differs")
	}
	actor := roots[0].Groups[0].RefSlots["Actors"][0]
	if actor.Value["SpellsHeader"] != 0x12345678 || actor.RefSlots["Spells"][0] != nil || actor.RefSlots["Spells"][1] != actor.RefSlots["Spells"][2] {
		t.Fatal("book header/slots lost")
	}
	if len(roots[0].Refs["Diary"][0].Raw["Journal"]) != 4*playerJournal {
		t.Fatal("inline Diary array lost")
	}
	// No default value can make the historical compact-only projection an
	// exact graph, even when a missing array happened to have length zero.
	compact := readArchive1115(t, expected, 1, false)
	if b, err := serializeArchiveReferences(compact); err == nil || b != nil {
		t.Fatal("accepted lossy projection")
	}
}

func TestArchive1115NonemptyWordAndRawArrays(t *testing.T) {
	s := newStream()
	s.human(wantChar{name: "words", runtimeID: 1, journal: -1})
	// Literal Unit programme: Token37 + effect-count4, then U15C count.
	at := 6 + len("Human") + 37 + 4
	b := append([]byte(nil), s.b[:at]...)
	b = append(b, 2, 0, 0x34, 0x12, 0x78, 0x56)
	b = append(b, s.b[at+2:]...)
	r := readArchive1115(t, b, 1, true)
	if !bytes.Equal(r[0].Raw["U15C"], []byte{0x34, 0x12, 0x78, 0x56}) {
		t.Fatal("Unit words discarded")
	}
	got, err := serializeArchiveReferences(detachArchiveRecords(r))
	if err != nil || !bytes.Equal(got, b) {
		t.Fatalf("word-array inverse: %v", err)
	}
	o := newStream()
	o.obj("Outpost")
	o.token(0x1615, 128, 128, 2, 1, 0)
	o.raw(40, 0x31)
	o.u32(11)
	o.u32(12)
	o.u32(13)
	o.u32(14)
	o.u16(2)
	o.raw(16, 0x72)
	or := readArchive1115(t, o.b, 1, true)
	got, err = serializeArchiveReferences(detachArchiveRecords(or))
	if err != nil || !bytes.Equal(got, o.b) {
		t.Fatalf("raw-array inverse: %v", err)
	}
}

func TestArchive1115RefusesInvalidGraphsWithoutOutput(t *testing.T) {
	s := newStream()
	s.obj("Sack")
	s.token(0x1413, 128, 128, 1, 0, 0)
	s.u32(0)
	s.u32(0)
	s.u32(0)
	s.u32(0)
	original := readArchive1115(t, s.b, 1, true)
	for name, mutate := range map[string]func(*Record){
		"missing scalar": func(r *Record) { delete(r.Value, "S3C") },
		"byte width":     func(r *Record) { r.Value["T0C"] = 256 },
		"word width":     func(r *Record) { r.Value["T0E"] = 0x10000 },
		"count":          func(r *Record) { r.Counts["Contents"] = MaxArchiveIndex + 1 },
		"lost slot":      func(r *Record) { r.Counts["Contents"] = 1 },
		"class":          func(r *Record) { r.Class = "Missing" },
	} {
		t.Run(name, func(t *testing.T) {
			r := detachArchiveRecords(original)
			mutate(r[0])
			b, err := serializeArchiveReferences(r)
			if err == nil || b != nil {
				t.Fatal("invalid graph produced output")
			}
		})
	}
	w := newArchiveWriter()
	doc := DocumentData{Objects: make([]DocumentRecordData, 0x7ffe)}
	for i := range doc.Objects {
		doc.Objects[i].Class = "Item"
	}
	if doc.WideArchive() {
		t.Fatal("last ordinary archive index forced SAVX")
	}
	doc.Objects[0].Class = "Sack"
	if !doc.WideArchive() {
		t.Fatal("class introductions did not count toward SAVX")
	}
	w.next, w.wideIndices = 0x7fff, true
	other := *original[0]
	for _, r := range []*Record{original[0], &other, original[0]} {
		if err := w.reference(r, 0); err != nil {
			t.Fatal(err)
		}
	}
	reader := &walker{Cursor: bytecursor.Cursor{B: w.b}, next: 0x7fff, classes: map[Index]string{}, objects: map[Index]*Record{}}
	for _, want := range []Index{0x8000, 0x8001, 0x8000} {
		got, err := reader.object(0)
		if err != nil || got == nil || got != reader.objects[want] {
			t.Fatalf("extended reference %#x: %v", want, err)
		}
	}
	w = newArchiveWriter()
	w.next, w.wideIndices = MaxArchiveIndex, true
	if err := w.reference(original[0], 0); err == nil || !strings.Contains(err.Error(), "index") {
		t.Fatal("unbounded archive index")
	}
	if binary.LittleEndian.Uint16(s.b) != classIntro {
		t.Fatal("source mutated")
	}
}

func TestWideArchiveDocumentAliases(t *testing.T) {
	literal := func(class string) DocumentData {
		raw, _ := rootSackDocumentLiteral(t, func(s *stream) { archiveClassLiteral(s, class) })
		d, err := DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := literal("Item")
	item := literal("Shield").Objects[1]
	refs := make([]Index, 70000)
	for len(d.Objects) < len(refs)-2 {
		d.Objects = append(d.Objects, d.Objects[1])
	}
	d.Objects = append(d.Objects, item, item)
	for i := range refs[:len(refs)-1] {
		refs[i] = Index(i + 2)
	}
	refs[len(refs)-1] = Index(len(d.Objects))
	*documentRefsForField(t, &d.Objects[0], "Contents") = refs
	*documentCountForField(t, &d.Objects[0], "Contents") = uint32(len(refs))
	if !d.WideArchive() {
		t.Fatal("large document requires SAVX")
	}
	wire, err := EncodeDocumentData(d)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseSaveDocument(wire)
	if err != nil {
		t.Fatal(err)
	}
	var origins []DocumentObjectOrigin
	got, err := documentDataFromDocument(parsed, &origins)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Objects) != len(d.Objects) || len(origins) != len(d.Objects) || origins[len(origins)-1] != (DocumentObjectOrigin{70003, 70000}) {
		t.Fatalf("lost wide objects or origins: %d, %d", len(got.Objects), len(origins))
	}
	slots := *documentRefsForField(t, &got.Objects[0], "Contents")
	if end, fresh := refSpan(10, &Record{Index: origins[len(origins)-1].ArchiveIndex}); fresh || end != 18 {
		t.Fatal("patch cursor skipped the wrong reference width")
	}
	if !slices.Equal(slots, refs) || got.Objects[69999].Class != "Shield" {
		t.Fatal("wide class or object alias lost")
	}
	bad := walker{Cursor: bytecursor.Cursor{B: []byte{255, 255, 255, 255}}}
	if err := bad.step(step{op: stpContainer, name: "Contents"}, newRecord("Sack", 0, 1), 0); err == nil {
		t.Fatal("accepted oversized container count")
	}
	for _, b := range [][]byte{{0, 128, 0, 0}, {0, 128, 0, 0, 4, 0, 0, 0}, {0, 128, 0, 0, 255, 255, 255, 255}} {
		reader := walker{Cursor: bytecursor.Cursor{B: b}}
		if _, err := reader.object(0); err == nil {
			t.Fatalf("accepted invalid reference %x", b)
		}
	}
}

func TestOrdinaryArchiveKeepsLiteralBytes(t *testing.T) {
	raw, body := rootSackDocumentLiteral(t, func(s *stream) { archiveClassLiteral(s, "Item") })
	d, err := DecodeDocumentData(raw)
	if err != nil || d.WideArchive() {
		t.Fatalf("ordinary archive: %v", err)
	}
	wire, err := EncodeDocumentData(d)
	if err != nil {
		t.Fatal(err)
	}
	file, err := Open(wire)
	if err != nil || !bytes.Equal(file.Body, body) {
		t.Fatalf("ordinary SAV body changed: %v", err)
	}
	end := int(binary.LittleEndian.Uint32(raw[4:])) + 256
	if len(wire) < end || !bytes.Equal(wire[:end], raw[:end]) {
		t.Fatal("ordinary SAV header, compressed archive or label changed")
	}
	reloaded, err := DecodeDocumentData(wire)
	if err != nil {
		t.Fatal(err)
	}
	again, err := EncodeDocumentData(reloaded)
	if err != nil || !bytes.Equal(again, wire) {
		t.Fatalf("ordinary SAV bytes changed on reload: %v", err)
	}
}
