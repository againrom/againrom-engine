package game

import (
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// missionShopFront is a first-game campaign front whose mission 10 holds one
// structure of class kind at cell 58/100, beside a party of one. The town has
// arrived with 777 gold and a shop whose one shelf holds two units of 0xe05
// at 5 each.
func missionShopFront(t *testing.T, kind uint32) *FrontEnd {
	t.Helper()
	m := synth.ALM(synth.ALMOptions{Width: 128, Height: 128,
		Units:   []synth.ALMUnit{{X: 0x0280, Y: 0x01c0}, {X: 0x0500, Y: 0x0080}},
		Objects: []synth.ALMObject{{X: 58 << 8, Y: 100 << 8, Kind: kind, Field0C: 1}}})
	f := poolFixtureFrontMap(t, m)
	f.Table = actorRegistryTable()
	units := f.Table.Units.(dbCollection)
	f.Table.Units = dbCollection{units[1], units[1]}
	f.Humans = fourBaseHumans()
	f.Table.Humans = append(fourBaseHumans(), dbEntry{name: "actor runtime", params: humansParams(50, 0, 5)})
	f.Campaign = resolved(Campaign{Main: []int{10}, Offered: []int{10}, Chapters: map[int]Chapter{10: {Mission: 10}}}, nil)
	buildings := make(dbCollection, 36)
	buildings[kind] = dbEntry{name: "structure", params: []int32{2, 2, 0, 100, 0xF, 0xF}}
	f.Table.Buildings = buildings
	f.Town = NewTown(f.Campaign.Value())
	f.Town.Arrive()
	f.Town.gold = 777
	f.Shop = NewShop(1000)
	stock := ShopItem{Code: 0xe05, Price: 5, Count: 2}
	f.Shop.shelves[shopShelfForItem(stock, f.Table)] = []ShopItem{stock}
	return f
}

// drawsAgain makes every later draw of shop's stock the goods it holds now, so
// a fixture's shelves outlive the entry's and the timer's refill.
func drawsAgain(shop *Shop) {
	row, held := *shop.profile(), cloneShopMutation(shop)
	row.fill = func(*Shop, *mapload.Table, shopDrawSource) [shopShelfCount][]ShopItem {
		return cloneShopMutation(held).shelves
	}
	shop.policy = &row
}

// stockPage puts goods on the shelves of the open Shop page and of its Shop in
// the World, and in the other worlds of its session.
func stockPage(s *townScreen, goods [shopShelfCount][]ShopItem, others ...*sim.World) {
	var drawn Shop
	drawn.shelves = goods
	shelves := drawn.worldShelves()
	for _, w := range append(others, s.visit.live.world) {
		w.StockShop(s.visit.building.Structure, shelves)
	}
	if !s.shownRoom() {
		s.shop.shown = nil
	}
	s.deal().shelveWorld(shelves)
	s.openStockedShopShelf()
}

// missionShop is one opened fixture mission: the hero, and his pack and purse
// as they stood when he used the structure.
type missionShop struct {
	app   *ui.App
	hero  sim.EntityID
	pack  []uint16
	purse uint32
}

// missionShopOpened is missionShopUsed on a session map, where the use of a
// Shop opens its page.
func missionShopOpened(t *testing.T, f *FrontEnd, extra ...sim.ItemStack) missionShop {
	t.Helper()
	return missionShopUsed(t, f, true, extra...)
}

// missionShopUsed opens mission 10, puts one 0xe03 priced 9 in the hero's
// pack and 50 gold in his purse, has him use the structure, and steps until
// the use has ended or the town screen shows. On a session the map takes a
// session map's building rule and the open Shop holds the fixture's shelf.
func missionShopUsed(t *testing.T, f *FrontEnd, session bool, extra ...sim.ItemStack) missionShop {
	t.Helper()
	app := f.App("mission shop")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	hero := f.live.mission.ids[0]
	if session {
		f.live.mission.buildings.visits = true
		f.live.world.SetBuildingVisits(true, f.live.mission.ids)
	}
	e, _ := f.live.world.Entity(hero)
	sold := sim.PlainItem(0xe03)
	sold.Price = 9
	if !f.live.world.CheatAddItem(hero, sim.StackItem(sold, 1)) || !f.live.world.CheatAddGold(uint32(e.Owner), 50) {
		t.Fatal("pack fixture refused")
	}
	for _, stack := range extra {
		if !f.live.world.CheatAddItem(hero, stack) {
			t.Fatal("extra pack fixture refused")
		}
	}
	pack, purse := missionShopPack(f, hero)
	f.live.useStructure(uint32(hero), 0)
	seen, after := false, 0
	for step := 0; step < 600 && app.Screen() == ui.ScreenMap && after < 4; step++ {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		if len(f.live.world.StructureUses()) != 0 {
			seen = true
		} else if seen {
			after++
		}
	}
	if !seen {
		t.Fatal("the use never started")
	}
	if session && f.townUI != nil && f.townUI.MissionShopOpen() && f.townUI.visit.building.Class == sim.VisitShop {
		stockPage(f.townUI, f.Shop.shelves)
	}
	return missionShop{app: app, hero: hero, pack: pack, purse: purse}
}

func missionShopPack(f *FrontEnd, hero sim.EntityID) ([]uint16, uint32) {
	codes, _ := f.live.world.Carried(hero)
	e, _ := f.live.world.Entity(hero)
	return codes, f.live.world.Purse(uint32(e.Owner))
}

// missionShopBuy puts the shelf's first unit on the table and buys it.
func missionShopBuy(s *townScreen) {
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlShelfCell, Index: 0})
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 1})
}

