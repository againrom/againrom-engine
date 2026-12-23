package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/ui"
)

// TestReleaseWorldMapScrollClickFinishesTheTravel loads the owner's day-one
// city SAV through the Load window, opens the gates and clicks mission 30's
// scroll, then clicks it once more while the route shows, through App's
// ordinary pointer input. The next paint arrives at the mission's MapPoint and
// mission 30 opens.
func TestReleaseWorldMapScrollClickFinishesTheTravel(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	_, raw := groundCorpusFile(t, "2026-08-15/game0010.sav", "89cfca4c14e2b0bafd1fe28911badf246e213d83398874699947008739e8c5d4")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	f := releaseFront(t)
	app := openLocalTownSAV(t, f, dir, "source.sav")
	t.Cleanup(app.StopAudio)
	if err := app.HeadlessActivate("GATES"); err != nil {
		t.Fatal(err)
	}
	const mission = 30
	s := f.TownScreen().(*townScreen)
	gates := s.WorldMapView()
	index := worldMarkerMissionIndex(t, gates, mission)
	anchor := gates.Missions[index].Anchor
	if !gates.AtHome || gates.HideScrolls || gates.Selected != -1 || len(gates.Route) != 0 {
		t.Fatalf("gates before the first click: at home %v, scrolls hidden %v, selected %d, route %d points",
			gates.AtHome, gates.HideScrolls, gates.Selected, len(gates.Route))
	}
	x, y, err := app.HeadlessWorldMapMissionPoint(mission)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"press", "release"} {
		if err := app.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	first := s.WorldMapView()
	route := first.Route
	if first.Selected != index || first.RouteShown != 0 || len(route) < 2 || route[0] != gates.Position || route[len(route)-1] != anchor {
		t.Fatalf("first click: selected %d, shown %d, route %d points; want mission %d's route from %v to %v with nothing shown",
			first.Selected, first.RouteShown, len(route), mission, gates.Position, anchor)
	}
	ticks := (len(route) + worldMapRouteReveal - 1) / worldMapRouteReveal
	t.Logf("first click on mission %d's scroll: route of %d coordinates from %v to %v, %d reveal ticks",
		mission, len(route), gates.Position, anchor, ticks)

	for s.WorldMapView().RouteShown == 0 {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []string{"press", "release"} {
		if app.Screen() == ui.ScreenTown {
			if err := app.HeadlessPointer(edge, x, y); err != nil {
				t.Fatal(err)
			}
		}
	}
	// One paint of 100 ms is at most six frames of the headless clock.
	for n := 0; n < 6 && app.Screen() == ui.ScreenTown; n++ {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if app.Screen() != ui.ScreenMap || f.live == nil || f.live.mission.number != mission {
		t.Fatalf("the travel did not open mission %d: screen %s", mission, app.Screen())
	}
	arrived := s.WorldMapView()
	if arrived.Position != anchor || s.worldPosition != anchor || arrived.Selected != -1 || len(arrived.Route) != 0 {
		t.Fatalf("arrival: position %v (field %v), selected %d, route %d points; want %v with the route cleared",
			arrived.Position, s.worldPosition, arrived.Selected, len(arrived.Route), anchor)
	}
}
