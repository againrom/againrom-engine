package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

const secondModMissions = `[[mission]]
key    = "detour"
number = 15
map    = "maps/own.alm"
title  = "detour.title"
after  = 10

[[mission]]
key       = "fires"
number    = 22
map       = "maps/own.alm"
title     = "fires.title"
briefing  = "fires.briefing"
after     = 20
map-point = { point = [300, 300], rect = [290, 290, 20, 20] }

[[mission]]
key    = "late"
number = 12
map    = "maps/own.alm"
after  = 50

[[mission]]
kind   = "campaign"
key    = "handed"
number = 33
map    = "maps/own.alm"
`

// ownMissionsFront is a front end on the install with a mod of missions of its
// own and a map text that changes one card, and the answer of its data. With
// handed the mod has a third mission, which an inn row hands out.
func ownMissionsFront(t *testing.T, handed bool) (*FrontEnd, error) {
	t.Helper()
	archives := secondGameRoot(t)
	address, _ := MissionMap(10)
	own, err := archives.Containers.ReadFile(address)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for name, body := range map[string]string{
		"mod.toml":                             "id = \"own\"\ntitle = \"Own\"\nversion = \"1.0\"\nauthor = \"a\"\ndescription = \"d\"\napplies-to = [\"rom2\"]\n",
		"data/missions.toml":                   secondModMissions,
		"data/towns.toml":                      "[[inn]]\ntopic = 33\nnpc = 22\nkind = 3\ntown = 2\nstages = [30]\n",
		"maps/own.alm":                         string(own),
		"text/en/strings.toml":                 "\"detour.title\" = \"Detour\"\n\"fires.title\" = \"Three Fires\"\n\"fires.briefing\" = \"Light the fires.\"\n",
		"files/ru/main/text/globalmap.txt":     "#title30\nOne card\n",
		"files/en/main/text/globalmap.txt":     "#title30\nOne card\n",
		"files/common/main/text/mission15.txt": "#briefing\r\nThe detour.\r\n",
	} {
		file := filepath.Join(root, "own", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := mod.Resolve(root, []string{"own"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(entries, BaseID(InspectInstall(os.Getenv("AGAINROM_ASSETS"))), nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewModFrontEnd(os.Getenv("AGAINROM_ASSETS"), res.Files)
	if err != nil {
		t.Fatal(err)
	}
	cleanupFrontAudio(t, f)
	f.MusicPlayer = &secondTestMusic{}
	witnessSeeds(f)
	f.SetDeterministicFrames(true)
	if err := f.SetMods(res.Rules, res.Set, false); err != nil {
		t.Fatal(err)
	}
	if !handed {
		res.Data.Towns = mod.TownData{}
		res.Data.Missions.Missions = res.Data.Missions.Missions[:3]
	}
	_, err = f.SetModData(res.Data)
	return f, err
}

// The rows of a mod open its missions on the installed second game: 10 leads
// through 15 to 20, the win of 20 opens the map with 22 at its point, the
// check says the same, and a save inside 15 is SAVX and goes on.
func TestReleaseSecondGamePlaysTheMissionsOfAMod(t *testing.T) {
	// The install's town text holds no talk of the handed-out mission; its
	// row is judged by the mission and refused for the talk alone.
	if _, err := ownMissionsFront(t, true); err == nil || !strings.Contains(err.Error(), "npc22talk33") {
		t.Fatalf("the inn row of the added mission: %v, want only its talk refused", err)
	}
	front := func() *FrontEnd {
		f, err := ownMissionsFront(t, false)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	// The editor reads the same campaign before it saves a mod of one row.
	if err := installedInspector(t).checkMissionRoute(mod.Mission{Kind: mod.MissionGuest, Number: 15, After: 10, MainParty: true}); err != nil {
		t.Fatalf("the editor refuses mission 15 after 10: %v", err)
	}
	f := front()
	for _, c := range []struct {
		n    int
		want string
	}{{10, "opens mission 15 at "}, {15, "opens mission 20 at "}, {20, "opens the world map: mission 22, town 2"},
		{12, "opens the world map: town 2, mission 60, town 3"}} {
		if line, err := f.AdvanceLine(c.n); err != nil || !strings.Contains(line, c.want) {
			t.Fatalf("the check of mission %d says %q (%v), want %q", c.n, line, err, c.want)
		}
	}

	f = front()
	app := f.App("second mod mission")
	app.Layout(1024, 768)
	if err := app.HeadlessActivate("new game"); err != nil {
		t.Fatal(err)
	}
	f.Town.second = secondCampaignAt(10, 10)
	f.Town.second.current = partyPlace{}
	open := func(n int) {
		t.Helper()
		if err := app.OpenMission(f.MissionOpener(n)); err != nil || f.liveMission != n {
			t.Fatalf("mission %d did not open: %v (live %d)", n, err, f.liveMission)
		}
	}
	win := func(n, want int) {
		t.Helper()
		m := f.live.mission
		next, line := f.finishWin(winInput{n: n, party: m.party, w: f.live.world, ids: m.ids, seam: true, won: true})
		if next != want {
			t.Fatalf("the win of mission %d opens %d (%q), want %d", n, next, line, want)
		}
	}
	open(10)
	win(10, 15)
	open(15)
	if !f.missionIdentity(15).guest {
		t.Fatal("mission 15 runs without its record")
	}
	var saved []byte
	if err := f.captureSave(captureCommitted, true, func(s Snapshot, label string) (err error) {
		saved, err = f.ExportCurrentSave(s, label)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if ext := saveExtOf(saved); ext != ".savx" {
		t.Fatalf("a save inside the mod's mission is %s, want .savx", ext)
	}
	loaded, _, err := f.RestoreOriginal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.OpenMission(loaded); err != nil || f.liveMission != 15 || !f.missionIdentity(15).guest {
		t.Fatalf("the save did not load into mission 15: %v (live %d)", err, f.liveMission)
	}
	win(15, 20)
	if f.Town.guest != nil {
		t.Fatal("the record of mission 15 outlived its win")
	}
	open(20)
	win(20, 0)
	if f.winRows(true).route(f, 20, 0) != winTown {
		t.Fatal("the win of mission 20 does not lead to the map")
	}
	releaseWorldAudio(f.runtimeAudio(), f.endLive())

	screen := f.TownScreen().(*townScreen)
	at := -1
	for i, m := range screen.WorldMapView().Missions {
		if m.Number == 22 && m.Enabled && m.Anchor.X == 300 && m.Anchor.Y == 300 {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("the map holds %+v, want mission 22 at its point", screen.WorldMapView().Missions)
	}
	words := func(f *FrontEnd, n int) (string, string) {
		return f.worldMapAssets().worldMapRecordText(&f.InstallResources, "1", n)
	}
	if name, text := words(f, 22); name != "Three Fires" || text != "Light the fires." {
		t.Fatalf("the card of mission 22 says %q, %q", name, text)
	}
	shipped := secondGameFront(t)
	// A whole copy of the install's map text changes nothing.
	installed, err := shipped.Archives.Containers.ReadFile("main/text/globalmap.txt")
	if err != nil {
		t.Fatal(err)
	}
	if whole, err := withTextSections(string(installed), string(installed)); err != nil || whole != string(installed) {
		t.Fatalf("a whole copy of the map text: %v, %d bytes, want the %d installed", err, len(whole), len(installed))
	}
	if name, _ := words(f, 30); name != "One card" {
		t.Fatalf("the changed card says %q", name)
	}
	for _, n := range []int{31, 40, 110} {
		name, text := words(f, n)
		if was, wasText := words(shipped, n); name != was || text != wasText || name == "" {
			t.Fatalf("the card of mission %d says %q, want %q as shipped", n, name, was)
		}
	}
	if err := secondMapTravel(app, screen, secondMission(22)); err != nil || f.liveMission != 22 || app.Screen() != ui.ScreenMap {
		t.Fatalf("the map did not open mission 22: %v (live %d)", err, f.liveMission)
	}
}
