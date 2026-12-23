package game

import (
	"fmt"
	"reflect"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// Shop controls mutate the trade model and return one UI refresh action.

// shopBuy commits the merchant's places and puts what was bought in the
// pack.
func (t *shopController) shopBuy() ui.TownAction {
	if t.hasCityShopTopology() {
		return t.withCityShopMutation((*shopController).cityShopBuy)
	}
	if len(t.deal().Table()) == 0 {
		return ui.TownAction{}
	}
	if !t.shopHasActorContainer() {
		return ui.TownAction{}
	}
	shop := cloneShopMutation(t.deal())
	bought, spend, ok := shop.Buy(int32(t.sess.Town.Gold()))
	if !ok {
		return ui.TownAction{}
	}
	entering := shopUnitsOf(bought)
	items, units := t.shopPackWith(t.shopPackIndex(), entering...), len(entering)
	if !t.packHolds(len(items)) || !t.setShopPackItemInstances(items) {
		return ui.TownAction{}
	}
	*t.deal() = *shop
	t.sess.Town.gold -= int(spend)
	return ui.TownInfo(fmt.Sprintf("bought %d item(s) for %d gold; you have %d left",
		units, spend, t.sess.Town.Gold()))
}

// shopUnitsOf is the single units of items.
func shopUnitsOf(items []ShopItem) []sim.ItemInstance {
	var out []sim.ItemInstance
	for _, item := range items {
		for range item.Count {
			out = append(out, item.Instance())
		}
	}
	return out
}

// shopPackOwner is the member whose insert index the shown pack goes by.
func (t *shopController) shopPackOwner() *mapload.PartyMember {
	if t.row.packOwner != nil {
		if m := t.row.packOwner(t.sess, t.shopMemberIndex()); m != nil {
			return m
		}
	}
	return t.shopPartyMember(t.shopMemberIndex())
}

func (t *shopController) shopPackIndex() sim.PackIndex {
	if m := t.shopPackOwner(); m != nil {
		return m.PackAt()
	}
	return 0
}

// storeShopPackIndex is the store of an equip or a use of the item at place k
// of the pack or the table: either writes the pack's index (SHOP-228,
// R2-ENGINE-405). An item off a shelf stores none.
func (t *shopController) storeShopPackIndex(k int) {
	if m := t.shopPackOwner(); m != nil {
		m.StorePackAt(sim.PackIndexOf(uint32(k)))
	}
}

// shopTakeOffIndex is the strip's first shown place, where an item taken off
// the doll enters the pack (UNIT-346, R2-ENGINE-405).
func (t *shopController) shopTakeOffIndex() sim.PackIndex {
	return sim.PackIndexOf(uint32(max(t.packBase, 0)))
}

// shopPackWith is the shown pack with units added at place at: the add of a
// shop with no object graph. An enchanted or marked unit joins as the pack's
// stacks do.
func (t *shopController) shopPackWith(at sim.PackIndex, units ...sim.ItemInstance) []sim.ItemInstance {
	if t.shopBag() != nil && t.row.bagUnit != nil {
		units = slices.Clone(units)
		for i := range units {
			units[i] = t.row.bagUnit(units[i])
		}
	}
	return mapload.AddToPack(t.shopPackItemInstances(), at, t.shopUnitJoin(), units...)
}

// shopUnitJoin is shopJoin for two units of the customer's pack.
func (t *shopController) shopUnitJoin() func(held, unit sim.ItemInstance) bool {
	join := t.shopJoin(true)
	return func(held, unit sim.ItemInstance) bool {
		return join(shopItemFromInstance(held, 1), shopItemFromInstance(unit, 1))
	}
}

// packHolds reports whether the customer's pack may hold n units beside
// the units he offers on the table; packUnits bounds them, zero is no bound.
func (t *shopController) packHolds(n int) bool {
	if t.row.packUnits == 0 {
		return true
	}
	for _, place := range t.deal().Table() {
		if place.Mine {
			n += int(place.ShopItem.Count)
		}
	}
	return n <= t.row.packUnits
}

// shopBuyFits reports whether the pack takes what a buy would put in it.
func (t *shopController) shopBuyFits() bool {
	if t.row.packUnits == 0 || t.hasCityShopTopology() {
		return true
	}
	bought, _, ok := cloneShopMutation(t.deal()).Buy(int32(t.sess.Town.Gold()))
	n := len(t.shopPackItemInstances())
	for _, item := range bought {
		n += int(item.Count)
	}
	return !ok || t.packHolds(n)
}

// shopSell commits the player's places. The goods left his pack when they
// went on the table, so nothing is taken from it here.
func (t *shopController) shopSell() ui.TownAction {
	if t.hasCityShopTopology() {
		return t.withCityShopMutation((*shopController).cityShopSell)
	}
	if len(t.deal().Table()) == 0 {
		return ui.TownAction{}
	}
	var candidate *originalCityTrade
	if t.sess.originalCity != nil {
		candidate, t.sess.originalCity.trade = t.sess.originalCity.trade, nil
	}
	before, gold := t.deal().Table(), t.sess.Town.Gold()
	shop := cloneShopMutation(t.deal())
	paid, ok := shop.Sell()
	if !ok {
		if t.sess.originalCity != nil {
			t.sess.originalCity.trade = candidate
		}
		return ui.TownAction{}
	}
	*t.deal() = *shop
	t.sess.Town.gold = saleCredit(gold, paid)
	t.finishOriginalCitySale(candidate, before, gold)
	msg := fmt.Sprintf("he pays %d; you have %d", paid, t.sess.Town.Gold())
	if left := len(t.deal().Table()); left > 0 {
		msg += fmt.Sprintf("   (%d place(s) still on the table)", left)
	}
	return ui.TownInfo(msg)
}

// shopClear returns player places to the selected member's pack and merchant
// places to their home shelves. The current graph path commits the whole
// transfer atomically, including any destination merges.
func (t *shopController) shopClear() ui.TownAction {
	if t.hasCityShopTopology() {
		return t.withCityShopMutation((*shopController).cityShopClear)
	}
	if !t.shopHasActorContainer() && len(t.deal().Table()) != 0 {
		return ui.TownAction{}
	}
	shop := cloneShopMutation(t.deal())
	back := shop.ClearTable()
	if len(back) > 0 {
		if !t.setShopPackItemInstancesRefresh(t.shopPackWith(t.shopPackIndex(), shopUnitsOf(back)...), false) {
			return ui.TownAction{}
		}
	}
	if t.deal() != nil {
		*t.deal() = *shop
	}
	return ui.TownInfo("the table is cleared")
}

// shopOffTable takes units back off table place i, toward whichever side put
// them there. whole is the shift+click convention: false takes one unit and
// leaves the rest of the place on the table; true takes the whole place,
// exactly as this method always took it before this hotfix (owner, DIV-046,
// DIV-047). A place already down to one unit leaves the table either way,
// because TakeOffTable's own "at or above" test takes it all.
func (t *shopController) shopOffTable(i int, whole bool) ui.TownAction {
	if t.hasCityShopTopology() {
		return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) { return n.cityShopOffTable(i, whole) })
	}
	table := t.deal().Table()
	if i < 0 || i >= len(table) {
		return ui.TownAction{}
	}
	if table[i].Mine && !t.shopHasActorContainer() {
		return ui.TownAction{}
	}
	n := int32(1)
	if whole {
		n = table[i].ShopItem.Count
	}
	shop := cloneShopMutation(t.deal())
	place, ok := shop.TakeOffTable(i, n)
	if !ok {
		return ui.TownAction{}
	}
	if !place.Mine {
		shop.returnToShelf(shop.rules().home(place), place.ShopItem)
		*t.deal() = *shop
		return ui.TownInfo("back on his shelf")
	}
	if !t.setShopPackItemInstances(t.shopPackWith(t.shopPackIndex(), shopUnitsOf([]ShopItem{place.ShopItem})...)) {
		return ui.TownAction{}
	}
	*t.deal() = *shop
	return ui.TownInfo("back in your pack")
}

