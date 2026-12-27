package game

import (
	"fmt"

	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// wornGoods is what one change of the shown member's doll is to the holder of
// his goods. The steps of the change are wearOver and takeOffOver; the pack's
// add is the holder's putPack.
type wornGoods interface {
	// offBody makes value, taken off slot, an item outside the party.
	offBody(slot int, value sim.ItemInstance) (ShopItem, error)
	// onBody puts item on slot; the member's worn values hold it already.
	onBody(slot int, item ShopItem) error
	// settle derives the member's load after the change; before is him as he
	// stood.
	settle(before mapload.PartyMember) error
}

// sourceChange is one equipment change of a member who keeps an original
// actor's state, made by the World's own rules: what the holder asks the World
// to report, and commit, which makes next the member and answers the item that
// left the party.
type sourceChange struct {
	operations []sim.SourceEquipmentOperation
	commit     func(next mapload.PartyMember, removed sim.ItemInstance) (ShopItem, error)
}

// wearOver puts the unit take takes on slot, what it displaces entering the
// pack; stack is its pack stack, -1 for none.
func (t *shopController) wearOver(g dealGoods, slot, stack int, take func() (ShopItem, error)) error {
	if slot > sim.EquipSlots || !t.shopSourceActor() {
		item, err := take()
		if err != nil {
			return err
		}
		return t.wearNative(g, slot, item)
	}
	index, item, err := g.sourceUnit(stack, take)
	if err != nil {
		return err
	}
	// The World puts what it displaces in the member's own pack; when the
	// strip shows a bag instead, each displaced item comes off into it first.
	if t.shopBag() != nil {
		worn := *t.shopWornItemSlots(t.shopMemberIndex())
		for _, off := range []int{mapload.EquipmentDisplacement(slot, item.Code, worn, t.in.Table), slot} {
			if off == 0 || worn[off-1].Empty() {
				continue
			}
			if _, err := t.takeOffOver(g, off, true); err != nil {
				return err
			}
		}
	}
	_, err = t.equipSource(g, index, slot, item, false)
	return err
}

// takeOffOver takes the item off slot, into the pack or out of the party.
func (t *shopController) takeOffOver(g dealGoods, slot int, toPack bool) (ShopItem, error) {
	if slot > sim.EquipSlots || !t.shopSourceActor() {
		return t.takeOffNative(g, slot, toPack)
	}
	own := toPack && t.shopBag() == nil
	item, err := t.equipSource(g, -1, slot, ShopItem{}, own)
	if err != nil || !toPack || own {
		return item, err
	}
	return item, g.putPack(item, true)
}

// equipSource runs one change by the World's rules and commits it: the unit of
// pack stack index, else item, goes on slot; with neither slot is emptied.
func (t *shopController) equipSource(g dealGoods, index, slot int, item ShopItem, toPack bool) (ShopItem, error) {
	member := t.shopMemberIndex()
	change, err := g.sourceChange(index, item)
	if err != nil {
		return ShopItem{}, err
	}
	next, removed, ok := mapload.SourceTownEquipment(*t.shopPartyMember(member), t.in.Table, index, slot, item.Instance(), toPack, change.operations...)
	if !ok {
		return ShopItem{}, shopRefusal("cannot change that equipment")
	}
	out, err := change.commit(next, removed)
	if err != nil {
		return ShopItem{}, err
	}
	if slot == 1 {
		materializeStartingWeapon(t.shopPartyMember(member))
	}
	t.composeShopFaces()
	return out, nil
}

// wearNative fills the one-based slot and puts what it displaces in the pack.
// Slot 1 also resolves the starting-weapon fallback: each real write there
// sets WeaponMaterialized, so the fallback cannot reappear after the real
// weapon is removed.
func (t *shopController) wearNative(g dealGoods, slot int, item ShopItem) error {
	i := t.shopMemberIndex()
	worn := t.shopWornItemSlots(i)
	if worn == nil || slot < 1 || slot > 255 {
		return fmt.Errorf("invalid equipment slot")
	}
	body, err := g.body()
	if err != nil {
		return err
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
			worn[0] = mapload.MakeItem(code, t.in.Table)
		}
	}
	old, _ := t.shopEquippedItem(i, slot)
	if slot == 1 {
		materializeStartingWeapon(member)
	}
	// other is the item the wear takes off the opposite hand, and otherSlot
	// its one-based slot (mapload.EquipmentDisplacement).
	var other sim.ItemInstance
	value := item.Instance()
	otherSlot := mapload.EquipmentDisplacement(slot, mapload.CodeOf(value), *worn, t.in.Table)
	if otherSlot != 0 {
		other = worn[otherSlot-1]
		worn[otherSlot-1] = sim.ItemInstance{}
	}
	if slot > sim.EquipSlots {
		row, ok := mapload.PositionFor(t.in.Table, value.Code)
		if !ok || row.Position.Slot != slot {
			return fmt.Errorf("invalid wear position")
		}
		value.ObjectID = 0
		member.Positions = sim.WithPosition(member.Positions, sim.Position{Key: row.Position.Key, Slot: slot, Item: value})
	} else {
		worn[slot-1] = wearTown(t.in.Table, slot, value.Clone())
	}
	syncShopWornCodes(before, member, *worn, t.in.Table)
	// A restored book is authoritative at the next mint. Commit teaching
	// from this NEW equip now; replaying every worn item would change the
	// saved book, while waiting for mint would lose this later acquisition.
	if member.SpellbookRestored && member.Mage {
		var added [sim.EquipSlots]sim.ItemInstance
		added[0] = value
		_, _, taught := mapload.EquippedPoolEffects(added)
		game := mapload.SpellGameOf(t.in.Table)
		brought := sim.BroughtSpells(game, mapload.SpellRules(t.in.Table))
		for id := uint16(1); id < rules.SpellNumberLimit; id++ {
			bit := uint32(1) << id
			if taught&bit != 0 && (int(id) <= sim.BookSpellCount(game) || brought&bit != 0) {
				learnPartySpell(member, id, t.in.Table)
			}
		}
	}
	// The opposite hand's item goes in first, so the displaced one stands
	// before it (UNIT-362).
	var off []ShopItem
	for _, displaced := range []struct {
		slot  int
		value sim.ItemInstance
	}{{otherSlot, other}, {slot, old}} {
		if displaced.value.Empty() {
			continue
		}
		taken, err := body.offBody(displaced.slot, displaced.value)
		if err != nil {
			return err
		}
		off = append(off, taken)
	}
	if err := body.onBody(slot, item); err != nil {
		return err
	}
	return t.settleWorn(g, body, before, off)
}

