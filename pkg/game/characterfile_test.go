package game

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alch"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// fileCarried is the hero's carried stacks in the live world as codes and
// counts.
func fileCarried(t *testing.T, f *FrontEnd) [][2]uint32 {
	t.Helper()
	items, _ := f.live.world.CarriedItems(secondMissionActor(t, f.live.world).ID)
	var out [][2]uint32
	for _, s := range sim.FoldItems(items) {
		out = append(out, [2]uint32{uint32(s.Code), s.Count})
	}
	return out
}

// fileWorn is the hero's worn codes in the live world.
func fileWorn(t *testing.T, f *FrontEnd) [sim.EquipSlots]uint16 {
	t.Helper()
	worn, _ := f.live.world.Equipped(secondMissionActor(t, f.live.world).ID)
	return worn
}

// fileEnter enters c's map with record as the stored file in a new process.
func fileEnter(t *testing.T, c sessionCase, record []byte) *FrontEnd {
	t.Helper()
	c.record = func(*testing.T) []byte { return record }
	f, app, _ := sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	if f.live == nil {
		t.Fatalf("no map entered: %s", app.HeadlessMessage())
	}
	return f
}

// A second-game female fighter with skill slot 3 is written at Accept as
// the original writes a new character: A +0x2c 0x80, +0x2d 1, +0x2e the
// slot, +0x2f 5, E money 1000, E skill experience 5727 at the slot and 1593
// at skill 5, and D the generator's hero's twelve worn records; read
// back and entered, the hero is that fighter with that skill and weapon.
func TestNewSecondCharacterKeepsItsChoicesAtEntry(t *testing.T) {
	c := sessionEndCases()[1]
	f := c.front(t)
	res := ui.ChargenResult{Name: "Aeryn", Choices: []int{1, 0, 2}, Stats: []int{21, 22, 23, 24}}
	store := CharacterStore{Dir: filepath.Join(t.TempDir(), "characters")}
	name, err := f.storeCharacter(store, res)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(store.Dir, "rom2", name))
	if err != nil {
		t.Fatal(err)
	}
	file, err := a2c.Read(b)
	if err != nil {
		t.Fatal(err)
	}
	gen := f.generatorParty(res)
	want := mapload.MemberItemEquipment(gen[0], f.Table)
	d, err := a2c.DecodeItems(file.Worn)
	if err != nil || len(d) != a2c.WornRecords || binary.LittleEndian.Uint16(file.Worn[7:]) != uint16(len(file.Worn)-9) {
		t.Fatalf("D %x: %d records, %v", file.Worn, len(d), err)
	}
	held := 0
	for i, r := range d {
		if r.Word != 0 {
			held++
		}
		if r.Word != want[i].Code {
			t.Fatalf("D record %d word %04x, want the generator's %04x", i, r.Word, want[i].Code)
		}
	}
	if file.A.Unit != 0x80 || file.A.Rest[0] != uint8(gen[0].FigureFace) || file.A.Rest[1] != 3 || file.A.Rest[2] != 5 || file.E.Money != 1000 || file.E.SkillXP != [5]uint32{0, 0, 5727, 0, 1593} || file.Bag != nil || held != len(slices.DeleteFunc(slices.Clone(want[:]), func(i sim.ItemInstance) bool { return i.Code == 0 })) {
		t.Fatalf("A %+v, money %d, skill experience %v, F %v, %d worn records %x", file.A, file.E.Money, file.E.SkillXP, file.Bag != nil, held, file.Worn)
	}
	stored, err := secondStoredCharacter(f, b)
	if err != nil || !slices.Equal(stored.result.Choices, res.Choices) || stored.items != nil {
		t.Fatalf("read back %+v, %v", stored, err)
	}
	c.front = func(*testing.T) *FrontEnd { return f }
	entered := fileEnter(t, c, b)
	p := entered.LiveParty()[0]
	if p.Mage || p.FigureDir != string(data.FigureDirFor(false, true)) || p.Hero.Skill[data.SkillBlade+2] != gen[0].Hero.Skill[data.SkillBlade+2] {
		t.Fatalf("entered mage %v figure %q skills %v, want %v", p.Mage, p.FigureDir, p.Hero.Skill, gen[0].Hero.Skill)
	}
	if got := fileWorn(t, entered); got[0] != want[0].Code {
		t.Fatalf("entered weapon %04x, want %04x", got[0], want[0].Code)
	}
}