// A ware another customer bought out leaves its place empty, and nothing can be
// taken there (SHOP-463).
func TestMissionShopKeepsThePlaceOfASoldOutWare(t *testing.T) {
	f := missionShopFront(t, 35)
	missionShopOpened(t, f)
	s := f.townUI
	k := shopShelfForItem(ShopItem{Code: 0xe05}, f.Table)
	var goods [shopShelfCount][]ShopItem
	goods[k] = []ShopItem{{Code: 0xe05, Price: 5, Count: 2}, {Code: 0xe03, Price: 9, Count: 1}}
	stockPage(s, goods)
	var left Shop
	left.shelves[k] = goods[k][1:]
	f.live.world.StockShop(s.visit.building.Structure, left.worldShelves())
	s.visit.refreshGoods(s)

	shelf := s.deal().Shelf(k)
	at := slices.IndexFunc(shelf, func(i ShopItem) bool { return i.Code == 0xe05 })
	if len(shelf) != 2 || at < 0 || shelf[at].Count != 0 || shelf[1-at].Count != 1 {
		t.Fatalf("the shelf shows %+v, want the sold-out ware's empty place beside the other", shelf)
	}
	if !s.ShopScreen().Shelf[at].Emptied || s.deal().TakeFromShelf(k, at, 1) {
		t.Fatal("the empty place shows or gives a thing")
	}
}

// On a session map a Shop use opens the town's Shop page over the map; buy and
// sell act on the hero's pack and purse; the map's clock stands while the page
// shows; Escape returns to the map, whose clock runs again, and the
// town's own shop and gold are as they were.
func TestMissionShopUseOpensTheShopPageAndTradesWithTheHero(t *testing.T) {
	f := missionShopFront(t, 35)
	townGold := f.Town.gold
	m := missionShopOpened(t, f)
	s := f.townUI
	if m.app.Screen() != ui.ScreenTown || !s.MissionShopOpen() || !s.AtTownShop() {
		t.Fatalf("screen %v open %v at shop %v, want the Shop page over the mission", m.app.Screen(), s.MissionShopOpen(), s.AtTownShop())
	}
	if s.sess == &f.CampaignSession || s.sess.Town.Gold() != int(m.purse) || len(s.sess.Carried) != 1 || s.sess.Town.Open() {
		t.Fatalf("the visit's session: gold %d party %d open %v", s.sess.Town.Gold(), len(s.sess.Carried), s.sess.Town.Open())
	}
	tick := f.live.world.Tick()
	for range 8 {
		if err := m.app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if f.live.world.Tick() != tick || m.app.Screen() != ui.ScreenTown {
		t.Fatalf("the clock moved %d -> %d under the Shop page", tick, f.live.world.Tick())
	}
	missionShopBuy(s)
	codes, purse := missionShopPack(f, m.hero)
	if want := append(slices.Clone(m.pack), 0xe05); !slices.Equal(codes, want) || purse != m.purse-5 || s.sess.Town.Gold() != int(purse) {
		t.Fatalf("after the buy: pack %x purse %d page gold %d", codes, purse, s.sess.Town.Gold())
	}
	sell := slices.Index(s.shopPackItems(), 0xe03)
	offer(s, s.packCell(sell))
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 2})
	sold := slices.DeleteFunc(append(slices.Clone(m.pack), 0xe05), func(c uint16) bool { return c == 0xe03 })
	codes, after := missionShopPack(f, m.hero)
	if !slices.Equal(codes, sold) || after <= purse || int(after) != s.sess.Town.Gold() {
		t.Fatalf("after the sale: pack %x purse %d page gold %d", codes, after, s.sess.Town.Gold())
	}
	if shelf := f.Shop.Shelf(shopShelfForItem(ShopItem{Code: 0xe05}, f.Table)); f.Town.gold != townGold || len(shelf) != 1 || shelf[0].Count != 2 {
		t.Fatal("the visit traded with the town's own shop or gold")
	}
	if err := m.app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if m.app.Screen() != ui.ScreenMap || s.MissionShopOpen() || s.sess != &f.CampaignSession {
		t.Fatalf("Escape left screen %v open %v", m.app.Screen(), s.MissionShopOpen())
	}
	for range 4 {
		if err := m.app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if f.live.world.Tick() == tick {
		t.Fatal("the mission clock did not run again after the Shop page closed")
	}
	if got, _ := missionShopPack(f, m.hero); !slices.Equal(got, sold) {
		t.Fatalf("Exit changed the pack to %x", got)
	}
}

