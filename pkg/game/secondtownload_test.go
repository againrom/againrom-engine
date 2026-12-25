package game

import (
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The hero record of a town file counts half the whole bag in its load, holds
// the quest scroll behind the goods, and the town of a won mission holds the
// local Player's outcome.
func TestSecondTownHeroLoadCountsTheWholeBag(t *testing.T) {
	f, _, _ := secondCampaignFixtureFiles(t, false)
	f.Table = secondDollTable()
	scroll := sim.ItemInstance{Code: 0x0e4d, Price: -1}
	hero := mapload.PartyMember{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true,
		CarriedItems: []sim.ItemInstance{scroll}}
	f.Carried = []mapload.PartyMember{hero}
	c := secondShopSample()
	c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}, {1, 10}}, secondTownSquare
	*c.heroBag() = []sim.ItemInstance{secondDollAxe, secondDollStaff, secondDollAxe, secondDollStaff}
	f.Town.second, f.Town.gold = c, 500
	f.Town.won = map[int]bool{10: true}
	s, label, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	index, err := secondTownHeroRecord(doc)
	if err != nil {
		t.Fatal(err)
	}
	value := func(r *sav.DocumentRecordData, name string) uint32 {
		t.Helper()
		v, err := savedStructureValue(r, name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	record := &doc.Objects[index-1]
	own, load, bag := value(record, "U8E"), value(record, "U90"), value(record, "Inventory20")
	if bag < 4 || load != own+bag/2 {
		t.Errorf("load %d with own weight %d and bag %d, want own weight and half the bag", load, own, bag)
	}
	refs, _ := savedObjectRefs(record, "Inventory")
	if len(refs) < 2 || refs[len(refs)-1] == 0 || int32(value(&doc.Objects[refs[len(refs)-1]-1], "F48")) != -1 {
		t.Errorf("bag %v does not end with the quest scroll", refs)
	}
	for i := range doc.Objects {
		if r := &doc.Objects[i]; r.Class == "Player" && value(r, "Participant") == 0 && value(r, "Outcome") != 1 {
			t.Errorf("local Player outcome %d, want 1", value(r, "Outcome"))
		}
	}
}
