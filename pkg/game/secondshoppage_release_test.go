package game

import (
	"fmt"
	"image"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// secondShopPagePoint is the window point of a page control.
func secondShopPagePoint(t *testing.T, app *ui.App, kind string, index int) image.Point {
	t.Helper()
	x, y, err := app.HeadlessShopPoint(kind, index)
	if err != nil {
		t.Fatalf("%s %d: %v", kind, index, err)
	}
	return image.Pt(x, y)
}

// secondShopDrag presses at from, moves to to and releases there.
func secondShopDrag(t *testing.T, app *ui.App, from, to image.Point) {
	t.Helper()
	for _, step := range []struct {
		action string
		at     image.Point
	}{{"press", from}, {"move", from.Add(image.Pt(4, 4))}, {"move", to}, {"release", to}} {
		if err := app.HeadlessPointer(step.action, step.at.X, step.at.Y); err != nil {
			t.Fatal(step.action, err)
		}
	}
}

// secondShopUnits is the purchase's units of the open deal.
func secondShopUnits(c *secondCampaign) int {
	var n int
	for _, it := range c.shop.buying() {
		n += int(it.Count)
	}
	return n
}

// TestReleaseSecondShopPageInput drives each of towns 1, 2 and 3's shop
// pages by pointer: the shelf lists the shown category in the deal's order
// with each item's name and price; a hover shows the item's lines; a click
// takes one unit and a shift click the rest; a drag from the shelf stages a
// unit and a drag from the hero's pack offers one; BUY and SELL settle at
// P per unit and (P+1)/2 per unit (R2-ENGINE-267).
func TestReleaseSecondShopPageInput(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int
	}{{"Town1", 1}, {"Kaarg", 2}, {"Druid", 3}} {
		t.Run(tc.name, func(t *testing.T) {
			secondGameRoot(t)
			var f *FrontEnd
			var app *ui.App
			var s *townScreen
			if tc.id == 1 {
				f, app, s, _ = secondShopTownOne(t)
			} else {
				f, app, s, _ = secondShopLaterTown(t, tc.id)
			}
			secondShopEnter(t, f, app, s)
			c := f.Town.second
			f.Town.gold = 5000000

			// The shown category, in the deal's order; none at the entry.
			if v := s.ShopScreen(); v.Chosen >= 0 || c.shop.category >= 0 {
				t.Fatalf("the entry shows category %d", v.Chosen)
			}
			secondShopActivate(t, f, app, "SHELF 1")
			v := s.ShopScreen()
			shelf := c.shop.shownShelf()
			for i := 0; i < len(v.Shelf) && i < len(shelf); i++ {
				cell, it := v.Shelf[i], shelf[i]
				shown := it.Price
				if key, ok := c.shop.tables.NameKey(it); ok && len(it.Effects) == 0 && it.Table != secondshop.Magic {
					if r, found := f.Table.ItemRecords[key]; found && r.HasPrice {
						shown = int32(r.Price)
					}
				}
				if int(cell.Count) != int(it.Count) || cell.Price != shown || !slices.Equal(cell.Text, s.shopItemName(it)) {
					t.Fatalf("shelf cell %d: count %d price %d text %q, want %+v named %q", i, cell.Count, cell.Price, cell.Text, it, s.shopItemName(it))
				}
			}
			r := v.Layout.ShelfCellRect(0)
			lines, ok := ui.ShopHoverLines(v, r.Min.Add(r.Max).Div(2))
			if !ok || len(lines) == 0 {
				t.Fatal("no tooltip over the first shelf cell")
			}
			if _, ok := ui.ShopHoverLines(v, image.Pt(630, 470)); ok {
				t.Fatal("a tooltip outside every cell")
			}
			t.Logf("tooltip of %q: %q", s.shopItemName(shelf[0]), lines)

			// The quantity choice: one unit, then the rest of the entry.
			k, entry := -1, -1
			for cat := 0; cat < 4 && entry < 0; cat++ {
				if !s.shelfOpen(cat) {
					continue
				}
				secondShopActivate(t, f, app, []string{"SHELF 1", "SHELF 2", "SHELF 3", "SHELF 4"}[cat])
				for i, it := range c.shop.shownShelf() {
					if it.Count >= 2 && i < len(v.Shelf) {
						k, entry = cat, i
						break
					}
				}
			}
			if entry < 0 {
				t.Fatal("no shown entry holds two units")
			}
			before := c.shop.shownShelf()
			want := before[entry]
			at := secondShopPagePoint(t, app, "shelf", entry)
			shopTap(t, app, at, "press", "release")
			if secondShopUnits(c) != 1 || c.shop.shownShelf()[entry].Count != want.Count-1 {
				t.Fatalf("a click took %d units", secondShopUnits(c))
			}
			shopTap(t, app, at, "shift-press", "shift-release")
			// The emptied entry keeps its place as an empty cell (R2-ENGINE-5740).
			remaining := slices.Clone(before)
			remaining[entry].Count = 0
			if secondShopUnits(c) != int(want.Count) {
				t.Fatalf("a shift click left %d of %d units staged", secondShopUnits(c), want.Count)
			}
			if got := c.shop.shownShelf(); !reflect.DeepEqual(got, remaining) {
				t.Fatalf("a shift click left shelf %v, want %v", got, remaining)
			}
			secondShopActivate(t, f, app, "UNDO")
			if secondShopUnits(c) != 0 || !reflect.DeepEqual(c.shop.shownShelf(), before) {
				t.Fatal("UNDO did not return the units")
			}

			// Dragging: shelf to table stages a unit, BUY pays P for it; the
			// hero's pack to the table offers it, SELL credits (P+1)/2.
			// Since the bag goes into the mission and comes back at the next
			// town, a later town's bag already holds the hero's start unit:
			// the purchase is the stack after those held, and the drag sells it.
			gold, held := f.Town.gold, len(c.heroItems())
			secondShopDrag(t, app, at, secondShopPagePoint(t, app, "table", 0))
			if secondShopUnits(c) != 1 {
				t.Fatalf("a drag from the shelf staged %d units", secondShopUnits(c))
			}
			secondShopActivate(t, f, app, "BUY")
			if f.Town.gold != gold-int(want.Price) || len(c.heroItems()) != held+1 {
				t.Fatalf("buy at %d beside %d held: gold %d -> %d, hero %v", want.Price, held, gold, f.Town.gold, c.heroItems())
			}
			gold = f.Town.gold
			secondShopDrag(t, app, secondShopPagePoint(t, app, "pack", f.TownScreen().(*townScreen).packCell(held)), secondShopPagePoint(t, app, "table", 0))
			if len(c.shop.selling()) != 1 || c.shop.selling()[0].Price != want.Price {
				t.Fatalf("a drag from the pack offered %v", c.shop.selling())
			}
			secondShopActivate(t, f, app, "SELL")
			if f.Town.gold != gold+int(shopHalfUp(int64(want.Price))) || len(c.heroItems()) != held {
				t.Fatalf("sale at %d: gold %d -> %d", want.Price, gold, f.Town.gold)
			}
			secondShopWitness(t, app, map[int]string{1: "town1", 2: "town2", 3: "town3"}[tc.id]+"-shop-input")
			t.Logf("town %d: category %d entry %d of %d units; bought at %d, sold for %d", tc.id, k, entry,
				want.Count, want.Price, shopHalfUp(int64(want.Price)))
		})
	}
}