// shopFindJoinPlace finds the place of one side a lot joins by join; a
// merchant place must also have come off the lot's shelf.
func shopFindJoinPlace(table []ShopPlace, item ShopItem, mine bool, from ShopShelf, join func(held, lot ShopItem) bool) (int, bool) {
	for i, place := range table {
		if place.Mine == mine && (mine || place.From == from) && join(place.ShopItem, item) {
			return i, true
		}
	}
	return -1, false
}

// shopJoin is the page's rule for a lot joining a held table place or pack
// stack: an equal item. A merchant's lot also needs its profile's lotJoin
// (the second game's: a stackable item, R2-ENGINE-265; the first game's:
// any equal item); the customer's units join as every pack merge joins
// them, equally enchanted items included (DIV-1473, DIV-4584).
func (t *shopController) shopJoin(mine bool) func(held, lot ShopItem) bool {
	join := func(ShopItem, ShopItem) bool { return true }
	if d := t.deal(); d != nil && !mine {
		join = d.profile().lotJoin
	}
	return func(held, lot ShopItem) bool {
		return shopItemEqual(held, lot) && join(held, lot)
	}
}

// shopFromShelf moves one unit, or the whole shelf occurrence when requested
// (DIV-046, DIV-047). Compatible merchant lots from that shelf can join an
// existing place, so repeated unit takes do not exhaust table positions.
func (t *shopController) shopFromShelf(i int, whole bool) ui.TownAction {
	// A stack of price 0 goes back to its shelf with no line spoken
	// (R2-ENGINE-5165, SHOP-212).
	if shelf := t.deal().Shelf(t.shopShelf); i >= 0 && i < len(shelf) && shelf[i].Price == 0 {
		return ui.TownAction{}
	}
	if t.hasCityShopTopology() {
		return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) { return n.cityShopStageShelf(i, whole) })
	}
	items := t.deal().Shelf(t.shopShelf)
	if i < 0 || i >= len(items) {
		return ui.TownAction{}
	}
	st := items[i]
	t.shopRevealTradeTable()
	n := int32(1)
	if whole || st.Count <= 1 {
		n = st.Count
	}
	if idx, found := shopFindJoinPlace(t.deal().Table(), st, false, t.shopShelf, t.shopJoin(false)); found {
		if _, ok := t.deal().RemoveFromShelf(t.shopShelf, i, n); !ok {
			return ui.TownAction{}
		}
		if !t.deal().GrowTablePlace(idx, n) {
			return ui.TownAction{}
		}
		t.say(st)
		return ui.TownAction{}
	}
	if !t.deal().TakeFromShelf(t.shopShelf, i, n) {
		return ui.TownAction{}
	}
	t.say(st)
	return ui.TownAction{}
}

// shopFindMinePlace matches a player-owned item and unit price. From has no
// meaning on a player place; merchant lots must use shopFindHisPlace instead.
// Each resulting place has one price for its full quantity (DIV-046).
func shopFindMinePlace(table []ShopPlace, code data.ItemCode, price int32) (int, bool) {
	return shopFindMineItemPlace(table, ShopItem{Code: code, Price: price})
}

func shopFindMineItemPlace(table []ShopPlace, item ShopItem) (int, bool) {
	return shopFindJoinPlace(table, item, true, 0, shopItemEqual)
}

// shopFromPack moves one unit, or the whole selected stack (DIV-046, DIV-047).
// It joins a compatible player place before consuming another table position.
// The place retains a unit price; its payout uses only the quantity moved.
func (t *shopController) shopFromPack(i int, whole bool) ui.TownAction {
	stacks := t.shopPackStacks()
	if i < 0 || i >= len(stacks) {
		return ui.TownAction{}
	}
	if t.hasCityShopTopology() {
		return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) { return n.cityShopStagePack(i, whole) })
	}
	st := stacks[i]
	t.shopRevealTradeTable()
	n := int32(1)
	if whole || st.Count <= 1 {
		n = int32(st.Count)
	}
	item := st.Instance()
	price := t.shopItemValue(item)
	shopItem := shopItemFromInstance(item, n)
	shopItem.Price = price
	shopItem = t.ownShopItem(shopItem, i)
	candidate := t.prepareOriginalCitySale(item, n)
	shop := cloneShopMutation(t.deal())

	if idx, found := shopFindJoinPlace(t.deal().Table(), shopItem, true, 0, t.shopJoin(true)); found {
		if !shop.growOwnedTablePlace(idx, shopItem) {
			return ui.TownAction{}
		}
	} else if !shop.PutOnTable(shopItem) {
		return ui.TownAction{}
	}

	items := t.shopPackItemInstances()
	kept := make([]sim.ItemInstance, 0, len(items))
	left := n
	for _, candidate := range items {
		if left > 0 && shopItemMatchesSelection(candidate, item) {
			left--
			continue
		}
		kept = append(kept, candidate)
	}
	if left != 0 || !t.setShopPackItemInstancesRefresh(kept, false) {
		return ui.TownAction{}
	}
	*t.deal() = *shop
	t.stageOriginalCitySale(candidate)
	if price <= 0 {
		return ui.TownAction{}
	}
	return ui.TownAction{}
}

