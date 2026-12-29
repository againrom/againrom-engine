package game

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/campaignset"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// secondProjectText is the text of mission 5 the synthetic install holds.
const secondProjectText = "#briefing\r\nGo north.\r\n#event5\r\nThe gate opens.\r\n"

// secondProjectMod opens a mod of three synthetic missions and one unused map.
func secondProjectMod(t *testing.T) (*MapInspector, string) {
	t.Helper()
	var missions strings.Builder
	for i := range 3 {
		fmt.Fprintf(&missions, "[[mission]]\nkind='replace'\nkey='m%d'\nnumber=%d\nmap='map%d.alm'\n", i+1, 5+i, i+1)
	}
	dir := writeEditorMod(t, t.TempDir(), missions.String())
	for i := range 3 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("map%d.alm", i+1)), secondFixtureMap(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "maps"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "maps", "spare.alm"), secondFixtureMap(), 0o644); err != nil {
		t.Fatal(err)
	}
	var held []synth.File
	for n := 5; n <= 7; n++ {
		held = append(held, synth.File{Path: fmt.Sprintf("%d.alm", n), Data: secondFixtureMap()})
	}
	x := secondTestInspector(t)
	archives := t.TempDir()
	campaign, main := filepath.Join(archives, campaignset.Archive), filepath.Join(archives, MainArchive)
	for path, b := range map[string][]byte{campaign: synth.Archive(held),
		main: synth.Archive([]synth.File{{Path: "text/mission5.txt", Data: []byte(secondProjectText)},
			{Path: "text/mission6.txt", Data: []byte("#briefing\r\nGo south.\r\n#event5\r\nThe door opens.\r\n")}})} {
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fsys, err := vfs.Open([]string{campaign, main}, nil)
	if err != nil {
		t.Fatal(err)
	}
	x.archives.Containers = fsys
	x.Maps = BuildMapList(nil, ArchiveMaps(fsys))
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	return x, dir
}

// secondProject opens the first map of the second-game mod.
func secondProject(t *testing.T) (*MapInspector, string, *mapInspectionEdits) {
	t.Helper()
	x, dir := secondProjectMod(t)
	d, err := x.Open(filepath.Join(dir, "map1.alm"))
	if err != nil {
		t.Fatal(err)
	}
	return x, dir, d.Edits.(*mapInspectionEdits)
}

func TestSecondModListsMapsBeforeOneOpens(t *testing.T) {
	x, _ := secondProjectMod(t)
	host := x.modHost().(*mapInspectionEdits)
	list, ok := ui.Seam[ui.InspectionModContents](host)
	if !ok {
		t.Fatal("the second game offers no mod contents")
	}
	maps := list.ModContents()[ui.ModMissionsPage]
	if len(maps) != 4 {
		t.Fatalf("mod maps %v, want three missions and the spare map", maps)
	}
	want := map[string]bool{"m1": true, "m2": true, "m3": true, "maps/spare.alm": true}
	for _, m := range maps {
		if !want[m.Key] || m.Shown || m.Open {
			t.Fatalf("unexpected or preselected map %+v", m)
		}
		delete(want, m.Key)
	}
	list.ShowModThing(ui.ModMissionsPage, "m2")
	if file := pageField(t, host, "package", ui.ModMapFileKey); file.TextValue != "map2.alm" {
		t.Fatalf("settings for %q, want map2.alm", file.TextValue)
	}
	if choice := pageField(t, host, "package", "source"); choice.Value != 2 || host.model != nil {
		t.Fatalf("mission choice %d, open map %v", choice.Value, host.model != nil)
	}
}

// A second-game map of a mod project offers the mod's map list, its make-map
// actions, the open-map tabs and the save into the mod, as a first-game map
// does.
func TestSecondProjectMapOffersTheModSeams(t *testing.T) {
	_, _, host := secondProject(t)
	if _, ok := ui.Seam[ui.InspectionMapSet](host); !ok {
		t.Error("no map tabs")
	}
	if _, ok := ui.Seam[ui.InspectionModSave](host); !ok {
		t.Error("no save into the mod")
	}
	if _, ok := ui.Seam[ui.InspectionModMaps](host); !ok {
		t.Error("no mod map list")
	}
	if _, ok := ui.Seam[ui.InspectionModMapActions](host); !ok {
		t.Error("no make-map actions")
	}
	if _, ok := ui.Seam[ui.ModWindowHost](host); !ok {
		t.Error("no mod window host")
	}
	if got, unread := host.references(host.workspace).placements(func(m *alm.Map) bool { return true }); len(got) != 4 || len(unread) > 0 {
		t.Fatalf("the mod's maps scan lists %v, want all four", got)
	}
}

