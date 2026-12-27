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
	caster := w.entities[ci]
	x, y := w.unitAimCell(&w.entities[ti])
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
				if unit.ID != caster.ID && unit.Owner != caster.Owner && !w.relations.Locked(caster.Owner, unit.Owner) {
					continue
				}
				if !areaArmBlocks(rule.arm()) && w.spellActsOn(unit, rule) && w.areaHitAllowed(ci, rule, unit) {
					return true
				}
			}
		}
	}
	return false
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
		score := 0
		for _, k := range w.blastCellsInMap(x, y, row.scoreRadius) {
			ground, _ := w.cellLayerOccupants(keyCell(k))
			if len(ground) == 0 {
				continue
			}
			switch {
			case w.hostileTo(caster, &w.entities[ground[0]]):
				score++
			case ground[0] == ci:
				score -= 100
			default:
				score--
			}
		}
		if score > 0 {
			return true
		}
	}
	return false
}
