package sim

import (
	"encoding/binary"
	"slices"
)

// Authored patrols keep the actor phase and current two-point ring. Original
// order blocks retain their own dispatch. Both remain owned by the Group.
func (w *World) nativePatrol(i int) bool {
	e := w.entities[i]
	o := w.savedOrder(e.ID)
	if g := w.savedGroupFor(e.ID); g != nil && g.AI[0x20] == orderRoam {
		return false
	}
	return e.ActorState == actorStatePatrol && o != nil && o.Authored && o.State == uint32(actorStatePatrol)
}

// patrolRing is a patrol's nodes and the index of the one the actor walks to,
// -1 when the cursor is not a node. An authored patrol holds it as the entity's
// two cells and leg; a loaded one holds it in its order block.
type patrolRing struct {
	nodes []cell
	at    int
}

func entityPatrolRing(e *Entity) patrolRing {
	r := patrolRing{nodes: []cell{{x: e.PatrolHeadX, y: e.PatrolHeadY}, {x: e.PatrolTailX, y: e.PatrolTailY}}, at: 1}
	if e.PatrolLeg == patrolLegHead {
		r.at = 0
	}
	return r
}

func blockPatrolRing(o *SavedActorOrder) patrolRing {
	r := patrolRing{nodes: make([]cell, len(o.Patrol)), at: slices.Index(o.Patrol, binary.LittleEndian.Uint16(o.Raw[2:]))}
	for k, word := range o.Patrol {
		r.nodes[k] = cell{x: int32(word & 0xff), y: int32(word >> 8)}
	}
	return r
}

// onNode reports whether the actor stands on the node it walks to.
func (r patrolRing) onNode(c cell) bool { return r.at >= 0 && r.nodes[r.at] == c }

// next is the index of the node after the current one.
func (r patrolRing) next() int { return (r.at + 1) % len(r.nodes) }

func (w *World) syncNativePatrol(i int) {
	if !w.nativePatrol(i) {
		return
	}
	e := w.entities[i]
	o := w.savedOrder(e.ID)
	patrolOrderFields(o, e, binary.LittleEndian.Uint32(o.Raw[4:]) == 0)
	if e.HasTarget {
		w.syncSavedDestination(i)
	}
	if e.HasAttackTarget {
		o.Raw[8] = 5
	}
}

// patrolOrderFields writes a patroller's ring, post, cursor, re-anchor latch
// and idle-turn order: the ring's two nodes in ring order, and the cursor at
// the node it is walking to, which is a ring member (SAV-PATROLCURSOR-571,
// AI-PATROL-018).
func patrolOrderFields(o *SavedActorOrder, e Entity, interrupted bool) {
	o.Patrol = []uint16{uint16(e.PatrolHeadX) | uint16(e.PatrolHeadY)<<8, uint16(e.PatrolTailX) | uint16(e.PatrolTailY)<<8}
	binary.LittleEndian.PutUint16(o.Raw[:], uint16(e.PostX)|uint16(e.PostY)<<8)
	binary.LittleEndian.PutUint16(o.Raw[2:], uint16(e.legX())|uint16(e.legY())<<8)
	binary.LittleEndian.PutUint32(o.Raw[4:], 0)
	if !interrupted {
		binary.LittleEndian.PutUint32(o.Raw[4:], 1)
	}
	o.Raw[8] = 0xb
}

// unstatedPatrolOrder is the order constructedOrder gives a living patroller
// of a Player's Group, over the bytes of its order in loaded when that holds
// one.
func unstatedPatrolOrder(e Entity, loaded []SavedActorOrder) (SavedActorOrder, bool) {
	if e.Owner == 0 || !e.Alive() || e.ActorState != actorStatePatrol {
		return SavedActorOrder{}, false
	}
	for _, o := range loaded {
		if o.Entity == e.ID {
			p, ok := PatrolOrder(e, o.Raw)
			p.Authored = true
			return p, ok
		}
	}
	return constructedOrder(e, uint32(actorStateGuard)), true
}

// PatrolOrder is the actor order a living patroller holds: state 0x0a and
// the fields patrolOrderFields writes, its current move as destination and
// order 1, and order 5 while it pursues a victim. raw supplies every other
// byte. It reports false for an actor not in patrol.
func PatrolOrder(e Entity, raw [144]byte) (SavedActorOrder, bool) {
	if !e.Alive() || e.ActorState != actorStatePatrol {
		return SavedActorOrder{}, false
	}
	o := SavedActorOrder{Entity: e.ID, State: uint32(actorStatePatrol), Raw: raw}
	patrolOrderFields(&o, e, e.patrolInterrupted())
	if e.HasTarget {
		binary.LittleEndian.PutUint16(o.Raw[10:], uint16(e.TargetX)|uint16(e.TargetY)<<8)
		o.Raw[8] = 1
	}
	if e.HasAttackTarget {
		o.Raw[8] = 5
	}
	return o, true
}
