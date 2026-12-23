package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// reportTalkFile is a report dialogue of two pages: the first said by NPC
// record 7, the second naming no speaker.
const reportTalkFile = "[[node]]\nid = 1\nspeaker = 7\nen = \"The raiders are gone.\"\nru = \"Разбойников больше нет.\"\nnext = 2\n\n" +
	"[[node]]\nid = 2\nen = \"Take this purse.\"\nru = \"Возьмите кошель.\"\n"

// reportRow is mod probe's replacement of mission n; report names its
// report dialogue, "" for none.
func reportRow(n int, report string) mod.Mission {
	return mod.Mission{Mod: "probe", File: mod.MissionsFile, Kind: mod.MissionReplace, Key: "debrief", Number: n, Map: "maps/debrief.almx",
		Report: report, DialogueFiles: map[string][]byte{"debrief": []byte(reportTalkFile)}}
}

// reportOpened answers whether the town's talk shows the report's pages.
func reportOpened(s *townScreen) bool {
	p := s.talkPage()
	return s.room == roomTalk && p != nil && bytes.Contains(p.payload, []byte("<part=1 npc=7>")) && bytes.Contains(p.payload, []byte("<part=2>"))
}

// The first game: a won mod mission whose row names a report plays it on the
// first tavern visit after the win, and the next visit opens the tavern.
func TestModMissionReportPlaysOnceInTheFirstGameTavern(t *testing.T) {
	f, _ := roomExitFront(t, 30)
	f.Table = &mapload.Table{Mods: mapload.ModContext{Missions: mod.MissionData{Missions: []mod.Mission{reportRow(30, "debrief")}}}}
	f.FinishMissionWithRoster(30, nil, nil, nil, nil)
	if want := (modReportStore{"probe": {{Mission: 30}}}); !reflect.DeepEqual(f.Town.reports, want) {
		t.Fatalf("after the win the town holds %v", f.Town.reports)
	}
	s := f.TownScreen().(*townScreen)
	s.Choose(0)
	if !reportOpened(s) {
		t.Fatalf("the first tavern visit opened room %v with %q", s.room, s.talkPage().payload)
	}
	endConversation(t, s)
	if want := (modReportStore{"probe": {{Mission: 30, Played: true}}}); !reflect.DeepEqual(f.Town.reports, want) {
		t.Fatalf("after the report the town holds %v", f.Town.reports)
	}
	s.Back()
	s.Choose(0)
	if s.room != roomTavern {
		t.Fatalf("the second tavern visit opened room %v", s.room)
	}
}

// The first game: a won mod mission whose row names no report leaves the
// town's store empty and the tavern visit opens the tavern.
func TestModMissionWithoutAReportOpensTheTavern(t *testing.T) {
	f, _ := roomExitFront(t, 30)
	f.Table = &mapload.Table{Mods: mapload.ModContext{Missions: mod.MissionData{Missions: []mod.Mission{reportRow(30, "")}}}}
	f.FinishMissionWithRoster(30, nil, nil, nil, nil)
	if f.Town.reports != nil {
		t.Fatalf("after the win the town holds %v", f.Town.reports)
	}
	s := f.TownScreen().(*townScreen)
	s.Choose(0)
	if s.room != roomTavern {
		t.Fatalf("the tavern visit opened room %v", s.room)
	}
}

// secondReportFront is the second game's mod front with mod probe active,
// its row replacing mission 10 with report the row's report, the party in
// town 2 at stage 30.
func secondReportFront(t *testing.T, report string) (*FrontEnd, *ui.App, *townScreen) {
	t.Helper()
	f, app, screen := secondModFront(t)
	f.Table = secondDollTable()
	f.Table.Mods.Missions = mod.MissionData{Missions: []mod.Mission{reportRow(10, report)}}
	set := mod.Set{Base: "rom2-en", Mods: []mod.SetEntry{{ID: "probe", Version: "1.0.0", Digest: "abc"}}}
	if err := f.SetMods(f.Table.Rules, set, false); err != nil {
		t.Fatal(err)
	}
	f.Town.second = innAt(2, 30, nil)
	return f, app, screen
}

