package game

import (
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// placesEnter enters source of f's map list with the stored character file and
// a second hero made of him, each at his cell when cells names it.
func placesEnter(t *testing.T, f *FrontEnd, app *ui.App, dir, file, source string, cells ...mapload.Cell) (*mapSession, []sim.EntityID) {
	t.Helper()
	row := filesOf(f.Archives.Game()).characters
	s, err := f.newMapSession(sessionFile{store: CharacterStore{Dir: dir}, row: row, name: file}, source)
	if err != nil {
		t.Fatal(err)
	}
	second := mapload.CloneParty(s.party)[0]
	second.ID, second.Name = "second", "Second"
	s.party = append(s.party[:1:1], second)
	for i, c := range cells {
		s.party[i].Saved = &mapload.Saved{Cell: c, HP: 500, MaxHP: 500, HealthRegenPeriod: 100, ManaRegenPeriod: 50}
	}
	open, err := f.sessionOpener(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if ids := f.live.mission.ids; len(ids) != 2 {
		t.Fatalf("the map holds heroes %v, want two", ids)
	}
	return s, f.live.mission.ids
}

func placesStep(t *testing.T, app *ui.App, what string, done func() bool) {
	t.Helper()
	for range 4000 {
		if done() {
			return
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("no %s", what)
}

// placesPack is id's pack in the world, checked against the open page's when
// the page shows him.
func placesPack(t *testing.T, f *FrontEnd, id sim.EntityID) []uint16 {
	t.Helper()
	codes, _ := missionShopPack(f, id)
	if s := f.townUI; s.MissionShopOpen() && s.visit.shown() == id {
		var page []uint16
		for _, u := range *s.shopBag() {
			page = append(page, u.Code)
		}
		var world []uint16
		stacks, _ := f.live.world.CarriedStacks(id)
		for _, st := range stacks {
			for range st.Count {
				world = append(world, st.Code)
			}
		}
		if !slices.Equal(page, world) {
			t.Fatalf("the page shows the pack %x, the world holds %x", page, world)
		}
	}
	return codes
}

// placesShop opens the Shop page of c's map for the first of two heroes at
// cells, who carries a weapon of each of codes, with stock on its first shelf.
func placesShop(t *testing.T, c sessionCase, stock ShopItem, codes []uint16, cells ...mapload.Cell) (*FrontEnd, *ui.App, []sim.EntityID) {
	t.Helper()
	f, app, stored := sessionApp(t, c)
	f.townUI = f.TownScreen().(*townScreen)
	app.SetTown(f.townUI)
	_, ids := placesEnter(t, f, app, filepath.Dir(stored), c.file, c.mapAt, cells...)
	mw, s, a := f.live, f.townUI, ids[0]
	for _, code := range codes {
		if !mw.world.CheatAddItem(a, sim.StackItem(sim.ItemInstance{Code: code, Kind: 2, Price: 40}, 1)) {
			t.Fatal("the pack fixture was refused")
		}
	}
	if !mw.world.CheatAddGold(sessionSeat, 1000) {
		t.Fatal("the purse fixture was refused")
	}
	mw.useStructure(uint32(a), uint32(mw.world.Structures()[0].ID))
	placesStep(t, app, "Shop page", s.MissionShopOpen)
	placesStock(s, stock)
	return f, app, ids
}

// placesStock makes stock the only goods of the open Shop page's first shelf.
func placesStock(s *townScreen, stock ShopItem, others ...*sim.World) {
	s.deal().tables.Weapons = secondShopTestCollection{1: {0, 0, 0, 0, 1}, 2: {0, 0, 0, 0, 1}}
	stockPage(s, [shopShelfCount][]ShopItem{{stock}}, others...)
	s.click(ui.ShopControlShelfPick, 0)
}

// The unit the page shows buys, sells and takes from the table for himself
// while he stands near the Shop, and the page's pack keeps the world's order.
func TestMapShopTradesForTheUnitThePageShows(t *testing.T) {
	const first, other, stocked = eqMaceCode, eqSwordCode, 0x0e00 | 70
	for _, c := range visitCases() {
		for _, near := range []bool{true, false} {
			t.Run(c.name+map[bool]string{true: "/near", false: "/far"}[near], func(t *testing.T) {
				cells := []mapload.Cell{{X: 24, Y: 24}, {X: 22, Y: 22}}
				if !near {
					cells[1] = mapload.Cell{X: 40, Y: 40}
				}
				f, app, ids := placesShop(t, c, ShopItem{Code: stocked, Price: 83, Count: 4}, []uint16{first, other}, cells...)
				mw, s, a, b := f.live, f.townUI, ids[0], ids[1]
				deal := s.deal()
				buy := func() {
					s.ShopClick(ui.ShopControl{Kind: ui.ShopControlShelfCell, Index: 0})
					s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 1})
				}
				aHeld, bHeld := placesPack(t, f, a), placesPack(t, f, b)
				at := slices.Index(aHeld, first)
				// Taken back off the table, the stack stands where the page puts
				// it in the world too.
				offer(s, s.packCell(at))
				if len(deal.Table()) != 1 {
					t.Fatalf("nothing went on the table from cell %d of %x", at, aHeld)
				}
				s.click(ui.ShopControlTableCell, 0)
				moved := append(slices.Delete(slices.Clone(aHeld), at, at+1), first)
				if got := placesPack(t, f, a); slices.Equal(moved, aHeld) || !slices.Equal(got, moved) {
					t.Fatalf("a stack taken back left the pack %x of %x, want %x", got, aHeld, moved)
				}
				buy()
				purse := mw.world.Purse(sessionSeat)
				if got := placesPack(t, f, a); !slices.Contains(got, stocked) || purse == 1000+c.purse {
					t.Fatalf("the first hero bought into %x, purse %d", got, purse)
				}
				offer(s, s.packCell(slices.Index(placesPackCodes(s), first)))
				s.click(ui.ShopControlPickerNext, 0)
				if s.visit.shown() != b || len(deal.Table()) != 1 {
					t.Fatalf("the picker shows %d, table %v", s.visit.shown(), deal.Table())
				}
				s.click(ui.ShopControlTableCell, 0)
				buy()
				gotA, gotB, left := placesPack(t, f, a), placesPack(t, f, b), mw.world.Purse(sessionSeat)
				if near != slices.Contains(gotB, uint16(stocked)) || near != slices.Contains(gotB, uint16(first)) || near == slices.Contains(gotA, uint16(first)) || near != (left < purse) {
					t.Fatalf("near %v: the first hero holds %x, the second %x (had %x), purse %d of %d", near, gotA, gotB, bHeld, left, purse)
				}
				sessionKey(t, app, "escape")
				placesStep(t, app, "map", func() bool { e := returnHeroEntity(t, f, a); return !e.OffMap })
				// What still lay on the table is back in its unit's pack.
				slices.Sort(gotA)
				if endA, endB := slices.Sorted(slices.Values(placesPack(t, f, a))), placesPack(t, f, b); !slices.Equal(endA, gotA) || !slices.Equal(endB, gotB) || mw.world.Purse(sessionSeat) != left {
					t.Fatalf("after the page %x and %x, purse %d; want %x and %x, %d", endA, endB, mw.world.Purse(sessionSeat), gotA, gotB, left)
				}
				// The unit shown last is selected, and the page the other opens
				// shows the first again (TOWN-827).
				if got := mw.view.SelectedUnits(); !slices.Equal(got, []uint32{uint32(b)}) {
					t.Fatalf("after the page %v are selected, want %d", got, b)
				}
				if near {
					mw.useStructure(uint32(b), uint32(mw.world.Structures()[0].ID))
					placesStep(t, app, "Shop page of the other", s.MissionShopOpen)
					if s.visit.hero != b || s.visit.shown() != a {
						t.Fatalf("%d came in and the page shows %d, want %d", s.visit.hero, s.visit.shown(), a)
					}
				}
			})
		}
		t.Run(c.name+"/net", func(t *testing.T) {
			placesNet(t, c, first, other, ShopItem{Code: stocked, Price: 83, Count: 4})
		})
	}
}

// placesNet runs the page in a network session, whose world answers a gesture
// some turns later: a gesture made before the answer counts on those before it,
// and a refused one leaves the goods, the packs and the purse whole.
func placesNet(t *testing.T, c sessionCase, first, other uint16, stock ShopItem) {
	f, _, ids := placesShop(t, c, stock, []uint16{first, other}, mapload.Cell{X: 24, Y: 24}, mapload.Cell{X: 22, Y: 22})
	mw, s, a, b := f.live, f.townUI, ids[0], ids[1]
	sword := sim.ItemInstance{Code: other, Kind: 2, Price: 40}
	if !mw.world.WearCarried(b, []sim.ItemStack{sim.StackItem(sword, 1)}, []sim.WearStep{{Item: sword, Slot: 1}}) {
		t.Fatal("the second hero's weapon was refused")
	}
	if err := mw.attachLockstep(sessionSeat, NewLoopbackTransport([]uint32{sessionSeat}).Endpoint(sessionSeat)); err != nil {
		t.Fatal(err)
	}
	turns := func(n int) {
		t.Helper()
		for range n {
			if ticks, _ := mw.tryLockstepTurn(); ticks == 0 {
				t.Fatal("no turn ran")
			}
			mw.refreshPlayerPages()
		}
	}
	count := func(id sim.EntityID, code uint16) (n int) {
		held, _ := missionShopPack(f, id)
		worn, _ := mw.world.Equipped(id)
		for _, h := range append(slices.Clone(held), worn[:]...) {
			if h == code {
				n++
			}
		}
		return n
	}
	// check settles what is in flight and compares the purse, the Shop's goods
	// with those on the table, and how many of each weapon each hero has.
	check := func(what string, purse uint32, goods int32, firsts, others [2]int) {
		t.Helper()
		turns(4)
		left := int32(0)
		for _, it := range s.deal().shelves[0] {
			left += it.Count
		}
		for _, p := range s.deal().Table() {
			if !p.Mine {
				left += p.ShopItem.Count
			}
		}
		gotFirst, gotOther := [2]int{count(a, first), count(b, first)}, [2]int{count(a, other), count(b, other)}
		if mw.world.Purse(sessionSeat) != purse || uint32(s.sess.Town.gold) != purse || left != goods || gotFirst != firsts || gotOther != others || mw.pageFor(sessionSeat).pagePending != 0 {
			t.Fatalf("%s: purse %d, page %d, want %d; goods %d, want %d; weapons %v %v, want %v %v", what,
				mw.world.Purse(sessionSeat), s.sess.Town.gold, purse, left, goods, gotFirst, gotOther, firsts, others)
		}
	}
	pick := func() { s.ShopClick(ui.ShopControl{Kind: ui.ShopControlShelfCell, Index: 0}) }
	pay := func() { s.ShopClick(ui.ShopControl{Kind: ui.ShopControlButton, Index: 1}) }
	put := func() { offer(s, s.packCell(slices.Index(placesPackCodes(s), first))) }
	wear := func() {
		at := slices.IndexFunc(s.deal().Table(), func(p ShopPlace) bool { return p.Mine })
		s.row.settle(func() ui.TownAction { return s.shopEquipFromTable(at) })
	}
	gift := func() {
		if !mw.world.CheatAddGold(sessionSeat, 5) {
			t.Fatal("the gold was refused")
		}
	}
	purse, one, sole := mw.world.Purse(sessionSeat), [2]int{1, 0}, [2]int{1, 1}
	turns(3)

	// A pack move and a purchase right behind it both stand.
	held := placesPack(t, f, a)
	at := slices.Index(held, first)
	put()
	s.click(ui.ShopControlTableCell, 0)
	pick()
	pay()
	if n := mw.pageFor(sessionSeat).pagePending; n != 3 {
		t.Fatalf("%d page commands are in flight, want the move, the thing on the table and the purchase", n)
	}
	price := purse - uint32(s.sess.Town.gold)
	purse -= price
	check("a purchase behind a pack move", purse, 3, one, sole)
	if want, got := append(slices.Delete(slices.Clone(held), at, at+1), first, uint16(stock.Code)), placesPack(t, f, a); price == 0 || !slices.Equal(got, want) {
		t.Fatalf("bought for %d into %x, want %x", price, got, want)
	}

	// The world refuses the second hero's purchase; the picker is pressed
	// before the answer.
	s.click(ui.ShopControlPickerNext, 0)
	pick()
	pay()
	gift()
	purse += 5
	s.click(ui.ShopControlPickerNext, 0)
	check("a refused purchase", purse, 3, one, sole)

	// The first hero's pack changes under the weapon he offered, so the second
	// does not get it, and keeps his own once; the next try gives it to him.
	if s.visit.shown() != a {
		s.click(ui.ShopControlPickerNext, 0)
	}
	put()
	s.click(ui.ShopControlPickerNext, 0)
	stacks, _ := mw.world.CarriedStacks(a)
	mw.pending = append(mw.pending, sim.RearrangeCarried(a, 0, sim.ItemSlot(len(stacks)-1), true))
	wear()
	check("a refused weapon", purse, 3, one, sole)
	wear()
	check("a weapon from the table", purse, 3, [2]int{0, 1}, sole)
	if worn, _ := mw.world.Equipped(b); worn[0] != first {
		t.Fatalf("the second hero wears %x", worn)
	}

	// The shown hero dies: the page goes on with the living one.
	mw.pending = append(mw.pending, sim.Damage(b, 30000))
	turns(4)
	if s.visit.shown() != a || s.visit.heroDead {
		t.Fatalf("the page still shows %d after his death", s.visit.shown())
	}

	// A purchase refused after the page closed gives the Shop its goods back.
	at = slices.IndexFunc(s.deal().Table(), func(p ShopPlace) bool { return !p.Mine })
	if at < 0 {
		pick()
	}
	pay()
	if mw.pageFor(sessionSeat).pagePending == 0 {
		t.Fatal("no purchase was sent")
	}
	gift()
	purse += 5
	structure := s.visit.building.Structure
	// The timer's first refill waits for his leave; without it the goods left
	// over are the deal's.
	if goods, ok := mw.world.ShopStock(structure); ok {
		mw.world.StockShop(structure, goods.Shelves)
	}
	s.CloseMissionShop()
	turns(4)
	left := uint32(0)
	shop, _ := mw.world.ShopStock(structure)
	for _, shelf := range shop.Shelves {
		for _, it := range shelf {
			left += it.Count
		}
	}
	if left != 3 || mw.world.Purse(sessionSeat) != purse {
		t.Fatalf("after the page: %d on the shelves, purse %d, want 3, %d", left, mw.world.Purse(sessionSeat), purse)
	}
}

// placesPackCodes is the codes of the strip's stacks.
func placesPackCodes(s *townScreen) []uint16 {
	var out []uint16
	for _, st := range s.shopPackStacks() {
		out = append(out, st.Code)
	}
	return out
}
