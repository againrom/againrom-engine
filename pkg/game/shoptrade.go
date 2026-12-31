package game

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The deal of the shop page, one for every shop. A gesture moves items
// between the pack, the shelves, the table and the doll; the holder
// (dealGoods) says what an item is and keeps the pack. Each gesture runs in
// dealGoods.act, so a refusal at any step leaves everything as it stood. A
// gesture's at is the table place a drop stands before (tableDrop); without it
// a new place opens at the end.

type shopAct func(*shopController) (ui.TownAction, error)

// shopRefusal is a gesture the shop declines: nothing changes and no line is
// posted.
type shopRefusal string

func (r shopRefusal) Error() string { return string(r) }

var errShopDrink = errors.New("town potion")

func (t *shopController) shopFailure(err error, prefix string) ui.TownAction {
	var refused shopRefusal
	switch {
	case errors.As(err, &refused):
		return ui.TownAction{}
	case errors.Is(err, errShopDrink):
		fmt.Fprintln(os.Stderr, "againrom:", err)
		return ui.TownAction{Msg: t.in.Words.Engine.Text("town.potion.failed")}
	default:
		return ui.TownAction{Msg: prefix + err.Error()}
	}
}

func (t *shopController) goods() dealGoods { return t.row.goods(t) }

// shopBuy commits the merchant's places and puts what was bought in the pack.
func (t *shopController) shopBuy() ui.TownAction { return t.shopSettle((*shopController).buyPlaces) }

// shopSell commits the player's places. The goods left his pack when they
// went on the table, so nothing is taken from it here.
func (t *shopController) shopSell() ui.TownAction { return t.shopSettle((*shopController).sellPlaces) }

// shopClear returns the player's places to the shown member's pack and the
// merchant's to their shelves.
func (t *shopController) shopClear() ui.TownAction {
	return t.shopSettle((*shopController).clearPlaces)
}

// shopSettle runs a commit of the table; an empty table has none.
func (t *shopController) shopSettle(act shopAct) ui.TownAction {
	if t.shopTablePlaces() == 0 {
		return ui.TownAction{}
	}
	return t.goods().act(act)
}

// shopOffTable takes one unit, or the whole place, back off table place i,
// toward whichever side put it there (DIV-046, DIV-047).
func (t *shopController) shopOffTable(i int, whole bool) ui.TownAction {
	return t.goods().act(func(n *shopController) (ui.TownAction, error) {
		place, err := n.takeTable(i, whole)
		if err != nil {
			return ui.TownAction{}, err
		}
		if place.Mine {
			return ui.TownInfo("back in your pack"), n.goods().putPack(place.ShopItem, true)
		}
		return ui.TownInfo("back on his shelf"), n.returnStock(place)
	})
}

// shopFromShelf moves one unit, or the whole shelf cell, to the table
// (DIV-046, DIV-047).
func (t *shopController) shopFromShelf(i int, whole bool, at ...int) ui.TownAction {
	// A stack of price 0 goes back to its shelf with no line spoken
	// (R2-ENGINE-5165, SHOP-212).
	if shelf := t.deal().Shelf(t.shopShelf); i < 0 || i >= len(shelf) || shelf[i].Price == 0 || sim.EmptyShopPlace(shelf[i].Count) {
		return ui.TownAction{}
	}
	t.shopRevealTradeTable()
	return t.goods().act(func(n *shopController) (ui.TownAction, error) {
		item, fromAt, err := n.takeShelf(n.shopShelf, i, whole)
		if err != nil {
			return ui.TownAction{}, err
		}
		place := ShopPlace{ShopItem: item, From: n.shopShelf}
		if n.deal().tracksShelfPlaces() {
			place.fromAt = fromAt + 1
		}
		if err := n.putTable(place, at...); err != nil {
			return ui.TownAction{}, err
		}
		n.say(item, false)
		return ui.TownAction{}, nil
	})
}

// shopFromPack moves one unit, or the whole pack stack, to the table
// (DIV-046, DIV-047).
func (t *shopController) shopFromPack(i int, whole bool, at ...int) ui.TownAction {
	if i < 0 || i >= len(t.shopPackStacks()) {
		return ui.TownAction{}
	}
	t.shopRevealTradeTable()
	return t.goods().act(func(n *shopController) (ui.TownAction, error) {
		item, err := n.goods().takePack(i, whole, false)
		if err != nil {
			return ui.TownAction{}, err
		}
		return ui.TownAction{}, n.stageOwn(item, i, at...)
	})
}