// endSecondTalk presses OK until the open talk closes.
func endSecondTalk(t *testing.T, s *townScreen) {
	t.Helper()
	for n := 0; n < 16; n++ {
		if _, open := s.dialogueBody(); !open {
			return
		}
		s.AdvanceTownDialogue()
	}
	t.Fatal("the talk did not end within 16 presses")
}

// The second game: a won mod mission whose row names a report plays it on
// the first inn visit after the win, and the next visit opens the inn.
func TestModMissionReportPlaysOnceInTheSecondGameInn(t *testing.T) {
	f, app, screen := secondReportFront(t, "debrief")
	f.FinishMissionWithRoster(10, nil, nil, nil, nil)
	if want := (modReportStore{"probe": {{Mission: 10}}}); !reflect.DeepEqual(f.Town.reports, want) {
		t.Fatalf("after the win the town holds %v", f.Town.reports)
	}
	app.SetTown(screen)
	screen.Choose(0)
	if body, open := screen.dialogueBody(); !open || !strings.Contains(body, "The raiders are gone.") {
		t.Fatalf("the first inn visit shows %q", body)
	}
	screen.AdvanceTownDialogue()
	if body, open := screen.dialogueBody(); !open || !strings.Contains(body, "Take this purse.") {
		t.Fatalf("the report's second page shows %q", body)
	}
	endSecondTalk(t, screen)
	if want := (modReportStore{"probe": {{Mission: 10, Played: true}}}); !reflect.DeepEqual(f.Town.reports, want) {
		t.Fatalf("after the report the town holds %v", f.Town.reports)
	}
	screen.Back()
	screen.Choose(0)
	if body, open := screen.dialogueBody(); open || f.Town.second.room != secondTownInn {
		t.Fatalf("the second inn visit shows %q in room %v", body, f.Town.second.room)
	}
}

// The second game: a won mod mission whose row names no report opens the
// inn and writes no reports into the mod mark.
func TestModMissionWithoutAReportOpensTheSecondGameInn(t *testing.T) {
	f, app, screen := secondReportFront(t, "")
	f.FinishMissionWithRoster(10, nil, nil, nil, nil)
	app.SetTown(screen)
	screen.Choose(0)
	if body, open := screen.dialogueBody(); open || f.Town.reports != nil || f.Town.second.room != secondTownInn {
		t.Fatalf("the inn visit shows %q, the town holds %v", body, f.Town.reports)
	}
}

