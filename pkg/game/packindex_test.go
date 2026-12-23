package game

import (
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// In the second game's shop an equip leaves the bag's insert index at its
// stack's place; each purchase enters there, before the earlier one
// (R2-ENGINE-404), and keeps the index. The index crosses a town SAVE and
// LOAD, by the engine's document and by the original's records alone, the
// way into a mission and the way home, also over a won mission.
func TestSecondShopPurchaseEntersTheBagAtItsInsertIndex(t *testing.T) {
	first := sim.ItemInstance{Code: 0x0e00 | 70, Kind: 3, Price: 83}
	s, c := secondDollShop(t, secondDollStaff, secondDollAxe, first)
	s.ShopDrag(secondDollPack(s, 1), ui.ShopControl{Kind: ui.ShopControlDoll})
	buy := func(rack int) uint16 {
		t.Helper()
		before := shopMemberCodes(*c.heroBag())
		s.click(ui.ShopControlShelfPick, rack)
		s.click(ui.ShopControlShelfCell, 0)
		s.click(ui.ShopControlButton, 1)
		after := shopMemberCodes(*c.heroBag())
		if len(after) != len(before)+1 || !slices.Equal(after[2:], before[1:]) || after[0] != before[0] {
			t.Fatalf("a purchase made the bag %#04x of %#04x, want it at place 1", after, before)
		}
		return after[1]
	}
	s.sess.Town.gold = 5000
	armour := buy(0)
	book := buy(3)
	want := []uint16{secondDollStaff.Code, book, armour, first.Code}
	if got := shopMemberCodes(*c.heroBag()); armour == book || !slices.Equal(got, want) || c.party[0].PackIndex != 2 {
		t.Fatalf("the bag is %#04x with index %d, want %#04x", got, c.party[0].PackIndex, want)
	}

	f, _, _ := secondCampaignFixtureFiles(t, false)
	f.Table = s.in.Table
	f.Carried = mapload.CloneParty(s.sess.Carried[:1])
	c.current, c.available, c.room = partyPlace{2, 1}, []partyPlace{{2, 1}, {1, 10}}, secondTownSquare
	c.bank[768] = 10
	f.Town.second, f.Town.gold = c, s.sess.Town.gold
	snap, label, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(snap, label)
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string][]byte{"the engine's document": raw, "the records alone": withoutEngineDocument(t, raw)} {
		cold := coldSecondTown(t, file)
		if got := shopMemberCodes(*cold.Town.second.heroBag()); !slices.Equal(got, want) || cold.Town.second.heroMember().PackAt() != 2 {
			t.Fatalf("%s: the bag is %#04x with index %d, want %#04x with 2", name, got, cold.Town.second.heroMember().PackAt(), want)
		}
		home := cold.CampaignSession.partyItems(cold.Table)
		home.leaveLocation()
		if at := cold.Carried[secondHeroIndex(cold.Carried)].PackAt(); at != 2 || cold.Town.second.heroMember().PackAt() != 0 {
			t.Fatalf("%s: the hero's pack enters a mission with index %d, want 2", name, at)
		}
		if err := home.arriveTown(); err != nil {
			t.Fatal(err)
		}
		if at := cold.Town.second.heroMember().PackAt(); at != 2 {
			t.Fatalf("%s: the bag comes home with index %d, want 2", name, at)
		}
	}

	// A real win leaves the emptied bag a second time before the town takes the
	// pack home: the place a drink set in the mission stays the next purchase's.
	won, app, screen, _ := secondBagFront(t, []sim.ItemInstance{secondBagArmour, secondBagPotion, secondBagWeapon})
	secondBagPotionTable(won)
	secondBagEnter(t, won, app, screen)
	secondBagDrink(t, won.live, secondBagPotion.Code, 30, func() { won.live.tick() })
	secondBagWin(t, won, 10)
	screen.enterLocation(partyPlace{kind: placeTown, id: 2})
	c = won.Town.second
	home := shopMemberCodes(*c.heroBag())
	at := slices.Index(home, secondBagWeapon.Code)
	if at < 1 || int(c.heroMember().PackAt()) != at+1 {
		t.Fatalf("after the win the bag is %#04x with index %d, want the place before %#04x", home, c.heroMember().PackAt(), secondBagWeapon.Code)
	}
	c.shop = secondShopSample().shop
	page := secondShopPage(c, 5000)
	page.click(ui.ShopControlShelfPick, 0)
	page.click(ui.ShopControlShelfCell, 0)
	page.click(ui.ShopControlButton, 1)
	got := shopMemberCodes(*c.heroBag())
	if len(got) != len(home)+1 || !slices.Equal(slices.Delete(slices.Clone(got), at, at+1), home) || got[at] == home[at] {
		t.Fatalf("after the win a purchase made the bag %#04x of %#04x, want it at place %d", got, home, at)
	}
}
