package ui

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/terrain"
)

const (
	paceWindowUS = 1_000_000
	paceStall    = 250 * time.Millisecond
)

// runningPace is the speed the map really runs at. The unlimited loop, another
// player of the session or a slow computer part it from the chosen rung.
type runningPace struct {
	counting  bool
	ticks, us int
	// periodUS is the real time of one tick over the last window, 0 for not
	// known since the cadence changed.
	periodUS int
	// said is the last reason a dead speed key was logged for.
	said string
}

// NotePace counts the ticks one paced call ran in its real time. A window
// starts and ends on a tick; a stall counts as one short frame.
func (v *Viewer) NotePace(ticks int, elapsed time.Duration) {
	if v == nil || elapsed <= 0 {
		return
	}
	p := &v.pace
	if !p.counting {
		p.counting = ticks > 0
		return
	}
	p.ticks += ticks
	p.us += int(min(elapsed, paceStall) / time.Microsecond)
	if ticks > 0 && p.us >= paceWindowUS {
		p.periodUS, p.ticks, p.us = p.us/p.ticks, 0, 0
	}
}

// runningRung is the ladder rung the map runs at, within a twentieth.
func (v *Viewer) runningRung() (rung int, known bool) {
	if v == nil || v.pace.periodUS == 0 {
		return 0, false
	}
	return terrain.CadenceRung(v.pace.periodUS + v.pace.periodUS/20), true
}

// heldBack reports a map that runs slower than its chosen rung.
func (f *flow) heldBack() bool {
	running, known := f.viewer.runningRung()
	return known && !f.unpaced && running < f.rung
}

// speedKeyRung is the rung a speed key steps from: the running one in the
// unlimited loop, and for the slower key of a map held below the chosen rung.
// There it goes no lower than the default, so a short stall cannot drop the
// speed to the bottom (DIV-7280).
func (f *flow) speedKeyRung(slower bool) int {
	running, known := f.viewer.runningRung()
	switch {
	case known && f.unpaced:
		return running
	case slower && f.heldBack():
		return min(f.rung, max(running, terrain.DefaultCadenceRung))
	}
	return f.rung
}

// stepSpeedKeys is the map frame's cadence step. In a network session it logs,
// once for each reason in a row, why a speed key did nothing.
func (a *App) stepSpeedKeys(in appInput, pause bool) {
	f := a.flow
	open, held, rung, unpaced := f.popupOpen(), f.heldBack(), f.rung, f.unpaced
	f.stepCadence(pause, in.Faster, in.Slower, in.Unpaced, in.Paced)
	v := f.viewer
	if v == nil || v.netPoll == nil {
		return
	}
	reason := ""
	switch {
	case in.Faster == in.Slower:
		if !in.Viewer.Alt || !a.speedKeyDown(in.Keys) {
			return
		}
		reason = "Alt is held"
	case open:
		reason = "a window is open over the map"
	case f.rung == rung && f.unpaced == unpaced:
		reason = "the speed is at the end of its range"
	case in.Faster && held:
		reason = "another player or this computer holds the map below the chosen speed"
	}
	if reason != "" && reason != v.pace.said {
		fmt.Fprintln(os.Stderr, "network game: a speed key did nothing:", reason)
	}
	v.pace.said = reason
}

// speedKeyDown reports a key of the faster or slower row among keys.
func (a *App) speedKeyDown(keys []ebiten.Key) bool {
	var player PlayerMissionKeys
	if k := a.activePlayerKeys(); k != nil {
		player = *k
	}
	return slices.ContainsFunc(missionKeyRows(a.activeMissionKeys(), player), func(b missionKeyBinding) bool {
		return (b.action == missionKeyFaster || b.action == missionKeySlower) && slices.Contains(keys, b.key)
	})
}
