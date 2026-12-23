package game

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The second game's mill mod: missions 10 and 20 use three globals.
const secondGlobalsMod = "secondglobals"

// secondGlobalNode is an extended node whose slots are all integers.
func secondGlobalNode(label string, opcode, id uint32, values ...uint32) alm.ScriptNode {
	n := alm.ScriptNode{Label: label, Opcode: opcode, ID: id}
	for i, v := range values {
		n.Value[i], n.Type[i] = v, 1
	}
	return n
}

// secondMillContent is mission 10: Setup sets and adds and opens the dialogue,
// whose reply adds to global 2; Paid and Finish read the globals.
func secondMillContent(global uint32) secondMissionContent {
	return secondMissionContent{side: 128,
		actions: []alm.ScriptNode{
			secondGlobalNode("Begin", scriptprofile.SetGlobalOp, 11, global, 1),
			secondGlobalNode("Coins", scriptprofile.AddGlobalOp, 12, 2, 2),
			secondGlobalNode("Wrap", scriptprofile.AddGlobalOp, 13, 3, 2),
			secondGlobalNode("Pay", scriptprofile.AddGlobalOp, 21, 2, 3),
			secondGlobalNode("Paid", 3, 31, 50, 1),
			secondGlobalNode("mill", 2, 41, 1, 1),
			{Label: "Win", Opcode: 4, ID: 51},
		},
		conditions: []alm.ScriptNode{
			secondGlobalNode("Quest", scriptprofile.ReadGlobalOp, 1, global),
			secondGlobalNode("One", 0x10002, 2, 1),
			secondGlobalNode("Coins", scriptprofile.ReadGlobalOp, 3, 2),
			secondGlobalNode("Ten", 0x10002, 4, 10),
			secondGlobalNode("Wrap", scriptprofile.ReadGlobalOp, 5, 3),
			secondGlobalNode("Zero", 0x10002, 6, 0),
		}}
}

// secondGlobalsMap is the map of c with the extended record of triggers.
func secondGlobalsMap(t *testing.T, c secondMissionContent, triggers ...alm.ScriptTrigger) []byte {
	t.Helper()
	b, err := alm.AppendScriptRecord(secondMissionMapOf(c.side, c.side, c), alm.ScriptRecord{Variables: 100, Triggers: triggers}, alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func secondMillMap(t *testing.T, global uint32) []byte {
	return secondGlobalsMap(t, secondMillContent(global),
		alm.ScriptTrigger{Name: "Setup", Once: 1, Acts: []uint32{11, 12, 13, 41}},
		alm.ScriptTrigger{Name: "Paid", Once: 1, Left: []uint32{3, 1, 5}, Right: []uint32{4, 2, 6}, Cmp: []uint32{0, 0, 3}, Acts: []uint32{31}},
		alm.ScriptTrigger{Name: "Finish", Once: 1, Left: []uint32{3, 1}, Right: []uint32{4, 2}, Cmp: []uint32{0, 0}, Acts: []uint32{51}})
}

// secondYardMap is mission 20: Remember reads the globals the win left.
func secondYardMap(t *testing.T) []byte {
	c := secondMissionContent{side: 128,
		actions: []alm.ScriptNode{secondGlobalNode("Remembered", 3, 31, 50, 1)},
		conditions: []alm.ScriptNode{
			secondGlobalNode("Quest", scriptprofile.ReadGlobalOp, 1, 1),
			secondGlobalNode("One", 0x10002, 2, 1),
			secondGlobalNode("Coins", scriptprofile.ReadGlobalOp, 3, 2),
			secondGlobalNode("Ten", 0x10002, 4, 10),
		}}
	return secondGlobalsMap(t, c, alm.ScriptTrigger{Name: "Remember", Once: 1, Left: []uint32{1, 3}, Right: []uint32{2, 4}, Cmp: []uint32{0, 0}, Acts: []uint32{31}})
}

// secondGlobalsFiles is the mod's files, the mill map and globals replaced where given.
func secondGlobalsFiles(t *testing.T, mill, globals []byte) map[string][]byte {
	t.Helper()
	if mill == nil {
		mill = secondMillMap(t, 1)
	}
	if globals == nil {
		globals = []byte(strings.Join([]string{
			"[[global]]\nid = 1\nname = \"goblins_driven\"\n",
			"[[global]]\nid = 2\nname = \"mill_coins\"\ninitial = 5\n",
			"[[global]]\nid = 3\nname = \"near_wrap\"\ninitial = 2147483646\n"}, "\n"))
	}
	return map[string][]byte{
		"mod.toml": []byte("id = \"" + secondGlobalsMod + "\"\ntitle = \"Second mill\"\nversion = \"1.0.0\"\nauthor = \"Againrom\"\n" +
			"description = \"Missions 10 and 20 whose triggers and replies set mod globals.\"\napi = 1\napplies-to = [\"rom2\"]\nentry = \"main.star\"\n"),
		"main.star":          []byte("def init(game, settings):\n    game.data.add(\"data/globals.toml\")\n    game.data.add(\"data/missions.toml\")\n"),
		"data/missions.toml": []byte("[[mission]]\nkind = \"replace\"\nkey = \"mill\"\nnumber = 10\nmap = \"maps/mill.almx\"\n\n[[mission]]\nkind = \"replace\"\nkey = \"yard\"\nnumber = 20\nmap = \"maps/yard.almx\"\n"),
		"data/globals.toml":  globals,
		"maps/mill.almx":     mill,
		"maps/yard.almx":     secondYardMap(t),
		"maps/mill.dialogs/mill.toml": []byte("[[node]]\nid = 1\nname = \"start\"\nen = \"Goblins hold the old mill. Will you drive them out?\"\n" +
			"ru = \"Гоблины заняли старую мельницу. Прогоните их?\"\n\n[[reply]]\nen = \"I will drive them out.\"\nru = \"Я прогоню их.\"\ndo = [21]\n\n[[reply]]\nen = \"Not now.\"\nru = \"Не сейчас.\"\n"),
	}
}

// secondGlobalsDir writes the mod's files to a folder of its own.
func secondGlobalsDir(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), secondGlobalsMod)
	for rel, b := range files {
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(rel)), b)
	}
	return dir
}

