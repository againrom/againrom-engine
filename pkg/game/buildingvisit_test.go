package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

var sessionNow func() time.Time

func visitCases() []sessionCase { return visitCasesOf(34) }

func visitCasesOf(kind uint32) []sessionCase {
	cases := sessionEndCases()
	cases[0].mapB = func(t *testing.T) []byte {
		b := synth.ALM(synth.ALMOptions{Width: 128, Height: 128, Name: "Arena",
			Objects: []synth.ALMObject{{X: 20 << 8, Y: 20 << 8, Kind: 34, Field0C: 1}}})
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord70:], 2)
		return b
	}
	front := cases[0].front
	cases[0].front = func(t *testing.T) *FrontEnd {
		f := front(t)
		buildings := make(dbCollection, 36)
		buildings[34] = dbEntry{name: "structure", params: []int32{2, 2, 0, 100, 0xF, 0xF}}
		f.Table.Buildings = buildings
		return f
	}
	cases[1].mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1,
			objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: kind, Field0C: 1}}})
	}
	second := cases[1].front
	cases[1].front = func(t *testing.T) *FrontEnd {
		f := second(t)
		rows := sleepCollection{secondShopTestCollection{}, 128}
		for _, i := range []int{6, 35, 69, 70, 71, 72, 73, 74} {
			rows.secondShopTestCollection[i] = []int32{10}
		}
		f.Table.MagicItems, f.Table.Magic = rows, rows
		f.Table.Spells = sleepCollection{secondShopTestCollection{}, 1}
		return f
	}
	return cases
}

type visit struct {
	f    *FrontEnd
	app  *ui.App
	dir  string
	hero sim.EntityID
	cell mapload.Cell
}

func visitEnter(t *testing.T, c sessionCase, carried ...sim.ItemStack) visit {
	t.Helper()
	f, app, dir, id, _ := returnSession(t, c)
	if f.townUI == nil {
		f.townUI = f.TownScreen().(*townScreen)
		app.SetTown(f.townUI)
	}
	mw := f.live
	for _, stack := range carried {
		if !mw.world.CheatAddItem(id, stack) {
			t.Fatal("the hero refused the carried item")
		}
	}
	mw.useStructure(uint32(id), uint32(mw.world.Structures()[0].ID))
	for range 4000 {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		if e := returnHeroEntity(t, f, id); e.OffMap {
			return visit{f: f, app: app, dir: dir, hero: id, cell: mapload.Cell{X: e.X, Y: e.Y}}
		}
	}
	t.Fatal("the hero never entered the Shop")
	return visit{}
}

func (v visit) leave(t *testing.T) sim.Entity {
	t.Helper()
	if v.f.townUI.MissionShopOpen() {
		sessionKey(t, v.app, "escape")
	}
	for range 40 {
		if err := v.app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		if e := returnHeroEntity(t, v.f, v.hero); !e.OffMap {
			return e
		}
	}
	t.Fatal("the hero never left the Shop")
	return sim.Entity{}
}

func TestSessionShopEntryTakesTheHeroOffTheMapAndLeaveReturnsHim(t *testing.T) {
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			v := visitEnter(t, c)
			if page := v.f.townUI != nil && v.f.townUI.MissionShopOpen(); !page {
				t.Fatalf("Shop page open %v", page)
			}
			e := v.leave(t)
			if e.X != v.cell.X || e.Y != v.cell.Y {
				t.Fatalf("left at %d,%d, want his own cell %v", e.X, e.Y, v.cell)
			}
		})
	}
}

func TestFirstGameSessionShopReadsItsOwnCapAndEvent250IsNewMission(t *testing.T) {
	c := visitCases()[0]
	c.mapB = func(t *testing.T) []byte {
		b := synth.ALM(synth.ALMOptions{Width: 128, Height: 128, Name: "Arena",
			Objects: []synth.ALMObject{{X: 20 << 8, Y: 20 << 8, Kind: 34, Field0C: 7}}})
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord70:], 2)
		return b
	}
	v := visitEnter(t, c)
	mw := v.f.live
	if !v.f.townUI.MissionShopOpen() || !mw.world.ShopCustomer(v.hero) {
		t.Fatalf("Shop page open %v; want the page over the building the hero is in", v.f.townUI.MissionShopOpen())
	}
	if s := v.f.townUI.deal(); s == nil || s.ceiling != 7000 {
		t.Fatalf("the session Shop's stock %+v, want its own value cap 7 x 1000", s)
	}
	mw.mission.buildings.visits = false
	if mw.applyMissionMessage(250) {
		t.Fatal("event 250 on a first-game campaign map left the dialogue page")
	}
	mw.mission.buildings.visits = true
	words := mw.view.Words()
	words.NewMission = "New mission"
	mw.view.SetWords(words)
	line := mw.view.Words().NewMission
	flagged := &alm.Map{Units: []alm.Unit{{DefID: 7}}}
	if first, second := mapload.InnPlacements(flagged, &mapload.Table{}), mapload.InnPlacements(flagged, &mapload.Table{UnitKeys: mapload.ServerUnitKeys}); len(first.Escorts) != 0 || len(second.Escorts) != 1 {
		t.Fatalf("a definition word of 7 gives escorts %v in the first game, %v in the second; want none, one", first.Escorts, second.Escorts)
	}
	posted := func(l ui.MessageLine) bool { return l.Text == line }
	if !mw.applyMissionMessage(250) || line == "" || !slices.ContainsFunc(mw.view.MessageLines(), posted) {
		t.Fatalf("event 250 on a first-game session map posted %v, want New Mission %q", mw.view.MessageLines(), line)
	}
}

