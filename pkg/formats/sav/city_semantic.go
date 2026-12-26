package sav

import (
	"againrom/pkg/formats/bytecursor"
	"againrom/pkg/savedclass"
	"encoding/binary"
	"fmt"
	"sort"
)

// cityObject is a detached, typed CArchive object. It deliberately retains no
// source offsets, encoded tags, compressed bytes, or backing File. Fixed-width
// fields whose meanings are not yet known remain attached to their named class
// member, so a city can be reminted without inventing a value for them.
type cityObject struct {
	sourceIndex uint16
	class       string
	player      *cityPlayer
	unit        *cityUnit
	item        *cityItem
	effect      *cityEffect
	spell       *citySpell
	diary       *cityDiary
}

type cityPlayer struct {
	name   string
	fixed  []byte
	groups []cityGroup
	raw32  []byte
	diary  cityDiary
}

type cityGroup struct {
	words20 []uint16
	raw80   []byte
	words3c []uint16
	actors  []*cityObject
	f1c     uint32
	f40     uint32
	f44     uint32
}

type cityDiary struct {
	diaryArrays
	reference uint32
}

type cityUnit struct {
	token          []byte
	effects        []*cityObject
	words15c       []uint16
	words178       []uint16
	rawA6          []byte
	rawBE          []byte
	raw114         []byte
	rawD4          []byte
	raw154         []byte
	raw158         []byte
	words158       []uint16
	scalar1        []byte
	reference74    *cityObject
	reference78    *cityObject
	name           string
	scalar2        []byte
	reference68    *cityObject
	containerFlag  byte
	container      []*cityObject
	containerTails [2]uint32
	spellbookFlag  byte
	spellbookDWord uint32
	spellbookCount uint32
	spells         []*cityObject
	scalarTail     []byte
	xp             []byte
	equipment      []*cityObject
}

type cityItem struct {
	token       []byte
	effects     []*cityObject
	fields      []byte
	derived     []byte
	weaponExtra *cityObject
}

type cityEffect struct {
	token  []byte
	fields []byte
}

type citySpell struct{ fields []byte }

type cityDocument struct {
	counter04    uint32
	counter00    uint32
	mapName      string
	head         [13]uint32
	playerList   uint32
	players      []*cityObject
	deadActors   []*cityObject
	worldHalf    byte
	marker       uint32
	globalDWord  uint32
	trailerState []byte
	objects      map[uint16]*cityObject
}

// The city's typed objects and the class programmes meet in one place: the
// programme walker reads a Record graph, the programme step writer writes one,
// and the two functions below are the only mapping between that graph and the
// typed objects. No class body is laid out here.

func cityClone(b []byte) []byte { return append([]byte(nil), b...) }

// cityRunBytes is one straight run of a record's members as the bytes the
// archive holds.
func cityRunBytes(rec *Record, members []Member) ([]byte, error) {
	return (Class{Name: rec.Class, Members: members}).encode(Fields{Value: rec.Value, Text: rec.Text, Raw: rec.Raw})
}

// cityRunFill sets a record's members from exactly the bytes of one run.
func cityRunFill(rec *Record, members []Member, b []byte, what string) error {
	f, err := (Class{Name: rec.Class, Members: members}).decode(b, 0)
	if err != nil {
		return fmt.Errorf("sav: city %s %s: %w", rec.Class, what, err)
	}
	if f.End != len(b) {
		return fmt.Errorf("sav: city %s %s has %d bytes, want %d", rec.Class, what, len(b), f.End)
	}
	for k, v := range f.Value {
		rec.Value[k] = v
	}
	for k, v := range f.Text {
		rec.Text[k] = v
	}
	for k, v := range f.Raw {
		rec.Raw[k] = cityClone(v)
	}
	return nil
}

func cityRawLen(rec *Record, name string, n int) ([]byte, error) {
	b, ok := rec.Raw[name]
	if !ok || len(b) != n {
		return nil, fmt.Errorf("sav: city %s %s has %d bytes, want %d", rec.Class, name, len(b), n)
	}
	return cityClone(b), nil
}

func cityDiaryOf(rec *Record) (cityDiary, error) {
	if rec == nil || rec.Class != "Diary" {
		return cityDiary{}, fmt.Errorf("sav: city Diary record is missing")
	}
	return cityDiary{diaryArrays: decodeDiaryArrays(rec.Raw["Journal"], rec.Raw["JournalWords"]), reference: rec.Value["D2C"]}, nil
}

