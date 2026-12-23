package sim

import "encoding/binary"

// walkClaim is the part of an actor's Mover the walk keeps between passes
// for its arrival and for path (b) of the order 4 arm: the target of its last
// static search (+0x74), the tail of that search's route (+0x76) and the
// arrival flag (+0x90) (AI-658, AI-1112). A static search with no route
// claims the actor's own cell and raises the flag; path (b) of the next
// order 4 pass latches a member standing on its claim with the flag raised
// (R2-ENGINE-5463).
// Only a walk of a member of a Swarm (order 2), Move, Swarm 2 or Roam Group
// writes it here; the stepper's claims are not carried.
type walkClaim struct {
	Target, Claim uint16
	Arrived       bool
}

// walkClaimOf returns actor id's claim from the Mover an original-SAV import
// holds, else from the record the World keeps.
func (w *World) walkClaimOf(id EntityID) walkClaim {
	if m := w.motionFor(id); m != nil {
		return readWalkClaim(&m.Mover)
	}
	if r := w.moverFor(id); r != nil {
		return r.Claim
	}
	return walkClaim{}
}

// setWalkClaim stores c where walkClaimOf reads it. A second-game World builds
// no Mover; the record it gets here states the claim alone, its mask 0.
func (w *World) setWalkClaim(id EntityID, c walkClaim) {
	if m := w.motionFor(id); m != nil {
		putWalkClaim(&m.Mover, c)
		return
	}
	next := moverRecord{Entity: id, Radius: ConstructorSearchRadius}
	if r := w.moverFor(id); r != nil {
		next = *r
	} else if c == (walkClaim{}) {
		return
	}
	next.Claim = c
	w.setMover(next)
}

// claimHeld: a record's claim differs from e's search words +0x74, +0x76.
func (w *World) claimHeld(e Entity) bool {
	c := w.walkClaimOf(e.ID)
	p := e.Pursuit
	return w.motionFor(e.ID) == nil && c != (walkClaim{}) &&
		(c.Target != packedCell(p.AimX, p.AimY) || c.Claim != packedCell(p.EndX, p.EndY))
}

func packedCell(x, y int32) uint16 { return uint16(x) | uint16(y)<<8 }

// claimsWalk reports whether actor i's walk keeps a claim: a member, not
// withdrawing and holding no pending order, of a Group at order 2, 4, 5 or
// 0x11, the orders whose arms re-issue a walk to their members (AI-662,
// AI-685, R2-ENGINE-1962). A walk to a sack is the pick-up's, which this build keeps
// inside the Group the original leaves (AI-1223).
func (w *World) claimsWalk(i int) bool {
	e := w.entities[i]
	if e.ActorState == actorStateRetreat || e.PendingOrder.Kind != PendingNone || w.savedOrder(e.ID) == nil {
		return false
	}
	g := w.savedGroupFor(e.ID)
	if g == nil {
		return false
	}
	switch g.AI[0x20] {
	case orderSwarm, orderMove, orderSwarm2, orderRoam:
		return true
	}
	return false
}

// claimRoute is the static search's claim store for actor i's walk: the
// target its order asks (+0x74) and tail, the last cell of the route found,
// or the actor's own cell when none was (+0x76). A walk standing on its tail
// raises the arrival flag, as a refusal always does (AI-658, AI-1112,
// MOVE-182); a found route leaves it lowered.
//
// +0x76 is also the held pursuit's route end (AI-413): a route found for any
// other walk, as a cast at a cell, ends the pursuit's on its tail too, so the
// pursuit that goes on never aims at a cell its route does not reach.
func (w *World) claimRoute(i int, tail cell) {
	claims := w.claimsWalk(i)
	if p := &w.entities[i].Pursuit; p.Held && (claims || len(w.routes[i]) != 0) {
		p.EndX, p.EndY = tail.x, tail.y
	}
	if !claims {
		return
	}
	e := w.entities[i]
	o := w.savedOrder(e.ID)
	c := walkClaim{Target: binary.LittleEndian.Uint16(o.Raw[10:]), Claim: packedCell(tail.x, tail.y)}
	c.Arrived = c.Claim == packedCell(e.X, e.Y)
	w.setWalkClaim(e.ID, c)
}

// releaseWalkClaim is the claim release of the stand-down's member reset
// (AI-658, AI-1112): a centred member whose step claim, held when its walk
// was refused, names a cell other than its own has its claimed cell zeroed,
// so the next order 4 pass sends it again rather than latching it. The step
// claim itself ended with the walk.
func (w *World) releaseWalkClaim(i int, step stepClaim) {
	e := w.entities[i]
	at, held := step.first()
	if !held || !w.claimsWalk(i) || e.Transit != 0 || at == cellOf(&e) {
		return
	}
	c := w.walkClaimOf(e.ID)
	c.Claim = 0
	w.setWalkClaim(e.ID, c)
}

// heldClaim reports whether actor i's walk ends at once: its target is the
// one its claim was refused for and it stands on its claim, so no search
// runs and the arrival flag stays raised (AI-685).
func (w *World) heldClaim(i int) bool {
	if !w.claimsWalk(i) {
		return false
	}
	e := w.entities[i]
	c, target := w.walkClaimOf(e.ID), packedCell(e.TargetX, e.TargetY)
	if o := w.savedOrder(e.ID); o.settled != 0 && target == o.settled {
		target = binary.LittleEndian.Uint16(o.Raw[10:])
	}
	return c.Arrived && e.Transit == 0 && c.Claim == packedCell(e.X, e.Y) && c.Target == target
}

// clearClaimArrival lowers actor i's arrival flag as its static search
// begins (AI-658).
func (w *World) clearClaimArrival(i int) {
	if !w.claimsWalk(i) {
		return
	}
	id := w.entities[i].ID
	if c := w.walkClaimOf(id); c.Arrived {
		c.Arrived = false
		w.setWalkClaim(id, c)
	}
}

// claimLatch is path (b) of the order 4 arm (AI-658, AI-682): a member not
// on its order's cell, standing on its claim with the arrival flag raised,
// is stood down and latched, and the flag lowered. It reports the latch.
func (w *World) claimLatch(i int, o *SavedActorOrder) bool {
	e := w.entities[i]
	if !w.claimsWalk(i) || e.Transit != 0 || binary.LittleEndian.Uint32(o.Raw[0x50:]) != 0 {
		return false
	}
	c := w.walkClaimOf(e.ID)
	if !c.Arrived || c.Claim != packedCell(e.X, e.Y) {
		return false
	}
	w.clearOrder(i)
	w.stopWalkOrder(i, false)
	binary.LittleEndian.PutUint32(o.Raw[0x50:], 1)
	c.Arrived = false
	w.setWalkClaim(e.ID, c)
	return true
}
