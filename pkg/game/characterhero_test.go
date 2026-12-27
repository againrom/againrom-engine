package game

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/formats/alch"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// recorded are items as an item record states them, each with its weight.
func recorded(items []sim.ItemInstance) []sim.ItemInstance {
	out := make([]sim.ItemInstance, len(items))
	for i, item := range items {
		out[i] = cityItemWeight(item)
	}
	return out
}

// repeatRef fills r's list named to with n references to the first object of
// its field from, and answers that object.
func repeatRef(r *sav.DocumentRecordData, from, to string, n int) archiveIndex {
	at := func(name string) *sav.DocumentRefsData {
		return &r.RefSlots[slices.IndexFunc(r.RefSlots, func(s sav.DocumentRefsData) bool { return s.Name == name })]
	}
	object := at(from).Objects[0]
	at(to).Objects = slices.Repeat([]archiveIndex{object}, n)
	r.Counts[slices.IndexFunc(r.Counts, func(c sav.DocumentCountData) bool { return c.Name == to })].Count = uint32(n)
	return object
}

// A first-game hero who trained, wears a magic sword and carries a stack
// and another magic sword leaves his map; the file alone brings him back in a
// new process with the same experience, levels, statistics, worn and carried
// things, and an unchanged hero writes the bytes he was read from. Without the
// archive the file enters with the worn sword and the money; with a broken
// archive, or one that repeats a thing past the bounds, it is refused. A hero
// the archive no longer holds is stored without it, and the player is told.
func TestFirstCharacterFileKeepsTheHeroAfterARestart(t *testing.T) {
	c := sessionEndCases()[0]
	f, app, stored := sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	w, hero := f.live.world, secondMissionActor(t, f.live.world).ID
	magic := mapload.ItemInstanceFromCode(eqSwordCode, f.Table)
	magic.Effects = []sim.ItemEffect{{Kind: 2, Operand: 7}}
	for _, s := range []sim.ItemStack{sim.StackItem(magic, 2), sim.StackItem(sim.PlainItem(0xe01), 5)} {
		if !w.CheatAddItem(hero, s) {
			t.Fatal("an item was refused")
		}
	}
	equipmentReturnEquip(t, f, hero, eqSwordCode, 1)
	g := sessionGains{xp: sessionGain(t, f)}
	g.purse = w.Purse(sessionSeat)
	g.items, g.worn = sessionHolding(t, f)
	before := secondMissionActor(t, w)
	if len(g.items) < 6 {
		t.Fatalf("the hero carries %+v", g.items)
	}
	sessionEnd(t, f, app, "leave")
	b, err := os.ReadFile(filepath.Join(stored, c.file))
	if err != nil {
		t.Fatal(err)
	}

	c.record = func(*testing.T) []byte { return b }
	f, app, stored = sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	if f.live == nil {
		t.Fatalf("no map entered: %s", app.HeadlessMessage())
	}
	sessionWantParty(t, f, g, false)
	items, worn := sessionHolding(t, f)
	if !reflect.DeepEqual(recorded(items), recorded(g.items)) || !reflect.DeepEqual(recorded(worn[:]), recorded(g.worn[:])) {
		t.Fatalf("the hero came back carrying %+v and wearing %+v, want %+v and %+v", items, worn, g.items, g.worn)
	}
	after := secondMissionActor(t, f.live.world)
	if after.Skill != before.Skill || after.MaxHP != before.MaxHP || after.ToHit != before.ToHit || after.Defence != before.Defence {
		t.Fatalf("the hero came back as %+v, want %+v", after, before)
	}
	// The first restart states the weights the fixture's tables leave out;
	// from then on an unchanged hero writes the bytes he was read from.
	sessionEnd(t, f, app, "leave")
	first, err := os.ReadFile(filepath.Join(stored, c.file))
	if err != nil {
		t.Fatal(err)
	}
	c.record = func(*testing.T) []byte { return first }
	f, app, stored = sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	sessionEnd(t, f, app, "leave")
	if again, err := os.ReadFile(filepath.Join(stored, c.file)); err != nil || !bytes.Equal(again, first) {
		t.Fatalf("an unchanged hero wrote other bytes: %v", err)
	}

	f, app, stored = sessionApp(t, c)
	sessionKey(t, app, "enter", "enter", "enter", "enter", "enter")
	for range 2 {
		if !f.live.world.CheatAddItem(secondMissionActor(t, f.live.world).ID, sim.StackItem(sim.PlainItem(0xe01), 40000)) {
			t.Fatal("a stack was refused")
		}
	}
	sessionExit(t, f, app)
	told, _ := app.HeadlessModMismatch()
	if full, err := os.ReadFile(filepath.Join(stored, c.file)); err != nil || holdsGraph(full) || !holdsGraph(first) ||
		!slices.Equal(told.Rows, []string{f.Words.Engine.Text("characters.unheld")}) {
		t.Fatalf("a hero past the archive left with %q, %v", told.Rows, err)
	}
	if sessionKey(t, app, "enter"); app.Screen() != ui.ScreenMenu {
		t.Fatalf("the notice of the unheld hero closed on %v", app.Screen())
	}

	file, _ := alch.Read(b)
	long, err := alch.ReadLong(file.Long)
	if err != nil || len(long.Archive()) == 0 {
		t.Fatalf("the file holds no archive: %v", err)
	}
	with := func(archive []byte) []byte {
		l := long
		l.SetPayload(l.Money, archive)
		out := file
		out.Long, _ = alch.WriteLong(l)
		doc, err := alch.Write(out)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	bare := fileEnter(t, c, with(nil))
	if got := fileWorn(t, bare); got[0] != eqSwordCode || bare.live.world.Purse(sessionSeat) != g.purse || len(fileCarried(t, bare)) != 0 {
		t.Fatalf("a file without the archive entered with %v, %v", got, fileCarried(t, bare))
	}
	if _, err := firstStoredCharacter(f, with(long.Archive()[:len(long.Archive())/2])); err == nil {
		t.Fatal("a cut archive was read")
	}
	// A small archive may name one sword, and one effect of it, many times.
	whole, err := firstStoredCharacter(f, b)
	if err != nil {
		t.Fatal(err)
	}
	member := f.storedParty(whole)[0]
	for _, n := range []struct {
		things, effects int
		read            bool
	}{{100, 100, true}, {400, 200, false}, {2, 300, false}} {
		p, err := captureCurrentPartyTemplate(1, member, member, f.Table)
		if err != nil {
			t.Fatal(err)
		}
		records := p.Template.Records
		sword := repeatRef(&records.Objects[records.Actor-1], sav.HeldWeaponField, "Inventory", n.things)
		repeatRef(&records.Objects[sword-1], "Effects", "Effects", n.effects)
		archive, err := sav.EncodeActorArchive(records)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := firstStoredCharacter(f, with(archive)); (err == nil) != n.read {
			t.Fatalf("%d swords of %d effects in %d bytes: %v", n.things, n.effects, len(archive), err)
		}
	}
}

// The archive brings back a hero's spells, his face and his own statistics
// under a worn thing's bonus; the word padding of an odd archive may hold any
// byte. A hero the archive does not
// hold is written all the same, and a rename moves the name alone.
func TestArchivedHeroReadsBackWhole(t *testing.T) {
	f := sessionEndCases()[0].front(t)
	c, err := storedFrom("Stored", make([]int, chargenChoiceCount), [4]uint32{31, 27, 22, 26})
	if err != nil {
		t.Fatal(err)
	}
	ring := mapload.ItemInstanceFromCode(eqSwordCode, f.Table)
	ring.Effects = []sim.ItemEffect{{Kind: 2, Operand: 7}}
	c.items = &storedItems{carried: []sim.ItemStack{sim.StackItem(sim.PlainItem(0xe01), 300)}}
	c.items.worn[0] = ring
	c.hasXP = true
	for s := range c.skillXP {
		c.skillXP[s] = int32(100 + 1000*s)
	}
	c.archived = &f.storedParty(c)[0]
	c.archived.FigureFace, c.archived.KnownSpells = 3, 2|8
	c.archived.Book, c.archived.SpellbookPresent, c.archived.SpellbookRestored = sim.Spellbook{State: sim.BookPresent}, true, true
	c.archived.Book.Slots[0] = sim.BookSpell{Range: 71, Defensive: 1, ManaCost: 531}
	c.archived.Book.Slots[2] = sim.BookSpell{Range: 9, ManaCost: 217}
	hero := f.storedParty(c)[0]
	if c.doc, err = firstCharacterRecord(f, storedCharacter{result: c.result}, 0); err != nil {
		t.Fatal(err)
	}
	raised := c
	raised.hero, raised.purse = &hero, 77
	hero.Hero.Body = 40
	doc, err := firstCharacterRecord(f, raised, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := firstStoredCharacter(f, doc)
	if err != nil {
		t.Fatal(err)
	}
	back := f.storedParty(got)[0]
	stacks := []sim.ItemStack{sim.StackItem(cityItemWeight(sim.PlainItem(0xe01)), 300)}
	if got.purse != 77 || back.Hero != hero.Hero || back.Carry.SkillXP != hero.Carry.SkillXP || back.FigureFace != 3 ||
		back.KnownSpells != hero.KnownSpells || back.Book != hero.Book || !back.SpellbookPresent ||
		!reflect.DeepEqual(recorded(back.Carry.EquippedItems[:]), recorded(hero.Carry.EquippedItems[:])) || !reflect.DeepEqual(back.Carry.OrderedStacks, stacks) {
		t.Fatalf("read back %+v, spells %x, stacks %+v; want %+v, spells %x", back.Hero, back.KnownSpells, back.Carry.OrderedStacks, hero.Hero, hero.KnownSpells)
	}

	if err := new(storedCharacter).readArchive(append(firstArchive(hero, f.Table), 0xff), f.Table); err != nil {
		t.Fatalf("a padded archive was refused: %v", err)
	}
	// A header of another class, sex and money leaves the body's (HERO-246).
	other, err := alch.Read(slices.Clone(doc))
	if err != nil {
		t.Fatal(err)
	}
	other.Store74 ^= 0xc0
	copy(other.Long, []byte{5, 0, 0, 0})
	mixed, err := alch.Write(other)
	if err != nil {
		t.Fatal(err)
	}
	body, err := firstStoredCharacter(f, mixed)
	if err != nil {
		t.Fatal(err)
	}
	if p := f.storedParty(body)[0]; body.purse != 77 || p.Mage != hero.Mage || p.FigureDir != hero.FigureDir || p.Class != back.Class {
		t.Fatalf("a header of another hero entered with %d gold, mage %v, figure %q, class %d", body.purse, p.Mage, p.FigureDir, p.Class)
	}

	got.doc = doc
	got.items, got.hero, got.result.Name = nil, nil, "Other"
	renamed, err := firstCharacterRecord(f, got, 0)
	if err != nil {
		t.Fatal(err)
	}
	copy(renamed[alch.NameStart:alch.NameStart+alch.NameSize], doc[alch.NameStart:])
	if !bytes.Equal(renamed, doc) {
		t.Fatal("a rename moved more than the name")
	}

	hero.Carry.OrderedStacks[0].Count = 70000
	hero.Carry.ItemInstances = make([]sim.ItemInstance, 70000)
	hero.Carry.Items = make([]uint16, 70000)
	for i := range hero.Carry.Items {
		hero.Carry.ItemInstances[i], hero.Carry.Items[i] = sim.PlainItem(0xe01), 0xe01
	}
	if firstArchive(hero, f.Table) != nil {
		t.Fatal("a stack past the record's count was archived")
	}
	if doc, err = firstCharacterRecord(f, raised, 0); err != nil {
		t.Fatalf("a hero past the archive was not written: %v", err)
	}
	if got, err = firstStoredCharacter(f, doc); err != nil || got.items.worn[0].Code != eqSwordCode || got.purse != 77 {
		t.Fatalf("his file read %+v, %v", got, err)
	}
}
