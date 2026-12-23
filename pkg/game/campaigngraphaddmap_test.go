package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

const addMapRowHead = "[[mission]]\nkind = \"campaign\"\nkey     = \"detour\"\n"

// addMapCases are the entry forms of the Add map form and the rows each
// writes into the mod of graphEditableRows: where the map appears, who plays
// it, the mission row's tail and the towns file, if any.
var addMapCases = []struct {
	name, towns, tail string
	picks             []string
	number            int
	party             string
}{
	{name: "tavern visitor, whole party", picks: []string{"how", "0"}, number: 32,
		tail:  "number  = 32\nmap     = \"maps/detour.alm\"\nparty = \"main\"\n",
		towns: "[[tavern]]\ntown    = 1\nchapter = 30\nnpc     = 22\nmission = 32\n"},
	{name: "shop, one hero", picks: []string{"how", "0", "giver", "1", "whole", "1"}, number: 32, party: "hero",
		tail:  "number  = 32\nmap     = \"maps/detour.alm\"\nparty = \"hero\"\n",
		towns: "[[shop]]\ntown    = 1\nchapter = 30\nmission = 32\n"},
	{name: "school, one character", picks: []string{"how", "0", "giver", "2", "whole", "1", "member", "1"}, number: 32, party: "npc22",
		tail:  "number  = 32\nmap     = \"maps/detour.alm\"\nparty = \"npc22\"\n",
		towns: "[[school]]\ntown    = 1\nchapter = 30\nmission = 32\n"},
	{name: "after a mission, whole party", picks: []string{"how", "1", "after", "10"}, number: 11,
		tail: "number  = 11\nmap     = \"maps/detour.alm\"\nAutoGetMission = 20\nparty = \"main\"\n"},
	{name: "after a mission, one hero", picks: []string{"how", "1", "after", "10", "whole", "1"}, number: 11, party: "hero",
		tail: "number  = 11\nmap     = \"maps/detour.alm\"\nAutoGetMission = 20\nparty = \"hero\"\n"},
	{name: "after a mission, one character", picks: []string{"how", "1", "after", "10", "whole", "1", "member", "1"}, number: 11, party: "npc22",
		tail: "number  = 11\nmap     = \"maps/detour.alm\"\nAutoGetMission = 20\nparty = \"npc22\"\n"},
	{name: "shop of the second town, whole party", picks: []string{"how", "0", "town", "40", "giver", "1"}, number: 42,
		tail:  "number  = 42\nmap     = \"maps/detour.alm\"\nparty = \"main\"\n",
		towns: "[[shop]]\ntown    = 1\nchapter = 40\nmission = 42\n"},
}

// The form writes the mission row and, from a town, the offer row as one
// workspace step: the graph shows the new mission, Undo takes both rows out
// and Redo puts both back, and nothing is written before the save.
func TestCampaignGraphAddMapWritesBothRowsInOneStep(t *testing.T) {
	for _, c := range addMapCases {
		t.Run(c.name, func(t *testing.T) {
			_, e, s, dir := graphEditFixture(t, "english")
			files := tree(t, dir)
			before, steps, page := workspaceBytes(s.workspace), len(s.undoWorkspace), graphLines(s.CampaignGraph())
			if err := graphAddMap(t, s, e, append([]string{"map", "maps/detour.alm"}, c.picks...)...); err != nil {
				t.Fatal(err)
			}
			after := workspaceBytes(s.workspace)
			if bytes.Equal(before, after) || len(s.undoWorkspace) != steps+1 {
				t.Fatalf("the form is not one workspace step (%d to %d)", steps, len(s.undoWorkspace))
			}
			d := s.workspace.Project
			src, err := mod.WriteMissions(d.Source, d.Original, d.Missions)
			if err != nil {
				t.Fatal(err)
			}
			head := graphEditableRows
			if strings.HasPrefix(c.tail, "number  = 11") {
				head += "AutoGetMission = 11\n"
			}
			if want := head + addMapRowHead + c.tail; string(src) != want {
				t.Fatalf("mission rows:\n%s\nwant:\n%s", src, want)
			}
			towns, _, err := d.townsDraft()
			if err != nil || string(towns) != c.towns {
				t.Fatalf("offer rows:\n%s\nwant:\n%s\n%v", towns, c.towns, err)
			}
			drawn := graphLines(s.CampaignGraph())
			if !slices.ContainsFunc(drawn, func(l string) bool { return strings.Contains(l, "mission "+strconv.Itoa(c.number)) }) || slices.Equal(page, drawn) {
				t.Fatalf("the graph did not redraw with mission %d: %v", c.number, drawn)
			}
			if got := e.ObjectFields(); slices.ContainsFunc(got, func(f ui.InspectionField) bool { return f.Key == ui.GraphAddOK }) {
				t.Fatal("OK left the form open")
			}
			if err := e.Key("undo"); err != nil || !bytes.Equal(workspaceBytes(s.workspace), before) {
				t.Fatalf("one Undo did not take both rows out: %v", err)
			}
			if !slices.Equal(page, graphLines(s.CampaignGraph())) {
				t.Fatal("Undo did not restore the graph")
			}
			if err := e.Key("redo"); err != nil || !bytes.Equal(workspaceBytes(s.workspace), after) {
				t.Fatalf("redo: %v", err)
			}
			if !reflect.DeepEqual(files, tree(t, dir)) {
				t.Fatal("the form wrote files before the save")
			}
		})
	}
}