func TestSessionShopEquipsTheVisitingHero(t *testing.T) {
	for _, c := range visitCases() {
		for _, gesture := range []string{"drag", "double click"} {
			for _, source := range []string{"bought", "carried", "shelf"} {
				if source == "shelf" && gesture != "double click" {
					continue
				}
				t.Run(c.name+"/"+source+"/"+gesture, func(t *testing.T) {
					var carried []sim.ItemStack
					if source == "carried" {
						carried = []sim.ItemStack{{ItemInstance: sim.ItemInstance{Code: eqMaceCode, Kind: 2, Price: 40}, Count: 1}}
					}
					v := visitEnter(t, c, carried...)
					s, w := v.f.townUI, v.f.live.world
					if d, ok := s.composedTown(); ok {
						s.composed.art[d.Town+"/shop"] = &townRoomArt{scene: &town.Art{}}
					}
					if !s.AtTownShop() || !s.shownRoom() {
						t.Fatal("no shop page")
					}
					deal := s.deal()
					deal.tables.Weapons = secondShopTestCollection{1: {0, 0, 0, 0, 1}, 2: {0, 0, 0, 0, 1}}
					if source != "carried" {
						stockPage(s, [shopShelfCount][]ShopItem{secondShopItems(deal.tables, []secondshop.Item{{Table: secondshop.Weapon, Row: 2, Count: 1, Price: 40}})})
						if source == "bought" {
							missionShopBuy(s)
						}
					}
					pack, gold := missionShopPack(v.f, v.hero)
					if source != "shelf" && !slices.Contains(pack, eqMaceCode) {
						t.Fatalf("missing mace in pack %x, page %x", pack, s.shopPackItems())
					}
					tick := w.Tick()
					if source == "shelf" {
						s.row.settle(func() ui.TownAction { return s.shopEquipFromShelf(0) })
					} else {
						at := secondShopPagePoint(t, v.app, "pack", secondDollReleasePack(t, v.app, s, eqMaceCode).Index)
						if gesture == "drag" {
							secondShopDrag(t, v.app, at, secondShopPagePoint(t, v.app, "doll_box", 0))
						} else {
							for range 2 {
								shopTap(t, v.app, at, "press", "release")
							}
						}
					}
					worn, _ := w.Equipped(v.hero)
					if page := s.shopWornSnapshot()[0].Code; page != eqMaceCode || worn[0] != eqMaceCode {
						t.Fatalf("slot 1 after %s: page %04x, world %04x, want %04x", gesture, page, worn[0], eqMaceCode)
					}
					if (source == "shelf") != (w.Tick() == tick) || len(deal.Table()) != 0 {
						t.Fatal("the map stood still under a gesture, or wear left an offer")
					}
					v.leave(t)
					worn, _ = w.Equipped(v.hero)
					after, purse := missionShopPack(v.f, v.hero)
					if worn[0] != eqMaceCode || !slices.Contains(after, eqSwordCode) || slices.Contains(after, eqMaceCode) || (source == "shelf") != (purse < gold) || source != "shelf" && purse != gold {
						t.Fatalf("after exit: slot 1 %04x, pack %x, purse %d (was %d)", worn[0], after, purse, gold)
					}
				})
			}
		}
	}
}

func TestSessionShopLeaveWithTheCellTakenStandsWithinThree(t *testing.T) {
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			v := visitEnter(t, c)
			if _, err := v.f.live.world.CheatSummon(sim.Entity{Owner: 3, HP: 50, MaxHP: 50}, nil,
				[sim.EquipSlots]sim.ItemInstance{}, v.cell.X, v.cell.Y); err != nil {
				t.Fatalf("the cell of the hero inside is not free: %v", err)
			}
			e := v.leave(t)
			dx, dy := e.X-v.cell.X, e.Y-v.cell.Y
			if dx == 0 && dy == 0 || dx < -3 || dx > 3 || dy < -3 || dy > 3 {
				t.Fatalf("left at %d,%d, want a free cell within 3 of %v", e.X, e.Y, v.cell)
			}
		})
	}
}

