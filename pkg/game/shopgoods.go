package game

import (
	"errors"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// dealGoods holds the goods of a deal: the pack the strip shows, and what an
// item of the shelves, the table and the doll is. The page's row names its
// holder. cityGoods is a town's own objects, the ones its SAV holds;
// unitGoods is a list of units: the second game's hero bag or a companion's
// pack, or a pack on a map. The town's objects hold the companion's only.
type dealGoods interface {
	// act runs one gesture on the goods and keeps all of it or nothing.
	act(shopAct) ui.TownAction
	// stacks is the strip's stacks.
	stacks() []sim.ItemStack

	// bind gives an item of the shop the identity the holder keeps it by,
	// split takes n units off it, merge adds item to held and reprice writes
	// its price.
	bind(item ShopItem) (ShopItem, error)
	split(item ShopItem, n int32) (taken, rest ShopItem, err error)
	merge(held, item ShopItem) (ShopItem, error)
	reprice(item ShopItem, price int32) (ShopItem, error)

	// putShelf files item on shelf as the shop's profile does.
	putShelf(shelf ShopShelf, item ShopItem) error
	// takePack takes one unit, or all, off stack i of the strip; putPack is
	// the pack's one add: item joins the first equal stack or enters at the
	// insert index. refresh derives the owner's load anew.
	takePack(i int, whole, refresh bool) (ShopItem, error)
	putPack(item ShopItem, refresh bool) error
	movePack(source, target int, whole bool) error

	// wear puts the unit take takes on slot, what it displaces entering the
	// pack; stack is its pack stack, -1 for none. takeOff takes the item off
	// slot, into the pack or out of the party.
	wear(slot, stack int, take func() (ShopItem, error)) error
	takeOff(slot int, toPack bool) (ShopItem, error)
}

// unitGoods is the holder of a pack of units.
type unitGoods struct{ *shopController }

func unitDealGoods(t *shopController) dealGoods { return unitGoods{t} }

// act runs action in place: the bag and the deal of this holder lie outside
// the session's candidate copy, so a refusal puts back what stood before.
func (g unitGoods) act(action shopAct) ui.TownAction {
	t := g.shopController
	if t.sess == nil || t.sess.Town == nil {
		return ui.TownAction{}
	}
	undo := g.mark()
	var err error
	result := t.withCityBookMutation(func(n *shopController) ui.TownAction {
		var done ui.TownAction
		done, err = action(n)
		return done
	})
	var refused shopRefusal
	switch {
	case errors.As(err, &refused):
		result = ui.TownAction{}
	case err != nil:
		result = ui.TownAction{Msg: "cannot change shop items: " + err.Error()}
	case result.Msg == "" || result.Info:
		return result
	}
	undo()
	return result
}

// mark keeps what a gesture can change and answers how to put it back.
func (g unitGoods) mark() (undo func()) {
	t := g.shopController
	page, party := *t, mapload.CloneParty(t.shopParty())
	shop := cloneShopState(t.deal())
	gold, graph := t.sess.Town.gold, t.sess.Town.cityObjects
	var held []sim.ItemInstance
	if bag := t.shopBag(); bag != nil {
		held = *bag
	}
	var owner mapload.PartyMember
	if m := t.shopPackOwner(); m != nil {
		owner = *m
	}
	var drunk []sim.ItemInstance
	if t.row.drunk != nil {
		drunk = slices.Clone(*t.row.drunk)
	}
	return func() {
		*t = page
		if m := t.shopPackOwner(); m != nil {
			*m = owner
		}
		copy(t.sess.Carried, party)
		if bag := t.shopBag(); bag != nil {
			*bag = held
		}
		*t.deal() = *shop
		t.sess.Town.gold, t.sess.Town.cityObjects = gold, graph
		if t.row.drunk != nil {
			*t.row.drunk = drunk
		}
	}
}

func (g unitGoods) stacks() []sim.ItemStack {
	var out []sim.ItemStack
	for _, units := range g.shopPackUnits() {
		out = append(out, sim.StackItem(units[0], uint32(len(units))))
	}
	return out
}

func (g unitGoods) bind(item ShopItem) (ShopItem, error) { return item, nil }

func (g unitGoods) split(item ShopItem, n int32) (taken, rest ShopItem, err error) {
	taken, rest = g.deal().rules().split(item, int64(n))
	return taken.Clone(), rest, nil
}

func (g unitGoods) merge(held, item ShopItem) (ShopItem, error) {
	held.Count += item.Count
	held.Owners = append(slices.Clone(held.Owners), item.Owners...)
	return held, nil
}

func (g unitGoods) reprice(item ShopItem, price int32) (ShopItem, error) {
	item.Price = price
	return item, nil
}

func (g unitGoods) putShelf(shelf ShopShelf, item ShopItem) error {
	g.deal().returnToShelf(shelf, item)
	return nil
}

func (g unitGoods) takePack(i int, whole, refresh bool) (ShopItem, error) {
	stacks := g.stacks()
	if i < 0 || i >= len(stacks) {
		return ShopItem{}, shopRefusal("no such pack stack")
	}
	item, n := stacks[i].Instance(), int32(1)
	if whole {
		n = int32(stacks[i].Count)
	}
	left := n
	kept := slices.DeleteFunc(g.shopPackItemInstances(), func(unit sim.ItemInstance) bool {
		if left == 0 || !shopItemMatchesSelection(unit, item) {
			return false
		}
		left--
		return true
	})
	if left != 0 {
		return ShopItem{}, shopRefusal("the pack stack is short")
	}
	return shopItemFromInstance(item, n), g.setUnits(kept, refresh)
}

func (g unitGoods) putPack(item ShopItem, refresh bool) error {
	if !g.shopHasActorContainer() {
		return shopRefusal("no pack")
	}
	units := make([]sim.ItemInstance, item.Count)
	for i := range units {
		units[i] = item.Instance()
		if g.shopBag() != nil && g.row.bagUnit != nil {
			units[i] = g.row.bagUnit(units[i])
		}
	}
	return g.setUnits(mapload.AddToPack(g.shopPackItemInstances(), g.shopPackIndex(), shopUnitJoins, units...), refresh)
}

func (g unitGoods) setUnits(units []sim.ItemInstance, refresh bool) error {
	if !g.setShopPackItemInstances(units, refresh) {
		return shopRefusal("the pack refuses the item")
	}
	return nil
}

func (g unitGoods) movePack(source, target int, whole bool) error {
	planned, err := sim.ExecutePackDrag(g.stacks(), source, target, whole, func(v sim.ItemInstance) sim.ItemInstance { return v }, shownPackStore{g})
	if err == nil && !planned {
		return shopRefusal("pack move refused")
	}
	return err
}

func (g unitGoods) wear(slot, _ int, take func() (ShopItem, error)) error {
	item, err := take()
	if err != nil {
		return err
	}
	if g.shopSourceActor() {
		return g.sourceWear(slot, item)
	}
	return g.shopWearItemValuesOrdered(slot, item.Instance(), nil)
}

// sourceWear puts item on a member who keeps an original actor's state. The
// World's equip puts what it displaces in the member's own pack; when the
// strip shows a bag instead, each displaced item comes off into the bag first.
func (g unitGoods) sourceWear(slot int, item ShopItem) error {
	if g.shopBag() != nil {
		worn := *g.shopWornItemSlots(g.shopMemberIndex())
		for _, off := range []int{mapload.EquipmentDisplacement(slot, uint16(item.Code), worn, g.in.Table), slot} {
			if off == 0 || worn[off-1].Empty() {
				continue
			}
			if _, err := g.sourceTakeOff(off, true); err != nil {
				return err
			}
		}
	}
	member := g.shopPartyMember(g.shopMemberIndex())
	next, _, ok := mapload.SourceTownEquipment(*member, g.in.Table, -1, slot, item.Instance(), false)
	if !ok {
		return shopRefusal("cannot change that equipment")
	}
	g.commitShopSourceEquipment(member, next, slot)
	return nil
}

func (g unitGoods) sourceTakeOff(slot int, toPack bool) (ShopItem, error) {
	own := toPack && g.shopBag() == nil
	member := g.shopPartyMember(g.shopMemberIndex())
	next, removed, ok := mapload.SourceTownEquipment(*member, g.in.Table, -1, slot, sim.ItemInstance{}, own)
	if !ok {
		return ShopItem{}, shopRefusal("cannot change that equipment")
	}
	g.commitShopSourceEquipment(member, next, slot)
	item := shopItemFromInstance(removed, 1)
	if toPack && !own {
		return item, g.putPack(item, true)
	}
	return item, nil
}

func (g unitGoods) takeOff(slot int, toPack bool) (ShopItem, error) {
	if g.shopSourceActor() {
		return g.sourceTakeOff(slot, toPack)
	}
	i := g.shopMemberIndex()
	worn, _ := g.shopEquippedItem(i, slot)
	if worn.Empty() {
		return ShopItem{}, shopRefusal("nothing is worn in that slot")
	}
	member := g.shopPartyMember(i)
	before := mapload.CloneParty([]mapload.PartyMember{*member})[0]
	// Retire the starting-weapon fallback even when the removed weapon was real;
	// otherwise the next removal could create another unit from the fallback.
	if slot == 1 {
		materializeStartingWeapon(member)
	}
	slots := g.shopWornItemSlots(i)
	slots[slot-1] = sim.ItemInstance{}
	syncShopWornCodes(member, *slots)
	member.RetireOriginalHuman()
	item := shopItemFromInstance(takeOffTown(townWornHolder{table: g.in.Table}, slot, worn), 1)
	if toPack {
		if err := g.putPack(item, true); err != nil {
			return ShopItem{}, err
		}
	}
	if err := mapload.UpdatePartyLoad(before, member, g.in.Table, true, true); err != nil {
		return ShopItem{}, err
	}
	refreshDerivedPartyBook(member, g.in.Table)
	g.composeShopFaces()
	return item, nil
}
