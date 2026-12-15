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

// ticket is the next deal ticket; 0 is never issued.
func (h *heldDeals) ticket() uint32 {
	h.next++
	return h.next
}

// applyHeld applies the page commands queued on mw.pending to the world a page
// holds. The world's step runs them; the other queued commands stay queued.
func (mw *mapWorld) applyHeld() sim.Report {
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
	mw.world.SetSackDocuments(mw.questDocuments())
	return sim.StepHeld(mw.world, held, &mw.deals)
}

func settledOK(rep sim.Report, kind uint8, key uint32) bool {
	return slices.ContainsFunc(rep.Settled, func(s sim.CommandSettled) bool { return s.Kind == kind && s.Key == key && s.OK })
}

// tradeCarried is the Shop deal on hero's pack and purse, applied by the
// world's step before it returns; it reports whether the world took it.
func (mw *mapWorld) tradeCarried(hero sim.EntityID, sold []int, bought []sim.ItemStack, purse uint32) bool {
	t := mw.deals.ticket()
	if mw.deals.trade == nil {
		mw.deals.trade = map[uint32]sim.TradeDeal{}
	}
	mw.deals.trade[t] = sim.TradeDeal{Sold: sold, Bought: bought, Purse: purse}
	defer delete(mw.deals.trade, t)
	mw.pending = append(mw.pending, sim.TradeCarried(hero, t))
	return settledOK(mw.applyHeld(), sim.KindTradeCarried, t)
}

// wearCarried is the Shop deal's body changes on hero, applied by the world's
// step before it returns; it reports whether the world took them.
func (mw *mapWorld) wearCarried(hero sim.EntityID, bought []sim.ItemStack, steps []sim.WearStep) bool {
	t := mw.deals.ticket()
	if mw.deals.wear == nil {
		mw.deals.wear = map[uint32]sim.WearDeal{}
	}
	mw.deals.wear[t] = sim.WearDeal{Bought: bought, Steps: steps}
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

// chooseInn is the visitor's request at the Inn, applied by the world's step
// before it returns: the actors it created and whether the world took it.
func (mw *mapWorld) chooseInn(v sim.BuildingVisit, request uint32) ([]sim.CreatedActor, bool) {
	mw.pending = append(mw.pending, sim.ChooseInn(v, request))
	rep := mw.applyHeld()
	return rep.CreatedActors, settledOK(rep, sim.KindChooseInn, request)
}
