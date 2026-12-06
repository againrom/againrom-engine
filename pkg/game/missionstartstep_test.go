package game

import "testing"

// A first-game mission start runs one session step after the map load and
// before the first frame, so the mission is entered at sub-tick 1, full tick 0
// (SESS-086, SAV-1210).
func TestMissionStartRunsOneSessionStep(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	if err := f.App("mission start step").OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	clock, ok := f.live.world.SessionClock()
	if !ok || clock.SubTick != 1 || clock.FullTick != 0 || f.live.world.Tick() != 1 {
		t.Fatalf("mission entered at %+v (clock %v), tick %d; want sub-tick 1, full tick 0", clock, ok, f.live.world.Tick())
	}
}
