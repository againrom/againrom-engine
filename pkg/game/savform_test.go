package game

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// secondTownSave is a second-game town SAVE: an axe hero with 500 gold in
// the first town, the first mission open, an axe and a staff in the bag.
func secondTownSave(t *testing.T) []byte {
	t.Helper()
	f, _, _ := secondCampaignFixtureFiles(t, false)
	f.Table = secondDollTable()
	hero := mapload.PartyMember{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}
	hero.Hero.Skill[2] = 20
	f.Carried = []mapload.PartyMember{hero}
	c := secondShopSample()
	c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}, {1, 10}}, secondTownSquare
	c.bank[768] = 10
	*c.heroBag() = []sim.ItemInstance{secondDollAxe, secondDollStaff}
	f.Town.second, f.Town.gold = c, 500
	s, label, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// withoutEngineDocument is the file as the second game's original reads
// it: its records alone, without a leaf of the engine.
func withoutEngineDocument(t *testing.T, raw []byte) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	n := len(doc.State.ValueRecords)
	doc.State.ValueRecords = slices.DeleteFunc(slices.Clone(doc.State.ValueRecords), func(r sav.CityStateRecordData) bool {
		return strings.HasPrefix(r.Path, "/CurrentState/Againrom")
	})
	if len(doc.State.ValueRecords) == n {
		t.Fatal("the town file holds no engine document leaf")
	}
	bare, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return bare
}

func coldSecondTown(t *testing.T, raw []byte) *FrontEnd {
	t.Helper()
	cold, _, _ := secondCampaignFixtureFiles(t, false)
	cold.Table = secondDollTable()
	if _, town, err := cold.RestoreOriginal(raw); err != nil || !town {
		t.Fatal("cold town LOAD", town, err)
	}
	return cold
}

// checkSecondTown: the LOAD stands in the first town with the first mission
// open, the hero, 500 gold and the axe and staff in the bag.
func checkSecondTown(t *testing.T, name string, cold *FrontEnd) {
	t.Helper()
	c := cold.Town.second
	if c == nil || c.current != (partyPlace{2, 1}) || !slices.Equal(c.available, []partyPlace{{2, 1}, {1, 10}}) || c.bank[768] != 10 {
		t.Fatalf("%s: campaign position %+v", name, c)
	}
	if cold.Town.gold != 500 || len(cold.Carried) != 1 || cold.Carried[0].Name != "Aldor" {
		t.Fatalf("%s: gold %d party %d", name, cold.Town.gold, len(cold.Carried))
	}
	var codes []uint16
	for _, m := range c.party {
		for _, it := range m.CarriedItems {
			codes = append(codes, it.Code)
		}
	}
	if !slices.Equal(codes, []uint16{secondDollAxe.Code, secondDollStaff.Code}) {
		t.Fatalf("%s: bag %#04x", name, codes)
	}
}