func TestSessionShopDealsWriteTheFileOncePerFifteenSeconds(t *testing.T) {
	now := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	sessionNow = func() time.Time { return now }
	t.Cleanup(func() { sessionNow = nil })
	c := visitCases()[0]
	f, app, dir, id, _ := returnSession(t, c)
	mw := f.live
	e := returnHeroEntity(t, f, id)
	if !mw.world.CheatAddGold(uint32(e.Owner), 100) {
		t.Fatal("purse fixture refused")
	}
	path := filepath.Join(dir, c.file)
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	stamp := func() {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	written := func() bool {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return !fi.ModTime().Equal(old)
	}
	stamp()
	mw.useStructure(uint32(id), uint32(mw.world.Structures()[0].ID))
	for range 4000 {
		if f.townUI != nil && f.townUI.MissionShopOpen() {
			break
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if !f.townUI.MissionShopOpen() {
		t.Fatal("the Shop page never opened")
	}
	stock := ShopItem{Code: 0xe05, Price: 5, Count: 4}
	var goods [shopShelfCount][]ShopItem
	goods[shopShelfForItem(stock, f.Table)] = []ShopItem{stock}
	stockPage(f.townUI, goods)
	for i, tc := range []struct {
		after time.Duration
		write bool
	}{{16 * time.Second, true}, {10 * time.Second, false}, {16 * time.Second, true}} {
		now = now.Add(tc.after)
		missionShopBuy(f.townUI)
		if got := written(); got != tc.write {
			t.Fatalf("deal %d at +%v: file written %v, want %v", i+1, tc.after, got, tc.write)
		}
		stamp()
	}
}

// A deal's character write that fails still sets the time of the last write
// first (R2-ENGINE-2171), so the next deal within 15000 ms does not write and
// a deal after more than 15000 ms does. The first game's session follows the
// same rule as the second game's.
func TestSessionShopFailedDealWriteBlocksTheNextDealForFifteenSeconds(t *testing.T) {
	now := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	sessionNow = func() time.Time { return now }
	t.Cleanup(func() { sessionNow = nil })
	c := visitCases()[0]
	f, app, dir, id, _ := returnSession(t, c)
	mw := f.live
	e := returnHeroEntity(t, f, id)
	if !mw.world.CheatAddGold(uint32(e.Owner), 100) {
		t.Fatal("purse fixture refused")
	}
	path := filepath.Join(dir, c.file)
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	mw.useStructure(uint32(id), uint32(mw.world.Structures()[0].ID))
	for range 4000 {
		if f.townUI != nil && f.townUI.MissionShopOpen() {
			break
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if !f.townUI.MissionShopOpen() {
		t.Fatal("the Shop page never opened")
	}
	stock := ShopItem{Code: 0xe05, Price: 5, Count: 4}
	var goods [shopShelfCount][]ShopItem
	goods[shopShelfForItem(stock, f.Table)] = []ShopItem{stock}
	stockPage(f.townUI, goods)
	// The character file is a folder, so the first deal's write fails.
	held, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	missionShopBuy(f.townUI)
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		t.Fatalf("the failed write changed the blocked file: %v", err)
	}
	// The file is whole again; only the time of the last write can stop a write.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, held, 0o600); err != nil {
		t.Fatal(err)
	}
	stamp := func() {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	written := func() bool {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return !fi.ModTime().Equal(old)
	}
	stamp()
	for i, tc := range []struct {
		after time.Duration
		write bool
	}{{10 * time.Second, false}, {5 * time.Second, false}, {time.Millisecond, true}} {
		now = now.Add(tc.after)
		missionShopBuy(f.townUI)
		if got := written(); got != tc.write {
			t.Fatalf("deal %d at +%v after the failed write: file written %v, want %v", i+2, tc.after, got, tc.write)
		}
		stamp()
	}
}

// A campaign mission opens no Shop page (SHOP-203), and its units visit no
// building: the World refuses a use of a Shop, so no walk starts and the
// hero stays where he stood, pack and purse unchanged.
func TestCampaignShopTakesNoUse(t *testing.T) {
	for _, kind := range []uint32{34, 35} {
		f := missionShopFront(t, kind)
		app := f.App("mission shop")
		if err := app.OpenMission(f.MissionOpener(10)); err != nil {
			t.Fatal(err)
		}
		if f.live.mission.session() || f.live.world.VisitsBuildings() {
			t.Fatal("a campaign map carries the session's building rule")
		}
		hero := f.live.mission.ids[0]
		before, _ := f.live.world.Entity(hero)
		pack, purse := missionShopPack(f, hero)
		f.live.useStructure(uint32(hero), 0)
		for range 100 {
			if err := app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			if len(f.live.world.StructureUses()) != 0 {
				t.Fatalf("kind %d: a use started", kind)
			}
		}
		if app.Screen() != ui.ScreenMap || f.townUI != nil && f.townUI.MissionShopOpen() || f.live.shop.waiting {
			t.Fatalf("kind %d: screen %v waiting %v, want the map and no page", kind, app.Screen(), f.live.shop.waiting)
		}
		e, _ := f.live.world.Entity(hero)
		if e.OffMap || e.X != before.X || e.Y != before.Y {
			t.Fatalf("kind %d: hero off the map %v at %d,%d, want him at %d,%d", kind, e.OffMap, e.X, e.Y, before.X, before.Y)
		}
		s := f.live.world.Structures()[0]
		if codes, held := missionShopPack(f, hero); !slices.Equal(codes, pack) || held != purse || f.live.world.StructureUsable(s) {
			t.Fatalf("kind %d: pack %x purse %d usable %v", kind, codes, held, f.live.world.StructureUsable(s))
		}
	}
}

func TestSessionSummonUsingAShopOrAnInnStaysOnTheMap(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    sessionCase
	}{{"first game Shop", visitCases()[0]}, {"second game Shop", visitCases()[1]}, {"second game Inn", visitCasesOf(67)[1]}} {
		t.Run(tc.name, func(t *testing.T) {
			f, app, _, id, _ := returnSession(t, tc.c)
			mw := f.live
			hero := returnHeroEntity(t, f, id)
			summon, err := mw.world.CheatSummon(sim.Entity{Owner: hero.Owner, HP: 50, MaxHP: 50}, nil,
				[sim.EquipSlots]sim.ItemInstance{}, 19, 19)
			if err != nil {
				t.Fatal(err)
			}
			mw.useStructure(uint32(summon), uint32(mw.world.Structures()[0].ID))
			for range 400 {
				if err := app.HeadlessStep(); err != nil {
					t.Fatal(err)
				}
				if e, _ := mw.world.Entity(summon); e.OffMap || len(mw.shop.inside) != 0 || mw.shop.waiting {
					t.Fatalf("a summon entered the building: off map %v, inside %d", e.OffMap, len(mw.shop.inside))
				}
			}
		})
	}
}

func TestSessionInnRewardGridPaysTheMarkedCellOrKeepsTheList(t *testing.T) {
	c := visitCasesOf(67)[1]
	c.mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1,
			objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 7}}})
	}
	v := visitEnter(t, c)
	s, w := v.f.townUI, v.f.live.world
	owner := s.visit.owner
	policy := w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 1, State: 1, Owner: owner, Giver: 7, Subject: uint32(v.hero), Count: 1, Progress: 1, Reward: 1249, Ready: true}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	seats := s.questSeats()
	r := s.pageRoom(s.townDescription().Room(s.roomName()))
	if !s.rewardPage() || len(seats) != 2 || r.Seats == nil || r.Seats.Columns != 3 {
		t.Fatalf("reward page %v, cells %d, grid %+v; want gold and experience three to a row", s.rewardPage(), len(seats), r.Seats)
	}
	hover := s.in.Words.Hover
	s.in.Words.Hover[mainSlotRewardXP], s.in.Words.Hover[mainSlotRewardUpgrade] = "XP", "Upgrade"
	s.in.Words.Hover[mainSlotRewardMagic], s.in.Words.Hover[mainSlotRewardSelected] = "magic", "Selected"
	cells := make([]roomSeatInput, 3)
	list := append(slices.Clone(seats), innSeat{quest: &sim.InnOption{Key: "treasureitem", Item: 3661}})
	s.visit.given = 1
	for i := range cells {
		s.rewardCell(list, i, &cells[i])
	}
	s.visit.given, s.in.Words.Hover = -1, hover
	row := func(text string, x, y int) ui.RoomCaption {
		return ui.RoomCaption{Text: text, At: image.Pt(x, y), Centred: true}
	}
	selected := row("Selected", 0x28, 0xf)
	selected.Marked = true
	// The amounts and the XP row are the shop cell's, painted in its picture.
	for i, want := range [][]ui.RoomCaption{nil, {selected}, {row("Upgrade", 0x28, 0x23), row("magic", 0x28, 0x2d)}} {
		if got := cells[i]; got.price != "" || !reflect.DeepEqual(got.texts, want) || len(got.frames) != 0 {
			t.Fatalf("reward cell %d shows %q %+v with %d pictures, want %+v", i, got.price, got.texts, len(got.frames), want)
		}
	}
	if grid := r.Seats.Seat(0); grid.Dx() != ui.ShopCellSide || grid.Dy() != ui.ShopCellSide {
		t.Fatalf("reward cell is %v, want the shop's %d square", grid, ui.ShopCellSide)
	}
	s.visit.questText = lineText{row: questTextSource, body: []byte("#treasuremoney\r\n<part=1>Gold.\r\n"), ok: true}
	s.questAction(&seats[0], innAbout)
	if rows, _, open := v.app.HeadlessTownBox(); !open || fmt.Sprint(rows) != "[Gold.]" {
		t.Fatalf("About on the gold cell shows %v open %v, want its treasure section", rows, open)
	}
	sessionKey(t, v.app, "escape")
	purse := w.Purse(owner)
	s.Back()
	if got := w.CurrentPolicy().ROM2.InnQuests; len(got) != 1 || got[0].State != 1 || w.Purse(owner) != purse {
		t.Fatalf("Exit with no cell marked left %+v and purse %d from %d; want the list and the quest kept", got, w.Purse(owner), purse)
	}
	v.leave(t)
	v.f.live.useStructure(uint32(v.hero), uint32(w.Structures()[0].ID))
	for range 4000 {
		if s.MissionShopOpen() {
			break
		}
		if err := v.app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	seats = s.questSeats()
	if !s.MissionShopOpen() || len(seats) != 2 || seats[0].quest.Key != "treasuremoney" {
		t.Fatalf("the next visit shows %d cells, open %v; want the same reward list", len(seats), s.MissionShopOpen())
	}
	// A prize Item is stated as picked up, with its new count (R2-ENGINE-5972).
	prize := sim.ItemInstance{Code: 3661, Price: 20}
	kept, prized := w.CurrentPolicy(), w.CurrentPolicy()
	prized.ROM2.InnQuests = []sim.InnQuest{{Kind: 1, State: 1, Owner: owner, Giver: 7, Subject: uint32(v.hero), Count: 1, Progress: 1,
		Reward: 1249, Ready: true, Prizes: []sim.ItemInstance{prize}, PrizeCounts: []uint16{2}}}
	if err := w.RestoreCurrentContinuation(&prized, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	options := s.visit.building.InnOptions(w)
	item := slices.IndexFunc(options, func(o sim.InnOption) bool { return o.Key == "treasureitem" })
	if item < 0 {
		t.Fatalf("the quest offers %+v, want its prize", options)
	}
	s.in.Words.QuestReward = "%d gold, %d XP, %d items"
	s.in.Words.Hover[mainSlotRewardAlly] = "Ally"
	if got := rewardLine(&s.in.Words, options[item]); got != "0 gold, 0 XP, 2 items" {
		t.Fatalf("prize line %q", got)
	}
	if got := rewardLine(&s.in.Words, sim.InnOption{Key: "treasureally"}); got != "Ally" {
		t.Fatalf("ally line %q", got)
	}
	if _, ok := v.f.live.chooseInn(s.visit.building, options[item].Request); !ok {
		t.Fatal("the world refused the prize")
	}
	words := v.f.live.view.Words()
	want := strings.TrimSuffix(pickupItemLine(&words, itemLineName(prize, v.f.live.invParty.table, &words), 2, ""), ")")
	if !slices.ContainsFunc(v.f.live.view.MessageLines(), func(m ui.MessageLine) bool { return strings.HasPrefix(m.Text, want) }) {
		t.Fatalf("no line %q among %v", want, v.f.live.view.MessageLines())
	}
	if err := w.RestoreCurrentContinuation(&kept, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	s.in.Words.QuestReward = ui.AuthoredWords().QuestReward
	s.questAction(&seats[0], innGet)
	s.Back()
	if got := w.CurrentPolicy().ROM2.InnQuests; len(got) != 0 || w.Purse(owner) != purse+1000 {
		t.Fatalf("Exit with the gold cell marked left %+v and purse %d from %d; want 1000 paid and the list gone", got, w.Purse(owner), purse)
	}
	line := rewardLine(&s.in.Words, *seats[0].quest)
	if line == "" || !slices.ContainsFunc(v.f.live.view.MessageLines(), func(m ui.MessageLine) bool { return m.Text == line }) {
		t.Fatalf("no reward line %q among %v", line, v.f.live.view.MessageLines())
	}
}

func TestSessionInnPageListsQuestCardsAndExitTakesTheGivenOne(t *testing.T) {
	c := visitCasesOf(67)[1]
	c.mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1,
			objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 7}}})
	}
	v := visitEnter(t, c)
	s := v.f.townUI
	if !s.MissionShopOpen() || !s.questPage() {
		t.Fatal("the session Inn did not open its quest page")
	}
	r := s.pageRoom(s.townDescription().Room(s.roomName()))
	var names []string
	for _, b := range r.Buttons {
		names = append(names, b.Name)
	}
	if fmt.Sprint(names) != "[get about leave]" || r.Seats == nil || r.Seats.Columns != 4 {
		t.Fatalf("session Inn buttons %v, card grid %+v; want Get, About quest, Exit over four cards", names, r.Seats)
	}
	w, owner := v.f.live.world, s.visit.owner
	policy := w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 2, State: 3, Owner: owner, Giver: 7, Subject: 9, Count: 2}, {Kind: 2, State: 3, Owner: owner, Giver: 7, Subject: 9, Count: 3}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	seats, _ := s.innPageSeats()
	if len(seats) != 2 || seats[0].quest == nil || seats[1].quest.Request != sim.InnOfferKey+1 {
		t.Fatalf("cards %+v, want the Inn's two offers and no campaign speaker", seats)
	}
	steps := []struct {
		seat, given int
	}{{0, 0}, {0, -1}, {0, 0}, {1, 1}}
	for i, step := range steps {
		s.questAction(&seats[step.seat], innGet)
		if s.visit.given != step.given {
			t.Fatalf("Get %d on card %d marks %d, want %d", i+1, step.seat, s.visit.given, step.given)
		}
	}
	s.visit.questText = lineText{row: questTextSource, body: []byte("#quest2\r\n<part=1>Kill several.<part=2>Done.\r\n"), ok: true}
	s.questAction(&seats[0], innAbout)
	if rows, answers, open := v.app.HeadlessTownBox(); !open || fmt.Sprint(rows) != "[Kill several.]" || len(answers) != 1 {
		t.Fatalf("About quest box %v %v open %v, want the kind's description with one Ok", rows, answers, open)
	}
	sessionKey(t, v.app, "enter")
	if _, _, open := v.app.HeadlessTownBox(); open || !s.MissionShopOpen() || s.visit.given != 1 {
		t.Fatalf("Ok left the box open %v, page open %v, mark %d; want the page as it was", open, s.MissionShopOpen(), s.visit.given)
	}
	s.questAction(&seats[0], innAbout)
	sessionKey(t, v.app, "escape")
	if _, _, open := v.app.HeadlessTownBox(); open || !s.MissionShopOpen() {
		t.Fatalf("Escape left the box open %v, page open %v; want the box closed over the page", open, s.MissionShopOpen())
	}
	s.in.Words.Hover[mainSlotQuestCard+1], s.in.Words.Hover[mainSlotQuestPanel] = "KILL %d MONSTERS. NAME: %s.", "QUESTS:"
	s.in.Words.QuestFailed = ui.AuthoredWords().QuestFailed
	line := s.questCardText(v.f.live, *seats[1].quest)
	// The landmark is the building's display name, not the data table's name.
	s.in.Words.BuildingNames[67] = "Display Inn"
	if got := s.questLandmark(v.f.live, image.Pt(20, 20)); got != "Display Inn" {
		t.Fatalf("landmark %q, want the building text name", got)
	}
	leveled := *seats[1].quest
	leveled.Level = 4
	if got := s.questCardText(v.f.live, leveled); !strings.HasPrefix(got, "KILL 3 MONSTERS. NAME: ") || !strings.HasSuffix(got, "[4].") {
		t.Fatalf("hunt card of count 3 and level 4 reads %q, want the level in brackets", got)
	}
	if got := s.questUnitName(v.f.live, leveled, questPlainNameLow); strings.Contains(got, "[") {
		t.Fatalf("a plain-named type reads %q, want no level", got)
	}
	person := sim.EntityID(v.f.live.mission.ids[0])
	if got, want := s.questUnitName(v.f.live, sim.InnOption{Kind: 1, Subject: uint32(person)}, 0), v.f.live.shownName(person); want == "" || got != want {
		t.Fatalf("a person reads %q on the card, want his name %q", got, want)
	}
	if _, tier, _, _ := s.questTarget(w, leveled); tier != 4 {
		t.Fatalf("hunt card of level 4 shows the level-%d picture, want the level the text names", tier)
	}
	v.f.live.tiers = map[sim.EntityID]int{sim.EntityID(v.f.live.mission.ids[0]): 2}
	if _, tier, _, _ := s.questTarget(w, sim.InnOption{Kind: 4, Subject: uint32(v.f.live.mission.ids[0])}); tier != 2 {
		t.Fatalf("an escort card names level %d, want its unit's level 2", tier)
	}
	if _, tier, _, _ := s.questTarget(w, sim.InnOption{Kind: 5, Subject: 3661}); tier != 0 {
		t.Fatalf("a parcel card names level %d, want none", tier)
	}
	s.Back()
	taken := w.CurrentPolicy().ROM2.InnQuests
	if s.MissionShopOpen() || len(taken) != 1 || taken[0].State != 0 || taken[0].Count != 3 {
		t.Fatalf("Exit left %+v, want the GIVEN card's hunt of three open", taken)
	}
	if title, lines := v.f.live.view.Quests(); title != "QUESTS:" || line == "" || fmt.Sprint(lines) != "["+line+"]" {
		t.Fatalf("map QUESTS panel %q %q, want the taken card's line %q", title, lines, line)
	}
	if pic, _, ok := v.f.live.view.QuestCard(); !ok || pic.Bounds().Dx() < 352 {
		t.Fatal("the map draws no 352-pixel QUESTS card")
	}
	hero := sim.EntityID(v.f.live.mission.ids[0])
	if class, _, _, _ := s.questTarget(w, sim.InnOption{Kind: 5, Subject: 3661}); class >= 0 {
		t.Fatalf("a parcel card names class %d, want no portrait", class)
	}
	if e, _ := w.Entity(hero); true {
		if class, _, _, _ := s.questTarget(w, sim.InnOption{Kind: 4, Subject: uint32(hero)}); class != e.Class {
			t.Fatalf("an escort card names class %d, want its unit's class %d", class, e.Class)
		}
	}
	if e, _ := w.Entity(hero); true {
		if class, _, _, placed := s.questTarget(w, sim.InnOption{Kind: 3, Party: e.Owner, Subject: e.Group}); class < 0 || !placed {
			t.Fatalf("a group card names class %d placed %v, want its first living member's class", class, placed)
		}
		if class, _, _, placed := s.questTarget(w, sim.InnOption{Kind: 12, Party: e.Owner, Subject: e.Group}); class < 0 || !placed {
			t.Fatalf("a raid card names class %d placed %v, want its group's portrait like the group kill", class, placed)
		}
	}
	policy = w.CurrentPolicy()
	policy.ROM2.InnQuests[0].State = 2
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	v.f.live.deterministicFrame()
	if _, lines := v.f.live.view.Quests(); len(lines) != 1 {
		t.Fatalf("map QUESTS panel %q after the quest failed, want its row kept, crossed and red", lines)
	}
	v.f.live.pageFor(v.f.live.localSlot).questPass-- // the notice comes with the next pass
	v.f.live.view.RefreshQuests()
	if !slices.ContainsFunc(v.f.live.view.MessageLines(), func(m ui.MessageLine) bool { return m.Text == s.in.Words.QuestFailed }) {
		t.Fatalf("no failed notice among %v", v.f.live.view.MessageLines())
	}
	s.in.Words.Hover[mainSlotQuestCard] = "KILL %s IN %s BY %s"
	named := w.CurrentPolicy()
	named.ROM2.InnQuests = []sim.InnQuest{{Kind: 1, Owner: owner, Giver: 7, Subject: uint32(person), Count: 1}}
	if err := w.RestoreCurrentContinuation(&named, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		v.f.live.view.RefreshQuests()
		if _, rows := v.f.live.view.Quests(); len(rows) != 1 || !strings.Contains(rows[0], v.f.live.shownName(person)) {
			t.Fatalf("name after exit: %v", rows)
		}
	}
	// The player's pause runs on a delivery's limit (DIV-5664); ordinary
	// play at another speed moves it by the difference to real time.
	live := v.f.live
	policy = w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 6, Owner: owner, Giver: 7, Target: 8, Subject: uint32(hero), Start: 50, Duration: 1600}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	start := func() uint32 { return w.CurrentPolicy().ROM2.InnQuests[0].Start }
	live.unpaced = false
	sessionKey(t, v.app, "0")
	if !live.stopped || !live.view.PlayerPaused() {
		t.Fatal("the key 0 did not pause the map")
	}
	begun := start()
	now := time.Now()
	live.last = now
	live.paceTo(now.Add(30 * time.Second))
	live.stopped = false
	for i := range 20 {
		live.paceTo(now.Add(30*time.Second + time.Duration(i+1)*100*time.Millisecond))
	}
	if got := begun - start(); got < 29000 || got > 31000 {
		t.Fatalf("a pause of 30 s moved the delivery's start by %d ms", int32(got))
	}
}