// The second game: the waiting report and its played mark go through the
// town SAVE and LOAD in the mod mark.
func TestModMissionReportMarkSurvivesSecondGameSaveAndLoad(t *testing.T) {
	f, app, _ := secondReportFront(t, "debrief")
	// The fixture's town save carries no mod mark.
	f.Table.Mods.AcceptUnmarked = true
	if _, town, err := f.RestoreOriginal(secondTownSave(t)); err != nil || !town {
		t.Fatal("fixture town LOAD", town, err)
	}
	f.Table.Mods.AcceptUnmarked = false
	f.FinishMissionWithRoster(10, f.Carried, nil, nil, nil)
	c := f.Town.second
	c.current, c.available, c.room = partyPlace{placeTown, 2}, []partyPlace{{placeTown, 2}}, secondTownSquare
	save := func(f *FrontEnd) []byte {
		t.Helper()
		defer recordOnSquare(f)()
		s, label, err := f.Snapshot(false)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	load := func(raw []byte) *FrontEnd {
		t.Helper()
		cold, _, _ := secondReportFront(t, "debrief")
		if _, town, err := cold.RestoreOriginal(raw); err != nil || !town {
			t.Fatal("town LOAD", town, err)
		}
		return cold
	}
	raw := save(f)
	engine, err := sav.EngineDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, mark := savedMark(t, engine); !reflect.DeepEqual(mark.Reports, modReportStore{"probe": {{Mission: 10}}}) {
		t.Fatalf("the town mark holds %v", mark.Reports)
	}
	if cold := load(raw); !reflect.DeepEqual(cold.Town.reports, modReportStore{"probe": {{Mission: 10}}}) {
		t.Fatalf("the loaded town holds %v", cold.Town.reports)
	}
	screen := f.TownScreen().(*townScreen)
	app.SetTown(screen)
	screen.Choose(0)
	if body, open := screen.dialogueBody(); !open || !strings.Contains(body, "The raiders are gone.") {
		t.Fatalf("the inn visit after the LOAD shows %q", body)
	}
	endSecondTalk(t, screen)
	raw = save(f)
	cold := load(raw)
	if !reflect.DeepEqual(cold.Town.reports, modReportStore{"probe": {{Mission: 10, Played: true}}}) {
		t.Fatalf("the reloaded town holds %v", cold.Town.reports)
	}
	again := cold.TownScreen().(*townScreen)
	townHooks["mission-report"].run(again, "inn")
	if body, open := again.dialogueBody(); open {
		t.Fatalf("the played report plays again after the LOAD: %q", body)
	}
}

// reportMillCopy is the globals-mill mod with its mill row naming the report
// dialogue debrief, or naming none when report is false.
func reportMillCopy(t *testing.T, report bool) string {
	t.Helper()
	dir := globalsMillCopy(t, nil, nil)
	if report {
		rows := strings.Replace(string(readGlobalsMill(t, mod.MissionsFile)), "AutoGetMission = 20\n", "AutoGetMission = 20\nreport = \"debrief\"\n", 1)
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(mod.MissionsFile)), []byte(rows))
		writeFileAll(t, filepath.Join(dir, "maps", "mill.dialogs", "debrief.toml"), []byte(reportTalkFile))
	}
	return dir
}

// The first game: the waiting report and its played mark go through the
// town SAVE and LOAD in the mod mark, and a loaded played report stays
// silent.
func TestModMissionReportMarkSurvivesFirstGameSaveAndLoad(t *testing.T) {
	dir := reportMillCopy(t, true)
	f := globalsMillFront(t, dir)
	raw := millWonTown(t, f)
	if _, mark := savedMark(t, raw); !reflect.DeepEqual(mark.Reports, modReportStore{millGlobalsName: {{Mission: 10}}}) {
		t.Fatalf("the town mark holds %v", mark.Reports)
	}
	mill := readGlobalsMill(t, "maps/mill.almx")
	cold := townLoad(t, dir, mill, raw)
	if !reflect.DeepEqual(cold.Town.reports, modReportStore{millGlobalsName: {{Mission: 10}}}) {
		t.Fatalf("the loaded town holds %v", cold.Town.reports)
	}
	s := f.TownScreen().(*townScreen)
	townHooks["mission-report"].run(s, "tavern")
	if !reportOpened(s) {
		t.Fatalf("the tavern hook opened room %v", s.room)
	}
	raw = globalsSave(t, f, false)
	if _, mark := savedMark(t, raw); !reflect.DeepEqual(mark.Reports, modReportStore{millGlobalsName: {{Mission: 10, Played: true}}}) {
		t.Fatalf("the town mark after the report holds %v", mark.Reports)
	}
	cold = townLoad(t, dir, mill, raw)
	if !reflect.DeepEqual(cold.Town.reports, modReportStore{millGlobalsName: {{Mission: 10, Played: true}}}) {
		t.Fatalf("the reloaded town holds %v", cold.Town.reports)
	}
}

