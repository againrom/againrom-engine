package game

import (
	"image"

	"againrom/pkg/formats/sav"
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

// relationPoint is the point a campaign record's first-MapPoint word and
// selected mission place the party on (SAV-1331, SAV-CAMPPOS-072): a set word
// places it on MapPoint 0, a clear one on the selected mission's map object. A
// mission the registry does not map takes object 0, as the original's lookup
// defaults to 1.
func (d *globalMapData) relationPoint(first bool, mission int) (image.Point, bool) {
	if d == nil {
		return image.Point{}, false
	}
	object := 0
	if o, ok := d.Missions[mission]; ok && !first {
		object = o
	}
	if object < 0 || object >= len(d.Objects) || !d.Objects[object].Valid {
		return image.Point{}, false
	}
	return d.Objects[object].Point, true
}

// atFirstMapPoint reports whether p is MapPoint 0's point, the comparison the
// SAVE writer makes before it writes the word (SAV-1331).
func (d *globalMapData) atFirstMapPoint(p image.Point) (at, ok bool) {
	first, ok := d.relationPoint(true, 0)
	return ok && p == first, ok
}

// missionAtFirstMapPoint reports whether mission's map object stands on the
// point of MapPoint 0.
func (d *globalMapData) missionAtFirstMapPoint(mission int) bool {
	p, ok := d.relationPoint(false, mission)
	at, _ := d.atFirstMapPoint(p)
	return ok && at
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
		campaign.FirstMapPoint = a.data.missionAtFirstMapPoint(int(campaign.SelectedMission))
	}
	return campaign
}
