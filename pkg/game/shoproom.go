package game

import (
	"fmt"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// Shop controls mutate the trade model and return one UI refresh action.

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

// shopUnitJoins is the rule for two units of a pack of units standing as one
// stack of the strip, equally enchanted items included (DIV-1473, DIV-4584).
func shopUnitJoins(held, unit sim.ItemInstance) bool {
	return sim.SameUnit(held, unit, sim.UnitPricedObject)
}

// refreshShopLoad derives member's load anew from the pack he holds; one with
// no carried load, or whose goods a bag holds, has none.
func (t *shopController) refreshShopLoad(member int) error {
	m := t.sess.Carried[member]
	if m.Carry == nil || t.row.bag != nil && t.row.bag(t.sess, member) != nil {
		return nil
	}
	return t.sess.partyItems(t.in.Table).writeShopStacks(member, cityMemberStacks(m, t.in.Table), true)
}

// shopBuyFits reports whether the pack takes what a buy would put in it.
func (t *shopController) shopBuyFits() bool {
	if t.row.packUnits == 0 {
		return true
	}
	bought, _, ok := cloneShopMutation(t.deal()).Buy(int32(t.sess.Town.Gold()))
	n := len(t.shopPackItemInstances())
	for _, item := range bought {
		n += int(item.Count)
	}
	return !ok || t.packHolds(n)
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

// shopPackItemInstances is the shown units of a pack of units: the bag, or
// the form the row's goods take in the member's own pack.
func (t *shopController) shopPackItemInstances() []sim.ItemInstance {
	var source []sim.ItemInstance
	if bag := t.shopBag(); bag != nil {
		source = *bag
	} else if t.row.packRead != nil && len(t.shopParty()) != 0 {
		source = t.row.packRead(t.sess, t.shopMemberIndex())
	}
	return cloneItemInstances(source)
}

// setShopPackItemInstances makes items the shown units; false when the
// member's load refuses them.
func (t *shopController) setShopPackItemInstances(items []sim.ItemInstance, refresh bool) bool {
	if held := t.shopBag(); held != nil {
		bag := make([]sim.ItemInstance, len(items))
		for k := range items {
			bag[k] = t.row.bagUnit(items[k])
		}
		*held = bag
		return true
	}
	return t.row.packWrite != nil && len(t.shopParty()) != 0 && t.row.packWrite(t.sess, t.shopMemberIndex(), items, refresh)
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

func (t *shopController) shopWeaponFallbackCode(i int) (code uint16, ok bool) {
	member := t.shopPartyMember(i)
	if member == nil || member.Weapon == nil || member.WeaponMaterialized {
		return 0, false
	}
	return uint16(member.Weapon.Code), true
}

// shopWearItemValuesOrdered fills the one-based slot and puts what it
// displaces in the pack. Slot 1 also resolves the starting-weapon fallback:
// each real write there sets WeaponMaterialized, so the fallback cannot
// reappear after the real weapon is removed.
func (t *shopController) shopWearItemValuesOrdered(slot int, item sim.ItemInstance, complete func(before mapload.PartyMember, old, other sim.ItemInstance, otherSlot int) error) error {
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
		units := mapload.AddToPack(t.shopPackItemInstances(), t.shopPackIndex(), shopUnitJoins, off...)
		if !t.setShopPackItemInstances(units, true) {
			return shopRefusal("the pack refuses the item")
		}
	}
	mapload.UpdatePartyLoad(before, member, t.in.Table, true, true)
	refreshDerivedPartyBook(member, t.in.Table)
	t.composeShopFaces()
	return nil
}

func shopItemMatchesSelection(candidate, selected sim.ItemInstance) bool {
	if selected.ObjectID != 0 {
		return sim.SameUnit(candidate, selected, sim.UnitObject)
	}
	return sim.SameUnit(candidate, selected, sim.UnitPriced)
}

// shopWear is the slot the shown member wears code in; ok is false when he
// cannot wear it.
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

// shopPackStacks is the pack folded into stacks, which is what a strip cell
// and a gesture both address.
func (t *shopController) shopPackStacks() []sim.ItemStack { return t.goods().stacks() }

// shopPackUnits is the shown units, those of one stack together.
func (t *shopController) shopPackUnits() [][]sim.ItemInstance {
	return mapload.PackElements(t.shopPackItemInstances(), shopUnitJoins)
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