// A mod mission without a report writes no reports into the mod mark.
func TestModMissionWithoutAReportWritesNoReportMark(t *testing.T) {
	f := globalsMillFront(t, reportMillCopy(t, false))
	raw := millWonTown(t, f)
	doc, mark := savedMark(t, raw)
	if mark.Reports != nil || f.Town.reports != nil {
		t.Fatalf("the mark holds %v, the town %v", mark.Reports, f.Town.reports)
	}
	payload, _, err := sav.NativeMods(doc.State)
	if err != nil || bytes.Contains(payload, []byte(`"reports"`)) {
		t.Fatalf("the mark names reports: %s %v", payload, err)
	}
}

// reportField is the Missions page's report field of s.
func reportField(t *testing.T, s *mapInspectionEdits) ui.InspectionField {
	t.Helper()
	for _, f := range s.WorkspaceFields("package") {
		if f.Key == "report" {
			return f
		}
	}
	t.Fatal("the Missions page has no report field")
	return ui.InspectionField{}
}

// checkReportChoices checks that the report field offers None and the map's
// dialogues by name, in name order, and shows the choice want.
func checkReportChoices(t *testing.T, s *mapInspectionEdits, want int64) {
	t.Helper()
	f := reportField(t, s)
	var labels []string
	for _, c := range f.Choices {
		labels = append(labels, c.Label)
	}
	if !reflect.DeepEqual(labels, []string{"None", "alpha", "debrief"}) || f.Value != want {
		t.Fatalf("report choices %q value %d, want value %d", labels, f.Value, want)
	}
}

// The first game's Missions page picks the report from the map's dialogues
// by name and the project writer saves it into the row; None takes it out.
func TestEditorMissionFormWritesTheReportByNameInTheFirstGame(t *testing.T) {
	f, e := workspaceFixture(t)
	decl := "[[mission]]\nkey = 'first'\nnumber = 25\nmap = 'maps/first.alm'\nafter = 20\nparty = [{character = 'npc22'}]\n"
	dir := writeEditorMod(t, t.TempDir(), decl)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "first.alm"), e.Document().SourceBytes)
	for _, name := range []string{"debrief", "alpha"} {
		writeTestPlayInput(t, filepath.Join(dir, "maps", "first.dialogs", name+".toml"), []byte(reportTalkFile))
	}
	s := selectProject(t, f, e, dir, "maps/first.alm")
	checkReportChoices(t, s, 0)
	if _, err := s.SetWorkspaceField("package", "report", "2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "report", "3"); err == nil {
		t.Fatal("a choice past the dialogues was accepted")
	}
	checkReportChoices(t, s, 2)
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	table, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.MissionsFile)))
	if err != nil || !bytes.Contains(table, []byte(`report = "debrief"`)) {
		t.Fatalf("saved table:\n%s %v", table, err)
	}
	if m := loadWorkspaceMod(t, f.root, dir, 0); m.Report != "debrief" {
		t.Fatalf("reloaded report %q", m.Report)
	}
	if _, err := s.SetWorkspaceField("package", "report", "0"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if table, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.MissionsFile))); err != nil || bytes.Contains(table, []byte("report")) {
		t.Fatalf("saved table after None:\n%s %v", table, err)
	}
}

