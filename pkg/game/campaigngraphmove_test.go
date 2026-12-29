package game

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

func TestCampaignGraphSelectedMissionLinks(t *testing.T) {
	for _, width := range []int{1920, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			_, e, s, _ := graphEditFixture(t, "english")
			e.Layout(width, width*9/16)
			if err := graphAddMap(t, s, e, "map", "maps/detour.alm", "how", "1", "after", "20"); err != nil {
				t.Fatal(err)
			}
			clickGraphMission(t, e, 21)
			var keys []string
			for _, f := range e.ObjectFields() {
				keys = append(keys, f.Key)
			}
			for _, key := range []string{"AutoGetMission", "graph.link", "graph.unlink", "place", "number"} {
				if !slices.Contains(keys, key) {
					t.Fatalf("mission 21 lacks %s in %v", key, keys)
				}
			}
		})
	}
}

func TestCampaignGraphSelectedLooseMapGuest(t *testing.T) {
	f, e := graphFixtureIn(t, "english", nil, []string{"Ford", "Ambush", "Vault"})
	dir := graphFileMod(t, "", 10)
	writeFileAll(t, filepath.Join(dir, "11.almx"), graphExtendedMap(t))
	f.x.table = companionTable(t)
	f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return testPlayRegistry(), nil })
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	openFirstModMap(t, e)
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("package", "makemission", "11.almx"); err != nil {
		t.Fatal(err)
	}
	showGraph(t, e)
	clickGraphMission(t, e, 21)
	var keys []string
	for _, f := range e.ObjectFields() {
		keys = append(keys, f.Key)
	}
	if !slices.ContainsFunc(e.ObjectFields(), func(f ui.InspectionField) bool { return f.Key == "place" }) {
		t.Fatalf("guest has no place: %v", keys)
	}
	if err := graphField(t, e, "place", "10"); err != nil {
		t.Fatal(err)
	}
	row := s.workspace.Project.Missions[s.addedRow(s.workspace, 11)]
	if !row.Campaign() || !row.MainParty || len(row.Party) != 0 {
		t.Fatalf("moved guest lost its party: %+v", row)
	}
}

func TestGraphNumberFollowsFileThenPlace(t *testing.T) {
	fs, err := vfs.Open(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	fs.Overlay("scenario/14.alm", func() ([]byte, error) { return []byte("installed"), nil })
	s := &mapInspectionEdits{inspector: &MapInspector{archives: &Archives{Containers: fs}}}
	c := Campaign{Main: []int{10, 20}, Side: []int{15, 21}}
	w := &editorWorkspaceState{Project: &editorModDocument{Missions: []mod.Mission{{Number: 13}, {Number: 21}}}}
	check := func(from, until, old int, file, request string, want int) {
		t.Helper()
		got, err := s.freeMissionNumber(w, c, from, until, old, file, request)
		if got != want || (err != nil) != (want == 0) {
			t.Fatalf("after %d before %d, file %q request %q: %d / %v", from, until, file, request, got, err)
		}
		if request != "" && want == 0 && (!strings.Contains(err.Error(), "1") || !strings.Contains(err.Error(), "65535")) {
			t.Fatalf("missing range: %v", err)
		}
	}
	check(20, 0, 0, "11.almx", "", 22)
	check(10, 20, 21, "maps/16.almx", "", 16)
	check(10, 20, 16, "maps/14.almx", "", 16)
	check(10, 20, 21, "maps/14.almx", "", 11)
	check(11, 20, 0, "12.almx", "", 12)
	for _, n := range []string{"13", "14", "15", "10", "20", "0", "65536", "x"} {
		check(10, 20, 21, "11.almx", n, 0)
	}
	check(10, 20, 21, "11.almx", "18", 18)
	// A typed number is free wherever it lies; an offered one stays between.
	check(10, 20, 21, "11.almx", "35", 35)
	check(10, 20, 35, "maps/36.almx", "", 11)
}

func TestGraphTownPlacementMovesTalkAndRemovesOffer(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "english")
	if err := graphAddMap(t, s, e, "map", "maps/detour.alm", "how", "0"); err != nil {
		t.Fatal(err)
	}
	before := workspaceBytes(s.workspace)
	if _, err := s.SetWorkspaceField("campaign.32", "number", "34"); err != nil {
		t.Fatal(err)
	}
	if r := s.workspace.Project.Towns[0].Row; r.Topic != 34 || r.NPC != 22 {
		t.Fatalf("offer %+v", r)
	}
	if _, err := s.SetWorkspaceField("campaign.34", "place", "10"); err != nil {
		t.Fatal(err)
	}
	if len(s.workspace.Project.Towns) != 0 || s.addedRow(s.workspace, 11) < 0 {
		t.Fatal("old offer still hands out the moved mission")
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil || !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatalf("undo did not restore the town and its text: %v", err)
	}
	l, err := s.missionPlaces(32)
	if err != nil {
		t.Fatal(err)
	}
	j := slices.IndexFunc(l, func(p missionPlaceChoice) bool { return p.form.chapter == 40 && p.form.table == town.ShopTable })
	if j < 0 {
		t.Fatal("missing shop")
	}
	if _, err := s.SetWorkspaceField("campaign.32", "place", strconv.Itoa(l[j].value)); err != nil {
		t.Fatal(err)
	}
	r := s.workspace.Project.Towns[0].Row
	if r.Place != town.PlaceShop || r.Topic != 42 || r.Chapter() != 40 {
		t.Fatalf("new shop offer %+v", r)
	}
	if _, err := s.SetWorkspaceField("campaign.42", "remove", "confirmed"); err != nil {
		t.Fatal(err)
	}
	if len(s.workspace.Project.Towns) != 0 {
		t.Fatal("remove kept the offer")
	}
	list, _ := s.mapList(s.workspace.Project)
	if !slices.ContainsFunc(list, func(m mod.MapEntry) bool { return m.Path == "maps/detour.alm" && m.Role() == mod.MapUnused }) {
		t.Fatal("remove lost the map")
	}
}

