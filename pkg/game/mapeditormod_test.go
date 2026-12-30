package game

import (
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func writeEditorProjectFixture(t *testing.T, e *ui.MapEditor) string {
	t.Helper()
	dir := writeEditorMod(t, t.TempDir(), "[[mission]]\nkey='first'\nnumber=25\nmap='first.alm'\nafter=20\nparty=[{character='npc22'}]\n[[mission]]\nkey='second'\nnumber=26\nmap='second.alm'\nafter=25\nparty=[{character='sellsword'}]\n")
	for _, name := range []string{"first.alm", "second.alm"} {
		writeTestPlayInput(t, filepath.Join(dir, name), e.Document().SourceBytes)
	}
	writeTestPlayInput(t, filepath.Join(dir, "main.star"), []byte("def init(game, settings):\n    game.data.add('data/characters.toml')\n    game.data.add('data/missions.toml')\n"))
	writeTestPlayInput(t, filepath.Join(dir, "data/characters.toml"), []byte("[[character]]\nkey='sellsword'\nrow='NPC06'\nname='sellsword.name'\n"))
	writeTestPlayInput(t, filepath.Join(dir, "text/en/strings.toml"), []byte("\"sellsword.name\"='Sellsword'\n"))
	writeTestPlayInput(t, filepath.Join(dir, ".author"), []byte("retained author note"))
	return dir
}

func TestEditorTestPlayRetainsTheWholeProjectAndUsesItsID(t *testing.T) {
	f, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	before := tree(t, dir)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("package", "gold", "73"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TestPlay(); err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(f.profile, TestPlayModID, "ambush")
	r, err := modrt.Load([]mod.Entry{mod.Load(private)}, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Missions.Missions) != 2 || r.Missions.Missions[0].Gold != 73 || r.Missions.Missions[1].After != 25 || len(r.Characters.Rows) != 1 {
		t.Fatal("test play lost declarations", r.Missions, r.Characters)
	}
	if tree(t, private)[".author"] != before[".author"] || !reflect.DeepEqual(tree(t, dir), before) || !s.Dirty() {
		t.Fatal("test play changed source or checkpoint")
	}
	if len(f.started) != 1 || !strings.Contains(strings.Join(f.started[0], "|"), "-mods|ambush|") {
		t.Fatal("wrong project launched", f.started)
	}
	writeTestPlayInput(t, filepath.Join(private, "foreign.txt"), []byte("not owned"))
	privateBefore := tree(t, private)
	if _, err := s.TestPlay(); err == nil || len(f.started) != 1 || !reflect.DeepEqual(privateBefore, tree(t, private)) {
		t.Fatal("test play replaced an unowned file")
	}
}

func TestEditorPartyRowsPreserveTemplateAndEmptyOnSaveAndReopen(t *testing.T) {
	f, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	// The mod's characters reach the catalog through the context the mod's
	// admitted fork builds over an install table; the save below runs the
	// fixture's table-less admission again.
	f.x.table = characterFront().Table
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	f.x.table = nil
	s := e.Document().Edits.(*mapInspectionEdits)
	f.x.mod.catalog = append(f.x.mod.catalog, mod.Character{Key: "npc22", Name: "Companion"})
	var named bool
	for _, field := range s.WorkspaceFields("package") {
		if field.Key == "party.0.character" {
			for _, c := range field.Choices {
				named = named || strings.Contains(c.Label, "Sellsword")
			}
		}
	}
	if !named {
		t.Fatal("declared character is absent from named picker")
	}
	set := func(key, value string) {
		t.Helper()
		if _, err := s.SetWorkspaceField("package", key, value); err != nil {
			t.Fatal(key, value, err)
		}
	}
	set("party.0.character", "sellsword")
	set("party.0.level", "2")
	set("party.0.weapon", "0")
	set("party.0.shield", "-1")
	set("party.0.armour", "1")
	set("party.0.add", "")
	if _, err := s.SetWorkspaceField("package", "party.1.character", "sellsword"); err == nil {
		t.Fatal("duplicate character accepted")
	}
	set("party.0.main_class", "mage")
	set("party.0.main_sex", "female")
	set("party.1.up", "")
	if s.workspace.Package.Party[1].Character != "sellsword" {
		t.Fatal("member move lost equipment row")
	}
	copyDir := filepath.Join(t.TempDir(), "ambush")
	if _, err := s.saveWorkspacePackage(copyDir); err != nil {
		t.Fatal(err)
	}
	m := loadWorkspaceMod(t, f.root, copyDir, 0)
	if len(m.Party) != 2 {
		t.Fatal(m.Party)
	}
	g := m.Party[1]
	if g.Character != "sellsword" || g.MainClass != "mage" || g.MainSex != "female" || g.Level != 2 || g.Weapon == nil || *g.Weapon != "" || g.Shield != nil || g.Armour == nil || len(g.Armour) != 0 {
		t.Fatal("optional equipment changed", m.Party)
	}
	set("party.1.character", "-1")
	if _, err := s.SetWorkspaceField("package", "party.0.character", "-1"); err == nil {
		t.Fatal("two hero rows for a female mage accepted")
	}
	if _, err := s.SetWorkspaceField("package", "party.1.level", "3"); err == nil {
		t.Fatal("hero level accepted")
	}
	if _, err := s.saveWorkspacePackage(copyDir); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(copyDir, mod.MissionsFile))
	if err != nil || !bytes.Contains(written, []byte(`hero = true, main_class = "mage", main_sex = "female"`)) {
		t.Fatalf("hero conditions: %v\n%s", err, written)
	}
	m = loadWorkspaceMod(t, f.root, copyDir, 0)
	if len(m.Party) != 2 || !reflect.DeepEqual(m.Party[1], mod.GuestMember{Hero: true, MainClass: "mage", MainSex: "female"}) {
		t.Fatalf("reopened hero: %+v", m.Party)
	}
	var selected bool
	for _, field := range s.WorkspaceFields("package") {
		switch field.Key {
		case "party.1.character":
			selected = field.Value == -1 && fieldLabel(field) == f.x.wordChoice(-1, "editor.testparty.hero").Label
		case "party.1.level", "party.1.weapon", "party.1.shield", "party.1.armour", "party.1.pack", "party.1.wear":
			t.Errorf("hero offers %s", field.Key)
		}
	}
	if !selected {
		t.Fatal("main hero missing from the reopened picker")
	}
	set("party.1.main_sex", "0")
	set("party.0.main_class", "fighter")
	set("party.0.character", "-1")
	if _, err := s.SetWorkspaceField("package", "party.0.main_class", "0"); err == nil {
		t.Fatal("widening a hero row to overlap the other accepted")
	}
	set("party.0.character", "npc22")
	set("party.0.main_class", "0")
	set("party.1.character", "sellsword")
	if g := s.workspace.Package.Party[1]; g.Hero || g.Character != "sellsword" {
		t.Fatalf("changing back to a character left %+v", g)
	}
	set("party.1.main_class", "0")
	for len(s.workspace.Package.Party) < mod.MaxGuestParty {
		n := len(s.workspace.Package.Party)
		s.inspector.mod.catalog = append(s.inspector.mod.catalog, mod.Character{Key: fmt.Sprintf("extra%d", n)})
		set("party.0.add", "")
	}
	if _, err := s.SetWorkspaceField("package", "party.0.add", ""); err == nil {
		t.Fatal("ninth party member accepted")
	}
}

func TestEditorPackageAdmissionRefusesAnUnresolvedPartyBeforeWritingOrStarting(t *testing.T) {
	f, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("package", "party.0.character", "missing"); err != nil {
		t.Fatal(err)
	}
	f.x.table = characterFront().Table
	before := f.x.table.Humans
	parent := t.TempDir()
	for name, action := range map[string]func() (string, error){"Save": func() (string, error) { return s.saveWorkspacePackage(filepath.Join(parent, "ambush")) }, "F5": s.TestPlay} {
		if _, err := action(); err == nil || !strings.Contains(err.Error(), "not in the character catalog") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if len(tree(t, parent)) != 0 || len(tree(t, f.profile)) != 0 || len(f.started) != 0 || !reflect.DeepEqual(before, f.x.table.Humans) || len(f.x.table.Mods.Characters) != 0 {
		t.Fatal("refused admission wrote files, started, or changed the inspector table")
	}
}

func TestEditorImportedPartySurvivesWorkspaceProjection(t *testing.T) {
	f, e := workspaceFixture(t)
	dir := writeEditorMod(t, t.TempDir(), "[[mission]]\nkey = 'first'\nnumber = 25\nmap = 'map.alm'\nafter = 20\nparty = [{character = 'npc22', weapon = '', armour = []}]\n")
	writeTestPlayInput(t, filepath.Join(dir, "map.alm"), e.Document().SourceBytes)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	m := s.workspace.Package.mission(s.model.Bytes(), s.workspace.Pages, s.place())
	if len(m.Party) != 1 || m.Party[0].Weapon == nil || m.Party[0].Armour == nil {
		t.Fatalf("workspace discarded party: members=%d guest=%d", len(m.Party), m.Guest)
	}
	p := editorPackageSpec{Kind: mod.MissionReplace, Number: 20, Guest: 22, Gold: 50, Adjust: []mod.Adjustment{{Character: mod.PartyHero}}}
	m = p.mission(nil, nil, mod.MissionPlace{})
	if missionLanding(m) != 0 || m.Companion() != 22 || m.Gold != 50 || len(m.Adjust) != 1 {
		t.Fatalf("replacement lost its companion or adjustments: %+v", m)
	}
	_ = f
}

func TestEditorModMissionOrderAndHistorySurviveMapSwitches(t *testing.T) {
	_, e := workspaceFixture(t)
	folder := filepath.Join(t.TempDir(), "authored-map")
	if err := workspaceField(e, "package", 0, folder); err != nil {
		t.Fatal(err)
	}
	loose := filepath.Join(t.TempDir(), "second.alm")
	writeTestPlayInput(t, loose, e.Document().SourceBytes)
	_ = e.Key("escape")
	if err := e.Open(loose); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Document().Edits.(*mapInspectionEdits).AddToMod(folder); err != nil {
		t.Fatal(err)
	}
	if err := e.NextModPage(); err != nil {
		t.Fatal(err)
	}
	if !e.FocusModField("add") {
		t.Fatal("missing Add open map")
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if len(s.workspace.Project.Missions) != 2 {
		t.Fatal("Add did not snapshot the open map")
	}
	if err := e.Key("savemod"); err != nil {
		t.Fatal(err)
	}
	second := s.workspace.Project.Missions[1]
	if err := e.Key("cardup"); err != nil {
		t.Fatal(err)
	}
	if got := s.workspace.Project.Missions[0]; got.Number != second.Number || got.After != second.After {
		t.Fatal("list move relinked the chain")
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if s.workspace.Project.Missions[1].Number != second.Number {
		t.Fatal("undo did not restore order")
	}
	// The first mission's map opens beside the second; each keeps its history.
	if err := workspaceField(e, "package", 9, "1"); err != nil {
		t.Fatal(err)
	}
	first := e.Document().Edits.(*mapInspectionEdits)
	if first == s || e.OpenMapCount() != 2 || first.workspace.Project.Selected != 0 {
		t.Fatal("the first mission did not open beside the second")
	}
	// A new row plays the main party; a companion's row takes gold.
	if _, err := first.SetWorkspaceField("package", "landing", "0"); err != nil {
		t.Fatal(err)
	}
	if err := workspaceField(e, "package", 8, "73"); err != nil {
		t.Fatal(err)
	}
	title := first.workspace.Package.Title
	if _, err := first.SetWorkspaceField("package", "title", "New title"); err != nil {
		t.Fatal(err)
	}
	if err := workspaceField(e, "package", 9, "2"); err != nil {
		t.Fatal(err)
	}
	if e.Document().Edits != s || e.OpenMapCount() != 2 {
		t.Fatal("the second mission opened a second tab of its map")
	}
	if _, err := s.SetWorkspaceField("package", "author", "Other tab"); err != nil {
		t.Fatal(err)
	}
	if !e.Dirty() || s.workspace.Project.Missions[0].Gold != 73 {
		t.Fatal("switch hid a pending edit")
	}
	if err := workspaceField(e, "package", 9, "1"); err != nil {
		t.Fatal(err)
	}
	if e.Document().Edits != first {
		t.Fatal("the first mission's tab was not shown again")
	}
	if _, err := first.Undo(); err != nil || first.workspace.Package.Title != title || first.workspace.Package.Manifest.Title != title || first.workspace.Package.Manifest.Author != "Other tab" {
		t.Fatal("Undo lost the title step after switching tabs", err)
	}
	if _, err := first.Redo(); err != nil || first.workspace.Package.Title != "New title" {
		t.Fatal("Redo lost the title step", err)
	}
	if _, err := first.Undo(); err != nil {
		t.Fatal(err)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if first.workspace.Package.Gold != 0 || first.workspace.Project.Selected != 0 {
		t.Fatal("undo did not restore the edited mission")
	}
	if err := e.Key("redo"); err != nil {
		t.Fatal(err)
	}
	if first.workspace.Project.Missions[0].Gold != 73 {
		t.Fatal("redo lost the edit")
	}
	if _, err := first.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if !e.Dirty() {
		t.Fatal("undo after Save did not mark project dirty")
	}
}

// heroFields are the mission page's class, sex, carry and off fields by key.
func heroFields(s *mapInspectionEdits) map[string]ui.InspectionField {
	out := map[string]ui.InspectionField{}
	for _, f := range s.WorkspaceFields("package") {
		switch f.Key {
		case "class", "sex", "carry", "off":
			out[f.Key] = f
		}
	}
	return out
}

// The mission page shows the row's class, sex, carry and off keys; class and
// sex are draft edits with undo that the project writer saves, and a key the
// row does not set stays out of the table.
func TestEditorMissionPageEditsClassAndSexAndShowsCarryAndOff(t *testing.T) {
	f, e := workspaceFixture(t)
	decl := "[[mission]]\nkey = 'first'\nnumber = 25\nmap = 'maps/first.alm'\nafter = 20\nclass = 'mage'\nparty = [{character = 'npc22'}]\n"
	dir := writeEditorMod(t, t.TempDir(), decl)
	writeTestPlayInput(t, filepath.Join(dir, "maps", "first.alm"), e.Document().SourceBytes)
	s := selectProject(t, f, e, dir, "maps/first.alm")
	fields := heroFields(s)
	// A mission that is on carries no "Switched off: No" line: only a row a
	// file switches off says so.
	if _, shown := fields["off"]; fields["class"].Value != 2 || fields["sex"].Value != 0 || shown {
		t.Fatalf("mission page fields %+v", fields)
	}
	if c, carried := fields["carry"]; !carried || !c.ReadOnly {
		t.Fatal("a party of one installed character shows no read-only join line")
	}
	if _, err := s.SetWorkspaceField("package", "sex", "2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "class", "0"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "class", "rogue"); err == nil {
		t.Fatal("an unknown class was accepted")
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	if p := s.workspace.Package; p.Class != "mage" || p.Sex != "female" {
		t.Fatalf("undo left class %q sex %q", p.Class, p.Sex)
	}
	if err := e.Key("redo"); err != nil {
		t.Fatal(err)
	}
	edited := heroFields(s)
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	table, err := os.ReadFile(filepath.Join(dir, "data", "missions.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(table, []byte(`sex = "female"`)) || bytes.Contains(table, []byte("class")) || bytes.Contains(table, []byte("carry")) || bytes.Contains(table, []byte("off")) {
		t.Fatalf("saved table:\n%s", table)
	}
	if m := loadWorkspaceMod(t, f.root, dir, 0); m.Class != "" || m.Sex != "female" {
		t.Fatalf("reloaded class %q sex %q", m.Class, m.Sex)
	}
	g, reopened := workspaceFixture(t)
	if got := heroFields(selectProject(t, g, reopened, dir, "maps/first.alm")); !reflect.DeepEqual(got, edited) {
		t.Fatalf("reopened fields %+v, want %+v", got, edited)
	}
}

// A new guest mission plays the main party and shows no carry line; with one
// companion chosen it joins him at the next town: the page shows that carry
// line, and its class and sex choices name no word.
func TestEditorNewGuestMissionShowsItsCarryLine(t *testing.T) {
	_, e := workspaceFixture(t)
	if err := workspaceField(e, "package", 0, filepath.Join(t.TempDir(), "authored-map")); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if landing, _ := missionPageField(t, s, "landing"); landing.Value != 2 || !s.workspace.Package.MainParty {
		t.Fatalf("the new guest mission lands %+v", landing)
	}
	if _, carried := heroFields(s)["carry"]; carried {
		t.Fatal("the main party shows a carry line")
	}
	if _, err := s.SetWorkspaceField("package", "landing", "0"); err != nil {
		t.Fatal(err)
	}
	fields := heroFields(s)
	if c := fields["carry"]; !c.ReadOnly || c.TextValue != "in town 30" || fields["class"].Value != 0 || fields["sex"].Value != 0 {
		t.Fatalf("new guest mission fields %+v", fields)
	}
}

func TestEditorAddOpenMapRetainsBothLanguageTreesAndItsPendingPage(t *testing.T) {
	for _, attached := range []bool{false, true} {
		t.Run(fmt.Sprintf("attached=%t", attached), func(t *testing.T) {
			f, e := workspaceFixture(t)
			working := filepath.Join(t.TempDir(), "authored-map")
			if attached {
				if err := workspaceField(e, "package", 0, working); err != nil {
					t.Fatal(err)
				}
			}
			loose := filepath.Join(t.TempDir(), "second.alm")
			writeTestPlayInput(t, loose, e.Document().SourceBytes)
			for name, body := range map[string]string{"en/event01.txt": "English", "ru/event01.txt": "Russian", "title.txt": "Common"} {
				writeTestPlayInput(t, filepath.Join(mapTextFolder(loose), filepath.FromSlash(name)), []byte(body))
			}
			before := tree(t, filepath.Dir(loose))
			if e.ModWindowOpen() {
				_ = e.Key("escape")
			}
			if err := e.Open(loose); err != nil {
				t.Fatal(err)
			}
			workspacePage(t, e, "event01.txt", "Pending English")
			s := e.Document().Edits.(*mapInspectionEdits)
			if attached {
				if _, err := s.AddToMod(working); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.SetWorkspaceField("package", "add", ""); err != nil {
				t.Fatal(err)
			}
			if _, err := s.saveWorkspacePackage(working); err != nil {
				t.Fatal(err)
			}
			index := 0
			if attached {
				index = 1
			}
			m := loadWorkspaceMod(t, f.root, working, index)
			if string(m.TextFiles["event01.txt"]) != "Pending English" || string(m.TextFiles["title.txt"]) != "Common" {
				t.Fatal("Add lost open-map pages", m.TextFiles)
			}
			root := mod.MissionPlace{Map: m.Map}.Pages("")
			if tree(t, working)[root+"/ru/event01.txt"] != "Russian" || !reflect.DeepEqual(before, tree(t, filepath.Dir(loose))) {
				t.Fatal("Add lost the other language or changed source")
			}
		})
	}
}

func TestEditorMissionSelectionResolvesPagesForDeclarationsSharingAMap(t *testing.T) {
	_, e := workspaceFixture(t)
	dir := writeEditorMod(t, t.TempDir(), "[[mission]]\nkey='first'\nnumber=25\nmap='shared.alm'\ntexts='one'\nafter=20\nparty=[{character='npc22'}]\n[[mission]]\nkey='second'\nnumber=26\nmap='shared.alm'\ntexts='two'\nafter=25\nparty=[{character='npc22'}]\n")
	writeTestPlayInput(t, filepath.Join(dir, "shared.alm"), e.Document().SourceBytes)
	writeTestPlayInput(t, filepath.Join(dir, "one/title.txt"), []byte("One"))
	writeTestPlayInput(t, filepath.Join(dir, "two/title.txt"), []byte("Two"))
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.activateWorkspaceMission(2, true); err != nil {
		t.Fatal(err)
	}
	if string(s.workspace.Pages["title.txt"]) != "Two" {
		t.Fatal("shared map selected the other declaration's pages")
	}
	if _, err := s.activateWorkspaceMission(1, true); err != nil {
		t.Fatal(err)
	}
	if string(s.workspace.Pages["title.txt"]) != "One" {
		t.Fatal("shared map did not restore its own pages")
	}
}

func TestEditorRemovingAMissionOpensItsSuccessorWithoutOverwritingItsMap(t *testing.T) {
	f, e := workspaceFixture(t)
	builtCampaign(t, f)
	first := bytes.Clone(e.Document().SourceBytes)
	second := bytes.Clone(first)
	offset := inspectionSectionOffsets(t, second)[0]
	copy(second[offset+0x30:], []byte("Second"))
	dir := writeEditorMod(t, t.TempDir(), "[[mission]]\nkey='first'\nnumber=25\nmap='first.alm'\nafter=20\nparty=[{character='npc22'}]\n[[mission]]\nkey='second'\nnumber=26\nmap='second.alm'\nafter=25\nparty=[{character='npc22'}]\n")
	writeTestPlayInput(t, filepath.Join(dir, "first.alm"), first)
	writeTestPlayInput(t, filepath.Join(dir, "second.alm"), second)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("package", "remove", ""); err == nil {
		t.Fatal("removed a chain link without confirmation")
	}
	doc, err := s.SetWorkspaceField("package", "remove", "confirmed")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(doc.SourceBytes, second) || s.workspace.Package.After != 20 {
		t.Fatal("removal lost the successor map or reconnect")
	}
	copyDir := filepath.Join(t.TempDir(), "ambush")
	if _, err := s.saveWorkspacePackage(copyDir); err != nil {
		t.Fatal(err)
	}
	if got := loadWorkspaceMod(t, s.inspector.archives.Root, copyDir); !bytes.Equal(got.MapBytes, second) {
		t.Fatal("Save replaced the remaining map with the removed map")
	}
}

func TestEditorRemovingOnlyGuestMissionsReconnectsSuccessors(t *testing.T) {
	for _, kind := range []string{"replace", "off", "guest", "guest-without-successor"} {
		t.Run(kind, func(t *testing.T) {
			f, e := workspaceFixture(t)
			declarations := "[[mission]]\nkind = 'replace'\nkey = 'swap'\nnumber = 20\nmap = 'swap.alm'\n"
			after := 20
			if strings.HasPrefix(kind, "guest") {
				declarations = "[[mission]]\nkey = 'swap'\nnumber = 26\nmap = 'swap.alm'\nafter = 20\nparty = [{character = 'npc22'}]\n"
				if kind == "guest" {
					after = 26
				} else {
					declarations = strings.Replace(declarations, "after = 20", "after = 25", 1)
				}
			}
			declarations += fmt.Sprintf("\n[[mission]]\nkey = 'first'\nnumber = 25\nmap = 'first.alm'\nafter = %d\nparty = [{character = 'npc22'}]\n", after)
			dir := writeEditorMod(t, t.TempDir(), declarations)
			for _, name := range []string{"swap.alm", "first.alm"} {
				writeTestPlayInput(t, filepath.Join(dir, name), e.Document().SourceBytes)
			}
			source := bytes.Clone(e.Document().SourceBytes)
			f.x.archives.Containers.Overlay("scenario/20.alm", func() ([]byte, error) { return bytes.Clone(source), nil })
			if err := workspaceField(e, "package", 0, dir); err != nil {
				t.Fatal(err)
			}
			copyDir := filepath.Join(t.TempDir(), "ambush")
			if err := workspaceField(e, "package", 0, copyDir); err != nil {
				t.Fatal(err)
			}
			s := e.Document().Edits.(*mapInspectionEdits)
			if kind == "off" {
				s.workspace.Project.Missions[0].Off = true
				s.workspace.Project.Missions[0].Kind = mod.MissionGuest
				s.workspace.Project.Selected = 0
				s.workspace.Package = modPackageSpec(s.workspace.Project.Missions[0], s.workspace.Package)
			}
			builtCampaign(t, f)
			_, err := s.SetWorkspaceField("package", "remove", "")
			// Every removal asks first and changes nothing until it is
			// answered; the guest mission's also keeps the links it would
			// reconnect.
			if _, ok := err.(*ui.WorkspaceConfirmation); !ok || len(s.workspace.Project.Missions) != 2 {
				t.Fatalf("%s: the removal did not ask without changing the mod: %v", kind, err)
			}
			if kind == "guest" && s.workspace.Project.Missions[1].After != 26 {
				t.Fatalf("guest reconnect changed links before the answer: %+v", s.workspace.Project.Missions[1])
			}
			_, err = s.SetWorkspaceField("package", "remove", "confirmed")
			if err != nil {
				t.Fatalf("remove %s: %v", kind, err)
			}
			if len(s.workspace.Project.Missions) != 1 || s.workspace.Package.After != 20 {
				t.Fatal("removal changed the campaign link", s.workspace.Package)
			}
			if _, err := s.SaveIntoMod(); err != nil {
				t.Fatal(err)
			}
			if m := loadWorkspaceMod(t, f.root, copyDir); m.After != 20 {
				t.Fatal("saved successor lost campaign link", m)
			}
		})
	}
}

func TestEditorCopiesTheWholeHandwrittenModWithoutChangingAnySourceFile(t *testing.T) {
	f, e := workspaceFixture(t)
	declarations := "# keep author layout\r\n[[mission]]\r\nkey = 'first'\r\nnumber = 25\r\nmap = 'mission/{lang}/first.alm'\r\nafter = 20\r\nparty = [{character = 'npc22', weapon = '', armour = []}] # empty\r\n\r\n[[mission]]\r\nkey = 'second'\r\nnumber = 26\r\nmap = 'mission/{lang}/second.alm'\r\nafter = 25\r\nparty = [{character = 'sellsword'}]\r\n"
	dir := writeEditorMod(t, t.TempDir(), declarations)
	for _, name := range []string{"mission/en/first.alm", "mission/ru/first.alm", "mission/en/second.alm", "mission/ru/second.alm"} {
		writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(name)), e.Document().SourceBytes)
	}
	for name, value := range map[string]string{".author": "hidden note", "data/characters.toml": "[[character]]\nkey = 'sellsword'\nrow = 'NPC06'\n", "mission/text/ru/event01.txt": "Русский", "mission/text/en/event01.txt": "English", "notes.txt": "retain bytes"} {
		writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(name)), []byte(value))
	}
	before := tree(t, dir)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	copyDir := filepath.Join(t.TempDir(), "ambush")
	if err := workspaceField(e, "package", 0, copyDir); err != nil {
		t.Fatal(err)
	}
	// The copy writes the tree's layout: each map moves from mission/ to maps/
	// and only its map line changes; every other file keeps its name and bytes.
	migrated := strings.ReplaceAll(declarations, "map = 'mission/{lang}/", "map = \"maps/{lang}/")
	migrated = strings.ReplaceAll(migrated, ".alm'\r\n", ".alm\"\r\n")
	migrated = strings.ReplaceAll(migrated, "party = [{character = 'sellsword'}]", "party = \"sellsword\"")
	copied := tree(t, copyDir)
	for name, want := range before {
		at := name
		if strings.HasSuffix(name, ".alm") {
			at = "maps/" + strings.TrimPrefix(name, "mission/")
		}
		if name == mod.MissionsFile {
			want = migrated
		}
		if got, ok := copied[at]; !ok || got != want {
			t.Errorf("copy changed %s", name)
		}
	}
	if _, owned := copied[editorPackageRecord]; len(copied) != len(before)+1 || !owned {
		t.Errorf("the copy holds %d files, the source %d", len(copied), len(before))
	}
	if !reflect.DeepEqual(before, tree(t, dir)) {
		t.Fatal("copy changed source")
	}
	if err := workspaceField(e, "package", 8, "73"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Document().Edits.(*mapInspectionEdits).SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(copyDir, mod.MissionsFile))
	if err != nil {
		t.Fatal(err)
	}
	want := migrated
	if !bytes.Contains(written, []byte("gold = 73")) || !bytes.Contains(written, []byte(want[strings.Index(want, "[[mission]]\r\nkey = 'second'"):])) {
		t.Fatal("save lost unselected declarations")
	}
	entries, err := mod.Resolve(filepath.Dir(copyDir), []string{"ambush"})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := modrt.Load(entries, BaseID(InspectInstall(f.root)), nil, modrt.Options{})
	if err != nil || len(loaded.Missions.Missions) != 2 {
		t.Fatalf("normal loader: %v", err)
	}
	writeTestPlayInput(t, filepath.Join(copyDir, "notes.txt"), []byte("external edit"))
	unchanged := tree(t, copyDir)
	if _, err := e.Document().Edits.(*mapInspectionEdits).SaveIntoMod(); err != nil {
		t.Fatalf("unwritten external edit: %v", err)
	}
	if !reflect.DeepEqual(unchanged, tree(t, copyDir)) {
		t.Fatal("no-op save wrote files")
	}
}

func builtCampaign(t *testing.T, f *testPlayFixture) {
	t.Helper()
	f.x.table = companionTable(t)
	f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return testPlayRegistry(), nil })
}

// linkedRows are three campaign missions, each linked by the one before it.
const linkedRows = "[[mission]]\nkind='replace'\nkey='m20'\nnumber=20\nmap='first.alm'\nAutoGetMission=21\n[[mission]]\nkind='campaign'\nkey='m21'\nnumber=21\nmap='first.alm'\nAutoGetMission=22\n[[mission]]\nkind='campaign'\nkey='m22'\nnumber=22\nmap='second.alm'\n"

// playLinkedMission test-plays the second mission of rows with the hero
// chosen and answers the started line and the copy as the game's load admits
// it: modrt.Load, SetMods and SetModData.
func playLinkedMission(t *testing.T, rows string) (*testPlayFixture, string, mod.MissionData) {
	t.Helper()
	f, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	writeTestPlayInput(t, filepath.Join(dir, "data", "missions.toml"), []byte(rows))
	original := bytes.Clone(e.Document().SourceBytes)
	f.x.archives.Containers.Overlay("scenario/20.alm", func() ([]byte, error) { return bytes.Clone(original), nil })
	f.x.table = characterFront().Table
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	d, err := s.activateWorkspaceMission(2, true)
	if err != nil {
		t.Fatal(err)
	}
	s = d.Edits.(*mapInspectionEdits)
	cards := s.TestPlayCards(0)
	if len(cards) == 0 {
		t.Fatal("the party window offers no card")
	}
	choice := make([]ui.TestPlayMember, len(cards))
	choice[0].On = true
	line, err := s.TestPlayParty(0, choice)
	if err != nil || len(f.started) != 1 {
		t.Fatalf("a mission row problem refused test play: %v starts=%d", err, len(f.started))
	}
	r, err := modrt.Load([]mod.Entry{mod.Load(filepath.Join(f.profile, TestPlayModID, "ambush"))}, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	front, _, err := f.x.admittedFork(r, nil)
	if err != nil || front == nil {
		t.Fatalf("the game refuses the test copy: %v", err)
	}
	return f, line, front.Table.Mods.Missions
}

// A campaign mission another one links plays with a chosen party under a row
// beside the author's: the game loads the copy with every author's row.
func TestTestPlayOfALinkedMissionKeepsTheAuthorsRows(t *testing.T) {
	f, line, got := playLinkedMission(t, linkedRows)
	if !strings.Contains(line, "mission 21") || strings.Contains(line, "Warning: ") {
		t.Errorf("the started line names another mission or warns of the test play's own row: %q", line)
	}
	if len(got.Missions) != 4 {
		t.Fatalf("the copy holds %d missions, want the author's 3 and the played one", len(got.Missions))
	}
	for i, want := range []struct{ key, links string }{{"m20", "21"}, {"m21", "22"}, {"m22", ""}} {
		m, links := got.Missions[i], ""
		for _, l := range m.AutoLinks() {
			links += strconv.Itoa(l.Mission)
		}
		if m.Key != want.key || m.Number != 20+i || links != want.links || len(m.Party) != 0 {
			t.Errorf("the author's row %s is %s, number %d, links %q, party %+v", want.key, m.Key, m.Number, links, m.Party)
		}
	}
	played := got.Missions[3]
	if n, _ := startedFlag(f, "mission"); n != strconv.Itoa(played.Number) || played.Map != got.Missions[1].Map || len(played.Party) != 1 || !played.Party[0].Hero {
		t.Errorf("mission %s started; the played row is %d, map %s, party %+v", n, played.Number, played.Map, played.Party)
	}
}

// A link of the author's to a mission that does not exist is one warning at
// its line in the author's file; the copy loads without the link.
func TestEditorTestPlayWarnsOfAMissionRowProblemAndStarts(t *testing.T) {
	_, line, got := playLinkedMission(t, linkedRows+"AutoGetMission=99\n")
	if strings.Count(line, "Warning: ") != 1 || !strings.Contains(line, "data/missions.toml:18: AutoGetMission names unknown mission 99") {
		t.Fatalf("the started line does not warn of the link: %q", line)
	}
	if len(got.Missions) != 4 || got.Missions[2].Key != "m22" || got.Missions[2].SetsLink() {
		t.Fatalf("the copy holds %d missions", len(got.Missions))
	}
}