// Quests that end between two notice passes are told at the second one: one
// notice for each kind, done, failed, lost (R2-ENGINE-6945).
func TestQuestsThatEndAlikeTogetherShareOneNotice(t *testing.T) {
	if questNoticePass(11) == questNoticePass(12) || questNoticePass(12) != questNoticePass(27) {
		t.Fatal("a notice pass is not the 16 ticks from phase 12")
	}
	v := visitEnter(t, visitCasesOf(67)[1])
	s, live := v.f.townUI, v.f.live
	words := &s.in.Words
	words.QuestDone, words.QuestReturn, words.QuestFailed, words.QuestLost = "done", "return", "failed", "lost"
	quest := func(subject uint32, failed bool) sim.InnOption {
		return sim.InnOption{Kind: 2, Subject: subject, Settled: true, Failed: failed}
	}
	told := func() (out []string) {
		for _, m := range live.view.MessageLines() {
			if slices.Contains([]string{"done", "return", "failed", "lost"}, m.Text) {
				out = append(out, m.Text)
			}
		}
		return out
	}
	page := live.pageFor(live.localSlot)
	page.questPass, page.questDue = questNoticePass(live.world.Tick()), 0
	settled := []sim.InnOption{quest(1, true), quest(2, false), quest(3, false), quest(4, true)}
	s.announceSettled(live, []sim.InnOption{quest(5, false), quest(6, false)}, nil)
	s.announceSettled(live, nil, settled)
	if got := told(); len(got) != 0 {
		t.Fatalf("before the next pass %q are told, want none", got)
	}
	want := []string{"done", "return", "failed", "lost"}
	page.questPass-- // the marks are of an earlier pass
	s.announceSettled(live, nil, settled)
	if got := told(); !slices.Equal(got, want) {
		t.Fatalf("six quests that ended together gave %q, want %q", got, want)
	}
	settled = append(settled, quest(7, true))
	s.announceSettled(live, nil, settled)
	if got := told(); !slices.Equal(got, want) {
		t.Fatalf("a quest that failed before the next pass gave %q, want %q", got, want)
	}
	page.questPass--
	s.announceSettled(live, nil, append(settled, quest(8, true)))
	if got := told(); !slices.Equal(got, append(want, "failed")) {
		t.Fatalf("two quests that failed before a later pass gave %q", got)
	}
	settled = append(settled, quest(8, true))
	settled[1].Failed = true
	for range 2 {
		page.questPass--
		s.announceSettled(live, nil, settled)
	}
	if got := told(); !slices.Equal(got, append(want, "failed", "failed")) {
		t.Fatalf("later failure of finished quest: %q", got)
	}
}

