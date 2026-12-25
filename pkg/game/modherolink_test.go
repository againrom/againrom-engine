package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// heroLinkFork is the hero-link fixture's AutoGetMission list after 12.
const heroLinkFork = `AutoGetMission = [
  { mission = 13, class = "fighter" },
  { mission = 14, class = "mage" },
]`

// heroLinkMod is the hero-link fixture with a map for each mission, its fork
// replaced by fork, read through the mod loader on the first game.
func heroLinkMod(t *testing.T, fork string) (mod.MissionData, error) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "hero-link")
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "hero-link"))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "maps"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"road", "fork", "fighter_way", "mage_way"} {
		if err := os.WriteFile(filepath.Join(root, "maps", key+".alm"), synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: key}), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(root, filepath.FromSlash(mod.MissionsFile))
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), heroLinkFork) {
		t.Fatal("the fixture holds no fork")
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(src), heroLinkFork, fork, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := mod.Resolve(dir, []string{"hero-link"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(entries, "rom1-en", nil, modrt.Options{})
	if err != nil {
		return mod.MissionData{}, err
	}
	return res.Missions, nil
}

// heroLinkFront is a first-game front with missions 10, 20 and 30 installed
// and the hero-link missions d.
func heroLinkFront(t *testing.T, d mod.MissionData) (*FrontEnd, error) {
	t.Helper()
	f := winRouteFirstFront(t, mod.MissionData{})
	f.Archives.Containers = missionArchive(t, 10, 20, 30)
	f.Tiles = &terrain.Tileset{}
	f.Table.Mods.Set = mod.Set{Base: "rom1-en", Mods: []mod.SetEntry{{ID: "hero-link", Version: "1.0.0", Digest: "synthetic"}}}
	_, err := f.SetModMissions(d)
	return f, err
}

// The list reads as one variant a class, each hero's mission chosen by it; a
// default takes the heroes no other variant admits. Two variants that admit
// one hero, a hero left with no variant, a bad word and a variant the chain
// checks refuse are refused with the file and line; the writer keeps the
// list.
func TestAutoGetMissionListLoadsByHeroAndRefuses(t *testing.T) {
	d, err := heroLinkMod(t, heroLinkFork)
	if err != nil {
		t.Fatal(err)
	}
	fork, ok := d.CampaignMission(12)
	if !ok || fork.AutoGetMission != nil || len(fork.Links) != 2 || fork.AutoLine != 21 {
		t.Fatalf("fork = %+v", fork)
	}
	for k, want := range map[herokind.Kind]int{herokind.MaleFighter: 13, herokind.FemaleFighter: 13, herokind.MaleMage: 14, herokind.FemaleMage: 14} {
		if got, ok := fork.LinkFor(k); !ok || got != want {
			t.Fatalf("a %v opens %d %t, want %d", k, got, ok, want)
		}
	}
	if _, err := heroLinkFront(t, d); err != nil {
		t.Fatal(err)
	}
	out, err := mod.WriteMissions(nil, nil, []mod.Mission{fork})
	if err != nil || !strings.Contains(string(out), `AutoGetMission = [{ mission = 13, class = "fighter" }, { mission = 14, class = "mage" }]`) {
		t.Fatalf("written %s: %v", out, err)
	}
	def, err := heroLinkMod(t, `AutoGetMission = [{ mission = 13, sex = "female", class = "mage" }, { mission = 14 }]`)
	if err != nil {
		t.Fatal(err)
	}
	fork, _ = def.CampaignMission(12)
	for k, want := range map[herokind.Kind]int{herokind.MaleFighter: 14, herokind.FemaleFighter: 14, herokind.MaleMage: 14, herokind.FemaleMage: 13} {
		if got, _ := fork.LinkFor(k); got != want {
			t.Fatalf("with a default a %v opens %d, want %d", k, got, want)
		}
	}
	for _, c := range []struct{ fork, want string }{
		{`AutoGetMission = [{ mission = 13, class = "fighter" }, { mission = 14, sex = "female" }]`, "variants 1 and 2 both admit a female fighter"},
		{`AutoGetMission = [{ mission = 13, class = "fighter" }]`, "leaves a mage with no variant"},
		{`AutoGetMission = [{ mission = 13 }, { mission = 14 }]`, "variants 1 and 2 both admit every hero"},
		{`AutoGetMission = [{ mission = 13, class = "rogue" }, { mission = 14 }]`, `variant 1: class "rogue"`},
		{`AutoGetMission = [{ class = "fighter" }, { mission = 14 }]`, "variant 1 must be { mission = n }"},
		{`AutoGetMission = []`, "empty list"},
	} {
		_, err := heroLinkMod(t, c.fork)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "missions.toml") || !strings.Contains(err.Error(), "21") {
			t.Fatalf("%s: %v, want %q at line 21", c.fork, err, c.want)
		}
	}
	for _, c := range []struct{ fork, want string }{
		{`AutoGetMission = [{ mission = 13, class = "fighter" }, { mission = 15, class = "mage" }]`, "missions.toml:21: AutoGetMission names unknown mission 15"},
		{`AutoGetMission = [{ mission = 13, class = "fighter" }, { mission = 11, class = "mage" }]`, "missions.toml:7: AutoGetMission cycle from mission 10 through mission 11"},
		// A guest row after a main mission whose list links its win plays
		// for no hero, as after a number.
		{heroLinkFork + "\n\n[[mission]]\nkind = \"campaign\"\nkey = \"main_fork\"\nnumber = 20\n" +
			"AutoGetMission = [{ mission = 30, class = \"fighter\" }, { mission = 30, class = \"mage\" }]\n\n" +
			"[[mission]]\nkey = \"guest\"\nnumber = 25\nmap = \"maps/road.alm\"\nafter = 20\n",
			"mission 20 is followed by mission 30 for a male fighter, not by a town"},
	} {
		d, err := heroLinkMod(t, c.fork)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := heroLinkFront(t, d); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v, want %q", c.fork, err, c.want)
		}
	}
	// The mission form makes the number a list, one row a variant.
	_, e, ed, _ := graphEditFixture(t, "english")
	clickGraphMission(t, e, 10)
	if err := graphField(t, e, "AutoGetMission", "20"); err != nil {
		t.Fatal(err)
	}
	graphAction(t, e, "links.0.add")
	if err := graphField(t, e, "links.1.mission", "30"); err != nil {
		t.Fatal(err)
	}
	if err := graphField(t, e, "links.1.sex", "2"); err == nil {
		t.Fatal("a list that leaves a male mage with no variant was admitted")
	}
	row := ed.workspace.Project.Missions[0]
	if want := []mod.AutoLink{{Mission: 20, Class: herokind.Fighter}, {Mission: 30, Class: herokind.Mage}}; row.AutoGetMission != nil || !slices.Equal(row.Links, want) {
		t.Fatalf("form row %+v %v, want %v", row.Links, row.AutoGetMission, want)
	}
	for _, key := range []string{"links.0.mission", "links.0.class", "links.0.sex", "links.1.mission", "links.1.remove", "links.0.add"} {
		if !slices.ContainsFunc(e.ObjectFields(), func(f ui.InspectionField) bool { return f.Key == key && f.Meaning != "" }) {
			t.Fatalf("form has no %s with help", key)
		}
	}
}