func cityDiaryRecord(d cityDiary) *Record {
	rec := newRecord("Diary", 0, 0)
	dwords, words := d.encode()
	rec.Counts["Journal"], rec.Raw["Journal"] = len(d.dwords), dwords
	rec.Counts["JournalWords"], rec.Raw["JournalWords"] = len(d.words), words
	rec.Value["D2C"] = d.reference
	return rec
}

// cityObjectsFromRecords builds the typed object of every record the index
// names, with the references between them rejoined.
func cityObjectsFromRecords(index map[*Record]uint16) (map[*Record]*cityObject, error) {
	objs := make(map[*Record]*cityObject, len(index))
	for rec, i := range index {
		objs[rec] = &cityObject{sourceIndex: i, class: rec.Class}
	}
	var refErr error
	ref := func(r *Record) *cityObject {
		o := objs[r]
		if r != nil && o == nil && refErr == nil {
			refErr = fmt.Errorf("sav: city %s reference has no archive index", r.Class)
		}
		return o
	}
	refs := func(rs []*Record) []*cityObject {
		out := make([]*cityObject, len(rs))
		for i, r := range rs {
			out[i] = ref(r)
		}
		return out
	}
	one := func(rec *Record, name string) *cityObject {
		if s := rec.RefSlots[name]; len(s) == 1 {
			return ref(s[0])
		}
		if refErr == nil {
			refErr = fmt.Errorf("sav: city %s has no %s reference slot", rec.Class, name)
		}
		return nil
	}
	for rec, obj := range objs {
		var err error
		switch rec.Class {
		case "Player":
			p := &cityPlayer{name: rec.Text["Name"]}
			obj.player = p
			if p.fixed, err = cityRunBytes(rec, playerMembers[1:]); err != nil {
				return nil, err
			}
			for _, g := range rec.Groups {
				cg := cityGroup{words20: leWords(g.Raw["G20"]), words3c: leWords(g.Raw["G4C"]), actors: refs(g.RefSlots["Actors"]),
					f1c: g.Value["G1C"], f40: g.Value["G40"], f44: g.Value["G44"]}
				if cg.raw80, err = cityRawLen(g, "G3C", 80); err != nil {
					return nil, err
				}
				p.groups = append(p.groups, cg)
			}
			if p.raw32, err = cityRawLen(rec, PlayerTailName, PlayerTailLen); err != nil {
				return nil, err
			}
			if d := rec.Refs["Diary"]; len(d) == 1 {
				p.diary, err = cityDiaryOf(d[0])
			} else {
				err = fmt.Errorf("sav: city Player has no embedded Diary")
			}
		case "Unit", "Human", "Humanoid":
			u := &cityUnit{}
			obj.unit = u
			if u.token, err = cityRunBytes(rec, tokenMembers); err != nil {
				return nil, err
			}
			u.effects = refs(rec.RefSlots["Effects"])
			u.words15c, u.words178, u.words158 = leWords(rec.Raw["U15C"]), leWords(rec.Raw["U178"]), leWords(rec.Raw["U158_90"])
			for _, f := range []struct {
				dst  *[]byte
				name string
				n    int
			}{{&u.rawA6, "UA6", 24}, {&u.rawBE, "UBE", 22}, {&u.raw114, "U114", 24}, {&u.rawD4, "UD4", 64}, {&u.raw154, "U154", 180}, {&u.raw158, "U158", 148}} {
				if *f.dst, err = cityRawLen(rec, f.name, f.n); err != nil {
					return nil, err
				}
			}
			if u.scalar1, err = cityRunBytes(rec, unitStoreA); err != nil {
				return nil, err
			}
			u.reference74, u.reference78 = one(rec, HeldWeaponField), one(rec, HeldShieldField)
			u.name = rec.Text["Name"]
			if u.scalar2, err = cityRunBytes(rec, unitStoreB[1:]); err != nil {
				return nil, err
			}
			u.reference68 = one(rec, "U68")
			u.containerFlag = byte(rec.Value["HasInventory"])
			if u.containerFlag != 0 {
				u.container = refs(rec.RefSlots["Inventory"])
				u.containerTails = [2]uint32{rec.Value["Inventory1C"], rec.Value["Inventory20"]}
			}
			u.spellbookFlag = byte(rec.Value["HasSpellbook"])
			if u.spellbookFlag != 0 {
				u.spellbookDWord, u.spellbookCount = rec.Value["SpellsHeader"], uint32(rec.Counts["Spells"])
				if u.spellbookCount == 0 {
					return nil, fmt.Errorf("sav: city %s present spellbook count is 0", rec.Class)
				}
				if s := rec.RefSlots["Spells"]; len(s) > 0 {
					u.spells = refs(s)
				}
			}
			if u.scalarTail, err = cityRunBytes(rec, unitStoreC); err != nil {
				return nil, err
			}
			if rec.Class != "Unit" {
				if u.xp, err = cityRawLen(rec, "H1CC", 24); err != nil {
					return nil, err
				}
				u.equipment = append(refs(rec.RefSlots[WornField]), one(rec, "Diary"))
			}
		case "Item", "Armor", "Shield", "Weapon":
			i := &cityItem{}
			obj.item = i
			if i.token, err = cityRunBytes(rec, tokenMembers); err != nil {
				return nil, err
			}
			i.effects = refs(rec.RefSlots["Effects"])
			if i.fields, err = cityRunBytes(rec, itemMembers); err != nil {
				return nil, err
			}
			if members := cityItemDerived[rec.Class]; members != nil {
				if i.derived, err = cityRunBytes(rec, members); err != nil {
					return nil, err
				}
			}
			if rec.Class == "Weapon" {
				i.weaponExtra = one(rec, "WeaponSpell")
			}
		case savedclass.EffectName:
			e := &cityEffect{}
			obj.effect = e
			if e.token, err = cityRunBytes(rec, tokenMembers); err != nil {
				return nil, err
			}
			e.fields, err = cityRunBytes(rec, effectMembers)
		case "Spell":
			s := &citySpell{}
			obj.spell = s
			s.fields, err = cityRunBytes(rec, spellMembers)
		case "Diary":
			var d cityDiary
			d, err = cityDiaryOf(rec)
			obj.diary = &d
		default:
			err = fmt.Errorf("sav: city object has unsupported class %q", rec.Class)
		}
		if err != nil {
			return nil, err
		}
	}
	if refErr != nil {
		return nil, refErr
	}
	return objs, nil
}