// The doll's own moves (1005 round 2: `ITEM-CMD-007`, `ITEM-EQUIP-006`,
// `DIV-087`, `DIV-089`). THE SHOP KEEPS NO sim.World, so none of these reach
// pkg/sim: the party record IS the model here, exactly as shopPackItems'
// own read of it already is, and every write below aliases that record and
// persists the same way shopPackItems' own write does.

// shopWornSlots is the shown-or-named member's own worn array, Carry's over
// a fresh member's own — shopPackItems' own Carry-vs-fresh fallback,
// restated for equipment. Its result aliases the party record.
func (t *shopController) shopWornSlots(i int) *[sim.EquipSlots]uint16 {
	party := t.shopParty()
	if i < 0 || i >= len(party) {
		return nil
	}
	if party[i].Carry != nil {
		return &party[i].Carry.Equipped
	}
	return &party[i].Worn
}

func (t *shopController) shopWornItemSlots(i int) *[sim.EquipSlots]sim.ItemInstance {
	party := t.shopParty()
	if i < 0 || i >= len(party) {
		return nil
	}
	m := &party[i]
	if m.Carry != nil {
		if itemEquipmentEmptyGame(m.Carry.EquippedItems) && m.Carry.Equipped != ([sim.EquipSlots]uint16{}) {
			for k, code := range m.Carry.Equipped {
				m.Carry.EquippedItems[k] = sim.PlainItem(code)
			}
		}
		return &m.Carry.EquippedItems
	}
	if itemEquipmentEmptyGame(m.WornItems) && m.Worn != ([sim.EquipSlots]uint16{}) {
		for k, code := range m.Worn {
			m.WornItems[k] = mapload.ItemInstanceFromCode(code, t.in.Table)
		}
	}
	return &m.WornItems
}

func itemEquipmentEmptyGame(items [sim.EquipSlots]sim.ItemInstance) bool {
	for _, item := range items {
		if !item.Empty() {
			return false
		}
	}
	return true
}

func syncShopWornCodes(member *mapload.PartyMember, items [sim.EquipSlots]sim.ItemInstance) {
	if member == nil {
		return
	}
	var codes [sim.EquipSlots]uint16
	for i := range items {
		codes[i] = items[i].Code
	}
	if member.Carry != nil {
		member.Carry.Equipped = codes
	} else {
		member.Worn = codes
	}
}

// shopPartyMember is the shown-or-named party record itself, at the same
// index shopWornSlots resolves into equipment. Its result aliases the same
// backing slice shopWornSlots' pointer does, so a caller that clears
// member.Weapon writes into the record the doll is drawn from.
func (t *shopController) shopPartyMember(i int) *mapload.PartyMember {
	party := t.shopParty()
	if i < 0 || i >= len(party) {
		return nil
	}
	return &party[i]
}

// shopMemberPack is member's own container, shopPackItems' own Carry-vs-
// Carried read restated for an arbitrary member rather than the shown one.
func (t *shopController) shopPackItemInstances() []sim.ItemInstance {
	var source []sim.ItemInstance
	party := t.shopParty()
	bag := t.shopBag()
	if bag == nil && len(party) == 0 {
		return nil
	}
	if bag != nil {
		source = *bag
	} else if t.row.packRead != nil {
		source = t.row.packRead(t.sess, t.shopMemberIndex())
	} else if m := &party[t.shopMemberIndex()]; m.Carry != nil {
		if len(m.Carry.ItemInstances) > 0 || len(m.Carry.Items) == 0 {
			source = m.Carry.ItemInstances
		} else {
			source = make([]sim.ItemInstance, len(m.Carry.Items))
			for i, code := range m.Carry.Items {
				source[i] = sim.PlainItem(code)
			}
		}
	} else if len(m.CarriedItems) > 0 || len(m.Carried) == 0 {
		source = m.CarriedItems
	} else {
		source = make([]sim.ItemInstance, len(m.Carried))
		for i, code := range m.Carried {
			source[i] = mapload.ItemInstanceFromCode(code, t.in.Table)
		}
	}
	out := make([]sim.ItemInstance, len(source))
	for i := range source {
		out[i] = source[i].Clone()
	}
	return out
}

func (t *shopController) setShopPackItemInstances(items []sim.ItemInstance) bool {
	return t.setShopPackItemInstancesRefresh(items, true)
}

// shopBag is the row's bag of the shown member, nil when he trades from his
// own pack.
func (t *shopController) shopBag() *[]sim.ItemInstance {
	if t.row.bag == nil {
		return nil
	}
	return t.row.bag(t.sess, t.shopMemberIndex())
}

func (t *shopController) shopHasActorContainer() bool {
	if t.shopBag() != nil {
		return true
	}
	m := t.shopPartyMember(t.shopMemberIndex())
	return m == nil || m.Carry == nil || m.Carry.LiveLoad == nil || m.Carry.LiveLoad.Inventory.ContainerPresent
}

func (t *shopController) setShopPackItemInstancesRefresh(items []sim.ItemInstance, refresh bool) bool {
	if held := t.shopBag(); held != nil {
		bag := make([]sim.ItemInstance, len(items))
		for k := range items {
			bag[k] = t.row.bagUnit(items[k])
		}
		*held = bag
		return true
	}
	party := t.shopParty()
	if len(party) == 0 {
		return false
	}
	i := t.shopMemberIndex()
	if t.row.packWrite != nil {
		return t.row.packWrite(t.sess, i, items, refresh)
	}
	if reflect.DeepEqual(t.shopPackItemInstances(), items) {
		return true
	}
	if !t.sess.partyItems(t.in.Table).writePack(party, i, items, refresh) {
		return false
	}
	if t.sess.originalCity != nil {
		t.sess.originalCity.trade = nil
	}
	return true
}