// A fighter's win of 12 opens 13 and a mage's 14, through 10 and 11 with no
// town between. A SAVE in 12 names the hero's mission as AutoGetMission and a
// LOAD of it opens that mission; a SAVE in 13 or 14 loads the same mission,
// whose win leads on to 20.
func TestAutoGetMissionListOpensTheStartingHerosMission(t *testing.T) {
	d, err := heroLinkMod(t, heroLinkFork)
	if err != nil {
		t.Fatal(err)
	}
	// A LOAD reads the hero's class and sex from his Humans row: a fighter's
	// type id and no mana, or a female mage's.
	front := func(mage bool) *FrontEnd {
		f, err := heroLinkFront(t, d)
		if err != nil {
			t.Fatal(err)
		}
		row := f.Table.Humans.(dbCollection)[28].params
		if mage {
			row[0x12] = 1
		} else {
			row[5], row[0x10] = 0, 22
		}
		return f
	}
	for _, c := range []struct {
		mage   bool
		figure data.FigureDir
		want   int
	}{{false, data.FigureDirManFighter, 13}, {true, data.FigureDirWomanMage, 14}} {
		f := front(c.mage)
		in := f.townInstall()
		hero, ok := in.character(mapload.CharacterSpec{Row: 28, Cells: map[int]string{0: "Wood Staff"}}, "Leader", nil)
		if !ok {
			t.Fatal("hero definition was refused")
		}
		hero.ID, hero.StartingHero, hero.PlayerCharacter, hero.Mage, hero.FigureDir = "hero", true, true, c.mage, string(c.figure)
		newGame, err := f.prepareNewGameWith(10, 0, []mapload.PartyMember{hero})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, _, _, _, _, _, _, _, err := newGame(); err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{11, 12} {
			winMissionFlow(t, f, n)
			openMissionFlow(t, f, n)
		}
		inTwelve := missionFlowSave(t, f, uint32(c.want))
		winMissionFlow(t, f, c.want)
		openMissionFlow(t, f, c.want)
		g := front(c.mage)
		open, town, err := g.RestoreOriginal(inTwelve)
		if err != nil || town {
			t.Fatalf("LOAD in 12: %t %v", town, err)
		}
		if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
			t.Fatal(err)
		}
		winMissionFlow(t, g, c.want)
		openMissionFlow(t, g, c.want)
		inBranch := missionFlowSave(t, g, 20)
		h := front(c.mage)
		open, town, err = h.RestoreOriginal(inBranch)
		if err != nil || town {
			t.Fatalf("LOAD in %d: %t %v", c.want, town, err)
		}
		if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
			t.Fatal(err)
		}
		if h.liveMission != c.want {
			t.Fatalf("LOAD in %d plays %d", c.want, h.liveMission)
		}
		winMissionFlow(t, h, 20)
	}
}

