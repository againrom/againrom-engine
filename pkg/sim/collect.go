package sim

import (
	"math"
	"slices"
)

type collectChoice struct {
	at   cell
	cost int64
}

const collectCellLimit = 6000

const (
	collectReached uint64 = iota + 1
	collectClosed
	collectSack
)

type collectSearch struct {
	visited  int
	searches int
	wide     bool
	priority EntityID
	detours  map[EntityID]map[cell][]cell
}

func (w *World) preferredSack(start cell, radius int32, available func(cell) bool) (cell, bool) {
	var preferred cell
	found := walkCellRings(start, int64(radius), cellRingWalk{firstStep: true}, func(x, y int64) bool {
		at := cell{int32(x), int32(y)}
		if !available(at) {
			return false
		}
		preferred = at
		return true
	})
	return preferred, found
}

// One flood settles up to n sacks. At most n-1 can go to other collectors.
func (p *collectSearch) choices(w *World, s *routeScratch, i, n int, reserved map[cell]bool) ([]collectChoice, bool) {
	e := &w.entities[i]
	start := cellOf(e)
	if w.sackAt(e.X, e.Y) && !w.restingRune(e.Owner, CellPoint{e.X, e.Y}) {
		return []collectChoice{{at: start}}, false
	}
	r := int32(e.SightWord(e.Humanoid) >> 8)
	half := max(dynamicWindow, 2*r)
	lo := cell{max(0, e.X-half), max(0, e.Y-half)}
	hi := cell{min(w.bounds.Width-1, e.X+half), min(w.bounds.Height-1, e.Y+half)}
	area := int(hi.x-lo.x+1) * int(hi.y-lo.y+1)
	if p.wide || p.visited+min(area, collectCellLimit) > collectCellLimit {
		return nil, true
	}
	available := func(at cell) bool {
		return !reserved[at] && !w.restingRune(e.Owner, CellPoint{at.x, at.y}) &&
			w.terrainOpenSize(e.Domain, e.TokenSize, at.x, at.y, secondMoveKindMasks[e.Domain]) &&
			w.occupancyOpenFootprint(s, i, at.x, at.y)
	}
	candidate := func(at cell) bool {
		return w.sackAt(at.x, at.y) && available(at)
	}
	var preferred cell
	limit := 0
	if area > collectCellLimit {
		s.reset()
		p.searches++
		p.wide = true
		w.markCollectRuns(s, i, start, lo, hi)
		found := false
		for j := w.sackLowerBound(lo.x, lo.y); j < len(w.sacks); j++ {
			bag := &w.sacks[j]
			if bag.Y > hi.y {
				break
			}
			k, ok := w.cellIndex(bag.X, bag.Y)
			if ok && s.plane[k] == collectReached {
				s.plane[k] = collectSack
				found = true
			}
		}
		if found {
			if at, ok := w.preferredSack(start, r, func(at cell) bool {
				k, inside := w.cellIndex(at.x, at.y)
				return inside && s.plane[k] == collectSack && available(at)
			}); ok {
				return []collectChoice{{at: at}}, false
			}
		}
		return nil, false
	}
	if n == 1 {
		// Keep the single hero's ring and side priority, including ties.
		if at, ok := w.preferredSack(start, r, candidate); ok {
			preferred, limit = at, 1
		}
	} else {
		for y := max(0, e.Y-r); y <= min(w.bounds.Height-1, e.Y+r) && limit < n; y++ {
			for j := w.sackLowerBound(e.X-r, y); j < len(w.sacks) && limit < n; j++ {
				bag := &w.sacks[j]
				if bag.Y != y || bag.X > e.X+r {
					break
				}
				if available(cell{bag.X, bag.Y}) {
					limit++
				}
			}
		}
	}
	if limit == 0 {
		return nil, false
	}
	s.reset()
	p.searches++
	sight := window{centre: start, half: r}
	choices := make([]collectChoice, 0, limit)
	var parent []cell
	if e.PendingOrder.Kind == PendingCollect && e.Stall != 0 {
		s.next = slices.Grow(s.next, s.cells)
		parent = s.next[:s.cells]
	}
	w.floodCosts(s, i, unitRelation, window{centre: start, half: half}, start, parent, func(item costItem) bool {
		p.visited++
		at := item.c
		if sight.holds(at.x, at.y) && candidate(at) {
			c := collectChoice{at, int64(item.cost)}
			if n == 1 && at == preferred {
				choices = append(choices[:0], c)
				return true
			}
			if len(choices) < limit {
				choices = append(choices, c)
			}
			if n > 1 && len(choices) == limit {
				return true
			}
		}
		return false
	})
	if n == 1 && len(choices) > 0 && choices[0].at != preferred {
		at, ok := w.preferredSack(start, r, func(at cell) bool {
			k, inside := w.cellIndex(at.x, at.y)
			return inside && s.plane[k] != 0 && s.plane[k] != blockedCost && candidate(at)
		})
		if !ok {
			return nil, false
		}
		k, _ := w.cellIndex(at.x, at.y)
		choices[0] = collectChoice{at, int64(s.plane[k] - 1)}
	}
	if parent != nil && len(choices) > 0 {
		if p.detours == nil {
			p.detours = make(map[EntityID]map[cell][]cell)
		}
		paths := make(map[cell][]cell, len(choices))
		for _, choice := range choices {
			var path []cell
			for at := choice.at; at != start; {
				path = append(path, at)
				k, _ := w.cellIndex(at.x, at.y)
				at = parent[k]
			}
			slices.Reverse(path)
			paths[choice.at] = path
		}
		p.detours[e.ID] = paths
	}
	return choices, false
}

