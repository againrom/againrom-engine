package game

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// autoCastLevelMission opens a mission on either game through the ordinary
// App route and returns it settled.
func autoCastLevelMission(t *testing.T, f *FrontEnd) *ui.App {
	t.Helper()
	f.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	f.LoadOptions()
	if f.Archives.Game() == base.GameROM2 {
		app := f.App("automatic-casting level")
		app.Layout(1024, 768)
		enterSecondCampaignMission(t, app)
		for range 20 {
			if err := app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		dismissSecondMissionDialogue(t, app, f.live)
		return app
	}
	party := f.ChargenParty(ui.ChargenResult{Name: "Autocast witness", Choices: []int{1, 0, 3}, Stats: []int{31, 27, 24, 29}})
	app := f.App("automatic-casting level")
	app.SetCutscenes(nil)
	if err := app.OpenMission(f.MissionOpenerWith(20, party)); err != nil {
		t.Fatal(err)
	}
	app.Layout(640, 480)
	return app
}

func autoCastLevelFront(t *testing.T) *FrontEnd {
	t.Helper()
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	if f.Archives.Game() == base.GameROM2 {
		f.MusicPlayer = &secondTestMusic{}
	}
	return f
}

// autoCastColdLoad opens raw in a fresh process through the original-SAV
// restore route. Its profile holds level, which a second-game LOAD keeps.
func autoCastColdLoad(t *testing.T, raw []byte, level int) *FrontEnd {
	t.Helper()
	cold := autoCastLevelFront(t)
	cold.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	if err := cold.Options.setGameOption(ui.GameOptionAutoCast, level); err != nil {
		t.Fatal(err)
	}
	cold.LoadOptions()
	open, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal("cold LOAD", town, err)
	}
	app := cold.App("automatic-casting cold LOAD")
	if err := app.OpenMission(open); err != nil {
		t.Fatal(err)
	}
	return cold
}

