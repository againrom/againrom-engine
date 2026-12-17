package sim

// reacquireWithinReach is the order machine's answer to a raised route-failure
// flag for an actor that does not patrol, the flee row of refusedAnswers. The
// pick becomes the attack order, which nothing in the pursuit arms ends
// (AI-PURSUE-040, AI-BREAK-041).
func (w *World) reacquireWithinReach(i int) {
	w.answerRefusedRoute(i, refusedFlee)
}

func (w *World) entityReach(i int) int64 { return int64(w.entities[i].Reach) }

// reacquisitionVictim filters by range and running distance before relation,
// visibility, the first game's preference veto and living/body fallback. The
// shared chooser ranks by turn. AI-327, AI-FILTER-001, R2-ENGINE-1019,
// R2-ENGINE-4423.
func (w *World) reacquisitionVictim(i int) int {
	row := emptyRouteRules[w.game.orders.emptyRoute]
	return w.chooseTarget(i, w.nearestHostilesWithin(i, row.reacquireReach(w, i), row.vetoes), orderStandGround, targetTurn)
}

// nearestHostilesWithin is the sight list actor i sees within reach cells: a
// hostile invisible to it and a vetoed pair are dropped; the living list
// comes first and the bodies when no living hostile is listed.
// R2-ENGINE-4420, R2-ENGINE-4421.
func (w *World) nearestHostilesWithin(i int, reach int64, veto func(*World, int, int) bool) []int {
	self := w.entities[i]
	nearest := reach
	living, bodies := w.foeCandidates(foeSweep{
		owner:     self.Owner,
		traversal: true,
		skip: func(ci int, c *Entity) bool {
			if ci == i || c.OffMap {
				return true
			}
			d := cellOf(&self).chebyshevTo(cellOf(c))
			if d > reach || d > nearest {
				return true
			}
			nearest = d
			return false
		},
		keep: func(ci int, _ *Entity) bool {
			return !w.invisibleToActor(i, ci) && (veto == nil || !veto(w, i, ci))
		},
		dead: func(_ int, c *Entity) bool { return !c.Living() },
	})
	if len(living) == 0 {
		living = bodies
	}
	return living
}

// suppressedAcquirer reports whether e is a human participant's spellcaster of
// reach below two, the unit the reacquisition and the engage routine refuse to
// send at a victim on their own (AI-GUARD-007).
func (w *World) suppressedAcquirer(e Entity) bool {
	return w.playerControlledUnit(e) && isMage(e) && e.Reach < 2
}

// engageRefused applies the profile's engage or acquisition exception.
// AI-GUARD-007, R2-ENGINE-1106.
func (w *World) engageRefused(i int, acquisition bool) bool {
	return acquisitionBodies[w.game.orders.acquisition](w, i, acquisition)
}

// acquisitionRule selects the exception an acquisition takes.
type acquisitionRule uint8

const (
	acquisitionSuppressed acquisitionRule = iota
	acquisitionMageException
)

// acquisitionBodies holds how each acquisitionRule answers engageRefused.
var acquisitionBodies = [...]func(w *World, i int, acquisition bool) bool{
	acquisitionSuppressed: func(w *World, i int, _ bool) bool { return w.engageSuppressed(i) },
	acquisitionMageException: func(w *World, i int, acquisition bool) bool {
		if !acquisition {
			return w.engageSuppressed(i)
		}
		return w.shortRangeMage(i)
	},
}

// shortRangeMage reports a unit with the mage bit of a participant side whose
// attack range is below 2: the standing attack refuses it (R2-ENGINE-2876)
// and a group's attack order leaves it out (R2-ENGINE-2873).
func (w *World) shortRangeMage(i int) bool {
	e := w.entities[i]
	return !w.computerControlledUnit(e) && skillMage(e) && w.attackRange(i) < 2
}

func (w *World) engageSuppressed(i int) bool {
	return !w.game.keepsSuppressedAcquirer && w.suppressedAcquirer(w.entities[i])
}

// AI-673: row 6 rechecks suppression before a progress-zero gate or turn.
func (w *World) suppressAcquisition(i int) bool {
	e := &w.entities[i]
	if e.AttackPhase != AttackReady || !e.AcquirePursuit || !w.engageRefused(i, true) {
		return false
	}
	e.AcquirePursuit, e.PursuitIdle = false, true
	if o := w.savedOrder(e.ID); o != nil {
		o.Raw[8] = 0
	}
	return true
}
