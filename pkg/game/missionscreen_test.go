package game

import (
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

func TestMissionScreenIsEachGamesData(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files *gameFiles
		want  ui.MissionScreen
	}{
		{"first", &firstGameFiles, ui.MissionScreen{NoticeOnScreen: true, ClearMessagesOnEntry: false}},
		{"second", &secondGameFiles, ui.MissionScreen{NoticeOnScreen: true, CastKeyNeedsClosedBook: true, CastArmsUnpicked: true, WaterNeedsLighting: true, MinimapLocalRow0: true, Outcome: ui.SecondGameOutcomeReport(), MovieOnScreen: true, MultiUnitItemCast: true, AmbientDelay: ui.AmbientDelay{Base: 5000, Div: 7}, AnimalGroups: true, ClampedGold: true, GoldButtons: [2]image.Rectangle{image.Rect(68, 118, 138, 138), image.Rect(158, 118, 228, 138)}, UnitInManyGroups: true, GrazingBox: true, Pointer: ui.PointerKeys{CtrlSwarmsFoe: true, AltFirst: true, BookCastTakesSack: true, BookCastSelects: true}, SelectAllFliers: true, SharedSightSheet: true, ShiftStructures: true, DirectionalRelief: true, ClearMessagesOnEntry: true}},
	} {
		if tc.files.missionScreen != tc.want {
			t.Errorf("%s game: mission screen %+v, want %+v", tc.name, tc.files.missionScreen, tc.want)
		}
	}
}

// R2-ASSET-148: the second game opens a new mission with its hero selected,
// as the first capture's sheet and portrait show.
func TestNewMissionSelectionIsEachGamesData(t *testing.T) {
	if first, second := firstGameFiles.missionSelectedStarts, secondGameFiles.missionSelectedStarts; first != nil || !slices.Equal(second, []int{0}) {
		t.Errorf("selected starts %v and %v, want none and the hero", first, second)
	}
}

// MISSION-ROUTE-093, R2-ASSET-150: the purse hovers with the money word.
func TestPurseHoverIsEachGamesData(t *testing.T) {
	var w ui.Words
	w.Hover[purseHoverSlot] = "Money"
	for _, tc := range []struct {
		name  string
		files *gameFiles
		want  []string
	}{
		{"first", &firstGameFiles, []string{"Money"}},
		{"second", &secondGameFiles, []string{"Money"}},
	} {
		if got := purseInfo(tc.files, w, 100); !slices.Equal(got, tc.want) {
			t.Errorf("%s game: purse hover %q, want %q", tc.name, got, tc.want)
		}
	}
	var sub ui.InventorySubject
	appendInventoryGold(&sub, 100, nil, purseInfo(&firstGameFiles, w, 100))
	if got := inventoryGold(sub); got != 100 {
		t.Errorf("a purse hovering with the money word reads %d gold, want 100", got)
	}
}

// R2-ASSET-148: the mission's statistics sheet draws in the generator's text
// font, not in the tip font the second game's description names.
func TestMissionCardDrawsInTheGeneratorTextFont(t *testing.T) {
	textFont, tipFont := &text.Font{}, &text.Font{}
	in := &InstallResources{ChargenAssets: &ChargenAssets{Presentation: &ui.ChargenPresentation{Font: textFont, TipFont: tipFont}}}
	if in.missionCardFont() != textFont {
		t.Fatal("the mission card does not draw in the generator's text font")
	}
}

// openMissionPack presses the inventory key when the pack row is closed, as a
// player clicks the bag: a new mission opens with the row closed (DIV-4020),
// and a test that works the pack opens it first. It reads the row's place, not
// its picture, so it paints nothing.
func openMissionPack(t testing.TB, app *ui.App) {
	t.Helper()
	if missionPackShown(app) {
		return
	}
	if err := app.HeadlessKey("inventory"); err != nil {
		t.Fatal(err)
	}
	if !missionPackShown(app) {
		t.Fatal("the inventory key did not open the pack row")
	}
}

// missionPackShown reports whether the frame has a pack row; only a closed
// row answers a pack cell with "draws no pack bar".
func missionPackShown(app *ui.App) bool {
	_, _, err := app.HeadlessPackCellPoint(0)
	return err == nil || !strings.Contains(err.Error(), "draws no pack bar")
}

// missionDollDoubleClick sends one click and its matching second click on the
// map screen's doll pixel, through the one double-click detector.
func missionDollDoubleClick(t testing.TB, app *ui.App, x, y int) {
	t.Helper()
	for _, edge := range []string{"press", "release", "press", "release"} {
		if err := app.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
}
