package game

import (
	"testing"
	"time"
)

func TestIncomingTrafficCountsCompletedSeconds(t *testing.T) {
	var m incomingTraffic
	m.add(0, 40)
	m.add(time.Millisecond, 60)
	m.add(time.Second, 50)
	m.add(2*time.Second, 10)
	if m.current != 400 || m.total/m.seconds != 600 || m.peak != 800 {
		t.Fatalf("rates after two seconds: %+v", m)
	}
	m.add(4*time.Second, 0)
	if m.current != 0 || m.total/m.seconds != 320 || m.peak != 800 {
		t.Fatalf("rates after an idle second: %+v", m)
	}
}

// meteredLine is a transport that says how long its line answers.
type meteredLine struct {
	TurnTransport
	took time.Duration
}

func (l *meteredLine) answerTime() (time.Duration, bool) { return l.took, true }

// The host shortens the wait of an order one step at a time over a good line
// and lengthens it at once over a bad one or after a stand. Both engines take
// each pace at one turn, every order is carried out once, at one tick on both,
// and the worlds stay equal through the change down and the change up.
func TestBothSidesTakeOnePaceOfTheTurns(t *testing.T) {
	// A side that never asks for the answer time forgets the old answers too.
	quiet := &netTransport{born: time.Now().Add(-time.Hour), answers: []netAnswer{{at: time.Now().Add(-2 * paceMemory)}}}
	if quiet.hearBeat(TurnPacket{Pong: int64(time.Second)}); len(quiet.answers) != 1 || quiet.answers[0].took < time.Minute {
		t.Fatalf("a side that asks nothing keeps the answers %+v, want the last alone", quiet.answers)
	}
	mw1, mw2, bus := lockstepFixturePair(t)
	host, guest := mw1.lockstep, mw2.lockstep
	line := &meteredLine{TurnTransport: host.transport}
	host.transport = line
	period := time.Duration(mw1.clock.Period()) * time.Microsecond
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	given, done := 0, [2]int{}
	turn := func() {
		t.Helper()
		if given%3 == 0 {
			mw1.enqueue(0, 24+given%7, 23)
		} else {
			mw2.enqueue(2, 24+given%7, 27)
		}
		given++
		for i, mw := range []*mapWorld{mw1, mw2} {
			ticks, applied := mw.tryLockstepTurn()
			if ticks != mw.lockstep.pace().ticks {
				t.Fatalf("engine %d ran %d ticks at pace %+v", i, ticks, mw.lockstep.pace())
			}
			done[i] += applied
		}
		if host.paceAt != guest.paceAt || mw1.world.Tick() != mw2.world.Tick() || mw1.world.Hash() != mw2.world.Hash() {
			t.Fatalf("turn %d: paces %d and %d, ticks %d and %d, or the worlds differ", host.nextTurn, host.paceAt, guest.paceAt, mw1.world.Tick(), mw2.world.Tick())
		}
		now = now.Add(time.Duration(host.pace().ticks) * period)
		host.choosePace(now, period)
	}
	reach := func(want uint8, within time.Duration) {
		t.Helper()
		was := host.paceAt
		for from := now; host.paceAt != want; turn() {
			if now.Sub(from) > within {
				t.Fatalf("pace %d after %v, want %d", host.paceAt, within, want)
			}
			if want < was && host.paceAt+1 < was {
				t.Fatalf("the pace fell from %d to %d in one step", was, host.paceAt)
			}
			was = host.paceAt
		}
	}
	for range 2 {
		line.took = 10 * time.Millisecond
		reach(0, time.Duration(slowestPace)*paceRest+paceMemory)
		line.took = 900 * time.Millisecond
		reach(slowestPace, time.Second)
	}
	line.took = 10 * time.Millisecond
	reach(0, time.Duration(slowestPace)*paceRest+paceMemory)
	for range 40 {
		turn()
	}
	guest.stood = 200 * time.Millisecond
	reach(3, time.Second)
	for range 8 {
		turn()
	}
	if done[0] != done[1] || done[0] < given-maxTurnDelay || done[0] > given {
		t.Fatalf("of %d orders the engines carried out %v", given, done)
	}
	if m, bad := bus.Mismatch(); bad || bus.VerifiedBoundaries() == 0 {
		t.Fatalf("digests: %+v %v, %d compared", m, bad, bus.VerifiedBoundaries())
	}
}
