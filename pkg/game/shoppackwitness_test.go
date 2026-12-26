package game

import (
	"slices"
	"testing"

	"againrom/pkg/sim"
)

func TestCityShopPackWritesAreSaved(t *testing.T) {
	for _, action := range []string{"drag", "purchase", "staged"} {
		t.Run(action, func(t *testing.T) {
			f := shopSaveFixture(t, 2)
			screen := f.TownScreen().(*townScreen)
			screen.room, screen.shopMember = roomShop, 0
			if action == "drag" {
				first := cityMemberStacks(f.Carried[0], f.Table)[0]
				other := sim.ItemInstance{Code: 0xe0e, Kind: 1, Price: 11, WeightPresent: true}
				cityShopSetTestPack(t, f, 0, first, sim.StackItem(other, 3))
				cityShopGraph(t, f)
				roots := slices.Clone(cityShopRoots(t, f, 0).Pack)
				screen.shopMoveWithinPack(0, 1, true)
				if got := cityShopRoots(t, f, 0).Pack; !slices.Equal(got, []sim.SavedObjectID{roots[1], roots[0]}) {
					t.Fatalf("drag did not swap pack roots: %v -> %v", roots, got)
				}
			} else {
				gold := f.Town.Gold()
				shopSaveStage(t, screen, 0, 0, true)
				f.Shop.shelves[ShelfMagic] = []ShopItem{{Code: 0xe0e, Kind: 1, Price: 11, Count: 2, WeightPresent: true}}
				screen.shopShelf = ShelfMagic
				screen.shopFromShelf(0, true)
				if len(f.Shop.table) != 2 {
					t.Fatal("the owned and merchant stacks did not reach the table")
				}
				if action == "purchase" {
					screen.shopBuy()
					if f.Town.Gold() != gold-22 || len(f.Shop.table) != 1 {
						t.Fatal("purchase did not charge for the merchant stack once")
					}
				}
			}
			cityProjectionSave(t, f)
		})
	}
}
