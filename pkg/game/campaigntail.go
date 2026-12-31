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

// relationPoint is the point of the selected mission of a clear
// first-MapPoint word (SAV-1331): its map object's, or where a mod moved it.
// An absent entry takes object 0, whether or not a mod gives it a point.
func (b worldMapEntryBuilder) relationPoint(mission int) (image.Point, bool) {
	if b.assets == nil {
		return image.Point{}, false
	}
	_, row, state := b.assets.data.missionObject(mission, 0)
	if state != missionAbsent {
		m := b.missionPoint(mission)
		return m.Anchor, m.Enabled
	}
	if row == nil || !row.Valid {
		return image.Point{}, false
	}
	return row.Point, true
}

// firstMapPoint is the one MapPoint 0 (the city) the first-MapPoint word is
// written against, a set word places the party on, and the record tail
// compares a mission's point with: the point of the party's town e
// (SAV-1331, SAV-CAMPPOS-072). ok is false when the town has no readable point.
func (a *worldMapAssets) firstMapPoint(e town.Entry) (image.Point, bool) {
	if e.ID == 0 {
		e = chapterTownEntry
	}
	m := (worldMapEntryBuilder{assets: a}).record(worldMapEntry{place: partyPlace{placeTown, e.ID}, town: e})
	return m.Anchor, m.Enabled
}

// missionAtFirstMapPoint reports whether mission stands on the point first of
// MapPoint 0.
func (b worldMapEntryBuilder) missionAtFirstMapPoint(first image.Point, mission int) bool {
	p, ok := b.relationPoint(mission)
	return ok && p == first
}

// campaignTail sets the position-dependent tail word of a campaign record a
// SAVE writes. The record's FirstMapPoint enters as the campaign state's
// answer to "the party stands on MapPoint 0"; when it does not, the party
// stands on the selected mission, and the word is set when that mission shares
// MapPoint 0's point (SAV-1331). With the word clear a LOAD asks the mission's
// point again, so it never needs the mod that moved it.
func (f *FrontEnd) campaignTail(campaign sav.CampaignProjection) sav.CampaignProjection {
	if campaign.FirstMapPoint {
		return campaign
	}
	if a := f.worldMapAssets(); a != nil {
		if first, ok := a.firstMapPoint(f.Town.townEntry()); ok {
			campaign.FirstMapPoint = (worldMapEntryBuilder{assets: a, in: &f.InstallResources}).missionAtFirstMapPoint(first, int(campaign.SelectedMission))
		}
	}
	return campaign
}
