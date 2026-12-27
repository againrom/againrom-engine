package sim

func (w *World) unsafeUnorderedArea(ci, ti int, rule SpellRule) bool {
	return !w.holdsOrderedVictim(w.entities[ci]) && w.unsafeArea(ci, ti, rule)
}

// unsafeArea holds under an attack order too: a spell a script chose is not
// the player's own (DIV-3917, DIV-7887).
func (w *World) unsafeArea(ci, ti int, rule SpellRule) bool {
	if !rule.Area || !isMage(w.entities[ci]) || !w.healArmRules(w.entities[ci]) {
		return false
	}
	x, y := w.unitAimCell(&w.entities[ti])
	return w.unsafeAreaAt(ci, x, y, rule)
}

// unsafeAreaAt is unsafeArea for an area laid on the cell (x, y).
func (w *World) unsafeAreaAt(ci int, x, y int32, rule SpellRule) bool {
	unsafe := false
	w.exposedOwn(ci, x, y, rule, func(int) { unsafe = true })
	return unsafe
}

// exposedOwn calls each for every body of the caster's own side an area laid on
// (x, y) would reach over its whole life.
func (w *World) exposedOwn(ci int, x, y int32, rule SpellRule, each func(i int)) {
	if !rule.Area || !isMage(w.entities[ci]) || !w.healArmRules(w.entities[ci]) {
		return
	}
	w.ownBodiesIn(ci, x, y, rule, each)
}

// ownBodiesIn is exposedOwn without the gate of which mages the check binds.
func (w *World) ownBodiesIn(ci int, x, y int32, rule SpellRule, each func(i int)) {
	caster := w.entities[ci]
	e := cellEffect{Key: cellKey(x, y), Spell: rule.ID, Mode: areaModeFor(rule), Direction: areaDirection(caster.X, caster.Y, x, y)}
	var cells []uint16
	switch e.Mode {
	case areaModeBlast:
		cells = w.blastCellsInMap(x, y, int32(rule.Radius))
	case areaModeRing:
		if ringStageDraws(rule.arm()) {
			cells = w.ringCellsAtOffsets(e, meteorStormFootprint())
		} else {
			for stage := 0; stage < ringStageCount(rule.arm()); stage++ {
				cells = append(cells, w.ringStageCells(e, stage)...)
			}
		}
	default:
		paint := w.cloudPaintCells(rule, x, y, e.Direction, int32(rule.Radius))
		cells = w.cloudPulseCellsWithPaint(e.Key, rule.arm(), int32(rule.Radius), paint)
	}
	for _, k := range cells {
		x, y := keyCell(k)
		ground, air := w.cellLayerOccupants(x, y)
		groups := [][]int{ground}
		if e.Mode != areaModeCloud {
			groups = append(groups, air)
		}
		for _, group := range groups {
			for _, i := range group {
				unit := w.entities[i]
				if !w.sameSide(ci, i) {
					continue
				}
				if !areaArmBlocks(rule.arm()) && w.spellActsOn(unit, rule) && w.areaHitAllowed(ci, rule, unit) {
					each(i)
				}
			}
		}
	}
}

// sameSide is the caster's own side, himself included.
func (w *World) sameSide(ci, i int) bool {
	caster, unit := &w.entities[ci], &w.entities[i]
	return unit.ID == caster.ID || unit.Owner == caster.Owner || w.relations.Locked(caster.Owner, unit.Owner)
}

// R2-ENGINE-4365. A positive square permits the cast at the original victim.
func (w *World) positiveAreaScore(ci int, target EntityID, row secondArmRow) bool {
	return w.areaScorer(ci, row)(target)
}

// areaScorer is positiveAreaScore for any target of one spell. Only an appended
// target asks for a square of its own.
func (w *World) areaScorer(ci int, row secondArmRow) func(target EntityID) bool {
	candidates := w.scoreCandidates(ci)
	shared := w.positiveSquare(ci, candidates, row)
	return func(target EntityID) bool {
		if shared || !w.build.AppendAreaTarget {
			return shared
		}
		ti := indexOfEntity(w.entities, target)
		return ti >= 0 && !containsIndex(candidates, ti) && w.positiveSquare(ci, []int{ti}, row)
	}
}

// scoreCandidates are read once for all spells of a script's list.
func (w *World) scoreCandidates(ci int) []int {
	b := w.walk.castBudget
	if b == nil {
		return w.groupCandidates(w.castGroup(ci), false)
	}
	if !b.scored && b.visit(2*len(w.entities)) {
		b.foes, b.scored = w.groupCandidates(w.castGroup(ci), false), true
	}
	return b.foes
}

func (w *World) positiveSquare(ci int, candidates []int, row secondArmRow) bool {
	caster := &w.entities[ci]
	for _, i := range candidates {
		c := w.entities[i]
		if !w.hostileTo(caster, &c) {
			continue
		}
		x, y := c.X, c.Y
		if row.leadCandidate {
			fx, fy := w.savedProjectileTargetPoint(c)
			if uint8(fx) != 128 || uint8(fy) != 128 {
				step := stepOf[c.Facing>>5]
				x, y = keyCell(uint16((y+step[1])<<8 + x + step[0]))
			}
		}
		if w.scoreSquare(ci, x, y, row.scoreRadius, w.cellLayerOccupants) > 0 {
			return true
		}
	}
	return false
}

// scoreSquare counts the ground bodies of the square around (x, y): an enemy
// for it, any other against it and the caster a hundredfold.
func (w *World) scoreSquare(ci int, x, y, radius int32, occupants func(x, y int32) (ground, air []int)) int {
	score := 0
	for _, k := range w.blastCellsInMap(x, y, radius) {
		ground, _ := occupants(keyCell(k))
		if len(ground) == 0 {
			continue
		}
		switch {
		case w.hostileTo(&w.entities[ci], &w.entities[ground[0]]):
			score++
		case ground[0] == ci:
			score -= 100
		default:
			score--
		}
	}
	return score
}