// A map a mission uses is marked in the list with its roles; a refused pick
// or a map the mod does not hold writes nothing and takes no history step.
func TestCampaignGraphAddMapListsMapsAndRefusesBadPicks(t *testing.T) {
	_, e, s, dir := graphEditFixture(t, "english")
	graphAction(t, e, "graph.add")
	var names []string
	for _, f := range e.ObjectFields() {
		if f.Key == "map" {
			for _, c := range f.Choices {
				names = append(names, c.Label)
			}
		}
	}
	if !slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(n, "first.alm (") }) || !slices.Contains(names, "detour.alm") {
		t.Fatalf("maps listed: %q", names)
	}
	before, steps, files := workspaceBytes(s.workspace), len(s.undoWorkspace), tree(t, dir)
	if err := graphField(t, e, "giver", "9"); err == nil || !strings.Contains(err.Error(), "no such entry") {
		t.Fatalf("pick past the list: %v", err)
	}
	if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		return s.addMapRows(w, addMapForm{path: "maps/none.alm", afterMission: true, after: 10})
	}); err == nil {
		t.Fatal("a map the mod does not hold was placed")
	}
	if !bytes.Equal(before, workspaceBytes(s.workspace)) || steps != len(s.undoWorkspace) || !reflect.DeepEqual(files, tree(t, dir)) {
		t.Fatal("a refusal changed the draft, the history or the files")
	}
	graphAction(t, e, ui.GraphAddCancel)
	if !bytes.Equal(before, workspaceBytes(s.workspace)) || s.addMap != nil {
		t.Fatal("Cancel wrote or kept the form")
	}
}

// addMapMod saves the mod the form made for picks and launches it over the
// game's own fixture campaign, whose mission 20 opens the town of chapter 30.
func addMapMod(t *testing.T, picks []string) (*FrontEnd, int) {
	t.Helper()
	_, e, s, dir := graphEditFixture(t, "english")
	if err := graphAddMap(t, s, e, append([]string{"map", "maps/detour.alm"}, picks...)...); err != nil {
		t.Fatal(err)
	}
	if err := e.Key("saveas"); err != nil {
		t.Fatal(err)
	}
	f := winRouteFirstFront(t, mod.MissionData{})
	f.Archives.Containers = missionArchive(t, 10, 20, 30)
	f.Tiles = &terrain.Tileset{}
	res, err := launchMods(t, f, dir)
	if err != nil {
		t.Fatal(err)
	}
	f.Town = NewTown(f.Campaign.Value())
	for _, m := range res.Missions.Missions {
		if m.Key == "detour" {
			return f, m.Number
		}
	}
	t.Fatal("the saved mod holds no row of the added map")
	return nil, 0
}

// checkAddedParty is the party the form named, as the game opened it.
func checkAddedParty(t *testing.T, f *FrontEnd, n int, party string, whole int) {
	t.Helper()
	switch party {
	case "":
		if len(f.liveParty) != whole || f.missionIdentity(n).guest {
			t.Fatalf("whole party: %d members, guest %v, want %d", len(f.liveParty), f.missionIdentity(n).guest, whole)
		}
	case "hero":
		if len(f.liveParty) != 1 || f.liveParty[0].CompanionNPC != 0 {
			t.Fatalf("one hero: %d members, companion %d", len(f.liveParty), f.liveParty[0].CompanionNPC)
		}
	case "npc22":
		if len(f.liveParty) != 1 || f.liveParty[0].CompanionNPC != 22 || !f.missionIdentity(n).guest {
			t.Fatalf("one character: %d members, companion %d", len(f.liveParty), f.liveParty[0].CompanionNPC)
		}
	}
}

