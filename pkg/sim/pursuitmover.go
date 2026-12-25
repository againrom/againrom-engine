package sim

// pursuitWalk is what actor e walks beside its held search: searched, the
// held search itself, for the unit it attacks or for the target of its cast
// approach; point, a cast approach to a cell. near holds the cells of the
// search's last near search while the actor walks it.
type pursuitWalk struct {
	searched, point, claimed bool
	near                     nearSearch
}

func (w *World) pursuitWalkOf(e Entity) pursuitWalk {
	p := e.Pursuit
	if way, ok := w.castApproachEntry(&e); ok {
		target := !way.atCell && w.entities[way.entry.target].ID == p.Victim
		return w.withNearSearch(e, pursuitWalk{searched: p.Held && target, point: way.atCell, claimed: w.claimHeld(e)})
	}
	return w.withNearSearch(e, pursuitWalk{searched: p.Held && e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && e.AttackTarget == p.Victim,
		claimed: w.claimHeld(e)})
}

// withNearSearch adds the near search's cells to the walk of actor e: the
// victim's cell now, and the cell e's pass stood in, during a crossing the one
// it leaves. A pass searches near from every cell it steps from (AI-885).
func (w *World) withNearSearch(e Entity, walk pursuitWalk) pursuitWalk {
	i := indexOfEntity(w.entities, e.Pursuit.Victim)
	if !walk.searched || !e.HasTarget || i < 0 {
		return walk
	}
	from := cell{e.X, e.Y}
	if e.Transit > 0 && e.Stride.Present && e.Transit <= e.TransitTotal {
		from = strideCell(e.Stride, 0, int32(e.TransitTotal))
	}
	victim, victimIn := savCell(w.entities[i].X, w.entities[i].Y)
	own, ownIn := savCell(from.x, from.y)
	walk.near = nearSearch{ran: victimIn && ownIn, victim: victim, own: own}
	return walk
}

// ProjectPursuit writes actor e's pursuit search into the mover m a SAVE
// writes (SAV-1465). key gives an actor's document identity; known reports
// whether a key names an actor there. A search holding no victim clears a key
// naming an actor and keeps any other, as LOAD keeps a key it cannot map. A
// cast approach to a cell stores +0x6c = 1 (MAGIC-538).
func (w *World) ProjectPursuit(e Entity, m *[MoverLen]byte, key func(EntityID) uint32, known func(uint32) bool) {
	moverBodies[w.game.movers].storePursuit(e, w.pursuitWalkOf(e), m, key, known)
}

// livePursuitKeys names an actor by the key its loaded binding gives it, its
// source identity or the key of the cell slots bound to it (motionActorKey),
// the key a SAVE writes for an actor that came from a document, and says
// whether a key names a living actor of this world.
func (w *World) livePursuitKeys() (func(EntityID) uint32, func(uint32) bool) {
	return w.motionActorKey, func(key uint32) bool {
		if key == 0 {
			return false
		}
		for i := range w.entities {
			if w.entities[i].SourceBinding.Identity == key {
				return true
			}
		}
		for _, c := range w.cellRecords {
			for _, slot := range [2]SavedActorSlot{c.Ground, c.Air} {
				if slot.Bound && slot.Key == key && w.motionActorKey(slot.Entity) == key {
					return true
				}
			}
		}
		return false
	}
}

func storeMoverPursuit(e Entity, walk pursuitWalk, m *[MoverLen]byte, key func(EntityID) uint32, known func(uint32) bool) {
	if walk.point {
		putPointApproach(m)
	}
	p := e.Pursuit
	if !p.Held {
		// LOAD maps a key only for an actor at stage zero (SAV-1406): a
		// dying actor's key stays as read.
		if k := moverPursuitKey(m); k != 0 && e.Decay == DecayNone && known(k) {
			clearPursuitVictim(m)
		}
		return
	}
	end, endIn := savCell(p.EndX, p.EndY)
	aim, aimIn := savCell(p.AimX, p.AimY)
	if endIn && aimIn {
		held := moverPursuit{Key: key(p.Victim), Count: p.Count, Aim: aim, End: end, Passes: p.Passes, Age: e.Walk.Age}
		// A mover already holding this search keeps its bytes as read: the
		// search state carries no +0x74 (AI-413, SAV-1465). The centred-pass
		// count +0x78 is the walk's, taken at LOAD where the actor walks.
		kept := moverPursuitOf(m)
		if walk.searched && e.HasTarget {
			putWalkRefresh(m, kept.Passes, held.Age)
		}
		kept.Age = held.Age
		if kept != held {
			// The words a walk shares stay the search's while the actor walks
			// nowhere: a cast armed during a strike has not begun to walk.
			putMoverPursuit(m, held, walk.near, walk.searched || !e.HasTarget, !walk.claimed)
		}
	}
}

