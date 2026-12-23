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
// every living unit of his takes the health word -50, and the next round's
// time starts (R2-ENGINE-4583, R2-ENGINE-5760). A body keeps its own health.
// The round's own kill has no killer, so it moves no point of the next round.
func (w *World) endArenaRound(reason RoundEndReason) {
	end := RoundEnd{Reason: reason, Scores: w.PlayerScores()}
	for _, player := range w.HumanOwners() {
		w.score.Points[player] = 0
	}
	w.score.RoundStart = w.tick
	for i := range w.entities {
		if e := &w.entities[i]; e.Alive() && w.HumanOwner(e.Owner) {
			e.clearKillCredit()
			w.cheatKillIndex(i)
		}
	}
	if w.castObservation != nil {
		w.castObservation.round = end
	}
}