func (p *collectSearch) resumeWalks(w *World, orders []Command) {
	if p.detours == nil {
		return
	}
	s := tickRouteScratch(w)
	defer releaseRouteScratch(s)
	for _, c := range orders {
		path := p.detours[c.Entity][cell{c.X, c.Y}]
		if c.Kind != KindPickUp || len(path) == 0 {
			continue
		}
		i := indexOfEntity(w.entities, c.Entity)
		if i < 0 {
			continue
		}
		e := &w.entities[i]
		if e.HasTarget && e.PendingOrder.Collect && e.TargetX == c.X && e.TargetY == c.Y {
			if w.open(s, unitRelation, i, path[0].x, path[0].y) {
				e.Walk.list(path[0])
				s.syncClaim(w, i)
				path = path[1:]
			}
			w.routes[i] = path
		}
	}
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
	var p collectSearch
	return p.orders(w, ids, queued, continuing)
}

func (p *collectSearch) orders(w *World, ids []EntityID, queued []Command, continuing bool) []Command {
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
	first := 0
	if continuing && len(w.entities) > 0 {
		e := &w.entities[w.tick/scriptCycle%uint64(len(w.entities))]
		p.priority = e.ID
		if e.Owner < uint32(len(byOwner)) {
			first = int(e.Owner)
		}
	}
	for offset := range byOwner {
		owner := (first + offset) % len(byOwner)
		members := byOwner[owner]
		if len(members) == 0 {
			continue
		}
		slices.Sort(members)
		members = slices.Compact(members)
		orders = append(orders, p.collectGroup(w, uint32(owner), members, latest, continuing)...)
	}
	return orders
}

func (p *collectSearch) collectGroup(w *World, owner uint32, members []EntityID, latest map[EntityID]Command, continuing bool) []Command {
	waiting := make([]bool, len(members))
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
		first, _ := slices.BinarySearch(members, p.priority)
		for j := range members {
			k := (first + j) % len(members)
			choices[k], waiting[k] = p.choices(w, s, indexOfEntity(w.entities, members[k]), len(members), reserved)
		}
		releaseRouteScratch(s)
	}
	orders := make([]Command, 0, len(members))
	for i, choice := range matchCollect(choices) {
		id := members[i]
		if waiting[i] {
			e := &w.entities[indexOfEntity(w.entities, id)]
			if continuing && e.PendingOrder.Kind == PendingCollect {
				continue
			}
			order := CollectPickUp(id, CellPoint{e.X, e.Y})
			order.Spell = pickupWaits
			orders = append(orders, order)
			continue
		}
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

func (w *World) markCollectRuns(s *routeScratch, i int, start, lo, hi cell) {
	open := func(x, y int32) bool {
		k, ok := w.cellIndex(x, y)
		if !ok || s.plane[k] != 0 {
			return false
		}
		s.touched = append(s.touched, k)
		if (x != start.x || y != start.y) && !w.open(s, unitRelation, i, x, y) {
			s.plane[k] = collectClosed
			return false
		}
		s.plane[k] = collectReached
		return true
	}
	scan := func(y, left, right int32) {
		for x := left; x <= right; x++ {
			if !open(x, y) {
				continue
			}
			a := x
			for a > lo.x && open(a-1, y) {
				a--
			}
			for x < hi.x && open(x+1, y) {
				x++
			}
			s.frontier = append(s.frontier, cell{a, y}, cell{x, y})
		}
	}
	scan(start.y, start.x, start.x)
	for j := 0; j < len(s.frontier); j += 2 {
		a, b := s.frontier[j], s.frontier[j+1]
		if w.mode != ModeOptimised {
			a.x = max(lo.x, a.x-1)
			b.x = min(hi.x, b.x+1)
		}
		if a.y > lo.y {
			scan(a.y-1, a.x, b.x)
		}
		if a.y < hi.y {
			scan(a.y+1, a.x, b.x)
		}
	}
}

func (w *World) collectCrowded(i int) bool {
	e := &w.entities[i]
	win := window{centre: cellOf(e), half: dynamicWindow}
	for j := range w.entities {
		other := &w.entities[j]
		if i != j && e.Owner == other.Owner && counted(other) &&
			e.Domain.layer() == other.Domain.layer() && win.holds(other.X, other.Y) {
			if _, ok := w.collectTaker(other.ID); ok {
				return true
			}
		}
	}
	return false
}

func (w *World) otherCollector(e *Entity) bool {
	for i := range w.entities {
		other := &w.entities[i]
		if other.ID == e.ID || other.Owner != e.Owner || !other.Alive() || other.OffMap {
			continue
		}
		p := other.PendingOrder
		if p.Kind == PendingCollect || p.Kind == PendingPickup && p.Collect || slices.Contains(w.walk.collectors, other.ID) {
			return true
		}
	}
	return false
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