// shareSearchClaim stores actor i's search aim and route end as the walk
// claim's target and cell: the search writes mover +0x74 and +0x76
// (MAGIC-538), the words the walk claim reads (AI-658).
func shareSearchClaim(w *World, i int) {
	e := &w.entities[i]
	c := w.walkClaimOf(e.ID)
	c.Target, c.Claim = packedCell(e.Pursuit.AimX, e.Pursuit.AimY), packedCell(e.Pursuit.EndX, e.Pursuit.EndY)
	w.setWalkClaim(e.ID, c)
}

// closeMoverSearch keeps in actor i's loaded mover the count and the aim of the
// search that ended on its route end, and no victim.
func closeMoverSearch(w *World, i int) {
	e := &w.entities[i]
	if m := w.motionFor(e.ID); m != nil {
		putClosedSearch(&m.Mover, e.Pursuit.Count, packedCell(e.Pursuit.AimX, e.Pursuit.AimY))
	}
}

// ImportOriginalPursuits adopts, for each actor in victims, the search its
// loaded mover holds for the victim the identity map gave that mover's key.
// The caller maps only a nonzero key the map holds, for an actor at stage
// zero (SAV-1465, SAV-1406); other keys stay in the mover as read.
func (w *World) ImportOriginalPursuits(victims map[EntityID]EntityID) {
	moverBodies[w.game.movers].adoptPursuits(w, victims)
}

func adoptMoverPursuits(w *World, victims map[EntityID]EntityID) {
	for i := range w.entities {
		e := &w.entities[i]
		victim, ok := victims[e.ID]
		m := w.motionFor(e.ID)
		if !ok || m == nil || victim == e.ID {
			continue
		}
		if p, ok := w.recordedPursuit(&m.Mover, victim); ok {
			e.Pursuit = p
			w.countStaticRoute(i, m)
		}
	}
}

// recordedPursuit is the search mover m holds for victim, when victim stands
// in this world and both its cells lie on the map.
func (w *World) recordedPursuit(m *[MoverLen]byte, victim EntityID) (PursuitSearch, bool) {
	f := moverPursuitOf(m)
	p := PursuitSearch{Held: true, Victim: victim, Count: f.Count, Passes: f.Passes,
		EndX: int32(f.End & 255), EndY: int32(f.End >> 8), AimX: int32(f.Aim & 255), AimY: int32(f.Aim >> 8)}
	_, endIn := cellIndexIn(w.bounds, p.EndX, p.EndY)
	_, aimIn := cellIndexIn(w.bounds, p.AimX, p.AimY)
	return p, endIn && aimIn && indexOfEntity(w.entities, victim) >= 0
}

// countStaticRoute takes the near list back from an actor loaded at a cell
// centre whose walk took it for want of a static one: its adopted search
// counts the static list (SAV-1590). A crossing asks savedWalk at its end.
func (w *World) countStaticRoute(i int, m *SavedActorMotion) {
	if m.Active || len(w.routes[i]) == 0 {
		return
	}
	far, _, goal, _, ok := w.savedWalk(i, m)
	if len(far) != 0 {
		return
	}
	e := &w.entities[i]
	w.routes[i] = nil
	if !ok {
		e.clearTarget()
		return
	}
	e.TargetX, e.TargetY = goal.x, goal.y
}

// savCell packs a cell as a SAV word; ok is false off the byte range.
func savCell(x, y int32) (uint16, bool) {
	if x < 0 || x > 255 || y < 0 || y > 255 {
		return 0, false
	}
	return packedCell(x, y), true
}