// stageOwn puts the shown member's item on the table at the page's price for
// it. The table refuses one of price 0, which goes back to its source; a
// profile that refuses the client price counts a -1 sentinel as 0 (SHOP-212,
// R2-ENGINE-5165, ITEM-PRICETAG-144). pack is the stack it left, -1 for none.
func (t *shopController) stageOwn(item ShopItem, pack int, at ...int) error {
	item = t.ownShopItem(item, pack)
	price := t.shopItemValue(item.Instance())
	if t.deal().profile().refuseClientPriceZero {
		price = shopClientPrice(item.Code, price)
	}
	if price == 0 {
		return shopRefusal("the shop deals in nothing of price 0")
	}
	if price != item.Price {
		var err error
		if item, err = t.goods().reprice(item, price); err != nil {
			return err
		}
	}
	err := t.putTable(ShopPlace{ShopItem: item, Mine: true}, at...)
	if err == nil {
		t.say(item, true)
	}
	return err
}

// takeShelf takes one unit, or the whole cell, off the cell of shelf shown at
// index.
func (t *shopController) takeShelf(shelf ShopShelf, index int, whole bool) (ShopItem, int, error) {
	shop := t.deal()
	if shelf < 0 || shelf >= numShopShelves {
		return ShopItem{}, -1, shopRefusal("no such shelf")
	}
	r := shop.rules()
	shown := shop.shownIndex(r, shelf)
	if index < 0 || index >= len(shown) {
		return ShopItem{}, -1, shopRefusal("no such shelf cell")
	}
	at := shown[index]
	if sim.EmptyShopPlace(r.count(shop.shelves[shelf][at])) {
		return ShopItem{}, -1, shopRefusal("the shelf cell is empty")
	}
	item, err := t.goods().bind(shop.shelves[shelf][at])
	if err != nil {
		return ShopItem{}, -1, err
	}
	shop.shelves[shelf][at] = item
	if !whole && item.Count > 1 {
		taken, rest, err := t.goods().split(item, 1)
		if err == nil {
			shop.shelves[shelf][at] = rest
		}
		return taken, at, err
	}
	taken, ok := shop.removeFromShelf(r, shelf, index, int64(item.Count))
	if !ok {
		return ShopItem{}, -1, shopRefusal("the shelf cell is empty")
	}
	return taken, at, nil
}

// takeTable takes one unit, or the whole place, off table place index.
func (t *shopController) takeTable(index int, whole bool) (ShopPlace, error) {
	shop := t.deal()
	if index < 0 || index >= len(shop.table) {
		return ShopPlace{}, shopRefusal("no such table place")
	}
	place := shop.table[index]
	item, err := t.goods().bind(place.ShopItem)
	if err != nil {
		return ShopPlace{}, err
	}
	if place.Mine {
		item = t.ownHands(item)
	}
	shop.table[index].ShopItem = item
	if !whole && item.Count > 1 {
		taken, rest, err := t.goods().split(item, 1)
		if err == nil {
			shop.table[index].splitSources(&place, 1)
			shop.table[index].ShopItem = rest
		}
		place.ShopItem = taken
		return place, err
	}
	place, ok := shop.takeOffTable(shop.rules(), index, max(int64(item.Count), 1))
	if !ok {
		return ShopPlace{}, shopRefusal("no such table place")
	}
	return place, nil
}

// putTable lays a lot on the table: it joins the first equal place of its
// side, or opens a new one on a table that is not full, before place at.
func (t *shopController) putTable(lot ShopPlace, at ...int) error {
	shop := t.deal()
	for i, place := range shop.table {
		if !t.shopLotJoins(place, lot) {
			continue
		}
		if !place.Mine && shop.profile().joinShelves && int64(place.ShopItem.Count)+int64(lot.ShopItem.Count) > math.MaxInt32 {
			return shopRefusal("too many units")
		}
		held, err := t.goods().bind(place.ShopItem)
		if err != nil {
			return err
		}
		shop.table[i].ShopItem = held
		if held, err = t.goods().merge(held, lot.ShopItem); err != nil {
			return err
		}
		shop.table[i].joinStock(shop.rules(), lot)
		shop.table[i].ShopItem = held
		return nil
	}
	r := shop.rules()
	if shop.full(r) {
		return shopRefusal("the table holds five and no more")
	}
	if lot.ShopItem.Count <= 0 {
		return shopRefusal("nothing to put on the table")
	}
	n := len(shop.table)
	shop.addPlace(r, lot)
	if len(at) != 0 && at[0] >= 0 && at[0] < n && len(shop.table) > n {
		shop.table = slices.Insert(slices.Clone(shop.table[:n]), at[0], shop.table[n])
	}
	return nil
}

