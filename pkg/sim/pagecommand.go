package sim

import "slices"

// The commands a Shop or Inn page issues, and the take of the sack underfoot.
//
// A Command is a plain value, so a deal's lists do not ride in it: the command
// carries a ticket and the step asks its DealSource for the lists the ticket
// names. The source is the caller's, handed to the step that applies the
// command; the lists never enter the world's bytes or its hash. A plain Step
// has no source and refuses every deal command.

// DealGuard names the hero state a page computed its deal against. A nil guard
// applies without the check; a guard whose carried stacks, equipped items or
// owner purse no longer match refuses the command.
type DealGuard struct {
	Positions []Position `json:",omitempty"`
	Carried   []ItemStack
	Equipped  [EquipSlots]ItemInstance
	Purse     int64
	CheckEq   bool
}

// PackTake is what one Shop deal takes out of the pack of another unit of the
// customer's player: each Sold value names a pack element as TradeCarried's.
type PackTake struct {
	Hero  EntityID
	Sold  []int
	Guard *DealGuard
}

// TradeDeal is the lists of one Shop deal: TradeCarried's arguments.
type TradeDeal struct {
	Sold   []int
	Bought []ItemStack
	Purse  int64
	Guard  *DealGuard
	// Learned lists the spells the hero read from books during the visit.
	Learned []uint16
	// Drunk lists the potions the hero drank during the visit, each applied
	// to him as a pack potion is and used up.
	Drunk []ItemStack
	// Taken lists what leaves the packs of the player's other units.
	Taken []PackTake
	// Layout is the pack as the page shows it after the deal; nil keeps the
	// places the deal itself gives.
	Layout *PackLayout
	// Stock is what the deal does to the Shop's goods.
	Stock *ShopChange
}

// WearDeal is the lists of one Shop deal's body changes: WearCarried's
// arguments.
type WearDeal struct {
	Bought []ItemStack
	Steps  []WearStep
	Guard  *DealGuard
	Taken  []PackTake
	Layout *PackLayout
	Stock  *ShopChange
}

// withTaken runs a deal of hero's after taking taken out of the other packs and
// changing the Shop's goods by stock: the world keeps all of it or nothing.
func (w *World) withTaken(hero EntityID, taken []PackTake, stock *ShopChange, deal func(*World) bool) bool {
	if len(taken) == 0 && stock == nil {
		return deal(w)
	}
	h := indexOfEntity(w.entities, hero)
	if h < 0 {
		return false
	}
	owner, n := w.entities[h].Owner, *w
	for _, t := range taken {
		i := indexOfEntity(n.entities, t.Hero)
		if i < 0 || t.Hero == hero || n.entities[i].Owner != owner || !n.guardOK(t.Hero, t.Guard) ||
			!n.TradeCarried(t.Hero, t.Sold, nil, n.Balance(owner)) {
			return false
		}
	}
	if !n.changeShop(hero, stock) || !deal(&n) {
		return false
	}
	*w = n
	return true
}

// DealSource names the lists a deal command's ticket stands for.
type DealSource interface {
	TradeDeal(ticket uint32) (TradeDeal, bool)
	WearDeal(ticket uint32) (WearDeal, bool)
}

// CommandSettled is the answer of one command that can be refused: the kind,
// the ticket or request it carried, and whether the world took it.
type CommandSettled struct {
	Kind     uint8
	Key      uint32
	OK       bool
	InnOwner uint32
	Choice   InnOption
}

// PageKind reports a command kind a page issues while it holds the world,
// StepHeld's only kinds.
func PageKind(kind uint8) bool { return commandKinds[kind].Page }

// innVisit is the building visit an Inn command names.
func innVisit(c Command) BuildingVisit {
	return BuildingVisit{Entity: c.Entity, Structure: StructureID(uint32(c.X)), Class: VisitClass(c.Spell), Town: int(c.Y)}
}

func stacksMatch(a, b []ItemStack) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !StackStateEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

// guardOK reports whether hero still has the state guard was taken against.
func (w *World) guardOK(hero EntityID, g *DealGuard) bool {
	if g == nil {
		return true
	}
	i := indexOfEntity(w.entities, hero)
	if i < 0 {
		return false
	}
	owner := w.entities[i].Owner
	if w.Balance(owner) != g.Purse {
		return false
	}
	carried, ok := w.CarriedStacks(hero)
	if !ok || !stacksMatch(carried, g.Carried) {
		return false
	}
	if g.CheckEq {
		if !SamePositions(w.positions[hero], g.Positions) {
			return false
		}
		eq, ok := w.EquippedItems(hero)
		if !ok {
			return false
		}
		for k := range Worn(&eq) {
			if !SameUnit(eq[k], g.Equipped[k], UnitStack) {
				return false
			}
		}
	}
	return true
}

