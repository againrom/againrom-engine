package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// The second game keeps the bag beside the item objects of its save: an item
// there with a mod's own code, or one that casts by a chance, makes the save
// SAVX, and an item of the original does not.
func TestSecondBagOfAModsItemsIsSAVX(t *testing.T) {
	doc := sav.DocumentData{State: sav.NewSupplement()}
	if err := markDocumentForMods(&doc, modTestSet(150), []mapload.ModItem{{Code: 284, Mod: "m", Key: "glaive"}}, nil, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	cast := func(chance int) []sim.ItemEffect {
		return []sim.ItemEffect{{Kind: shopstock.CastKind, Operand: shopstock.PackCast(shopstock.WithCastChance(1, chance), 40)}}
	}
	for _, c := range []struct {
		item sim.ItemInstance
		want bool
	}{
		{sim.ItemInstance{Code: 260}, false},
		{sim.ItemInstance{Code: 8516, Effects: cast(0)}, false},
		{sim.ItemInstance{Code: 8516, Effects: cast(30)}, true},
		{sim.ItemInstance{Code: 284}, true},
	} {
		bag := &currentSecondCampaign{Party: []currentPartyMember{{Member: &mapload.PartyMember{CarriedItems: []sim.ItemInstance{c.item}}}}}
		if got := bag.bagHoldsOwnItems(doc); got != c.want {
			t.Errorf("a bag with %+v exceeds SAV: %t, want %t", c.item, got, c.want)
		}
	}
}

func TestTownAndCampaignBagUseSAVXForWideItemNumbers(t *testing.T) {
	tab := fixtureItemTable(10, 5, 5)
	pair := testMaterial("m", "Soft Mail", "Common", "Leather", true)
	pair.Numbers = []mod.PairNumber{{Key: "mana", Value: 70000, Line: 9}}
	if err := itemFront(tab).SetModItems(mod.ItemData{Rows: []mod.ItemRow{pair}}); err != nil {
		t.Fatal(err)
	}
	tab.Edition = secondDollTable().Edition
	code := data.ComposeItemCode(1, 7, 0, 1)
	if got := mapload.NewItemCapacity(code, tab); got != 70000 {
		t.Fatalf("new mail capacity %d, want 70000", got)
	}
	mail := sim.ItemInstance{Code: code.Word(), Kind: 1, Price: 10}
	held := secondDollAxe
	held.LoadedWord = held.LoadedWord.WithCapacity(70000)
	f, _, _ := secondCampaignFixtureFiles(t, false)
	f.Table = tab
	f.Carried = []mapload.PartyMember{{ID: "hero", Name: "Aldor", PlayerCharacter: true, StartingHero: true}}
	c := secondShopSample()
	c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}}, secondTownSquare
	f.Town.second, f.Town.gold = c, 500
	for _, tc := range []struct {
		name      string
		pack, bag []sim.ItemInstance
		want      string
	}{
		{"town pack", []sim.ItemInstance{mail}, nil, ".savx"},
		{"bag definition", nil, []sim.ItemInstance{mail}, ".savx"},
		{"bag remaining capacity", nil, []sim.ItemInstance{held}, ".savx"},
		{"ordinary bag", nil, []sim.ItemInstance{secondDollAxe}, ".sav"},
	} {
		f.Carried[0].CarriedItems, *c.heroBag() = tc.pack, tc.bag
		if got := saveExtOf(exportTown(t, f)); got != tc.want {
			t.Errorf("%s saved as %s, want %s", tc.name, got, tc.want)
		}
	}
}