// secondGlobalsFront is the second-game campaign with the mod at dir launched.
func secondGlobalsFront(t *testing.T, dir string) (*FrontEnd, *ui.App, *townScreen) {
	t.Helper()
	empty := secondMissionMap(128, 128)
	f, app, screen, _ := secondBagFrontOf(t, nil, secondMissionContent{side: 128, scenario: []synth.File{{Path: "20.alm", Data: empty}}})
	if _, err := launchModsOn(t, f, dir, "rom2-en"); err != nil {
		t.Fatal(err)
	}
	return f, app, screen
}

// secondGlobalsEnter opens mission 10 and runs it to the open dialogue.
func secondGlobalsEnter(t *testing.T, f *FrontEnd, app *ui.App, screen *townScreen) *sim.World {
	t.Helper()
	secondBagEnter(t, f, app, screen)
	for range 40 {
		f.live.tick()
	}
	return f.live.world
}

var (
	secondMillInitials = []sim.ScriptGlobal{{ID: 1}, {ID: 2, Value: 5}, {ID: 3, Value: math.MaxInt32 - 1}}
	secondMillSetup    = []sim.ScriptGlobal{{ID: 1, Value: 1}, {ID: 2, Value: 7}, {ID: 3, Value: math.MinInt32}}
	secondMillWon      = []sim.ScriptGlobal{{ID: 1, Value: 1}, {ID: 2, Value: 10}, {ID: 3, Value: math.MinInt32}}
)

// The setup trigger sets and adds (the add wraps), the reply adds, and the
// later trigger compares and acts only after the reply. The window of the
// second game shows both replies as rows, as the first game's does.
func TestGlobalsSecondGameTriggersAndReplyReadSetAndAdd(t *testing.T) {
	f, app, screen := secondGlobalsFront(t, secondGlobalsDir(t, secondGlobalsFiles(t, nil, nil)))
	w := secondGlobalsEnter(t, f, app, screen)
	if got := w.ScriptGlobals(); !reflect.DeepEqual(got, secondMillSetup) {
		t.Fatalf("after the setup %v, want %v", got, secondMillSetup)
	}
	mw := f.live
	if mw.mission.dialogue == nil || len(mw.mission.dialogue.rows) != 2 {
		t.Fatalf("the mill dialogue did not open with two replies: %+v", mw.mission.dialogue.rows)
	}
	mw.view.SetFont(missionFont())
	if n := mw.view.NoticeReplyCount(); n != 2 {
		t.Fatalf("the window shows %d reply rows, want 2", n)
	}
	if w.ScriptRegister(50) != 0 {
		t.Fatal("the comparison held before the reply")
	}
	mw.advanceNotice(ui.NoticeReply1)
	missionSteps(mw, 2)
	w = f.live.world
	if got := w.ScriptGlobals()[1]; got.Value != 10 {
		t.Fatalf("the reply left global 2 at %d", got.Value)
	}
	if w.ScriptRegister(50) != 1 {
		t.Fatal("the later trigger did not compare the globals and act")
	}
}

