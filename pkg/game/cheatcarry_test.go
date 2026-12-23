package game

import (
	"testing"

	"againrom/pkg/sim"
)

// A Player's cheat state lasts from one mission into the next (SESS-235); the
// same mission opened again, as a restart, and a new game start without it.
// Without it a running trace can be switched off and not on (DIV-7065).
func TestTheUnlockLastsIntoTheNextMission(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	app := f.App("unlock")
	open := func() byte {
		t.Helper()
		if err := app.OpenMission(f.MissionOpener(10)); err != nil {
			t.Fatal(err)
		}
		return f.live.cheats.privilege[sim.SelfSlot]
	}
	if got := open(); got != 0 {
		t.Fatalf("a first mission opened with privilege %d", got)
	}
	f.live.cheats.privilege[sim.SelfSlot], f.live.cheats.scriptTrace = 255, true
	f.liveMission = 20 // the mission just left was another one
	if got := open(); got != 255 || !f.live.cheats.scriptTrace {
		t.Fatalf("the next mission opened with privilege %d, script trace %t", got, f.live.cheats.scriptTrace)
	}
	if got := open(); got != 0 {
		t.Fatalf("a restarted mission kept privilege %d", got)
	}
	f.live.setTraceFlags(traceFlags{true, true})
	for _, letter := range []byte("DTDT") {
		f.live.debugLetter(letter)
	}
	if got := f.live.traceFlags(); got != (traceFlags{}) {
		t.Fatalf("a locked Player's Alt+D and Alt+T left the traces %v", got)
	}
	f.live.cheats.privilege[sim.SelfSlot] = 255
	f.resetSessionForNewGame()
	if got := open(); got != 0 {
		t.Fatalf("a new game kept privilege %d", got)
	}
}
