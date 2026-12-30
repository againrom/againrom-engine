package game

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func numberedMapDraft(t *testing.T) *mapInspectionEdits {
	t.Helper()
	f, _ := graphFixture(t)
	x := f.x
	x.table = speakerTable(t)
	x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return testPlayRegistry(), nil })
	x.mod = &editorMod{id: "route", base: "rom1-en", flow: x.installFlow(), loaded: &modrt.Result{}, checks: &modMapChecks{}}
	w := &editorWorkspaceState{Package: editorPackageSpec{ID: x.mod.id}, Project: &editorModDocument{Selected: -1,
		Files: map[string][]byte{"11.almx": graphExtendedMap(t), "12.almx": graphExtendedMap(t)}}}
	s := &mapInspectionEdits{inspector: x, workspace: w, workspaceImage: workspaceBytes(w)}
	err := s.addMapRows(w, addMapForm{path: "11.almx", afterMission: true, after: 20})
	if err != nil {
		t.Fatal(err)
	}
	w.Project.Selected = s.addedRow(w, 21)
	w.Package = modPackageSpec(w.Project.Missions[w.Project.Selected], w.Package)
	s.workspaceImage = workspaceBytes(w)
	return s
}

func TestGraphDraftPlaceAndNumberedMaps(t *testing.T) {
	s := numberedMapDraft(t)
	before := workspaceBytes(s.workspace)
	if _, err := s.SetWorkspaceField("campaign.21", "place", "10"); err != nil {
		t.Fatal(err)
	}
	check := func(route ...int) {
		t.Helper()
		flow, err := s.missionDraft(s.workspace)
		if err != nil {
			t.Fatal(err)
		}
		for i, from := range route[:len(route)-1] {
			if flow.campaign.Auto[from] != route[i+1] {
				t.Fatalf("want route %v, got %v", route, flow.campaign.Auto)
			}
		}
	}
	check(10, 11, 20, 0)
	after := workspaceBytes(s.workspace)
	if _, err := s.Undo(); err != nil || !bytes.Equal(workspaceBytes(s.workspace), before) {
		t.Fatalf("undo: %v", err)
	}
	if _, err := s.Redo(); err != nil || !bytes.Equal(workspaceBytes(s.workspace), after) {
		t.Fatalf("redo: %v", err)
	}
	if _, err := s.setAddMapField(ui.GraphAddOpen, "12.almx"); err != nil || s.addMap.after != 11 {
		t.Fatalf("add 12 after 11: %+v / %v", s.addMap, err)
	}
	if _, err := s.setAddMapField(ui.GraphAddOK, ""); err != nil {
		t.Fatal(err)
	}
	check(10, 11, 12, 20, 0)
	flow, err := s.missionDraft(s.workspace)
	if err != nil {
		t.Fatal(err)
	}
	playNumberedMaps(t, flow.missions)
	before = workspaceBytes(s.workspace)
	if _, err := s.SetWorkspaceField("campaign.11", "place", "12"); err == nil || !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatalf("move behind own successor: %v", err)
	}
}

func TestGraphDraftBuildingAndOfferPlaces(t *testing.T) {
	s := numberedMapDraft(t)
	choices, err := s.missionPlaces(21)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(choices, func(p missionPlaceChoice) bool { return p.form.chapter == 40 && p.form.table == town.ShopTable })
	if at < 0 {
		t.Fatal("missing shop")
	}
	if _, err := s.SetWorkspaceField("campaign.21", "place", strconv.Itoa(choices[at].value)); err != nil {
		t.Fatal(err)
	}
	if s.addedRow(s.workspace, 42) < 0 || s.workspace.Project.Towns[0].Row.Topic != 42 {
		t.Fatal("shop did not hand out 42")
	}
	r := town.ChapterOffer(1, 30, 0, 40)
	r.Place = town.PlaceShop
	s.workspace.Project.Towns = append(s.workspace.Project.Towns, mod.OfferRecordOf(town.ShopTable, r, false))
	s.workspaceImage = workspaceBytes(s.workspace)
	if _, err := s.SetWorkspaceField("campaign.42", "place", rowPick(town.ShopTable.Key(r))); err != nil {
		t.Fatal(err)
	}
	i := s.addedRow(s.workspace, 32)
	if i < 0 || s.workspace.Project.Missions[i].AutoGetMission == nil || *s.workspace.Project.Missions[i].AutoGetMission != 40 ||
		len(s.workspace.Project.Towns) != 1 || s.workspace.Project.Towns[0].Row.Topic != 32 {
		t.Fatal("offer did not lead to 32 then 40")
	}
}

