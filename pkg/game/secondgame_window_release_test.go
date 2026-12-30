package game

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/render/menu"
	"againrom/pkg/ui"
)

func secondGameFront(t *testing.T) *FrontEnd {
	t.Helper()
	secondGameRoot(t)
	f, err := NewFrontEnd(os.Getenv("AGAINROM_ASSETS"))
	if err != nil {
		t.Fatal(err)
	}
	cleanupFrontAudio(t, f)
	f.MusicPlayer = &secondTestMusic{}
	witnessSeeds(f)
	f.SetDeterministicFrames(true)
	return f
}

var secondOverlaySizes = [menu.ButtonCount]image.Point{
	{104, 96}, {108, 76}, {96, 88}, {100, 100}, {88, 100}, {84, 88}, {96, 84}, {72, 80},
}

func TestReleaseSecondGameMenuDrawsInstalledArt(t *testing.T) {
	f := secondGameFront(t)
	a := f.Assets
	if a.Base.Bounds().Size() != image.Pt(640, 480) || a.Mask.Bounds().Size() != image.Pt(640, 480) {
		t.Fatalf("base %v mask %v, want 640x480", a.Base.Bounds(), a.Mask.Bounds())
	}
	for i, want := range secondOverlaySizes {
		if a.Hover[i].Bounds().Size() != want || a.Pressed[i].Bounds().Size() != want {
			t.Errorf("button %d overlays are %v and %v, want %v", i+1, a.Hover[i].Bounds().Size(), a.Pressed[i].Bounds().Size(), want)
		}
	}
	for i, n := range a.MaskRegions() {
		if n == 0 {
			t.Errorf("button %d has no mask region", i+1)
		}
	}
	baseFrame := a.Compose(menu.State{})
	for b := 1; b <= menu.ButtonCount; b++ {
		for _, pressed := range []bool{false, true} {
			img, at, ok := a.Overlay(menu.State{Selected: b, Pressed: pressed})
			if !ok || at.Size() != secondOverlaySizes[b-1] || img.Bounds().Size() != at.Size() {
				t.Fatalf("button %d overlay: ok %v at %v", b, ok, at)
			}
			hot := image.Rectangle{}
			for y := 0; y < 480; y++ {
				for x := 0; x < 640; x++ {
					if a.ButtonAt(image.Pt(x, y)) == b {
						hot = hot.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			if !hot.In(at.Inset(-8)) {
				t.Errorf("button %d hot region %v lies outside its overlay %v", b, hot, at)
			}
			frame := a.Compose(menu.State{Selected: b, Pressed: pressed})
			caption := image.Rect(232, 200, 412, 280)
			for y := 0; y < 480; y++ {
				for x := 0; x < 640; x++ {
					p := image.Pt(x, y)
					if p.In(at) || p.In(caption) {
						continue
					}
					if frame.RGBAAt(x, y) != baseFrame.RGBAAt(x, y) {
						t.Fatalf("button %d: pixel %v outside overlay and caption differs", b, p)
					}
				}
			}
		}
	}
	app := f.App("second")
	app.Layout(1024, 768)
	pix, _, err := app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame})
	if err != nil || pix == nil {
		t.Fatalf("menu frame: %v", err)
	}
}

func TestReleaseSecondGameWindowStartsMissionTen(t *testing.T) {
	f := secondGameFront(t)
	if f.Archives.Game() != base.GameROM2 {
		t.Fatal("not a second-game root")
	}
	f.Cutscenes = f.OpenCutscenes("video4")
	app := f.App("second")
	app.Layout(1024, 768)
	app.SetCutsceneAudio(nil)
	if !app.PlayStartupCutscenes() || app.CutsceneName() != "logos/publisher.smk" {
		t.Errorf("startup movie %q, want the publisher logo before the intro (R2-ENGINE-338): %v", app.CutsceneName(), app.CutsceneError())
	}
	app.StopCutscene()
	// The skip's drain tick, as after a player's skip.
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	enterSecondCampaignMission(t, app)
	if app.Screen() != ui.ScreenMap || f.live == nil {
		t.Fatalf("screen %v after New Game: %q", app.Screen(), app.HeadlessMessage())
	}
	if f.live.mission.number != 10 {
		t.Fatalf("mission %d, want 10", f.live.mission.number)
	}
	if len(f.live.mission.ids) == 0 {
		t.Fatal("supply the starting hero for mission 10")
	}
	id := f.live.mission.ids[0]
	if got := app.HeadlessSelection(); len(got) != 1 || got[0] != uint32(id) {
		t.Fatalf("mission 10 opens with selection %v, select hero %d before the first click", got, id)
	}
	w := f.live.world
	if len(w.Entities()) != 30 {
		t.Errorf("%d entities, want 30", len(w.Entities()))
	}
	for i := 0; i < 20; i++ {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if w.Tick() == 0 {
		t.Fatal("world did not advance")
	}
	for pages := 0; f.live.mission.open && f.live.mission.kind == ui.NoticeDialogue; pages++ {
		if pages >= 20 {
			t.Fatal("initial dialogue did not finish")
		}
		if err := app.HeadlessActivate("notice"); err != nil {
			t.Fatal(err)
		}
	}
	if f.live.mission.open {
		t.Fatal("unexpected notice before the movement check")
	}
	e, _ := w.Entity(id)
	cam := f.live.view.Camera()
	cam.CenterOn(float64(e.X*32), float64(e.Y*32))
	x0 := cam.X
	cam.Pan(160, 0)
	if cam.X == x0 {
		t.Error("camera did not pan")
	}
	cam.CenterOn(float64(e.X*32), float64(e.Y*32))
	if err := app.HeadlessSelectEntity(uint32(id)); err != nil {
		t.Fatal(err)
	}
	if sel := app.HeadlessSelection(); len(sel) != 1 || sel[0] != uint32(id) {
		t.Fatalf("selection %v, want [%d]", sel, id)
	}
	gx, gy, err := app.HeadlessGroundPoint()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := w.Entity(id)
	if before.X != e.X || before.Y != e.Y {
		t.Fatalf("selected unit moved without an order: (%d,%d) to (%d,%d)", e.X, e.Y, before.X, before.Y)
	}
	for _, edge := range []string{"press", "release"} {
		if err := app.HeadlessPointer(edge, gx, gy); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 120; i++ {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := w.Entity(id)
	if after.X == before.X && after.Y == before.Y {
		t.Errorf("selected unit stayed at (%d,%d) after a move click", after.X, after.Y)
	}
}

func TestReleaseSecondGameMenuButtonsDoNotCrash(t *testing.T) {
	f := secondGameFront(t)
	// Load is locked until a game*.sav exists (R2-ENGINE-437).
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0000.sav"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.Options = OptionsStore{Path: filepath.Join(dir, "options.txt")}
	if err := f.Options.EncounterCutscene(f.movieCatalog()[0].Directory); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"load game", "hall of fame", "cutscenes", "credits"} {
		app := f.App("second")
		app.Layout(1024, 768)
		f.ConfigureSaveSeams(app, SaveStore{Dir: dir}, OriginalStore{}, nil)
		if err := app.HeadlessActivate(name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Logf("%s opens screen %v", name, app.Screen())
		if err := app.HeadlessStep(); err != nil {
			t.Fatalf("%s: step: %v", name, err)
		}
		if _, _, err := app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame}); err != nil {
			t.Fatalf("%s: frame: %v", name, err)
		}
		if err := app.HeadlessKey("escape"); err != nil {
			t.Fatalf("%s: escape: %v", name, err)
		}
		// Escape does not close the Hall of Fame (R2-ENGINE-565).
		want := ui.ScreenMenu
		if name == "hall of fame" {
			want = ui.ScreenEnding
		}
		if app.Screen() != want {
			t.Errorf("%s: Escape leaves screen %v, want %v", name, app.Screen(), want)
		}
	}
}

func TestReleaseSecondGameWindowArtLoads(t *testing.T) {
	f := secondGameFront(t)
	for name, err := range map[string]error{
		"font": f.Font.Err(), "attack pointer": f.AttackPointer.Err(), "cursors": f.CursorRegistry.Err(),
		"bottom HUD": f.BottomHUDArt.Err(), "command panel": f.CommandPanelArt.Err(), "start weapon": f.StartWeapon.Err(),
	} {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if f.Campaign.Err() == nil {
		t.Error("the second game's root yielded a campaign registry")
	}
}

func TestReleaseSecondGameMissionEntryAutosaveColdLoads(t *testing.T) {
	f := secondGameFront(t)
	store := SaveStore{Dir: t.TempDir()}
	now := time.Unix(100, 0)
	app := f.App("second")
	app.Layout(1024, 768)
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	enterSecondCampaignMission(t, app)
	if app.Screen() != ui.ScreenMap || f.live.world.Tick() != 0 {
		t.Fatalf("mission entry screen %v tick %d", app.Screen(), f.live.world.Tick())
	}
	row := missionAutosaveRow(t, f, store, 10)
	// The town left for the mission saved itself first (R2-ENGINE-5281).
	entries, err := os.ReadDir(store.Dir)
	if err != nil || len(entries) != 2 || entries[0].Name() != townLeaveSlot+".sav" || entries[1].Name() != row.Name {
		t.Fatalf("mission entry save files %v: %v", entries, err)
	}
	cold, loaded := secondMissionCold(t, store.Dir, row.Name)
	assertCurrentWorldEqual(t, f.live.world, cold.live.world, "mission entry")
	// A LOAD of a mission turns the player's own minimap marks from the light
	// blue of a new game to his map colour (R2-ENGINE-5673).
	entry := secondMinimapNow(t, f, app)
	want := secondSaveSampleNow(t, f, app)
	if entry == want.Minimap {
		t.Fatal("the player's minimap mark of a new game has the colour of a loaded one")
	}
	secondAssertSample(t, want, secondSaveSampleNow(t, cold, loaded))
	for range 16 {
		f.live.tick()
		cold.live.tick()
		assertCurrentWorldEqual(t, f.live.world, cold.live.world, "post-load tick")
	}
	if f.live.world.Tick() != 16 || cold.live.world.Tick() != 16 {
		t.Fatal("post-load worlds did not advance sixteen ticks")
	}
	secondAssertSample(t, secondSaveSampleNow(t, f, app), secondSaveSampleNow(t, cold, loaded))
}

// The Load list's Restart last mission row is the second game's mission-start
// save: game9999.sav labelled patch.txt row 55, and choosing it loads that
// file (R2-ENGINE-271, R2-ENGINE-438, R2-ENGINE-571).
func TestReleaseSecondGameMissionStartSaveIsTheRestartLastMissionRow(t *testing.T) {
	f := secondGameFront(t)
	dir := t.TempDir()
	app := secondPageApp(t, f, dir)
	enterSecondCampaignMission(t, app)
	patch, err := openInstallContainers(f.Archives, patchArchive)
	if err != nil {
		t.Fatal(err)
	}
	rowText, ok := LoadTextTable(patch, patchTextPath, f.textCode()).At(55)
	if !ok {
		t.Fatal("patch.txt row 55 is absent")
	}
	want, ok := decodeSaveLabel(rowText, f.textSelector())
	if !ok {
		t.Fatalf("patch.txt row 55 %q does not decode as a save label", rowText)
	}
	// A decoy town save proves the row loads game9999.sav, not the newer
	// numbered file.
	if err := os.WriteFile(filepath.Join(dir, "game0000.sav"),
		secondFixtureTown("Decoy town", secondFixtureHero(), 44), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := ownGameSaves(dir, f.textSelector(), f.savedGame())
	found := false
	for _, r := range rows {
		if r.Name == "game9999.sav" {
			found = true
			if r.Label != want {
				t.Fatalf("game9999.sav label %q, want %q", r.Label, want)
			}
		}
	}
	if !found {
		t.Fatalf("mission entry wrote %v, want game9999.sav", rows)
	}
	cold := secondGameFront(t)
	coldApp := secondPageApp(t, cold, dir)
	if err := coldApp.HeadlessActivate("load game"); err != nil || coldApp.Screen() != ui.ScreenLoad {
		t.Fatal("load page", err, coldApp.Screen())
	}
	listed := false
	for _, r := range coldApp.HeadlessRows() {
		if r.Text == want {
			listed = true
		}
	}
	if !listed {
		t.Fatalf("load rows %v, want %q", coldApp.HeadlessRows(), want)
	}
	if err := coldApp.HeadlessActivate(want); err != nil || coldApp.Screen() != ui.ScreenMap || cold.liveMission != 10 {
		t.Fatalf("Restart row loaded screen %v mission %d: %v", coldApp.Screen(), cold.liveMission, err)
	}
}
