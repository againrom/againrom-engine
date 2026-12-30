package game

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// secondBuildingMission LOADs the fixture mission file holding p in the
// place of its Pointer.
func secondBuildingMission(t *testing.T, p secondSavedPointer) (*FrontEnd, []byte) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), pointerSaveFileOf(p), 0o600); err != nil {
		t.Fatal(err)
	}
	f, app := secondMissionLoadOf(t, pointerSaveMission(), dir, "game0001.sav")
	if f.live == nil || f.live.world == nil {
		t.Fatalf("the fixture file does not LOAD: %s", app.HeadlessMessage())
	}
	return f, secondPageSave(t, f, app)
}

// checkSecondStructure: w holds one saved structure, of class and with the
// Token row and Pointer word given.
func checkSecondStructure(t *testing.T, name string, w *sim.World, class sim.SavedStructureClass, row uint16, word uint32) {
	t.Helper()
	source, _, _ := w.SavedStructures()
	if len(source) != 1 || source[0].Class != class || source[0].Token0C != row || source[0].Pointer6C != word {
		t.Fatalf("%s: the World's structures are %+v, want one of class %d row %d word %#x", name, source, class, row, word)
	}
}

// secondFileStructure is the record the mission file holds for the
// fixture's structure, Token key 0x0b000001.
func secondFileStructure(t *testing.T, name string, raw []byte) sav.DocumentRecordData {
	t.Helper()
	doc := checkSecondMissionFile(t, raw, 10)
	var found []sav.DocumentRecordData
	for _, r := range doc.Objects {
		for _, v := range r.Values {
			if v.Name == "Identity" && v.Value == pointerSaveRecord().key {
				found = append(found, r)
			}
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: %d records hold the structure's key, want 1", name, len(found))
	}
	return found[0]
}

func secondRecordValue(r sav.DocumentRecordData, name string) (uint32, bool) {
	for _, v := range r.Values {
		if v.Name == name {
			return v.Value, true
		}
	}
	return 0, false
}

// A second-game mission LOADed from a file whose Building is row 330 holds
// the row; its SAVE writes the row in the record's +0xc, a Pointer record
// for the Building's Pointer kind, and the file's LOAD holds it again with
// the World hash of the play that saved it. Its records alone LOAD the row
// too. Fails while a structure keeps one byte of the row (330 > 74).
func TestSecondMissionKeepsABuildingRowAbove255(t *testing.T) {
	p := pointerSaveRecord()
	p.class, p.token0C, p.word = "Building", 330, 0
	f, raw := secondBuildingMission(t, p)
	checkSecondStructure(t, "the LOAD", f.live.world, sim.SavedBuilding, 330, 0)
	r := secondFileStructure(t, "the SAVE", raw)
	if row, _ := secondRecordValue(r, "T0C"); r.Class != "Pointer" || row != 330 {
		t.Fatalf("the SAVE writes a %s of row %d, want a Pointer of row 330", r.Class, row)
	}
	cold := secondMissionLoadBytesOf(t, pointerSaveMission(), raw)
	if cold.live == nil {
		t.Fatal("the SAVE does not LOAD")
	}
	checkSecondStructure(t, "the SAVE's LOAD", cold.live.world, sim.SavedBuilding, 330, 0)
	if cold.live.world.Hash() != f.live.world.Hash() {
		t.Fatalf("the SAVE's LOAD has World hash %x, the play that saved it %x", cold.live.world.Hash(), f.live.world.Hash())
	}
	bare := secondMissionLoadBytesOf(t, pointerSaveMission(), withoutEngineDocument(t, raw))
	if bare.live == nil {
		t.Fatal("the SAVE's records alone do not LOAD")
	}
	checkSecondStructure(t, "the records' LOAD", bare.live.world, sim.SavedPointer, 330, 1)
}

// A Pointer the loaded file held (a Building and its +0x6c word,
// R2-ENGINE-603) acts by that word and not by its map's slot, which is 1
// (R2-ENGINE-5284), and SAVEs as a Pointer record with it. The file's LOAD
// holds the Pointer with the World hash of the play that saved it, and a LOAD
// of its records alone SAVEs the Pointer again.
func TestSecondMissionWritesAPointerBackAsAPointer(t *testing.T) {
	for _, word := range []uint32{0x01020304, 2, 0, 0xffffffff} {
		t.Run(fmt.Sprintf("%#x", word), func(t *testing.T) {
			p := pointerSaveRecord()
			p.word = word
			f, raw := secondBuildingMission(t, p)
			held := func(name string, w *sim.World) {
				t.Helper()
				checkSecondStructure(t, name, w, sim.SavedPointer, 0, word)
				if sign := pointerSaveSign(t, w); uint32(sign.UseAmount) != word || sign.Usable() != (int32(word) > 0) {
					t.Fatalf("%s: the Pointer holds slot %d, usable %v, want %#x", name, sign.UseAmount, sign.Usable(), word)
				}
			}
			held("the LOAD", f.live.world)
			check := func(name string, raw []byte) {
				t.Helper()
				r := secondFileStructure(t, name, raw)
				if got, ok := secondRecordValue(r, "P6C"); r.Class != "Pointer" || !ok || got != word {
					t.Fatalf("%s writes a %s with word %#x (%v), want a Pointer with %#x", name, r.Class, got, ok, word)
				}
			}
			check("the SAVE", raw)
			cold := secondMissionLoadBytesOf(t, pointerSaveMission(), raw)
			if cold.live == nil {
				t.Fatal("the SAVE does not LOAD")
			}
			held("the SAVE's LOAD", cold.live.world)
			if cold.live.world.Hash() != f.live.world.Hash() {
				t.Fatalf("the SAVE's LOAD has World hash %x, the play that saved it %x", cold.live.world.Hash(), f.live.world.Hash())
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), withoutEngineDocument(t, raw), 0o600); err != nil {
				t.Fatal(err)
			}
			bare, bareApp := secondMissionLoadOf(t, pointerSaveMission(), dir, "game0001.sav")
			if bare.live == nil {
				t.Fatal("the SAVE's records alone do not LOAD")
			}
			check("the records' resave", secondPageSave(t, bare, bareApp))
		})
	}
}

