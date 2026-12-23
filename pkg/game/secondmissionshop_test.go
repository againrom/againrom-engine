package game

import (
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// secondStructureRow is a structure record's class and its own word, 0 where
// the class has none.
type secondStructureRow struct {
	class string
	word  uint32
}

// secondStructureRecords is each structure record of the mission file by key.
func secondStructureRecords(t *testing.T, raw []byte, key func(sav.DocumentRecordData) uint32) map[uint32]secondStructureRow {
	t.Helper()
	doc := checkSecondMissionFile(t, raw, 10)
	out := map[uint32]secondStructureRow{}
	for _, r := range doc.Objects {
		if !slices.Contains([]string{"Building", "Outpost", "Shop", "Inn", "Pointer"}, r.Class) {
			continue
		}
		row := secondStructureRow{class: r.Class}
		for _, name := range []string{"S70", "P6C"} {
			if v, ok := secondRecordValue(r, name); ok {
				row.word = v
			}
		}
		out[key(r)] = row
	}
	return out
}

func secondStructureID(r sav.DocumentRecordData) uint32 {
	v, _ := secondRecordValue(r, "T08")
	return v
}

func secondStructureIdentity(r sav.DocumentRecordData) uint32 {
	v, _ := secondRecordValue(r, "Identity")
	return v
}

// A mission the engine started writes each structure of its map in the class
// the original builds for its kind, a Shop with the constructor's +0xc0
// (R2-ENGINE-512); the records alone LOAD and SAVE the same.
func TestSecondMissionWritesAMapShopAsAShop(t *testing.T) {
	want := map[uint32]secondStructureRow{
		40: {"Building", 0}, 41: {"Shop", 10000000}, 42: {"Pointer", 0xffffffff}, 43: {"Inn", 0},
	}
	c := secondMissionContent{side: 128}
	for i, kind := range []uint32{2, 0x22, 0x4a, 0x45} {
		c.objects = append(c.objects, alm.Object{X: uint32(14+4*i)<<8 | 0x80, Y: 26<<8 | 0x80, Kind: kind, Field0C: 1, Field12: uint16(40 + i)})
	}
	f, app, screen, _ := secondBagFrontOf(t, nil, c)
	secondBagEnter(t, f, app, screen)
	raw := secondPageSave(t, f, app)
	for _, name := range []string{"the SAVE", "its LOAD", "a LOAD of its records"} {
		if name != "the SAVE" {
			if name == "a LOAD of its records" {
				raw = withoutEngineDocument(t, raw)
			}
			f, app = signpostLoad(t, c, raw)
			raw = secondPageSave(t, f, app)
		}
		if got := secondStructureRecords(t, raw, secondStructureID); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: structures %v, want %v", name, got, want)
		}
	}
}

// Every Shop kind is a Shop record, whatever class the loaded record had; a
// kind beside them stays a Building.
func TestSecondMissionWritesEveryShopKindAsAShop(t *testing.T) {
	for kind, class := range map[uint8]string{0x21: "Building", 0x22: "Shop", 0x23: "Shop", 0x24: "Building", 0x5c: "Building", 0x5d: "Shop", 0x5e: "Shop", 0x5f: "Shop",
		0x60: "Building", 0x68: "Building", 0x69: "Shop", 0x6a: "Shop", 0x6b: "Shop", 0x6c: "Building"} {
		p := secondSavedPointer{col: 5, row: 5, kind: kind, key: pointerSaveRecord().key, class: "Building"}
		f, app := secondStructureLoad(t, "the file", secondMissionContent{}, secondStructuresFile(p))
		r := secondFileStructure(t, "the SAVE", secondPageSave(t, f, app))
		word, held := secondRecordValue(r, "S70")
		if r.Class != class || held != (class == "Shop") || held && word != 10000000 {
			t.Errorf("kind %#x: the SAVE writes a %s with word %d, want a %s", kind, r.Class, word, class)
		}
	}
}

