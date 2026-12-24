package game

import (
	"slices"
	"time"

	"againrom/pkg/sim"
)

// An order waits for the line it has to cross. The host measures the line and
// names the pace of the turns; his packet carries the change, and every engine
// takes it at that packet's turn, so all carry an order out at one tick
// (DIV-7358). No clock is read past the choice.

// turnPace is how the turns run: the world ticks of one, and how many turns
// after its own an order is carried out.
type turnPace struct{ ticks, delay int }

// line is the time a packet may take before the turns stand for it.
func (p turnPace) line(period time.Duration) time.Duration {
	return time.Duration(p.ticks*p.delay) * period
}

// turnPaces go from the shortest wait to the longest, with which a session
// starts and beyond which none goes.
var turnPaces = [...]turnPace{{1, 2}, {1, 3}, {2, 2}, {2, 3}, {LockstepTurnTicks, LockstepCommandDelay}}

const (
	slowestPace = uint8(len(turnPaces) - 1)
	// maxTurnDelay is the longest delay of turnPaces.
	maxTurnDelay = 3
	// paceRoom is what the two programs' frames add to the way of a packet, and
	// paceLate the least stand of the turns that counts as one.
	paceRoom, paceLate = 60 * time.Millisecond, 30 * time.Millisecond
	// paceMemory is how long the worst of the line counts, paceRest the least
	// time between two steps to a shorter wait. After a step the turns of the
	// two engines settle, and a stand of that time does not count.
	paceMemory, paceRest = 20 * time.Second, 2 * time.Second
)

// lineMeter is a transport that knows its line: the worst answer time lately,
// false while it knows none.
type lineMeter interface{ answerTime() (time.Duration, bool) }

// paceChoice is the host's choice of the pace: named is the last his packets
// carried, wanted the one the next names.
type paceChoice struct {
	named, wanted uint8
	// rested is when the next step down may come, need the wait a stand of the
	// turns asked for, and until how long that counts.
	rested, until time.Time
	need          time.Duration
}

// pace is the pace of the turn that runs.
func (s *turnSchedule) pace() turnPace { return turnPaces[s.paceAt] }

// takePace takes the pace the host's packet names, from this turn on.
func (s *turnSchedule) takePace(named uint8) {
	if named != 0 && named <= slowestPace+1 {
		s.paceAt = named - 1
	}
}

// slowPace has the next packet name the longest wait, for a player who comes in
// over a line not yet known.
func (s *turnSchedule) slowPace() {
	s.choice.wanted = slowestPace
}

// namesPace is the host's word of a new pace for his next packet, once.
func (s *turnSchedule) namesPace() uint8 {
	if s.localSlot != s.host || s.choice.wanted == s.choice.named {
		return 0
	}
	s.choice.named = s.choice.wanted
	return s.choice.named + 1
}

// hashesNow reports a turn after which the engines compare their worlds: each
// LockstepHashInterval turns of the longest wait, by ticks.
func (s *turnSchedule) hashesNow() bool {
	return s.nextTurn%uint64(LockstepHashInterval*LockstepTurnTicks/s.pace().ticks) == 0
}

// noteStand measures how long the turns stood past their time.
func (s *turnSchedule) noteStand(now time.Time, ran bool) {
	switch {
	case !ran && s.stands.IsZero():
		s.stands = now
	case ran && !s.stands.IsZero():
		if stood := now.Sub(s.stands); stood >= paceLate {
			s.stood = max(s.stood, stood)
		}
		s.stands = time.Time{}
	}
}

// choosePace is the host's choice after a turn: up at once to a pace whose wait
// covers half the worst answer time or the last stand of either player, down
// one step at a time. No other player asks for no wait.
func (s *turnSchedule) choosePace(now time.Time, period time.Duration) {
	if s.localSlot != s.host {
		return
	}
	c := &s.choice
	stood := s.stood
	s.stood = 0
	if now.After(c.until) {
		c.need = 0
	}
	if stood != 0 && now.After(c.rested) {
		c.need, c.until = max(c.need, s.pace().line(period)+stood), now.Add(paceMemory)
	}
	answer, known := time.Duration(0), s.alone()
	if m, ok := s.transport.(lineMeter); ok && !known {
		answer, known = m.answerTime()
	}
	if s.entering != 0 && s.enterTurn == 0 {
		known = false // his line carries the map
	}
	want := slowestPace
	if known {
		need := max(answer/2+paceRoom, c.need)
		if i := slices.IndexFunc(turnPaces[:], func(p turnPace) bool { return p.line(period) >= need }); i >= 0 {
			want = uint8(i)
		}
	}
	switch {
	case want > c.wanted:
		c.wanted = want
	case want == c.wanted || now.Before(c.rested):
		return
	default:
		c.wanted--
	}
	c.rested = now.Add(paceRest)
}

// sendTurns sends the local packets that are due after turn, with cmds in the
// first. A longer delay sends the turns between too; a shorter one sends none
// for a while, and what waits goes with the next.
func (mw *mapWorld) sendTurns(turn uint64, cmds []sim.Command) {
	s := mw.lockstep
	s.unsent.Commands = cmds
	if s.hashesNow() {
		s.unsent.HasHash, s.unsent.HashTurn, s.unsent.WorldHash = true, s.nextTurn, mw.world.Hash()
	}
	for last := turn + uint64(s.pace().delay); s.sent < last; {
		s.sent++
		pkt := s.unsent
		s.unsent = TurnPacket{}
		pkt.Gen, pkt.Turn, pkt.Player = s.gen, s.sent, s.localSlot
		pkt.Trades, pkt.Wears = mw.takeDealLists(pkt.Commands)
		pkt.Enter, pkt.Pace = s.callsIn(), s.namesPace()
		if s.localSlot != s.host {
			pkt.Stood, s.stood = uint32(s.stood/time.Millisecond), 0
		}
		_ = s.transport.Send(pkt)
	}
}
