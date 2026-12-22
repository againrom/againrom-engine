package sim

// arenaRoundPass ends an arena round whose time is over: every unit of each
// human player takes the health word -50 and the next round's time starts
// (R2-ENGINE-4583). The rounds follow the map's own tick from its load, so the
// round's age is no state of its own: a round ends at the first pass on or
// after each whole number of limits.
func (w *World) arenaRoundPass(obs *castObs) {
	limit := w.build.ArenaRoundTicks
	if !w.build.SessionRounds || !w.build.SessionMap || w.build.GameType != GameArena ||
		limit == 0 || w.tick < scriptCycle || w.tick/limit == (w.tick-scriptCycle)/limit {
		return
	}
	// A body keeps its own health: only a living unit has a fall to take.
	for i := range w.entities {
		if e := &w.entities[i]; e.Alive() && w.HumanOwner(e.Owner) {
			w.cheatKillIndex(i)
		}
	}
	if obs != nil {
		obs.roundOver = true
	}
}
