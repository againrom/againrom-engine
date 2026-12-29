package game

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func openHeadlessSecondShop(t *testing.T) (*FrontEnd, *ui.App, *townScreen, *secondCampaign) {
	t.Helper()
	f, app, s := secondNewGameOnBoundScreen(t)
	c := secondShopSample()
	c.current = secondTown(2)
	f.Town.second = c
	d := s.townDescription()
	s.composed.art[d.Town+"/square"] = &townRoomArt{scene: &town.Art{}}
	s.composed.art[d.Town+"/shop"] = &townRoomArt{scene: &town.Art{}}
	square := headlessAppSnapshot(f, app)
	if square.TownPlace != "square" || square.town == nil || square.town.ID != 2 || len(square.town.Art) == 0 || square.Shop != nil {
		t.Fatalf("square %q town %+v shop %+v", square.TownPlace, square.town, square.Shop)
	}
	c.room = secondTownShop
	return f, app, s, c
}

func TestHeadlessSecondTownReadsTheOpenShop(t *testing.T) {
	f, app, _, c := openHeadlessSecondShop(t)
	ware, potion := c.shop.shelves[0][0].Code, mapload.CodeOf((*c.heroBag())[0])
	if !c.shop.take(0) {
		t.Fatal("could not stage the armour")
	}
	got := headlessAppSnapshot(f, app)
	if got.town == nil || got.town.ID != 2 || got.Shop == nil || len(got.Shop.Table) != 1 || got.Shop.Table[0].Code != ware {
		t.Fatalf("town %+v shop %+v", got.town, got.Shop)
	}
	for _, cell := range []HeadlessShopPointRef{
		{Surface: "shelf", Code: &ware},
		{Surface: "table", Code: &ware},
		{Surface: "pack", Code: &potion},
	} {
		point := HeadlessPoint{Shop: &cell}
		if _, _, err := point.resolve(f, app); err != nil {
			t.Fatalf("%s by code: %v", cell.Surface, err)
		}
	}
	want := HeadlessShopAssertion{Table: []HeadlessShopCarryClause{{Code: ware}}, Carries: []HeadlessShopCarryClause{{Code: potion}}}
	if err := runHeadlessStep(f, app, HeadlessStep{Command: "assert_shop", Shop: &want}, nil); err != nil {
		t.Fatal(err)
	}
	buttons := 0
	for _, line := range app.HeadlessTextLines() {
		if line.Place == "button" {
			buttons++
		}
	}
	if buttons != 4 {
		t.Fatalf("got %d shop buttons, want four", buttons)
	}
	if err := app.HeadlessActivate("missing"); err == nil || !strings.Contains(err.Error(), f.Words.ShopBuy) {
		t.Fatalf("missing shop button gave %v", err)
	}
	if err := app.HeadlessActivate(f.Words.ShopUndo); err != nil || len(c.shop.Table()) != 0 {
		t.Fatalf("undo left %+v, error %v", c.shop.Table(), err)
	}
}

func TestHeadlessShopSelectsVisibleFullCode(t *testing.T) {
	t.Run("scrolled pack", func(t *testing.T) {
		f, app, s, c := openHeadlessSecondShop(t)
		cheap := sim.ItemInstance{Code: 0x0e46, Kind: 3, Price: 100}
		dear := cheap
		dear.Price = 200
		*c.heroBag() = []sim.ItemInstance{cheap, dear, secondStackAxe, secondStackStaff, secondStackRing}
		s.scrollPack(1, len(s.shopPackStacks()), s.shopPartyMember(s.shopMemberIndex()))
		if s.packBase != 1 {
			t.Fatal("pack did not scroll")
		}
		var at HeadlessPoint
		if err := json.Unmarshal([]byte(`{"shop":{"surface":"pack","code":3654}}`), &at); err != nil {
			t.Fatal(err)
		}
		first := HeadlessPoint{Shop: &HeadlessShopPointRef{Surface: "pack", Index: 0}}
		x, y, err := first.resolve(f, app)
		if err != nil {
			t.Fatal(err)
		}
		if px, py, err := at.resolve(f, app); err != nil || px != x || py != y {
			t.Fatalf("potion at %d,%d, want cell zero at %d,%d: %v", px, py, x, y, err)
		}
		for _, action := range []string{"shift-press", "shift-release"} {
			if err := runHeadlessStep(f, app, HeadlessStep{Command: "pointer", Action: action, At: &at}, nil); err != nil {
				t.Fatal(err)
			}
		}
		if table := c.shop.Table(); len(table) != 1 || table[0].ShopItem.Price != dear.Price {
			t.Fatalf("wanted the visible potion on the counter, got %+v", table)
		}
	})
	t.Run("scrolled shelf and counter", func(t *testing.T) {
		f, app, s, c := openHeadlessSecondShop(t)
		if !c.shop.take(0) {
			t.Fatal("could not stage the armour")
		}
		c.shop.shelves[0] = slices.Repeat(c.shop.shelves[0], len(ui.ShopScreenView{}.Shelf)+2)
		c.shop.table = slices.Repeat(c.shop.Table(), len(ui.ShopScreenView{}.Table)+1)
		shop := headlessAppSnapshot(f, app).Shop
		if shop == nil || len(shop.Table) == 0 {
			t.Fatal("no armour on the counter")
		}
		s.scrollShelf(1)
		s.tableBase = s.tableScrollMax()
		if s.shelfBase == 0 || s.tableBase == 0 {
			t.Fatal("shelf or counter did not scroll")
		}
		for _, surface := range []string{"shelf", "table"} {
			at := HeadlessPoint{Shop: &HeadlessShopPointRef{Surface: surface, Code: &shop.Table[0].Code}}
			if _, _, err := at.resolve(f, app); err != nil {
				t.Fatalf("%s: %v", surface, err)
			}
		}
	})
	t.Run("added material", func(t *testing.T) {
		f, app, _, c := openHeadlessSecondShop(t)
		axe := sim.ItemInstance{Code: 257, Own: 1, Kind: 2, Price: 90}
		*c.heroBag() = []sim.ItemInstance{axe}
		c.heroMember().Worn[0], c.heroMember().WornItems[0] = axe.Code, axe
		f.Carried = c.party
		c.shop.shelves[0] = []ShopItem{shopItemFromInstance(axe, 2)}
		if !c.shop.take(0) {
			t.Fatal("could not stage the axe")
		}
		got := headlessAppSnapshot(f, app).Shop
		if got == nil || len(got.Table) != 1 || uint32(got.Table[0].Code) != 65793 ||
			len(got.Carried) != 1 || uint32(got.Carried[0]) != 65793 || uint32(got.Worn[0]) != 65793 || uint32(got.Doll[0]) != 65793 {
			t.Fatalf("capture lost the added material: %+v", got)
		}
		var cells []HeadlessShopPointRef
		if err := json.Unmarshal([]byte(`[{"code":257},{"code":65793}]`), &cells); err != nil {
			t.Fatal(err)
		}
		for _, surface := range []string{"shelf", "pack", "table"} {
			for i, cell := range cells {
				cell.Surface = surface
				at := HeadlessPoint{Shop: &cell}
				if _, _, err := at.resolve(f, app); (err == nil) != (i == 1) {
					t.Fatalf("%s code %d: %v", surface, *cell.Code, err)
				}
			}
		}
		var want HeadlessShopAssertion
		if err := json.Unmarshal([]byte(`{"table":[{"code":257,"absent":true},{"code":65793,"count":1}],
			"carries":[{"code":65793}],"worn":[{"slot":1,"code":65793}],"doll":[{"slot":1,"code":65793}]}`), &want); err != nil {
			t.Fatal(err)
		}
		step := HeadlessStep{Command: "assert_shop", Shop: &want}
		if err := runHeadlessStep(f, app, step, nil); err != nil {
			t.Fatal(err)
		}
		want.Table[0].Absent = false
		if err := runHeadlessStep(f, app, step, nil); err == nil {
			t.Fatal("the added material counted as the base axe")
		}
	})
}

