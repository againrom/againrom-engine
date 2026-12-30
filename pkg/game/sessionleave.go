package game

import (
	"fmt"
	"slices"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A player leaves a running session one way, whatever the cause: the world
// takes his units off the map at the same tick on every engine (sim's leave
// pass), and his slot leaves the turn schedule. The Church marks him in the
// world; the menu's leave, a lost link and the host's word reach the world as
// the command takeReadyTurn puts in place of his first missing packet.

// depart takes the end one player sent. The host's own, and an end that no
// single player's leave gives, end the session; another player's leave does
// not (R2-ENGINE-5613).
func (s *turnSchedule) depart(player uint32, reason SessionEnd) {
	if player == s.host || reason != SessionLeft && reason != SessionLost {
		s.end = reason
		return
	}
	s.gone[player] = reason
}

// lose is a transport that carries no more: the host's engine has lost the
// others, every other engine has lost the host.
func (s *turnSchedule) lose() {
	if s.localSlot != s.host {
		s.end = SessionLost
		return
	}
	for _, slot := range s.players {
		if slot != s.localSlot && s.gone[slot] == SessionPlaying {
			s.depart(slot, SessionLost)
		}
	}
}

// putOut is the host's word that player is out: what he sent before it still
// runs, and he goes at the next pass.
func (s *turnSchedule) putOut(player uint32) {
	switch {
	case player == s.host || !slices.Contains(s.players, player) || s.gone[player] != SessionPlaying:
	case player == s.localSlot:
		s.end = SessionKicked
	default:
		s.gone[player] = SessionKicked
		s.out = append(s.out, player)
	}
}

// removable reports a player the local one may put out: the host any other.
func (mw *mapWorld) removable(player uint32) bool {
	s := mw.lockstep
	return s != nil && s.end == SessionPlaying && s.localSlot == s.host && player != s.host &&
		(slices.Contains(s.players, player) || mw.world.PlayerDisconnected(player)) &&
		(s.gone[player] == SessionPlaying || s.gone[player] == SessionLost)
}

// disconnect puts player out of the running session on every engine.
func (mw *mapWorld) disconnect(player uint32) {
	s := mw.lockstep
	if !mw.removable(player) {
		return
	}
	if mw.world.PlayerDisconnected(player) || s.gone[player] == SessionLost {
		// Put the dropped seat through its missing turn again to replace the deadline.
		s.players = normalizeLockstepPlayers(append(s.players, player))
		delete(s.gone, player)
		s.putOut(player)
		return
	}
	// A link lost before ends him too.
	_ = s.transport.Send(TurnPacket{Gen: s.gen, Turn: s.nextTurn, Player: s.localSlot, End: SessionKicked, Out: player})
	s.receive()
	if s.alone() {
		_ = s.transport.Close()
	}
}

// namePutOut posts one line for each player the host put out.
func (mw *mapWorld) namePutOut() {
	s := mw.lockstep
	if mw.view != nil {
		for _, player := range s.out {
			line := EncodeInstallText(mw.view.Words().Engine.Text("session.net.removed"), mw.view.TextSelector())
			mw.view.PostMessage(fmt.Sprintf(line, mw.cheatDisplayPlayerName(player)), ui.MessageWhite, sessionNoticeLife)
		}
	}
	s.out = nil
}

// alone reports that no other player sends packets any more.
func (s *turnSchedule) alone() bool {
	return !slices.ContainsFunc(s.players, func(slot uint32) bool { return slot != s.localSlot && s.gone[slot] == SessionPlaying })
}

// drop takes player out of the schedule: no turn waits for him and nothing
// more he sent counts.
func (s *turnSchedule) drop(player uint32) {
	s.players = slices.DeleteFunc(s.players, func(p uint32) bool { return p == player })
	delete(s.gone, player)
	s.hashes.drop(player)
	for _, row := range s.packets {
		delete(row, player)
		if pkt := row[s.host]; player == s.entering && pkt.Enter {
			pkt.Enter = false
			row[s.host] = pkt
		}
	}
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
		if mw.mission == nil || mw.mission.state == nil {
			return
		}
		ms := *mw.mission.state
		ms.World = w
		if player != missionLocalSlot(mw) {
			n := s.net
			if n == nil || !n.host || n.entrant == nil || n.entrant.Identity == 0 || player != n.seats[1] {
				return
			}
			id := n.entrant.Identity
			if heroStands(&ms, player) {
				_ = w.NormalizeMissionSurvivors(player)
			}
			if c := sessionState(&ms, player); len(c.party) != 0 {
				if n.departed == nil {
					n.departed = make(map[uint64]sessionCarry)
				}
				c.doc = n.entrant.Character
				n.departed[id] = c
			}
			return
		}
		// A hero felled in this very step has no file of his fall yet; the
		// session's end writes none for a hero who is down.
		mw.settleHeroFall(true)
		s.out = true
		s.finish(&ms)
	})
}