func graphExtendedMap(t *testing.T) []byte {
	t.Helper()
	data, err := alm.AppendScriptRecord(synth.ALM(synth.ALMOptions{Width: 24, Height: 24}), alm.ScriptRecord{Variables: 150})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestGraphMoveSavesAndPlaysNumberedMaps(t *testing.T) {
	f, e := graphFixtureIn(t, "english", nil, []string{"Ford", "Ambush", "Vault"})
	f.x.table = companionTable(t)
	f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return testPlayRegistry(), nil })
	dir := fileFormMod(t, map[string][]byte{"10.almx": graphExtendedMap(t), "11.almx": graphExtendedMap(t), "12.almx": graphExtendedMap(t)})
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	openFirstModMap(t, e)
	showGraph(t, e)
	s := e.Document().Edits.(*mapInspectionEdits)
	graphAction(t, e, ui.GraphOfferPrefix+"11.almx")
	if s.addMap == nil || s.addMap.path != "11.almx" || !s.addMap.afterMission || s.addMap.after != 10 {
		t.Fatalf("file offer guessed %+v", s.addMap)
	}
	l, err := s.addMapLists(s.workspace, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := graphField(t, e, "after", strconv.Itoa(slices.Index(l.anchors, 20))); err != nil {
		t.Fatal(err)
	}
	graphAction(t, e, ui.GraphAddOK)
	clickGraphMission(t, e, 21)
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	if err := graphField(t, e, "place", "10"); err != nil {
		t.Fatal(err)
	}
	after := workspaceBytes(s.workspace)
	if bytes.Equal(before, after) || len(s.undoWorkspace) != steps+1 {
		t.Fatal("move did not take one step")
	}
	for _, step := range []struct {
		key  string
		want []byte
	}{{"undo", before}, {"redo", after}} {
		if err := e.Key(step.key); err != nil || !bytes.Equal(workspaceBytes(s.workspace), step.want) {
			t.Fatalf("%s: %v", step.key, err)
		}
	}
	if slices.ContainsFunc(s.graphOffers(), func(f ui.InspectionField) bool { return f.Key == ui.GraphOfferPrefix+"11.almx" }) ||
		slices.ContainsFunc(s.ModStatus().Warnings, func(w ui.ModStatusLine) bool {
			return w.Text == fmt.Sprintf(s.inspector.word("editor.mod.warn.nothing"), "11.almx")
		}) {
		t.Fatalf("a used map is still offered or warned about: %+v", s.ModStatus().Warnings)
	}
	graphAction(t, e, ui.GraphOfferPrefix+"12.almx")
	if s.addMap.after != 11 {
		t.Fatalf("12 follows %d", s.addMap.after)
	}
	graphAction(t, e, ui.GraphAddOK)
	before = workspaceBytes(s.workspace)
	for _, edit := range [][3]string{{"campaign.11", "place", "12"}, {"campaign.11", "number", "20"}, {"campaign.10", "remove", "confirmed"}} {
		if _, err := s.SetWorkspaceField(edit[0], edit[1], edit[2]); err == nil || !bytes.Equal(before, workspaceBytes(s.workspace)) {
			t.Fatalf("refusal %v: %v", edit, err)
		}
	}
	if _, err := s.SetWorkspaceField("campaign.11", "remove", "confirmed"); err != nil {
		t.Fatal(err)
	}
	if flow, err := s.missionDraft(s.workspace); err != nil || flow.campaign.Auto[10] != 12 {
		t.Fatalf("remove: %v", err)
	}
	if _, err := s.Undo(); err != nil || !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatalf("undo removal: %v", err)
	}
	if err := e.Key("saveas"); err != nil {
		t.Fatal(err)
	}
	reopened := reopenedMod(t, dir)
	if reopened.mod.flow.campaign.Auto[10] != 11 || reopened.mod.flow.campaign.Auto[11] != 12 || reopened.mod.flow.campaign.Auto[12] != 20 {
		t.Fatalf("reopened links %v", reopened.mod.flow.campaign.Auto)
	}
	res, err := modrt.Load([]mod.Entry{mod.Load(dir)}, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	playNumberedMaps(t, res.Missions)
}

