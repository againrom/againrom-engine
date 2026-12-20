package game

import (
	"image"
	"testing"

	"againrom/pkg/mod"
)

// A campaign mission the map offers with no registry object and no map-point
// on its mod row stays playable: it stands beside the party's home town with
// a click rectangle of its own, not disabled.
func TestWorldMapMissionWithoutAPointStandsBesideTheHomeTown(t *testing.T) {
	home := image.Pt(2, 3)
	a := &worldMapAssets{data: &globalMapData{
		Objects:  []globalMapObject{{Point: home, Valid: true}},
		Missions: map[int]int{10: 1},
	}}
	if got := worldMapHome(chapterTownEntry, a); got != home {
		t.Fatalf("home point = %v, want %v", got, home)
	}
	rows := &mod.MissionData{Missions: []mod.Mission{{Kind: mod.MissionCampaign, Number: 40}}}
	b := worldMapEntryBuilder{assets: a, rows: rows}
	m := b.record(worldMapEntry{place: partyPlace{placeMission, 40}, point: "registry", admission: "mission", region: true})
	if !m.Enabled || m.Problem != "" || m.Region.Empty() || m.Object != -1 {
		t.Fatalf("mission 40 without a point: enabled %v, problem %q, region %v, object %d; want it enabled beside home with no problem",
			m.Enabled, m.Problem, m.Region, m.Object)
	}
	if dx, dy := m.Anchor.X-home.X, m.Anchor.Y-home.Y; dx < -40 || dx > 40 || dy < -40 || dy > 40 {
		t.Fatalf("mission 40's anchor %v lies more than 40 px from home %v", m.Anchor, home)
	}
}