func (t *shopController) shopWeaponFallbackCode(i int) (code uint16, ok bool) {
	member := t.shopPartyMember(i)
	if member == nil || member.Weapon == nil || member.WeaponMaterialized {
		return 0, false
	}
	return uint16(member.Weapon.Code), true
}

// shopWearInto fills the selected equipment slot and returns displaced items
// to its member's pack. Slot 1 also resolves the starting-weapon fallback.
// Every real slot-1 write sets WeaponMaterialized so that fallback cannot
// reappear after the real weapon is removed.
func (t *shopController) shopWearInto(slot int, code uint16) {
	t.shopWearItemInto(slot, mapload.ItemInstanceFromCode(code, t.in.Table))
}

func (t *shopController) shopWearItemInto(slot int, item sim.ItemInstance) {
	if t.hasCityShopTopology() {
		t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) {
			bound, err := n.cityShopBind(shopItemFromInstance(item, 1))
			if err != nil {
				return ui.TownAction{}, err
			}
			if mapload.HasSourceActor(n.sess.Carried[n.shopMemberIndex()]) {
				_, err = n.cityShopSourceEquipment(-1, slot, bound, false)
			} else {
				err = n.cityShopNativeWear(slot, bound)
			}
			return ui.TownAction{}, err
		})
		return
	}
	t.withCityBookMutation(func(n *shopController) ui.TownAction {
		n.shopWearItemValues(slot, item)
		return ui.TownAction{}
	})
}

func (t *shopController) shopWearItemValues(slot int, item sim.ItemInstance) {
	_ = t.shopWearItemValuesOrdered(slot, item, nil)
}

func (t *shopController) shopWearItemValuesOrdered(slot int, item sim.ItemInstance, complete func(before mapload.PartyMember, old, other sim.ItemInstance, otherSlot int) error) error {
	if member := t.shopPartyMember(t.shopMemberIndex()); member != nil && mapload.HasSourceActor(*member) {
		if next, _, ok := mapload.SourceTownEquipment(*member, t.in.Table, -1, slot, item, false); ok {
			t.commitShopSourceEquipment(member, next, slot)
			return nil
		}
		return fmt.Errorf("cannot wear that")
	}
	if t.sess.originalCity != nil {
		t.sess.originalCity.trade = nil
	}
	i := t.shopMemberIndex()
	worn := t.shopWornItemSlots(i)
	if worn == nil || slot < 1 || slot > sim.EquipSlots {
		return fmt.Errorf("invalid equipment slot")
	}
	member := t.shopPartyMember(i)
	before := mapload.CloneParty([]mapload.PartyMember{*member})[0]
	member.RetireOriginalHuman()
	// A shield beside the legacy drawn-weapon fallback first makes that weapon
	// real in slot 1; the wear rule below then takes it to the pack when it
	// fills both hands, and the shield is worn alone.
	if slot == 2 && worn[0].Empty() {
		if code, ok := t.shopWeaponFallbackCode(i); ok {
			materializeStartingWeapon(member)
			worn[0] = mapload.ItemInstanceFromCode(code, t.in.Table)
		}
	}
	old := worn[slot-1]
	if slot == 1 {
		if old.Empty() {
			if code, ok := t.shopWeaponFallbackCode(i); ok {
				old = mapload.ItemInstanceFromCode(code, t.in.Table)
			}
		}
		materializeStartingWeapon(member)
	}
	// other is the item the wear takes off the opposite hand, and otherSlot
	// its one-based slot (mapload.EquipmentDisplacement).
	var other sim.ItemInstance
	otherSlot := mapload.EquipmentDisplacement(slot, item.Code, *worn, t.in.Table)
	if otherSlot != 0 {
		other = worn[otherSlot-1]
		worn[otherSlot-1] = sim.ItemInstance{}
	}
	worn[slot-1] = wearTown(t.in.Table, slot, item.Clone())
	syncShopWornCodes(member, *worn)
	// A restored book is authoritative at the next mint. Commit teaching
	// from this NEW equip now; replaying every worn item would change the
	// saved book, while waiting for mint would lose this later acquisition.
	if member.SpellbookRestored && member.Mage {
		var added [sim.EquipSlots]sim.ItemInstance
		added[0] = item
		_, _, taught := mapload.EquippedPoolEffects(added)
		for id := uint16(1); int(id) <= sim.BookSpellCount(mapload.SpellGameOf(t.in.Table)); id++ {
			if taught&(uint32(1)<<id) != 0 {
				learnPartySpell(member, id, t.in.Table)
			}
		}
	}
	// The city route takes old and other off where it knows their city nodes.
	if complete != nil {
		if err := complete(before, old, other, otherSlot); err != nil {
			return err
		}
		refreshDerivedPartyBook(member, t.in.Table)
		t.composeShopFaces()
		return nil
	}
	values := townWornHolder{table: t.in.Table}
	old, other = takeOffTown(values, slot, old), takeOffTown(values, otherSlot, other)
	// The opposite hand's item goes in first, so the displaced one stands
	// before it (UNIT-362).
	var off []sim.ItemInstance
	for _, it := range []sim.ItemInstance{other, old} {
		if !it.Empty() {
			off = append(off, it)
		}
	}
	if len(off) != 0 {
		t.setShopPackItemInstances(t.shopPackWith(t.shopPackIndex(), off...))
	}
	mapload.UpdatePartyLoad(before, member, t.in.Table, true, true)
	refreshDerivedPartyBook(member, t.in.Table)
	t.composeShopFaces()
	return nil
}

// shopTakeOnePackUnit removes exactly one unit of code from the shown
// member's own pack, reporting whether one was there to take — shopFromPack's
// own removal loop (its own doc), narrowed to one unit taken by code rather
// than by stack index, since a doll drop names an item and not a position.
func (t *shopController) shopTakeOnePackUnit(code uint16) bool {
	return t.shopTakeOnePackItem(sim.PlainItem(code))
}

func shopItemMatchesSelection(candidate, selected sim.ItemInstance) bool {
	if selected.ObjectID != 0 {
		return sim.SameUnit(candidate, selected, sim.UnitObject)
	}
	return sim.SameUnit(candidate, selected, sim.UnitPriced)
}