// tableDrop is the place a lot released over to stands before (SHOP-377,
// R2-ENGINE-6419), or none: past the end, on the counter's rim and off the
// table.
func (t *shopController) tableDrop(to ui.ShopControl) []int {
	if to.Kind != ui.ShopControlTableCell || to.Index < 0 || t.sess == nil || t.deal() == nil {
		return nil
	}
	if at := t.tableBase + to.Index; at >= 0 && at < len(t.deal().Table()) {
		return []int{at}
	}
	return nil
}

// The profile decides whether matching stock may span shelves.
func (t *shopController) shopLotJoins(place, lot ShopPlace) bool {
	held, item := place.ShopItem, lot.ShopItem
	if !place.sameSource(lot, t.deal().profile().joinShelves) || item.CityID != 0 && held.CityID == item.CityID ||
		held.HandMark != item.HandMark || !sim.SameUnit(held.Instance(), item.Instance(), sim.UnitPriced) {
		return false
	}
	return lot.Mine || t.deal().profile().lotJoin(held, item)
}

// The deal core decides a buy, a sale or a clear on a copy of the deal by the
// shop's rules; the holder then moves exactly the places the decision took
// off the table, checking each one against it.

// shopDecided is which places of table a decision took off it: kept is the
// decision's table, table less those places in order.
func shopDecided(table, kept []ShopPlace) ([]bool, error) {
	gone := make([]bool, len(table))
	k := 0
	for i, place := range table {
		if k < len(kept) && shopSamePlace(kept[k], place) {
			k++
			continue
		}
		gone[i] = true
	}
	if k != len(kept) {
		return nil, fmt.Errorf("the deal's decision does not match the table")
	}
	return gone, nil
}

func shopSamePlace(a, b ShopPlace) bool {
	return a.Mine == b.Mine && a.From == b.From && a.fromAt == b.fromAt &&
		slices.Equal(a.sources, b.sources) && a.ShopItem.CityID == b.ShopItem.CityID &&
		shopItemStateEqual(a.ShopItem, b.ShopItem)
}

// movePlaces takes each decided place off the table, in table order, and
// hands it to move.
func (t *shopController) movePlaces(kept []ShopPlace, move func(ShopPlace) error) error {
	gone, err := shopDecided(t.deal().table, kept)
	if err != nil {
		return err
	}
	removed := 0
	for i, g := range gone {
		if !g {
			continue
		}
		place, err := t.takeTable(i-removed, true)
		if err != nil {
			return err
		}
		removed++
		if err := move(place); err != nil {
			return err
		}
	}
	return nil
}

func (t *shopController) checkPackSize() error {
	if t.row.packUnits != 0 && !t.packHolds(len(t.shopPackItemInstances())) {
		return shopRefusal("the pack holds no more")
	}
	return nil
}

func (t *shopController) buyPlaces() (ui.TownAction, error) {
	decision := cloneShopMutation(t.deal())
	_, spend, ok := decision.Buy(int64(t.sess.Town.Gold()))
	if !ok {
		return ui.TownAction{}, shopRefusal("the purse does not cover the purchase")
	}
	units := int32(0)
	err := t.movePlaces(decision.table, func(place ShopPlace) error {
		units += place.ShopItem.Count
		return t.goods().putPack(place.ShopItem, true)
	})
	if err != nil {
		return ui.TownAction{}, err
	}
	if err := t.checkPackSize(); err != nil {
		return ui.TownAction{}, err
	}
	t.sess.Town.credit(-spend)
	return ui.TownInfo(fmt.Sprintf("bought %d item(s) for %d gold; you have %d left", units, spend, t.sess.Town.Gold())), nil
}