// The hero carries its name over its clan in blue; the local player's held
// kill target and each unit of his hunt's key carry Goal over quests in pink,
// his escort's unit in blue; another player's quest and an unrelated unit
// label nothing, and a settled quest's labels go.
func TestSessionUnitLabelsNameTheHeroAndTheLocalQuestTargets(t *testing.T) {
	c := visitCasesOf(67)[1]
	c.mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1,
			objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 7},
				{X: 40<<8 | 0x80, Y: 40<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 8}}})
	}
	v := visitEnter(t, c)
	w, live := v.f.live.world, v.f.live
	hero, ok := w.Entity(sim.EntityID(live.mission.ids[0]))
	if !ok {
		t.Fatal("missing session hero")
	}
	ch := live.chars[hero.ID]
	ch.Name = "MAJOR|CLAN"
	live.chars[hero.ID] = ch
	words := live.view.Words()
	words.Hover[mainSlotQuestGoal], words.Hover[mainSlotQuestGoal+1] = "Goal", "quests"
	live.view.SetWords(words)
	summon := func(typeID int32, dx int32) sim.EntityID {
		id, err := w.CheatSummon(sim.Entity{Owner: 3, TypeID: typeID, HP: 50, MaxHP: 50, TokenSize: 1}, nil,
			[sim.EquipSlots]sim.ItemInstance{}, hero.X+dx, hero.Y+3)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	kill, escort, unrelated := summon(0x55, 0), summon(0x55, 1), summon(0x56, 2)
	hunted := []sim.EntityID{summon(0x77, 3), summon(0x77, 4)}
	var hunt uint32
	for _, key := range []uint32{0x77, 0x177} {
		if len((sim.BuildingVisit{}).InnTargets(w, sim.InnOption{Kind: 2, Subject: key})) == len(hunted) {
			hunt = key
		}
	}
	policy := w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{
		{Kind: 1, Owner: hero.Owner, Giver: 7, Subject: uint32(kill), Count: 1},
		{Kind: 2, Owner: hero.Owner, Giver: 7, Subject: hunt, Count: 2},
		{Kind: 4, Owner: hero.Owner, Giver: 7, Target: 8, Subject: uint32(escort)},
		{Kind: 1, Owner: hero.Owner + 1, Giver: 7, Subject: uint32(unrelated), Count: 1},
	}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	live.push()
	goal := func(id sim.EntityID, ink color.RGBA) ui.UnitLabel {
		return ui.UnitLabel{ID: uint32(id), Name: "GOAL", Clan: "QUESTS", Ink: ink}
	}
	heroLabel := ui.UnitLabel{ID: uint32(hero.ID), Name: "MAJOR", Clan: "CLAN", Ink: ui.UnitLabelBlue}
	want := []ui.UnitLabel{heroLabel, goal(kill, ui.UnitLabelPink), goal(hunted[0], ui.UnitLabelPink),
		goal(hunted[1], ui.UnitLabelPink), goal(escort, ui.UnitLabelBlue)}
	if got := live.view.UnitLabels(); !slices.Equal(got, want) {
		t.Fatalf("unit labels %+v, want %+v", got, want)
	}
	policy = w.CurrentPolicy()
	for i := range policy.ROM2.InnQuests {
		policy.ROM2.InnQuests[i].State = 1
	}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	live.push()
	if got := live.view.UnitLabels(); !slices.Equal(got, []ui.UnitLabel{heroLabel}) {
		t.Fatalf("labels after the quests settled %+v, want the hero's alone", got)
	}
}

