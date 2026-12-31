package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/random"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// townLeafMods writes the mod of the filled town: a weapon and a mission of
// its own.
func townLeafMods(t *testing.T) string {
	t.Helper()
	address, _ := MissionMap(10)
	own, err := secondGameRoot(t).Containers.ReadFile(address)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for name, body := range map[string]string{
		"mod.toml":             "id = \"leaf\"\ntitle = \"T\"\nversion = \"1.0\"\nauthor = \"a\"\ndescription = \"d\"\napplies-to = [\"rom2\"]\n",
		"data/items.toml":      "[[weapon]]\nkey = \"glaive\"\nname = \"n\"\nbase = \"Long Sword\"\nprice = 5\n",
		"data/missions.toml":   "[[mission]]\nkey = \"detour\"\nnumber = 15\nmap = \"maps/own.alm\"\ntitle = \"n\"\nafter = 10\n",
		"maps/own.alm":         string(own),
		"text/en/strings.toml": "n = \"Glaive\"\n",
		"text/ru/strings.toml": "n = \"Glaive\"\n",
	} {
		file := filepath.Join(root, "leaf", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func townLeafFront(t *testing.T, mods string) *FrontEnd {
	t.Helper()
	entries, err := mod.Resolve(mods, []string{"leaf"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(entries, BaseID(InspectInstall(os.Getenv("AGAINROM_ASSETS"))), nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewModFrontEnd(os.Getenv("AGAINROM_ASSETS"), res.Files)
	if err != nil {
		t.Fatal(err)
	}
	cleanupFrontAudio(t, f)
	f.MusicPlayer = &secondTestMusic{}
	f.SetDeterministicFrames(true)
	if err := f.SetMods(res.Rules, res.Set, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SetModData(res.Data); err != nil {
		t.Fatal(err)
	}
	return f
}

// townLeafFill gives a new game's town a value of every state a town can hold
// beyond the original's records, and of the records' own.
func townLeafFill(t *testing.T, f *FrontEnd, app *ui.App) {
	t.Helper()
	secondShopActivate(t, f, app, "SHOP", "EXIT")
	if !f.CampaignSession.addPartyIdentity(f.townInstall(), 22) {
		t.Fatal("a new game's party takes no companion")
	}
	townLeafPacks(t, f)
	hero, second := &f.Carried[0], f.Town.second
	hero.Hero.Body += 3
	hero.Hero.Mind += 2
	hero.Kept = &mapload.KeptActor{HealthMax: 91, ManaMax: 23, KillValue: 1234, KillValueHeld: true, VictimKinds: []sim.VictimKindCount{{Kind: 5, Count: 2}}}
	glaive := weaponRowNamed(t, f.Table, "glaive")
	rng := &random.MSVC{State: 1}
	for n := 0; len(second.heroItems()) == 0; n++ {
		if n == 400 {
			t.Fatal("no fill offers the mod's weapon")
		}
		second.shop.generate(f.Table, secondshop.Rand(func() int { return int(rng.Rand()) }))
		for shelf, list := range second.shop.stock() {
			if at := slices.IndexFunc(list, func(it secondshop.Item) bool { return it.Table == secondshop.Weapon && it.Row == glaive }); at >= 0 {
				*second.heroBag() = append(*second.heroBag(), second.shop.shelves[shelf][at].Instance())
				break
			}
		}
	}
	f.Town.gold, f.Difficulty = 1<<32+77, mapload.DifficultyHard
	f.quickSpells = spellSlots(2, 0, 4, 0)
	f.quickSpells[7] = ui.Shortcut{Item: "potion"}
	f.Town.docMission, f.Offered = 10, 20
	f.fame = SnapshotFame{Known: true, Time: 640, Events: 3, Result: &FameResult{Name: "A", Score: 9, Recorded: true}}
	second.bank[0], second.bank[754], second.bank[997] = -27, 91, 34567
	second.available = append(second.available, partyPlace{kind: placeMission, id: 15})
	second.kept = &secondTailKept{Pairs: [][2]uint32{{1, 1}, {2, 1}}, Records: &secondKeptRecords{Selected: &secondKeptSelection{Members: []uint16{0}}}}
	f.Town.knowledge = []sim.SavedDiary{{Owner: sim.SavedDiaryOwner{Player: true}, Length: f.Table.Units.Len(), Entries: []sim.SavedDiaryEntry{{Index: 3, Count: 4, Remaining: 1000}}}}
	f.Town.tally = sim.PlayerTally{Monsters: 30, Players: 1, Deaths: 2}
	f.Town.globals = modGlobalStore{"gone": {{ID: 7, Value: 5}}}
	f.Town.registers = modRegisterStore{"gone": {{ID: 2, Held: []int32{1}, Read: []int32{1}, Opened: 1}}}
	f.Town.reports = modReportStore{"gone": {{Mission: 15, Played: true}}}
	f.Town.dead = []string{"npc9"}
	f.Town.locations = characterLocations{{key: "npc22", at: partyPlace{kind: placeTown, id: 2}}}
	f.Town.trace, f.Town.lastMap = traceFlags{true, true}, "Mission7"
	f.beginRandomSession(random.Session{Seed: 77, Shared: 3, Reseeds: 2})
}

// townLeafPacks gives the hero and his companion packs with empty places, and
// among them an item at price -1, which a SAVE moves behind the hero's bag.
func townLeafPacks(t *testing.T, f *FrontEnd) {
	t.Helper()
	unsaleable := sim.StackItem(sim.ItemInstance{Code: 0x0e4d, Price: -1}, 1)
	potions := sim.StackItem(mapload.ItemInstanceFromCode(secondBagPotion.Code, f.Table), 2)
	for member, stacks := range [][]sim.ItemStack{
		{{}, unsaleable, {}, sim.StackItem(secondBagWeapon, 1), {}},
		{unsaleable, {}, potions, sim.StackItem(secondBagArmour, 1), {}},
	} {
		if err := f.partyItems(f.Table).writeShopStacks(member, stacks, true); err != nil {
			t.Fatalf("the pack of member %d: %v", member, err)
		}
	}
}

// townLeafPlaces is a member's pack by place, "-" for an empty one.
func townLeafPlaces(p mapload.PartyMember, table *mapload.Table) []string {
	out := []string{}
	for _, s := range cityMemberStacks(p, table) {
		if s.Code == 0 {
			out = append(out, "-")
			continue
		}
		out = append(out, fmt.Sprintf("%04x*%d", s.Code, s.Count))
	}
	return out
}

// townLeafState is the town's state by the names of its fields.
func townLeafState(t *testing.T, f *FrontEnd) map[string]string {
	t.Helper()
	s, _, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	c := s.second
	fields := map[string]any{
		"gold": s.Gold, "difficulty": s.Difficulty, "won": s.Won, "quick slots": s.QuickSpells, "documents": s.DocumentMission,
		"offered": s.Offered, "taken": s.Taken, "offer labels": s.OfferLabels, "towns": s.towns, "fame": s.Fame,
		"guest": s.guest.record(), "guest waits": s.guestWaiting, "random session": s.randomSession,
		"bank": c.Bank, "current": c.Current, "available": c.Available, "room": c.Room, "shop": c.Shop, "bag": c.Party, "tail": c.Kept.held(),
		"diary": s.knowledge, "tally": s.tally, "globals": s.globals, "registers": s.registers, "reports": s.reports,
		"live settings": s.liveEntry, "dead": s.dead, "locations": markLocations(s.locations), "color": s.playerColor, "trace": s.trace, "map": s.LastMap,
	}
	for _, p := range s.Party {
		kept := p.Kept
		p.Kept = nil
		if p.Carry != nil {
			// The flat fields are copies of Carry that the game does not read beside it.
			p.CarriedItems, p.WornItems = mapload.MemberCarriedItems(p, f.Table), mapload.MemberItemEquipment(p, f.Table)
			p.Carried = make([]uint16, len(p.CarriedItems))
			for i, item := range p.CarriedItems {
				p.Carried[i] = item.Code
			}
			for slot, item := range sim.Worn(&p.WornItems) {
				p.Worn[slot] = item.Code
			}
		}
		fields["member "+p.ID] = captureCurrentParty(0, p)
		fields["kept "+p.ID] = kept
		fields["pack "+p.ID] = townLeafPlaces(p, f.Table)
	}
	out := make(map[string]string, len(fields))
	for name, v := range fields {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(name, err)
		}
		out[name] = string(b)
	}
	return out
}

func townLeafLoad(t *testing.T, f *FrontEnd, raw []byte) *FrontEnd {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "town.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, load := f.SaveSeams(SaveStore{Dir: t.TempDir()}, OriginalStore{Dir: dir}, nil)
	if _, town, err := load("town.sav"); err != nil || !town {
		t.Fatalf("LOAD: town %v, %v", town, err)
	}
	return f
}

func townLeaf(t *testing.T, raw []byte, path string) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := doc.State.ReadLeaf(path)
	if err != nil {
		t.Fatal(err)
	}
	return v.Bytes
}

// withoutTownLeaf is raw without the leaf at path.
func withoutTownLeaf(t *testing.T, raw []byte, path string) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	n := len(doc.State.ValueRecords)
	doc.State.ValueRecords = slices.DeleteFunc(doc.State.ValueRecords, func(r sav.CityStateRecordData) bool {
		return sav.StateRecordIs(doc.State.RootKind, doc.State.DirectoryRecords, r.Path, path)
	})
	if len(doc.State.ValueRecords) == n {
		t.Fatalf("the file holds no leaf %s", path)
	}
	if raw, err = sav.EncodeDocumentData(doc); err != nil {
		t.Fatal(err)
	}
	return raw
}

func sameTownLeafState(t *testing.T, way string, want, got map[string]string) {
	t.Helper()
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s: %s is %.300s, want %.300s", way, name, got[name], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s: %d fields, want %d", way, len(got), len(want))
	}
}

// TestReleaseSecondTownSaveIsWholeWithoutItsCopy: a second-game town that holds a
// value of every field a town can hold comes back equal from a SAVE without
// the engine's own document, and from one whose copy of it is damaged. One
// more SAVE of either gives the same leaves.
func TestReleaseSecondTownSaveIsWholeWithoutItsCopy(t *testing.T) {
	mods := townLeafMods(t)
	f := townLeafFront(t, mods)
	app := f.App("town leaves")
	app.Layout(1024, 768)
	if err := app.HeadlessActivate("new game"); err != nil || app.Screen() != ui.ScreenTown {
		t.Fatal("new game", err, app.Screen())
	}
	townLeafFill(t, f, app)
	want := townLeafState(t, f)
	raw := exportTown(t, f)
	copied := bytes.LastIndex(raw, []byte(sav.FirstGame.Magic))
	if copied <= 0 {
		t.Fatal("the SAVE holds no copy of the engine's own document")
	}
	damaged := bytes.Clone(raw)
	damaged[copied] ^= 0xff
	for way, file := range map[string][]byte{
		"without the copy": withoutTownLeaf(t, raw, sav.NativeFormPath),
		"damaged copy":     damaged,
	} {
		g := townLeafLoad(t, townLeafFront(t, mods), file)
		sameTownLeafState(t, way, want, townLeafState(t, g))
		again := exportTown(t, g)
		for _, leaf := range []string{sav.NativeSessionPath, sav.NativeModsPath, sav.NativeActionsPath} {
			if a, b := townLeaf(t, raw, leaf), townLeaf(t, again, leaf); !bytes.Equal(a, b) {
				t.Errorf("%s: one more SAVE writes the leaf %s as %.300q, want %.300q", way, leaf, b, a)
			}
		}
	}
}

// townLeafSource is what a LOAD took a town from: the purse the records and
// the copy state, the document mission of the actions leaf and the seed of the
// session leaf, 0 for a session the LOAD began itself. lost is what the LOAD
// tells the player it could not read.
type townLeafSource struct {
	gold, documents int
	seed            uint64
	lost            string
}

// lostPart is what the notice of a completed LOAD says is lost; other answers
// of the LOAD stay an error.
func lostPart(err error) (string, error) {
	var notice *ui.ModLoadNotice
	if !errors.As(err, &notice) || notice.Changes.Reason != ui.ModMismatchLostPart || len(notice.Changes.Rows) != 1 {
		return "", err
	}
	return notice.Changes.Rows[0].What, nil
}

func (at townLeafSource) save(t *testing.T) []byte {
	t.Helper()
	f, _, _ := secondCampaignFixtureFiles(t, false)
	f.Table = secondDollTable()
	f.Carried = []mapload.PartyMember{{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}}
	c := newSecondCampaign()
	c.current, c.available = partyPlace{2, 1}, []partyPlace{{2, 1}, {1, 10}}
	c.bank[768] = 10
	f.Town.second, f.Town.gold, f.Town.docMission = c, at.gold, at.documents
	f.Town.settleCityGroups(f.Carried)
	f.beginRandomSession(random.Session{Seed: at.seed})
	return exportTown(t, f)
}

func townLeafSourceOf(t *testing.T, raw []byte) (townLeafSource, error) {
	t.Helper()
	cold, _, _ := secondCampaignFixtureFiles(t, false)
	cold.Table = secondDollTable()
	_, town, err := cold.RestoreOriginal(raw)
	lost, err := lostPart(err)
	if err != nil || !town {
		return townLeafSource{}, fmt.Errorf("town %v: %w", town, err)
	}
	got := townLeafSource{gold: cold.Town.gold, documents: cold.Town.docMission, seed: cold.randomSessionNow().Seed, lost: lost}
	if got.seed != townLeafFile.seed && got.seed != townLeafCopy.seed {
		got.seed = 0
	}
	return got, nil
}

var (
	townLeafFile = townLeafSource{gold: 500, documents: 10, seed: 77}
	townLeafCopy = townLeafSource{gold: 900, documents: 20, seed: 99}
)

// townLeafForms are forms of one town file, by name with what a LOAD takes
// them from; one with no such entry is refused by its mod mark. The file and
// the copy it carries state two different towns.
func townLeafForms(t *testing.T) (files map[string][]byte, want map[string]townLeafSource) {
	t.Helper()
	engine, err := sav.EngineDocument(townLeafCopy.save(t))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(townLeafFile.save(t))
	if err != nil {
		t.Fatal(err)
	}
	if doc, err = sav.StoreEngineDocument(doc, engine); err != nil {
		t.Fatal(err)
	}
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	without := func(raw []byte, paths ...string) []byte {
		for _, path := range paths {
			raw = withoutTownLeaf(t, raw, path)
		}
		return raw
	}
	seed, actions, form := sav.NativeSessionPath, sav.NativeActionsPath, sav.NativeFormPath
	// No writer gives a leaf that does not read: its bytes are changed in place.
	changed := func(raw []byte, path string, at int, b ...byte) []byte {
		was := townLeaf(t, raw, path)
		now := bytes.Clone(was)
		copy(now[at:], b)
		if bytes.Count(raw, was) != 1 {
			t.Fatalf("the file holds the leaf %s %d times", path, bytes.Count(raw, was))
		}
		return bytes.Replace(raw, was, now, 1)
	}
	leaves := without(raw, form)
	// marked is a town file with a mod mark no build reads.
	marked := func(raw []byte) []byte {
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := sav.SetNativeMods(&doc.State, []byte(`{"format":99}`)); err != nil {
			t.Fatal(err)
		}
		out, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	both, err := sav.DecodeDocumentData(marked(raw))
	if err != nil {
		t.Fatal(err)
	}
	if both, err = sav.StoreEngineDocument(both, marked(engine)); err != nil {
		t.Fatal(err)
	}
	bothMarked, err := sav.EncodeDocumentData(both)
	if err != nil {
		t.Fatal(err)
	}
	files = map[string][]byte{
		"the whole file":                       raw,
		"the copy alone":                       without(raw, seed, actions),
		"no copy":                              leaves,
		"no actions leaf":                      without(raw, actions),
		"no session leaf":                      without(raw, seed),
		"a leaf of an unknown name":            bytes.Replace(leaves, []byte("AgainromActions"), []byte("AgainromActionz"), 1),
		"no session leaf and no copy":          without(raw, seed, form),
		"no leaf and no copy":                  without(raw, seed, actions, form),
		"a mark of another format":             marked(raw),
		"a mark of another format in the copy": bothMarked,
		"a mark of another format and no copy": marked(leaves),
	}
	for with, raw := range map[string][]byte{"": raw, " and no copy": leaves} {
		files["actions of no JSON"+with] = changed(raw, actions, 8, 'x')
		files["actions of a wrong length"+with] = changed(raw, actions, 4, 0xff, 0xff, 0xff, 0x7f)
		files["a malformed session leaf"+with] = changed(raw, seed, 0, 0)
		files["a later session leaf"+with] = changed(raw, seed, 0, 9)
	}
	records := townLeafSource{gold: 500}
	seeded := townLeafSource{gold: 500, seed: 77}
	unread := townLeafSource{gold: 500, seed: 77, lost: ui.LostTown}
	unseeded := townLeafSource{gold: 500, documents: 10, lost: ui.LostChance}
	want = map[string]townLeafSource{
		"the whole file": townLeafFile, "the copy alone": townLeafCopy, "no copy": townLeafFile,
		"no actions leaf": seeded, "no session leaf": townLeafCopy, "a leaf of an unknown name": seeded,
		"actions of no JSON": townLeafCopy, "actions of no JSON and no copy": unread,
		"actions of a wrong length": townLeafCopy, "actions of a wrong length and no copy": unread,
		"a malformed session leaf": townLeafCopy, "a malformed session leaf and no copy": unseeded,
		"a later session leaf": townLeafCopy, "a later session leaf and no copy": unseeded,
		"a mark of another format":    townLeafCopy,
		"no session leaf and no copy": records, "no leaf and no copy": records,
	}
	return files, want
}

// TestTownLeavesByForm: a town file with the session leaf loads from its
// records and leaves and leaves the copy unread. Where that leaf is absent or
// a leaf does not read, it loads from its copy; without a copy the fields of
// that leaf come from the records and the player is told. A mod mark that does
// not read opens by number, with one row.
func TestTownLeavesByForm(t *testing.T) {
	files, want := townLeafForms(t)
	for name, raw := range files {
		want, opens := want[name]
		got, err := townLeafSourceOf(t, raw)
		if !opens {
			if rows := modLoadRows(t, err); !slices.Equal(rows, []ui.ModMismatchRow{{Kind: ui.ModMismatchUnread}}) {
				t.Errorf("%s: LOAD lists %+v, want its mod mark alone", name, rows)
			}
		} else if err != nil || got != want {
			t.Errorf("%s: LOAD gives %+v, %v, want %+v", name, got, err, want)
		}
	}
}
