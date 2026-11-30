package mapedit_test

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
)

// A second-game Shop gets one type-11b entry named by its identity; the entry
// takes its category words and reads back after a save, between the 11a and
// 11c entries the map already holds.
func TestSecondShopGetsAStockEntryThatSavesAndReadsBack(t *testing.T) {
	e, _ := secondOpen(t, secondPlacedMap())
	i, err := e.AddStock(mapedit.KindStructure, 0)
	if err != nil || i != 0 {
		t.Fatalf("AddStock = %d, %v", i, err)
	}
	if _, err := e.AddStock(mapedit.KindStructure, 0); err == nil {
		t.Fatal("a second entry for one Shop was added")
	}
	if _, err := e.AddStock(mapedit.KindUnit, 0); err == nil {
		t.Fatal("a unit took a stock in the second format")
	}
	if err := e.SetField(mapedit.KindShopStock, 0, "maxprice2", 4000); err != nil {
		t.Fatal(err)
	}
	if err := e.SetField(mapedit.KindShopStock, 0, "shop", 9); err == nil {
		t.Fatal("the Shop id of an entry was set")
	}
	m := secondReload(t, e)
	stocks, ok := m.ShopStocks()
	if !ok || len(stocks) != 1 || stocks[0].ID != 1 || stocks[0].Categories[1].MaxPrice != 4000 {
		t.Fatalf("stocks after save: %+v, %v", stocks, ok)
	}
	if m.Meta.Count11 != [3]uint32{1, 1, 1} {
		t.Fatalf("type-11 counts %v", m.Meta.Count11)
	}
	if acts, ok := m.StructureActions(); !ok || len(acts) != 1 || acts[0].Position != 9 {
		t.Fatalf("the 11c entry moved: %+v", acts)
	}
	if err := e.Delete(mapedit.KindStructure, 0); err != nil {
		t.Fatal(err)
	}
	if m := secondReload(t, e); m.Meta.Count11 != [3]uint32{0, 0, 0} {
		t.Fatalf("the Shop's entries stayed: %v", m.Meta.Count11)
	}
}

// A structure the map does not hold takes no entry and leaves the bytes alone.
func TestSecondStockOfAMissingStructureChangesNothing(t *testing.T) {
	raw := secondPlacedMap()
	e, _ := secondOpen(t, raw)
	if _, err := e.AddStock(mapedit.KindStructure, 5); err == nil || e.CanUndo() {
		t.Fatalf("a missing structure took a stock: %v", err)
	}
	if got, ok := alm.SecondFormat, e.Format() == alm.SecondFormat; !ok || got != alm.SecondFormat {
		t.Fatal("format changed")
	}
}