// The Missions page offers the road colour as Auto and the palette; the
// chosen name is saved into the row and loads back, Auto takes it out, and
// the game's mod load refuses a name outside the palette by mod, file and
// line.
func TestEditorMissionFormWritesTheRoadColour(t *testing.T) {
	f, e := workspaceFixture(t)
	decl := "[[mission]]\nkey = 'first'\nnumber = 25\nmap = 'maps/first.alm'\nafter = 20\nparty = [{character = 'npc22'}]\n"
	dir := writeEditorMod(t, t.TempDir(), decl)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "first.alm"), e.Document().SourceBytes)
	s := selectProject(t, f, e, dir, "maps/first.alm")
	field := func(want int64) {
		t.Helper()
		for _, f := range s.WorkspaceFields("package") {
			if f.Key != "route_color" {
				continue
			}
			var labels []string
			for _, c := range f.Choices {
				labels = append(labels, c.Label)
			}
			if len(labels) != 1+len(mod.RouteColors) || labels[0] != "Auto" || labels[7] != "Orange" || f.Value != want {
				t.Fatalf("road colour choices %q value %d, want value %d", labels, f.Value, want)
			}
			return
		}
		t.Fatal("the Missions page has no road colour field")
	}
	table := func() []byte {
		t.Helper()
		if _, err := s.SaveIntoMod(); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.MissionsFile)))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	field(0)
	if _, err := s.SetWorkspaceField("package", "route_color", "7"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "route_color", "10"); err == nil {
		t.Fatal("a choice past the palette was accepted")
	}
	field(7)
	if b := table(); !bytes.Contains(b, []byte(`route_color = "orange"`)) {
		t.Fatalf("saved table:\n%s", b)
	}
	if m := loadWorkspaceMod(t, f.root, dir, 0); m.RouteColor != "orange" || m.RoadColor() != mod.RouteColors[6].Color {
		t.Fatalf("reloaded road colour %q %v", m.RouteColor, m.RoadColor())
	}
	if _, err := s.SetWorkspaceField("package", "route_color", "0"); err != nil {
		t.Fatal(err)
	}
	field(0)
	b := table()
	if bytes.Contains(b, []byte("route_color")) {
		t.Fatalf("saved table after Auto:\n%s", b)
	}
	b = append(b, []byte("route_color = \"pink\"\n")...)
	writeFileAll(t, filepath.Join(dir, filepath.FromSlash(mod.MissionsFile)), b)
	entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
	if err == nil {
		_, err = modrt.Load(entries, BaseID(InspectInstall(f.root)), nil, modrt.Options{})
	}
	want := fmt.Sprintf("mod %q: %s:%d: route_color is \"pink\"", filepath.Base(dir), mod.MissionsFile, bytes.Count(b, []byte("\n")))
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("load of a row naming pink: %v, want %q", err, want)
	}
}

// The second game's Missions page picks the report of a mission that
// replaces a campaign mission by name, and the project writer saves it.
func TestEditorMissionFormWritesTheReportByNameInTheSecondGame(t *testing.T) {
	dir := writeEditorMod(t, t.TempDir(), "[[mission]]\nkey = 'first'\nkind = 'replace'\nnumber = 30\nmap = 'maps/first.alm'\n")
	writeFileAll(t, filepath.Join(dir, "mod.toml"), []byte(strings.Replace(editorModManifest, `["rom1"]`, `["rom2"]`, 1)))
	writeFileAll(t, filepath.Join(dir, "maps", "first.alm"), secondFixtureMap())
	for _, name := range []string{"debrief", "alpha"} {
		writeFileAll(t, filepath.Join(dir, "maps", "first.dialogs", name+".toml"), []byte(reportTalkFile))
	}
	x := secondTestInspector(t)
	x.mod = &editorMod{dir: dir, id: "ambush"}
	d, err := x.inspect(secondFixtureMap(), filepath.Join(dir, "maps", "first.alm"))
	if err != nil {
		t.Fatal(err)
	}
	s := d.Edits.(*mapInspectionEdits)
	checkReportChoices(t, s, 0)
	if _, err := s.SetWorkspaceField("package", "report", "2"); err != nil {
		t.Fatal(err)
	}
	checkReportChoices(t, s, 2)
	for _, set := range [][2]string{{"kind", "1"}, {"number", "30"}} {
		if _, err := s.SetWorkspaceField("package", set[0], set[1]); err != nil {
			t.Fatal(err)
		}
	}
	m := s.workspace.Package.mission(s.model.Bytes(), nil, s.place())
	table, err := mod.WriteMissions(nil, nil, []mod.Mission{m})
	if err != nil || !bytes.Contains(table, []byte(`report = "debrief"`)) {
		t.Fatalf("the row the page writes:\n%s %v", table, err)
	}
}
