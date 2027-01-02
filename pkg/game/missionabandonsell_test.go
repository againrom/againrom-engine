package game

import (
	"reflect"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// sellCityFront is a first-game front end over the restored training city.
func sellCityFront(t *testing.T) (*FrontEnd, *ui.App) {
	t.Helper()
	f, _, _, _ := abandonBaseTown(t, false)
	f.Campaign = resolved(saveCampaign(), nil)
	if _, town, err := f.RestoreOriginal(currentTownSave(t, currentTrainingCity(t))); err != nil || !town {
		t.Fatalf("entry town: town=%t error=%v", town, err)
	}
	f.Archives.Containers = poolFixtureFrontMap(t, synth.ALM(synth.ALMOptions{Width: 128, Height: 128})).Archives.Containers
	a := f.App("abandon then sell")
	a.Layout(1024, 768)
	return f, a
}

// The merchant buys after an abandon, of a mission entered or loaded.
func TestSellAfterAbandonedFirstGameMission(t *testing.T) {
	for _, loaded := range []bool{false, true} {
		name := map[bool]string{false: "entered from the town", true: "loaded from a mission SAV"}[loaded]
		t.Run(name, func(t *testing.T) {
			f, a := sellCityFront(t)
			secondBagPotionTable(f)
			potion := mapload.ItemInstanceFromCode(secondBagPotion.Code, f.Table)
			items := []sim.ItemInstance{secondBagWeapon, potion, secondBagArmour}
			cityShopSetTestPack(t, f, 0, sim.FoldItems(items)...)
			cityShopGraph(t, f)
			if err := a.OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			if loaded {
				raw := skillExport(t, f, true, "abandon then sell")
				f, a = sellCityFront(t)
				open, town, err := f.RestoreOriginal(raw)
				if err != nil || town || open == nil {
					t.Fatalf("mission LOAD: town=%t error=%v", town, err)
				}
				if err := a.OpenMission(open); err != nil {
					t.Fatal(err)
				}
			}
			oldShop := f.Shop
			var old [numShopShelves][]ShopItem
			if !loaded {
				if oldShop == nil {
					t.Fatal("fixture: the mission holds no old shop")
				}
				old = shopStockState(oldShop)
			}
			abandonViaEnd(t, a, "Abandon mission")
			if a.Screen() != ui.ScreenTown {
				t.Fatalf("abandon: on %s (%s)", a.Screen(), a.HeadlessMessage())
			}
			if !loaded && (f.Shop != oldShop || !reflect.DeepEqual(shopStockState(f.Shop), old)) {
				t.Fatal("the abandon redrew the shop stock")
			}
			s := f.TownScreen().(*townScreen)
			for range 1000 {
				if !s.AtWorldMap() {
					break
				}
				s.WorldMapTick()
			}
			if f.Shop == nil {
				t.Fatal("the town holds no merchant after the abandon")
			}
			s.room = roomShop
			before := f.Town.Gold()
			for sold := 0; len(f.Carried[0].Carry.Items) > 0; sold++ {
				if sold > 8 {
					t.Fatal("the pack does not empty")
				}
				if staged := s.shopFromPack(0, true); len(f.Shop.Table()) == 0 {
					t.Fatalf("nothing was staged: %q", staged.Msg)
				}
				if action := s.shopSell(); len(f.Shop.Table()) != 0 {
					t.Fatalf("the sale was refused: %q", action.Msg)
				}
			}
			if f.Town.Gold() <= before {
				t.Fatalf("selling paid nothing: gold %d, was %d", f.Town.Gold(), before)
			}
		})
	}
}
