package sim

import "sort"

// THE PER-ACTOR GUARD ARM: what one actor decides on its own tick when
// nothing above it is deciding for it, and what a patroller runs before it
// takes another step.
//
// THE SIGHT TEST BETWEEN THE ANCHOR AND THE BLOCK IS NOT WRITTEN HERE.
// `AI-BREAK-041` reads `L00267`…`L00331` — `Chebyshev(me, post) >=
// actor+0xa5` writes `ord+0x08 = 1`, `ord+0x0a = post` — and grades it
// "behaviourally dead" in the law itself: every branch after it overwrites
// both fields it writes, and its one surviving corner is an engage that
// refuses while its acquire fallback writes nothing. That corner does not
// exist below. orderAttack refusing one candidate leaves the scan running,
// and a scan that engages nothing falls into the walk-home and the standing
// acquisition exactly as an empty block does, so every path through this arm
// writes the actor's order from scratch. The test is omitted rather than
// transcribed dead, which is the shape savedGuard (savedgroupsai.go) already
// carries for the same routine on the original-runtime side.
//
// WHAT THE ARM DOES NOT DECIDE is who reaches it: the dispatch carries that
// gate; see actorLayerDecides.

// The block radius is the actor's own mover byte (fleeSearchRadius, AI-810).

// postEngage is the block scan itself, shared by this arm and by the
// original-runtime savedGuard: everything within the actor's block radius of post that the
// actor at i is hostile to, walked in the ring order by chooseTarget's
// targetFirstEngaged row. It reports whether the actor comes out of it
// holding a victim.
//
// THE PICK IS THE FIRST SURVIVOR, NOT THE CHEAPEST. acquireStanding scores
// every candidate with candidateCost and takes the minimum, over the actor's
// SIGHT rather than over a block, and caps the pick at reach.
//
// BOTH GAMES WALK THE RING ORDER: AI-1400 in the first game, and
// R2-ENGINE-2694 and R2-ENGINE-2695 in the second. Within one cell the
// order stays ascending entity id (the claim leaves two entries of one key
// Unknown).
//
// THE FILTER IS DIPLOMACY AND PRESENCE, NOT LIFE: a dying body stands on the
// post until its teardown (AI-337, R2-ENGINE-2175), so actorCandidates'
// live-first parking, the acquisition's rule, is not carried here.
//
// AI-FILTER-001
func (w *World) postEngage(i int, post cell) bool {
	return w.chooseTarget(i, w.postCandidates(i, post), orderNone, targetFirstEngaged) >= 0
}

// postCandidates is the block's population: the ground bodies of the block's
// cells in ring order, so a flier is never in it and a wide unit is in it by
// any covered cell (AI-778, AI-525, AI-571). An invisible unit no groupmate
// detects is dropped (AI-553).
func (w *World) postCandidates(i int, post cell) []int {
	radius := w.fleeSearchRadius(i)
	foes, _ := w.foeCandidates(foeSweep{
		owner: w.entities[i].Owner,
		skip:  func(ci int, _ *Entity) bool { return ci == i },
		keep:  func(ci int, _ *Entity) bool { return !w.invisible(ci) || !w.withdrawalHidden(i, ci) },
	})
	var out []int
	ranks := map[int]postRingRank{}
	for _, ci := range foes {
		eachGroundBodyCell(post, &w.entities[ci], radius, func(at cell) {
			r := postRingRankOf(post, at)
			best, listed := ranks[ci]
			if !listed {
				out = append(out, ci)
			}
			if !listed || r.before(best) {
				ranks[ci] = r
			}
		})
	}
	sort.SliceStable(out, func(a, b int) bool { return ranks[out[a]].before(ranks[out[b]]) })
	return out
}

type postRingRank struct {
	k, j int64
	slot uint8
}

func (r postRingRank) before(o postRingRank) bool {
	if r.k != o.k {
		return r.k < o.k
	}
	if r.j != o.j {
		return r.j < o.j
	}
	return r.slot < o.slot
}

