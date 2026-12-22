package sim

import "slices"

// OriginalBookCast is a book cast an original SAV stores in its wind-up: actor
// state 13 at a unit or 14 at a cell, in sub-phase 5, with its countdown, its
// target key or destination bytes and its Spell (SAV-1807, SAV-1254). The
// countdown counts the actor ticks left before the application.
type OriginalBookCast struct {
	Entity    EntityID
	Target    EntityID // the state 13 target
	Spell     uint16
	X, Y      int32
	AtCell    bool // state 14
	Retained  bool // the order's repeat flag (SAV-1786)
	Countdown uint8
}

// ImportOriginalBookCasts admits each stored first-game wind-up as the
// charging book cast an engine admission leaves: paid, aimed at its unit or
// cell, with the stored countdown, so it releases on the tick the original
// does (SAV-1807). A row this build cannot run is left out and not counted: a
// caster without a living body or that Spell in its book, an absent target, a
// cell off the map, or a caster already holding a book cast (DIV-3328). It
// answers how many it admitted.
func (w *World) ImportOriginalBookCasts(casts []OriginalBookCast) int {
	if w.game.nativePointCasts {
		return 0
	}
	staged := slices.Clone(w.bookCasts)
	admitted := 0
	for _, p := range casts {
		i := indexOfEntity(w.entities, p.Entity)
		if i < 0 || p.Countdown == 0 {
			continue
		}
		e := w.entities[i]
		if _, ok := w.bookSpell(e, uint32(p.Spell)); !ok || !e.Alive() || !knowsSpell(e, uint32(p.Spell)) {
			continue
		}
		c := bookCast{Caster: e.ID, Spell: p.Spell, X: p.X, Y: p.Y, AtCell: p.AtCell, Retained: p.Retained,
			Phase: bookCharging, Remaining: p.Countdown, Paid: true}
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
		k := 0
		for k < len(staged) && staged[k].Caster < e.ID {
			k++
		}
		if k < len(staged) && staged[k].Caster == e.ID || bookCastFault(c) != "" {
			continue
		}
		staged = slices.Insert(staged, k, c)
		w.entities[i].AdmittedBookSpell = p.Spell
		admitted++
	}
	w.bookCasts = staged
	w.RestoreOneShotPlayerCasts()
	return admitted
}
