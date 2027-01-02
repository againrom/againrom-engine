package game

import (
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/ui"
)

// Each LOAD in a second-game town draws the shop stock from a fresh seed, so
// the same save shows other goods; a SAV carries no stock.
func TestSecondGameLoadDrawsFreshStock(t *testing.T) {
	f, _ := sleepTown(2)
	c := &restoreCandidate{town: f.Town}
	var seen []any
	for i := 0; i < 4; i++ {
		f.randomService().Begin(random.Session{Seed: 71})
		secondCampaignRules.arriveLoaded(f, c)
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
	// A loaded town with a pending return home keeps the stock the load drew.
	g := continuityFront(t)
	g.Town.Arrive()
	g.Random = random.NewService(random.Session{Seed: 5})
	g.arriveInTownAs(arrivedByLoad)
	before := g.Shop
	g.restoreWorldMapReturn(&restoreCandidate{worldMapReturn: &SnapshotMapReturn{Mission: 10, Shown: 1}})
	if g.Shop != before {
		t.Fatal("a loaded town's pending return redrew the stock")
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

// A save holds no shop stock: after the same save is loaded again, the goods
// found at home after a mission LOAD, and after a rest in a loaded town, are
// others.
func TestLoadedSaveRestocksFromAFreshSeed(t *testing.T) {
	saved := random.Session{Seed: 71}
	load := func(f *FrontEnd, townOnly bool) {
		f.installCandidate(&restoreCandidate{town: f.Town, carried: f.Carried, townOnly: townOnly,
			randomSession: &saved, activate: func() {}})
	}

	second, _ := sleepTown(2)
	tables, _ := secondShopTables(second.Table)
	var homes []any
	for i := 0; i < 4; i++ {
		load(second, false)
		second.Town.second.refillShop(shopArrival{tables: tables, draw: second.shopDraw(arrivedFromWorldMap)})
		homes = append(homes, second.Town.second.shop.stock())
	}
	if !slices.ContainsFunc(homes[1:], func(s any) bool { return !reflect.DeepEqual(s, homes[0]) }) {
		t.Fatal("the second game came home to the same goods after four loads")
	}

	first := &FrontEnd{CampaignSession: CampaignSession{Town: NewTown(Campaign{})},
		RuntimeServices: RuntimeServices{Random: random.NewService(random.Session{Seed: 5})}}
	home := func() int64 {
		load(first, false)
		first.arriveInTown()
		return first.Shop.drawSeed
	}
	if a, b := home(), home(); a == b {
		t.Fatal("the first game came home to the same seed after two loads", a)
	}

	// A loaded mission abandoned from the menu reaches the town with no
	// economic arrival; each front is equal but for the shared service.
	svc := random.NewService(random.Session{Seed: 5})
	abandon := func() int64 {
		f := continuityFront(t)
		f.Town.Arrive()
		f.Random = svc
		load(f, false)
		f.live = &mapWorld{mission: &missionNotices{resumed: true}}
		if dest, line, _ := f.leaveMission(10, continuityMission(t, 10, 0), ui.NoticeAbandon); dest != ui.NoticeToTown {
			t.Fatalf("abandon: destination %v, message %q", dest, line)
		}
		return f.Shop.drawSeed
	}
	if a, b := abandon(), abandon(); a == b {
		t.Fatal("two loads abandoned to the same shop seed", a)
	}
	rest := func() int64 {
		load(first, true)
		if !first.Shop.restock(restockInput{table: &mapload.Table{}, town: first.Town, draws: runtimeTownDraws{&first.RuntimeServices}}) {
			t.Fatal("the rest drew no stock")
		}
		return first.Shop.drawSeed
	}
	if a, b := rest(), rest(); a == b {
		t.Fatal("a rest after two loads of a town drew from the same seed", a)
	}
}
