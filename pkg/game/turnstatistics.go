package game

import (
	"fmt"
	"time"

	"againrom/pkg/sim"
)

// partTime is one timed part: its last run and the sum of all.
type partTime struct{ last, sum time.Duration }

func (p *partTime) add(d time.Duration) {
	p.last = d
	p.sum += d
}

// turnStatistics times the parts of the World's turns for the console
// (SESS-236, R2-ENGINE-5910). Nothing of it reaches the World.
type turnStatistics struct {
	turns                                int
	turn, ai, script, activating, orders partTime
}

// partClock is the step's observer: it gives each part the time since the part
// before it ended, and counts a turn when the Group pass ran.
func (t *turnStatistics) partClock() (part func(sim.StepPart), end func()) {
	var spent [sim.PartOrders + 1]time.Duration
	turned, at := false, time.Now()
	part = func(p sim.StepPart) {
		now := time.Now()
		spent[p] += now.Sub(at)
		at = now
		turned = turned || p == sim.PartAI
	}
	end = func() {
		t.orders.add(spent[sim.PartOrders])
		if !turned {
			return
		}
		t.turns++
		t.ai.add(spent[sim.PartAI])
		t.script.add(spent[sim.PartScript])
		t.activating.add(spent[sim.PartActivating])
		t.turn.add(spent[sim.PartAI] + spent[sim.PartScript] + spent[sim.PartActivating])
	}
	return part, end
}

// turnTicks is how many ticks a turn has.
const turnTicks = 16

// lines are the ten lines of Alt+I with times in unit. An average is a sum
// over the number of turns.
func (t *turnStatistics) lines(n sim.ActorCounts, unit time.Duration) []string {
	last := func(p partTime) int64 { return int64(p.last / unit) }
	mean := func(p partTime, by int) int64 { return int64(p.sum / unit / time.Duration(max(1, t.turns*by))) }
	return []string{
		"Last Turn Statistics:",
		"",
		fmt.Sprintf("Turn: %d, Segment: %d, Active - %d/%d.", last(t.turn), last(t.orders), n.Active, n.All),
		fmt.Sprintf("AI:   %d, Script:  %d, Activating: %d.", last(t.ai), last(t.script), last(t.activating)),
		"",
		"Average Turn Statistics:",
		"",
		fmt.Sprintf("Turn: %d, Segment: %d(%d), Scripted - %d.", mean(t.turn, 1), mean(t.orders, 1), mean(t.orders, turnTicks), n.Scripted),
		fmt.Sprintf("AI:   %d, Script:  %d, Activating: %d.", mean(t.ai, 1), mean(t.script, 1), mean(t.activating, 1)),
		"",
	}
}

func (mw *mapWorld) cheatTurnStatistics() {
	for _, line := range mw.cheats.statistics.lines(sim.CountActors(mw.world), mw.chatGame().timeUnit) {
		mw.cheatMessage(line)
	}
}