// TestReleaseSecondShopItemsWithoutBagForm counts the items the shipped
// assortment records admit that have no bag form, which no shelf lists: every
// category of the new game's four records and the druid record's fourth
// category with class 4 admitted (R2-ENGINE-331).
func TestReleaseSecondShopItemsWithoutBagForm(t *testing.T) {
	secondGameRoot(t)
	f := secondGameFront(t)
	tables, ok := secondShopTables(f.Table)
	if !ok {
		t.Fatal("no shop tables")
	}
	records := secondshop.NewGameRecords
	druid := records[3][3]
	druid.Mask |= secondShopClass4
	var total, missing int
	seen := map[string]bool{}
	count := func(c secondshop.Category) {
		for _, rnd := range []secondshop.Rand{nil, func() int { return 1 << 30 }} {
			for _, it := range tables.Candidates(c, rnd) {
				if seen[fmt.Sprintf("%+v", it)] {
					continue
				}
				seen[fmt.Sprintf("%+v", it)] = true
				total++
				if _, ok := tables.Instance(it); !ok {
					missing++
					t.Logf("no bag form: %+v", it)
				}
			}
		}
	}
	for _, r := range records {
		for _, c := range r {
			count(c)
		}
	}
	count(druid)
	if total == 0 {
		t.Fatal("the records admit no item")
	}
	t.Logf("assortment candidates: %d distinct items, %d without a bag form", total, missing)
}

