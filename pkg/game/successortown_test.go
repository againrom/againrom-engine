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

func TestRegistryDeclaresOnlyMissionsItHoldsAnEntryFor(t *testing.T) {
	d := &globalMapData{Missions: map[int]int{20: 3}}
	if !d.declaresMission(20) || d.declaresMission(30) || (*globalMapData)(nil).declaresMission(20) {
		t.Fatal("declaresMission does not follow the registry's entries")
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
