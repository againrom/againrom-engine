package game

import (
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A hero records a sword and a bow in the first mission, wins it, sells the
// twin of the sword in a town, saves and loads there, and takes either set in
// the next mission. Both games.
func TestReleaseWeaponSetsGoThroughATownToTheNextMission(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"hands"})
	if err != nil {
		t.Fatal(err)
	}
	quiet := func(string) {}
	f, app := startCombatExample(t, entries, quiet)
	t.Cleanup(app.StopAudio)
	second := f.Archives.Game() == base.GameROM2
	sets := func(mw *mapWorld) [2]sim.HandSetView {
		defer mw.bindHandRule()()
		return mw.world.HandSets(mw.mission.ids[0])
	}
	order := func(mw *mapWorld, action sim.HandSetAction, set int) {
		mw.pending = append(mw.pending, sim.HandSetOrder(mw.localSlot, mw.mission.ids[0], action, set, 0))
		mw.tickStep(nil, false)
	}
	mw := f.live
	for _, code := range []uint16{witnessSword, witnessSword, witnessBow} {
		item := mapload.SourceConstructedItem(mapload.ItemInstanceFromCode(code, f.Table), f.Table)
		if item.SourceEquipment.Class == 0 || !mw.world.CheatAddItem(mw.mission.ids[0], sim.StackItem(item, 1)) {
			t.Fatalf("cannot give item %#x", code)
		}
	}
	codes := []uint16{witnessSword, witnessBow}
	for k, code := range codes {
		stacks, _ := mw.world.CarriedStacks(mw.mission.ids[0])
		for range len(stacks) + 2 {
			order(mw, sim.HandSetNext, k+1)
			if sets(mw)[k].Weapon.Code == code {
				break
			}
		}
	}
	order(mw, sim.HandSetTake, 2)
	if got := sets(mw); got[0].Weapon.Code != witnessSword || !got[0].Ready || got[1].Weapon.Code != witnessBow || !got[1].Worn {
		t.Fatalf("recorded sets %+v", got)
	}

	win := func() {
		t.Helper()
		if _, _, err := f.LiveCompleteCampaign(); err != nil {
			t.Fatal("win", f.liveMission, err)
		}
	}
	win()
	if second {
		// The second town and mission 30 stand open, as after its first
		// missions. The party travels to the town, where the pack becomes the bag.
		c := f.Town.second
		c.available = []partyPlace{{2, 2}, {1, 30}}
		c.bank[768], c.bank[916] = 30, 1
		if at := f.TownScreen().(*townScreen).enterLocation(partyPlace{kind: placeTown, id: 2}); at.Msg != "" {
			t.Fatal("the arrival in the town reports", at.Msg)
		}
		if !slices.ContainsFunc(*c.heroBag(), func(u sim.ItemInstance) bool { return u.Code == witnessSword && u.HandMark() != 0 }) {
			t.Fatal("the recorded sword did not come home to the bag")
		}
	} else {
		// The first town opens after mission 20.
		if err := app.OpenMission(f.MissionOpenerWith(20, f.NextParty())); err != nil {
			t.Fatal(err)
		}
		if got := sets(f.live); got[0].Weapon.Code != witnessSword || !got[1].Worn {
			t.Fatalf("mission 20 opened with sets %+v", got)
		}
		win()
	}

	// reload saves the town and loads it in a new game under the mod.
	reload := func(f *FrontEnd) (*FrontEnd, *ui.App) {
		t.Helper()
		store := SaveStore{Dir: t.TempDir()}
		save, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
		if _, err := save(false); err != nil {
			t.Fatal("town SAVE", err)
		}
		g := combatExampleFront(t, entries, quiet)
		a := g.App("weapon sets loaded")
		t.Cleanup(a.StopAudio)
		a.Layout(1024, 768)
		g.ConfigureSaveSeams(a, store, OriginalStore{}, nil)
		_, list, _ := g.SaveSeams(store, OriginalStore{}, nil)
		rows := list()
		if len(rows) != 1 {
			t.Fatal("the town SAVE wrote", rows)
		}
		if err := headlessOpenLoad(a); err != nil {
			t.Fatal(err)
		}
		if err := a.HeadlessActivate(rows[0].Label); err != nil || a.Screen() != ui.ScreenTown {
			t.Fatal("town LOAD", err, a.Screen(), a.HeadlessMessage())
		}
		if g.Carried[0].HandSets != f.Carried[0].HandSets || g.Carried[0].HandSets == (sim.HandMarks{}) {
			t.Fatal("the town LOAD holds sets", g.Carried[0].HandSets, "want", f.Carried[0].HandSets)
		}
		return g, a
	}
	// swords are the units of the sword in the shown pack: all, and recorded.
	swords := func(stacks []sim.ItemStack) (units, recorded uint32) {
		for _, s := range stacks {
			if s.Code == witnessSword {
				units += s.Count
				if s.Instance().HandMark() != 0 {
					recorded += s.Count
				}
			}
		}
		return units, recorded
	}

	g, a := reload(f)
	s := g.TownScreen().(*townScreen)
	if second {
		a.SetTown(s)
		s.TownSquareActive(true)
		secondShopActivate(t, g, a, "SHOP")
	} else {
		s = currentTownShop(g, g.Carried[0].ID)
	}
	before, recorded := swords(s.shopPackStacks())
	twin := slices.IndexFunc(s.shopPackStacks(), func(s sim.ItemStack) bool { return s.Code == witnessSword && s.Instance().HandMark() == 0 })
	if twin < 0 || recorded != 1 {
		t.Fatalf("the shop shows %d swords, %d recorded, the twin at %d", before, recorded, twin)
	}
	s.shopFromPack(twin, false)
	if action := s.shopSell(); len(s.deal().table) != 0 {
		t.Fatal("the sale was refused:", action.Msg)
	}
	if units, recorded := swords(s.shopPackStacks()); units != before-1 || recorded != 1 {
		t.Fatalf("after the sale %d swords, %d recorded, of %d", units, recorded, before)
	}
	if second {
		secondShopActivate(t, g, a, "EXIT")
	}

	h, ha := reload(g)
	// In the town left behind the recorded sword is sold too. A save taken then
	// holds the bow alone, and no sword stands in.
	if second {
		secondShopActivate(t, g, a, "SHOP")
	}
	mine := slices.IndexFunc(s.shopPackStacks(), func(s sim.ItemStack) bool { return s.Code == witnessSword && s.Instance().HandMark() != 0 })
	if mine < 0 {
		t.Fatal("the shop shows no recorded sword")
	}
	s.shopFromPack(mine, false)
	if action := s.shopSell(); len(s.deal().table) != 0 {
		t.Fatal("the sale of the recorded sword was refused:", action.Msg)
	}
	for _, shelf := range s.deal().shelves {
		if slices.ContainsFunc(shelf, func(item ShopItem) bool { return item.HandMark != 0 }) {
			t.Fatal("the shelf sells a recorded sword")
		}
	}
	if left, _, err := g.captured(false, false); err != nil || left.Party[0].HandSets[0][0] != 0 || left.Party[0].HandSets[1][0] == 0 {
		t.Fatal("after the sale of the recorded sword the save holds", left.Party[0].HandSets, err)
	}

	if second {
		s := h.TownScreen().(*townScreen)
		ha.SetTown(s)
		s.TownSquareActive(true)
		secondLaterChoose(t, ha, "GATES")
		secondLaterEnter(t, h, ha, 30)
	} else {
		if err := ha.OpenMission(h.MissionOpener(30)); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 16 && ha.HeadlessNoticeOpen(); i++ {
			if err := ha.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
		}
	}
	mw = h.live
	stacks, _ := mw.world.CarriedStacks(mw.mission.ids[0])
	if units, recorded := swords(stacks); units != before-1 || recorded != 1 {
		t.Fatalf("mission 30 opened with %d swords, %d recorded, want %d and 1", units, recorded, before-1)
	}
	for k, code := range codes {
		order(mw, sim.HandSetTake, k+1)
		worn, _ := mw.world.EquippedItems(mw.mission.ids[0])
		if got := sets(mw)[k]; !got.Worn || got.Weapon.Code != code || worn[0].HandMark() == 0 || worn[0].HandMark() != got.Weapon.HandMark() {
			t.Fatalf("set %d in mission 30: %+v, in hand %#x", k+1, got, worn[0].Code)
		}
	}
	t.Logf("sets I and II stand in mission 30 with %d swords beside them", before-2)
}
