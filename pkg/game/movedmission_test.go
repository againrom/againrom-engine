package game

import (
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The World map page moves a mission of the game by a table and no row. The
// other mission of its object stays, and the road, the position word of a
// SAVE and the position a LOAD restores read the moved point. The second
// game's position word names no mission, so its LOAD stands at the town.
func TestWorldMapPageMovesAMissionOfTheGame(t *testing.T) {
	shared, moved := image.Pt(90, 140), image.Pt(300, 200)
	second := worldMapDescriptions["rom2"]
	from, _ := second.point(placeMission, 10)
	beside, _ := second.point(placeMission, 20)
	for _, c := range []struct {
		name               string
		assets             *worldMapAssets
		ten, twenty        image.Point
		sharedWord, placed bool
	}{
		{"registry", &worldMapAssets{
			desc: &WorldMapDescription{Records: "registry", Page: WorldMapPagePolicy{WinTravel: true}},
			data: &globalMapData{Objects: []globalMapObject{{Point: image.Pt(20, 20), Valid: true}, {Point: shared, Valid: true}},
				Missions: map[int]int{10: 1, 20: 1}},
		}, shared, shared, true, true},
		{"catalog", &worldMapAssets{desc: second, recordTextTried: true, reads: map[string]int{}}, from, beside, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, s, _ := graphEditFixture(t, "")
			s.inspector.worldArt = c.assets
			places := func() (worldMapEntryBuilder, [2]image.Point, worldMapTrip) {
				t.Helper()
				flow, _ := s.shownFlow()
				b := s.worldMapEntries(flow)
				return b, [2]image.Point{b.record(b.listEntry(10)).Anchor, b.record(b.listEntry(20)).Anchor}, s.worldMapRoad(flow, b, 20)
			}
			edit := func(value string) {
				t.Helper()
				if _, err := s.SetWorkspaceField(ui.ModWorldMapScope, worldMapKey, value); err != nil {
					t.Fatal(err)
				}
			}
			if _, at, _ := places(); at != [2]image.Point{c.ten, c.twenty} {
				t.Fatalf("missions 10 and 20 stand at %v before the move", at)
			}
			edit("move 10 300,200")
			b, at, trip := places()
			if at != [2]image.Point{moved, c.twenty} {
				t.Fatalf("missions 10 and 20 stand at %v after the move", at)
			}
			if !trip.play || trip.passage.won != 10 || b.record(trip.from).Anchor != moved {
				t.Fatalf("the road to mission 20 is %+v, want one from %v", trip, moved)
			}
			project := s.workspace.Project
			if len(project.Missions) != 1 || project.Missions[0].MapPoint != nil || len(project.Points) != 1 {
				t.Fatalf("the move wrote %+v and %+v", project.Missions, project.Points)
			}

			entry := town.Entry{ID: chapterTown, Hooks: townHooksChapters, Offers: townOffersChapterKeys,
				MapPoint: town.MapPoint{Point: []int{shared.X, shared.Y}, Rect: []int{0, 0, 4, 4}}}
			f := &FrontEnd{InstallResources: InstallResources{Table: &mapload.Table{}}, Presentation: Presentation{worldMapCache: resolved(c.assets, nil)}}
			f.Table.Mods.Missions = project.data().Missions
			f.Town = NewTown(Campaign{Towns: &townBook{catalog: &town.Catalog{Towns: []town.Entry{entry}}}})
			f.Town.progress = &campaignProgress{selected: 10}
			for n, want := range map[uint32]bool{10: false, 20: c.sharedWord} {
				if got := f.campaignTail(sav.CampaignProjection{SelectedMission: n}).FirstMapPoint; got != want {
					t.Errorf("the position word of mission %d is %v, want %v", n, got, want)
				}
			}
			ts := &townScreen{art: firstPointArt{a: c.assets}, shopController: shopController{sess: &f.CampaignSession, in: &f.InstallResources}}
			home, want := worldMapHome(ts.partyTown(), c.assets), moved
			if !c.placed {
				want = home
			}
			if got := ts.restoredWorldPosition(c.assets, home); got != want {
				t.Errorf("a LOAD stands the party at %v, want %v", got, want)
			}
			if c.placed {
				if by := ts.missionPoints(c.assets); by.movedBy(10) != moved.Sub(shared) || by.movedBy(20) != (image.Point{}) {
					t.Errorf("the markers shift by %v and %v", by.movedBy(10), by.movedBy(20))
				}
				// The site's text answers the choice of the mission that stayed.
				d := *c.assets.data
				d.Objects = slices.Clone(d.Objects)
				d.Objects[1].Picture = "flag.bmp"
				for n, want := range map[int]bool{10: false, 20: true} {
					sites := d.sites(map[int]bool{n: true}, func(m int) bool { return m == 10 })
					if len(sites) != 2 || sites[1].Answers != want {
						t.Errorf("after the choice of mission %d the sites are %+v", n, sites)
					}
				}
			}

			// Two missions on one place name each other, and either still moves.
			edit("move 20 300,200")
			b, _, _ = places()
			if !c.placed {
				// An ordinary departure of the second game is a road too, and a
				// mission nothing opens says that the player chooses the way.
				flow, _ := s.shownFlow()
				if trip := s.worldMapRoad(flow, b, 21); !trip.play || trip.passage.won != 20 || b.record(trip.from).Anchor != moved {
					t.Errorf("the road to mission 21 is %+v, want one from mission 20 at %v", trip, moved)
				}
				if trip := s.worldMapRoad(flow, b, 110); trip.play || trip.line != s.inspector.word("editor.worldmap.road.free") {
					t.Errorf("the road to mission 110 is %+v, want none", trip)
				}
			}
			marks := s.worldMapMarks(b, []int{10, 20}, 10, nil)
			if len(marks) < 2 || marks[0].At != marks[1].At || !strings.Contains(marks[0].Tip, "20") || !strings.Contains(marks[1].Tip, "10") {
				t.Errorf("the marks of one place are %+v", marks)
			}
			for _, k := range marks {
				if k.Fixed != (k.Number == 0) {
					t.Errorf("mark %+v: towns alone are fixed", k)
				}
			}
			if !b.gamePlaces(10) || b.gamePlaces(99) {
				t.Error("the game places mission 10 and no mission 99")
			}
			loaded := &s.inspector.mod.loaded.Missions
			loaded.Points = append(loaded.Points, mod.MissionPoint{Mod: "other", Number: 10})
			if got := s.pointModsBeside(10); !slices.Equal(got, []string{"other"}) {
				t.Errorf("the mods beside that move mission 10 are %v", got)
			}
			edit("clear 10")
			if _, at, _ = places(); at != [2]image.Point{c.ten, moved} {
				t.Errorf("after the clear missions 10 and 20 stand at %v", at)
			}
			if n := s.workspace.Project.Points; len(n) != 1 || n[0].Number != 20 || !slices.Equal(n[0].MapPoint.Point, []int{300, 200}) {
				t.Errorf("the clear left %+v", n)
			}
		})
	}
}
