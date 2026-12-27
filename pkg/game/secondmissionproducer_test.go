package game

import (
	"bytes"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// secondCompanionRecord is doc's living Human of identity 22.
func secondCompanionRecord(t *testing.T, doc *sav.DocumentData) *sav.DocumentRecordData {
	t.Helper()
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class == "Human" && quietValue(t, r, "U148")&0xffff == 22 && quietValue(t, r, "Stage") == 0 {
			return r
		}
	}
	t.Fatal("no companion record")
	return nil
}

func secondRecordText(r *sav.DocumentRecordData, name string) string {
	for _, v := range r.Texts {
		if v.Name == name {
			return v.Value
		}
	}
	return ""
}

// checkCompanionName: f's party shows identity 22 as Igles, and the SAVE's
// record holds want.
func checkCompanionName(t *testing.T, name string, f *FrontEnd, raw []byte, want string) {
	t.Helper()
	at := slices.IndexFunc(f.NextParty(), func(m mapload.PartyMember) bool { return m.CompanionNPC == 22 })
	if at < 0 || f.NextParty()[at].Name != "Igles" {
		t.Fatalf("%s: the party %v does not show Igles", name, f.NextParty())
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := secondRecordText(secondCompanionRecord(t, &doc), "Name"); got != want {
		t.Fatalf("%s: the SAVE stores the name %q, want %q", name, got, want)
	}
}

// A companion's own name is kept as the file stores it: an empty one stays
// empty and a literal one equal to his identity's line stays literal, shown
// alike (R2-ENGINE-209, R2-SESSION-352, R2-ENGINE-908).
func TestSecondCompanionKeepsTheStoredOwnName(t *testing.T) {
	for _, own := range []string{"", "Igles"} {
		t.Run("name "+own, func(t *testing.T) {
			record := identityMissionRecord()
			record.name = own
			raw, c := identityMissionFile(record), secondMissionContent{font: true, mission: 30}
			for _, name := range []string{"the original file", "the SAVE", "the SAVE's records"} {
				if name == "the SAVE's records" {
					raw = withoutEngineDocument(t, raw)
				}
				f, app := identityMissionLoadOf(t, c, raw)
				party := f.live.mission.party
				k := slices.IndexFunc(party, func(m mapload.PartyMember) bool { return m.CompanionNPC == 22 })
				if k < 0 || party[k].Name != "Igles" || f.live.shownName(f.live.mission.ids[k]) != "Igles" {
					t.Fatalf("%s: the mission's party %v does not show Igles", name, party)
				}
				raw = secondPageSave(t, f, app)
				checkCompanionName(t, name, f, raw, own)
			}
		})
	}
}

// The same holds in a town file.
func TestSecondTownCompanionKeepsTheStoredOwnName(t *testing.T) {
	raw := identityTownSave(t)
	for _, own := range []string{"", "Igles"} {
		raw := editSecondRecordsOnly(t, raw, func(doc *sav.DocumentData) {
			mustSetText(secondCompanionRecord(t, doc), "Name", own)
		})
		for _, name := range []string{"the records", "the SAVE"} {
			f := coldIdentityTown(t, raw)
			raw = exportTown(t, f)
			checkCompanionName(t, name+" of "+own, f, raw, own)
		}
	}
}

// A unit of the map that a file of the records alone does not list is gone:
// the LOAD takes the actors from the file (R2-ENGINE-830).
func TestSecondRecordsLoadRaisesNoUnitTheFileLacks(t *testing.T) {
	guarded := secondGuardMission()
	left := guarded
	left.units, left.players = nil, 2
	_, _, raw := startSecondMissionFixture(t, left)
	f, _ := loadSecondMissionFixture(t, guarded, withoutEngineDocument(t, raw))
	secondHeroes(t, f.live.world)
	for _, e := range f.live.world.Entities() {
		if e.MapUnitID == 7 || e.MapUnitID == 8 {
			t.Errorf("map unit %d stands after the LOAD, and the file has no record of it", e.MapUnitID)
		}
	}
}

// One mission file's records carry a named Outpost and Inn, a Pointer's own
// slot, a companion's literal own name and a corpse's command through LOAD
// and SAVE.
func TestSecondMissionProducerKeepsEachRecordField(t *testing.T) {
	sign := pointerSaveRecord()
	outpost := secondSavedPointer{col: 5, row: 5, kind: 1, key: 0x0b000011, token0C: 7, class: "Outpost"}
	inn := secondSavedPointer{col: 7, row: 5, kind: 2, key: 0x0b000012, token0C: 8, class: "Inn"}
	c := pointerSaveMission()
	c.mission, c.main = 30, nil
	c.pointers = []alm.StructureAction{{ID: 42, Gate: 1, Position: 0}}
	first, app := identityMissionLoadOf(t, c, identityMissionFile(identityMissionRecord(), outpost, inn, sign))
	var want []byte
	raw := editSecondRecordsOnly(t, secondPageSave(t, first, app), func(doc *sav.DocumentData) {
		companion := secondCompanionRecord(t, doc)
		whole, err := sav.CloneDocumentData(*doc)
		if err != nil {
			t.Fatal(err)
		}
		corpse := *secondCompanionRecord(t, &whole)
		mustSetText(companion, "Name", "Igles")
		for _, v := range []sav.DocumentValueData{{Name: "Identity", Value: 0x0ff0dead}, {Name: "T08", Value: 0}, {Name: "RuntimeID", Value: 0x7123},
			{Name: "Stage", Value: 4}, {Name: "Health", Value: 0xffb4}, {Name: "U148", Value: 0}} {
			mustSetValue(&corpse, v.Name, v.Value)
		}
		want = corpseCommand(secondCommandBlock(&corpse), 0)
		doc.Objects = append(doc.Objects, corpse)
		doc.DeadActors = append(doc.DeadActors, archiveIndex(len(doc.Objects)))
		if *doc, _, err = sav.ReindexDocumentData(*doc); err != nil {
			t.Fatal(err)
		}
	})
	for _, name := range []string{"the records", "the SAVE"} {
		f, app := identityMissionLoadOf(t, c, raw)
		if f.live == nil {
			t.Fatalf("%s: %s", name, app.HeadlessMessage())
		}
		raw = secondPageSave(t, f, app)
		checkCompanionName(t, name, f, raw, "Igles")
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.DeadActors) != 1 || !bytes.Equal(secondCommandBlock(&doc.Objects[doc.DeadActors[0]-1]), want) {
			t.Fatalf("%s: the dead list %v does not keep the corpse's command", name, doc.DeadActors)
		}
		classes := map[uint32]string{outpost.key: "Outpost", inn.key: "Inn", sign.key: "Pointer"}
		for _, r := range doc.Objects {
			key, _ := secondRecordValue(r, "Identity")
			if want, ok := classes[key]; ok {
				if word, has := secondRecordValue(r, "P6C"); r.Class != want || has && word != sign.word {
					t.Fatalf("%s: structure %#x is a %s of word %#x, want a %s and word %#x", name, key, r.Class, word, want, sign.word)
				}
				delete(classes, key)
			}
		}
		if len(classes) != 0 {
			t.Fatalf("%s: the SAVE has no record of %v", name, classes)
		}
		if rows := f.live.world.SavedCommands(); !slices.ContainsFunc(rows, func(r sim.SavedCommand) bool { return r.Body }) {
			t.Fatalf("%s: the World holds no body's command", name)
		}
	}
}