func TestGraphDraftMissionsPageEditsLinks(t *testing.T) {
	for _, field := range []string{"number", "remove"} {
		t.Run(field, func(t *testing.T) {
			s := numberedMapDraft(t)
			w := cloneWorkspace(s.workspace)
			var err error
			want := 22
			if field == "number" {
				err = s.editPackageField(w, field, "22")
			} else {
				err = s.editModControl(w, field, "confirmed")
				want = 0
			}
			if err != nil {
				t.Fatal(err)
			}
			s.syncModDocument(w, w.Pages, w.Variables, false)
			flow, err := s.missionDraft(w)
			if err != nil || flow.campaign.Auto[20] != want || s.addedRow(w, 21) >= 0 {
				t.Fatalf("%s left a broken route: %v / %v", field, flow, err)
			}
		})
	}
}

func TestGraphDraftMoveLooseGuest(t *testing.T) {
	s := numberedMapDraft(t)
	w := s.workspace
	w.Project.Missions, w.Project.Selected = nil, -1
	if _, err := s.SetWorkspaceField("package", "makemission", "11.almx"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("campaign.21", "place", "10"); err != nil {
		t.Fatal(err)
	}
	i := s.addedRow(s.workspace, 11)
	if i < 0 {
		t.Fatal("11.almx did not move to 11")
	}
	m := s.workspace.Project.Missions[i]
	if !m.Campaign() || !m.MainParty || len(m.Party) != 0 {
		t.Fatalf("moved guest: %+v", m)
	}
}

func TestGraphDraftRemoveKeepsMissionText(t *testing.T) {
	s := numberedMapDraft(t)
	names := []string{"files/en/main/text/battle/m21/briefmap.txt", "files/common/main/text/mission21.txt"}
	for _, name := range names {
		s.workspace.Project.Files[name] = []byte(name)
	}
	if _, err := s.SetWorkspaceField("campaign.21", "remove", "confirmed"); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if string(s.workspace.Project.Files[name]) != name {
			t.Fatal(name)
		}
	}
}

func TestGraphDraftScenarioAndScriptTargets(t *testing.T) {
	for _, tc := range []struct {
		file, source string
		want         bool
	}{
		{"route.json", `{"version":2,"stage":"mission","Mission":21,"steps":[{"command":"wait_ticks","ticks":1}]}`, true},
		{"route.json", `{"version":1,"steps":[{"command":"activate","Target":"mission 21"}]}`, true},
		{"route.json", `{"version":1,"steps":[{"command":"capture","name":"Mission 21"}]}`, false},
		{"route.json", `{"version":7,"steps":[{"command":"assert_state","state":{"MISSION":21}}]}`, true},
		{"route.json", `{"version":4,"window":{"w":1280,"h":720},"steps":[{"command":"pointer","action":"press","At":{"WORLD_MAP_MISSION":21}}]}`, true},
		{"route.json", `{"version":1,"steps":[{"command":"load","target":"Mission 21"}]}`, false},
		{"main.star", "# Mission 21\ndef init(game, settings):\n    pass\n", false},
		{"main.star", "name = 'Mission 21' # mission = 21", false},
		{"main.star", "mission = 21 # mission = 22", true},
	} {
		if strings.HasSuffix(tc.file, ".json") {
			if _, err := decodeHeadlessScenario([]byte(tc.source)); err != nil {
				t.Fatal(err)
			}
		}
		file := referenceFile{rel: tc.file, data: []byte(tc.source)}
		if got, err := file.namesMission(21); err != nil || got != tc.want {
			t.Errorf("%s %q: got %t", tc.file, tc.source, got)
		}
	}
}