// What the form wrote from a town, the game offers there: the building
// hands the mission out in its chapter, the named party plays it, and its win
// brings the heroes back to the same town.
func TestCampaignGraphAddMapFromATownIsOfferedAndPlayed(t *testing.T) {
	for _, c := range addMapCases[:3] {
		t.Run(c.name, func(t *testing.T) {
			f, n := addMapMod(t, c.picks)
			if n != c.number {
				t.Fatalf("mission %d, want %d", n, c.number)
			}
			openMissionFlow(t, f, 10)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			winMissionFlow(t, f, 0)
			chapter := 30
			if !f.Town.Open() || f.Town.Chapter() != chapter {
				t.Fatalf("town %+v", f.Town)
			}
			took := false
			for _, building := range []TownBuilding{TownTavern, TownShop, TownSchool} {
				for _, offer := range f.Town.Offers(building) {
					if offer.Mission == n {
						if got, ok := f.Town.Take(building, offer.Index); !ok || got != n {
							t.Fatalf("the offer of mission %d was refused", n)
						}
						took = true
					}
				}
			}
			if !took {
				t.Fatalf("no building offers mission %d at chapter %d", n, chapter)
			}
			openMissionFlow(t, f, n)
			// The town of chapter 30 has taken the companion into the party.
			checkAddedParty(t, f, n, c.party, 2)
			winMissionFlow(t, f, 0)
			if !f.Town.Open() || f.Town.Chapter() != chapter || !f.Town.Done(n) {
				t.Fatalf("the win left the town %+v", f.Town)
			}
		})
	}
}

// linkedWin is how the win of an added mission played: the route record and
// the town it left.
type linkedWin struct {
	townAfter bool
	after     int
	next      int
	open      bool
	chapter   int
	offered   int
	offers    string
}

// linkedMissionWin loads a mod whose mission 10 links to the added mission n,
// with towns as the mod's towns file when it is not empty, plays 10 and then
// n, and reports the win of n.
func linkedMissionWin(t *testing.T, n int, towns string) linkedWin {
	t.Helper()
	missions := fmt.Sprintf("[[mission]]\nkind = \"campaign\"\nkey = \"first\"\nnumber = 10\nAutoGetMission = %d\n"+
		"[[mission]]\nkind = \"campaign\"\nkey = \"detour\"\nnumber = %d\nmap = \"maps/detour.alm\"\n", n, n)
	script := "def init(game, settings):\n    game.data.add(\"data/missions.toml\")\n"
	files := map[string][]byte{
		"mod.toml":           []byte(editorModManifest),
		"data/missions.toml": []byte(missions),
		"maps/detour.alm":    synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "detour"}),
	}
	if towns != "" {
		script += "    game.data.add(\"data/towns.toml\")\n"
		files["data/towns.toml"] = []byte(towns)
	}
	files["main.star"] = []byte(script)
	dir := filepath.Join(t.TempDir(), "ambush")
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := winRouteFirstFront(t, mod.MissionData{})
	f.Archives.Containers = missionArchive(t, 10, 20, 30)
	f.Tiles = &terrain.Tileset{}
	if _, err := launchMods(t, f, dir); err != nil {
		t.Fatalf("the mod did not load: %v", err)
	}
	f.Town = NewTown(f.Campaign.Value())
	c := f.Campaign.Value()
	o := linkedWin{townAfter: c.TownAfter[n], after: c.after(n, 10, false).record}
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, n)
	openMissionFlow(t, f, n)
	ms := f.live.mission.state
	o.next, _ = f.FinishMissionWithRoster(f.liveMission, ms.Party, ms.World, ms.Start.IDs, ms.Start.Roster)
	o.open, o.chapter, o.offered = f.Town.Open(), f.Town.Chapter(), f.Offered
	for _, b := range []TownBuilding{TownTavern, TownShop, TownSchool} {
		for _, offer := range f.Town.Offers(b) {
			o.offers += fmt.Sprintf("%d:%d ", b, offer.Mission)
		}
	}
	return o
}

