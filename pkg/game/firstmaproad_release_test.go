package game

import (
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

// roadToMission follows the road to mission to its end, which opens it.
func roadToMission(t *testing.T, f *FrontEnd, app *ui.App, mission int) {
	t.Helper()
	roadOfPointsToMission(t, f, app, mission, 2)
}

// roadOfPointsToMission follows the road to mission, which holds at least
// points points, to its end. A party sent back to the map point it stands on
// has a road of one point.
func roadOfPointsToMission(t *testing.T, f *FrontEnd, app *ui.App, mission, points int) {
	t.Helper()
	if app.Screen() != ui.ScreenTown {
		t.Fatalf("after the win the screen is %s, want the world map on the town screen", app.Screen())
	}
	s := f.TownScreen().(*townScreen)
	v := s.WorldMapView()
	if !s.AtWorldMap() || v.Selected < 0 || v.Missions[v.Selected].Number != mission || len(v.Route) < points {
		t.Fatalf("world map: at map %v, selected %d, road of %d points, want a road to mission %d", s.AtWorldMap(), v.Selected, len(v.Route), mission)
	}
	for i := 0; i < 4000 && app.Screen() == ui.ScreenTown; i++ {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if app.Screen() != ui.ScreenMap || f.liveMission != mission {
		t.Fatalf("the road ended on screen %s with mission %d, want mission %d on the map", app.Screen(), f.liveMission, mission)
	}
}

// The first mission's win shows the road to mission 20 on the world map.
func TestReleaseFirstMissionWinShowsTheRoadOnTheWorldMap(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	f.Options = OptionsStore{}
	f.Carried = f.ChargenParty(ui.ChargenResult{Name: "Road traveler", Choices: []int{1, 0, 3}, Stats: []int{31, 27, 24, 29}})
	app := f.App("first mission road")
	t.Cleanup(app.StopAudio)
	if err := app.OpenMission(f.MissionOpenerWith(10, f.NextParty())); err != nil {
		t.Fatal(err)
	}
	chainWin(t, f, app, 10)
	won := f.live.world
	if err := app.HeadlessActivate("notice"); err != nil {
		t.Fatal(err)
	}
	if app.Screen() != ui.ScreenTown || f.live.world != won {
		t.Fatalf("the win opened screen %s over the won mission, want the world map", app.Screen())
	}
	s := f.TownScreen().(*townScreen)
	v := s.WorldMapView()
	if !s.AtWorldMap() || v.Selected < 0 || v.Missions[v.Selected].Number != 20 || len(v.Route) < 2 {
		t.Fatalf("world map: at map %v, selected %d, road of %d points, want a road to mission 20", s.AtWorldMap(), v.Selected, len(v.Route))
	}
	first := (worldMapEntryBuilder{assets: f.worldMapAssets()}).record(worldMapEntry{place: partyPlace{id: 10}, point: "registry"})
	if !first.Enabled || v.Position != first.Anchor || v.AtHome {
		t.Fatalf("the party stands at %v (at home %v), want mission 10's point %v away from home", v.Position, v.AtHome, first.Anchor)
	}
	if v.Route[0] != v.Position || v.Route[len(v.Route)-1] != v.Missions[v.Selected].Anchor || v.RouteShown != 0 {
		t.Fatalf("the road runs %v..%v from %v with %d points drawn, want it to start at the party and end at mission 20 undrawn",
			v.Route[0], v.Route[len(v.Route)-1], v.Position, v.RouteShown)
	}
	if !f.Town.Done(10) || f.Town.Done(20) || f.Town.Open() {
		t.Fatalf("on the road mission 10 done %v, mission 20 done %v, town open %v", f.Town.Done(10), f.Town.Done(20), f.Town.Open())
	}
	for i := 0; i < 3; i++ {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.WorldMapView().RouteShown; app.Screen() != ui.ScreenTown || got == 0 {
		t.Fatalf("after three frames the screen is %s with %d road points drawn, want the road growing on the map", app.Screen(), got)
	}
	if pic, _, err := app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame}); err != nil || pic == nil {
		t.Fatal("the world map with its road did not compose", err)
	}
	roadToMission(t, f, app, 20)
	if f.live.world == won {
		t.Fatal("mission 20 opened over the won world")
	}
}