// cityItemDerived is the run each item class carries past itemMembers.
var cityItemDerived = map[string][]Member{"Weapon": weaponMembers, "Armor": armorMembers, "Shield": shieldMembers}

// cityArchiveWriter writes city objects through the programme step writer.
type cityArchiveWriter struct {
	*archiveWriter
	records map[*cityObject]*Record
}

func newCityArchiveWriter() *cityArchiveWriter {
	w := newArchiveWriter()
	w.wideIndices = true
	return &cityArchiveWriter{archiveWriter: w, records: map[*cityObject]*Record{}}
}

func (w *cityArchiveWriter) reference(obj *cityObject) error {
	rec, err := w.record(obj)
	if err != nil {
		return err
	}
	return w.archiveWriter.reference(rec, 0)
}

// indices answers the archive index each written object took.
func (w *cityArchiveWriter) indices() map[*cityObject]uint16 {
	out := make(map[*cityObject]uint16, len(w.records))
	for obj, rec := range w.records {
		if i, ok := w.archiveWriter.objects[rec]; ok {
			out[obj] = i
		}
	}
	return out
}

// record is the Record of a typed object, shared when the object is.
func (w *cityArchiveWriter) record(obj *cityObject) (*Record, error) {
	if obj == nil {
		return nil, nil
	}
	if rec, ok := w.records[obj]; ok {
		return rec, nil
	}
	rec := newRecord(obj.class, 0, 0)
	w.records[obj] = rec
	var err error
	recs := func(os []*cityObject) []*Record {
		out := make([]*Record, len(os))
		for i, o := range os {
			var r *Record
			if r, err = w.record(o); err != nil {
				return nil
			}
			out[i] = r
		}
		return out
	}
	slot := func(name string, o *cityObject) {
		r, e := w.record(o)
		if e != nil && err == nil {
			err = e
		}
		rec.RefSlots[name] = []*Record{r}
	}
	list := func(name string, os []*cityObject) {
		r := recs(os)
		rec.Counts[name], rec.RefSlots[name] = len(os), r
	}
	words := func(name string, v []uint16) {
		rec.Counts[name], rec.Raw[name] = len(v), appendLEWords(nil, v)
	}
	raw := func(name string, b []byte, n int) {
		if len(b) != n && err == nil {
			err = fmt.Errorf("sav: city %s %s has %d bytes, want %d", obj.class, name, len(b), n)
		}
		rec.Raw[name] = cityClone(b)
	}
	fill := func(members []Member, b []byte, what string) {
		if e := cityRunFill(rec, members, b, what); e != nil && err == nil {
			err = e
		}
	}
	switch obj.class {
	case "Player":
		p := obj.player
		if p == nil {
			return nil, fmt.Errorf("sav: city Player has no body")
		}
		rec.Text["Name"] = p.name
		fill(playerMembers[1:], p.fixed, "fixed")
		rec.Counts["Groups"] = len(p.groups)
		for _, g := range p.groups {
			gr := newRecord("Group", 0, 0)
			words20, words3c := g.words20, g.words3c
			gr.Counts["G20"], gr.Raw["G20"] = len(words20), appendLEWords(nil, words20)
			gr.Counts["G4C"], gr.Raw["G4C"] = len(words3c), appendLEWords(nil, words3c)
			if len(g.raw80) != 80 && err == nil {
				err = fmt.Errorf("sav: city Player group raw80 has %d bytes, want 80", len(g.raw80))
			}
			gr.Raw["G3C"] = cityClone(g.raw80)
			gr.Counts["Actors"], gr.RefSlots["Actors"] = len(g.actors), recs(g.actors)
			gr.Value["G1C"], gr.Value["G40"], gr.Value["G44"] = g.f1c, g.f40, g.f44
			rec.Groups = append(rec.Groups, gr)
		}
		raw(PlayerTailName, p.raw32, PlayerTailLen)
		rec.Refs["Diary"], rec.Counts["Diary"] = []*Record{cityDiaryRecord(p.diary)}, 1
	case "Unit", "Human", "Humanoid":
		u := obj.unit
		if u == nil {
			return nil, fmt.Errorf("sav: city %s has no body", obj.class)
		}
		fill(tokenMembers, u.token, "Token")
		list("Effects", u.effects)
		words("U15C", u.words15c)
		words("U178", u.words178)
		words("U158_90", u.words158)
		raw("UA6", u.rawA6, 24)
		raw("UBE", u.rawBE, 22)
		raw("U114", u.raw114, 24)
		raw("UD4", u.rawD4, 64)
		raw("U154", u.raw154, 180)
		raw("U158", u.raw158, 148)
		fill(unitStoreA, u.scalar1, "scalar1")
		slot(HeldWeaponField, u.reference74)
		slot(HeldShieldField, u.reference78)
		rec.Text["Name"] = u.name
		fill(unitStoreB[1:], u.scalar2, "scalar2")
		slot("U68", u.reference68)
		if u.containerFlag > 1 || u.spellbookFlag > 1 {
			return nil, fmt.Errorf("sav: city %s has invalid presence flags %d/%d", obj.class, u.containerFlag, u.spellbookFlag)
		}
		rec.Value["HasInventory"] = uint32(u.containerFlag)
		if u.containerFlag != 0 {
			list("Inventory", u.container)
			rec.Value["Inventory1C"], rec.Value["Inventory20"] = u.containerTails[0], u.containerTails[1]
		}
		rec.Value["HasSpellbook"] = uint32(u.spellbookFlag)
		if u.spellbookFlag != 0 {
			if u.spellbookCount != uint32(len(u.spells))+1 {
				return nil, fmt.Errorf("sav: city %s spellbook count=%d refs=%d", obj.class, u.spellbookCount, len(u.spells))
			}
			rec.Value["SpellsHeader"], rec.Counts["Spells"] = u.spellbookDWord, int(u.spellbookCount)
			rec.RefSlots["Spells"] = recs(u.spells)
		}
		fill(unitStoreC, u.scalarTail, "scalar tail")
		if obj.class != "Unit" {
			raw("H1CC", u.xp, 24)
			if len(u.equipment) != EquipmentSlots+1 {
				return nil, fmt.Errorf("sav: city %s equipment has %d refs, want %d", obj.class, len(u.equipment), EquipmentSlots+1)
			}
			rec.RefSlots[WornField] = recs(u.equipment[:EquipmentSlots])
			rec.Counts[WornField] = EquipmentSlots
			slot("Diary", u.equipment[EquipmentSlots])
		}
	case "Item", "Armor", "Shield", "Weapon":
		i := obj.item
		if i == nil {
			return nil, fmt.Errorf("sav: city %s has no body", obj.class)
		}
		fill(tokenMembers, i.token, "Token")
		list("Effects", i.effects)
		fill(itemMembers, i.fields, "fields")
		if members := cityItemDerived[obj.class]; members != nil {
			fill(members, i.derived, "derived")
		} else if len(i.derived) != 0 {
			return nil, fmt.Errorf("sav: city %s derived has %d bytes, want 0", obj.class, len(i.derived))
		}
		if obj.class == "Weapon" {
			slot("WeaponSpell", i.weaponExtra)
		}
	case savedclass.EffectName:
		if obj.effect == nil {
			return nil, fmt.Errorf("sav: city Effect has no body")
		}
		fill(tokenMembers, obj.effect.token, "Token")
		fill(effectMembers, obj.effect.fields, "fields")
	case "Spell":
		if obj.spell == nil {
			return nil, fmt.Errorf("sav: city Spell has no body")
		}
		fill(spellMembers, obj.spell.fields, "fields")
	case "Diary":
		if obj.diary == nil {
			return nil, fmt.Errorf("sav: city Diary has no body")
		}
		*rec = *cityDiaryRecord(*obj.diary)
	default:
		return nil, fmt.Errorf("sav: cannot serialize city class %q", obj.class)
	}
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// cityReadReferences reads n archive references from b, as one reference
// stream, and answers their typed objects with every object by archive index.
func cityReadReferences(b []byte, n int, what string) ([]*cityObject, map[uint16]*cityObject, error) {
	w := &walker{Cursor: bytecursor.Cursor{B: b}, next: 1, classes: map[uint16]string{}, objects: map[uint16]*Record{}, retainGraph: true, prof: FirstGame}
	roots, err := w.completeRoots(what, uint32(n), "Token", false)
	if err != nil {
		return nil, nil, err
	}
	if w.Off != len(b) {
		return nil, nil, fmt.Errorf("sav: trailing %s fields", what)
	}
	index := make(map[*Record]uint16, len(w.objects))
	for i, r := range w.objects {
		index[r] = i
	}
	graph, err := cityObjectsFromRecords(index)
	if err != nil {
		return nil, nil, err
	}
	out := make([]*cityObject, len(roots))
	for i, r := range roots {
		out[i] = graph[r]
	}
	objects := make(map[uint16]*cityObject, len(graph))
	for r, o := range graph {
		objects[index[r]] = o
	}
	return out, objects, nil
}

func cityTrailerBytes(t TrailerBody) []byte {
	out := binary.LittleEndian.AppendUint32(nil, t.TurnTracing)
	out = binary.LittleEndian.AppendUint32(out, t.ScriptTracing)
	for _, v := range t.Residual {
		out = binary.LittleEndian.AppendUint32(out, v)
	}
	return out
}

func parseCityDocument(body []byte) (*cityDocument, error) {
	ad, err := parseArchiveDocumentFor(body, FirstGame)
	if err != nil {
		return nil, err
	}
	if ad.world != nil {
		return nil, fmt.Errorf("sav: city authoring requires a no-world save, selector is 1")
	}
	if ad.marker != 0xbadface1 {
		return nil, fmt.Errorf("sav: city document marker is %#08x", ad.marker)
	}
	graph, err := cityObjectsFromRecords(ad.origins)
	if err != nil {
		return nil, err
	}
	d := &cityDocument{
		counter04: ad.head.CounterA, counter00: ad.head.CounterB, mapName: ad.head.MapName,
		playerList: ad.head.PlayerListField, marker: ad.marker, globalDWord: ad.global,
		trailerState: cityTrailerBytes(ad.trailer), objects: make(map[uint16]*cityObject, len(graph)),
	}
	copy(d.head[:], ad.head.Reserved[:])
	d.head[11], d.head[12] = ad.head.Mission, ad.head.Difficulty
	for r, o := range graph {
		d.objects[ad.origins[r]] = o
	}
	for i, r := range ad.players {
		d.players = append(d.players, graph[r])
		if r != nil && (r.Class != "Player" || graph[r].player == nil) {
			return nil, fmt.Errorf("sav: city Player %d is not a Player object", i)
		}
	}
	for _, r := range ad.dead {
		d.deadActors = append(d.deadActors, graph[r])
	}
	return d, nil
}

func serializeCityDocument(d *cityDocument) ([]byte, error) {
	if d.worldHalf != 0 {
		return nil, fmt.Errorf("sav: city serializer refuses world-half=%d", d.worldHalf)
	}
	if d.marker != 0xbadface1 {
		return nil, fmt.Errorf("sav: city serializer refuses marker %#08x", d.marker)
	}
	if len(d.trailerState) != 400 {
		return nil, fmt.Errorf("sav: city trailer state has %d bytes, want 400", len(d.trailerState))
	}
	w := newCityArchiveWriter()
	ad := &archiveDocument{marker: d.marker, global: d.globalDWord, prof: FirstGame}
	ad.head = Head{CounterA: d.counter04, CounterB: d.counter00, MapName: d.mapName,
		Mission: d.head[11], Difficulty: d.head[12], PlayerListField: d.playerList}
	copy(ad.head.Reserved[:], d.head[:11])
	ad.trailer.TurnTracing = binary.LittleEndian.Uint32(d.trailerState)
	ad.trailer.ScriptTracing = binary.LittleEndian.Uint32(d.trailerState[4:])
	for i := range ad.trailer.Residual {
		ad.trailer.Residual[i] = binary.LittleEndian.Uint32(d.trailerState[8+4*i:])
	}
	for _, o := range d.players {
		r, err := w.record(o)
		if err != nil {
			return nil, err
		}
		ad.players = append(ad.players, r)
	}
	for _, o := range d.deadActors {
		r, err := w.record(o)
		if err != nil {
			return nil, err
		}
		ad.dead = append(ad.dead, r)
	}
	return serializeArchiveDocument(ad)
}

func cityAppendU16(dst []byte, v uint16) []byte { return binary.LittleEndian.AppendUint16(dst, v) }
func cityAppendU32(dst []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(dst, v) }

func cityAppendCount(dst []byte, n int) ([]byte, error) {
	if n < 0 || uint64(n) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("sav: city count %d does not fit u32", n)
	}
	if n < 0xffff {
		return cityAppendU16(dst, uint16(n)), nil
	}
	dst = cityAppendU16(dst, 0xffff)
	return cityAppendU32(dst, uint32(n)), nil
}