func (t *shopController) sellPlaces() (ui.TownAction, error) {
	shop := t.deal()
	for _, place := range shop.table {
		if place.Mine && place.ShopItem.Price != 0 && place.ShopItem.Count <= 0 {
			return ui.TownAction{}, fmt.Errorf("invalid sale quantity")
		}
	}
	decision := cloneShopMutation(shop)
	paid, ok := decision.Sell()
	if !ok {
		return ui.TownAction{}, shopRefusal("nothing on the table sells")
	}
	gone, err := shopDecided(shop.table, decision.table)
	if err != nil {
		return ui.TownAction{}, err
	}
	sellers := map[string]bool{}
	for i, place := range shop.table {
		if gone[i] {
			for _, owner := range place.ShopItem.Owners {
				sellers[owner.PartyID] = true
			}
		}
	}
	// The sale refreshes each seller's load; the lift off his pack did not
	// (SAV-CITYMOVE-512, SAV-CITYSALE-513).
	for i, member := range t.sess.Carried {
		if sellers[member.ID] {
			if err := t.refreshShopLoad(i); err != nil {
				return ui.TownAction{}, err
			}
		}
	}
	r := shop.rules()
	err = t.movePlaces(decision.table, func(place ShopPlace) error {
		if r.unshelved(place.ShopItem) {
			return nil
		}
		// The thing leaves its set; bought back, it is a new thing.
		place.ShopItem.HandMark = 0
		return t.goods().putShelf(r.shelve(place.ShopItem), place.ShopItem)
	})
	if err != nil {
		return ui.TownAction{}, err
	}
	t.sess.Town.credit(int64(paid))
	msg := fmt.Sprintf("he pays %d; you have %d", paid, t.sess.Town.Gold())
	if left := len(shop.table); left > 0 {
		msg += fmt.Sprintf("   (%d place(s) still on the table)", left)
	}
	return ui.TownInfo(msg), nil
}

func (t *shopController) returnStock(place ShopPlace) error {
	r := t.deal().rules()
	for _, lot := range place.lots(r) {
		if err := t.goods().putShelf(r.home(lot), lot.ShopItem); err != nil {
			return err
		}
	}
	return nil
}

func (t *shopController) clearPlaces() (ui.TownAction, error) {
	err := t.movePlaces(nil, func(place ShopPlace) error {
		if place.Mine {
			return t.goods().putPack(place.ShopItem, false)
		}
		return t.returnStock(place)
	})
	return ui.TownInfo("the table is cleared"), err
}

// shopEquipFromPack uses or wears one unit of the strip's cell i. i is the
// strip's own index, the money cell counted: a press on that cell resolves to
// no stack and is refused as an empty one is.
func (t *shopController) shopEquipFromPack(i int) ui.TownAction {
	k := t.packStack(i)
	if k < 0 || k >= len(t.shopPackStacks()) {
		return ui.TownAction{}
	}
	return t.goods().act(func(n *shopController) (ui.TownAction, error) {
		n.storeShopPackIndex(k)
		done, err := n.shopUse(n.shopPackStacks()[k].Instance(), k, func() (ShopItem, error) { return n.goods().takePack(k, false, true) })
		return ui.TownInfo(done), err
	})
}

// shopEquipFromShelf buys and uses or wears one unit of the chosen rack's
// cell i. A refusal keeps the stock and the gold.
func (t *shopController) shopEquipFromShelf(i int) ui.TownAction {
	if t.shopChosen < 0 || t.shopChosen >= len(t.rack()) || !t.rack()[t.shopChosen].stocked {
		return ui.TownAction{}
	}
	shelf, k := t.rack()[t.shopChosen].shelf, t.shelfBase+i
	stock := t.deal().Shelf(shelf)
	if k < 0 || k >= len(stock) || sim.EmptyShopPlace(stock[k].Count) || !t.merchantSells(stock[k]) {
		return ui.TownAction{}
	}
	return t.goods().act(func(n *shopController) (ui.TownAction, error) {
		done, err := n.shopUse(stock[k].Instance(), -1, func() (ShopItem, error) {
			taken, _, err := n.takeShelf(shelf, k, false)
			return taken, err
		})
		if err != nil {
			return ui.TownAction{}, err
		}
		return n.shopPaidUse(done, stock[k].Price), nil
	})
}

// shopEquipFromTable uses or wears one unit of table place i, and pays for
// the merchant's.
func (t *shopController) shopEquipFromTable(i int) ui.TownAction {
	table := t.deal().Table()
	if i < 0 || i >= len(table) {
		return ui.TownAction{}
	}
	place := table[i]
	if !place.Mine && !t.merchantSells(place.ShopItem) {
		return ui.TownAction{}
	}
	return t.goods().act(func(n *shopController) (ui.TownAction, error) {
		n.storeShopPackIndex(i)
		done, err := n.shopUse(place.ShopItem.Instance(), -1, func() (ShopItem, error) {
			taken, err := n.takeTable(i, false)
			return taken.ShopItem, err
		})
		if err != nil || place.Mine {
			return ui.TownInfo(done), err
		}
		return n.shopPaidUse(done, place.ShopItem.Price), nil
	})
}

// merchantSells reports that the shop sells the customer one unit of item.
func (t *shopController) merchantSells(item ShopItem) bool {
	return t.deal().rules().sells(item, 1, int64(t.sess.Town.Gold()))
}

