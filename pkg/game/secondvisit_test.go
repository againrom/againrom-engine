package game

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/formats/alm"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

var secondVisitTowns = []struct {
	name       string
	shop, inn  uint32
	town       int
	innOffered int
}{
	{"town", 34, 67, 1, 207},
	{"Kaarg", 93, 100, 2, 207},
	{"Druid", 107, 113, 3, 207},
}

func TestSessionSecondShopOpensTheKindsTownPage(t *testing.T) {
	for _, tc := range secondVisitTowns {
		t.Run(tc.name, func(t *testing.T) {
			v := visitEnter(t, visitCasesOf(tc.shop)[1])
			s, c := v.f.townUI, v.f.townUI.state()
			if !s.MissionShopOpen() || s.roomName() != "shop" || c.current.id != tc.town {
				t.Fatalf("page open %v room %q town %d, want the shop of town %d", s.MissionShopOpen(), s.roomName(), c.current.id, tc.town)
			}
			deal := s.deal()
			stocked := 0
			for _, shelf := range deal.shelves {
				stocked += len(shelf)
			}
			if deal.location != tc.town || deal.filled != tc.town || *deal.records[tc.town] != secondshop.NewGameRecords[tc.town] {
				t.Fatalf("stock for town %d filled %d from record %+v", deal.location, deal.filled, *deal.records[tc.town])
			}
			if tc.town < 3 && stocked == 0 {
				t.Fatalf("the shop of town %d holds nothing", tc.town)
			}
			if page := s.ShopScreen(); page.Chosen != 0 || len(deal.shelves[0]) > 0 && page.Shelf[0].Count == 0 {
				t.Fatalf("the entry lists shelf %d", page.Chosen)
			}
			if e := v.leave(t); e.X != v.cell.X || e.Y != v.cell.Y {
				t.Fatalf("left at %d,%d, want his own cell %v", e.X, e.Y, v.cell)
			}
		})
	}
	t.Run("11b record", func(t *testing.T) {
		stock := alm.ShopStock{
			ID: alm.ShopStockID(7),
			Categories: [alm.ShopStockCategories]alm.ShopCategory{
				{Mask: 0x04000000, MinPrice: 0, MaxPrice: 500, Draws: 20, Quantity: 2},
				{Mask: 0x04000000, MinPrice: 5000, MaxPrice: 19200, Draws: 20, Quantity: 1},
			},
		}
		duplicate := alm.ShopStock{
			ID: alm.ShopStockID(7),
			Categories: [alm.ShopStockCategories]alm.ShopCategory{
				{Mask: 0x04000000, MinPrice: 0, MaxPrice: 30000, Draws: 20, Quantity: 1},
			},
		}
		c := visitCasesOf(34)[1]
		c.mapB = func(t *testing.T) []byte {
			return secondMissionMapOf(128, 128, secondMissionContent{
				gate:       2,
				level:      1,
				objects:    []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 34, Field0C: 1, Field12: 7}},
				shopStocks: []alm.ShopStock{stock, duplicate},
			})
		}
		front := c.front
		c.front = func(t *testing.T) *FrontEnd {
			f := front(t)
			items := sleepCollection{secondShopTestCollection{
				6: {400}, 35: {400},
				7: {1200}, 36: {1200},
				8: {10000}, 37: {10000},
				9: {25000}, 38: {25000},
				69: {10}, 70: {10}, 71: {10}, 72: {10}, 73: {10}, 74: {10},
			}, 128}
			spells := sleepCollection{secondShopTestCollection{}, 16}
			for spell, price := range map[int]int32{1: 1000, 2: 300, 3: 25000} {
				row := make([]int32, 22)
				row[21] = price
				spells.secondShopTestCollection[spell] = row
			}
			f.Table.MagicItems, f.Table.Magic, f.Table.Spells = items, items, spells
			return f
		}
		v := visitEnter(t, c)
		s := v.f.townUI
		if !s.MissionShopOpen() || s.roomName() != "shop" {
			t.Fatalf("page open %v room %q, want shop", s.MissionShopOpen(), s.roomName())
		}
		deal := s.deal()
		want := secondshop.Record{
			{Min: 0, Max: 500, Draws: 20, Bound: 2, Mask: 0x04000000},
			{Min: 5000, Max: 19200, Draws: 20, Bound: 1, Mask: 0x04000000},
		}
		if deal.location != 1 || deal.filled != 1 || *deal.records[1] != want {
			t.Fatalf("stock for town %d filled %d from record %+v, want %+v", deal.location, deal.filled, *deal.records[1], want)
		}
		if len(deal.shelves[0]) == 0 || len(deal.shelves[1]) == 0 || len(deal.shelves[2]) != 0 || len(deal.shelves[3]) != 0 {
			t.Fatalf("shelf counts %d/%d/%d/%d, want nonempty 0 and 1 and empty 2 and 3",
				len(deal.shelves[0]), len(deal.shelves[1]), len(deal.shelves[2]), len(deal.shelves[3]))
		}
		sawLow, sawHigh := false, false
		for k, shelf := range deal.shelves {
			for _, it := range shelf {
				if it.Price > want[k].Max {
					t.Fatalf("shelf %d holds item %+v priced %d above ceiling %d", k, it, it.Price, want[k].Max)
				}
				if k == 0 && (it.Price == 300 || it.Price == 400) {
					sawLow = true
				}
				if k == 1 && it.Price == 10000 {
					sawHigh = true
				}
			}
		}
		if !sawLow || !sawHigh {
			t.Fatalf("shelves missed expected items: low=%v high=%v", sawLow, sawHigh)
		}
		if *v.f.Town.second.shop.records[1] != secondshop.NewGameRecords[1] {
			t.Fatalf("single-player town 1 shop record changed to %+v", *v.f.Town.second.shop.records[1])
		}
		v.leave(t)
	})
}