func cityAppendCString(dst []byte, s string) ([]byte, error) {
	n := len(s)
	if uint64(n) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("sav: city string of %d bytes does not fit u32", n)
	}
	switch {
	case n < 0xff:
		dst = append(dst, byte(n))
	case n < 0xffff:
		dst = append(dst, 0xff)
		dst = cityAppendU16(dst, uint16(n))
	default:
		dst = append(dst, 0xff)
		dst = cityAppendU16(dst, 0xffff)
		dst = cityAppendU32(dst, uint32(n))
	}
	return append(dst, s...), nil
}

func cloneCityDocument(source *cityDocument) *cityDocument {
	objects := map[*cityObject]*cityObject{}
	cloneDiary := func(d cityDiary) cityDiary {
		return cityDiary{diaryArrays: diaryArrays{dwords: append([]uint32(nil), d.dwords...), words: append([]uint16(nil), d.words...)}, reference: d.reference}
	}
	var cloneObject func(*cityObject) *cityObject
	cloneRefs := func(source []*cityObject) []*cityObject {
		out := make([]*cityObject, len(source))
		for i, obj := range source {
			out[i] = cloneObject(obj)
		}
		return out
	}
	cloneObject = func(source *cityObject) *cityObject {
		if source == nil {
			return nil
		}
		if out, ok := objects[source]; ok {
			return out
		}
		out := &cityObject{sourceIndex: source.sourceIndex, class: source.class}
		objects[source] = out
		if p := source.player; p != nil {
			cp := &cityPlayer{name: p.name, fixed: append([]byte(nil), p.fixed...), raw32: append([]byte(nil), p.raw32...), diary: cloneDiary(p.diary)}
			for _, g := range p.groups {
				cp.groups = append(cp.groups, cityGroup{words20: append([]uint16(nil), g.words20...), raw80: append([]byte(nil), g.raw80...), words3c: append([]uint16(nil), g.words3c...), actors: cloneRefs(g.actors), f1c: g.f1c, f40: g.f40, f44: g.f44})
			}
			out.player = cp
		}
		if u := source.unit; u != nil {
			out.unit = &cityUnit{
				token: append([]byte(nil), u.token...), effects: cloneRefs(u.effects), words15c: append([]uint16(nil), u.words15c...), words178: append([]uint16(nil), u.words178...),
				rawA6: append([]byte(nil), u.rawA6...), rawBE: append([]byte(nil), u.rawBE...), raw114: append([]byte(nil), u.raw114...), rawD4: append([]byte(nil), u.rawD4...),
				raw154: append([]byte(nil), u.raw154...), raw158: append([]byte(nil), u.raw158...), words158: append([]uint16(nil), u.words158...), scalar1: append([]byte(nil), u.scalar1...),
				reference74: cloneObject(u.reference74), reference78: cloneObject(u.reference78), name: u.name, scalar2: append([]byte(nil), u.scalar2...), reference68: cloneObject(u.reference68),
				containerFlag: u.containerFlag, container: cloneRefs(u.container), containerTails: u.containerTails, spellbookFlag: u.spellbookFlag, spellbookDWord: u.spellbookDWord,
				spellbookCount: u.spellbookCount, spells: cloneRefs(u.spells), scalarTail: append([]byte(nil), u.scalarTail...), xp: append([]byte(nil), u.xp...), equipment: cloneRefs(u.equipment),
			}
		}
		if i := source.item; i != nil {
			out.item = &cityItem{token: append([]byte(nil), i.token...), effects: cloneRefs(i.effects), fields: append([]byte(nil), i.fields...), derived: append([]byte(nil), i.derived...), weaponExtra: cloneObject(i.weaponExtra)}
		}
		if e := source.effect; e != nil {
			out.effect = &cityEffect{token: append([]byte(nil), e.token...), fields: append([]byte(nil), e.fields...)}
		}
		if s := source.spell; s != nil {
			out.spell = &citySpell{fields: append([]byte(nil), s.fields...)}
		}
		if d := source.diary; d != nil {
			cd := cloneDiary(*d)
			out.diary = &cd
		}
		return out
	}
	out := &cityDocument{counter04: source.counter04, counter00: source.counter00, mapName: source.mapName, head: source.head, playerList: source.playerList,
		players: cloneRefs(source.players), deadActors: cloneRefs(source.deadActors), worldHalf: source.worldHalf, marker: source.marker, globalDWord: source.globalDWord,
		trailerState: append([]byte(nil), source.trailerState...), objects: map[uint16]*cityObject{}}
	for index, obj := range source.objects {
		out.objects[index] = cloneObject(obj)
	}
	return out
}