// TestSecondTownSaveWritesTheSecondGameRecords: a second-game town SAVE is a
// Bsg& file whose records hold the town, the hero with his main skill, the
// bag in his Inventory, the purse and the campaign tail, so that its records
// alone LOAD to the same town; the whole file LOADs the same town through
// the engine's own document, which is the Asg& document the engine wrote
// before and still loads.
func TestSecondTownSaveWritesTheSecondGameRecords(t *testing.T) {
	raw := secondTownSave(t)
	if !bytes.HasPrefix(raw, []byte("Bsg&")) {
		t.Fatalf("the town file opens with %q", raw[:4])
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	tail := doc.SecondTail
	if doc.Game != "rom2" || tail == nil || tail.Bank[768] != 10 || tail.Current != 0 || len(tail.Locations) != 2 ||
		tail.Locations[0].ID != 1 || tail.Locations[0].Kind != 2 || tail.Locations[1].ID != 10 || tail.Locations[1].Kind != 1 {
		t.Fatalf("game %q tail %+v", doc.Game, tail)
	}
	// Beside its records the file holds its session and only the rows of a
	// town that those records do not give back.
	if _, found, err := sav.ReadNativeSession(doc.State); err != nil || !found {
		t.Fatalf("the session leaf: %t, %v", found, err)
	}
	if a, err := readCurrentActions(&doc); err != nil || a == nil || a.Town == nil || a.Session != nil || a.Town.Won != nil || a.Town.Place != nil {
		t.Fatalf("the actions leaf holds %+v, %v", a, err)
	}
	hero, err := secondTownHeroRecord(doc)
	if err != nil {
		t.Fatal(err)
	}
	r := &doc.Objects[hero-1]
	xp := documentRawBytes(t, r, "H1CC")
	insert, _ := savedStructureValue(r, "Inventory1C")
	if binary.LittleEndian.Uint32(xp) != 2 || insert != 0x7fff {
		t.Fatalf("hero main skill %d insert index %d", binary.LittleEndian.Uint32(xp), insert)
	}
	// Each bag Item is owned by the hero's Player and the bag's weight is
	// unit weight times quantity summed (R2-ENGINE-402, R2-ENGINE-403).
	owner, _ := savedStructureValue(r, "Reference")
	var weight uint32
	for _, slot := range r.RefSlots {
		if slot.Name != "Inventory" {
			continue
		}
		if len(slot.Objects) != 2 {
			t.Fatalf("hero Inventory %v", slot.Objects)
		}
		for _, ref := range slot.Objects {
			item := &doc.Objects[ref-1]
			unit, _ := savedStructureValue(item, "F4A")
			count, _ := savedStructureValue(item, "F42")
			if got, _ := savedStructureValue(item, "Reference"); got != owner || count == 0 {
				t.Fatalf("bag %s owner %d quantity %d, want owner %d", item.Class, got, count, owner)
			}
			weight += unit * count
		}
	}
	if got, _ := savedStructureValue(r, "Inventory20"); got != weight {
		t.Fatalf("bag weight %d, want %d", got, weight)
	}
	sf, err := sav.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	chars, err := sf.Party()
	if err != nil {
		t.Fatal(err)
	}
	if len(chars) != 1 || !chars[0].Hero || chars[0].MainSkill != 2 || len(chars[0].Items) != 2 {
		t.Fatalf("the original's reader finds %+v", chars)
	}
	checkSecondTown(t, "the second game's records", coldSecondTown(t, withoutEngineDocument(t, raw)))
	checkSecondTown(t, "the town file", coldSecondTown(t, raw))
	engine, err := sav.EngineDocument(raw)
	if err != nil || !bytes.HasPrefix(engine, []byte("Asg&")) {
		t.Fatalf("engine document: %v", err)
	}
	checkSecondTown(t, "the engine document", coldSecondTown(t, engine))
}

// TestSecondTownSaveKeepsTheLoadedHeroRecord: a town LOAD of a second-game
// original and its town SAVE keep the hero's Humans row (R2-ENGINE-319), his
// party identity 21 (R2-ENGINE-105), the actor state his record holds and
// the Player colour (the fixture's 2), and a LOAD of that SAVE keeps them
// again.
func TestSecondTownSaveKeepsTheLoadedHeroRecord(t *testing.T) {
	hero := secondFixtureHero()
	hero.townState, hero.townDone, hero.timer, hero.identity = 0x0b, 1, 128, 21
	raw := secondFixtureTown("town", hero, 44)
	humans := make(dbCollection, 30)
	humans[28] = actorRegistryTable().Humans.(dbCollection)[1]
	humans[28].name = "Start_Gildarius"
	for round := range 2 {
		cold, _, _ := secondCampaignFixtureFiles(t, false)
		cold.Table = secondDollTable()
		cold.Table.Humans = humans
		if _, town, err := cold.RestoreOriginal(raw); err != nil || !town {
			t.Fatal("cold town LOAD", round, town, err)
		}
		s, label, err := cold.Snapshot(false)
		if err != nil {
			t.Fatal(err)
		}
		if raw, err = cold.ExportCurrentSave(s, label); err != nil {
			t.Fatal(err)
		}
		got, err := sav.DecodeDocumentData(withoutEngineDocument(t, raw))
		if err != nil {
			t.Fatal(err)
		}
		at, err := secondTownHeroRecord(got)
		if err != nil {
			t.Fatal(err)
		}
		h := &got.Objects[at-1]
		for name, want := range map[string]uint32{"T0C": 28, "U136": 1, "U6C": 128, "U148": 21} {
			if v, _ := savedStructureValue(h, name); v != want {
				t.Errorf("SAVE %d: hero %s %d, want %d", round, name, v, want)
			}
		}
		if b := documentRawBytes(t, h, "U50"); binary.LittleEndian.Uint32(b) != 0x0b {
			t.Errorf("SAVE %d: hero U50 % x, want the town state 0x0b", round, b)
		}
		if v, _ := savedStructureValue(&got.Objects[got.Players[0]-1], "F44"); v != 2 {
			t.Errorf("SAVE %d: Player colour %d, want 2", round, v)
		}
		if v, _ := savedStructureValue(&got.Objects[got.Players[0]-1], "F48"); v != 0 {
			t.Errorf("SAVE %d: Player F48 %#x, want 0", round, v)
		}
	}
}

// TestSecondTownSaveKeepsTheHerosMainSkill: a hero whose skills 3 and 4
// stand equal and whose file holds main skill 4 keeps main skill 4 through a
// town LOAD, his party member and a town SAVE, twice (R2-ENGINE-320), where
// the first of the equal schools is 3.
func TestSecondTownSaveKeepsTheHerosMainSkill(t *testing.T) {
	hero := secondFixtureHero()
	hero.identity = 21
	hero.skills = [6]uint16{0, 0, 0, 20, 20, 10}
	hero.xp = [5]uint32{0, 0, 5727, 5727, 1593}
	hero.experience = 13047
	raw := secondFixtureTown("town", hero, 44)
	humans := make(dbCollection, 30)
	humans[28] = actorRegistryTable().Humans.(dbCollection)[1]
	humans[28].name = "Start_Gildarius"
	for round := range 2 {
		cold, _, _ := secondCampaignFixtureFiles(t, false)
		cold.Table = secondDollTable()
		cold.Table.Humans = humans
		if _, town, err := cold.RestoreOriginal(raw); err != nil || !town {
			t.Fatal("cold town LOAD", round, town, err)
		}
		s, label, err := cold.Snapshot(false)
		if err != nil {
			t.Fatal(err)
		}
		if p := nativeCityHeroOf(s.Party); p.Hero.Skill[3] != 20 || p.Hero.Skill[4] != 20 {
			t.Fatalf("LOAD %d: the hero's skills %v, want schools 3 and 4 at 20", round, p.Hero.Skill)
		}
		if raw, err = cold.ExportCurrentSave(s, label); err != nil {
			t.Fatal(err)
		}
		got, err := sav.DecodeDocumentData(withoutEngineDocument(t, raw))
		if err != nil {
			t.Fatal(err)
		}
		at, err := secondTownHeroRecord(got)
		if err != nil {
			t.Fatal(err)
		}
		if b := documentRawBytes(t, &got.Objects[at-1], "H1CC"); binary.LittleEndian.Uint32(b) != 4 {
			t.Errorf("SAVE %d: the hero's main skill %d, want 4", round, binary.LittleEndian.Uint32(b))
		}
	}
}

// TestSaveFormKeepsTheEngineRecords: the first game writes the engine's own
// records.
func TestSaveFormKeepsTheEngineRecords(t *testing.T) {
	doc := sav.DocumentData{Label: []byte("x")}
	if _, ok, err := editionSavedForms(base.GameROM1.Edition())[savedFormKind(Snapshot{})].write(nil, Snapshot{}, doc); ok || err != nil {
		t.Fatalf("the first game's SAVE changed form: %v", err)
	}
}

// savedFormCase is one game's SAVE of one document kind.
type savedFormCase struct {
	name  string
	f     *FrontEnd
	s     Snapshot
	label string
	rows  savedForms
	magic string
}

func savedFormCases(t *testing.T) []savedFormCase {
	t.Helper()
	town := currentTrainingCity(t)
	town.Campaign = resolved(saveCampaign(), nil)
	town.Town, town.Offered = saveTown(t), 20
	townSnapshot, townLabel, err := town.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	mission, _ := itemMutationOpen(t, 1, false)

	second, _, _ := secondCampaignFixtureFiles(t, false)
	second.Table = secondDollTable()
	hero := mapload.PartyMember{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}
	hero.Hero.Skill[2] = 20
	second.Carried = []mapload.PartyMember{hero}
	c := secondShopSample()
	c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}, {1, 10}}, secondTownSquare
	c.bank[768] = 10
	*c.heroBag() = []sim.ItemInstance{secondDollAxe, secondDollStaff}
	second.Town.second, second.Town.gold = c, 500
	secondTown, secondLabel, err := second.Snapshot(false)
	if err != nil {
		t.Fatal("second game town:", err)
	}
	secondMission, _, _ := secondMissionLoadFile(t, secondMissionFile(secondMissionFixtureHero(), secondMissionStore(4, 0, -1)))
	secondMissionSnapshot, secondMissionLabel, err := secondMission.Snapshot(true)
	if err != nil {
		t.Fatal("second game mission:", err)
	}
	return []savedFormCase{
		{"first game town", town, townSnapshot, townLabel, firstSavedForms, "Asg&"},
		{"first game mission", mission, snapshotCurrentObjects(t, mission), "mission", firstSavedForms, "Asg&"},
		{"second game town", second, secondTown, secondLabel, secondSavedForms, "Bsg&"},
		{"second game mission", secondMission, secondMissionSnapshot, secondMissionLabel, secondSavedForms, "Bsg&"},
	}
}

