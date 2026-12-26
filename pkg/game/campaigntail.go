package game

import (
	"image"

	"againrom/pkg/formats/sav"
	"againrom/pkg/town"
)

// lastMissionValue is the campaign +0x11c word the record loader stores when
// it loads main record n: the section's own LastMission, default 0
// (REG-SCN-063). The shipped scenario declares it once, as 1.
func lastMissionValue(c Campaign, n int) uint32 {
	if c.Last[n] {
		return 1
	}
	return 0
}

// relationPoint is the map object point of the selected mission of a clear
// first-MapPoint word (SAV-1331); an absent entry takes object 0.
func (d *globalMapData) relationPoint(mission int) (image.Point, bool) {
	if d == nil {
		return image.Point{}, false
	}
	_, row, _ := d.missionObject(mission, 0)
	if row == nil || !row.Valid {
		return image.Point{}, false
	}
	return row.Point, true
}

// firstMapPoint is the one MapPoint 0 (the city) the first-MapPoint word is
// written against, a set word places the party on, and the record tail
// compares a mission's map object with: the point of the party's town e
// (SAV-1331, SAV-CAMPPOS-072). ok is false when the town has no readable point.
func (a *worldMapAssets) firstMapPoint(e town.Entry) (image.Point, bool) {
	if e.ID == 0 {
		e = chapterTownEntry
	}
	m := (worldMapEntryBuilder{assets: a}).record(worldMapEntry{place: partyPlace{placeTown, e.ID}, town: e})
	return m.Anchor, m.Enabled
}

// missionAtFirstMapPoint reports whether mission's map object stands on the
// point first of MapPoint 0.
func (d *globalMapData) missionAtFirstMapPoint(first image.Point, mission int) bool {
	p, ok := d.relationPoint(mission)
	return ok && p == first
}

// campaignTail sets the position-dependent tail word of a campaign record a
// SAVE writes. The record's FirstMapPoint enters as the campaign state's
// answer to "the party stands on MapPoint 0"; when it does not, the party
// stands on the selected mission's map object, and the word is set when that
// object shares MapPoint 0's point (SAV-1331).
func (f *FrontEnd) campaignTail(campaign sav.CampaignProjection) sav.CampaignProjection {
	if campaign.FirstMapPoint {
		return campaign
	}
	if a := f.worldMapAssets(); a != nil {
		if first, ok := a.firstMapPoint(f.Town.townEntry()); ok {
			campaign.FirstMapPoint = a.data.missionAtFirstMapPoint(first, int(campaign.SelectedMission))
		}
	}
	return campaign
}
