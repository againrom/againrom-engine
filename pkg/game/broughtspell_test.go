package game

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A brought spell has one number, past every number and picture of the game's
// own spells and below the bound of a known-spell mask, whichever mods bring it
// and in whatever order. Without the mod the game's rows are untouched. A mage
// learns it from a book, and the SAV keeps it over a cold LOAD.
func TestABroughtSpellHasANumberOfItsOwnAndTheSaveKeepsIt(t *testing.T) {
	for _, g := range []rules.SpellGame{rules.SpellGameFirst, rules.SpellGameSecond} {
		own, taken := rules.SpellProfile(g), map[int]string{}
		for _, name := range rules.SpellCatalog() {
			n, ok := rules.BroughtSpellNumber(g, name)
			if !ok {
				continue
			}
			if _, held := rules.SpellNumber(g, name); held || n <= len(own) || n >= rules.SpellNumberLimit || taken[n] != "" {
				t.Fatalf("game %d brings %s as %d of %d own spells, over %q", g, name, n, len(own), taken[n])
			}
			taken[n] = name
			if sp, ok := rules.GameSpellOf(g, n); !ok || sp.Name != name {
				t.Fatalf("number %d of game %d is %q, want %s", n, g, sp.Name, name)
			}
		}
		if len(taken) == 0 {
			t.Fatalf("game %d brings no spell", g)
		}
	}

	row := func(target, name string) string {
		return fmt.Sprintf("[[spell]]\ntarget = %q\nname = %q\ntable = [3, 3, 2, 0, 1, 2, 7, 200, 1, 0, 0, 0, 0, 1, 0, 0, 5, 10, -1, 0, 50, 1000]\n", target, name)
	}
	// read is the rows of the mods in this order.
	parent := t.TempDir()
	for id, body := range map[string]string{"one": row("Ice_Missile", "Ice Dart"), "two": row("Ice_Missile", "Ice Bolt") + row("Diamond_Dust", "Dust"),
		"three": strings.Replace(row("Ice_Missile", "Ice Dart"), "5, 10", "5, 11", 1)} {
		p := filepath.Join(writeNamedEditorMod(t, parent, id, "\n"), filepath.FromSlash(mod.SpellsFile))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func(ids ...string) (mod.SpellData, error) {
		var entries []mod.Entry
		for _, id := range ids {
			entries = append(entries, mod.Load(filepath.Join(parent, id)))
		}
		res, err := modrt.Load(entries, "rom1-en", nil, modrt.Options{})
		if err != nil {
			return mod.SpellData{}, err
		}
		return res.Data.Spells, nil
	}
	read := func(ids ...string) mod.SpellData {
		d, err := load(ids...)
		if err != nil {
			t.Fatal(ids, err)
		}
		return d
	}
	if _, err := load("one", "three"); err == nil || !strings.Contains(err.Error(), "already set") {
		t.Fatalf("two mods that bring one spell with other numbers: %v", err)
	}
	table := func() *mapload.Table {
		rows := dbCollection{{}}
		for i := range rules.SpellProfile(rules.SpellGameFirst) {
			p := make([]int32, mod.SpellColumns)
			p[1], p[4], p[6], p[8], p[16], p[17] = 1, 1, int32(i+1), 1, 1, 2
			rows = append(rows, dbEntry{name: "spell", params: p})
		}
		return &mapload.Table{Spells: rows}
	}
	plain := mapload.SpellRules(table())
	var before []sim.SpellRule
	for _, order := range [][]string{{"one", "two"}, {"two", "one"}} {
		f := &FrontEnd{InstallResources: InstallResources{Table: table()}}
		if err := f.SetModSpells(read(order...)); err != nil {
			t.Fatal(order, err)
		}
		got := mapload.SpellRules(f.Table)
		if len(got) != 31 || !reflect.DeepEqual(got[:len(plain)], plain) || got[29].Arm != sim.ArmNone || !got[28].Damaging || got[30].DamageMax != 10 {
			t.Fatalf("%v: %d rules, own rows kept %t, %+v", order, len(got), reflect.DeepEqual(got[:len(plain)], plain), got[28:])
		}
		if before != nil && !reflect.DeepEqual(got, before) {
			t.Fatalf("the order of the mods changes the rules: %+v, %+v", got[28:], before[28:])
		}
		before = got
		if name := mapload.SpellGameProfileOf(f.Table).Spells[28].Name; name != "Ice_Missile" {
			t.Fatalf("the profile has %q at 29", name)
		}
		if name := f.Table.BroughtSpellName(29); name != "Ice Bolt" {
			t.Fatalf("%v: the spell is called %q, want the later mod's", order, name)
		}
		if book := mapload.SpellGameProfileOf(f.Table).BookRows(); !slices.Contains(book, 29) || !slices.Contains(book, 31) || slices.Contains(book, 30) {
			t.Fatalf("%v: the book holds %v", order, book)
		}
	}
	if len(plain) != len(rules.SpellProfile(rules.SpellGameFirst)) {
		t.Fatalf("a table no mod touches has %d rules", len(plain))
	}

	payload, city := spellbookCitySource(t)
	front := func() *FrontEnd {
		f := city()
		f.Table.Spells = table().Spells
		if err := f.SetModSpells(read("one", "two")); err != nil {
			t.Fatal(err)
		}
		return f
	}
	brought := sim.BroughtSpells(rules.SpellGameFirst, before)
	// A mage of other spells, and one who knows nothing else.
	for _, only := range []bool{false, true} {
		f := front()
		if _, town, err := f.RestoreOriginal(payload); err != nil || !town {
			t.Fatal(town, err)
		}
		mage := &f.Carried[0]
		if only {
			mage.Book, mage.KnownSpells = sim.Spellbook{State: sim.BookPresent}, 0
		}
		for _, spell := range []uint16{29, 30, 31} {
			r := sim.BookReader{Alive: true, Mage: true, Book: mage.Book, Known: mage.KnownSpells, Game: rules.SpellGameFirst, Brought: brought}
			sim.ReadBookSpell(&r, spell, before, func(sim.BookReader) bool { return true })
			if learned, want := r.Known&(1<<spell) != 0, spell != 30; learned != want {
				t.Fatalf("a book of %d teaches: %t, want %t", spell, learned, want)
			}
			mage.Book, mage.KnownSpells = r.Book, r.Known
			if only {
				break
			}
		}
		mage.SpellbookRestored, mage.SpellbookPresent = true, true
		known := mage.KnownSpells
		s, label, err := f.Snapshot(false)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		cold := front()
		if _, town, err := cold.RestoreOriginal(raw); err != nil || !town {
			t.Fatalf("LOAD of a mage of %#x: town=%t %v", known, town, err)
		}
		got := cold.Carried[0]
		if got.KnownSpells != known || got.KnownSpells&(1<<29) == 0 {
			t.Fatalf("the cold LOAD knows %#x of %#x", got.KnownSpells, known)
		}
		e := sim.Entity{Book: got.Book, KnownSpells: got.KnownSpells, Mind: 30}
		for _, when := range []string{"loaded", "refreshed"} {
			if r, ok := sim.BookRuleFor(e, before[28]); !ok || r.ManaCost != 3 || r.MaxRange != 7 {
				t.Fatalf("the %s book casts for %d mana to %d cells (%t)", when, r.ManaCost, r.MaxRange, ok)
			}
			sim.RefreshBook(sim.Rules{}, &e, before)
		}
	}

	// A town SAVE loaded after the mods stopped bringing the spells: each
	// leaves the mage with its books and scrolls, and the list names it.
	set := modTestSet(150)
	marked := func(bring bool, set mod.Set) *FrontEnd {
		f := city()
		f.Table.Spells = table().Spells
		if bring {
			if err := f.SetModSpells(read("one", "two")); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.SetMods(rules.Default(), set, true); err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := marked(true, set)
	if _, town, err := f.RestoreOriginal(payload); err != nil || !town {
		t.Fatal(town, err)
	}
	mage := &f.Carried[0]
	own := mage.KnownSpells
	for _, spell := range []uint16{29, 31} {
		r := sim.BookReader{Alive: true, Mage: true, Book: mage.Book, Known: mage.KnownSpells, Game: rules.SpellGameFirst, Brought: brought}
		sim.ReadBookSpell(&r, spell, before, func(sim.BookReader) bool { return true })
		mage.Book, mage.KnownSpells = r.Book, r.Known
	}
	mage.SpellbookRestored, mage.SpellbookPresent = true, true
	mage.AutoSpells, f.quickSpells[0] = sim.AutoSpellsOf(31), ui.Shortcut{Spell: 29}
	// A book of spell 29 and a scroll of spell 31 go into his pack.
	held := []sim.ItemInstance{
		{Code: 0x0e01, Kind: 5, Price: 10, Effects: []sim.ItemEffect{{Kind: 42, Operand: 29}}},
		{Code: 0x0e02, Kind: 4, Price: 10, Effects: []sim.ItemEffect{{Kind: 41, Operand: 31}}},
	}
	items := append(mapload.MemberCarriedItems(*mage, f.Table), held...)
	codes := make([]uint16, len(items))
	for i, in := range items {
		codes[i] = in.Code
	}
	mage.Carried, mage.CarriedItems = codes, items
	if mage.Carry != nil {
		mage.Carry.Items, mage.Carry.ItemInstances, mage.Carry.OrderedStacks = codes, items, nil
		// The fixture's actor record has no capacity, and taking a thing out
		// of a pack refreshes the load over it.
		s := sim.SourceActor{Class: 2, TypeID: 36, EquipmentRuntimePresent: true, Stats: [14]uint16{10, 15, 10, 10, 37, 0, 500, 201, 40, 90, 100, 0, 0, 50}}
		mage.Carry.LiveLoad = &sim.ActorLoadSnapshot{Inventory: sim.ActorLoad{Present: true, ContainerPresent: true, Source: s},
			Load: 500, Capacity: 201, Speed: 37, Movement: sim.HumanMovement{Present: true, RawSpeed: 37, NativeSpeed: 37, Load: 500, Capacity: 201}}
	}
	teaching := func(f *FrontEnd) (n int) {
		for _, in := range mapload.MemberCarriedItems(f.Carried[0], f.Table) {
			if book, ok := in.BookSpell(rules.SpellGameFirst); ok && book > 28 {
				n++
			} else if scroll, _, ok := sim.ScrollSpell(in); ok && scroll > 28 {
				n++
			}
		}
		return n
	}
	if teaching(f) != 2 {
		t.Fatalf("the mage's pack holds %d things of brought spells", teaching(f))
	}
	raw := modTownSave(t, f)
	same := marked(true, set)
	if _, town, err := same.RestoreOriginal(raw); err != nil || !town {
		t.Fatal("the unchanged mods' LOAD", town, err)
	}
	if got := same.Carried[0]; got.KnownSpells != own|1<<29|1<<31 || got.AutoSpells.Only() != 31 || teaching(same) != 2 {
		t.Fatalf("the unchanged mods' LOAD: %#x auto %d, %d things", got.KnownSpells, got.AutoSpells.Only(), teaching(same))
	}
	next := marked(false, modFilesEdited(set))
	_, town, err := next.RestoreOriginal(raw)
	rows := modLoadRows(t, err)
	got := next.Carried[0]
	want := []ui.ModMismatchRow{{Kind: ui.ModMismatchSpell, Who: got.Name, What: "Ice_Missile"}, {Kind: ui.ModMismatchSpell, Who: got.Name, What: "Diamond_Dust"}}
	if !town || !reflect.DeepEqual(rows, want) {
		t.Fatalf("town %t rows %+v, want %+v", town, rows, want)
	}
	if got.KnownSpells != own || !got.AutoSpells.Empty() || next.quickSpells[0] != (ui.Shortcut{}) || teaching(next) != 0 || got.Book.Validate(own) != nil {
		t.Fatalf("after the drop the mage knows %#x of %#x, auto %d, quick %+v, %d things", got.KnownSpells, own, got.AutoSpells.Only(), next.quickSpells[0], teaching(next))
	}
	again := modTownSave(t, next)
	if _, town, err := marked(false, modFilesEdited(set)).RestoreOriginal(again); err != nil || !town {
		t.Fatal("the next SAVE's LOAD", town, err)
	}

	// With the mod off the save keeps them, and they come back with it.
	for i := range want {
		want[i].Fate = ui.ModFateKept
	}
	without := marked(false, mod.Set{})
	_, town, err = without.RestoreOriginal(raw)
	if rows := modLoadRows(t, err); !town || !slices.Equal(rows, want) || without.Carried[0].KnownSpells != own || teaching(without) != 0 {
		t.Fatalf("without the mod: town %t rows %+v, want %+v", town, rows, want)
	}
	for i := range want {
		want[i].Fate = ui.ModFateReturned
	}
	with := marked(true, set)
	_, town, err = with.RestoreOriginal(modTownSave(t, without))
	if rows := modLoadRows(t, err); !town || !slices.Equal(rows, want) || with.Carried[0].KnownSpells != own|1<<29|1<<31 ||
		with.Carried[0].AutoSpells.Only() != 31 || teaching(with) != 2 {
		t.Fatalf("with the mod again: town %t rows %+v, want %+v, spells %#x, %d things", town, rows, want, with.Carried[0].KnownSpells, teaching(with))
	}
	for i := range want {
		want[i].Fate = ui.ModFateLost
	}
	keep := sim.PlainItem(uint16(data.QuestDocumentCode))
	older := mapload.PartyMember{Name: "Earlier", Mage: true, Book: mage.Book, KnownSpells: mage.KnownSpells, AutoSpells: sim.AutoSpellsOf(31), Carry: &mapload.Carry{}}
	stacks := []sim.ItemStack{sim.StackItem(held[0], 1), sim.StackItem(keep, 2), sim.StackItem(held[1], 1)}
	if err := mapload.UpdatePartyLoadOrdered(older, &older, next.Table, false, false, stacks); err != nil {
		t.Fatal(err)
	}
	mapload.SetCarriedFromCarry(&older)
	flat := mapload.PartyMember{Name: "Later", Carried: []uint16{held[0].Code, keep.Code, held[1].Code},
		CarriedItems: []sim.ItemInstance{held[0], keep, held[1]}}
	src := &originalSource{guest: &guestMission{member: &flat, previous: &guestMission{member: &older}}}
	src.guest.start = mapload.PartyMember{Name: "At entry", Mage: true, Book: mage.Book, KnownSpells: mage.KnownSpells,
		AutoSpells: sim.AutoSpellsOf(31), Carried: []uint16{held[0].Code}, CarriedItems: held[:1]}
	src.quickSpells[0] = ui.Shortcut{Spell: 29}
	draft := CampaignSession{quickSpells: src.quickSpells}
	loss := modTownLoss{mods: presenceOf(set.Record().Mods, mod.Set{}, nil)}
	loadWaiting := func() {
		t.Helper()
		if err := draft.forgetGoneSpells(src, next.Table, nil, &loss, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	loadWaiting()
	if older.AutoSpells.Only() != 31 || draft.quickSpells[0].Spell != 29 || len(flat.Carried) != 3 || len(older.Carry.OrderedStacks) != 3 || len(loss.rows) != 0 {
		t.Fatal("unchanged mods altered a waiting record")
	}
	src.mods.changed = true
	loadWaiting()
	if start := src.guest.start; start.KnownSpells != own || !start.AutoSpells.Empty() || start.Book.Validate(own) != nil || len(start.Carried) != 0 || len(start.CarriedItems) != 0 {
		t.Fatalf("obsolete start still holds a lost spell: %+v", start)
	}
	if older.KnownSpells != own || !older.AutoSpells.Empty() || older.Book.Validate(own) != nil || draft.quickSpells[0] != (ui.Shortcut{}) || src.quickSpells[0] != (ui.Shortcut{}) {
		t.Fatalf("earlier link knows %#x, auto %d, quick %+v", older.KnownSpells, older.AutoSpells.Only(), draft.quickSpells[0])
	}
	if !slices.Equal(flat.Carried, []uint16{keep.Code}) || !reflect.DeepEqual(flat.CarriedItems, []sim.ItemInstance{keep}) {
		t.Fatalf("flat pack after the drop: %+v", flat)
	}
	if err := mapload.ValidatePartyLoad(older); err != nil || !reflect.DeepEqual(older.Carry.OrderedStacks, stacks[1:2]) ||
		!slices.Equal(older.Carried, []uint16{keep.Code, keep.Code}) || !slices.Equal(older.Carried, older.Carry.Items) ||
		len(older.CarriedItems) != 2 || !reflect.DeepEqual(older.CarriedItems, older.Carry.ItemInstances) {
		t.Fatalf("ordered pack after the drop: %+v, %v", older.Carry, err)
	}
	var listed []ui.ModMismatchRow
	for _, who := range []string{flat.Name, older.Name} {
		for _, row := range want {
			row.Who = who
			listed = append(listed, row)
		}
	}
	if !slices.Equal(loss.rows, listed) {
		t.Fatalf("waiting losses %+v, want %+v", loss.rows, listed)
	}
	// A mark that does not read cannot tell of the mods, so the list does. A
	// save that states it had none is silent.
	for _, unread := range []bool{true, false} {
		late := mapload.PartyMember{Name: "Late", Mage: true, Book: mage.Book, KnownSpells: mage.KnownSpells}
		src.guest, loss = &guestMission{member: &late}, modTownLoss{mods: modPresence{unread: unread}}
		loadWaiting()
		listed = nil
		for _, row := range want {
			if row.Who = late.Name; unread {
				listed = append(listed, row)
			}
		}
		if late.KnownSpells != own || !slices.Equal(loss.rows, listed) {
			t.Fatalf("a mark unread %v: knows %#x, lists %+v, want %+v", unread, late.KnownSpells, loss.rows, listed)
		}
	}

	// A set voices a brought spell only for a table that brings it.
	if s := data.FirstSpellPresentation(); s.CastSound(29) != 0 || s.Bringing(brought).CastSound(29) == 0 {
		t.Fatal("the sound of a spell no mod brings")
	}
}