func (t *shopController) shopTakeOnePackItem(item sim.ItemInstance) bool {
	items := t.shopPackItemInstances()
	for i, candidate := range items {
		if shopItemMatchesSelection(candidate, item) {
			return t.setShopPackItemInstances(append(items[:i:i], items[i+1:]...))
		}
	}
	return false
}

// shopWear is shopEquipFromPack's and shopEquipFromShelf's own shared act:
// EquipTarget's slot, shopUsable's refusal, and the swap — mapWorld's own
// enqueueEquip (world.go) restated over the party record. EITHER REFUSAL
// TOUCHES NOTHING: both are asked before shopWearInto, on equip's own
// totality.
func (t *shopController) shopWear(code data.ItemCode) (slot int, ok bool, action ui.TownAction) {
	slot, ok = EquipTarget(code, t.in.Table)
	if !ok {
		return 0, false, ui.TownAction{}
	}
	if !t.shopUsable(code) {
		return 0, false, ui.TownAction{}
	}
	if !t.shopHasActorContainer() {
		worn := t.shopWornItemSlots(t.shopMemberIndex())
		if worn != nil && (!worn[slot-1].Empty() || slot == 1 && !worn[1].Empty() || slot == 2 && t.shopShieldDisplacesWeapon()) {
			return 0, false, ui.TownAction{}
		}
	}
	return slot, true, ui.TownAction{}
}

func (t *shopController) shopWearInstance(item sim.ItemInstance) (int, bool, ui.TownAction) {
	if _, layer := mapload.LayerItem(t.in.Table, item.Code); layer {
		return 0, false, ui.TownAction{}
	}
	m := t.shopPartyMember(t.shopMemberIndex())
	if m == nil || !mapload.HasSourceActor(*m) {
		return t.shopWear(data.ItemCode(item.Code))
	}
	slot, ok := sourceWearSlot(item, t.in.Table)
	if !ok {
		return 0, false, ui.TownAction{}
	}
	if !t.shopUsable(data.ItemCode(item.Code)) {
		return 0, false, ui.TownAction{}
	}
	return slot, true, ui.TownAction{}
}

// sourceWearSlot is the slot a member who keeps an original save's state
// wears item in: a saved concrete object's own slot, not its appearance-code
// class; false for none.
func sourceWearSlot(item sim.ItemInstance, table *mapload.Table) (int, bool) {
	item = mapload.SourceConstructedItem(item, table)
	slot := 0
	switch item.SourceEquipment.Class {
	case sim.SourceWeapon:
		slot = 1
	case sim.SourceShield:
		slot = 2
	case sim.SourceArmor:
		slot = int(item.SourceEquipment.OwnKind)
	}
	return slot, slot >= 1 && slot <= sim.EquipSlots
}

func (t *shopController) commitShopSourceEquipment(member *mapload.PartyMember, next mapload.PartyMember, slot int) {
	if slot == 1 {
		materializeStartingWeapon(&next)
	}
	*member = next
	if t.sess.originalCity != nil {
		t.sess.originalCity.trade = nil
	}
	t.composeShopFaces()
}

// shopShieldDisplacesWeapon reports whether wearing a shield takes the shown
// member's weapon, real or drawn as the starting fallback, off into the pack.
func (t *shopController) shopShieldDisplacesWeapon() bool {
	i := t.shopMemberIndex()
	worn := t.shopWornItemSlots(i)
	if worn == nil {
		return false
	}
	code := worn[0].Code
	if code == 0 {
		fallback, ok := t.shopWeaponFallbackCode(i)
		if !ok {
			return false
		}
		code = fallback
	}
	return mapload.WeaponBlocksShield(data.ItemCode(code), t.in.Table)
}

// shopBookReader recognizes the shop's non-World equivalent of KindReadBook.
// It only validates; callers remove or buy exactly one source unit before
// committing the spellbook bit, so every refusal is mutation-free.
func (t *shopController) shopBookReader(item sim.ItemInstance) (*mapload.PartyMember, uint16, ui.TownAction, bool) {
	spell, readable := item.BookSpell(mapload.SpellGameOf(t.in.Table))
	if !readable {
		return nil, 0, ui.TownAction{}, false
	}
	member := t.shopPartyMember(t.shopMemberIndex())
	if member == nil || !member.Mage {
		return nil, 0, ui.TownAction{}, true
	}
	if !partyBookReader(member, t.in.Table).Admits(spell) {
		return nil, 0, ui.TownAction{}, true
	}
	return member, spell, ui.TownAction{}, true
}

// shopReadBook is the town side of the one read-book transaction: consume
// runs after the spell is learned into the view and before the member keeps it.
func (t *shopController) shopReadBook(member *mapload.PartyMember, spell uint16, consume func() bool) bool {
	return readPartyBook(member, spell, t.in.Table, consume)
}

// shopEquipFromPack wears the shown member's own pack strip cell i (spec
// bullet 1: "picked up from the pack bar ... and released on the doll,
// where it is processed exactly as the screen's own equip path processes
// it, wear rule included"). i IS THE STRIP'S OWN RAW INDEX, ShopClick's own
// PackCell arm's numbering — the money cell counted at 0 — so a press on
// the money cell resolves to no stack and is refused the same way an empty
// cell already is.
func (t *shopController) shopEquipFromPack(i int) ui.TownAction {
	if action, handled := t.shopToggleLayer(i); handled {
		return action
	}
	if t.hasCityShopTopology() {
		if k := t.packStack(i); k < 0 || k >= len(t.shopPackStacks()) {
			return ui.TownAction{}
		}
		return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) { return n.cityShopEquipPack(n.packStack(i)) })
	}
	return t.withCityBookMutation(func(n *shopController) ui.TownAction { return n.shopEquipFromPackValues(i) })
}

