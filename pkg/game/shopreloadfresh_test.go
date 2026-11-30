package game

import (
	"reflect"
	"testing"

	"againrom/pkg/random"
)

// Each LOAD in a second-game town draws the shop stock from a fresh seed, so
// the same save shows other goods; a SAV carries no stock.
func TestSecondGameLoadDrawsFreshStock(t *testing.T) {
	f, _ := sleepTown(2)
	c := &restoreCandidate{town: f.Town}
	var seen []any
	for i := 0; i < 4; i++ {
		f.randomService().Begin(random.Session{Seed: 71})
		secondCampaignRules{}.arriveLoaded(f, c)
		seen = append(seen, f.Town.second.shop.stock())
	}
	distinct := false
	for _, s := range seen[1:] {
		distinct = distinct || !reflect.DeepEqual(s, seen[0])
	}
	if !distinct {
		t.Fatal("four loads of the same save drew the same stock")
	}
}

// A load of the first game's town seeds the shop from the random service, not
// from the campaign state, and each load takes another seed.
func TestFirstGameLoadDrawsFreshSeed(t *testing.T) {
	f := &FrontEnd{CampaignSession: CampaignSession{Town: NewTown(Campaign{})},
		RuntimeServices: RuntimeServices{Random: random.NewService(random.Session{Seed: 5})}}
	f.arriveInTownAs(arrivedByLoad)
	a := f.Shop.drawSeed
	f.arriveInTownAs(arrivedByLoad)
	b := f.Shop.drawSeed
	f.arriveInTownAs(arrivedFromMap)
	c := f.Shop.drawSeed
	if a == b {
		t.Fatal("two loads seeded the shop alike", a)
	}
	f.arriveInTownAs(arrivedFromMap)
	if f.Shop.drawSeed != c {
		t.Fatal("a town arrival that is not a load changed its seed")
	}
	if want := shopSeed(f.Town.Chapter(), f.Town.finishedCount(), f.Shop.Ceiling()); c != want {
		t.Fatal("a town arrival that is not a load left the campaign seed", c, want)
	}
}

// A second-game arrival that is not a load keeps drawing on the shop stock
// stream: the same session gives the same goods.
func TestSecondGameArrivalStillDrawsTheStockStream(t *testing.T) {
	f, _ := sleepTown(2)
	control, _ := sleepTown(2)
	tables, _ := secondShopTables(f.Table)
	for _, g := range []*FrontEnd{f, control} {
		g.Town.second.refillShop(shopArrival{tables: tables, draw: g.shopDraw(arrivedFromWorldMap)})
	}
	if !reflect.DeepEqual(f.Town.second.shop.stock(), control.Town.second.shop.stock()) {
		t.Fatal("equal sessions drew different arrival stock")
	}
	sameStockStream(t, f, control)
}
