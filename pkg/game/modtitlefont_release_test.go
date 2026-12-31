package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
)

// The title check measures in the font the mission card is drawn with, and a
// world map without cards raises no warning.
func TestReleaseModMissionTitleIsMeasuredInTheCardFont(t *testing.T) {
	f := releaseFront(t)
	cards := WorldMapDescriptionFor(f.profile()).Pick == "scroll"
	warned := func(title string) bool {
		got, err := f.modMapWarnings(mod.MissionData{Missions: []mod.Mission{{Mod: "title", Kind: mod.MissionCampaign, Title: title}}})
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(got.Lines(), func(s string) bool { return strings.Contains(s, "world map card") })
	}
	if warned("Toll-Keeper's Page") {
		t.Error("a title the card shows whole is warned about")
	}
	if long := strings.Repeat("W", 30); warned(long) != cards {
		t.Errorf("warning for a title of 30 wide letters = %v, the map has cards = %v", !cards, cards)
	}
	if cards && f.textSelector() != 0 && !warned("Торговый караван") {
		t.Error("a Russian title the card cuts is not warned about")
	}
}