func (t *shopController) shopEquipFromPackValues(i int) ui.TownAction {
	stacks := t.shopPackStacks()
	k := t.packStack(i)
	if k < 0 || k >= len(stacks) {
		return ui.TownAction{}
	}
	item := stacks[k].Instance()
	if user, refusal, potion := t.shopPotionUser(item); potion {
		if user == nil {
			return refusal
		}
		if !t.shopTakeOnePackItem(item) {
			return ui.TownAction{}
		}
		t.storeShopPackIndex(k)
		t.shopDrinkPotion(item)
		return ui.TownInfo("used")
	}
	if reader, spell, refusal, readable := t.shopBookReader(item); readable {
		if reader == nil {
			return refusal
		}
		if !t.shopReadBook(reader, spell, func() bool { return t.shopTakeOnePackItem(item) }) {
			return ui.TownAction{}
		}
		t.storeShopPackIndex(k)
		return ui.TownInfo("learned")
	}
	slot, ok, refusal := t.shopWearInstance(item)
	if !ok {
		return refusal
	}
	member := t.shopPartyMember(t.shopMemberIndex())
	if mapload.HasSourceActor(*member) {
		next, _, ok := mapload.SourceTownEquipment(*member, t.in.Table, k, slot, item, false)
		if !ok {
			return ui.TownAction{}
		}
		t.commitShopSourceEquipment(member, next, slot)
		return ui.TownInfo("worn")
	}
	if !t.shopTakeOnePackItem(item) {
		return ui.TownAction{}
	}
	t.storeShopPackIndex(k)
	t.shopWearItemValues(slot, item)
	return ui.TownInfo("worn")
}

// shopEquipFromShelf buys and equips the raw shelf index (DIV-087). Slot,
// class and purse checks precede removal; refusal preserves stock and gold.
// Original shelf-to-doll payment remains unestablished by that divergence.
func (t *shopController) shopEquipFromShelf(i int) ui.TownAction {
	if t.hasCityShopTopology() {
		return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) { return n.cityShopEquipShelf(n.shelfBase + i) })
	}
	return t.withCityBookMutation(func(n *shopController) ui.TownAction { return n.shopEquipFromShelfValues(i) })
}

// merchantSells reports that the shop sells the customer one unit of item.
func (t *shopController) merchantSells(item ShopItem) bool {
	return t.deal().rules().sells(item, 1, int64(t.sess.Town.Gold()))
}

func (t *shopController) shopEquipFromShelfValues(i int) ui.TownAction {
	if t.shopChosen < 0 || t.shopChosen >= len(t.rack()) {
		return ui.TownAction{}
	}
	room := t.rack()[t.shopChosen]
	if !room.stocked {
		return ui.TownAction{}
	}
	items := t.deal().Shelf(room.shelf)
	k := t.shelfBase + i
	if k < 0 || k >= len(items) {
		return ui.TownAction{}
	}
	item := items[k]
	if user, refusal, potion := t.shopPotionUser(item.Instance()); potion {
		if user == nil {
			return refusal
		}
		if !t.merchantSells(item) {
			return ui.TownAction{}
		}
		if _, ok := t.deal().RemoveFromShelf(room.shelf, k, 1); !ok {
			return ui.TownAction{}
		}
		t.sess.Town.gold -= int(item.Price)
		t.shopDrinkPotion(item.Instance())
		return ui.TownInfo("used")
	}
	if reader, spell, refusal, readable := t.shopBookReader(item.Instance()); readable {
		if reader == nil {
			return refusal
		}
		if !t.merchantSells(item) {
			return ui.TownAction{}
		}
		if !t.shopReadBook(reader, spell, func() bool {
			if _, ok := t.deal().RemoveFromShelf(room.shelf, k, 1); !ok {
				return false
			}
			t.sess.Town.gold -= int(item.Price)
			return true
		}) {
			return ui.TownAction{}
		}
		return ui.TownInfo(fmt.Sprintf("bought and learned for %d gold; you have %d left", item.Price, t.sess.Town.Gold()))
	}
	slot, ok, refusal := t.shopWearInstance(item.Instance())
	if !ok {
		return refusal
	}
	if !t.merchantSells(item) {
		return ui.TownAction{}
	}
	member := t.shopPartyMember(t.shopMemberIndex())
	if mapload.HasSourceActor(*member) {
		next, _, ok := mapload.SourceTownEquipment(*member, t.in.Table, -1, slot, item.Instance(), false)
		if !ok {
			return ui.TownAction{}
		}
		if _, ok := t.deal().RemoveFromShelf(room.shelf, k, 1); !ok {
			return ui.TownAction{}
		}
		t.sess.Town.gold -= int(item.Price)
		t.commitShopSourceEquipment(member, next, slot)
		return ui.TownInfo(fmt.Sprintf("bought and worn for %d gold; you have %d left", item.Price, t.sess.Town.Gold()))
	}
	// ONE UNIT, NOT THE ELEMENT. A shelf element can hold several units since
	// `DIV-322`, and this gesture buys and wears exactly one: the purse is
	// debited item.Price once, just below, so taking the whole stack would
	// wear one and give the rest away.
	if _, ok := t.deal().RemoveFromShelf(room.shelf, k, 1); !ok {
		return ui.TownAction{}
	}
	t.sess.Town.gold -= int(item.Price)
	t.shopWearItemValues(slot, item.Instance())
	return ui.TownInfo(fmt.Sprintf("bought and worn for %d gold; you have %d left", item.Price, t.sess.Town.Gold()))
}

func (t *shopController) shopEquipFromTable(i int) ui.TownAction {
	if t.hasCityShopTopology() {
		return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) { return n.cityShopEquipTable(i) })
	}
	return t.withCityBookMutation(func(n *shopController) ui.TownAction { return n.shopEquipFromTableValues(i) })
}

