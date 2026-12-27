package game

import (
	"slices"

	"againrom/pkg/sim"
)

// heldDeals keeps the lists of the deal commands queued on a mission until the
// world's step has read them. It is front-end state and never hashed.
type heldDeals struct {
	next  uint32
	trade map[uint32]sim.TradeDeal
	wear  map[uint32]sim.WearDeal
}

func (h *heldDeals) TradeDeal(ticket uint32) (sim.TradeDeal, bool) {
	d, ok := h.trade[ticket]
	return d, ok
}

func (h *heldDeals) WearDeal(ticket uint32) (sim.WearDeal, bool) {
	d, ok := h.wear[ticket]
	return d, ok
}

// ticket is the next deal ticket for the issuing player slot; 0 is never issued.
func (h *heldDeals) ticket(slot uint32) uint32 {
	h.next++
	return slot<<24 | h.next&0xffffff
}

func cloneGuard(guard *sim.DealGuard) *sim.DealGuard {
	if guard == nil {
		return nil
	}
	g := *guard
	g.Carried = slices.Clone(g.Carried)
	g.Positions = sim.ClonePositions(g.Positions)
	return &g
}

func cloneTakes(takes []sim.PackTake) []sim.PackTake {
	out := slices.Clone(takes)
	for i := range out {
		out[i].Sold, out[i].Guard = slices.Clone(out[i].Sold), cloneGuard(out[i].Guard)
	}
	return out
}

func cloneTradeDeal(d sim.TradeDeal) sim.TradeDeal {
	out := sim.TradeDeal{Sold: slices.Clone(d.Sold), Bought: slices.Clone(d.Bought), Purse: d.Purse, Learned: slices.Clone(d.Learned), Drunk: slices.Clone(d.Drunk)}
	out.Guard, out.Taken, out.Layout, out.Stock = cloneGuard(d.Guard), cloneTakes(d.Taken), clonePackLayout(d.Layout), cloneShopChange(d.Stock)
	return out
}

func clonePackLayout(l *sim.PackLayout) *sim.PackLayout {
	if l == nil {
		return nil
	}
	out := *l
	out.Elements = cloneItemInstances(l.Elements)
	return &out
}

func cloneWearDeal(d sim.WearDeal) sim.WearDeal {
	out := sim.WearDeal{Bought: slices.Clone(d.Bought), Steps: slices.Clone(d.Steps)}
	out.Guard, out.Taken, out.Layout, out.Stock = cloneGuard(d.Guard), cloneTakes(d.Taken), clonePackLayout(d.Layout), cloneShopChange(d.Stock)
	return out
}

// takeDealLists gathers the deal lists named by the page commands in cmds.
func (mw *mapWorld) takeDealLists(cmds []sim.Command) (trades map[uint32]sim.TradeDeal, wears map[uint32]sim.WearDeal) {
	for _, c := range cmds {
		switch c.Kind {
		case sim.KindTradeCarried:
			if d, ok := mw.deals.trade[c.Group]; ok {
				if trades == nil {
					trades = map[uint32]sim.TradeDeal{}
				}
				trades[c.Group] = cloneTradeDeal(d)
			}
		case sim.KindWearCarried:
			if d, ok := mw.deals.wear[c.Group]; ok {
				if wears == nil {
					wears = map[uint32]sim.WearDeal{}
				}
				wears[c.Group] = cloneWearDeal(d)
			}
		}
	}
	return trades, wears
}

// mergeDealLists installs the deal lists a received turn packet carried.
func (mw *mapWorld) mergeDealLists(trades map[uint32]sim.TradeDeal, wears map[uint32]sim.WearDeal) {
	for t, d := range trades {
		if mw.deals.trade == nil {
			mw.deals.trade = map[uint32]sim.TradeDeal{}
		}
		mw.deals.trade[t] = cloneTradeDeal(d)
	}
	for t, d := range wears {
		if mw.deals.wear == nil {
			mw.deals.wear = map[uint32]sim.WearDeal{}
		}
		mw.deals.wear[t] = cloneWearDeal(d)
	}
}