// A second-game hero wearing a sword and carrying one leaves a file whose D
// holds the sword's record in slot 1 and whose F holds the carried stacks in
// the count form (R2-SESSION-671); a new process enters with both.
func TestSecondCharacterFileCarriesWornAndCarriedItems(t *testing.T) {
	c := sessionEndCases()[1]
	f, app, stored := sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	sessionGain(t, f)
	hero := secondMissionActor(t, f.live.world)
	if !f.live.world.CheatAddItem(hero.ID, sim.ItemStack{ItemInstance: sim.ItemInstance{Code: eqSwordCode}, Count: 1}) {
		t.Fatal("the carried sword was refused")
	}
	worn, carried := fileWorn(t, f), fileCarried(t, f)
	sessionEnd(t, f, app, "leave")
	b, err := os.ReadFile(filepath.Join(stored, c.file))
	if err != nil {
		t.Fatal(err)
	}
	file, err := a2c.Read(b)
	if err != nil {
		t.Fatal(err)
	}
	sword := uint16(eqSwordCode)
	if want := []byte{byte(sword), byte(sword >> 8), 0x81}; worn[0] != eqSwordCode || !bytes.Equal(file.Worn[9:12], want) {
		t.Fatalf("D %x, want the sword's record %x first", file.Worn, want)
	}
	var bag []byte
	for _, s := range carried {
		bag = append(bag, byte(s[0]), byte(s[0]>>8), 0x80|byte(s[1]))
	}
	if len(carried) == 0 || !bytes.Equal(file.Bag[9:], bag) || file.A.Rest[2] != 4 {
		t.Fatalf("F %x, want %x; A +0x2f %d", file.Bag, bag, file.A.Rest[2])
	}
	again := fileEnter(t, c, b)
	if got := fileWorn(t, again); got != worn {
		t.Fatalf("worn %v, want %v", got, worn)
	}
	if got := fileCarried(t, again); !reflect.DeepEqual(got, carried) {
		t.Fatalf("carried %v, want %v", got, carried)
	}
}

// A first-game hero who left a map is written as the long form: money at
// +0x8c and in the payload, a slot dword and an entry for the sword with tag
// 1 and its price, then the Weapon's own pairs: damage base 13 and spread 14,
// to-hit 12, defence 15 and range 38 (HERO-247, ITEM-281, ITEM-155). A new
// process enters with both, and the pairs add nothing to the hero: he fights
// as he did on the map, and as with a file that has the price alone.
func TestFirstCharacterLongFileKeepsMoneyAndWornItems(t *testing.T) {
	c := sessionEndCases()[0]
	_, _, _, g := sessionFirstMap(t, c, "leave")
	file, err := alch.Read(g.file)
	if err != nil || file.Flags&alch.FlagShort != 0 {
		t.Fatalf("flags %d, %v", file.Flags, err)
	}
	long, err := alch.ReadLong(file.Long)
	if err != nil {
		t.Fatal(err)
	}
	it := long.Items[0]
	price := binary.LittleEndian.AppendUint32([]byte{1}, uint32(g.worn[0].Price))
	pairs := []byte{13, 10, 14, 10, 12, 5, 15, 3, 38, 2}
	if long.Money != g.purse || binary.LittleEndian.Uint32(long.Payload) != g.purse || long.Slots[0] != 1 ||
		it.Word != eqSwordCode || it.Count != 6 || it.Flags != 0 || !bytes.Equal(it.Stream, append(bytes.Clone(price), pairs...)) {
		t.Fatalf("long form %+v, want money %d and the sword %+v", long, g.purse, g.worn[0])
	}
	again := fileEnter(t, c, g.file)
	if got := again.live.world.Purse(sessionSeat); got != g.purse {
		t.Fatalf("purse %d, want %d", got, g.purse)
	}
	if got := fileWorn(t, again); got[0] != eqSwordCode {
		t.Fatalf("worn %v, want the sword first", got)
	}
	played, app, _ := sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	sessionGain(t, played)
	long.Items[0].Count, long.Items[0].Stream = 1, price
	if file.Long, err = alch.WriteLong(long); err != nil {
		t.Fatal(err)
	}
	plain, err := alch.Write(file)
	if err != nil {
		t.Fatal(err)
	}
	fights := func(f *FrontEnd) [4]int32 {
		hero := secondMissionActor(t, f.live.world)
		worn, _ := f.live.world.EquippedItems(hero.ID)
		if it := worn[0]; it.Code != eqSwordCode || it.Price != g.worn[0].Price || len(it.Effects) != 0 {
			t.Fatalf("the sword is %+v, want its price %d and no effect", it, g.worn[0].Price)
		}
		return [4]int32{hero.DamageBase, hero.DamageSpread, hero.ToHit, hero.Defence}
	}
	was, now, bare := fights(played), fights(again), fights(fileEnter(t, c, plain))
	if now != was || now != bare {
		t.Fatalf("damage, spread, to-hit and defence %v, want %v as on the map and %v without the pairs", now, was, bare)
	}
}

