package game

import (
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The goods of a map's Shop are the World's (sim.ShopStock): one stock for the
// customers of every player. The driver draws them, and a page shows them and
// sends with a deal what the deal does to them.

// launchOptions are the host's launch options both worlds of a network session
// run by.
type launchOptions struct {
	SmoothRegen bool
	// ShopStock is the stock multiplier (DIV-3960).
	ShopStock int32
	// MapDebug lets every player of the session open the debug mode of the
	// map. It is display alone; a host that does not name it allows none.
	MapDebug bool
}

func (s *runtimeSwitches) launchOptions() launchOptions {
	return launchOptions{SmoothRegen: s.smoothRegen, ShopStock: s.shopStockMultiplier, MapDebug: s.netMapDebug}
}

// firstMapShop is the first game's Shop at structure under its own value cap.
func firstMapShop(m *alm.Map, structure sim.StructureID, _ int) *Shop {
	ceiling, ok := mapShopCeiling(m, structure)
	if !ok {
		return nil
	}
	return NewShop(ceiling)
}

// secondMapShop is the second game's Shop at structure: town's new-game record,
// or the structure's own.
func secondMapShop(m *alm.Map, structure sim.StructureID, town int) *Shop {
	s := newSecondShop()
	s.location = town
	if rec, ok := mapShopRecord(m, structure); ok {
		s.setRecord(town, rec)
	}
	return &s
}

// mapShop is the Shop at structure without goods, as its page and its draw take
// it. An Inn's page holds one too and shows no goods.
func (mw *mapWorld) mapShop(structure sim.StructureID, town int) *Shop {
	if mw == nil || mw.mission == nil || mw.mission.state == nil {
		return nil
	}
	shop := mw.files().mapShop(mw.mission.state.Map, structure, town)
	if shop == nil {
		return nil
	}
	shop.tbl, shop.stockMultiplier, shop.placed = mw.mission.table, mw.shopStock, true
	if shop.profile().rawStream {
		tables, ok := secondShopTables(shop.tbl)
		if !ok {
			shop.location = 0
		}
		shop.tables = tables
	}
	shop.filled = shop.location
	return shop
}

// drawMapShop draws the goods of the World's Shop s anew from its record. The
// seed is read from the World, so every machine of a session draws the same.
func (mw *mapWorld) drawMapShop(s sim.ShopStock) {
	shop := mw.mapShop(s.Structure, s.Town)
	if shop == nil {
		return
	}
	seed := shopExtraRollSeed(int64(mw.world.RandomState()) ^ int64(s.Structure)<<32 ^ int64(mw.world.Tick()))
	shop.drawSeed = seed
	shop.refill(shopArrival{tables: shop.tables, table: shop.tbl, multiplier: shop.stockMultiplier, location: shop.location, draw: seededShopDraw(seed)})
	mw.stockMapShop(s.Structure, shop.tbl, shop.worldShelves())
}

// stockMapShop puts shelves in the World's Shop and tells the World what each
// thing on them weighs: a drawn thing may be none the map holds.
func (mw *mapWorld) stockMapShop(id sim.StructureID, t *mapload.Table, shelves [sim.ShopShelves][]sim.ItemStack) {
	var codes []uint16
	for _, shelf := range shelves {
		for _, cell := range shelf {
			codes = append(codes, cell.Code)
		}
	}
	mapload.DeclareCodeWeights(mw.world, t, codes)
	mw.world.StockShop(id, shelves)
}

// enterMapShop draws the goods for v's unit when it is the only one inside and
// the first shelf is empty (SHOP-173, R2-ENGINE-471).
func (mw *mapWorld) enterMapShop(v sim.BuildingVisit) {
	if s, ok := mw.world.ShopStock(v.Structure); ok && v.Class == sim.VisitShop && len(s.Shelves[0]) == 0 &&
		len(s.Guests) != 0 && s.Guests[0] == v.Entity {
		mw.drawMapShop(s)
	}
}

// shopTickPeriod is the whole-tick (Session +0) period of the session Shop
// tick: 180 world passes, 2880 sub-ticks, about three minutes at the second
// game's 62 ms sub-tick (R2-ENGINE-4238, R2-ENGINE-778).
const shopTickPeriod = 180

// tickShops is the session Shop tick, run after each step: at each whole-tick
// multiple of the period every stock holds one more waiting refill, and a
// waiting refill draws the goods anew once nobody is inside (R2-ENGINE-4238).
func (mw *mapWorld) tickShops() {
	if mw == nil || mw.world == nil || mw.mission == nil || !mw.mission.buildings.visits {
		return
	}
	if full, ran := mw.world.WorldPassJustRan(); ran && int32(full)%shopTickPeriod == 0 {
		mw.world.AgeShops()
	}
	for _, id := range mw.world.ShopsToRefill() {
		if s, ok := mw.world.ShopStock(id); ok {
			mw.drawMapShop(s)
		}
	}
}

// worldUnits is n units of i as the World's shelves hold them.
func worldUnits(i ShopItem, n int32) sim.ItemStack {
	i.ObjectID = 0
	return sim.StackItem(i.Instance().WithInnMarked(false).WithHandMark(0), uint32(n))
}

// worldTable is the Shop's goods on the table, by the shelf they come from.
func (s *Shop) worldTable() (out []sim.ShopCell) {
	for _, p := range s.tableLots() {
		if k := int(p.From); !p.Mine && !sim.EmptyShopPlace(p.ShopItem.Count) && k >= 0 && k < sim.ShopShelves {
			out = append(out, sim.ShopCell{Shelf: k, At: p.fromAt - 1, Units: worldUnits(p.ShopItem, p.ShopItem.Count)})
		}
	}
	return out
}

func (s *Shop) tableLots() []ShopPlace {
	r := s.rules()
	var lots []ShopPlace
	for _, p := range s.table {
		lots = append(lots, p.lots(r)...)
	}
	return lots
}

// worldShelves is the Shop's goods as the World holds them, with the places
// they lie on the table in back on their shelves.
func (s *Shop) worldShelves() (out [sim.ShopShelves][]sim.ItemStack) {
	keepEmpty := s.profile().keepsEmptyShopPlaces
	for k, shelf := range s.shelves {
		for _, i := range shelf {
			if k < len(out) && (!sim.EmptyShopPlace(i.Count) || keepEmpty && i.Code != 0) {
				out[k] = append(out[k], worldUnits(i, max(i.Count, 0)))
			}
		}
	}
	return shelved(out, s.worldTable())
}

// shelved is out with cells returned to their places or behind the goods of
// their shelves.
func shelved(out [sim.ShopShelves][]sim.ItemStack, cells []sim.ShopCell) [sim.ShopShelves][]sim.ItemStack {
	for _, c := range cells {
		if c.At >= 0 && c.At < len(out[c.Shelf]) && sim.SameUnit(out[c.Shelf][c.At], c.Units, sim.UnitPriced) {
			out[c.Shelf][c.At].Count += c.Units.Count
			continue
		}
		out[c.Shelf] = append(out[c.Shelf], c.Units)
	}
	return out
}

// shelveWorld makes the World's shelves the page's.
func (s *Shop) shelveWorld(shelves [sim.ShopShelves][]sim.ItemStack) {
	for k := range s.shelves {
		s.shelves[k] = nil
		for _, cell := range shelves[k] {
			i := shopItemFromInstance(cell.Instance(), int32(cell.Count))
			if s.profile().rawStream {
				i = bagIdentity(i)
			}
			s.shelves[k] = append(s.shelves[k], i)
		}
	}
}

// takeCell takes up to i's units of i off shelf k and answers how many it held.
// When at names a place, it takes there alone; otherwise among equal cells the
// one that held fewer in was gives first.
func (s *Shop) takeCell(k ShopShelf, i ShopItem, was []ShopItem, at ...int) (taken int32) {
	if k < 0 || int(k) >= len(s.shelves) {
		return 0
	}
	if len(at) != 0 && at[0] >= 0 {
		if at[0] >= len(s.shelves[k]) || !sameWare(s.shelves[k][at[0]], i) {
			return 0
		}
		cell := &s.shelves[k][at[0]]
		n := min(i.Count, cell.Count)
		cell.Count -= n
		return n
	}
	for _, pressed := range []bool{true, false} {
		for at := range s.shelves[k] {
			cell := &s.shelves[k][at]
			if !sameWare(*cell, i) {
				continue
			}
			n := min(i.Count-taken, cell.Count)
			if pressed && at < len(was) && sameWare(was[at], i) {
				n = min(n, max(0, cell.Count-was[at].Count))
			} else if pressed {
				continue
			}
			cell.Count -= n
			taken += n
		}
	}
	return taken
}

// sameWare reports whether two cells hold one ware at one price.
func sameWare(a, b ShopItem) bool {
	return sim.SameUnit(worldUnits(a, 1), worldUnits(b, 1), sim.UnitPriced)
}

// shopChange is what makes the World's shelves stock hold page's goods, nil
// when they do.
func shopChange(id sim.StructureID, stock, page [sim.ShopShelves][]sim.ItemStack, keepEmpty bool) *sim.ShopChange {
	c := &sim.ShopChange{Structure: id}
	for k := range stock {
		for i := 0; keepEmpty && i < len(stock[k]) && i < len(page[k]); i++ {
			if sim.SameUnit(stock[k][i], page[k][i], sim.UnitPriced) {
				n := min(stock[k][i].Count, page[k][i].Count)
				stock[k][i].Count -= n
				page[k][i].Count -= n
			}
		}
		for at, cell := range page[k] {
			for i := range stock[k] {
				if sim.SameUnit(stock[k][i], cell, sim.UnitPriced) {
					n := min(stock[k][i].Count, cell.Count)
					stock[k][i].Count -= n
					cell.Count -= n
				}
			}
			if !sim.EmptyShopPlace(cell.Count) {
				c.Give = append(c.Give, sim.ShopCell{Shelf: k, At: at, Units: cell})
			}
		}
		for i, cell := range stock[k] {
			if !sim.EmptyShopPlace(cell.Count) {
				c.Take = append(c.Take, sim.ShopCell{Shelf: k, At: i, Units: cell})
			}
		}
	}
	if len(c.Take) == 0 && len(c.Give) == 0 {
		return nil
	}
	return c
}

func sameWorldShelves(a, b [sim.ShopShelves][]sim.ItemStack) bool {
	for k := range a {
		if !slices.EqualFunc(a[k], b[k], func(x, y sim.ItemStack) bool {
			return x.Count == y.Count && sim.SameUnit(x, y, sim.UnitPriced)
		}) {
			return false
		}
	}
	return true
}

// keepCells puts the goods back to the cells they had in was. A cell whose goods
// are gone stays as an empty one (SHOP-463, R2-ENGINE-5740).
func (s *Shop) keepCells(was [shopShelfCount][]ShopItem) {
	for k := range was {
		var out []ShopItem
		cells := s.shelves[k]
		for _, o := range was[k] {
			at := slices.IndexFunc(cells, func(i ShopItem) bool { return sameWare(i, o) })
			if at < 0 {
				o.Count = 0
				out = append(out, o)
				continue
			}
			out = append(out, cells[at])
			cells = slices.Delete(cells, at, at+1)
		}
		s.shelves[k] = append(out, cells...)
	}
}

// stockChange is what the page's goods and its table change in w's stock of its
// Shop. The World holds what lies on the table for this player alone.
func (v *missionShopVisit) stockChange(t *townScreen, w *sim.World) *sim.ShopChange {
	if v.building.Class != sim.VisitShop {
		return nil
	}
	s, held, ok := w.ShopStockFor(v.building.Structure, v.owner)
	if !ok {
		return nil
	}
	keep := t.deal().profile().keepsEmptyShopPlaces
	c, table := shopChange(s.Structure, s.Shelves, t.deal().worldShelves(), keep), t.deal().worldTable()
	if c == nil {
		none := [sim.ShopShelves][]sim.ItemStack{}
		if shopChange(s.Structure, shelved(none, held), shelved(none, table), keep) == nil {
			return nil
		}
		c = &sim.ShopChange{Structure: s.Structure}
	}
	c.Table = table
	return c
}

// refreshGoods shows the goods the World holds now. What a deal of another
// customer took leaves the shelves, and the merchant's places on the table.
func (v *missionShopVisit) refreshGoods(t *townScreen) {
	if t.deal() == nil || v.building.Class != sim.VisitShop {
		return
	}
	s, held, ok := v.live.world.ShopStockFor(v.building.Structure, v.owner)
	if !ok || v.stockChange(t, v.live.world) == nil && (!t.deal().profile().keepsEmptyShopPlaces || sameWorldShelves(s.Shelves, t.deal().worldShelves())) {
		return
	}
	shop := t.deal()
	places, was := shop.tableLots(), shop.shelves
	shop.table = nil
	shop.shelveWorld(s.Shelves)
	if shop.profile().keepsEmptyShopPlaces {
		followHeld(places, held)
	} else {
		shop.keepCells(was)
	}
	for _, p := range places {
		if !p.Mine {
			var held []ShopItem
			if p.From >= 0 && int(p.From) < len(was) {
				held = was[p.From]
			}
			var at []int
			if p.fromAt > 0 {
				at = []int{p.fromAt - 1}
			}
			if p.ShopItem.Count = shop.takeCell(p.From, p.ShopItem, held, at...); sim.EmptyShopPlace(p.ShopItem.Count) {
				continue
			}
		}
		if !p.Mine && shop.profile().joinShelves {
			shop.addPlace(shop.rules(), p)
		} else {
			shop.table = append(shop.table, p)
		}
	}
	t.shelfBase = clampGridBase(t.shelfBase, len(shop.Shelf(t.shopShelf)))
	t.composeShopFaces()
}

// followHeld gives each of the merchant's places the place the World's table
// holds it from: a new entry on the shelf may have moved it.
func followHeld(places []ShopPlace, held []sim.ShopCell) {
	for i := range places {
		p := &places[i]
		if p.Mine || p.fromAt == 0 {
			continue
		}
		same := func(c sim.ShopCell) bool {
			return c.Shelf == int(p.From) && sim.SameUnit(c.Units, worldUnits(p.ShopItem, 1), sim.UnitPriced)
		}
		j := slices.IndexFunc(held, func(c sim.ShopCell) bool { return same(c) && c.At == p.fromAt-1 })
		if j < 0 {
			j = slices.IndexFunc(held, same)
		}
		if j >= 0 {
			p.fromAt = held[j].At + 1
			held = slices.Delete(slices.Clone(held), j, j+1)
		}
	}
}

func cloneShopChange(c *sim.ShopChange) *sim.ShopChange {
	if c == nil {
		return nil
	}
	return &sim.ShopChange{Structure: c.Structure, Take: slices.Clone(c.Take), Give: slices.Clone(c.Give), Table: slices.Clone(c.Table)}
}

// shopThing is one cell of the shelf, the pack strip or the trade table as a
// press holds it: whose it is and the ware.
type shopThing struct {
	mine bool
	unit sim.ItemStack
}

// shopThings lists what c's kind of cell shows, c's place in the list, and the
// cell that shows a place.
func (t *shopController) shopThings(c ui.ShopControl) (list []shopThing, at int, cell func(int) int) {
	add := func(mine bool, items ...ShopItem) {
		for _, i := range items {
			var u sim.ItemStack
			if !sim.EmptyShopPlace(i.Count) {
				u = worldUnits(i, 1)
			}
			list = append(list, shopThing{mine, u})
		}
	}
	switch c.Kind {
	case ui.ShopControlShelfCell:
		if t.shopChosen >= 0 && t.shopChosen < len(t.rack()) && t.rack()[t.shopChosen].stocked {
			add(false, t.deal().Shelf(t.rack()[t.shopChosen].shelf)...)
		}
		return list, t.shelfBase + c.Index, func(k int) int { return k - t.shelfBase }
	case ui.ShopControlTableCell:
		for _, p := range t.deal().Table() {
			add(p.Mine, p.ShopItem)
		}
		return list, t.tableBase + c.Index, func(k int) int { return k - t.tableBase }
	case ui.ShopControlPackCell:
		for _, s := range t.shopPackStacks() {
			list = append(list, shopThing{true, s})
		}
		return list, t.packStack(c.Index), t.packCell
	}
	return nil, -1, nil
}

func (t *shopController) ShopThing(c ui.ShopControl) any {
	if t.purseCell(c) {
		return shopThing{mine: true}
	}
	if list, at, _ := t.shopThings(c); at >= 0 && at < len(list) && list[at].unit.Code != 0 {
		return list[at]
	}
	return nil
}

func (s *Shop) tracksShelfPlaces() bool {
	return s != nil && s.placed && s.profile().keepsEmptyShopPlaces
}

func (t *shopController) ShopThingAt(c ui.ShopControl, thing any) (ui.ShopControl, bool) {
	held, ok := thing.(shopThing)
	if ok && held.unit.Code == 0 {
		return c, t.purseCell(c)
	}
	if !ok {
		return c, false
	}
	same := func(o shopThing) bool {
		return o.mine == held.mine && o.unit.Code != 0 && sim.SameUnit(o.unit, held.unit, sim.UnitPriced)
	}
	list, at, cell := t.shopThings(c)
	if at >= 0 && at < len(list) {
		if same(list[at]) {
			return c, true
		}
		if c.Kind == ui.ShopControlShelfCell && list[at].unit.Code == 0 && t.deal().tracksShelfPlaces() {
			return c, false
		}
	}
	if at = slices.IndexFunc(list, same); at < 0 {
		return c, false
	}
	c.Index = cell(at)
	return c, true
}