// dropDealLists removes the deal lists of the page commands cmds named.
func (mw *mapWorld) dropDealLists(cmds []sim.Command) {
	for _, c := range cmds {
		switch c.Kind {
		case sim.KindTradeCarried:
			delete(mw.deals.trade, c.Group)
		case sim.KindWearCarried:
			delete(mw.deals.wear, c.Group)
		}
	}
}

// dealGuard is the hero state a deal is computed against. A deal behind another
// one in flight is always guarded by the body too, so it falls with that one.
func (mw *mapWorld) dealGuard(hero sim.EntityID, withEquipped bool) (*sim.DealGuard, bool) {
	if mw == nil || mw.world == nil {
		return nil, false
	}
	world := mw.pageWorld()
	withEquipped = withEquipped || world != mw.world
	e, ok := world.Entity(hero)
	if !ok {
		return nil, false
	}
	carried, ok := world.CarriedStacks(hero)
	if !ok {
		return nil, false
	}
	g := &sim.DealGuard{Carried: carried, Purse: world.Balance(uint32(e.Owner)), CheckEq: withEquipped}
	if withEquipped {
		eq, ok := world.EquippedItems(hero)
		if !ok {
			return nil, false
		}
		g.Positions = world.Positions(hero)
		g.Equipped = eq
	}
	return g, true
}

// applyHeld applies the page commands queued on mw.pending to the world a page
// holds. The world's step runs them; the other queued commands stay queued. In
// lockstep the commands stay on mw.pending for the turn schedule to stamp.
func (mw *mapWorld) applyHeld() sim.Report {
	if mw.lockstep != nil {
		return sim.Report{}
	}
	equipped := mw.queuedEquipActors()
	var held []sim.Command
	kept := make([]sim.Command, 0, len(mw.pending))
	ignored := make([]bool, 0, len(mw.pending))
	for i, c := range mw.pending {
		if sim.PageKind(c.Kind) {
			held = append(held, c)
			continue
		}
		kept = append(kept, c)
		ignored = append(ignored, i < len(mw.pendingIgnored) && mw.pendingIgnored[i])
	}
	mw.pending, mw.pendingIgnored = kept, ignored
	mw.world.SetEquipmentClassRule(mw.equipmentClassRule(equipped))
	mw.world.SetPositionRule(mw.positionRule)
	report := sim.StepHeld(mw.world, held, &mw.deals)
	mw.world.SetPositionRule(nil)
	mw.world.SetEquipmentClassRule(nil)
	mw.redressEquipped(equipped)
	return report
}

// pageFlight is one command of the local page in flight: its ticket, and the
// goods of the Shop at structure before the gesture that sent it.
type pageFlight struct {
	key       uint32
	visit     *missionShopVisit
	structure sim.StructureID
	goods     *Shop
}

// pageWorld is the world the local page reads: the one its commands in flight
// lead to, else the mission's.
func (mw *mapWorld) pageWorld() *sim.World {
	if p := mw.pageFor(mw.localSlot); p.ahead != nil {
		return p.ahead
	}
	return mw.world
}

// sendPage queues one page command for the turn schedule behind those in
// flight. It reports false, with nothing queued, when the world they lead to
// refuses the command, when one of them was refused already, or when its lists
// no longer fit the packet of the next turn.
func (mw *mapWorld) sendPage(c sim.Command) bool {
	p := mw.pageFor(mw.localSlot)
	if p.pagePending > 0 && p.ahead == nil || !mw.dealsFit(c) {
		return false
	}
	world := mw.pageWorld()
	world.SetPositionRule(mw.positionRule)
	ahead, ok := world.AfterPage([]sim.Command{c}, &mw.deals)
	world.SetPositionRule(nil)
	if ok {
		ahead.SetPositionRule(nil)
	}
	if !ok {
		return false
	}
	f := pageFlight{key: c.Group, visit: p.visit, goods: p.goods}
	if p.visit != nil {
		f.structure = p.visit.building.Structure
	}
	p.pagePending++
	p.flights, p.ahead = append(p.flights, f), ahead
	mw.pending = append(mw.pending, c)
	return true
}

