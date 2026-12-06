package game

import (
	"image"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/town"
)

type firstPointArt struct {
	townArt
	a *worldMapAssets
}

func (f firstPointArt) worldMap() *worldMapAssets { return f.a }

// A campaign whose town stands elsewhere than registry object 0 writes the
// first-MapPoint word against the town's point whether or not the party
// travelled: the SAVE word, a set-word LOAD placement and the record tail all
// use that one point.
func TestFirstMapPointWordUsesOneReference(t *testing.T) {
	object0, anchor, mission := image.Pt(10, 10), image.Pt(50, 50), image.Pt(90, 40)
	a := &worldMapAssets{data: &globalMapData{
		Objects: []globalMapObject{{Point: object0, Valid: true}, {Point: mission, Valid: true},
			{Point: anchor, Valid: true}},
		Missions: map[int]int{10: 1, 20: 2},
	}}
	entry := town.Entry{ID: chapterTown, Hooks: townHooksChapters, Offers: townOffersChapterKeys,
		MapPoint: town.MapPoint{Point: []int{anchor.X, anchor.Y}, Rect: []int{0, 0, 4, 4}}}
	camp := Campaign{Towns: &townBook{catalog: &town.Catalog{Towns: []town.Entry{entry}}}}
	newScreen := func(progress bool, first bool, at image.Point, set bool) *townScreen {
		tw := NewTown(camp)
		if progress {
			tw.progress = &campaignProgress{firstMapPoint: first}
		}
		return &townScreen{art: firstPointArt{a: a}, worldPosition: at, worldPositionSet: set,
			shopController: shopController{sess: &CampaignSession{Town: tw}}}
	}
	word := func(ts *townScreen) bool {
		var s Snapshot
		snapshotWorldPosition(ts, &s)
		return s.WorldMapHome != nil && *s.WorldMapHome
	}
	if word(newScreen(false, false, object0, true)) {
		t.Error("party on object 0 writes a set word, want clear")
	}
	if !word(newScreen(false, false, anchor, true)) {
		t.Error("party on the town point writes a clear word, want set")
	}
	ts := newScreen(true, true, image.Point{}, false)
	home := worldMapHome(ts.partyTown(), a)
	if got := ts.restoredWorldPosition(a, home); got != anchor {
		t.Errorf("set word places the party at %v, want the town point %v", got, anchor)
	}
	ts.worldPosition, ts.worldPositionSet = anchor, true
	if !word(ts) {
		t.Error("LOAD then SAVE writes a clear word, want set")
	}
	f := &FrontEnd{Presentation: Presentation{worldMapCache: resolved(a, nil)},
		CampaignSession: CampaignSession{Town: ts.sess.Town}}
	for _, tc := range []struct {
		mission int
		want    bool
	}{{10, false}, {20, true}} {
		got := f.campaignTail(sav.CampaignProjection{SelectedMission: uint32(tc.mission)}).FirstMapPoint
		if got != tc.want {
			t.Errorf("tail of mission %d = %v, want %v", tc.mission, got, tc.want)
		}
	}
}
