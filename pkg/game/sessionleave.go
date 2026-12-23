package game

import (
	"slices"

	"againrom/pkg/sim"
)

// A player leaves a running session one way, whatever the cause: the world
// takes his units off the map at the same tick on every engine (sim's leave
// pass), and his slot leaves the turn schedule. The Church marks him in the
// world; the menu's leave and a lost link reach the world as the command
// takeReadyTurn puts in place of his first missing packet.

// depart takes the end one player sent. The host's own, and an end that no
// single player's leave gives, end the session; another player's leave does
// not (R2-ENGINE-5613).
func (s *turnSchedule) depart(player uint32, reason SessionEnd) {
	if player == s.host || reason != SessionLeft && reason != SessionLost {
		s.end = reason
		return
	}
	s.gone[player] = true
}

// lose is a transport that carries no more: the host's engine has lost the
// others, every other engine has lost the host.
func (s *turnSchedule) lose() {
	if s.localSlot != s.host {
		s.end = SessionLost
		return
	}
	for _, slot := range s.players {
		if slot != s.localSlot {
			s.gone[slot] = true
		}
	}
}

// alone reports that no other player sends packets any more.
func (s *turnSchedule) alone() bool {
	return !slices.ContainsFunc(s.players, func(slot uint32) bool { return slot != s.localSlot && !s.gone[slot] })
}

// drop takes player out of the schedule: no turn waits for him and nothing
// more he sent counts.
func (s *turnSchedule) drop(player uint32) {
	s.players = slices.DeleteFunc(s.players, func(p uint32) bool { return p == player })
	delete(s.gone, player)
	s.hashes.drop(player)
	if player == s.entering {
		s.entering, s.enterTurn = 0, 0
	}
}

// dropLeft ends the schedule's part of each player the world took out in the
// turn just run. The session does not outlive its host.
func (s *turnSchedule) dropLeft(w *sim.World) {
	for _, slot := range slices.Clone(s.players) {
		if !w.PlayerLeft(slot) {
			continue
		}
		if slot == s.host {
			s.end = SessionLeft
			return
		}
		s.drop(slot)
	}
}

// stepOut ends the local player's session after the tick that took him out.
func (s *turnSchedule) stepOut() {
	s.finish(SessionLeft)
	s.end = SessionOut
}

// writeLeaver has the world hand over the local player's character as the
// leave pass takes him out: the hero is written first, then his units go
// (R2-SESSION-671).
func (s *mapSession) writeLeaver(mw *mapWorld) {
	mw.world.SetNetworkSession(true)
	mw.world.SetLeaveWriter(func(player uint32, w *sim.World) {
		if player != missionLocalSlot(mw) || mw.mission == nil || mw.mission.state == nil {
			return
		}
		// A hero felled in this very step has no file of his fall yet; the
		// session's end writes none for a hero who is down.
		mw.settleHeroFall(true)
		ms := *mw.mission.state
		ms.World = w
		s.out = true
		s.finish(&ms)
	})
}