// applyPageCommand is the arm of a Shop or Inn command. Each calls the builder
// the direct call used; a refusal is reported in the step's settled list.
func (w *World) applyPageCommand(c Command, obs *castObs) {
	result := CommandSettled{Kind: c.Kind, Key: c.Group}
	switch c.Kind {
	case KindTradeCarried:
		if obs != nil && obs.deals != nil {
			if d, found := obs.deals.TradeDeal(c.Group); found && w.guardOK(c.Entity, d.Guard) {
				result.OK = w.withTaken(c.Entity, d.Taken, d.Stock, func(n *World) bool {
					return n.tradeCarriedLearning(c.Entity, d.Sold, d.Bought, d.Purse, d.Learned, d.Drunk) && n.layPack(c.Entity, d.Layout)
				})
			}
		}
	case KindWearCarried:
		if obs != nil && obs.deals != nil {
			if d, found := obs.deals.WearDeal(c.Group); found && w.guardOK(c.Entity, d.Guard) {
				result.OK = w.withTaken(c.Entity, d.Taken, d.Stock, func(n *World) bool {
					return n.WearCarried(c.Entity, d.Bought, d.Steps) && n.layPack(c.Entity, d.Layout)
				})
				if result.OK && slices.ContainsFunc(d.Steps, func(s WearStep) bool { return s.Slot == 1 || s.Slot == 2 }) {
					w.holdHands(c.Entity)
					// A weapon sold out of the hand leaves nothing to hold.
					if w.handMarks(c.Entity).hold&heldBare != 0 {
						w.setHandHold(c.Entity, 0)
					}
				}
				if result.OK && w.startingWeapon != nil {
					for _, step := range d.Steps {
						if step.Slot == 1 && !step.Off {
							w.spendStartingWeapon(c.Entity)
							break
						}
					}
				}
			}
		}
	case KindOpenInn:
		innVisit(c).OpenInn(w, byte(c.Group))
		return
	case KindChooseInn:
		_, result.OK = innVisit(c).chooseInn(w, c.Group, &result)
	default:
		return
	}
	if obs != nil {
		obs.settled = append(obs.settled, result)
	}
}

// applyUnderfoot is the arm of the pickup key. A take is recorded as a pending
// pickup the arm ended; a taker mid-strike is recorded with the pickup order
// for its cell, which the caller queues for the next advance.
func (w *World) applyUnderfoot(c Command, obs *castObs) {
	taken, outcome := w.PickUpSackUnderfoot(c.Entity)
	if outcome == SackPickupTaken || outcome == SackPickupOrder {
		obs.recordSackPickup(SackPickupSettled{taken, outcome})
	}
}

// AfterPage is the world as it stands once it took cmds, a page's deals, in
// order: a copy, and w keeps its own state. It reports false when the world
// refuses one of them.
func (w *World) AfterPage(cmds []Command, deals DealSource) (*World, bool) {
	for _, c := range cmds {
		if c.Kind != KindTradeCarried && c.Kind != KindWearCarried {
			return nil, false
		}
	}
	n, obs := w.sourceMutationCopy(0), castObs{deals: deals}
	n.castObservation = nil
	n.startingWeapon = nil
	for _, c := range cmds {
		n.applyPageCommand(c, &obs)
	}
	for _, s := range obs.settled {
		if !s.OK {
			return nil, false
		}
	}
	return &n, true
}

// StepHeld applies the page commands in cmds, in slice order, to a world a page
// holds: the same arms phase 1 of Step runs, and no tick. A command of any
// other kind is ignored. The report names the created actors, the pickups, the
// items given and the refusals of the commands it applied.
func StepHeld(w *World, cmds []Command, deals DealSource) Report {
	obs := castObs{deals: deals}
	var held []Command
	for _, c := range cmds {
		if PageKind(c.Kind) {
			held = append(held, c)
		}
	}
	w.castObservation = &obs
	defer func() { w.castObservation = nil }()
	w.applyCommands(held, &obs)
	return Report{Tick: w.Tick(), CreatedActors: obs.createdActors, SackPickups: obs.sackPickups, ItemGrants: obs.itemGrants, Settled: obs.settled}
}
