package game

import (
	"testing"

	"againrom/pkg/ui"
)

// A second-game signpost the hero has seen and left behind stays drawn on the
// explored map, but gives no hover and a click opens no message until it is in
// sight again (R2-ENGINE-5376).
func TestReleaseSecondGameSignpostOutOfSightGivesNoHoverOrMessage(t *testing.T) {
	f := secondGameFront(t)
	app := f.App("second")
	app.Layout(1024, 768)
	enterSecondCampaignMission(t, app)
	live := f.live
	step := func(n int) {
		t.Helper()
		for range n {
			if err := app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
	}
	step(20)
	dismissSecondMissionDialogue(t, app, live)
	step(40)
	var sign uint32
	for _, s := range live.world.Structures() {
		if s.Usable() && s.Kind == 0x4a {
			sign = uint32(s.ID)
		}
	}
	x, y, err := live.view.InspectionPoint(ui.InspectionSubject{Kind: ui.InspectionStructure, ID: sign})
	if err != nil {
		t.Fatal("the signpost in sight has no pixel to point at:", err)
	}
	hover := func() string {
		t.Helper()
		if err := app.HeadlessPointer("hover", x, y); err != nil {
			t.Fatal(err)
		}
		step(3)
		name, _ := app.HeadlessMapCursor()
		return name
	}
	if name := hover(); name != "town" {
		t.Fatalf("in sight: cursor %q, want the use cursor", name)
	}
	if err := live.world.HeadlessPlace(live.mission.ids[0], 26, 67); err != nil {
		t.Fatal(err)
	}
	step(70)
	if name := hover(); name == "town" {
		t.Error("explored, out of sight: the use cursor shows")
	}
	for _, edge := range []string{"press", "release"} {
		if err := app.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	for range 400 {
		step(1)
		if live.mission.open && live.mission.kind == ui.NoticeDialogue {
			t.Fatal("a click on the signpost out of sight opened its message")
		}
	}
}
