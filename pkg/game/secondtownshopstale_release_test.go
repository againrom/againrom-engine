package game

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestReleaseSecondTownDruidStaleStockSave writes a SAV between the druid inn
// conversation and the next entry to the shop: the SAV carries no stock, and
// a separate process that LOADs it draws the stock anew at LOAD, before the
// shop is entered, with a fourth category with goods (DIV-3045).
func TestReleaseSecondTownDruidStaleStockSave(t *testing.T) {
	secondGameRoot(t)
	if path := os.Getenv("AGAINROM_SECOND_STALE_INPUT"); path != "" {
		f, app := secondTownCold(t, filepath.Dir(path), filepath.Base(path))
		c := f.Town.second
		if c.shop.filled != 3 || c.room == secondTownShop || c.bank[770] != 2 {
			t.Fatalf("cold LOAD: filled %d, room %d, slot 770 %d", c.shop.filled, c.room, c.bank[770])
		}
		secondShopClassFour(t, c)
		drawn := secondShopUndone(c.shop)
		secondShopEnter(t, f, app, f.TownScreen().(*townScreen))
		if !reflect.DeepEqual(drawn, c.shop.stock()) {
			t.Fatal("the entry after LOAD drew the stock again")
		}
		t.Logf("fresh-process LOAD: fourth category %d entries", len(c.shop.shelves[3]))
		return
	}
	f, app, s, _ := secondShopLaterTown(t, 3)
	c := f.Town.second
	c.bank[770] = 1
	secondShopEnter(t, f, app, s)
	if len(c.shop.shelves[3]) != 0 || c.shop.filled != 3 {
		t.Fatalf("before the conversation: fourth category %d entries, filled %d", len(c.shop.shelves[3]), c.shop.filled)
	}
	if err := app.HeadlessKey("escape"); err != nil || c.room != secondTownSquare {
		t.Fatal("escape", err)
	}
	c.talkTo(innOffer{kind: 0, npc: 675, topic: 78})
	dir := secondMissionSaveDirectory(t)
	secondTownNamedSave(t, f, app, dir, "Stale")
	runSpellWitnessChild(t, filepath.Join(dir, secondSaveFile(t, dir, "Stale")), "AGAINROM_SECOND_STALE_INPUT")
}

// TestReleaseSecondTownKaargDepartureStale: a departure that changes the
// record the stock was drawn from leaves the shelves, for an entry too, and
// the next town arrival draws them anew (R2-ENGINE-471, R2-ENGINE-473).
func TestReleaseSecondTownKaargDepartureStale(t *testing.T) {
	secondGameRoot(t)
	f, app, s, _ := secondShopLaterTown(t, 2)
	c := f.Town.second
	secondShopEnter(t, f, app, s)
	if c.shop.filled != 2 || len(c.shop.shelves[0]) == 0 {
		t.Fatalf("first visit: filled %d", c.shop.filled)
	}
	first := c.shop.shelves
	if err := app.HeadlessKey("escape"); err != nil || c.room != secondTownSquare {
		t.Fatal("escape", err)
	}
	// Loss control: a departure that names no record writes none.
	record := c.shop.nativeRecords()[2]
	c.shop.depart(99)
	if !reflect.DeepEqual(record, c.shop.nativeRecords()[2]) {
		t.Fatal("a departure of no mission changed the record")
	}
	c.current = partyPlace{1, 30}
	c.completeBank(c.bank)
	if reflect.DeepEqual(record, c.shop.nativeRecords()[2]) || c.bank[768] != 40 {
		t.Fatalf("mission 30 departure: record %+v, stage %d", c.shop.nativeRecords()[2], c.bank[768])
	}
	c.current = partyPlace{2, 2}
	secondShopEnter(t, f, app, s)
	if c.shop.filled != 2 || !reflect.DeepEqual(first, c.shop.shelves) {
		t.Fatalf("an entry with goods on the shelves drew again: filled %d", c.shop.filled)
	}
	if err := app.HeadlessKey("escape"); err != nil || c.room != secondTownSquare {
		t.Fatal("escape", err)
	}
	if act := s.enterLocation(secondTown(2)); act.Msg != "" {
		t.Fatal("arrival", act.Msg)
	}
	secondShopEnter(t, f, app, s)
	if c.shop.filled != 2 || len(c.shop.shelves[0]) == 0 || reflect.DeepEqual(first, c.shop.shelves) {
		t.Fatalf("the arrival did not draw again: filled %d", c.shop.filled)
	}
}