func TestSessionSecondShopBuyMovesTheUnitAndThePriceAndWrites(t *testing.T) {
	now := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	sessionNow = func() time.Time { return now }
	t.Cleanup(func() { sessionNow = nil })
	c := visitCasesOf(34)[1]
	v := visitEnter(t, c)
	s, f := v.f.townUI, v.f
	tables, ok := secondShopTables(f.Table)
	if !ok {
		t.Fatal("the fixture's item tables do not make shop tables")
	}
	stockPage(s, [shopShelfCount][]ShopItem{secondShopItems(tables, []secondshop.Item{{Table: secondshop.Magic, Row: 70, Count: 4, Price: 83}})})
	path := filepath.Join(v.dir, c.file)
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	written := func() bool {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return !fi.ModTime().Equal(old)
	}
	s.click(ui.ShopControlShelfPick, 0)
	for i, tc := range []struct {
		after time.Duration
		write bool
	}{{16 * time.Second, true}, {10 * time.Second, false}, {16 * time.Second, true}} {
		// The setup's kill paid experience, which wrote the file at the
		// start time: the first deal is the first write more than 15 s on.
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		now = now.Add(tc.after)
		packBefore, purse := missionShopPack(f, v.hero)
		gold := s.sess.Town.gold
		missionShopBuy(s)
		pack, after := missionShopPack(f, v.hero)
		if len(*s.shopBag()) != len(pack) {
			t.Fatalf("buy %d: the page's bag holds %d units, the world's pack %d", i+1, len(*s.shopBag()), len(pack))
		}
		if len(pack) != len(packBefore)+1 || pack[len(pack)-1] != 0x0e00|70 {
			t.Fatalf("buy %d: pack %d -> %d, purse %d -> %d", i+1, len(packBefore), len(pack), purse, after)
		}
		if got := purse - after; got == 0 || int(got) != gold-s.sess.Town.gold {
			t.Fatalf("buy %d: purse fell %d, the page's gold fell %d", i+1, got, gold-s.sess.Town.gold)
		}
		if got := written(); got != tc.write {
			t.Fatalf("deal %d at +%v: file written %v, want %v", i+1, tc.after, got, tc.write)
		}
	}
}