// shopPaidUse debits the one unit of the merchant's that was used.
func (t *shopController) shopPaidUse(done string, price int32) ui.TownAction {
	t.sess.Town.credit(-int64(price))
	return ui.TownInfo(fmt.Sprintf("bought and %s for %d gold; you have %d left", done, price, t.sess.Town.Gold()))
}

// shopUse drinks, reads or wears one unit of item for the shown member. take
// takes that unit from where it lies; stack is its pack stack, -1 when it
// lies elsewhere.
func (t *shopController) shopUse(item sim.ItemInstance, stack int, take func() (ShopItem, error)) (string, error) {
	if user, _, potion := t.shopPotionUser(item); potion {
		if user == nil {
			return "", shopRefusal("he cannot drink that")
		}
		_, err := take()
		if err == nil {
			err = t.shopDrinkPotion(item)
		}
		if err != nil {
			return "", fmt.Errorf("%w: %w", errShopDrink, err)
		}
		return "used", nil
	}
	if reader, spell, _, readable := t.shopBookReader(item); readable {
		if reader == nil {
			return "", shopRefusal("he cannot read that")
		}
		var err error
		if !readPartyBook(reader, spell, t.in.Table, func() bool {
			_, err = take()
			return err == nil
		}) {
			if err == nil {
				err = shopRefusal("he cannot learn that")
			}
			return "", err
		}
		return "learned", nil
	}
	slot, ok, _ := t.shopWearInstance(item)
	if !ok {
		return "", shopRefusal("he cannot wear that")
	}
	if t.shopSlotHeld(slot) {
		return "", shopRefusal("he cannot take a weapon or a shield now") // SHOP-101
	}
	return "worn", t.wearOver(t.goods(), slot, stack, take)
}

func (t *shopController) shopSlotHeld(slot int) bool {
	if slot != 1 && slot != 2 {
		return false
	}
	m := t.shopPartyMember(t.shopMemberIndex())
	return m != nil && m.Kept != nil && m.Kept.Striking
}

// shopUnequipDoll moves the item worn in the one-based slot into the pack,
// before the stack at names, else at the strip's first shown place.
func (t *shopController) shopUnequipDoll(slot int, at ...int) ui.TownAction {
	if t.shopSlotHeld(slot) || !t.shopWears(slot) {
		return ui.TownAction{}
	}
	return t.goods().act(func(n *shopController) (ui.TownAction, error) {
		_, err := n.shopTakeOff(slot, true, at...)
		return ui.TownInfo("off, into the pack"), err
	})
}

// shopUnequipToTable moves the item worn in slot to a table place (DIV-089).
// A full table leaves the equipment unchanged.
func (t *shopController) shopUnequipToTable(slot int, at ...int) ui.TownAction {
	if t.shopSlotHeld(slot) || !t.shopWears(slot) {
		return ui.TownAction{}
	}
	t.shopRevealTradeTable()
	return t.goods().act(func(n *shopController) (ui.TownAction, error) {
		item, err := n.shopTakeOff(slot, false)
		if err != nil {
			return ui.TownAction{}, err
		}
		return ui.TownInfo("on the table"), n.stageOwn(item, -1, at...)
	})
}

// shopWears reports an item in the shown member's one-based slot, the weapon
// drawn as his starting one included.
func (t *shopController) shopWears(slot int) bool {
	item, ok := t.shopEquippedItem(t.shopMemberIndex(), slot)
	return ok && !item.Empty()
}

// shopTakeOff takes the shown member's item off slot, out of the party or into
// the pack at the place at, else at the strip's first shown one. The pack keeps
// its insert index (UNIT-346, R2-ENGINE-405).
func (t *shopController) shopTakeOff(slot int, toPack bool, at ...int) (ShopItem, error) {
	if !toPack {
		return t.takeOffOver(t.goods(), slot, false)
	}
	owner := t.shopPackOwner()
	if owner == nil {
		return ShopItem{}, shopRefusal("no pack")
	}
	kept, place := owner.PackAt(), t.packBase
	if len(at) != 0 {
		place = at[0]
	}
	owner.StorePackAt(sim.PackIndexOf(uint32(max(place, 0))))
	item, err := t.takeOffOver(t.goods(), slot, true)
	t.shopPackOwner().StorePackAt(kept)
	return item, err
}

// shopSourceActor reports that the shown member keeps the state of an
// original save's actor, whose equipment moves by the World's own rules.
func (t *shopController) shopSourceActor() bool {
	m := t.shopPartyMember(t.shopMemberIndex())
	return m != nil && mapload.HasSourceActor(*m)
}