// Each game's SAVE of each document kind is written by its saved form row:
// without the row the SAVE of that game and kind alone refuses, and the
// second game's file holds the tail its row's writer wrote.
func TestEachGameAndDocumentKindTakesItsSavedFormRow(t *testing.T) {
	cases := savedFormCases(t)
	export := func(c savedFormCase) ([]byte, error) { return c.f.ExportCurrentSave(c.s, c.label) }
	for _, c := range cases {
		raw, err := export(c)
		if err != nil || !bytes.HasPrefix(raw, []byte(c.magic)) {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
	for _, c := range cases {
		kind := savedFormKind(c.s)
		row := c.rows[kind]
		delete(c.rows, kind)
		for _, other := range cases {
			if _, err := export(other); (err != nil) != (other.name == c.name) {
				c.rows[kind] = row
				t.Fatalf("without the %s row the %s SAVE answers %v", c.name, other.name, err)
			}
		}
		c.rows[kind] = row
		if c.magic != "Bsg&" {
			continue
		}
		marked := row
		marked.tail = func(s Snapshot) (*sav.SecondTail, error) {
			tail, err := row.tail(s)
			if err == nil {
				tail.PairTail = [2]uint32{0xfeed, 0xbeef}
			}
			return tail, err
		}
		c.rows[kind] = marked
		for _, other := range cases[2:] {
			raw, err := export(other)
			if err != nil {
				c.rows[kind] = row
				t.Fatal(other.name, err)
			}
			doc, err := sav.DecodeDocumentData(raw)
			if err != nil || doc.SecondTail == nil {
				c.rows[kind] = row
				t.Fatal(other.name, err)
			}
			if marks := doc.SecondTail.PairTail == [2]uint32{0xfeed, 0xbeef}; marks != (other.name == c.name) {
				c.rows[kind] = row
				t.Fatalf("with the %s row's tail writer marked, the %s file's tail holds %v", c.name, other.name, doc.SecondTail.PairTail)
			}
		}
		c.rows[kind] = row
	}
}

// A saved form whose records and engine leaf disagree refuses: the identity
// form carries no leaf, and a form that writes other records carries one.
func TestSavedFormRecordsAndLeafAgree(t *testing.T) {
	doc := sav.DocumentData{Label: []byte("x")}
	if _, _, err := (savedForm{records: sav.FirstGame, leaf: true}).write(nil, Snapshot{}, doc); err == nil {
		t.Fatal("the identity form wrote an engine leaf")
	}
	if _, _, err := (savedForm{}).write(nil, Snapshot{}, doc); err == nil {
		t.Fatal("a missing form wrote the engine's records")
	}
}

// engineSaveDocument is the engine's own document a SAV carries: the
// AgainromForm leaf of a second-game town file, else the file itself.
func engineSaveDocument(t *testing.T, raw []byte) sav.DocumentData {
	t.Helper()
	engine, err := sav.EngineDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(engine)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func documentRawBytes(t *testing.T, r *sav.DocumentRecordData, name string) []byte {
	t.Helper()
	for _, v := range r.Raw {
		if v.Name == name {
			return v.Bytes
		}
	}
	t.Fatalf("%s record holds no %s", r.Class, name)
	return nil
}

func TestSecondMissionSaveRoundTripsRegisters900To999(t *testing.T) {
	f, app, screen, _ := secondBagFrontOf(t, nil, secondBuildingCellMission())
	secondMageItems(f)
	secondBuildingCellTable(f)
	secondBagEnter(t, f, app, screen)

	prog, err := sim.NewROM2Script(nil, []sim.ScriptInstant{
		{Op: sim.ScriptInstantCounter},
		{Op: sim.ScriptInstantSetVariable, Args: [10]int32{900, 17}},
		{Op: sim.ScriptInstantSetVariable, Args: [10]int32{901, 3}},
		{Op: sim.ScriptInstantSetVariable, Args: [10]int32{950, -12}},
	}, []sim.ScriptTrigger{{Instants: [4]int32{0, 1, 2, 3}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.live.world.RestoreScriptProgram(prog); err != nil {
		t.Fatal(err)
	}
	for range 32 {
		sim.Step(f.live.world, nil)
	}
	if got := f.live.world.ScriptRegister(999); got != 2 {
		t.Fatalf("after 32 ticks reg999=%d, want 2", got)
	}
	if f.live.world.ScriptRegister(900) != 17 || f.live.world.ScriptRegister(901) != 3 || f.live.world.ScriptRegister(902) != 2 || f.live.world.ScriptRegister(950) != -12 {
		t.Fatalf("live wide registers: 900=%d 901=%d 902=%d 950=%d",
			f.live.world.ScriptRegister(900), f.live.world.ScriptRegister(901), f.live.world.ScriptRegister(902), f.live.world.ScriptRegister(950))
	}

	raw := secondPageSave(t, f, app)
	sf, err := sav.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := sf.SessionState()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range [][2]int32{{900, 17}, {901, 3}, {902, 2}, {950, -12}, {999, 2}} {
		if got := sess.WideRegisters[want[0]-100]; got != want[1] {
			t.Errorf("Bsg& session slot %d = %d, want %d", want[0], got, want[1])
		}
	}

	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"engine document leaf", raw},
		{"native Bsg& records", withoutEngineDocument(t, raw)},
	} {
		loaded, _ := secondBuildingCellLoad(t, tc.data)
		for _, want := range [][2]int32{{900, 17}, {901, 3}, {902, 2}, {950, -12}, {999, 2}} {
			if got := loaded.live.world.ScriptRegister(want[0]); got != want[1] {
				t.Errorf("%s LOAD reg %d = %d, want %d", tc.name, want[0], got, want[1])
			}
		}
	}
}

func TestSecondMissionSaveWritesTickRegisterWithEmptyProgram(t *testing.T) {
	f, app, screen, _ := secondBagFrontOf(t, nil, secondBuildingCellMission())
	secondMageItems(f)
	secondBuildingCellTable(f)
	secondBagEnter(t, f, app, screen)
	prog, err := sim.NewROM2Script(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.live.world.RestoreScriptProgram(prog); err != nil {
		t.Fatal(err)
	}
	before := f.live.world.ScriptRegister(999)
	for range 32 {
		sim.Step(f.live.world, nil)
	}
	got := f.live.world.ScriptRegister(999)
	if got-before != 2 {
		t.Fatalf("empty program: reg999 %d -> %d after 32 ticks, want +2", before, got)
	}
	sf, err := sav.Open(secondPageSave(t, f, app))
	if err != nil {
		t.Fatal(err)
	}
	sess, err := sf.SessionState()
	if err != nil {
		t.Fatal(err)
	}
	if v := sess.WideRegisters[999-100]; v != got {
		t.Errorf("Bsg& session slot 999 = %d, want %d", v, got)
	}
}
