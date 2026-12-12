package mapedit_test

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
)

// An Inn's offer entry and a Shop's category price bounds take their values
// through the field path, save, and read back through the readers the game
// uses for the inn sites and the shop stock.
func TestSecondInnOfferAndShopBoundsRoundTrip(t *testing.T) {
	// The map's one structure is a Shop whose identity has an 11a entry
	// (flag 2, item word 3).
	e, _ := secondOpen(t, secondPlacedMap())
	if err := e.SetField(mapedit.KindInnOffer, 0, "classes40", 1); err != nil {
		t.Fatal(err)
	}
	if err := e.SetField(mapedit.KindInnOffer, 0, "item", 3670); err != nil {
		t.Fatal(err)
	}
	if err := e.SetField(mapedit.KindInnOffer, 0, "inn", 9); err == nil {
		t.Fatal("the Inn id of an entry was set")
	}
	if _, err := e.AddStock(mapedit.KindStructure, 0); err != nil {
		t.Fatal(err)
	}
	for key, v := range map[string]int64{"minprice2": 50, "maxprice2": 4000} {
		if err := e.SetField(mapedit.KindShopStock, 0, key, v); err != nil {
			t.Fatal(err)
		}
	}
	m := secondReload(t, e)
	if flags := binary.LittleEndian.Uint32(m.Extension[1][4:]); flags != 0x22 {
		t.Fatalf("inn flags %#x, want 0x22", flags)
	}
	if got := mapload.InnPlacements(m, nil).Sites[0].Word; got != 3670 {
		t.Fatalf("inn site word %d, want 3670", got)
	}
	stocks, ok := m.ShopStocks()
	if !ok || len(stocks) != 1 || stocks[0].Categories[1].MinPrice != 50 || stocks[0].Categories[1].MaxPrice != 4000 {
		t.Fatalf("stocks after save: %+v, %v", stocks, ok)
	}

	// An Inn structure takes an 11a entry from the same stock call.
	e, _ = secondOpen(t, secondPlacedMap())
	if err := e.SetField(mapedit.KindStructure, 0, "kind", 0x43); err != nil {
		t.Fatal(err)
	}
	if err := e.Delete(mapedit.KindInnOffer, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddStock(mapedit.KindStructure, 0); err != nil {
		t.Fatal(err)
	}
	if err := e.SetField(mapedit.KindInnOffer, 0, "itemoffer", 1); err != nil {
		t.Fatal(err)
	}
	if err := e.SetField(mapedit.KindInnOffer, 0, "item", 3665); err != nil {
		t.Fatal(err)
	}
	m = secondReload(t, e)
	if got := mapload.InnPlacements(m, nil).Sites[0].Word; got != 3665 {
		t.Fatalf("new inn site word %d, want 3665", got)
	}
}