// A new second-game campaign starts at the declared values.
func TestGlobalsSecondGameMissionSeatsTheInitials(t *testing.T) {
	files := secondGlobalsFiles(t, secondGlobalsMap(t, secondMissionContent{side: 128}), nil)
	f, app, screen := secondGlobalsFront(t, secondGlobalsDir(t, files))
	secondBagEnter(t, f, app, screen)
	if got := f.live.world.ScriptGlobals(); !reflect.DeepEqual(got, secondMillInitials) {
		t.Fatalf("seated %v, want %v", got, secondMillInitials)
	}
}

// A won mission hands its values to the next one; a mission that is lost,
// left or restarted discards what it wrote.
func TestGlobalsSecondGameWinCarriesToTheNextMissionAndRestartDiscards(t *testing.T) {
	f, app, screen := secondGlobalsFront(t, secondGlobalsDir(t, secondGlobalsFiles(t, nil, nil)))
	secondGlobalsEnter(t, f, app, screen)
	f.live.advanceNotice(ui.NoticeReply1)
	missionSteps(f.live, 4)
	w := f.live.world
	if w.Outcome() != sim.OutcomeWon || !reflect.DeepEqual(w.ScriptGlobals(), secondMillWon) {
		t.Fatalf("the mill ended %v with %v, want a win with %v", w.Outcome(), w.ScriptGlobals(), secondMillWon)
	}
	if got := f.Town.modGlobals()[secondGlobalsMod]; got != nil {
		t.Fatalf("the store held %v before the win was finished", got)
	}
	ms := &Mission{Number: 10, World: w, Party: f.live.mission.party, Start: mapload.Start{IDs: f.live.mission.ids}}
	if _, refused := (frontTransitions{f}).finishWon(10, ms); refused != "" {
		t.Fatal(refused)
	}
	if got := f.Town.modGlobals()[secondGlobalsMod]; !reflect.DeepEqual(got, secondMillWon) {
		t.Fatalf("the win left the store at %v, want %v", got, secondMillWon)
	}
	c := f.Town.second
	c.available = append(c.available, partyPlace{kind: placeMission, id: 20})
	at := screen.enterLocation(partyPlace{kind: placeMission, id: 20})
	if at.Open == nil {
		t.Fatalf("the map opened no mission: %s", at.Msg)
	}
	if err := app.OpenMission(at.Open); err != nil || f.live == nil {
		t.Fatalf("mission 20: %v %s", err, app.HeadlessMessage())
	}
	for range 40 {
		f.live.tick()
	}
	if got := f.live.world.ScriptGlobals(); !reflect.DeepEqual(got, secondMillWon) {
		t.Fatalf("the yard started with %v, want %v", got, secondMillWon)
	}
	if f.live.world.ScriptRegister(50) != 1 {
		t.Fatal("the yard's trigger did not compare the carried globals")
	}
}

