package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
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

// The merchant buys in the town a loaded mission's win comes home to when the
// map does not place the mission that follows: the LOAD dropped the stock.
func TestSellAfterALoadedWinWithAnUnmappedSuccessor(t *testing.T) {
	front := func() (*FrontEnd, *ui.App) {
		f, a := sellCityFront(t)
		campaign := saveCampaign()
		campaign.Auto = map[int]int{10: 20}
		f.Campaign = resolved(campaign, nil)
		f.worldMapCache.begin()
		f.worldMapCache.store(&worldMapAssets{data: &globalMapData{}})
		return f, a
	}
	f, a := front()
	secondBagPotionTable(f)
	cityShopSetTestPack(t, f, 0, sim.FoldItems([]sim.ItemInstance{secondBagWeapon, secondBagArmour})...)
	cityShopGraph(t, f)
	if err := a.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	raw := skillExport(t, f, true, "win then sell")
	f, a = front()
	open, town, err := f.RestoreOriginal(raw)
	if err != nil || town || open == nil {
		t.Fatalf("mission LOAD: town=%t error=%v", town, err)
	}
	if err := a.OpenMission(open); err != nil {
		t.Fatal(err)
	}
	// The word the campaign's own link of mission 10 puts into a SAV.
	f.Town.progress.autoGet = 20
	f.live.latchOutcome(sim.OutcomeWon, lossCause{})
	list := func(...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) { return ui.NoticeToMapList, "", nil }
	if dest, line, _ := continueMission(frontTransitions{f}, 10, f.live.mission.state, list)(); dest != ui.NoticeToTown {
		t.Fatalf("the win leads to %d: %s", dest, line)
	}
	s := f.TownScreen().(*townScreen)
	s.room = roomShop
	before := f.Town.Gold()
	for len(mapload.MemberCarriedItems(f.Carried[0], f.Table)) > 0 {
		if staged := s.shopFromPack(0, true); len(f.Shop.Table()) == 0 {
			t.Fatalf("nothing was staged: %q", staged.Msg)
		}
		if action := s.shopSell(); len(f.Shop.Table()) != 0 {
			t.Fatalf("the sale was refused: %q", action.Msg)
		}
	}
	if f.Town.Gold() <= before {
		t.Fatalf("selling paid nothing: gold %d, was %d", f.Town.Gold(), before)
	}
}