func postRingRankOf(post, c cell) postRingRank {
	dx, dy := int64(c.x)-int64(post.x), int64(c.y)-int64(post.y)
	k := post.chebyshevTo(c)
	switch {
	case k == 0:
		return postRingRank{}
	case dy == k:
		return postRingRank{k, dx, 0}
	case dy == -k:
		return postRingRank{k, dx, 1}
	case dx == k:
		return postRingRank{k, dy, 2}
	}
	return postRingRank{k, dy, 3}
}

// postRefused reports whether the block scan names a candidate the engage
// then refuses outright (engageRefused): the arm writes nothing past it.
func (w *World) postRefused(i int, post cell) bool {
	return w.engageRefused(i, false) && len(w.postCandidates(i, post)) > 0
}

// postLeashed is the sight test before the block scan: the actor stands at
// least its sight radius from its post (AI-BREAK-041). Only a refused engage
// leaves its walk home standing.
func postLeashed(e Entity) bool {
	return cellOf(&e).chebyshevTo(cell{x: e.PostX, y: e.PostY}) >= int64(e.ScanRange)
}

// guardVerdict is what the block scan decides for one guarding actor whose
// post is already on the entity: nothing to write, an engaged victim, a walk
// to the post, or the standing acquisition.
type guardVerdict uint8

const (
	guardHold guardVerdict = iota
	guardEngaged
	guardReturn
	guardAcquire
)

// guardDecide is the one guard decision: the per-actor arm and the
// original-runtime savedGuard each apply its verdict to their own order
// state. The engage it makes is part of the verdict.
func (w *World) guardDecide(i int) guardVerdict {
	e := &w.entities[i]
	post := cell{x: e.PostX, y: e.PostY}
	if w.postRefused(i, post) {
		if postLeashed(*e) {
			return guardReturn
		}
		return guardHold
	}
	if w.postEngage(i, post) {
		return guardEngaged
	}
	if e = &w.entities[i]; e.X != e.PostX || e.Y != e.PostY {
		return guardReturn
	}
	return guardAcquire
}

func (w *World) armGuard(i int) {
	if w.entities[i].OffMap || w.castHolds(i, waitCastAction) || w.stoneCursed(i) {
		return
	}
	e := &w.entities[i]
	if e.PostX == 0 && e.PostY == 0 {
		w.latchPost(i)
	}
	switch w.guardDecide(i) {
	case guardReturn:
		w.guardWalkHome(i)
	case guardAcquire:
		w.acquireStanding(i)
	}
}

// guardWalkHome is the arm's empty-block tail (`AI-GUARD-012`, `L00334`;
// `AI-BREAK-041`): `ord+0x08 = 1`, `ord+0x0a = ord+0x00` — a destination,
// which is the post.
//
// IT DROPS THE VICTIM BETWEEN CYCLES, and that is the whole of "a pursuit can
// be broken off". `AI-BREAK-041` states the mechanism exactly: nothing inside
// the pursuit arms ends one, what ends one is that this arm "rewrites
// `ord+0x08` from scratch on its own tick" — and `ord+0x08 = 1` is written
// over the `ord+0x08 = 5` a pursuit lives in (`AI-PURSUE-040`). This package
// spells an order byte as a destination and a victim, so the byte's
// replacement is two clears here, on escortClose's own ground. The write
// touches no progress, so a loaded cycle finishes first and the walk waits
// behind it (`AI-GUARD-012`, `AI-ORDER-039`; DIV-1563).
//
// THE CONSEQUENCE A CONSUMER MUST NOT INVERT is the claim's: how far the
// actor has chased is not measured. The distance tested is post-to-target,
// so it re-engages at any pursuit length while the target is inside the
// block and breaks off at any pursuit length once the target leaves it.
func (w *World) guardWalkHome(i int) {
	x, y := w.entities[i].PostX, w.entities[i].PostY
	w.cancelTurnForTargetChange(i, x, y)
	w.clearOrder(i)
	e := &w.entities[i]
	e.clearAttackBetweenCycles()
	e.TargetX, e.TargetY, e.HasTarget = x, y, true
}

// actorLayerDecides admits only members of a registry Group under order 0
// (AI-ORDER-010, AI-POST-095). A missing membership admits no decision.
func (w *World) actorLayerDecides(i int) bool {
	e := &w.entities[i]
	g := w.savedGroupFor(e.ID)
	return g != nil && g.AI[0x20] == orderNone
}