func cityObjectIdentity(obj *cityObject) uint32 {
	if obj == nil {
		return 0
	}
	switch {
	case obj.player != nil && len(obj.player.fixed) == 51:
		return binary.LittleEndian.Uint32(obj.player.fixed[47:51])
	case obj.unit != nil && len(obj.unit.token) == 37:
		return binary.LittleEndian.Uint32(obj.unit.token[29:33])
	case obj.item != nil && len(obj.item.token) == 37:
		return binary.LittleEndian.Uint32(obj.item.token[29:33])
	case obj.effect != nil && len(obj.effect.token) == 37:
		return binary.LittleEndian.Uint32(obj.effect.token[29:33])
	case obj.spell != nil && len(obj.spell.fields) == 9:
		return binary.LittleEndian.Uint32(obj.spell.fields[5:9])
	default:
		return 0
	}
}

// tolerateStaleOwners is true only for a frozen document this package did not
// write itself: parsing a base city.ags at load time. That external document
// may already carry a stale item owner ROM1 (or an earlier session) never
// rewrote, and containerOf recovers it below. It is false for this package's
// own export: a current pack we just merged from live Holdings is state we
// built and validated ourselves, so an owner reference that still fails to
// mint is a real defect to refuse, never a gap to paper over with a guess
// that would also swallow a deliberately corrupted current reference.
func remintCityIdentities(d *cityDocument, tolerateStaleOwners bool) error {
	indices := make([]int, 0, len(d.objects))
	for index := range d.objects {
		indices = append(indices, int(index))
	}
	sort.Ints(indices)
	minted := make(map[uint32]uint32)
	for _, index := range indices {
		obj := d.objects[uint16(index)]
		old := cityObjectIdentity(obj)
		identityBearing := obj.player != nil || obj.unit != nil || obj.item != nil || obj.effect != nil || obj.spell != nil
		if !identityBearing {
			continue
		}
		if old == 0 {
			return fmt.Errorf("sav: city %s object %d has zero identity", obj.class, index)
		}
		if _, duplicate := minted[old]; duplicate {
			return fmt.Errorf("sav: city identity %#08x is duplicated", old)
		}
		minted[old] = 0x01000000 + uint32(len(minted)+1)*0x10
	}
	if len(minted) == 0 {
		return fmt.Errorf("sav: city object graph has no remintable identities")
	}
	// A base document can carry an item whose owner token names a Human who
	// is no longer any object in this same graph — a companion who left the
	// roster before ROM1 or an earlier session wrote this file, with nothing
	// left afterwards to rewrite the item's own frozen owner byte.
	// containerOf names, for an item still reachable from a retained Human's
	// own HeldWeapon/HeldShield/Inventory edge or one of his worn armour
	// slots, that Human as its current owner — the same fact the city
	// format's own references already state, not an invented one. Only
	// tolerateStaleOwners consults it.
	containerOf := make(map[uint32]uint32, len(d.objects))
	if tolerateStaleOwners {
		for _, index := range indices {
			obj := d.objects[uint16(index)]
			if obj.unit == nil {
				continue
			}
			holder := cityObjectIdentity(obj)
			add := func(child *cityObject) {
				if child != nil {
					containerOf[cityObjectIdentity(child)] = holder
				}
			}
			add(obj.unit.reference74)
			add(obj.unit.reference78)
			for _, c := range obj.unit.container {
				add(c)
			}
			for _, c := range obj.unit.equipment {
				add(c)
			}
		}
	}
	translate := func(old uint32, what string) (uint32, error) {
		if old == 0 {
			return 0, nil
		}
		v, ok := minted[old]
		if !ok {
			return 0, fmt.Errorf("sav: city %s references unknown identity %#08x", what, old)
		}
		return v, nil
	}
	for _, index := range indices {
		obj := d.objects[uint16(index)]
		switch {
		case obj.player != nil:
			p := obj.player
			own, err := translate(binary.LittleEndian.Uint32(p.fixed[47:51]), "Player identity")
			if err != nil {
				return err
			}
			hero, err := translate(binary.LittleEndian.Uint32(p.fixed[43:47]), "Player hero")
			if err != nil {
				return err
			}
			binary.LittleEndian.PutUint32(p.fixed[47:51], own)
			binary.LittleEndian.PutUint32(p.fixed[43:47], hero)
			for i := range p.groups {
				v, err := translate(p.groups[i].f44, "group owner")
				if err != nil {
					return err
				}
				p.groups[i].f44 = v
			}
			if p.diary.reference, err = translate(p.diary.reference, "embedded Diary reference"); err != nil {
				return err
			}
		case obj.unit != nil:
			own, err := translate(binary.LittleEndian.Uint32(obj.unit.token[29:33]), obj.class+" identity")
			if err != nil {
				return err
			}
			owner, err := translate(binary.LittleEndian.Uint32(obj.unit.token[33:37]), obj.class+" owner")
			if err != nil {
				return err
			}
			binary.LittleEndian.PutUint32(obj.unit.token[29:33], own)
			binary.LittleEndian.PutUint32(obj.unit.token[33:37], owner)
		case obj.item != nil:
			rawIdentity := binary.LittleEndian.Uint32(obj.item.token[29:33])
			own, err := translate(rawIdentity, obj.class+" identity")
			if err != nil {
				return err
			}
			rawOwner := binary.LittleEndian.Uint32(obj.item.token[33:37])
			if tolerateStaleOwners {
				if _, ok := minted[rawOwner]; rawOwner != 0 && !ok {
					if holder, ok := containerOf[rawIdentity]; ok {
						rawOwner = holder
					}
				}
			}
			owner, err := translate(rawOwner, obj.class+" owner")
			if err != nil {
				return err
			}
			binary.LittleEndian.PutUint32(obj.item.token[29:33], own)
			binary.LittleEndian.PutUint32(obj.item.token[33:37], owner)
		case obj.effect != nil:
			own, err := translate(binary.LittleEndian.Uint32(obj.effect.token[29:33]), "Effect identity")
			if err != nil {
				return err
			}
			owner, err := translate(binary.LittleEndian.Uint32(obj.effect.token[33:37]), "Effect owner")
			if err != nil {
				return err
			}
			binary.LittleEndian.PutUint32(obj.effect.token[29:33], own)
			binary.LittleEndian.PutUint32(obj.effect.token[33:37], owner)
		case obj.spell != nil:
			own, err := translate(binary.LittleEndian.Uint32(obj.spell.fields[5:9]), "Spell identity")
			if err != nil {
				return err
			}
			binary.LittleEndian.PutUint32(obj.spell.fields[5:9], own)
		case obj.diary != nil:
			var err error
			if obj.diary.reference, err = translate(obj.diary.reference, "Diary reference"); err != nil {
				return err
			}
		}
	}
	return nil
}
