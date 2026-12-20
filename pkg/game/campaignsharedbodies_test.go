package game

import (
	"testing"

	"againrom/pkg/ui"
)

// A first-game session holds no second-campaign state, so both games' rules
// answer it through the one shared body.
func TestFirstGameCampaignRulesTakeTheSharedBodiesOnLoad(t *testing.T) {
	town := NewTown(Campaign{})
	src := &originalSource{campaign: &originalCampaignDecode{town: town}}
	f := &FrontEnd{}
	f.Town = town
	for name, rules := range map[string]campaignService{"first": firstCampaignRules{}, "second": secondCampaignRules{}} {
		if got, err := rules.selectedMarkers(f, src); err != nil || got != nil {
			t.Fatalf("%s: selectedMarkers = %v, %v; want none", name, got, err)
		}
		if got := rules.beforeAdvance(f, 1, nil, ui.NoticeAdvance); got != "" {
			t.Fatalf("%s: beforeAdvance = %q, want no refusal", name, got)
		}
	}
}