func playNumberedMaps(t *testing.T, missions mod.MissionData) {
	t.Helper()
	front := missionFlowFront(t, false, missions)
	for _, edge := range [][2]int{{10, 11}, {11, 12}, {12, 20}, {20, 0}} {
		openMissionFlow(t, front, edge[0])
		winMissionFlow(t, front, edge[1])
	}
}

func TestGraphMissionReferencesKeepMeanings(t *testing.T) {
	x := &MapInspector{archives: &Archives{}, mod: &editorMod{dir: t.TempDir()}}
	s := &mapInspectionEdits{inspector: x}
	old := 32
	r := town.ChapterOffer(1, 30, 22, old)
	prior, _, _ := s.talkAddress(r)
	w := &editorWorkspaceState{Project: &editorModDocument{Files: map[string][]byte{},
		Missions:    []mod.Mission{{After: old, RoadFrom: old, TitleKey: "key32", AutoGetMission: &old}},
		Towns:       []mod.OfferRecord{mod.OfferRecordOf(town.TavernTable, r, false), {Row: town.OfferRow{When: []town.OfferCondition{{Won: old, Form: town.FormWon}}, Zero: []int{old}}}},
		TownRecords: []mod.TownRecord{{Entry: town.Entry{OpensAfter: old, Missions: []int{old}}}},
	}}
	d := w.Project
	for _, lang := range []string{"en", "ru"} {
		d.Files[mod.FilesDir+"/"+lang+"/"+prior] = []byte(lang)
	}
	d.Files["files/common/main/text/battle/m32/title.txt"] = []byte("Title")
	questTalk := "# quest talk\n[[node]]\nid = 1\nen = \"Win 32\" # mission 32\n\n[[reply]]\nen = \"Done\"\nwhen = [\n  # need win\n  { won = 32 },\n]\n"
	otherTalk := "# other talk\n[[node]]\nid = 1\nen = \"Hi\"\n\n[[reply]]\nen = \"Bye\"\nwhen = [{ won = 20 }]\n"
	d.Files[mod.ModDialogs+"/quest.toml"] = []byte(questTalk)
	d.Files[mod.ModDialogs+"/other.toml"] = []byte(otherTalk)
	if err := s.references(w).moveMission(32, 34); err != nil {
		t.Fatal(err)
	}
	if got, want := string(d.Files[mod.ModDialogs+"/quest.toml"]), strings.Replace(questTalk, "won = 32", "won = 34", 1); got != want {
		t.Fatalf("quest talk:\n%s\nwant:\n%s", got, want)
	}
	if got := string(d.Files[mod.ModDialogs+"/other.toml"]); got != otherTalk {
		t.Fatalf("other talk changed:\n%s", got)
	}
	if d.Missions[0].After != 34 || d.Missions[0].RoadFrom != 34 || *d.Missions[0].AutoGetMission != 34 || d.Missions[0].TitleKey != "key32" ||
		d.Towns[0].Row.Topic != 34 || d.Towns[1].Row.When[0].Won != 34 || d.Towns[1].Row.Zero[0] != 32 ||
		d.TownRecords[0].Entry.OpensAfter != 34 || d.TownRecords[0].Entry.Missions[0] != 34 || string(d.Files["files/common/main/text/battle/m34/title.txt"]) != "Title" {
		t.Fatalf("rewritten references %+v", d)
	}
	dest, _, _ := s.talkAddress(d.Towns[0].Row)
	for _, lang := range []string{"en", "ru"} {
		if string(d.Files[mod.FilesDir+"/"+lang+"/"+dest]) != lang || d.Files[mod.FilesDir+"/"+lang+"/"+prior] != nil {
			t.Fatalf("%s talk was not moved", lang)
		}
	}
	for file, data := range map[string]string{"custom.star": "mission = 34", "route.json": `{"version":4,"window":{"w":1280,"h":720},"steps":[{"command":"pointer","action":"press","at":{"world_map_mission":34}}]}`} {
		d.Files[file] = []byte(data)
		if err := s.references(cloneWorkspace(w)).moveMission(34, 35); err == nil || !strings.Contains(err.Error(), file) {
			t.Fatalf("reference to %s: %v", file, err)
		}
		delete(d.Files, file)
	}
}
