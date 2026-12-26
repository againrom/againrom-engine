package game

import (
	"slices"
	"testing"

	"againrom/pkg/data"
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
	if len(refs) < 2 || refs[len(refs)-1] == 0 || int32(value(&doc.Objects[refs[len(refs)-1]-1], "T1C")) != -1 {
		t.Errorf("bag %v does not end with the quest scroll", refs)
	}
	for i := range doc.Objects {
		if r := &doc.Objects[i]; r.Class == "Player" && value(r, "Participant") == 0 && value(r, "Outcome") != 1 {
			t.Errorf("local Player outcome %d, want 1", value(r, "Outcome"))
		}
	}
}

// Under a bag that fills the capacity the town file and the card hold the
// speed the load leaves, and under a light one the whole speed.
func TestSecondTownSpeedCountsTheWholeBag(t *testing.T) {
	for _, c := range []struct {
		units  int
		slower int32
	}{{1, 0}, {250, 1}} {
		f, _, _ := secondCampaignFixtureFiles(t, false)
		f.Table = secondDollTable()
		hero := mapload.PartyMember{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}
		hero.Hero.Body, hero.Hero.Reaction = 10, 20
		f.Carried = []mapload.PartyMember{hero}
		campaign := secondShopSample()
		campaign.current, campaign.available, campaign.room = partyPlace{2, 1}, []partyPlace{{2, 1}, {1, 10}}, secondTownSquare
		bag := slices.Repeat([]sim.ItemInstance{secondDollAxe}, c.units)
		*campaign.heroBag() = bag
		f.Town.second = campaign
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
		load, _ := savedStructureValue(&doc.Objects[index-1], "U90")
		if capacity := uint32(10*10 + 1); load/capacity != uint32(c.slower) {
			t.Fatalf("%d axes make a load of %d", c.units, load)
		}
		want := data.HumanBaseSpeed(20, false) - c.slower
		if got, err := savedStructureValue(&doc.Objects[index-1], "Speed"); err != nil || int32(got) != want {
			t.Errorf("%d axes: file speed %d %v, want %d", c.units, got, err, want)
		}
		weighed := secondDollAxe.Clone()
		weighed.Weight, weighed.WeightPresent = 1, true
		hero.CarriedItems = slices.Repeat([]sim.ItemInstance{weighed}, c.units)
		if got := partyPanelSubject(hero, f.Table).Speed; int32(got) != want {
			t.Errorf("%d axes: card speed %d, want %d", c.units, got, want)
		}
	}
}