func (t *shopController) takeOffNative(g dealGoods, slot int, toPack bool) (ShopItem, error) {
	i := t.shopMemberIndex()
	value, _ := t.shopEquippedItem(i, slot)
	if value.Empty() {
		return ShopItem{}, shopRefusal("nothing is worn in that slot")
	}
	if toPack && !t.shopHasActorContainer() {
		return ShopItem{}, shopRefusal("no pack")
	}
	body, err := g.body()
	if err != nil {
		return ShopItem{}, err
	}
	member := t.shopPartyMember(i)
	before := mapload.CloneParty([]mapload.PartyMember{*member})[0]
	member.RetireOriginalHuman()
	// Retire the starting-weapon fallback even when the removed weapon was real;
	// otherwise the next removal could create another unit from the fallback.
	if slot == 1 {
		materializeStartingWeapon(member)
	}
	worn := t.shopWornItemSlots(i)
	if slot > sim.EquipSlots {
		member.Positions = sim.WithPosition(member.Positions, sim.Position{Slot: slot})
	} else {
		worn[slot-1] = sim.ItemInstance{}
	}
	syncShopWornCodes(before, member, *worn, t.in.Table)
	item, err := body.offBody(slot, value)
	if err != nil {
		return ShopItem{}, err
	}
	var off []ShopItem
	if toPack {
		off = append(off, item)
	}
	return item, t.settleWorn(g, body, before, off)
}

// settleWorn ends a change of the doll: off enters the pack in order, and the
// load, the book and the drawn figure follow what the member holds now.
func (t *shopController) settleWorn(g dealGoods, body wornGoods, before mapload.PartyMember, off []ShopItem) error {
	for _, item := range off {
		if err := g.putPack(item, false); err != nil {
			return err
		}
	}
	if err := body.settle(before); err != nil {
		return err
	}
	refreshDerivedPartyBook(t.shopPartyMember(t.shopMemberIndex()), t.in.Table)
	t.composeShopFaces()
	return nil
}
