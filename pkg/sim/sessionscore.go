package sim

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/scriptprofile"
)

// roundSettleTicks is a round's age up to which a killer who has fallen takes
// no point and no score ends the round (R2-ENGINE-5760).
const roundSettleTicks = 50

// scoreFormVersion carries a session's score. A World whose score is all zero
// writes no form, so its bytes and hash stay the same.
const scoreFormVersion byte = 167

// sessionScore is the state a competitive session keeps: each player's
// points, the two teams' sums, who asked for the runes, the runes, and the
// tick the arena round began at. Its fields are exported for the byte form.
type sessionScore struct {
	Points     [scriptprofile.MaxPlayers]int32
	Teams      [2]int32
	Ready      [scriptprofile.MaxPlayers]bool
	Runes      [2]runeState
	RoundStart uint64
	// Order is the row order: at each rank its player's number less the rank,
	// so a score that never moved a row has none.
	Order [scriptprofile.MaxPlayers]int8
}

// ranks are the players by their rows, the first row first.
func (s *sessionScore) ranks() []uint32 {
	out := make([]uint32, len(s.Order))
	for rank, d := range s.Order {
		out[rank] = uint32(rank + int(d))
	}
	return out
}

// ranked reports an order that holds each player once.
func (s *sessionScore) ranked() bool {
	var seen [scriptprofile.MaxPlayers]bool
	for _, p := range s.ranks() {
		if p >= uint32(len(seen)) || seen[p] {
			return false
		}
		seen[p] = true
	}
	return true
}

// set stores player's points and sorts the rows, the higher points first;
// equal ones keep their order (R2-ENGINE-5761).
func (s *sessionScore) set(player uint32, points int32) {
	s.Points[player] = points
	ranks := s.ranks()
	slices.SortStableFunc(ranks, func(a, b uint32) int { return cmp.Compare(s.Points[b], s.Points[a]) })
	for rank, p := range ranks {
		s.Order[rank] = int8(int(p) - rank)
	}
}

// PlayerScore is one row of a session's score; Team is 0 or 1 and has a meaning
// in a teamplay session alone.
type PlayerScore struct {
	Player uint32
	Points int32
	Team   int
}

// KeepsScore reports a session whose kills are counted: the Russian server's
// deathmatch, teamplay and arena.
func (w *World) KeepsScore() bool {
	return w.build.SessionRounds && w.build.SessionMap && w.build.GameType != GameCooperative
}

// PlayerScores is every human player of the session and every other player
// with points, the higher points first and equal ones in the order they had.
// The sort is for a save older than the order, which holds none.
func (w *World) PlayerScores() []PlayerScore {
	if !w.KeepsScore() {
		return nil
	}
	humans := w.HumanOwners()
	var out []PlayerScore
	for _, p := range w.score.ranks() {
		if points := w.score.Points[p]; points != 0 && !w.PlayerLeft(p) || slices.Contains(humans, p) {
			out = append(out, PlayerScore{Player: p, Points: points, Team: w.team(p)})
		}
	}
	slices.SortStableFunc(out, func(a, b PlayerScore) int { return cmp.Compare(b.Points, a.Points) })
	return out
}

// TeamScore is a team's own sum: its runes brought home (R2-ENGINE-5863) and
// the deaths monsterKill counts.
func (w *World) TeamScore(team int) int32 { return w.score.Teams[team] }

// StartPoints gives player the points of his character file, with which he
// joins a session that keeps a score (R2-ENGINE-5760, R2-SESSION-517).
func (w *World) StartPoints(player uint32, points int32) {
	if w.KeepsScore() && player < uint32(len(w.score.Points)) {
		w.score.set(player, points)
	}
}

func (w *World) addPoints(player uint32, points int32) {
	if player < uint32(len(w.score.Points)) {
		w.score.set(player, w.score.Points[player]+points)
	}
}

// scoreKill counts the death of entity ti (R2-ENGINE-5760): a hero who kills a
// hero gains a point, allies too; a hero whose killer is no hero loses one,
// and so does the owner of a unit whose killing hero has himself fallen. A
// hero is a type of the hero band: the map's own people and hired men are
// none. It reports a score that reached the arena's limit.
func (w *World) scoreKill(ti int) bool {
	dead := w.entities[ti]
	if !w.KeepsScore() || dead.Owner == 0 || !dead.HasKillCredit {
		return false
	}
	ci := indexOfEntity(w.entities, dead.KillCreditSource)
	if ci < 0 {
		return false
	}
	killer := w.entities[ci]
	settled := w.tick-w.score.RoundStart > roundSettleTicks
	switch hero := InPersistBand(killer.TypeID); {
	case hero && !killer.InLife(LifeNonNegative):
		if settled && w.HumanOwner(dead.Owner) {
			w.addPoints(dead.Owner, -1)
		}
	case !InPersistBand(dead.TypeID):
	case hero:
		w.addPoints(killer.Owner, 1)
		limit := w.build.ScoreLimit
		return settled && w.build.GameType == GameArena && limit > 0 && w.score.Points[killer.Owner] >= limit
	default:
		w.monsterKill(dead.Owner, killer.Owner)
	}
	return false
}

// monsterKill counts a hero's death by no hero: he loses a point, and in
// teamplay his team another. There a hero killed by a unit of the other team's
// own map Player, Red or Blue, costs neither: that team gains the point
// (R2-ENGINE-6145).
func (w *World) monsterKill(dead, killer uint32) {
	if w.build.GameType == GameTeamplay {
		side := w.team(dead)
		if other := 1 - side; killer != 0 && killer == w.build.TeamOwners[other] {
			w.score.Teams[other]++
			return
		}
		w.score.Teams[side]--
	}
	w.addPoints(dead, -1)
}

func (w *World) appendScore(b []byte) []byte {
	if w.score == (sessionScore{}) {
		return b
	}
	ws := beginWrapper(b)
	// A value of a fixed size always encodes. The order comes last and is left
	// out while no row has moved, as in a save older than it.
	b, _ = binary.Append(b, binary.LittleEndian, &w.score)
	if w.score.Order == (sessionScore{}).Order {
		b = b[:len(b)-len(w.score.Order)]
	}
	return endWrapper(b, ws, scoreFormVersion)
}

func (w *World) unmarshalScore(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed session score section") }
	env, ok := readWrapper(data, scoreFormVersion)
	if !ok {
		return fail()
	}
	next, score := *w, sessionScore{}
	held := env.section()
	if len(held) == binary.Size(&score)-len(score.Order) {
		held = append(slices.Clone(held), make([]byte, len(score.Order))...)
	}
	if n, err := binary.Decode(held, binary.LittleEndian, &score); err != nil || n != len(held) || !score.ranked() {
		return fail()
	}
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.score = score
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