// autoCastWithoutCarrier is raw with the settings removed from the action
// continuation: the loss control for the SAV carrier.
func autoCastWithoutCarrier(t *testing.T, raw []byte) []byte {
	t.Helper()
	doc := engineSaveDocument(t, raw)
	a, err := readCurrentActions(&doc)
	if err != nil || a == nil || len(a.Actions.AutoCast) == 0 {
		t.Fatal("SAV carries no automatic-casting setting", err)
	}
	a.Actions.AutoCast = nil
	payload, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeActions(&doc.State, payload); err != nil {
		t.Fatal(err)
	}
	out, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestReleaseAutoCastLevelsSurviveSAVEAndColdLOAD is the release witness of
// the one automatic-casting setting on each game's root: the Game Options
// row shows the install's or the engine's caption, each level set through it
// reaches the World, and an ordinary SAV and a cold LOAD keep the setting with
// the World hash and the next 32 ticks equal. Removing the setting from the
// SAV's action continuation loses it (loss control).
func TestReleaseAutoCastLevelsSurviveSAVEAndColdLOAD(t *testing.T) {
	f := autoCastLevelFront(t)
	app := autoCastLevelMission(t, f)
	openMissionGameMenu(t, app)
	if err := app.HeadlessGameMenuAction("game-options"); err != nil {
		t.Fatal(err)
	}
	words := app.GameOptionWords()
	label, choice := words.Labels[ui.GameOptionAutoCast], words.Choices[ui.GameOptionAutoCast][f.gameOptionValues(true)[ui.GameOptionAutoCast]]
	caption := ""
	for _, row := range app.HeadlessRows() {
		if row.Text == label+": "+choice {
			caption = row.Text
		}
	}
	if label == "" || choice == "" || caption == "" || strings.Contains(caption, "::") {
		t.Fatalf("Game Options has no automatic-casting row %q: %q", label, caption)
	}
	if ascii := strings.IndexFunc(label, func(r rune) bool { return r > 0x7e }) < 0; ascii && label != "Auto support" {
		t.Fatalf("caption %q is not the engine word", label)
	}
	// The levels are the engine's words in both games: the button holds them.
	for i, id := range []string{"off", "minimum", "average", "maximum"} {
		want := EncodeInstallText(f.Words.Engine.Text("options.autocast_"+id), f.textSelector())
		if got := words.Choices[ui.GameOptionAutoCast][i]; got != want {
			t.Fatalf("level %d is %q, the engine's word is %q", i, got, want)
		}
	}
	column := f.optionColumn()
	if start := f.gameOptionValues(true)[ui.GameOptionAutoCast]; start != ui.GameOptionAutoCast.Default(column) || f.live.world.AutoCastStored(sim.SelfSlot) {
		t.Fatalf("a new game starts at choice %d, stored %v", start, f.live.world.AutoCastStored(sim.SelfSlot))
	}
	t.Logf("%s root: row %q, captions %q", f.Archives.Game(), caption, words.Choices[ui.GameOptionAutoCast])
	if err := app.HeadlessGameMenuAction("page-return"); err != nil {
		t.Fatal(err)
	}
	for tries := 0; app.Screen() != ui.ScreenMap && tries < 4; tries++ {
		if err := app.HeadlessKey("escape"); err != nil {
			t.Fatal(err)
		}
	}
	if len(ui.GameOptionAutoHealing.Offers(column)) == 0 {
		for range 3 {
			prior := f.live.autoCastSetting(f.live.localSlot)
			if err := app.HeadlessKey("ctrl-u"); err != nil {
				t.Fatal(err)
			}
			next := f.live.autoCastSetting(f.live.localSlot)
			level := prior.LevelNumber()%3 + 1
			got := f.live.view.MessageLines()
			want := f.Words.AutoCastNotices[level-1]
			if next.LevelNumber() != level || next.Targets() != prior.Targets() || want == "" || len(got) == 0 || got[len(got)-1].Text != want {
				t.Fatalf("Ctrl+U %d to %d: %v, want level %d and %q", prior, next, got, level, want)
			}
			f.live.tick()
		}
	}
	store := SaveStore{Dir: t.TempDir()}
	save, _, _ := f.SaveSeams(store, OriginalStore{}, nil)
	// Each offered level away from the start, then the start again: Off on
	// the first game, Average on the second.
	var levels []int
	for _, level := range ui.GameOptionAutoCast.Offers(column) {
		if level != ui.GameOptionAutoCast.Default(column) {
			levels = append(levels, level)
		}
	}
	levels = append(levels, ui.GameOptionAutoCast.Default(column))
	for _, level := range levels {
		if err := f.setGameOption(true, ui.GameOptionAutoCast, level); err != nil {
			t.Fatal(err)
		}
		f.live.tick()
		want := f.live.world.AutoCast(sim.SelfSlot)
		if want.Level() != sim.AutoCastLevel(level) || f.gameOptionValues(true)[ui.GameOptionAutoCast] != level {
			t.Fatalf("level %d applied as %#x", level, want)
		}
		name, err := save(true)
		if err != nil || filepath.Ext(name) != ".sav" {
			t.Fatal("ordinary SAV", name, err)
		}
		raw, err := store.Read(name)
		if err != nil {
			t.Fatal(err)
		}
		cold := autoCastColdLoad(t, raw, level)
		lines := loadedWorldDifferences(t, f.live.world, cold.live.world)
		if got := cold.live.world.AutoCast(sim.SelfSlot); got != want || len(lines) != 0 || cold.gameOptionValues(true)[ui.GameOptionAutoCast] != level {
			t.Fatalf("level %d: cold LOAD reads %#x, want %#x; the World differs in %v", level, got, want, lines)
		}
		for i := range 32 {
			f.live.tick()
			cold.live.tick()
			if lines := loadedWorldDifferences(t, f.live.world, cold.live.world); len(lines) != 0 {
				t.Fatalf("level %d: tick %d after cold LOAD differs in %v", level, i, lines)
			}
		}
		if !f.live.world.AutoCastStored(sim.SelfSlot) {
			t.Logf("level %d: setting %#x unstored; SAV %d bytes; cold LOAD and 32 ticks equal", level, want, len(raw))
			continue
		}
		loss := autoCastColdLoad(t, autoCastWithoutCarrier(t, raw), ui.GameOptionAutoCast.Default(column))
		if loss.live.world.AutoCastStored(sim.SelfSlot) {
			t.Fatalf("level %d: the loss control still carries the setting", level)
		}
		t.Logf("level %d: setting %#x; SAV %d bytes; cold LOAD and 32 ticks equal; without the carrier the cold World reads %#x", level, want, len(raw), loss.live.world.AutoCast(sim.SelfSlot))
	}
}
