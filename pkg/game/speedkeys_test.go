package game

import (
	"testing"
	"time"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// speedKeyMap is a front end over a running map; ticks is how far the World
// went in two seconds of frames.
type speedKeyMap struct {
	t   *testing.T
	app *ui.App
	mw  *mapWorld
}

func openSpeedKeyMap(t *testing.T, keys string, mw *mapWorld, beside func(time.Time)) speedKeyMap {
	t.Helper()
	a := ui.NewApp("speed keys", nil, nil, nil)
	a.SetMissionKeys(keys)
	now := time.Unix(1000, 0)
	tick := func() {
		now = now.Add(time.Second / 60)
		if beside != nil {
			beside(now)
		}
		mw.paceTo(now)
	}
	if err := a.OpenMission(func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
		return mw.view, tick, mw.enqueue, mw.setCadenceMode, mw.affect, nil, mw.attackOrCast, mw.grab, mw.stance, mw.march, nil
	}); err != nil {
		t.Fatal(err)
	}
	return speedKeyMap{t: t, app: a, mw: mw}
}

func (m speedKeyMap) press(names ...string) {
	m.t.Helper()
	for _, name := range names {
		if err := m.app.HeadlessKey(name); err != nil {
			m.t.Fatal(err)
		}
	}
}

func (m speedKeyMap) ticks() uint64 {
	m.t.Helper()
	from := m.mw.world.Tick()
	for range 120 {
		if err := m.app.HeadlessStep(); err != nil {
			m.t.Fatal(err)
		}
	}
	return uint64(m.mw.world.Tick() - from)
}

// One press of a speed key changes the speed the map runs at: in the unlimited
// loop, and in a session whose other player holds it below the wanted speed.
func TestASpeedKeyActsOnTheRunningSpeed(t *testing.T) {
	for _, keys := range []string{"FirstGameKeys", "SecondGameKeys"} {
		t.Run(keys, func(t *testing.T) {
			for _, tc := range []struct {
				key    string
				faster bool
			}{{"numpad-minus", false}, {"minus", false}, {"numpad-plus", true}, {"equal", true}} {
				m := lockstepFixtureMap()
				alone := openSpeedKeyMap(t, keys, lockstepFixtureWorld(t, m, []uint32{sim.SelfSlot}), nil)
				alone.press("ctrl-numpad-plus")
				before := alone.ticks()
				alone.press(tc.key)
				if after := alone.ticks(); after == before || after > before != tc.faster {
					t.Errorf("unlimited loop, %s: %d ticks, then %d", tc.key, before, after)
				}
			}

			host, guest, _ := lockstepFixturePair(t)
			host.view.SetNetPoll(func() { host.pollSession(func(uint32) bool { return false }) })
			s := openSpeedKeyMap(t, keys, host, func(now time.Time) { guest.paceTo(now) })
			for range 9 {
				s.press("numpad-plus")
			}
			before := s.ticks()
			s.press("numpad-minus")
			if after := s.ticks(); after >= before {
				t.Errorf("session held back by the other player: %d ticks, after minus %d", before, after)
			}
		})
	}
}