func TestSessionSecondInnShowsNoCampaignSpeaker(t *testing.T) {
	for _, tc := range secondVisitTowns {
		t.Run(tc.name, func(t *testing.T) {
			v := visitEnter(t, visitCasesOf(tc.inn)[1])
			s, c := v.f.townUI, v.f.townUI.state()
			if !s.MissionShopOpen() || s.roomName() != "inn" || c.current.id != tc.town {
				t.Fatalf("page open %v room %q town %d, want the inn of town %d", s.MissionShopOpen(), s.roomName(), c.current.id, tc.town)
			}
			if len(c.innOptions()) == 0 {
				t.Fatalf("town %d has no campaign offer to withhold", tc.town)
			}
			seats, hires := s.innPageSeats()
			for _, r := range s.Rows() {
				if strings.Contains(r.Text, fmt.Sprint(tc.innOffered)) {
					t.Errorf("the page's rows %v list the campaign's NPC %d", s.Rows(), tc.innOffered)
				}
			}
			s.composed.seat = 0
			s.enterSeats()
			if len(seats) != 0 || hires != 0 || s.composed.seat != -1 || c.talking != nil {
				t.Fatalf("session inn seats %+v, hires %d, selection %d: want no campaign speaker and no card selected", seats, hires, s.composed.seat)
			}
			// The page is the town Inn's scene with the original's button
			// panel and three plaques in place of the Sleep strip, no tip.
			r := s.pageRoom(s.townDescription().Room("inn"))
			var buttons, front []string
			for _, b := range r.Buttons {
				buttons = append(buttons, fmt.Sprint(b.Name, b.Rect.Rectangle(), b.Off))
			}
			for _, l := range r.Scene.Layers {
				if l.Group == "front" && (l.When == nil || l.When.If == "" || s.sceneCondition(l.When.If)) {
					front = append(front, l.Art)
				}
			}
			want := "[get(484,44)-(624,90)plaque/0 about(484,91)-(624,137)plaque/1 leave(484,138)-(624,184)plaque/2]"
			if fmt.Sprint(buttons) != want || slices.Contains(front, "upper") || !slices.Contains(front, "buttons-area") ||
				!slices.Contains(front, "upper-seam") || r.QuestSeats.Card.Offset.Pt() != image.Pt(16, 52) || s.roomTipRow("inn") != nil {
				t.Fatalf("session inn buttons %v, front layers %v, card offset %v, tip %v; want %s over the buttons area and no tip",
					buttons, front, r.QuestSeats.Card.Offset.Pt(), s.roomTipRow("inn") != nil, want)
			}
			if e := v.leave(t); e.X != v.cell.X || e.Y != v.cell.Y {
				t.Fatalf("left at %d,%d, want his own cell %v", e.X, e.Y, v.cell)
			}
		})
	}
}

func TestSecondGameCampaignShopUseOpensNoMissionPage(t *testing.T) {
	v := visitEnter(t, visitCasesOf(34)[1])
	mw, s := v.f.live, v.f.townUI
	v.leave(t)
	mw.mission.buildings.visits = false
	mw.shop.customer, mw.shop.waiting, mw.shop.class = v.hero, true, sim.VisitShop
	if s.OpenMissionShop() || s.MissionShopOpen() {
		t.Fatal("a map without the session's building rule opened the second game's Shop page")
	}
}

func TestRefusedOpenLeavesNoCustomerWaiting(t *testing.T) {
	v := visitEnter(t, visitCasesOf(34)[1])
	mw, s := v.f.live, v.f.townUI
	v.leave(t)
	town := s.sess.Town
	s.sess.Town = nil
	mw.shop.customer, mw.shop.waiting, mw.shop.class = v.hero, true, sim.VisitShop
	opened := s.OpenMissionShop()
	s.sess.Town = town
	if opened || mw.shop.waiting {
		t.Fatalf("opened %v, customer still waiting %v", opened, mw.shop.waiting)
	}
}