func TestGraphDraftTownsPageKeepsWrittenTalk(t *testing.T) {
	s := numberedMapDraft(t)
	w := cloneWorkspace(s.workspace)
	before := town.ChapterOffer(1, 30, 22, 0)
	w.Project.Towns = []mod.OfferRecord{mod.OfferRecordOf(town.TavernTable, before, false)}
	old, _, _ := s.talkAddress(before)
	after := town.ChapterOffer(1, 30, 22, 31)
	next, _, _ := s.talkAddress(after)
	body := "<part=1 npc=22>\r\nHello.\r\n<part=2 npc=22>\r\nGoodbye.\r\n"
	w.Project.Files["files/common/"+old] = []byte(body)
	key := town.TavernTable.Key(before)
	if err := townsStep(s, w, townsOfferName(key)+"mission", "31"); err != nil {
		t.Fatal(err)
	}
	if w.Project.Files["files/common/"+old] != nil || string(w.Project.Files["files/common/"+next]) != body {
		t.Fatal("changing the offer lost its dialogue")
	}
	if err := townsStep(s, w, townsOfferName(key)+"drop", ""); err != nil || string(w.Project.Files["files/common/"+next]) != body {
		t.Fatalf("dropping the offer lost its dialogue: %v", err)
	}
}

func TestGraphDraftOfferText(t *testing.T) {
	for _, table := range []town.OfferTable{town.TavernTable, town.ShopTable, town.SchoolTable} {
		t.Run(string(table), func(t *testing.T) {
			s := numberedMapDraft(t)
			r := town.ChapterOffer(1, 30, 22, 32)
			r.Place = table.Place()
			w := s.workspace
			w.Project.Towns = []mod.OfferRecord{mod.OfferRecordOf(table, r, false)}
			addr := func(n int) string {
				if table == town.TavernTable {
					r.Topic = n
					a, _ := talkPath(r)
					return "files/en/" + a
				}
				building := TownShop
				if table == town.SchoolTable {
					building = TownSchool
				}
				a, _ := TownBuildingTextPath(building, n)
				return "files/en/" + a
			}
			old, next := addr(32), addr(34)
			body := "<part=1 npc=22>\r\nFirst.\r\n<part=2 npc=22>\r\nSecond.\r\n"
			w.Project.Files[old] = []byte(body)
			if err := s.references(w).moveMission(32, 34); err != nil || string(w.Project.Files[next]) != body || w.Project.Files[old] != nil {
				t.Fatalf("move dialogue %s to %s: %v", old, next, err)
			}
			files, err := mod.OverlayInstallFiles("route", 1, "en", nil, projectView(nil, w.Project.Files))
			a := s.inspector.archives
			if err != nil {
				t.Fatal(err)
			}
			if err := newModFileLayer(a, nil, nil).serveInstallFiles(a, files); err != nil {
				t.Fatal(err)
			}
			if got, err := a.Containers.ReadFile(strings.TrimPrefix(next, "files/en/")); err != nil || string(got) != body {
				t.Fatalf("game reads %q: %v", got, err)
			}
			prev := w.Project.Towns[0].Row
			w.Project.Towns = nil
			if err := s.moveOfferTalk(w, prev, town.OfferRow{}); err != nil || string(w.Project.Files[next]) != body {
				t.Fatalf("remove lost handwritten dialogue at %s: %v", next, err)
			}
		})
	}
}

func TestGraphDraftSecondProfileIncoming(t *testing.T) {
	s := numberedMapDraft(t)
	x := s.inspector
	x.archives.Base.Profile = findProfile(t, base.ROM2EN)
	stock := graphCampaign(t)
	stock.Towns = townBookOf(x.archives.Base.Profile)
	x.flow = newCampaignFlow(stock, mod.MissionData{})
	x.mod.flow = x.flow
	s.draftFlow, s.flowImage = x.flow, s.workspaceImage
	page := s.CampaignGraph()
	i := slices.IndexFunc(page.Nodes, func(n ui.CampaignGraphNode) bool { return n.Kind == ui.GraphMission && n.Number == 31 })
	edge := slices.IndexFunc(page.Routes, func(e ui.CampaignGraphEdge) bool { return e.To == i && page.Nodes[e.From].Kind == ui.GraphHandout })
	if i < 0 || edge < 0 {
		t.Fatal("expected a handout for mission 31")
	}
	fields := s.WorkspaceFields("campaign.31")
	if !slices.ContainsFunc(fields, func(f ui.InspectionField) bool {
		return f.Key == ui.GraphIncoming && slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == int64(page.Routes[edge].From) })
	}) {
		t.Fatal("missing incoming handout")
	}
}