// TestReleaseSecondTownShopFullBagRefusesPurchase fills town 1's hero bag to
// the bound the SAVE producer writes and buys one shelf item by pointer: the
// keeper refuses before any gold moves, the item stays on the table, and
// the campaign still exports a SAV.
func TestReleaseSecondTownShopFullBagRefusesPurchase(t *testing.T) {
	secondGameRoot(t)
	f, app, s, _ := secondShopTownOne(t)
	secondShopEnter(t, f, app, s)
	c := f.Town.second
	tables, ok := secondShopTables(f.Table)
	if !ok {
		t.Fatal("the install's shop tables")
	}
	units, ok := tables.Units(secondshop.Item{Table: secondshop.Magic, Row: 70, Count: maxSecondBagUnits, Price: 83})
	if !ok {
		t.Fatal("potion row 70 has no bag form")
	}
	*c.heroBag() = units
	if err := captureSecondCampaign(c).validate(); err != nil {
		t.Fatal("a full bag does not save:", err)
	}
	f.Town.gold = 5000
	secondShopActivate(t, f, app, "ITEM 1", "BUY")
	if f.Town.gold != 5000 || len(*c.heroBag()) != maxSecondBagUnits || secondShopUnits(c) != 1 {
		t.Fatalf("purchase past the bound: gold %d bag %d pending %d", f.Town.gold, len(*c.heroBag()), secondShopUnits(c))
	}
	// The shop refuses SAVE; ask from the square.
	defer recordOnSquare(f)()
	snap, label, err := f.Snapshot(false)
	if err == nil {
		_, err = f.ExportCurrentSave(snap, label)
	}
	if err != nil {
		t.Fatalf("SAVE after the refused purchase: %v", err)
	}
}

// TestReleaseSecondTownShopBookPartialBuy clicks two shelf books of town 1 by
// pointer, one copy of each there (R2-ENGINE-5199), and buys with gold for the
// first: the whole purchase is refused, so the gold is kept, the bag stays
// empty and both books stay pending (R2-ENGINE-269).
func TestReleaseSecondTownShopBookPartialBuy(t *testing.T) {
	secondGameRoot(t)
	f, app, s, _ := secondShopTownOne(t)
	secondShopEnter(t, f, app, s)
	c := f.Town.second
	*c.heroBag() = nil
	shown := func() []int {
		var at []int
		for i, it := range c.shop.shownShelf() {
			if it.Table != secondshop.Book || it.Count == 0 || it.Price <= 0 {
				continue
			}
			if it.Count != 1 {
				t.Fatalf("book spell %d lies there %d times", it.Spell, it.Count)
			}
			at = append(at, i)
		}
		return at
	}
	for k := 0; k < 4 && len(shown()) < 2; k++ {
		if s.shelfOpen(k) {
			secondShopActivate(t, f, app, []string{"SHELF 1", "SHELF 2", "SHELF 3", "SHELF 4"}[k])
		}
	}
	if len(shown()) < 2 {
		t.Fatal("town 1's shelves hold no two books")
	}
	book := c.shop.shownShelf()[shown()[0]]
	f.Town.gold = int(book.Price)
	for range 2 {
		entry := shown()[0]
		s.ShopScroll(ui.ShopWheelShelf, (entry-s.shelfBase)/2)
		shopTap(t, app, secondShopPagePoint(t, app, "shelf", entry-s.shelfBase), "press", "release")
	}
	if len(c.shop.Table()) != 2 {
		t.Fatalf("two books staged as %d places", len(c.shop.Table()))
	}
	secondShopActivate(t, f, app, "BUY")
	if f.Town.gold != int(book.Price) || len(*c.heroBag()) != 0 || secondShopUnits(c) != 2 {
		t.Fatalf("book spell %d at %d: gold %d bag %d pending %d", book.Spell, book.Price, f.Town.gold, len(*c.heroBag()), secondShopUnits(c))
	}
}

