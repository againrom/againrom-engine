package game

import (
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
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