// dealRoom is what a turn's packet keeps free for the orders of that turn.
const dealRoom = 1 << 18

// dealsFit reports that the commands that wait for the next turn, those the
// schedule put off among them, and c go into one packet with their lists. A
// packet that does not fit is never sent, and no turn runs after it.
func (mw *mapWorld) dealsFit(c sim.Command) bool {
	var off []sim.Command
	if mw.lockstep != nil {
		off = mw.lockstep.unsent.Commands
	}
	cmds := append(slices.Concat(off, mw.pending), c)
	trades, wears := mw.takeDealLists(cmds)
	frame, err := encodeNetFrame(TurnPacket{Commands: cmds, Trades: trades, Wears: wears})
	return err == nil && len(frame) <= netFrameLimit-dealRoom
}

// recallPage takes back the page commands queued since the page stood as was
// and the queue held n commands.
func (mw *mapWorld) recallPage(was playerPage, n int) {
	p := mw.pageFor(mw.localSlot)
	mw.dropDealLists(mw.pending[n:])
	mw.pending = mw.pending[:n]
	p.pagePending, p.flights, p.ahead = was.pagePending, was.flights, was.ahead
}

// observeSettledPages takes the local page's commands among queued, which the
// world's step just ran, out of flight. A refused deal puts the Shop's goods
// back as they stood before its gesture.
func (mw *mapWorld) observeSettledPages(queued []sim.Command, report sim.Report) {
	p := mw.pageFor(mw.localSlot)
	if mw.lockstep != nil && mw.view != nil {
		for _, result := range report.Settled {
			if result.Kind == sim.KindChooseInn && result.OK && result.Key != sim.InnGiveUp && result.InnOwner == mw.localSlot {
				words := mw.view.Words()
				postInnChoice(mw.view, &words, result.Choice)
			}
		}
	}
	for _, c := range queued {
		if c.Kind != sim.KindTradeCarried && c.Kind != sim.KindWearCarried {
			continue
		}
		if len(p.flights) == 0 || p.flights[0].key != c.Group {
			continue
		}
		f := p.flights[0]
		p.pagePending, p.flights = p.pagePending-1, p.flights[1:]
		if !settledOK(report, c.Kind, c.Group) {
			p.undoGoods(f)
		}
	}
	if p.pagePending == 0 {
		p.flights, p.ahead = nil, nil
	}
}

// undoGoods puts back on the open page the goods f's gesture moved, and with
// them those of the gestures after it, which the world refuses too. What the
// Shop holds by then is the World's, and the page's next refresh shows it.
func (p *playerPage) undoGoods(f pageFlight) {
	p.ahead = nil
	if f.goods == nil {
		return
	}
	for i := range p.flights {
		if p.flights[i].structure == f.structure {
			p.flights[i].goods = f.goods
		}
	}
	if v := p.visit; v != nil && v == f.visit && v.screen != nil && v.screen.visit == v {
		*v.screen.deal() = *cloneShopMutation(f.goods)
		v.screen.composeShopFaces()
	}
}

func settledOK(rep sim.Report, kind uint8, key uint32) bool {
	return slices.ContainsFunc(rep.Settled, func(s sim.CommandSettled) bool { return s.Kind == kind && s.Key == key && s.OK })
}

// guardTakes gives each take the guard of its unit.
func (mw *mapWorld) guardTakes(takes []sim.PackTake) bool {
	for i := range takes {
		g, ok := mw.dealGuard(takes[i].Hero, false)
		if !ok {
			return false
		}
		takes[i].Guard = g
	}
	return true
}

