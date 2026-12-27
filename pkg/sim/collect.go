package sim

import (
	"math"
	"slices"
)

type collectChoice struct {
	at   cell
	cost int64
}

type collectSearch struct {
	world    *World
	actor    *Entity
	sight    window
	reserved map[cell]bool
	limit    int
	choices  []collectChoice
}

func (p *collectSearch) available(at cell) bool {
	return !p.reserved[at] && !p.world.restingRune(p.actor.Owner, CellPoint{at.x, at.y}) &&
		p.world.terrainOpenFootprint(*p.actor, at.x, at.y, secondMoveKindMasks[p.actor.Domain])
}

func (p *collectSearch) reached(item costItem) bool {
	at := item.c
	if p.sight.holds(at.x, at.y) && p.world.sackAt(at.x, at.y) && p.available(at) {
		p.choices = append(p.choices, collectChoice{at, int64(item.cost)})
	}
	return len(p.choices) == p.limit
}

// With n collectors, at most n-1 cheaper cells can belong to other actors.
// A single forward search settles the cheapest n reachable sacks in sight.
func (w *World) collectChoices(s *routeScratch, i, n int, reserved map[cell]bool) []collectChoice {
	e := &w.entities[i]
	start := cellOf(e)
	if w.sackAt(e.X, e.Y) && !w.restingRune(e.Owner, CellPoint{e.X, e.Y}) {
		return []collectChoice{{at: start}}
	}
	r := int32(e.SightWord(e.Humanoid) >> 8)
	p := collectSearch{world: w, actor: e, sight: window{centre: start, half: r}, reserved: reserved}
	for y := max(0, e.Y-r); y <= min(w.bounds.Height-1, e.Y+r) && p.limit < n; y++ {
		for j := w.sackLowerBound(e.X-r, y); j < len(w.sacks) && p.limit < n; j++ {
			bag := &w.sacks[j]
			if bag.Y != y || bag.X > e.X+r {
				break
			}
			if p.available(cell{bag.X, bag.Y}) && w.occupancyOpenFootprint(s, i, bag.X, bag.Y) {
				p.limit++
			}
		}
	}
	if p.limit != 0 {
		s.reset()
		w.floodCosts(s, i, unitRelation, window{centre: start, half: max(dynamicWindow, 2*r)}, start, p.reached)
	}
	return p.choices
}

// Augment along the cheapest alternating path. Releasing a sack refunds its
// old route, so a hero with alternatives can make room for a constrained one.
func matchCollect(choices [][]collectChoice) []collectChoice {
	n := len(choices)
	owner := make(map[cell]int)
	matched := make([]bool, n)
	result := make([]collectChoice, n)
	dist := make([]int64, n)
	parent := make([]int, n)
	via := make([]collectChoice, n)
	queued := make([]bool, n)
	work := make([]int, 0, n)
	for {
		for i := range choices {
			dist[i], parent[i] = math.MaxInt64, -1
			if !matched[i] && len(choices[i]) > 0 {
				dist[i], queued[i] = 0, true
				work = append(work, i)
			}
		}
		end, best := -1, int64(math.MaxInt64)
		var free collectChoice
		for head := 0; head < len(work); head++ {
			i := work[head]
			queued[i] = false
			for _, c := range choices[i] {
				d := dist[i] + c.cost
				j, taken := owner[c.at]
				if !taken {
					if d < best {
						end, best, free = i, d, c
					}
					continue
				}
				d -= result[j].cost
				if d < dist[j] {
					dist[j], parent[j], via[j] = d, i, c
					if !queued[j] {
						queued[j] = true
						work = append(work, j)
					}
				}
			}
		}
		if end < 0 {
			for i := range result {
				if !matched[i] {
					result[i].cost = -1
				}
			}
			return result
		}
		for i := end; i >= 0; i = parent[i] {
			result[i], matched[i], owner[free.at] = free, true, i
			free = via[i]
		}
		work = work[:0]
	}
}

