package sim

// RoundEndReason is why an arena round ended; zero is a round that runs.
type RoundEndReason uint8

const (
	RoundScoreReached RoundEndReason = 1
	RoundTimeOver     RoundEndReason = 2
)

// RoundEnd is an arena round that ended: the reason and the score it ended
// with.
type RoundEnd struct {
	Reason RoundEndReason
	Scores []PlayerScore
}

// arenaRoundPass ends an arena round whose time is over (R2-ENGINE-4583).
func (w *World) arenaRoundPass() {
	limit := w.build.ArenaRoundTicks
	if w.KeepsScore() && w.build.GameType == GameArena && limit != 0 && w.tick-w.score.RoundStart >= limit {
		w.endArenaRound(RoundTimeOver)
	}
}

// endArenaRound ends the round for reason: each human player's points are 0,
// every unit still on his list, living or falling, takes the health word -50,
// and the next round's time starts (R2-ENGINE-4583, R2-ENGINE-5761). A living
// one loses its killer, so the round's own kill moves no point. A falling one
// keeps its killer, and its teardown counts in the next round.
func (w *World) endArenaRound(reason RoundEndReason) {
	end := RoundEnd{Reason: reason, Scores: w.PlayerScores()}
	for _, player := range w.HumanOwners() {
		w.score.Points[player] = 0
	}
	w.score.RoundStart = w.tick
	for i := range w.entities {
		e := &w.entities[i]
		switch {
		case !scriptListed(*e) || !w.HumanOwner(e.Owner):
		case e.Alive():
			e.clearKillCredit()
			w.cheatKillIndex(i)
		default:
			w.storeUnitHealthWord(i, -50)
		}
	}
	if w.castObservation != nil {
		w.castObservation.round = end
	}
}