// The mod window's list names the project's three second-game maps and its
// unused map. The unused map offers a guest Make mission button, which writes
// a main-party guest row after the fixture campaign's first mission with the
// lowest number the guest and bank checks admit.
func TestSecondProjectModWindowListsAndMakesMaps(t *testing.T) {
	x, _, host := secondProject(t)
	if got := host.ModMaps(); len(got.Choices) != 4 || got.Value != 1 {
		t.Fatalf("the map list holds %d choices, map %d chosen", len(got.Choices), got.Value)
	}
	actions, ok := host.ModMapActions()
	if !ok {
		t.Fatal("no make-map actions")
	}
	var guest ui.ModMapButton
	for _, a := range actions {
		for _, b := range a.Buttons {
			if b.Key == "makemission" && !strings.Contains(b.Value, "|") {
				guest = b
			}
		}
	}
	if guest.Value != "maps/spare.alm" {
		t.Fatalf("guest Make mission button = %+v, want maps/spare.alm", guest)
	}
	c, err := x.installCampaign()
	if err != nil || len(c.Main) == 0 {
		t.Fatalf("fixture install campaign = %+v: %v", c, err)
	}
	wantAfter := c.Main[0]
	desc := WorldMapDescriptionFor(x.archives.Base.Profile)
	wantNumber := 0
	for n := wantAfter + 1; n <= c.BankMissions; n++ {
		cand := mod.Mission{Kind: mod.MissionGuest, Number: n, After: wantAfter, MainParty: true}
		if checkGuest(c, x.archives.Containers, mod.MissionData{Missions: []mod.Mission{cand}}, cand) == nil &&
			checkBankMission(c, desc, cand) == nil {
			wantNumber = n
			break
		}
	}
	if wantNumber == 0 {
		t.Fatalf("fixture campaign %v admitted no guest number", c.Main)
	}
	if _, err := host.SetWorkspaceField("package", guest.Key, guest.Value); err != nil {
		t.Fatalf("Make mission %q: %v", guest.Value, err)
	}
	d := host.workspace.Project
	row := d.Missions[len(d.Missions)-1]
	if row.Kind != mod.MissionGuest || row.Map != "maps/spare.alm" || !row.MainParty || row.Guest != 0 || len(row.Party) != 0 || row.After != wantAfter || row.Number != wantNumber {
		t.Fatalf("made guest row = %+v, want kind=%q map=%q mainParty=true guest=0 after=%d number=%d", row, mod.MissionGuest, "maps/spare.alm", wantAfter, wantNumber)
	}
	full := *d
	full.Missions = append([]mod.Mission(nil), d.Missions...)
	for n := wantNumber + 1; n <= c.BankMissions; n++ {
		full.Missions = append(full.Missions, mod.Mission{Number: n})
	}
	if _, err := host.guestRow(&full, ""); err == nil {
		t.Fatalf("guestRow admitted a number above %d", c.BankMissions)
	}
	x.guestNumber = nil
	if got := x.testPlayNumber(nil); got != 0 {
		t.Fatalf("testPlayNumber(nil) = %d, want 0", got)
	}
}

// The mod's second-game maps open as tabs and switch.
func TestSecondProjectMapsOpenAsTabs(t *testing.T) {
	x, dir, _ := secondProject(t)
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(filepath.Join(dir, "map1.alm")); err != nil {
		t.Fatal(err)
	}
	if e.Document() == nil || openMapsTabs(e) != 0 {
		t.Fatalf("the mod's first map: document %v, %d tabs", e.Document() != nil, openMapsTabs(e))
	}
	for _, n := range []int{2, 3} {
		if err := e.OpenModMap(n); err != nil {
			t.Fatal(err)
		}
	}
	if openMapsTabs(e) != 3 || openMapsState(e) != "5 6 [7]" {
		t.Fatalf("three maps open: %d tabs, %s", openMapsTabs(e), openMapsState(e))
	}
	openMapsTab(t, e, 0)
	if openMapsState(e) != "[5] 6 7" {
		t.Fatalf("the first tab: %s", openMapsState(e))
	}
}