// A mage whose first mission already forks by class plays the mage's road: the
// win of 10, with no party carried yet, opens his mission, and the save a
// worker writes in 10 and in 12 names his next one, as the save of the frame
// thread does.
func TestAMageKeepsHisRoadFromTheFirstMission(t *testing.T) {
	d, err := heroLinkMod(t, heroLinkFork)
	if err != nil {
		t.Fatal(err)
	}
	d.Missions[0].AutoGetMission = nil
	d.Missions[0].Links = []mod.AutoLink{{Mission: 11, Class: herokind.Fighter}, {Mission: 12, Class: herokind.Mage}}
	f, err := heroLinkFront(t, d)
	if err != nil {
		t.Fatal(err)
	}
	f.Table.Humans.(dbCollection)[28].params[0x12] = 1
	hero, ok := f.townInstall().character(mapload.CharacterSpec{Row: 28, Cells: map[int]string{0: "Wood Staff"}}, "Leader", nil)
	if !ok {
		t.Fatal("hero definition was refused")
	}
	hero.ID, hero.StartingHero, hero.PlayerCharacter, hero.Mage, hero.FigureDir = "hero", true, true, true, string(data.FigureDirWomanMage)
	newGame, err := f.prepareNewGameWith(10, 0, []mapload.PartyMember{hero})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := newGame(); err != nil {
		t.Fatal(err)
	}
	if len(f.Carried) != 0 {
		t.Fatalf("a new game carries %d members before its first win", len(f.Carried))
	}
	saves := func(want uint32) {
		t.Helper()
		missionFlowSave(t, f, want)
		s, label, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		if got := autoGetCampaign(t, asyncExport(t, f, s, label)).AutoGetMission; got != want {
			t.Fatalf("the worker's save in %d names %d, want %d", f.liveMission, got, want)
		}
	}
	saves(12)
	winMissionFlow(t, f, 12)
	openMissionFlow(t, f, 12)
	saves(14)
}