func (t *shopController) shopEquipFromTableValues(i int) ui.TownAction {
	table := t.deal().Table()
	if i < 0 || i >= len(table) {
		return ui.TownAction{}
	}
	place := table[i]
	if user, refusal, potion := t.shopPotionUser(place.ShopItem.Instance()); potion {
		if user == nil {
			return refusal
		}
		if !place.Mine && !t.merchantSells(place.ShopItem) {
			return ui.TownAction{}
		}
		taken, ok := t.deal().TakeOffTable(i, 1)
		if !ok {
			return ui.TownAction{}
		}
		if !taken.Mine {
			t.sess.Town.gold -= int(taken.ShopItem.Price)
		}
		t.storeShopPackIndex(i)
		t.shopDrinkPotion(taken.ShopItem.Instance())
		return ui.TownInfo("used")
	}
	if reader, spell, refusal, readable := t.shopBookReader(place.ShopItem.Instance()); readable {
		if reader == nil {
			return refusal
		}
		if !place.Mine && !t.merchantSells(place.ShopItem) {
			return ui.TownAction{}
		}
		var taken ShopPlace
		if !t.shopReadBook(reader, spell, func() bool {
			var ok bool
			if taken, ok = t.deal().TakeOffTable(i, 1); !ok {
				return false
			}
			if !taken.Mine {
				t.sess.Town.gold -= int(taken.ShopItem.Price)
			}
			return true
		}) {
			return ui.TownAction{}
		}
		t.storeShopPackIndex(i)
		if taken.Mine {
			return ui.TownInfo("learned")
		}
		return ui.TownInfo(fmt.Sprintf("bought and learned for %d gold; you have %d left", taken.ShopItem.Price, t.sess.Town.Gold()))
	}
	slot, ok, refusal := t.shopWearInstance(place.ShopItem.Instance())
	if !ok {
		return refusal
	}
	if !place.Mine && !t.merchantSells(place.ShopItem) {
		return ui.TownAction{}
	}
	member := t.shopPartyMember(t.shopMemberIndex())
	if mapload.HasSourceActor(*member) {
		from := *member
		from.StorePackAt(sim.PackIndexOf(uint32(i)))
		next, _, ok := mapload.SourceTownEquipment(from, t.in.Table, -1, slot, place.ShopItem.Instance(), false)
		if !ok {
			return ui.TownAction{}
		}
		if _, ok := t.deal().TakeOffTable(i, 1); !ok {
			return ui.TownAction{}
		}
		if !place.Mine {
			t.sess.Town.gold -= int(place.ShopItem.Price)
		}
		t.commitShopSourceEquipment(member, next, slot)
		return ui.TownInfo("worn")
	}
	taken, ok := t.deal().TakeOffTable(i, 1)
	if !ok {
		return ui.TownAction{}
	}
	t.storeShopPackIndex(i)
	if taken.Mine {
		t.shopWearItemValues(slot, taken.ShopItem.Instance())
		return ui.TownInfo("worn")
	}
	t.sess.Town.gold -= int(taken.ShopItem.Price)
	t.shopWearItemValues(slot, taken.ShopItem.Instance())
	return ui.TownInfo(fmt.Sprintf("bought and worn for %d gold; you have %d left", taken.ShopItem.Price, t.sess.Town.Gold()))
}

// shopUnequipDoll moves the one-based worn slot into the pack. Slot 1 can
// resolve the drawn starting-weapon fallback and permanently materializes it,
// preventing another removal from creating a second starting weapon.
func (t *shopController) shopUnequipDoll(slot int) ui.TownAction {
	if t.hasCityShopTopology() {
		return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) { return n.cityShopUnequip(slot, false) })
	}
	return t.withCityBookMutation(func(n *shopController) ui.TownAction { return n.shopUnequipDollValues(slot) })
}

func (t *shopController) shopUnequipDollValues(slot int) ui.TownAction {
	if member := t.shopPartyMember(t.shopMemberIndex()); member != nil && mapload.HasSourceActor(*member) {
		from := *member
		from.StorePackAt(t.shopTakeOffIndex())
		next, _, ok := mapload.SourceTownEquipment(from, t.in.Table, -1, slot, sim.ItemInstance{}, true)
		if !ok {
			return ui.TownAction{}
		}
		next.StorePackAt(member.PackAt())
		t.commitShopSourceEquipment(member, next, slot)
		return ui.TownInfo("off, into the pack")
	}
	i := t.shopMemberIndex()
	worn := t.shopWornItemSlots(i)
	if worn == nil || slot < 1 || slot > sim.EquipSlots {
		return ui.TownAction{}
	}
	member := t.shopPartyMember(i)
	before := mapload.CloneParty([]mapload.PartyMember{*member})[0]
	item, viaFallback := worn[slot-1], false
	if slot == 1 {
		if item.Empty() {
			if code, ok := t.shopWeaponFallbackCode(i); ok {
				item = mapload.ItemInstanceFromCode(code, t.in.Table)
				viaFallback = true
			}
		}
	}
	if item.Empty() {
		return ui.TownAction{}
	}
	if !t.shopHasActorContainer() {
		return ui.TownAction{}
	}
	// Retire the starting-weapon fallback even when the removed weapon was real;
	// otherwise the next removal could create another unit from the fallback.
	if slot == 1 {
		materializeStartingWeapon(member)
	}
	if !viaFallback {
		worn[slot-1] = sim.ItemInstance{}
	}
	syncShopWornCodes(member, *worn)
	t.setShopPackItemInstances(t.shopPackWith(t.shopTakeOffIndex(), takeOffTown(townWornHolder{table: t.in.Table}, slot, item)))
	mapload.UpdatePartyLoad(before, member, t.in.Table, true, true)
	refreshDerivedPartyBook(member, t.in.Table)
	t.composeShopFaces()
	return ui.TownInfo("off, into the pack")
}

// shopUnequipToTable moves the worn occurrence to a player table place
// (DIV-089). A full table leaves equipment unchanged. Slot 1 resolves and
// retires the starting-weapon fallback, as removal to the pack does.
func (t *shopController) shopUnequipToTable(slot int) ui.TownAction {
	if t.hasCityShopTopology() {
		return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) { return n.cityShopUnequip(slot, true) })
	}
	return t.withCityBookMutation(func(n *shopController) ui.TownAction { return n.shopUnequipToTableValues(slot) })
}