func TestSessionInnRewardCellsHoverAndSelectPutsTheClickedItemInThePack(t *testing.T) {
	magicPrize := sim.PlainItem(3662)
	magicPrize.Effects = []sim.ItemEffect{{}}
	c := visitCasesOf(67)[1]
	c.mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1,
			objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 7}}})
	}
	v := visitEnter(t, c)
	s, w := v.f.townUI, v.f.live.world
	policy := w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 1, State: 1, Owner: s.visit.owner, Giver: 7, Subject: uint32(v.hero), Count: 1, Progress: 1, Reward: 1249, Ready: true,
		Prizes: []sim.ItemInstance{sim.PlainItem(3661), magicPrize}}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	addRoomSounds(v.f)
	if d, ok := s.composedTown(); ok {
		room := s.displayRoom()
		s.composed.art[d.Town+"/"+room] = &townRoomArt{scene: &town.Art{Frames: map[string][]image.Image{}}, page: recordPageArt(d.Room(room))}
	}
	icon := packIconStream(20, 30, 40)
	s.in.Archives.Containers.Overlay(graphicsPrefix+data.ItemIconPath(itemTemplateCode(s.in.Table, 3662)), func() ([]byte, error) { return icon, nil })
	list := s.questSeats()
	s.SelectTownSquare(2)
	cells := make([]roomSeatInput, len(list))
	for i := range cells {
		s.rewardCell(list, i, &cells[i])
	}
	// The sparkle moves with the paint clock.
	s.rewardStars += 5
	var later roomSeatInput
	s.rewardCell(list, 1, &later)
	if cells[1].back == nil || bytes.Equal(cells[1].back.(*image.RGBA).Pix, later.back.(*image.RGBA).Pix) {
		t.Error("a magic reward cell's sparkle is the same on two frame times")
	}
	if len(cells[1].hover) == 0 || len(cells[2].hover) != 1 || len(cells[3].hover) != 1 {
		t.Fatalf("hover item %q gold %q xp %q; want the item lines and one word each for gold and experience", cells[1].hover, cells[2].hover, cells[3].hover)
	}
	mission := v.f.live.mission
	v.f.live.mission = nil
	var bare roomSeatInput
	s.rewardCell(list, 1, &bare)
	v.f.live.mission = mission
	if len(bare.hover) == 0 {
		t.Fatal("a reward item cell on a map with no mission record has no tooltip lines")
	}
	s.TownSquareButton(0)
	s.Back()
	items, _ := w.CarriedItems(v.hero)
	if !slices.ContainsFunc(items, func(it sim.ItemInstance) bool { return it.Code == 3662 }) || len(w.CurrentPolicy().ROM2.InnQuests) != 0 {
		t.Fatalf("pack %v, quests %v; want the clicked item taken and the list gone", items, w.CurrentPolicy().ROM2.InnQuests)
	}
}

