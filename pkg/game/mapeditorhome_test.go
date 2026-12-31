package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// homeMarksOf is the home row's unsaved work as the host lists it: the open
// map first, then the parts of the mod.
func homeMarksOf(s *mapInspectionEdits) string {
	var out []string
	if s.MapDirty() {
		out = append(out, "map")
	}
	for _, p := range s.UnsavedParts() {
		out = append(out, p.Page+p.Name)
	}
	return strings.Join(out, " ")
}

// homeCall runs a tool of the command interface and answers its text, whether
// it was refused, and the home row after it.
func homeCall(t *testing.T, e *ui.MapEditor) func(string, any) (string, bool, map[string]any) {
	tool, _ := editorMCP(t, e)
	return func(name string, args any) (string, bool, map[string]any) {
		t.Helper()
		r := tool(name, args)
		var state struct {
			Home map[string]any `json:"home"`
		}
		if err := json.Unmarshal([]byte(tool("state", map[string]any{}).Content[0].Text), &state); err != nil {
			t.Fatal(err)
		}
		return r.Content[0].Text, r.IsError, state.Home
	}
}

// Every map has one home and one save. In a mod Save writes the map and its
// texts and leaves the mod's other work unsaved, and Save mod writes it all.
// A map of no mod closes the mod, whose unsaved work is written first, and is
// saved over its own file. Added to a mod, or made into one, it is that mod's
// and its first file stays; an undo takes back what the map holds, never where
// it lies.
func TestAMapIsSavedInItsOneHome(t *testing.T) {
	f, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	raw := bytes.Clone(e.Document().SourceBytes)
	own := filepath.Join(t.TempDir(), "own.alm")
	writeTestPlayInput(t, own, raw)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	_ = e.Key("escape")
	edits := func() *mapInspectionEdits { return e.Document().Edits.(*mapInspectionEdits) }
	key := func(name string) {
		t.Helper()
		if err := pastNotice(e, name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	change := func(name string) {
		t.Helper()
		if err := workspaceField(e, "metadata", 0, name); err != nil {
			t.Fatal(err)
		}
		workspacePage(t, e, "event01.txt", "Page of "+name)
		_ = e.Key("escape")
	}
	mods := func() string { return tree(t, dir)["data/globals.toml"] }

	s := edits()
	change("First")
	if _, err := s.SetWorkspaceField(ui.ModGlobalsScope, ui.GlobalNewKey, ""); err != nil {
		t.Fatal(err)
	}
	if got := homeMarksOf(s); got != "map globals" {
		t.Fatalf("the marks before the save are %q", got)
	}
	key("saveas")
	if got := homeMarksOf(s); got != "globals" || mods() != "" {
		t.Fatalf("after Save the marks are %q, the mod's globals on the disk %q", got, mods())
	}
	if b, err := os.ReadFile(s.source); err != nil || !bytes.Equal(b, mustSaveBytes(t, s)) || !strings.HasPrefix(s.source, dir) {
		t.Fatalf("Save did not write the map in the mod at %s: %v", s.source, err)
	}
	if page, _ := os.ReadFile(filepath.Join(mapTextFolder(s.source), s.inspector.pageLanguage(), "event01.txt")); string(page) != "Page of First" {
		t.Fatalf("Save wrote the page %q", page)
	}
	key("savemod")
	if got := homeMarksOf(s); got != "" || mods() == "" || e.Dirty() {
		t.Fatalf("after Save mod the marks are %q, the globals %q", got, mods())
	}

	// The mod's unsaved work is written before a map of no mod closes it.
	change("Second")
	if _, err := s.SetWorkspaceField("package", "description", "Told on the way out"); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(own); err != nil {
		t.Fatal(err)
	}
	outside := edits()
	if f.x.mod != nil || outside.HomeMod() != "" || outside.ModTarget() != "" {
		t.Fatalf("the open map of no mod has the mod %q", outside.HomeMod())
	}
	if !strings.Contains(tree(t, dir)[mod.ManifestName], "Told on the way out") {
		t.Fatal("the mod closed without its last change")
	}
	left := tree(t, dir)
	change("Third")
	key("saveas")
	if b, _ := os.ReadFile(own); !bytes.Equal(b, mustSaveBytes(t, outside)) || e.Dirty() {
		t.Fatal("Save did not write the map's own file")
	}
	same := func(want map[string]string) bool {
		now := tree(t, dir)
		for name, b := range want {
			if now[name] != b {
				return false
			}
		}
		return len(now) == len(want)
	}
	if !same(left) {
		t.Fatal("the save of a map of no mod changed the closed mod")
	}

	// Added to the mod, the copy is the open map and the first file stays.
	places, err := outside.ModPlaces(dir)
	if err != nil || len(places) == 0 || places[0].Own != own {
		t.Fatalf("the mods to add the map to: %+v, %v", places, err)
	}
	kept, _ := os.ReadFile(own)
	if _, err := outside.AddToMod(filepath.Join(t.TempDir(), "none")); err == nil || outside.source != own || e.Dirty() {
		t.Fatalf("a mod that is not there took the map: %v, source %s, unsaved %v", err, outside.source, e.Dirty())
	}
	if _, err := outside.AddToMod(dir); err != nil {
		t.Fatal(err)
	}
	if outside.source != places[0].Copy || outside.HomeMod() == "" || outside.Dirty() {
		t.Fatalf("the copy lies at %s, promised %s; mod %q, unsaved %v", outside.source, places[0].Copy, outside.HomeMod(), outside.Dirty())
	}
	change("Fourth")
	key("saveas")
	if b, _ := os.ReadFile(places[0].Copy); !bytes.Equal(b, mustSaveBytes(t, outside)) {
		t.Fatal("Save after the move did not write the copy")
	}
	if b, _ := os.ReadFile(own); !bytes.Equal(b, kept) {
		t.Fatal("the map's first file changed after the move")
	}

	// A copy outside the mod leaves the open map in it.
	aside := filepath.Join(filepath.Dir(own), "aside.alm")
	if _, err := outside.SaveAs(aside); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(aside); !bytes.Equal(b, mustSaveBytes(t, outside)) || outside.source != places[0].Copy || outside.HomeMod() == "" {
		t.Fatalf("after the copy the open map is %s of mod %q", outside.source, outside.HomeMod())
	}

	// Every undo keeps the place; Save writes the undone map there.
	undone := func(s *mapInspectionEdits, place string) {
		t.Helper()
		steps := 0
		for ; s.CanUndo(); steps++ {
			if err := e.Key("undo"); err != nil {
				t.Fatal(err)
			}
			if s.source != place || s.HomeMod() == "" {
				t.Fatalf("undo %d moved the map to %s of mod %q", steps+1, s.source, s.HomeMod())
			}
		}
		if steps == 0 {
			t.Fatal("no step to undo")
		}
		change("After undo")
		key("saveas")
		if b, _ := os.ReadFile(place); !bytes.Equal(b, mustSaveBytes(t, s)) || s.MapDirty() {
			t.Fatalf("Save after the undo did not write %s", place)
		}
		if b, _ := os.ReadFile(own); !bytes.Equal(b, kept) {
			t.Fatal("the map's first file changed after an undo")
		}
	}
	undone(outside, places[0].Copy)
	for _, act := range []func(*mapInspectionEdits) error{
		func(s *mapInspectionEdits) error { _, err := s.MakeMod(); return err },
		func(s *mapInspectionEdits) error { // New mod
			if err := s.prepareWorkspace(); err != nil {
				return err
			}
			s.workspace.Package.ID, s.workspace.Package.Title = "fresh", "Fresh"
			_, err := s.createNewMod()
			return err
		},
	} {
		f.x.testPlay.ModsFolder = filepath.Join(t.TempDir(), "mods")
		if err := e.Open(own); err != nil {
			t.Fatal(err)
		}
		s := edits()
		change("Unsaved")
		// A move that breaks half way leaves no folder and no change.
		if _, err := s.changeHome(func(made *madeFolders) (string, error) {
			if _, err := s.makeMod(made); err != nil {
				t.Fatal(err)
			}
			return "", errors.New("the disk is full")
		}); err == nil || s.source != own || f.x.mod != nil || !s.Dirty() {
			t.Fatalf("after a broken move: %v, source %s, unsaved %v", err, s.source, s.Dirty())
		}
		if _, err := os.Lstat(f.x.testPlay.ModsFolder); !os.IsNotExist(err) {
			t.Fatalf("the broken move left the mods folder: %v", err)
		}
		if err := act(s); err != nil {
			t.Fatal(err)
		}
		if f.x.mod == nil || s.source == own || s.Dirty() || strings.HasSuffix(f.x.mod.dir, "-2") {
			t.Fatalf("the new mod's map lies at %s, unsaved %v", s.source, s.Dirty())
		}
		undone(s, s.source)
	}

	// A renamed mission marks Missions alone; a renamed item marks Items.
	g, w := workspaceFixture(t)
	g.x.table = fixtureItemTable(10, 5, 5)
	itemIcons(g.x)
	modDir := writeEditorMod(t, t.TempDir(), "[[mission]]\nkey = 'first'\nnumber = 25\nmap = 'maps/first.alm'\nafter = 20\nparty = [{character = 'npc22'}]\n")
	writeTestPlayInput(t, filepath.Join(modDir, "maps", "first.alm"), w.Document().SourceBytes)
	ms := selectProject(t, g, w, modDir, "maps/first.alm")
	setItems(t, ms, itemsNewArmour, installValue(t, g.x, "Soft Mail"))
	setItems(t, ms, "item.armour.name.en", "Old Mail")
	if _, err := ms.SetWorkspaceField("package", missionTitleKey+".en", "Old Title"); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	// Opened again, the mod's texts lie in its folder and in no draft.
	g, w = workspaceFixture(t)
	g.x.table = fixtureItemTable(10, 5, 5)
	itemIcons(g.x)
	ms = selectProject(t, g, w, modDir, "maps/first.alm")
	if got := homeMarksOf(ms); got != "" {
		t.Fatalf("the mod opens with the marks %q", got)
	}
	if _, err := ms.SetWorkspaceField("package", missionTitleKey+".en", "New Title"); err != nil {
		t.Fatal(err)
	}
	if got := homeMarksOf(ms); got != ui.ModMissionsPage {
		t.Fatalf("a renamed mission marks %q, want %q", got, ui.ModMissionsPage)
	}
	if _, err := ms.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := homeMarksOf(ms); got != "" {
		t.Fatalf("after the undo the marks are %q", got)
	}
	if _, err := ms.SetWorkspaceField(ui.ModItemsScope, "item.armour.name.en", "New Mail"); err != nil {
		t.Fatal(err)
	}
	if got, want := homeMarksOf(ms), ui.ModPageName(ui.ModItemsScope); got != want {
		t.Fatalf("a renamed item marks %q, want %q", got, want)
	}
}

// A map of the game opened beside a mod that holds its mission says before the
// save what it becomes. Save writes it as that mission, keeps the mod's own
// map in a folder the home row names, and leaves one tab of the file.
func TestAMapOfTheGameKeepsTheMissionItIsSavedOver(t *testing.T) {
	f, e := workspaceFixture(t)
	raw := bytes.Clone(e.Document().SourceBytes)
	f.x.archives.Containers.Overlay("scenario/20.alm", func() ([]byte, error) { return bytes.Clone(raw), nil })
	dir := writeEditorMod(t, t.TempDir(), treeModMissions)
	mission := filepath.Join(dir, "maps", "en", "map.alm")
	writeTestPlayInput(t, mission, raw)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	_ = e.Key("escape")
	if err := e.Open("scenario/20.alm"); err != nil {
		t.Fatal(err)
	}
	call := homeCall(t, e)
	row := func() string {
		_, _, home := call("state", map[string]any{})
		return fmt.Sprint(home["text"], home["state"])
	}
	if got := row(); !strings.Contains(got, "a save makes it mission 20 of the mod") {
		t.Fatalf("before the save the row says %q", got)
	}
	if err := workspaceField(e, "metadata", 0, "Of the game"); err != nil {
		t.Fatal(err)
	}
	_ = e.Key("escape")
	if err := pastNotice(e, "saveas"); err != nil {
		t.Fatal(err)
	}
	s := e.Document().Edits.(*mapInspectionEdits)
	if b, err := os.ReadFile(mission); err != nil || !bytes.Equal(b, mustSaveBytes(t, s)) || bytes.Equal(b, raw) {
		t.Fatalf("the mod's mission holds %d bytes, %v; want the saved map", len(b), err)
	}
	at := s.ReplacedCopy()
	if at == "" || tree(t, at)["map.alm"] != string(raw) {
		t.Fatalf("the copy at %q holds %d files, not the mod's map", at, len(tree(t, at)))
	}
	if got := row(); !strings.Contains(got, at) || strings.Contains(got, "a save makes it") || e.OpenMapCount() != 1 {
		t.Fatalf("after the save the row says %q over %d maps; the copy is %s", got, e.OpenMapCount(), at)
	}
}

// A save that leaves a part out names the part, why and the recovery copy,
// and the window shows them; the rest is written and only that part keeps its
// refused mark. The row tells of the open work alone: not of a refused act that
// owes nothing, of a part an undo settled, or of the save of another map.
func TestAnIncompleteSaveNamesWhatItLeft(t *testing.T) {
	f, e, s, folder := savedWork(t)
	call := homeCall(t, e)
	s.workspace = cloneWorkspace(s.workspace)
	d := s.workspace.Project
	row := mod.CloneMission(d.Missions[0])
	row.Key = "twice"
	d.Missions = append(d.Missions, row)
	s.workspaceImage = workspaceBytes(s.workspace)
	if err := e.Key("savemod"); err != nil {
		t.Fatal(err)
	}
	parts, at := s.LeftParts()
	if len(parts) != 1 || parts[0].Page != ui.ModMissionsPage || parts[0].Why == "" || at == "" || e.PromptTitle() == "" {
		t.Fatalf("left %+v, copy %q, window %q", parts, at, e.PromptTitle())
	}
	if got := homeMarksOf(s); got != ui.ModMissionsPage {
		t.Fatalf("the marks after the save are %q", got)
	}
	if b, err := os.ReadFile(s.source); err != nil || !bytes.Equal(b, mustSaveBytes(t, s)) {
		t.Fatalf("the map beside the refused rows: %v", err)
	}
	_ = e.Key("escape")

	// Whatever the mod lacks, Save writes the map; Save mod names the rest.
	record, inMod := filepath.Join(folder, editorPackageRecord), s.source
	whole, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, record, []byte("not a record"))
	for _, tool := range []string{"save", "save mod"} {
		if _, err := s.SetWorkspaceField("metadata", "name", "Saved by "+tool); err != nil {
			t.Fatal(err)
		}
		args := map[string]any{}
		if tool == "save mod" {
			args["at"] = "mod"
		}
		text, refused, home := call("save", args)
		if b, err := os.ReadFile(s.source); refused || err != nil || !bytes.Equal(b, mustSaveBytes(t, s)) || s.MapDirty() {
			t.Fatalf("%s with a damaged record: %s, %v", tool, text, err)
		}
		if left, _ := home["left"].([]any); len(left) != 0 != (tool == "save mod") {
			t.Fatalf("%s names as left out %v", tool, home)
		}
	}

	// A map of no mod closes the mod; the answer names what was left out.
	own := filepath.Join(t.TempDir(), "own.alm")
	writeTestPlayInput(t, own, bytes.Clone(e.Document().SourceBytes))
	text, refused, home := call("open", map[string]any{"path": own})
	var opened struct {
		Message string `json:"message"`
		Closed  struct {
			Left     []map[string]string `json:"left"`
			Recovery string              `json:"recovery"`
		} `json:"closed_mod"`
	}
	if err := json.Unmarshal([]byte(text), &opened); err != nil || refused || f.x.mod != nil {
		t.Fatalf("open: %s, %v", text, err)
	}
	if at := opened.Closed.Recovery; len(opened.Closed.Left) != 1 || at == "" || !strings.Contains(opened.Message, at) || len(tree(t, at)) == 0 {
		t.Fatalf("the answer of the open names %+v", opened)
	}
	saved := f.x.word("editor.marks.none")
	if home["state"] != saved || home["left"] != nil {
		t.Fatalf("the row of a map just opened: %v", home)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"save", map[string]any{"at": "mod"}},
		{"copy", map[string]any{"at": "mod", "to_mod": filepath.Join(filepath.Dir(own), "none")}},
		{"save", map[string]any{"path": filepath.Join(filepath.Dir(own), "gone", "x.alm")}},
	} {
		if text, refused, home := call(c.tool, c.args); !refused || home["state"] != saved || len(home["unsaved"].([]any)) != 0 {
			t.Fatalf("%s %v: %s, the row %v", c.tool, c.args, text, home)
		}
	}

	// An undo back to the saved state settles a refused save.
	s = e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("metadata", "name", "Later"); err != nil {
		t.Fatal(err)
	}
	if _, refused, home := call("save", map[string]any{"path": filepath.Join(filepath.Dir(own), "gone", "x.alm")}); !refused || len(home["left"].([]any)) != 1 {
		t.Fatalf("the row after a refused save: %v", home)
	}
	if err := e.Key("undo"); err != nil || e.Dirty() {
		t.Fatalf("undo: %v, unsaved %v", err, e.Dirty())
	}
	if _, _, home := call("find", map[string]any{"at": "tabs"}); home["state"] != saved || len(home["unsaved"].([]any)) != 0 || home["left"] != nil {
		t.Fatalf("the row after the undo: %v", home)
	}

	// A mod with no map open asks before its unsaved work is left.
	writeTestPlayInput(t, record, whole)
	x, alone := noMapEditor(t)
	dir := snowFieldMod(t, nil)
	for _, field := range [][2]string{{"folder-open", dir}, {"title", "Edited title"}} {
		if _, err := x.modHost().SetWorkspaceField("package", field[0], field[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := alone.Key("close"); err != nil || alone.ExitAsked() || alone.PromptTitle() != x.word("editor.leave.title.close") {
		t.Fatalf("the close asked %q, %v, closes %v", alone.PromptTitle(), err, alone.ExitAsked())
	}
	if err := alone.Key("escape"); err != nil {
		t.Fatal(err)
	}
	if err := alone.Open(inMod); err != nil || alone.PromptTitle() != x.word("editor.leave.title.open") || x.mod.dir != dir {
		t.Fatalf("a map of another mod asked %q, %v", alone.PromptTitle(), err)
	}
	if err := alone.Key("enter"); err != nil { // Save mod, then the map opens
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, mod.ManifestName)); err != nil || !strings.Contains(string(b), "Edited title") {
		t.Fatalf("the mod left was not saved: %v", err)
	}
	if d := alone.Document(); d == nil || d.Source != inMod || x.mod.dir != folder {
		t.Fatalf("after the save the open map is %+v of %s", d, x.mod.dir)
	}
}