// A label of a variable on a second-game map is editor data: the map bytes
// stay the opened ones, the save writes the labels file beside the map, and
// the saved map opens with its label.
func TestSecondProjectLabelsStayBesideTheMap(t *testing.T) {
	x, dir, host := secondProject(t)
	if _, err := host.LabelVariable(99, 99, "goblins_seen"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(host.model.Bytes(), secondFixtureMap()) {
		t.Fatal("a label changed the map bytes")
	}
	target, err := host.SaveIntoMod()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, secondFixtureMap()) {
		t.Fatalf("the saved map differs: %v", err)
	}
	labels, err := os.ReadFile(mod.MapLabelFile(target))
	if err != nil || !strings.Contains(string(labels), "goblins_seen") {
		t.Fatalf("the labels file beside the map: %q, %v", labels, err)
	}
	d, err := x.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	reopened := d.Edits.(*mapInspectionEdits)
	if err := reopened.prepareWorkspace(); err != nil || reopened.workspace.Variables[99].Label != "goblins_seen" {
		t.Fatalf("the reopened map holds variables %v: %v", reopened.workspace.Variables, err)
	}
	if reopened.workspace.Project == nil || reopened.workspace.Package.ID != "ambush" || reopened.workspace.Project.Selected != 0 {
		t.Fatalf("the reopened map holds no package of its mod: %+v", reopened.workspace.Package)
	}
	if !strings.HasPrefix(target, dir) {
		t.Fatalf("the map was saved at %s, not in the mod %s", target, dir)
	}
}

// The pages of a second-game map are the sections of its mission text: an
// edited section is drafted in the project as the install file it replaces,
// and the map's own pages and its page tree hold none of it. No save runs;
// the synthetic install cannot pass the map check of a full save.
func TestSecondProjectEditedTextIsDraftedAsTheInstallFile(t *testing.T) {
	x, dir, host := secondProject(t)
	// A mod that serves install files has the tables read again from them.
	x.archives.Containers.Overlay("world/data/data.bin", func() ([]byte, error) { return synth.DataBinUnitsTable(nil, nil), nil })
	x.archives.Containers.Overlay("world/data/itemname.pkt", func() ([]byte, error) { return make([]byte, 9), nil })
	x.archives.Containers.Overlay("scenario/npc.reg", func() ([]byte, error) { return synth.NPCReg(nil), nil })
	if _, err := host.SetWorkspaceField("pages", "page", "event5"); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("pages", "body", "The gate stays shut."); err != nil {
		t.Fatal(err)
	}
	// The project drafts the text as the install file the mod replaces; the
	// map's page files hold none of it.
	file := path.Join(mod.FilesDir, x.pageLanguage(), "main", "text", "mission5.txt")
	want := "#briefing\r\nGo north.\r\n#event5\r\nThe gate stays shut.\r\n"
	if got := string(host.workspace.Project.Files[file]); got != want {
		t.Fatalf("the project's draft of %s is %q", file, got)
	}
	if pages := host.workspace.ownPages(); len(pages) != 0 {
		t.Fatalf("the map's page files hold %d texts", len(pages))
	}
	if pages, err := host.exportPageTree("", nil); err != nil || len(pages) != 0 {
		t.Fatalf("the page tree of the map holds %d files: %v", len(pages), err)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file))); err == nil {
		t.Fatal("an edit wrote the mod's folder before the save")
	}
}