// One mission file holding every row: a Shop's own word, an Outpost, an Inn
// and a Pointer beside a Building of a Shop kind, the +0x47 of a held and a
// carried piece, the hero's name and the Player's preference bytes. Its
// records alone LOAD, and each SAVE and LOAD after keeps them.
func TestSecondMissionRecordsKeepEverySavedRow(t *testing.T) {
	structures := []secondSavedPointer{
		{col: 5, row: 5, kind: 0x22, id: 1, key: 0x0b000011, class: "Shop", word: 1234567},
		{col: 7, row: 5, kind: 0x69, id: 2, key: 0x0b000012, class: "Building"},
		{col: 9, row: 5, kind: 1, id: 3, key: 0x0b000013, class: "Outpost"},
		{col: 11, row: 5, kind: 0x45, id: 4, key: 0x0b000014, class: "Inn"},
		pointerSaveRecord(),
	}
	want := map[uint32]secondStructureRow{0x0b000011: {"Shop", 1234567}, 0x0b000012: {"Shop", 10000000}, 0x0b000013: {"Outpost", 0},
		0x0b000014: {"Inn", 0}, pointerSaveRecord().key: {"Pointer", 1}}
	hero := secondMissionFixtureHero()
	held := *hero.held
	held.last = 108
	hero.held, hero.bag = &held, slices.Clone(hero.bag)
	hero.bag[0].last = 2
	secondSavedSacks = []secondPiece{{class: "Weapon", code: 0x812d, stack: 1, row: 13, kind: 2, price: 3819, last: 3}}
	t.Cleanup(func() { secondSavedSacks = nil })
	raw := labelledContainer(sav.SecondGame.Magic, "mission", secondSavedWorldOf(10, 44, &hero, true, 0, structures),
		append(secondMissionWholeStore(4, 0, -1), secondSavedTail(0, [2]uint32{10, placeMission})...))
	file, err := sav.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	player, err := file.Walk()
	if err != nil {
		t.Fatal(err)
	}
	preference := slices.Clone(player.Raw[sav.PlayerPreferenceName])
	// A LOAD gives the local Player the program's two (R2-ENGINE-613,
	// R2-ENGINE-614).
	preference[sav.PlayerTailFormationByte], preference[sav.PlayerAutoCastByte] = newPlayerFormation, byte(sim.DefaultAutoCast)
	c := pointerSaveMission()
	for _, name := range []string{"the file", "the SAVE", "the SAVE's records", "their resave"} {
		if name == "the SAVE's records" {
			raw = withoutEngineDocument(t, raw)
		}
		f, app := secondStructureLoad(t, name, c, raw)
		raw = secondPageSave(t, f, app)
		if got := secondStructureRecords(t, raw, secondStructureIdentity); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: structures %v, want %v", name, got, want)
		}
		doc := checkSecondMissionFile(t, raw, 10)
		last := map[string]uint32{}
		for i := range doc.Objects {
			switch r := &doc.Objects[i]; r.Class {
			case "Human":
				for _, field := range []string{sav.HeldWeaponField, "Inventory"} {
					refs, ok := savedObjectRefs(r, field)
					if !ok || len(refs) != 1 {
						t.Fatalf("%s: the hero holds %v in %s", name, refs, field)
					}
					last[field] = quietValue(t, &doc.Objects[refs[0]-1], "F47")
				}
				if !slices.ContainsFunc(r.Texts, func(v sav.DocumentTextData) bool { return v.Value == hero.name }) {
					t.Fatalf("%s: the hero's name is %v", name, r.Texts)
				}
			case "Sack":
				refs, ok := savedObjectRefs(r, "Contents")
				if !ok || len(refs) != 1 {
					t.Fatalf("%s: the Sack holds %v", name, refs)
				}
				last["Sack"] = quietValue(t, &doc.Objects[refs[0]-1], "F47")
			case "Player":
				if b := documentRawBytes(t, r, sav.PlayerPreferenceName); !slices.Equal(b, preference) {
					t.Fatalf("%s: preference bytes %v, want %v", name, b, preference)
				}
			}
		}
		if !reflect.DeepEqual(last, map[string]uint32{sav.HeldWeaponField: 108, "Inventory": 2, "Sack": 3}) {
			t.Fatalf("%s: +0x47 %v", name, last)
		}
	}
}
