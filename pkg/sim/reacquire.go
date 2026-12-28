package sim

// reacquireWithinReach is the order machine's answer to a raised route-failure
// flag for an actor that does not patrol, the flee row of refusedAnswers. The
// pick becomes the attack order, which nothing in the pursuit arms ends
// (AI-PURSUE-040, AI-BREAK-041).
func (w *World) reacquireWithinReach(i int) {
	w.answerRefusedRoute(i, refusedFlee)
}

// reacquisitionVictim filters by range and running distance before relation,
// visibility and living/body fallback; it reads no preference table. The
// shared chooser ranks by turn. AI-327, AI-FILTER-001, AI-1292,
// R2-ENGINE-1019, R2-ENGINE-4423.
func (w *World) reacquisitionVictim(i int) int {
	reach := w.attackRange(i)
	candidates := w.nearestHostilesWithin(i, reach)
	var options [2]weaponOption
	extended := false
	if len(candidates) == 0 && w.weaponTurn != nil && w.weaponFighter(i) && w.mayDrawWeapon(i) {
		options = w.weaponOptions(i)
		for _, o := range options {
			if int64(o.set.Reach) > reach {
				reach = int64(o.set.Reach)
				extended = true
			}
		}
		if extended {
			candidates = w.nearestHostilesWithin(i, reach)
		}
	}
	ti := w.chooseTarget(i, candidates, orderStandGround, targetTurn)
	if extended && ti >= 0 {
		if !w.weaponEnemy(i, ti, &autoChoiceSight{}) {
			return -1
		}
		gap := cellOf(&w.entities[i]).chebyshevTo(cellOf(&w.entities[ti]))
		for k := range options {
			options[k].refused = int64(options[k].set.Reach) < gap
		}
		if !w.askWeapon(i, ti, options, "attack") {
			return -1
		}
	}
	return ti
}

// nearestHostilesWithin is the re-pick's candidates: units within reach cells
// under a running minimum of distance, hostile and not invisible; bodies only
// when no living one is left. No sight is asked (R2-ENGINE-1019, R2-ENGINE-4423).
func (w *World) nearestHostilesWithin(i int, reach int64) []int {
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
			return !w.invisibleToActor(i, ci)
		},
		dead: func(_ int, c *Entity) bool { return !c.Living() },
	})
	if len(living) == 0 {
		living = bodies
	}
	return living
}

// suppressedAcquirer reports whether unit i is a human participant's caster of
// range below two, whom the reacquisition and the engage routine refuse to
// send at a victim on their own (AI-GUARD-007).
func (w *World) suppressedAcquirer(i int) bool {
	e := w.entities[i]
	return w.playerControlledUnit(e) && skillMage(e) && w.attackRange(i) < 2
}

// engageRefused applies the engage exception, or an acquisition's own.
// AI-GUARD-007, R2-ENGINE-1106.
func (w *World) engageRefused(i int, acquisition bool) bool {
	if acquisition {
		return w.shortRangeMage(i)
	}
	return w.engageSuppressed(i)
}

// shortRangeMage reports a unit with the mage bit of a participant side whose
// range is below 2: the standing attack refuses it (AI-GUARD-007,
// R2-ENGINE-2876) and a second-game group's attack order leaves it out
// (R2-ENGINE-2873).
func (w *World) shortRangeMage(i int) bool {
	e := w.entities[i]
	return !w.computerControlledUnit(e) && skillMage(e) && w.attackRange(i) < 2
}

// waitsForMana reports a player's mage of the second game whose reach is below
// 2, since his mana does not cover his spell: an attack move gives him no
// enemy, not even one beside him (R2-ENGINE-7422). A weapon a mod gives a mage
// to strike with is no such case.
func (w *World) waitsForMana(i int) bool {
	e := w.entities[i]
	return w.game.keepsSuppressedAcquirer && w.playerControlledUnit(e) && w.shortRangeMage(i) && !w.mageStrikes(e)
}

func (w *World) engageSuppressed(i int) bool {
	return !w.game.keepsSuppressedAcquirer && w.suppressedAcquirer(i)
}

// strikeWithheld reports an attack order at a unit that a player's mage of
// reach below 2 holds without acting on it: the engage loads no attack and no
// walk, and the order begins once a longer weapon is worn (AI-462, AI-678). A
// weapon a mod gives a mage to strike with is no such case.
func (w *World) strikeWithheld(i int) bool {
	e := w.entities[i]
	return e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && w.engageSuppressed(i) && !w.mageStrikes(e)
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
