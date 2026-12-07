package game

import "againrom/pkg/formats/sav"

func (f *FrontEnd) campaignMapObjects(campaign sav.CampaignProjection) sav.CampaignProjection {
	if f == nil {
		return campaign
	}
	assets := f.worldMapAssets()
	if assets == nil || assets.data == nil {
		return campaign
	}
	project := func(record *sav.CampaignRecord) {
		object, row, _ := assets.data.missionObject(int(record.Mission), -1)
		if row != nil {
			record.MapObject = uint32(object)
		}
	}
	project(&campaign.Main)
	if campaign.Children != nil {
		campaign.Children = append([]sav.CampaignRecord{}, campaign.Children...)
		for i := range campaign.Children {
			project(&campaign.Children[i])
		}
	}
	return campaign
}