// A SAVE of a second-game mission keeps the values: LOAD gives the same
// values and trigger state, and the loaded mission goes on from
// them.
func TestGlobalsSecondGameSaveAndLoadKeepTheValues(t *testing.T) {
	dir := secondGlobalsDir(t, secondGlobalsFiles(t, nil, nil))
	f, app, screen := secondGlobalsFront(t, dir)
	secondGlobalsEnter(t, f, app, screen)
	f.live.advanceNotice(ui.NoticeReply1)
	missionSteps(f.live, 1)
	w := f.live.world
	raw := secondPageSave(t, f, app)

	saveDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(saveDir, "game0001.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	g, gapp, _ := secondGlobalsFront(t, dir)
	save, list, load := g.SaveSeams(SaveStore{Dir: saveDir}, OriginalStore{}, nil)
	gapp.SetSaveSeams(save, list, load)
	groundAppLoad(t, gapp, list, "game0001.sav")
	if g.live == nil {
		t.Fatal("the file does not LOAD")
	}
	lw := g.live.world
	if got := lw.ScriptGlobals(); !reflect.DeepEqual(got, w.ScriptGlobals()) || got[1].Value != 10 {
		t.Fatalf("after LOAD %v, saved %v", got, w.ScriptGlobals())
	}
	if !reflect.DeepEqual(lw.ScriptExtendedState(), w.ScriptExtendedState()) || !sim.EqualTriggers(lw.Script().Triggers(), w.Script().Triggers()) {
		t.Fatalf("the loaded script state %+v differs from the saved %+v", lw.ScriptExtendedState(), w.ScriptExtendedState())
	}
	missionSteps(f.live, 3)
	missionSteps(g.live, 3)
	if !reflect.DeepEqual(f.live.world.ScriptGlobals(), g.live.world.ScriptGlobals()) || g.live.world.Outcome() != sim.OutcomeWon || f.live.world.Outcome() != sim.OutcomeWon {
		t.Fatalf("the loaded mission went on to %v, the saved one to %v", g.live.world.Outcome(), f.live.world.Outcome())
	}
}

// A map naming a global its mod does not declare is refused by the launch,
// naming the map, the trigger and the id; declared, the same map passes.
func TestGlobalsSecondGameUndeclaredIDIsRefused(t *testing.T) {
	m := secondMillMap(t, 7)
	f, _, _, _ := secondBagFrontOf(t, nil, secondMissionContent{side: 128, scenario: []synth.File{{Path: "20.alm", Data: secondMissionMap(128, 128)}}})
	_, err := launchModsOn(t, f, secondGlobalsDir(t, secondGlobalsFiles(t, m, nil)), "rom2-en")
	if err == nil {
		t.Fatal("the launch admitted a map naming global 7")
	}
	for _, want := range []string{"data/missions.toml:1", "maps/mill.almx", "Trigger #0", "global 7", `"` + secondGlobalsMod + `"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q: %v", want, err)
		}
	}
	globals := append(secondGlobalsFiles(t, nil, nil)["data/globals.toml"], "\n[[global]]\nid = 7\nname = \"late\"\n"...)
	g, _, _, _ := secondBagFrontOf(t, nil, secondMissionContent{side: 128, scenario: []synth.File{{Path: "20.alm", Data: secondMissionMap(128, 128)}}})
	if _, err := launchModsOn(t, g, secondGlobalsDir(t, secondGlobalsFiles(t, m, globals)), "rom2-en"); err != nil {
		t.Fatalf("a declared global 7 is refused: %v", err)
	}
}

// A lost second-game mission writes nothing to the campaign store, and a
// restart seats the values the mission entered with.
func TestGlobalsSecondGameLossAndRestartDiscard(t *testing.T) {
	f, app, screen := secondGlobalsFront(t, secondGlobalsDir(t, secondGlobalsFiles(t, nil, nil)))
	secondGlobalsEnter(t, f, app, screen)
	f.live.advanceNotice(ui.NoticeReply1)
	missionSteps(f.live, 1)
	if got := f.live.world.ScriptGlobals(); !reflect.DeepEqual(got, secondMillWon) {
		t.Fatalf("the mill stood at %v before the loss, want %v", got, secondMillWon)
	}
	f.live.mission.outcome = sim.OutcomeLost
	menu := func(...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) { return ui.NoticeToMenu, "", nil }
	if dest, _, _ := f.continuity(10, f.live.mission.state, menu)(ui.NoticeExitMain); dest != ui.NoticeToMenu {
		t.Fatalf("the loss went to %v", dest)
	}
	if got := f.Town.modGlobals(); got != nil {
		t.Fatalf("a loss wrote the store %v", got)
	}
	f.live.mission.outcome = sim.OutcomeUndecided
	dest, line, open := f.continuity(10, f.live.mission.state, f.live.advanceNotice)(ui.NoticeRestart)
	if dest != ui.NoticeToMission || open == nil {
		t.Fatalf("restart: %v %s", dest, line)
	}
	if err := app.OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if got := f.live.world.ScriptGlobals(); !reflect.DeepEqual(got, secondMillInitials) {
		t.Fatalf("the restarted mill seated %v, want %v", got, secondMillInitials)
	}
}