// CollectOrders plans a press or a batch of continuations without issuing orders.
func (w *World) CollectOrders(ids []EntityID, queued []Command, continuing bool) []Command {
	if !w.rules.PartyLoot() {
		return nil
	}
	latest := make(map[EntityID]Command)
	for _, c := range queued {
		if CommandClassOf(c.Kind).PickupPredecessor || c.Kind == KindUseStructure {
			latest[c.Entity] = c
		}
	}
	byOwner := make([][]EntityID, w.players())
	for _, id := range ids {
		if _, ordered := latest[id]; ordered && continuing {
			continue
		}
		if e, ok := w.collectTaker(id); ok && e.Owner < uint32(len(byOwner)) {
			byOwner[e.Owner] = append(byOwner[e.Owner], id)
		}
	}
	var orders []Command
	for owner, members := range byOwner {
		if len(members) == 0 {
			continue
		}
		slices.Sort(members)
		members = slices.Compact(members)
		orders = append(orders, w.collectGroup(uint32(owner), members, latest, continuing)...)
	}
	return orders
}

func (w *World) collectGroup(owner uint32, members []EntityID, latest map[EntityID]Command, continuing bool) []Command {
	choices := make([][]collectChoice, len(members))
	previous := make(map[EntityID]bool)
	reserved := make(map[cell]bool)
	for i := range w.entities {
		e := &w.entities[i]
		if e.Owner != owner || !e.Alive() || e.OffMap {
			continue
		}
		reserved[cellOf(e)] = true
		c, queued := latest[e.ID]
		p := e.PendingOrder
		if _, selected := slices.BinarySearch(members, e.ID); selected {
			previous[e.ID] = c.Kind == KindPickUp || !queued && (p.Kind == PendingPickup || p.Kind == PendingCollect)
		} else if c.Kind == KindPickUp {
			reserved[cell{c.X, c.Y}] = true
		} else if !queued && p.Kind == PendingPickup {
			reserved[cell{p.X, p.Y}] = true
		}
	}
	if len(w.sacks) != 0 {
		s := tickRouteScratch(w)
		for k, id := range members {
			choices[k] = w.collectChoices(s, indexOfEntity(w.entities, id), len(members), reserved)
		}
		releaseRouteScratch(s)
	}
	orders := make([]Command, 0, len(members))
	for i, choice := range matchCollect(choices) {
		id := members[i]
		if choice.cost < 0 {
			if continuing || len(members) == 1 || previous[id] {
				orders = append(orders, GroupStance(id, OrderStandGround, 0))
			}
			continue
		}
		order := CollectPickUp(id, CellPoint{choice.at.x, choice.at.y})
		if continuing {
			order.Spell = pickupCollectsOn
		}
		orders = append(orders, order)
	}
	return orders
}

func (w *World) planCollectContinuations(settled []SackPickupSettled) {
	if !w.rules.PartyLoot() {
		return
	}
	var ready []EntityID
	for _, take := range settled {
		if take.Next {
			ready = append(ready, take.Taker)
		}
	}
	if len(ready) == 0 {
		return
	}
	orders := w.CollectOrders(ready, nil, true)
	for i := range settled {
		take := &settled[i]
		if take.Next {
			take.Next = false
			for _, order := range orders {
				if order.Entity == take.Taker {
					take.Order, take.Next = order, true
					break
				}
			}
		}
	}
}

func (w *World) destinationBlocked(s *routeScratch, i int, at cell) bool {
	if w.enterable(s, i, at.x, at.y) {
		return false
	}
	e := &w.entities[i]
	for j := range w.entities {
		other := &w.entities[j]
		if i == j || !counted(other) || e.Domain.layer() != other.Domain.layer() ||
			!footprintsOverlap(at.x, at.y, e.TokenSize, other.X, other.Y, other.TokenSize) {
			continue
		}
		p := other.PendingOrder
		if other.HasTarget || w.offCentre(other) || p.Kind == PendingPickup && p.X == at.x && p.Y == at.y {
			continue
		}
		return true
	}
	return !w.terrainOpenFootprint(*e, at.x, at.y)
}
