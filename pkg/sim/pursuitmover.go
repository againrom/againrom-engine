package sim

// pursuesHeldVictim reports whether e's held search is for the unit it attacks.
func (e *Entity) pursuesHeldVictim() bool {
	p := e.Pursuit
	return p.Held && e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && e.AttackTarget == p.Victim
}

// ProjectPursuit writes actor e's pursuit search into the mover m a SAVE
// writes (SAV-1465). key gives an actor's document identity; known reports
// whether a key names an actor there. A search holding no victim clears a key
// naming an actor and keeps any other, as LOAD keeps a key it cannot map.
func (w *World) ProjectPursuit(e Entity, m *[MoverLen]byte, key func(EntityID) uint32, known func(uint32) bool) {
	moverBodies[w.game.movers].storePursuit(e, m, key, known)
}

func storeMoverPursuit(e Entity, m *[MoverLen]byte, key func(EntityID) uint32, known func(uint32) bool) {
	p := e.Pursuit
	if !p.Held {
		if k := moverPursuitKey(m); k != 0 && known(k) {
			clearPursuitVictim(m)
		}
		return
	}
	end, endIn := savCell(p.EndX, p.EndY)
	aim, aimIn := savCell(p.AimX, p.AimY)
	if endIn && aimIn {
		putMoverPursuit(m, moverPursuit{Key: key(p.Victim), Count: p.Count, Aim: aim, End: end, Passes: p.Passes, Age: e.Walk.Age}, e.pursuesHeldVictim())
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
		if !ok || m == nil || victim == e.ID || indexOfEntity(w.entities, victim) < 0 {
			continue
		}
		f := moverPursuitOf(&m.Mover)
		p := PursuitSearch{Held: true, Victim: victim, Count: f.Count, Passes: f.Passes,
			EndX: int32(f.End & 255), EndY: int32(f.End >> 8), AimX: int32(f.Aim & 255), AimY: int32(f.Aim >> 8)}
		_, endIn := cellIndexIn(w.bounds, p.EndX, p.EndY)
		_, aimIn := cellIndexIn(w.bounds, p.AimX, p.AimY)
		if endIn && aimIn {
			e.Pursuit = p
		}
	}
}

// savCell packs a cell as a SAV word; ok is false off the byte range.
func savCell(x, y int32) (uint16, bool) {
	if x < 0 || x > 255 || y < 0 || y > 255 {
		return 0, false
	}
	return packedCell(x, y), true
}