// Files the engine wrote before the items were stored read as before: the
// second game's without D and the first game's short form take the
// generator's stock; a second-game file with D and A +0x2f bit 0 joins from
// its choices, and reading changes no byte.
func TestOlderCharacterFilesLoadUnchanged(t *testing.T) {
	cases := sessionCases()
	first, second := cases[0].front(t), cases[1].front(t)
	old := cases[1].record(t)
	s, err := secondStoredCharacter(second, old)
	if err != nil || s.items != nil || !slices.Equal(s.result.Choices, []int{1, 0, 0}) || s.purse != 777 || !s.hasXP {
		t.Fatalf("older second-game file read %+v, %v", s, err)
	}
	file, _ := a2c.Read(old)
	file.Worn, file.A.Rest[2] = make([]byte, 9), 5
	joined, _ := a2c.Write(file)
	if s, err := secondStoredCharacter(second, joined); err != nil || s.items != nil {
		t.Fatalf("a file joining from its choices read %+v, %v", s, err)
	}
	// A map entry takes the engine's own older shape, and refuses a file of the
	// original's shape without D (R2-SESSION-891) and one past the profile's
	// limit (R2-SESSION-775).
	file.Worn = nil
	bare, _ := a2c.Write(file)
	limited := *second
	archives := *second.Archives
	limited.Archives = &archives
	limited.Archives.Base.Profile.CharacterFileLimit = 0xffff
	big := bytes.Repeat([]byte{0}, 0x10000)
	for _, e := range []struct {
		f     *FrontEnd
		doc   []byte
		pad   []byte
		enter bool
	}{{second, old, nil, true}, {second, joined, nil, true}, {second, bare, nil, false}, {second, old, big, true},
		{&limited, old, big[:0xffff], true}, {&limited, old, big, false}} {
		c, err := secondStoredCharacter(e.f, e.doc)
		if err != nil {
			t.Fatal(err)
		}
		if c.doc = e.doc; e.pad != nil {
			c.doc = e.pad
		}
		if err := e.f.refuseCharacter(c); (err == nil) != e.enter {
			t.Fatalf("a file of %d bytes, worn section missing %v: entry %v, want %v", len(c.doc), c.noWorn, err, e.enter)
		}
	}
	short := cases[0].record(t)
	kept := slices.Clone(short)
	s, err = firstStoredCharacter(first, short)
	if err != nil || s.items != nil || !slices.Equal(s.result.Choices, []int{0, 0, 0}) || s.purse != 100 ||
		s.result.Stats[chargenStatBody] != 31 || !bytes.Equal(short, kept) {
		t.Fatalf("older first-game file read %+v, %v", s, err)
	}
}

