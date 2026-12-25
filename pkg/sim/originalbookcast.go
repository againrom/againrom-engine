package sim

import "slices"

// OriginalBookCast is a book cast an original SAV stores in its wind-up: actor
// state 13 at a unit or 14 at a cell, in sub-phase 5, with its countdown, its
// target key or destination bytes and its Spell (SAV-1807, SAV-1254). The
// countdown counts the actor ticks left before the application. Ordered marks
// one not begun instead: pending kind 8 or 9 at progress 0 or 3.
type OriginalBookCast struct {
	Entity    EntityID
	Target    EntityID // the state 13 target
	Spell     uint16
	X, Y      int32
	AtCell    bool // state 14
	Retained  bool // the order's repeat flag (SAV-1786)
	Countdown uint8
	Ordered   bool
	// Stored marks an order whose pending kind is still 0: the next group pass
	// reads it (AI-356, R2-ENGINE-6445).
	Stored bool
	// Refused marks an ordered cast whose way was refused while its caster took
	// a victim in reach: the order state asks for it again (AI-1296).
	Refused bool
}

// ImportOriginalBookCasts admits each stored wind-up of either game as the
// charging book cast an engine admission leaves: paid, aimed at its unit or
// cell, with the stored countdown, so it releases on the tick the original
// does (SAV-1807, R2-ENGINE-1401). An ordered cast is armed as an approach,
// which turns, pays and winds up in full once in reach, and a stored one waits
// as the player's own order does (storeOrder). A row this build cannot run is left out
// and not counted: a
// caster without a living body or that Spell in its book, an absent target, a
// cell off the map, or a caster already holding a book cast (DIV-3328). It
// answers how many it admitted.
func (w *World) ImportOriginalBookCasts(casts []OriginalBookCast) int {
	w.bookCasts = slices.Clone(w.bookCasts)
	admitted := 0
	for _, p := range casts {
		i := indexOfEntity(w.entities, p.Entity)
		if i < 0 || p.Countdown == 0 && !p.Ordered && !p.Stored {
			continue
		}
		e := w.entities[i]
		if _, ok := w.bookSpell(e, uint32(p.Spell)); !ok || !e.Alive() || !knowsSpell(e, uint32(p.Spell)) {
			continue
		}
		// A computer's cast at a cell has no victim to go on for: its order
		// alone says whether it repeats (SAV-1786, R2-ENGINE-1105). A player's
		// Heal order repeats when the group pass stored it (AI-1259).
		c := bookCast{Caster: e.ID, Spell: p.Spell, X: p.X, Y: p.Y, AtCell: p.AtCell, Retained: p.Retained,
			Repeats: p.Retained && (p.AtCell && w.computerControlledUnit(e) || !p.AtCell && p.Spell == w.healSpell() && w.healArmRules(e)),
			Phase:   bookCharging, Remaining: p.Countdown, Paid: true}
		if !p.AtCell {
			t := indexOfEntity(w.entities, p.Target)
			if t < 0 {
				continue
			}
			c.Target, c.X, c.Y = p.Target, w.entities[t].X, w.entities[t].Y
		}
		if _, inside := cellIndexIn(w.bounds, c.X, c.Y); !inside {
			continue
		}
		if p.Stored {
			if w.walksToCast(e) {
				w.storeLoadedCast(i, c.command())
				admitted++
			}
			continue
		}
		k := 0
		for k < len(w.bookCasts) && w.bookCasts[k].Caster < e.ID {
			k++
		}
		if k < len(w.bookCasts) && w.bookCasts[k].Caster == e.ID {
			continue
		}
		if p.Refused {
			c.Phase, c.Remaining, c.Paid, c.Retained = bookRefused, 0, false, true
			if !w.walkingCast(i, c) {
				continue
			}
			// The record holds the state 13 or 14; the actor acquires beside it.
			w.acquireInPlace(i)
			if o := w.savedOrder(e.ID); o != nil {
				o.State = uint32(actorStateAcquire)
			}
		} else if p.Ordered {
			c.Phase, c.Remaining, c.Paid, c.Retained = bookApproach, 0, false, true
			if !c.AtCell && c.Target != e.ID && w.castApproachPursues(e) {
				if !w.armCastApproach(i, &c, c.Target, true) {
					continue
				}
			} else {
				// The order stands as loaded, so no fresh command group forms.
				a := &w.entities[i]
				if a.HasAttackTarget || a.HasPendingAttackTarget {
					a.clearPendingAttack()
					a.clearActiveAttack()
				}
				if !a.HasTarget {
					a.TargetX, a.TargetY, a.HasTarget = c.X, c.Y, true
				}
				c.installFlight()
			}
		} else {
			w.entities[i].AdmittedBookSpell = p.Spell
		}
		if bookCastFault(c) != "" {
			continue
		}
		w.bookCasts = slices.Insert(w.bookCasts, k, c)
		admitted++
	}
	w.RestoreOneShotPlayerCasts()
	return admitted
}

// storeLoadedCast gives unit i the stored book cast order c of a LOAD: what
// runs ends first, and the next group pass reads the order.
func (w *World) storeLoadedCast(i int, c Command) {
	e := &w.entities[i]
	if e.HasTarget {
		w.routes = slices.Clone(w.routes)
		w.routes[i] = nil
		e.clearTarget()
	}
	e.clearPendingAttack()
	e.PendingOrder = pendingCast(c)
	w.storeOrder(i, c)
}