// A mage who reads a book from his pack in the mission's Shop keeps the spell
// in the world after he leaves, and the book is gone from his pack.
func TestMissionShopBookReadStaysLearnedAfterLeaving(t *testing.T) {
	f := missionShopFront(t, 35)
	f.Carried = MissionPartyAs(true, nil, f.Bodies, f.Table)
	potion := sim.ItemInstance{Code: 0x0e04, Kind: 3, Effects: []sim.ItemEffect{{Kind: 2, Operand: 5}}}
	m := missionShopOpened(t, f, sim.StackItem(gameSpellBook(26), 1), sim.StackItem(potion, 1))
	s := f.townUI
	before, _ := f.live.world.Entity(m.hero)
	cell := slices.Index(s.shopPackItems(), gameSpellBook(26).Code)
	if cell < 0 {
		t.Fatalf("the page's pack %x shows no book", s.shopPackItems())
	}
	s.row.settle(func() ui.TownAction { return s.shopEquipFromPack(s.packCell(cell)) })
	// Drink through the page. Its temporary town cannot use this potion with
	// the fixture table, but the live mission can settle the whole deal in one step.
	cell = slices.Index(s.shopPackItems(), potion.Code)
	if cell < 0 {
		t.Fatal("missing potion")
	}
	s.row.settle(func() ui.TownAction { return s.shopEquipFromPack(s.packCell(cell)) })
	if err := m.app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	e, _ := f.live.world.Entity(m.hero)
	if e.KnownSpells != uint32(1)<<26 {
		t.Fatalf("after leaving the Shop the hero knows %#x, want Teleport", e.KnownSpells)
	}
	if items, _ := f.live.world.CarriedItems(m.hero); slices.ContainsFunc(items, func(i sim.ItemInstance) bool { return i.Code == gameSpellBook(26).Code || i.Code == potion.Code }) {
		t.Fatal("the book or potion is still in the pack")
	}
	if after := e.SourceNow().Stats; after == before.SourceNow().Stats && e.PotionStats == before.PotionStats {
		t.Fatalf("the potion drunk in the Shop left the hero's stats at %v", after)
	}
}

// The page's Exit button closes it as Escape does.
func TestMissionShopExitButtonReturnsToTheMap(t *testing.T) {
	f := missionShopFront(t, 34)
	m := missionShopOpened(t, f)
	s := f.townUI
	if !s.MissionShopOpen() {
		t.Fatal("Shop 1 did not open the page")
	}
	s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 3})
	if err := m.app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if m.app.Screen() != ui.ScreenMap || s.MissionShopOpen() {
		t.Fatalf("Exit left screen %v open %v", m.app.Screen(), s.MissionShopOpen())
	}
}

// The pack strip has one place for the mission and for the page of a map Shop:
// it goes there and comes back (INV-026, R2-ENGINE-6080).
func TestThePackStripKeepsItsPlaceInAMapShop(t *testing.T) {
	f := missionShopFront(t, 34)
	var extra []sim.ItemStack
	for i := range 40 { // more than the strip of the wide window shows at once
		extra = append(extra, sim.StackItem(sim.PlainItem(uint16(0x0e04+i)), 1))
	}
	m := missionShopOpened(t, f, extra...)
	s, view := f.townUI, f.live.view
	leave := func() {
		s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 3})
		if err := m.app.HeadlessStep(); err != nil || s.MissionShopOpen() {
			t.Fatalf("Exit left the page open: %v", err)
		}
	}
	s.ShopScroll(ui.ShopWheelPack, 2)
	leave()
	if got := view.PackScrollBase(uint32(m.hero)); got != 2 {
		t.Fatalf("after the Shop the mission's strip starts at %d, want 2", got)
	}
	view.SetPackScroll(uint32(m.hero), 4)
	f.live.shop.waiting = true
	if !s.OpenMissionShop() || s.packBase != 4 {
		t.Fatalf("the Shop's strip starts at %d, want the mission's 4", s.packBase)
	}
	leave()
}

// A structure use of a class that is not a Shop opens no page.
func TestMissionNonShopStructureUseOpensNoPage(t *testing.T) {
	f := missionShopFront(t, 28)
	m := missionShopOpened(t, f)
	if m.app.Screen() != ui.ScreenMap || f.townUI.MissionShopOpen() || f.live.shop.waiting {
		t.Fatalf("class 28 use: screen %v open %v", m.app.Screen(), f.townUI.MissionShopOpen())
	}
}
