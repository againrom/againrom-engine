package game

import (
	"image"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// The first-MapPoint word follows the map object's point, not its index: a
// mission whose object shares MapPoint 0's point sets it, a mission elsewhere
// does not, and a mission the registry does not map takes object 0
// (SAV-1331). One a mod moved compares its moved point.
func TestMissionAtFirstMapPointComparesPoints(t *testing.T) {
	d := &globalMapData{
		Objects: []globalMapObject{
			{Point: image.Pt(215, 234), Valid: true},
			{Point: image.Pt(215, 234), Valid: true},
			{Point: image.Pt(90, 40), Valid: true},
			{Point: image.Pt(215, 234)},
		},
		Missions: map[int]int{10: 2, 20: 1, 30: 3},
	}
	at := func(n, x, y int) mod.MissionPoint {
		return mod.MissionPoint{Number: n, MapPoint: town.MapPoint{Point: []int{x, y}, Rect: []int{x - 10, y - 10, 20, 20}}}
	}
	d.Missions[21], d.Missions[11] = 1, 2
	b := worldMapEntryBuilder{assets: &worldMapAssets{data: d}, rows: &mod.MissionData{Points: []mod.MissionPoint{at(21, 90, 40), at(11, 215, 234), at(40, 90, 40)}}}
	for _, tc := range []struct {
		mission int
		want    bool
	}{{10, false}, {20, true}, {30, false}, {40, true}, {21, false}, {11, true}} {
		if got := b.missionAtFirstMapPoint(image.Pt(215, 234), tc.mission); got != tc.want {
			t.Errorf("mission %d at MapPoint 0 = %v, want %v", tc.mission, got, tc.want)
		}
	}
	if (worldMapEntryBuilder{assets: &worldMapAssets{}}).missionAtFirstMapPoint(image.Pt(215, 234), 20) {
		t.Error("a missing map places a mission on MapPoint 0")
	}
}