// A mission another mission's link reaches plays as it does without a town
// row: a town row that also names it hands nothing over, and its win keeps the
// ordinary route into the town of the main mission it follows.
func TestCampaignGraphAddMapLinkedMissionPlaysAsWithoutATownRow(t *testing.T) {
	for _, n := range []int{11, 32} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			plain := linkedMissionWin(t, n, "")
			handed := linkedMissionWin(t, n, fmt.Sprintf("[[shop]]\ntown = 1\nchapter = 30\nmission = %d\n", n))
			if !plain.townAfter || !plain.open || plain.chapter != 20 {
				t.Fatalf("the linked mission without a town row: %+v", plain)
			}
			if plain != handed {
				t.Errorf("the town row changed how the linked mission plays:\nwithout %+v\nwith    %+v", plain, handed)
			}
		})
	}
}

// Add map from a town and then a link from mission 10 into the new mission:
// the editor saves the mod and the game plays the mission as a linked one, so
// its win opens the town of the next main mission, not the town it is offered in.
func TestCampaignGraphAddMapTownThenLinkPlaysAsLinked(t *testing.T) {
	_, e, s, dir := graphEditFixture(t, "english")
	if err := graphAddMap(t, s, e, "map", "maps/detour.alm", "how", "0", "giver", "1"); err != nil {
		t.Fatal(err)
	}
	clickGraphMission(t, e, 10)
	if err := graphField(t, e, "AutoGetMission", "32"); err != nil {
		t.Fatal(err)
	}
	if err := e.Key("saveas"); err != nil {
		t.Fatal(err)
	}
	f := winRouteFirstFront(t, mod.MissionData{})
	f.Archives.Containers = missionArchive(t, 10, 20, 30)
	f.Tiles = &terrain.Tileset{}
	if _, err := launchMods(t, f, dir); err != nil {
		t.Fatal(err)
	}
	f.Town = NewTown(f.Campaign.Value())
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 32)
	openMissionFlow(t, f, 32)
	ms := f.live.mission.state
	f.FinishMissionWithRoster(f.liveMission, ms.Party, ms.World, ms.Start.IDs, ms.Start.Roster)
	if !f.Town.Open() || f.Town.Chapter() != 20 {
		t.Errorf("the win of the linked mission left town open %v, chapter %d; want the town of chapter 20", f.Town.Open(), f.Town.Chapter())
	}
}

// After a mission lists the missions a new mission can follow: a mission only
// a town hands out is left out, and is listed again once a link reaches it.
func TestCampaignGraphAddMapAfterListsOnlyAcceptedAnchors(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "english")
	if err := graphAddMap(t, s, e, "map", "maps/detour.alm", "how", "0", "giver", "1"); err != nil {
		t.Fatal(err)
	}
	l, err := s.addMapLists(s.workspace, nil)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(l.anchors, 32) || !slices.Contains(l.anchors, 10) {
		t.Fatalf("anchors %v: want 10 listed and the handed-out 32 left out", l.anchors)
	}
	clickGraphMission(t, e, 10)
	if err := graphField(t, e, "AutoGetMission", "32"); err != nil {
		t.Fatal(err)
	}
	if l, err = s.addMapLists(s.workspace, nil); err != nil || !slices.Contains(l.anchors, 32) {
		t.Fatalf("anchors %v after a link into 32 (%v): want 32 listed", l.anchors, err)
	}
	if err := graphAddMap(t, s, e, "map", "maps/detour.alm", "how", "1", "after", "32"); err != nil {
		t.Fatalf("the linked mission was refused as an anchor: %v", err)
	}
	// A link into a number at or below the main mission is the reader's refusal.
	added := "campaign." + strconv.Itoa(s.workspace.Project.Missions[len(s.workspace.Project.Missions)-1].Number)
	if _, err := s.SetWorkspaceField(added, "number", "5"); err == nil || !strings.Contains(err.Error(), "current main mission 10") {
		t.Fatalf("number 5 behind a link: %v", err)
	}
}

// What the form wrote after a mission, the game plays next: the win of that
// mission opens the new one at once, with no town between, the named party
// plays it, and its win leads on to the mission that followed.
func TestCampaignGraphAddMapAfterAMissionFollowsAtOnce(t *testing.T) {
	for _, c := range addMapCases[3:6] {
		t.Run(c.name, func(t *testing.T) {
			f, n := addMapMod(t, c.picks)
			openMissionFlow(t, f, 10)
			winMissionFlow(t, f, n)
			if f.Town.Open() {
				t.Fatal("the heroes went through a town")
			}
			openMissionFlow(t, f, n)
			checkAddedParty(t, f, n, c.party, 1)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			winMissionFlow(t, f, 0)
			if !f.Town.Open() || !f.Town.Done(n) {
				t.Fatalf("the chain did not end in the town %+v", f.Town)
			}
		})
	}
}