func (t *shopController) shopUnequipToTableValues(slot int) ui.TownAction {
	if member := t.shopPartyMember(t.shopMemberIndex()); member != nil && mapload.HasSourceActor(*member) {
		next, item, ok := mapload.SourceTownEquipment(*member, t.in.Table, -1, slot, sim.ItemInstance{}, false)
		if !ok {
			return ui.TownAction{}
		}
		trade := cloneShopMutation(t.deal())
		shopItem := shopItemFromInstance(item, 1)
		shopItem.Price = t.shopItemValue(item)
		shopItem = t.ownShopItem(shopItem, -1)
		if idx, found := shopFindJoinPlace(trade.Table(), shopItem, true, 0, t.shopJoin(true)); found {
			ok = trade.growOwnedTablePlace(idx, shopItem)
		} else {
			ok = trade.PutOnTable(shopItem)
		}
		if !ok {
			return ui.TownAction{}
		}
		t.shopRevealTradeTable()
		*t.deal() = *trade
		t.commitShopSourceEquipment(member, next, slot)
		return ui.TownInfo("on the table")
	}
	i := t.shopMemberIndex()
	worn := t.shopWornItemSlots(i)
	if worn == nil || slot < 1 || slot > sim.EquipSlots {
		return ui.TownAction{}
	}
	member := t.shopPartyMember(i)
	before := mapload.CloneParty([]mapload.PartyMember{*member})[0]
	item, viaFallback := worn[slot-1], false
	if slot == 1 {
		if item.Empty() {
			if code, ok := t.shopWeaponFallbackCode(i); ok {
				item = mapload.ItemInstanceFromCode(code, t.in.Table)
				viaFallback = true
			}
		}
	}
	if item.Empty() {
		return ui.TownAction{}
	}
	t.shopRevealTradeTable()
	item = takeOffTown(townWornHolder{table: t.in.Table}, slot, item)
	price := t.shopItemValue(item)
	shopItem := shopItemFromInstance(item, 1)
	shopItem.Price = price
	shopItem = t.ownShopItem(shopItem, -1)
	if idx, found := shopFindJoinPlace(t.deal().Table(), shopItem, true, 0, t.shopJoin(true)); found {
		if !t.deal().growOwnedTablePlace(idx, shopItem) {
			return ui.TownAction{}
		}
	} else if !t.deal().PutOnTable(shopItem) {
		return ui.TownAction{}
	}
	// shopUnequipDoll's own rule, on the same slot and for the same reason
	// (R2): a real weapon staged on the table has left the member exactly as
	// one put in his pack has.
	if slot == 1 {
		materializeStartingWeapon(member)
	}
	if !viaFallback {
		worn[slot-1] = sim.ItemInstance{}
	}
	syncShopWornCodes(member, *worn)
	member.RetireOriginalHuman()
	mapload.UpdatePartyLoad(before, member, t.in.Table, true, true)
	refreshDerivedPartyBook(member, t.in.Table)
	t.composeShopFaces()
	return ui.TownInfo("on the table")
}

// shopRevealTradeTable closes the inspection-only spellbook before an item is
// staged on the same five-place region. The book and the table deliberately
// share one rectangle; leaving the book open while these producer paths ran
// filled invisible places until a sixth item reported a seemingly impossible
// full table. Every production producer converges here: shelf, pack, and doll.
// Closing first also makes a genuine full-table refusal self-explanatory,
// because the five occupied places are visible on the frame that reports it.
func (t *shopController) shopRevealTradeTable() {
	if t != nil {
		t.shopBook = false
	}
}

// shopParty is the party the shop trades with, materialised so a purchase has
// somewhere to land. NextParty answers a fresh default hero where nothing has
// been carried yet, and that hero is who walks out of the gates — so writing him
// down here is what makes the item he just bought his.
func (t *shopController) shopParty() []mapload.PartyMember {
	party := t.customers()
	if len(*party) == 0 && t.shop.fresh != nil {
		*party = t.shop.fresh()
	}
	return *party
}

// shopPackItems is the SHOWN party member's container (SHOP-PICKER-043: the
// grid at (0,390,480,480) is bound to member+0xdc, the shown member's own, and
// one press of the picker rebinds it).
//
// A MEMBER WITH NO Carry KEEPS HIS OWN Carried SLICE and no Carry is created for
// him. mapload.Carry is reached by pointer precisely so that a wholly zero
// Equipped array means "wearing nothing"; minting one here for a member who has
// never finished a mission would strip what he starts wearing.
func (t *shopController) shopPackItems() []uint16 {
	if bag := t.shopBag(); bag != nil {
		var codes []uint16
		for _, item := range *bag {
			codes = append(codes, item.Code)
		}
		return codes
	}
	party := t.shopParty()
	if len(party) == 0 {
		return nil
	}
	m := party[t.shopMemberIndex()]
	if m.Carry != nil {
		return m.Carry.Items
	}
	return m.Carried
}

// shopPackStacks is the pack folded into stacks, which is what a row and a
// table place both address.
func (t *shopController) shopPackStacks() []sim.ItemStack {
	if t.hasCityShopTopology() {
		if member := t.shopPartyMember(t.shopMemberIndex()); member != nil {
			return cityMemberStacks(*member, t.in.Table)
		}
		return nil
	}
	if m := t.shopPartyMember(t.shopMemberIndex()); t.shopBag() == nil && t.row.packRead == nil && m != nil && m.Carry != nil && m.Carry.OrderedStacks != nil {
		out := make([]sim.ItemStack, len(m.Carry.OrderedStacks))
		for i, s := range m.Carry.OrderedStacks {
			out[i] = sim.StackItem(s.Instance(), s.Count)
		}
		return out
	}
	var out []sim.ItemStack
	for _, units := range t.shopPackUnits() {
		out = append(out, sim.StackItem(units[0], uint32(len(units))))
	}
	return out
}

// shopPackUnits is the shown units, those of one stack together.
func (t *shopController) shopPackUnits() [][]sim.ItemInstance {
	return mapload.PackElements(t.shopPackItemInstances(), t.shopUnitJoin())
}

// shopItemPrice is what one unit of code is worth (SHOP-PRICE-011).
//
// It reads the collection field B names, takes the row's own price cell and
// scales it by the shape and material the code's fields C and A name — the same
// arithmetic the generator prices a drawn item with, so an item bought at N and
// then put back on the table is still worth N.
//
// A CLASS THIS TREE CANNOT PRICE ANSWERS ZERO, which SHOP-SELL-010's own
// `elem+0x1c != 0` test reads as an item the shop will not pay for. Class 14 —
// the carried class, the quest documents and everything the mission scripts hand
// out — is the one a player will meet.
func (t *shopController) shopItemPrice(c data.ItemCode) int32 {
	return t.shopItemValue(sim.PlainItem(uint16(c)))
}

func (t *shopController) shopItemValue(item sim.ItemInstance) int32 {
	return t.row.value(item)
}

// tableItemValue is the first game's price of an item put on the table: the
// price it carries, else the one its code's row gives.
func (t *shopController) tableItemValue(item sim.ItemInstance) int32 {
	if item.Price != 0 {
		return item.Price
	}
	if t.in.Table == nil {
		return 0
	}
	return mapload.ItemInstanceFromCode(item.Code, t.in.Table).Price
}