// installFile is the second game's record with A +0x2f = 4, the shape the
// server writes, holding D with the sword in slot 1, F with two carried
// swords and the skill slot 4 at A +0x2e.
func installFile(t *testing.T, c sessionCase, worn []a2c.Item, bag []a2c.Item) []byte {
	t.Helper()
	file, err := a2c.Read(c.record(t))
	if err != nil {
		t.Fatal(err)
	}
	file.A.Rest[1], file.A.Rest[2] = 4, writtenSecondCharacter
	if file.Worn, err = a2c.EncodeItems(worn); err != nil {
		t.Fatal(err)
	}
	if file.Bag, err = a2c.EncodeItems(bag); err != nil {
		t.Fatal(err)
	}
	b, err := a2c.Write(file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A file with the install's shape (A +0x2f = 4 and D present) enters with
// D's worn items, F's carried items and A +0x2e's skill, as the original
// reads them.
func TestInstalledShapeFileEntersWithItsItemsAndSkill(t *testing.T) {
	c := sessionEndCases()[1]
	worn := make([]a2c.Item, a2c.WornRecords)
	worn[0] = a2c.Item{Word: eqSwordCode, Count: 1}
	b := installFile(t, c, worn, []a2c.Item{{Word: eqSwordCode, Count: 2}})
	s, err := secondStoredCharacter(c.front(t), b)
	if err != nil || s.items == nil || s.result.Choices[chargenChoiceSkill] != skillChoice(4) {
		t.Fatalf("read %+v, %v", s, err)
	}
	f := fileEnter(t, c, b)
	if got := fileWorn(t, f); got[0] != eqSwordCode {
		t.Fatalf("worn %v, want the sword first", got)
	}
	carried := uint32(0)
	for _, s := range fileCarried(t, f) {
		if s[0] == uint32(eqSwordCode) {
			carried += s[1]
		}
	}
	if got := fileCarried(t, f); carried != 2 {
		t.Fatalf("carried %v, want two swords", got)
	}
	// Rename stores a Cyrillic clan in the install's code page (selector 1
	// the original's input shift of it) and keeps every other byte, the
	// item sections among them; the list reads the name back.
	for _, tc := range []struct {
		selector int
		stored   []byte
	}{{0, []byte{0xc8, 0xe2, 0xe0, 0xed}}, {1, []byte{0x88, 0xa2, 0xa0, 0xad}}} {
		front := c.front(t)
		font := *missionFont()
		font.Selector = tc.selector
		front.Font = resolved(&font, nil)
		store := CharacterStore{Dir: filepath.Join(t.TempDir(), "characters")}
		dir := store.path(filesOf(front.Archives.Game()).characters)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, c.file)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		seams := front.characterFiles(store)
		if err := seams.Rename(c.file, "Иван"); err != nil {
			t.Fatalf("selector %d: Rename: %v", tc.selector, err)
		}
		want, err := a2c.Read(b)
		if err != nil {
			t.Fatal(err)
		}
		want.A.Name = append([]byte("Stored|"), tc.stored...)
		wanted, err := a2c.Write(want)
		if err != nil {
			t.Fatal(err)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(after, wanted) {
			t.Fatalf("selector %d: the renamed file differs from the file with the clan %x alone added: %v", tc.selector, tc.stored, err)
		}
		if rows, _ := seams.List(); len(rows) != 1 || rows[0].Label != "Stored|Иван" {
			t.Fatalf("selector %d: rows %+v, want the name read back", tc.selector, rows)
		}
	}
}

func TestNetworkCharacterWithThousandsOfItemsAndFileLimits(t *testing.T) {
	c := sessionEndCases()[1]
	bag := make([]a2c.Item, 3000)
	for i := range bag {
		bag[i] = a2c.Item{Word: eqSwordCode, Count: 1}
	}
	doc := installFile(t, c, make([]a2c.Item, a2c.WornRecords), bag)
	p := TurnPacket{Start: &SessionStart{Character: doc}}
	frame, err := encodeNetFrame(p)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := readNetFrame(bytes.NewReader(frame))
	if err != nil || got.Start == nil || !bytes.Equal(got.Start.Character, doc) {
		t.Fatalf("the character changed in transit: %v", err)
	}
	f := c.front(t)
	hero, err := f.decodeCharacter(f.files().characters, got.Start.Character)
	if err != nil || hero.filed == nil || len(hero.filed.carried) != len(bag) {
		t.Fatalf("the %d-byte file lost items: %v", len(doc), err)
	}
	if err := f.refuseCharacter(hero); err != nil {
		t.Fatal(err)
	}
	// The transport checks the envelope size before decoding its records.
	p.Start.Character = joinCharacter(doc, make([]byte, netExtendedLimit-extendedCharacterHead-len(doc)))
	if _, err := encodeNetFrame(p); err != nil {
		t.Fatal(err)
	}
	for _, over := range []struct {
		file    []byte
		message string
	}{
		{make([]byte, netCharacterLimit+1), "65536 bytes, more than 65535"},
		{append(p.Start.Character, 0), "524289 bytes, more than 524288"},
	} {
		p.Start.Character = over.file
		if _, err := encodeNetFrame(p); err == nil || !strings.Contains(err.Error(), over.message) {
			t.Fatalf("wanted the entry refusal %q, got %v", over.message, err)
		}
	}
}

// A checksum-valid file whose F holds more items than the cap is refused
// with an error before any stack is expanded.
func TestOversizedCarriedItemsAreRefused(t *testing.T) {
	c := sessionEndCases()[1]
	bag := make([]a2c.Item, 3)
	for i := range bag {
		bag[i] = a2c.Item{Word: eqSwordCode, Count: 65535}
	}
	b := installFile(t, c, make([]a2c.Item, a2c.WornRecords), bag)
	if s, err := secondStoredCharacter(c.front(t), b); err == nil || s.items != nil {
		t.Fatalf("read %+v, %v; want a refusal", s, err)
	}
}