// A second-game town screen is bound before NEW GAME makes the campaign: the
// application holds the screen it was given when it was made, and NEW GAME
// starts the campaign on that screen. Its shop page still trades with the
// campaign's one shop.
func TestSecondTownScreenBoundBeforeNewGameTradesWithTheCampaignShop(t *testing.T) {
	f, _, screen := secondNewGameOnBoundScreen(t)
	if screen.deal() != &f.Town.second.shop {
		t.Fatal("the shop page trades with another deal than the campaign's shop")
	}
}

// secondNewGameOnBoundScreen runs NEW GAME on the town screen the
// application was made with.
func secondNewGameOnBoundScreen(t *testing.T) (*FrontEnd, *ui.App, *townScreen) {
	t.Helper()
	f, app, screen := secondCampaignFixture(t, true)
	if screen.deal() != nil || screen.AtTownShop() {
		t.Fatal("a town screen with no campaign shows or trades with a shop")
	}
	if err := app.HeadlessActivate("new game"); err != nil || app.Screen() != ui.ScreenTown || f.Town.second == nil {
		t.Fatal("new game", err, app.Screen())
	}
	return f, app, screen
}

// Asking whether the shop room shows leaves the new campaign as NEW GAME
// made it.
func TestSecondTownShopQuestionLeavesTheNewCampaign(t *testing.T) {
	f, _, screen := secondNewGameOnBoundScreen(t)
	c := f.Town.second
	for i := 0; i < 3; i++ {
		if screen.AtTownShop() {
			t.Fatal("the square shows the shop room")
		}
	}
	if !holdsNewSecondCampaign(f) {
		t.Fatalf("asking for the shop room changed the new campaign: shop location %d", c.shop.location)
	}
}

// A town SAV loaded from the main menu, with no New Game before it, runs
// on the town screen the application was made with: its shop page trades
// with the loaded campaign's one shop.
func TestSecondTownScreenBoundBeforeLoadTradesWithTheCampaignShop(t *testing.T) {
	raw := identityTownSave(t)
	cold, _, screen := secondCampaignFixtureFiles(t, false, identityNames())
	cold.Table = identityDollTable()
	if screen.deal() != nil {
		t.Fatal("a town screen with no campaign trades with a shop")
	}
	if _, town, err := cold.RestoreOriginal(raw); err != nil || !town || cold.Town.second == nil {
		t.Fatal("town LOAD", town, err)
	}
	if screen.deal() != &cold.Town.second.shop {
		t.Fatal("after LOAD the shop page trades with another deal than the campaign's shop")
	}
}

// Sleep draws the stock for the party's town even when the shop was last
// drawn for no town, as in a new campaign whose shop was never entered.
func TestSecondInnSleepDrawsForThePartysTown(t *testing.T) {
	for _, id := range []int{1, 2, 3} {
		f, s := sleepTown(id)
		c := f.Town.second
		c.shop.location, c.shop.filled, c.shop.shelves = 0, 0, [shopShelfCount][]ShopItem{}
		chooseSleep(t, s)
		if c.shop.location != id || c.shop.filled != id || len(c.shop.shelves[3]) == 0 {
			t.Fatalf("town %d Sleep: location %d, filled %d, %d entries", id, c.shop.location, c.shop.filled, len(c.shop.shelves[3]))
		}
	}
}