// tradeCarried is the Shop deal on hero's pack and purse, taken with what it
// takes from other units, applied by the world's step before it returns; it
// reports whether the world took it.
func (mw *mapWorld) tradeCarried(hero sim.EntityID, sold []int, bought []sim.ItemStack, purse int64, learned []uint16, drunk []sim.ItemStack, layout *sim.PackLayout, stock *sim.ShopChange, taken ...sim.PackTake) bool {
	guard, ok := mw.dealGuard(hero, false)
	if !ok || !mw.guardTakes(taken) {
		return false
	}
	t := mw.deals.ticket(mw.localSlot)
	if mw.deals.trade == nil {
		mw.deals.trade = map[uint32]sim.TradeDeal{}
	}
	mw.deals.trade[t] = sim.TradeDeal{Sold: sold, Bought: bought, Purse: purse, Guard: guard, Learned: learned, Drunk: drunk, Taken: taken, Layout: layout, Stock: stock}
	if mw.lockstep != nil {
		sent := mw.sendPage(sim.TradeCarried(hero, t))
		if !sent {
			delete(mw.deals.trade, t)
		}
		return sent
	}
	defer delete(mw.deals.trade, t)
	mw.pending = append(mw.pending, sim.TradeCarried(hero, t))
	return settledOK(mw.applyHeld(), sim.KindTradeCarried, t)
}

// wearCarried is the Shop deal's body changes on hero, applied by the world's
// step before it returns; it reports whether the world took them.
func (mw *mapWorld) wearCarried(hero sim.EntityID, bought []sim.ItemStack, steps []sim.WearStep, layout *sim.PackLayout, stock *sim.ShopChange, taken ...sim.PackTake) bool {
	guard, ok := mw.dealGuard(hero, true)
	if !ok || !mw.guardTakes(taken) {
		return false
	}
	t := mw.deals.ticket(mw.localSlot)
	if mw.deals.wear == nil {
		mw.deals.wear = map[uint32]sim.WearDeal{}
	}
	mw.deals.wear[t] = sim.WearDeal{Bought: bought, Steps: steps, Guard: guard, Taken: taken, Layout: layout, Stock: stock}
	if mw.lockstep != nil {
		sent := mw.sendPage(sim.WearCarried(hero, t))
		if !sent {
			delete(mw.deals.wear, t)
		}
		return sent
	}
	defer delete(mw.deals.wear, t)
	mw.pending = append(mw.pending, sim.WearCarried(hero, t))
	return settledOK(mw.applyHeld(), sim.KindWearCarried, t)
}

// openInn is the Inn's entry for the visit, applied by the world's step before
// the page reads the Inn's list.
func (mw *mapWorld) openInn(v sim.BuildingVisit, privilege byte) {
	mw.pending = append(mw.pending, sim.OpenInn(v, privilege))
	mw.applyHeld()
}

// innRequestOffered reports whether request names an option the Inn's current
// list holds for the visit.
func (mw *mapWorld) innRequestOffered(v sim.BuildingVisit, request uint32) bool {
	if request == sim.InnGiveUp {
		_, held := v.InnHeld(mw.world)
		return held
	}
	choices := v.InnOptions(mw.world)
	if request >= sim.InnOfferKey {
		return slices.ContainsFunc(choices, func(o sim.InnOption) bool { return o.Request == request })
	}
	return int(request) < len(choices)
}

func (mw *mapWorld) pendingInnOpen(v sim.BuildingVisit) bool {
	for _, c := range mw.pending {
		if c.Kind == sim.KindOpenInn && c.Entity == v.Entity && sim.StructureID(uint32(c.X)) == v.Structure {
			return true
		}
	}
	return false
}

// chooseInn is the visitor's request at the Inn, applied by the world's step
// before it returns: the actors it created and whether the world took it.
func (mw *mapWorld) chooseInn(v sim.BuildingVisit, request uint32) ([]sim.CreatedActor, bool) {
	if mw.lockstep != nil {
		if mw.world == nil || !mw.pendingInnOpen(v) && !mw.innRequestOffered(v, request) {
			return nil, false
		}
		mw.pending = append(mw.pending, sim.ChooseInn(v, request))
		return nil, true
	}
	mw.pending = append(mw.pending, sim.ChooseInn(v, request))
	rep := mw.applyHeld()
	mw.observeGrants(nil, rep.ItemGrants)
	return rep.CreatedActors, settledOK(rep, sim.KindChooseInn, request)
}