// A mission-text edit made on one map tab is written into the mod only by a
// save of that map: a save on another tab leaves the mod's text file as it
// was and the edit held, and a save on its own tab writes it.
func TestSecondProjectSectionEditIsSavedOnlyWithItsOwnMap(t *testing.T) {
	x, dir, _ := secondProject(t)
	x.archives.Containers.Overlay("world/data/data.bin", func() ([]byte, error) { return synth.DataBinUnitsTable(nil, nil), nil })
	x.archives.Containers.Overlay("world/data/itemname.pkt", func() ([]byte, error) { return make([]byte, 9), nil })
	x.archives.Containers.Overlay("scenario/npc.reg", func() ([]byte, error) { return synth.NPCReg(nil), nil })
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(filepath.Join(dir, "map1.alm")); err != nil {
		t.Fatal(err)
	}
	if err := e.OpenModMap(2); err != nil {
		t.Fatal(err)
	}
	openMapsTab(t, e, 0)
	a := e.Document().Edits.(*mapInspectionEdits)
	if _, err := a.SetWorkspaceField("pages", "page", "event5"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetWorkspaceField("pages", "body", "The gate stays shut."); err != nil {
		t.Fatal(err)
	}
	// The synthetic install fails the map check, so the save is read at the
	// files it is about to write: the project with the other maps' drafts
	// held back.
	file := path.Join(mod.FilesDir, x.pageLanguage(), "main", "text", "mission5.txt")
	written := func(s *mapInspectionEdits) []byte {
		t.Helper()
		_, was := s.heldDrafts()
		defer func() { s.workspace = was }()
		files, _, _, _, err := s.retainedPackageFiles(s.model.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return files[file]
	}
	openMapsTab(t, e, 1)
	b := e.Document().Edits.(*mapInspectionEdits)
	if got := written(b); got != nil {
		t.Fatalf("a save on the other map writes %s: %q", file, got)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file))); err == nil {
		t.Fatal("an edit wrote the mod's folder before the save")
	}
	openMapsTab(t, e, 0)
	want := "#briefing\r\nGo north.\r\n#event5\r\nThe gate stays shut.\r\n"
	if got := string(written(a)); got != want {
		t.Fatalf("the save on its own map writes %q", got)
	}
	openMapsTab(t, e, 1)
	if got := string(b.workspace.Project.Files[file]); got != want {
		t.Fatalf("the edit is not held in the project: %q", got)
	}
}

// A first-game map of a mod project is saved into the mod with the same
// seams and bytes as before.
func TestFirstProjectMapKeepsItsModBehaviour(t *testing.T) {
	dir := writeEditorMod(t, t.TempDir(), editorModMissions)
	x := &MapInspector{}
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	s := editorEdits(t, x, "scenario/20.alm")
	for _, seam := range []any{new(ui.InspectionMapSet), new(ui.InspectionModSave), new(ui.InspectionModMaps), new(ui.InspectionModMapActions), new(ui.InspectionVariableLabels)} {
		if !s.Offers(reflect.TypeOf(seam).Elem()) {
			t.Errorf("the first game's map does not offer %T", seam)
		}
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(dir, "mission", "en", "map.alm"))
	if err != nil || !bytes.Equal(written, s.model.Bytes()) {
		t.Fatalf("the first game's map: %v", err)
	}
	if s.workspace == nil || s.workspace.Sections != "" || s.workspace.Project == nil {
		t.Fatalf("the first game's workspace %+v", s.workspace)
	}
}

// Save into the mod writes a second-game map unedited byte for byte.
func TestSecondProjectSaveIntoModKeepsTheMapBytes(t *testing.T) {
	_, dir, host := secondProject(t)
	target, err := host.SaveIntoMod()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, secondFixtureMap()) || !strings.HasPrefix(target, dir) {
		t.Fatalf("the saved map %s differs from the opened one: %v", target, err)
	}
}

// TestInstallLanguageByProfile pins that the language the editor reads from a
// profile's entry is the language the mod loader derives from its base id.
func TestInstallLanguageByProfile(t *testing.T) {
	profiles := append([]base.Profile{{}, base.Undetected()}, base.Profiles...)
	for _, p := range profiles {
		x := &MapInspector{archives: &Archives{Base: base.Match{Profile: p}}}
		if got, want := x.pageLanguage(), modrt.LanguageFor(p.ID); got != want {
			t.Errorf("%q: editor language %q, loader language %q", p.ID, got, want)
		}
	}
}