// secondStructuresFile is the fixture mission file with the hero and
// structures in its Buildings.
func secondStructuresFile(structures ...secondSavedPointer) []byte {
	hero := secondMissionFixtureHero()
	body := secondSavedWorldOf(10, 44, &hero, true, 0, structures)
	return labelledContainer(sav.SecondGame.Magic, "mission", body,
		append(secondMissionStore(4, 0, -1), secondSavedTail(0, [2]uint32{10, placeMission})...))
}

// secondStructureLoad LOADs raw as a mission file of content c.
func secondStructureLoad(t *testing.T, name string, c secondMissionContent, raw []byte) (*FrontEnd, *ui.App) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	f, app := secondMissionLoadOf(t, c, dir, "game0001.sav")
	if f.live == nil || f.live.world == nil {
		t.Fatalf("%s does not LOAD: %s", name, app.HeadlessMessage())
	}
	return f, app
}

// A named Outpost and a named Inn each write a Building's record and no word
// more (R2-SESSION-502, R2-ENGINE-2372), so the record after each reads whole.
// The SAVE, its LOAD and a LOAD of its records alone keep the classes.
func TestSecondMissionKeepsANamedOutpostAndInn(t *testing.T) {
	outpost := secondSavedPointer{col: 5, row: 5, kind: 1, id: 0, key: 0x0b000011, token0C: 7, class: "Outpost"}
	inn := secondSavedPointer{col: 7, row: 5, kind: 2, id: 0, key: 0x0b000012, token0C: 8, class: "Inn"}
	raw := secondStructuresFile(outpost, inn, pointerSaveRecord())
	classes := []sim.SavedStructureClass{sim.SavedOutpost, sim.SavedInn, sim.SavedPointer}
	c := pointerSaveMission()
	for _, name := range []string{"the original file", "the SAVE", "the SAVE's records"} {
		if name == "the SAVE's records" {
			raw = withoutEngineDocument(t, raw)
		}
		f, app := secondStructureLoad(t, name, c, raw)
		source, _, _ := f.live.world.SavedStructures()
		got := map[uint32]sim.SavedStructureClass{}
		for _, s := range source {
			got[s.SourceKey] = s.Class
		}
		for i, p := range []secondSavedPointer{outpost, inn, pointerSaveRecord()} {
			if got[p.key] != classes[i] {
				t.Fatalf("%s: structure %#x has class %d, want %d", name, p.key, got[p.key], classes[i])
			}
		}
		raw = secondPageSave(t, f, app)
		file, err := sav.Open(raw)
		if err != nil {
			t.Fatal(err)
		}
		buildings, _, err := file.Buildings()
		if err != nil || len(buildings) != 3 {
			t.Fatalf("%s: the SAVE holds %d structures: %v", name, len(buildings), err)
		}
		for _, b := range buildings {
			want := map[uint32]string{outpost.key: "Outpost", inn.key: "Inn", pointerSaveRecord().key: "Pointer"}[b.Identity]
			if b.Class != want || b.Identity == outpost.key && (b.Token0C != 7 || b.Kind != 1) || b.Identity == inn.key && (b.Token0C != 8 || b.Kind != 2) ||
				b.Identity == pointerSaveRecord().key && b.Pointer6C != 1 {
				t.Fatalf("%s: the SAVE writes %+v, want a %s", name, b, want)
			}
		}
	}
}