// The QUESTS card lists open quests, then finished ones ticked and lost ones crossed.
func TestQuestCardRowsTickFinishedQuests(t *testing.T) {
	text := func(_ *mapWorld, o sim.InnOption) string { return fmt.Sprint("q", o.Subject) }
	lines, done, failed := questCardRows(nil, []sim.InnOption{{Subject: 1}}, []sim.InnOption{{Subject: 2}, {Subject: 3, Failed: true}}, text)
	if fmt.Sprint(lines, done, failed) != "[q1 q2 q3] [false true false] [false false true]" {
		t.Fatalf("card rows %v done %v failed %v, want q1 open, q2 ticked, q3 crossed", lines, done, failed)
	}
	// A kill card names a place its slain target no longer has: the finished
	// quest keeps its line, ticked, until its reward is taken.
	mw := &mapWorld{}
	slain := false
	place := func(_ *mapWorld, o sim.InnOption) string {
		if slain {
			return ""
		}
		return fmt.Sprint("kill", o.Subject)
	}
	quest := sim.InnOption{Kind: 2, Subject: 9}
	lines, done, _ = questCardRows(nil, []sim.InnOption{quest}, nil, mw.heldQuestText(place, []sim.InnOption{quest}, nil))
	slain = true
	lines2, done2, _ := questCardRows(nil, nil, []sim.InnOption{quest}, mw.heldQuestText(place, nil, []sim.InnOption{quest}))
	lines3, _, _ := questCardRows(nil, nil, nil, mw.heldQuestText(place, nil, nil))
	if fmt.Sprint(lines, done, lines2, done2, lines3) != "[kill9] [false] [kill9] [true] []" || len(mw.questLines) != 0 {
		t.Fatalf("kill card rows %v %v, then finished %v %v, then taken %v; want the line kept ticked until taken", lines, done, lines2, done2, lines3)
	}
}
