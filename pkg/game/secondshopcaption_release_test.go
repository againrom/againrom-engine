package game

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"againrom/pkg/secondshop"
	"againrom/pkg/ui"
)

// shelfStockKind is what a shelf's items are.
type shelfStockKind int

const (
	holdsNothing shelfStockKind = iota
	holdsArmour
	holdsWeapons
	holdsEnchanted
	holdsMagicAndBooks
	holdsArmourAndWeapons
	holdsMagic
	holdsBooks
	holdsMixed
)

func (h shelfStockKind) String() string {
	return [...]string{"nothing", "armour and shields", "weapons", "enchanted equipment", "magic items and books",
		"armour with some weapons", "magic items", "books", "mixed"}[h]
}

func classifyShelf(items []secondshop.Item) shelfStockKind {
	if len(items) == 0 {
		return holdsNothing
	}
	var armour, weapon, magic, book, plain, spelled int
	for _, it := range items {
		switch it.Table {
		case secondshop.Armor, secondshop.Shield:
			armour++
		case secondshop.Weapon:
			weapon++
		case secondshop.Magic:
			magic++
		case secondshop.Book:
			book++
		}
		if it.Table == secondshop.Armor || it.Table == secondshop.Shield || it.Table == secondshop.Weapon {
			if len(it.Effects) > 0 {
				spelled++
			} else {
				plain++
			}
		}
	}
	switch {
	case magic > 0 && book > 0 && armour+weapon == 0:
		return holdsMagicAndBooks
	case magic > 0 && book+armour+weapon == 0:
		return holdsMagic
	case book > 0 && magic+armour+weapon == 0:
		return holdsBooks
	case armour+weapon > 0 && magic+book == 0 && plain == 0 && spelled > 0:
		return holdsEnchanted
	case armour > 0 && weapon == 0 && magic+book == 0:
		return holdsArmour
	case weapon > 0 && armour == 0 && magic+book == 0:
		return holdsWeapons
	case armour > 0 && weapon > 0 && magic+book == 0:
		return holdsArmourAndWeapons
	}
	return holdsMixed
}

// captionSlot is each town's main text line for a kind of stock
// (R2-ENGINE-709).
var captionSlot = map[int]map[shelfStockKind]int{
	1: {holdsArmour: 62, holdsWeapons: 63, holdsEnchanted: 64, holdsMagic: 64, holdsMagicAndBooks: 65, holdsBooks: 65},
	2: {holdsArmour: 278, holdsEnchanted: 279, holdsMagicAndBooks: 280, holdsBooks: 280, holdsWeapons: 281},
	3: {holdsArmourAndWeapons: 274, holdsMagicAndBooks: 276, holdsBooks: 276},
}

// secondShelfCaptionWant is each town's shelves: their stock and caption line.
var secondShelfCaptionWant = map[int][4]struct {
	holds shelfStockKind
	slot  int
}{
	1: {{holdsArmour, 62}, {holdsWeapons, 63}, {holdsEnchanted, 64}, {holdsMagicAndBooks, 65}},
	2: {{holdsArmour, 278}, {holdsEnchanted, 279}, {holdsMagicAndBooks, 280}, {holdsWeapons, 281}},
	3: {{holdsArmourAndWeapons, 274}, {holdsEnchanted, 275}, {holdsMagicAndBooks, 276}, {holdsEnchanted, 277}},
}

// TestReleaseSecondShopShelfCaptions hovers every shown shelf of the three
// second-game shops and requires the caption that names what the shelf holds.
func TestReleaseSecondShopShelfCaptions(t *testing.T) {
	for _, id := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("town %d", id), func(t *testing.T) {
			secondGameRoot(t)
			var f *FrontEnd
			var app *ui.App
			var s *townScreen
			if id == 1 {
				f, app, s, _ = secondShopTownOne(t)
			} else {
				f, app, s, _ = secondShopLaterTown(t, id)
			}
			c := f.Town.second
			if id == 3 {
				c.bank[770] = 1
				c.talkTo(innOffer{kind: 0, npc: 675, topic: 78})
				c.shop.filled = 0
			}
			secondShopEnter(t, f, app, s)
			if id == 1 {
				for _, p := range []struct{ x, y, shelf int }{
					{435, 140, 0}, {410, 190, 0}, {385, 255, 0}, {370, 190, 0},
					{200, 180, 1}, {240, 240, 1}, {255, 200, 1}, {280, 90, 3}, {350, 60, 2},
				} {
					other := (p.shelf + 1) % 4
					secondShopActivate(t, f, app, fmt.Sprintf("SHELF %d", other+1))
					if got := s.ShopScreen().Chosen; got != other {
						t.Fatalf("start the click on shelf %d, got %d", other, got)
					}
					at := image.Pt(p.x, p.y)
					shopTap(t, app, at, "press", "release")
					if got := s.ShopScreen().Chosen; got != p.shelf {
						t.Errorf("click at %v selected shelf %d, map that room point to %d", at, got, p.shelf)
					}
				}
			}
			captions := map[string]int{}
			for k := 0; k < 4; k++ {
				want := secondShelfCaptionWant[id][k]
				secondShopActivate(t, f, app, fmt.Sprintf("SHELF %d", k+1))
				x, y, err := app.HeadlessShopPoint("shelf_pick", k)
				if err != nil {
					t.Fatalf("shelf %d is not shown: %v", k, err)
				}
				if err := app.HeadlessPointer("hover", x, y); err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 80; i++ {
					if err := app.HeadlessStep(); err != nil {
						t.Fatal(err)
					}
				}
				var items []secondshop.Item
				for _, it := range s.deal().Shelf(ShopShelf(k)) {
					items = append(items, secondItem(it))
				}
				holds := classifyShelf(items)
				hover := strings.Fields(routeText(strings.Join(app.HeadlessTooltipLines(), " ")))
				text := strings.Fields(routeText(f.Words.Hover[want.slot]))
				t.Logf("town %d shelf %d holds %v (%d items), hovers %q, line %d is %q", id, k, holds, len(items), strings.Join(hover, " "), want.slot, strings.Join(text, " "))
				if holds != want.holds {
					t.Errorf("town %d shelf %d holds %v, want %v", id, k, holds, want.holds)
				}
				if got := strings.Join(hover, " "); got != strings.Join(text, " ") {
					t.Errorf("town %d shelf %d hovers %q, want line %d %q", id, k, got, want.slot, strings.Join(text, " "))
				}
				if named, ok := captionSlot[id][holds]; ok && named != want.slot {
					t.Errorf("town %d shelf %d: stock %v is named by line %d, the table wants %d", id, k, holds, named, want.slot)
				}
				captions[strings.Join(hover, " ")]++
			}
			// Loss control: one caption repeated fails.
			if len(captions) < 3 {
				t.Errorf("town %d shows %d distinct captions: %v", id, len(captions), captions)
			}
		})
	}
}