// A structure of a map Inn's kind is an Inn record (R2-ENGINE-512), whatever
// class the loaded record had.
func TestSecondMissionWritesAnInnKindAsAnInn(t *testing.T) {
	p := secondSavedPointer{col: 5, row: 5, kind: 0x45, key: pointerSaveRecord().key, class: "Building"}
	f, app := secondStructureLoad(t, "the file", secondMissionContent{}, secondStructuresFile(p))
	if r := secondFileStructure(t, "the SAVE", secondPageSave(t, f, app)); r.Class != "Inn" {
		t.Fatalf("the SAVE writes a %s, want an Inn", r.Class)
	}
}

// A gated type-11c record before every qualifying node stores 0 in the
// Pointer's word (R2-ENGINE-518); a Pointer no record names keeps its
// constructor's -1 (R2-ENGINE-512). Neither runs an action.
func TestSecondMissionKeepsAPointersZeroCount(t *testing.T) {
	for _, tc := range []struct {
		name     string
		pointers []alm.StructureAction
		want     uint32
	}{
		{"a count of zero", []alm.StructureAction{{ID: 42, Gate: 1, Position: 0}}, 0},
		{"no gated record", []alm.StructureAction{{ID: 41, Gate: 1, Position: 1}}, 0xffffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, p := pointerSaveMission(), pointerSaveRecord()
			c.pointers, p.word = tc.pointers, tc.want
			raw := secondStructuresFile(p)
			for _, name := range []string{"the original file", "the SAVE", "the SAVE's records"} {
				if name == "the SAVE's records" {
					raw = withoutEngineDocument(t, raw)
				}
				f, app := secondStructureLoad(t, name, c, raw)
				sign := pointerSaveSign(t, f.live.world)
				if word, _ := sign.PointerWord(); int32(word) > 0 {
					t.Fatalf("%s: the Pointer %+v has an action", name, sign)
				}
				raw = secondPageSave(t, f, app)
				if word, ok := secondRecordValue(secondFileStructure(t, name, raw), "P6C"); !ok || word != tc.want {
					t.Fatalf("%s: the SAVE writes the word %#x, want %#x", name, word, tc.want)
				}
			}
		})
	}
}