// TestReleaseSecondTownShopTableHoldsFive fills town 1's five places by
// pointer: a sixth distinct lot is refused, a joining unit admitted, the
// wheel turns nothing, return and UNDO free places, BUY settles.
func TestReleaseSecondTownShopTableHoldsFive(t *testing.T) {
	secondGameRoot(t)
	f, app, s, _ := secondShopTownOne(t)
	secondShopEnter(t, f, app, s)
	c := f.Town.second
	f.Town.gold = 100000
	cells := len(s.ShopScreen().Shelf)
	stack, others := -1, []int(nil)
	for cat := 0; cat < 4 && stack < 0; cat++ {
		if !s.shelfOpen(cat) {
			continue
		}
		secondShopActivate(t, f, app, []string{"SHELF 1", "SHELF 2", "SHELF 3", "SHELF 4"}[cat])
		stack, others = -1, nil
		for i, it := range c.shop.shownShelf() {
			switch {
			case i >= cells || it.Count < 1:
			case stack < 0 && it.Count >= 2 && secondshop.Stacking.Merges(it, it):
				stack = i
			default:
				others = append(others, i)
			}
		}
		if len(others) < 3 {
			stack = -1
		}
	}
	if stack < 0 {
		t.Fatal("no shown category holds a stackable entry of two units beside three other entries")
	}
	var bag []sim.ItemInstance
	keys := map[string]bool{}
	for _, list := range c.shop.stock() {
		for _, it := range list {
			it.Count = 1
			key := fmt.Sprintf("%d/%d/%d/%d/%d/%v", it.Table, it.Row, it.Class, it.Material, it.Spell, it.Effects)
			if units, ok := c.shop.tables.Units(it); ok && !keys[key] && len(keys) < 3 {
				keys[key], bag = true, append(bag, units...)
			}
		}
	}
	if len(bag) != 3 {
		t.Fatalf("the stock holds %d distinct bag items, want 3", len(bag))
	}
	*c.heroBag() = bag
	shelf := func(i int) image.Point { return secondShopPagePoint(t, app, "shelf", i) }
	pack := func() image.Point { return secondShopPagePoint(t, app, "pack", s.packCell(0)) }
	places := func(want, bag int, what string) {
		t.Helper()
		if got := len(c.shop.Table()); got != want || len(*c.heroBag()) != bag || s.ShopScreen().TableOffset != 0 {
			t.Fatalf("%s: table %d places (want %d), bag %d (want %d), strip from %d", what, got, want, len(*c.heroBag()), bag, s.ShopScreen().TableOffset)
		}
	}
	offerFirst := func() { secondShopDrag(t, app, pack(), secondShopPagePoint(t, app, "table", 0)) }
	tap := func(at image.Point) { shopTap(t, app, at, "press", "release") }
	tap(shelf(stack))
	offerFirst()
	tap(shelf(others[0]))
	offerFirst()
	tap(shelf(others[1]))
	places(ShopTablePlaces, 1, "five mixed lots")
	sixth := c.shop.shownShelf()[others[2]].Count
	shopTap(t, app, shelf(others[2]), "press", "release")
	offerFirst()
	places(ShopTablePlaces, 1, "a sixth distinct lot")
	if c.shop.shownShelf()[others[2]].Count != sixth {
		t.Fatalf("the refused lot left the shelf: %d of %d", c.shop.shownShelf()[others[2]].Count, sixth)
	}
	shopTap(t, app, shelf(stack), "press", "release")
	places(ShopTablePlaces, 1, "a joining unit at capacity")
	// The two offers stand before it (R2-ENGINE-6419).
	if got := c.shop.Table()[2].ShopItem.Count; got != 2 {
		t.Fatalf("the stackable place holds %d units after the joining unit", got)
	}
	secondShopWitness(t, app, "table-five")
	strip := secondShopPagePoint(t, app, "table", 2)
	if got := s.ShopScreen().Layout.WheelAt(strip); got != ui.ShopWheelNone {
		t.Fatalf("the wheel over the table turns region %d", got)
	}
	for _, wheel := range []string{"wheel-up", "wheel-down", "wheel-down"} {
		if err := app.HeadlessPointer(wheel, strip.X, strip.Y); err != nil {
			t.Fatal(wheel, err)
		}
		places(ShopTablePlaces, 1, wheel)
	}
	table, v := c.shop.Table(), s.ShopScreen()
	for i, cell := range v.Table {
		if !cell.Occupied() || int32(cell.Count) != table[i].ShopItem.Count || !slices.Equal(cell.Text, s.row.label(table[i].ShopItem.Instance())) {
			t.Fatalf("cell %d shows %q of %d, place %d holds %d", i, cell.Text, cell.Count, i, table[i].ShopItem.Count)
		}
	}
	mine := slices.IndexFunc(table, func(p ShopPlace) bool { return p.Mine })
	for range 2 {
		tap(secondShopPagePoint(t, app, "table", mine))
	}
	places(ShopTablePlaces-1, 2, "a returned place")
	offerFirst()
	places(ShopTablePlaces, 1, "the lot after a return")
	secondShopActivate(t, f, app, "UNDO")
	places(0, 3, "undo")
	if c.shop.shownShelf()[stack].Count < 2 || c.shop.shownShelf()[others[0]].Count < 1 {
		t.Fatalf("undo left the shelf %v", c.shop.shownShelf())
	}
	price := c.shop.shownShelf()[others[2]].Price
	shopTap(t, app, shelf(others[2]), "press", "release")
	places(1, 3, "the lot after undo")
	gold := f.Town.gold
	secondShopActivate(t, f, app, "BUY")
	places(0, 4, "BUY")
	if f.Town.gold != gold-int(price) {
		t.Fatalf("BUY at %d: gold %d -> %d", price, gold, f.Town.gold)
	}
}
