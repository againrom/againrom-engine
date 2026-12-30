package game

import (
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

	// body begins a change of the doll. For a member who keeps an original
	// actor's state sourceUnit is the unit a wear puts on, still in its pack
	// stack or taken by take (-1), and sourceChange the change's commit.
	body() (wornGoods, error)
	sourceUnit(stack int, take func() (ShopItem, error)) (index int, item ShopItem, err error)
	sourceChange(index int, item ShopItem) (sourceChange, error)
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
		if err == nil && n.row.undoBagSize != nil && !n.packHolds(n.row.undoBagSize(n.sess)) {
			err = shopRefusal("the pack holds no more")
		}
		return done
	})
	if err != nil {
		result = t.shopFailure(err, "cannot change shop items: ")
	} else if result.Msg == "" || result.Info {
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
	departure := t.sess.partyItems(nil).departure()
	var prior []mapload.PartyMember
	if departure != nil {
		prior = departure.party
	}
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
		if departure != nil && len(prior) == 0 {
			departure.party = prior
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
	units := g.shopPackUnits()
	if i < 0 || i >= len(units) {
		return ShopItem{}, shopRefusal("no such pack stack")
	}
	item, n := units[i][0], 1
	if whole {
		n = len(units[i])
	}
	// The cell's first unit states it, so the last ones leave.
	units[i] = units[i][:len(units[i])-n]
	return shopItemFromInstance(item, int32(n)), g.setUnits(slices.Concat(units...), refresh)
}

func (g unitGoods) putPack(item ShopItem, refresh bool) error {
	if !g.shopHasActorContainer() {
		return shopRefusal("no pack")
	}
	units := stackUnits(item)
	if g.shopBag() != nil && g.row.bagUnit != nil {
		for i := range units {
			units[i] = g.row.bagUnit(units[i])
		}
	}
	return g.setUnits(sim.AddToPack(g.shopPackItemInstances(), g.shopPackIndex(), mapload.SpellGameOf(g.in.Table), units...), refresh)
}

func (g unitGoods) setUnits(units []sim.ItemInstance, refresh bool) error {
	if !g.setShopPackItemInstances(units, refresh) {
		return shopRefusal("the pack refuses the item")
	}
	return nil
}

func (g unitGoods) movePack(source, target int, whole bool) error {
	planned, err := sim.ExecutePackDrag(g.stacks(), source, target, whole, mapload.SpellGameOf(g.in.Table), func(v sim.ItemInstance) sim.ItemInstance { return v }, shownPackStore{g})
	if err == nil && !planned {
		return shopRefusal("pack move refused")
	}
	return err
}

// unitBody is one change of the shown member's doll: his worn values are all
// there is to it.
type unitBody struct{ unitGoods }

func (g unitGoods) body() (wornGoods, error) { return unitBody{g}, nil }

func (b unitBody) offBody(slot int, value sim.ItemInstance) (ShopItem, error) {
	return shopItemFromInstance(takeOffTown(townWornHolder{table: b.in.Table}, slot, value), 1), nil
}

func (b unitBody) onBody(int, ShopItem) error { return nil }

func (b unitBody) settle(before mapload.PartyMember) error {
	return mapload.UpdatePartyLoad(before, b.shopPartyMember(b.shopMemberIndex()), b.in.Table, true, true)
}

func (g unitGoods) sourceUnit(_ int, take func() (ShopItem, error)) (int, ShopItem, error) {
	item, err := take()
	return -1, item, err
}

func (g unitGoods) sourceChange(int, ShopItem) (sourceChange, error) {
	return sourceChange{commit: func(next mapload.PartyMember, removed sim.ItemInstance) (ShopItem, error) {
		*g.shopPartyMember(g.shopMemberIndex()) = next
		return shopItemFromInstance(removed, 1), nil
	}}, nil
}
