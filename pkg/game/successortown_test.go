package game

import (
	"testing"

	"againrom/pkg/mod"
)

// A declared successor the registry gives no entry resolves as index 0: the
// party arrives at the town. One with an entry opens as before.
func TestRouteAfterWinUnmappedSuccessorArrivesAtTheTown(t *testing.T) {
	campaign := miniCampaign(t, declaring(10, 20))
	for _, tc := range []struct {
		name     string
		unmapped bool
		open     bool
		want     winRoute
	}{
		{"entry present", false, true, winMission},
		{"no entry, town open", true, true, winTown},
		{"no entry, town not reached", true, false, winMission},
	} {
		s := CampaignSession{Town: NewTown(campaign)}
		if tc.open {
			s.Town.Arrive()
		}
		if got := s.routeAfterWin(campaign, 10, 20, tc.unmapped); got != tc.want {
			t.Errorf("%s: route %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestRegistryMissionStateFollowsTheEntries(t *testing.T) {
	d := &globalMapData{
		Objects:  []globalMapObject{{Valid: true}, {Valid: false}},
		Missions: map[int]int{20: 0, 21: 1, 22: 7},
	}
	for _, tc := range []struct {
		n    int
		want missionState
	}{{20, missionValid}, {21, missionDeclared}, {22, missionDeclared}, {30, missionAbsent}} {
		if _, _, got := d.missionObject(tc.n, -1); got != tc.want {
			t.Errorf("mission %d: state %d, want %d", tc.n, got, tc.want)
		}
	}
	if _, row, state := d.missionObject(30, 0); row != &d.Objects[0] || state != missionAbsent {
		t.Error("an absent entry does not take the default object")
	}
	if _, row, state := (*globalMapData)(nil).missionObject(20, 0); row != nil || state != missionAbsent {
		t.Error("a nil registry holds an entry")
	}
}

// A mod's guest mission always opens directly after the win that leads to it.
func TestGuestMissionOpensDirectlyAfterItsWin(t *testing.T) {
	f := guestFixtureFront(t)
	if _, err := f.SetModMissions(mod.MissionData{Missions: []mod.Mission{guestDecl()}}); err != nil {
		t.Fatal(err)
	}
	g := &guestMission{mission: mod.Mission{Number: 25}}
	s := &winState{id: missionIdentity{guest: true, record: g}}
	if !guestFollows(f, winInput{n: 20}, s) {
		t.Error("the guest mission declared after mission 20 does not follow its win")
	}
}
