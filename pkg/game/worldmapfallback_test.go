package game

import (
	"image"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/town"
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

func TestWorldMapFallbackUsesTheActualPreviousPoint(t *testing.T) {
	center := image.Pt(320, 240)
	a := &worldMapAssets{data: &globalMapData{Objects: []globalMapObject{{Point: center, Valid: true}}}}
	if p, ok := a.firstMapPoint(chapterTownEntry); !ok || p != center {
		t.Fatalf("town at the map centre read as %v, present %v", p, ok)
	}
	b := worldMapEntryBuilder{assets: a}
	entry := worldMapEntry{place: partyPlace{placeMission, 40}, point: "registry", admission: "mission", region: true}
	if m := b.record(entry); !m.Enabled || m.Anchor != image.Pt(348, 240) || !m.Anchor.In(m.Region) {
		t.Fatalf("mission beside the central town: %+v", m)
	}
	a.data.Objects[0].Valid = false
	if m := b.record(entry); m.Enabled {
		t.Fatal("a missing point was treated as a town at the centre")
	}
	a.data.Objects[0] = globalMapObject{Point: image.Pt(635, 474), Valid: true}
	if m := b.record(entry); !m.Enabled || !m.Region.In(image.Rect(0, 0, 640, 480)) {
		t.Fatalf("mission at the edge has region %v", m.Region)
	}
	b.assets = &worldMapAssets{desc: worldMapDescriptions["rom2"]}
	b.rows = &mod.MissionData{Missions: []mod.Mission{
		{Kind: mod.MissionGuest, Number: 25, After: 20, MainParty: true, MapPoint: &town.MapPoint{Point: []int{100, 120}, Rect: []int{90, 110, 20, 20}}},
		{Kind: mod.MissionGuest, Number: 26, After: 25, MainParty: true},
		{Kind: mod.MissionGuest, Number: 27, After: 26, MainParty: true},
	}}
	for i, x := range []int{100, 128, 156} {
		m := b.record(worldMapEntry{place: secondMission(25 + i), point: "catalog"})
		if !m.Enabled || m.Anchor != image.Pt(x, 120) {
			t.Fatalf("mission %d at %v, want (%d,120)", m.Number, m.Anchor, x)
		}
	}
}
