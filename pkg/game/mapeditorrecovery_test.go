package game

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// savedWork is a mod folder with an open map whose cells and page are unsaved.
func savedWork(t *testing.T) (*testPlayFixture, *ui.MapEditor, *mapInspectionEdits, string) {
	t.Helper()
	f, e := workspaceFixture(t)
	if err := workspaceField(e, "package", 1, "workspace"); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "workspace")
	if err := workspaceField(e, "package", 0, folder); err != nil {
		t.Fatal(err)
	}
	if err := workspaceField(e, "metadata", 0, "Typed name"); err != nil {
		t.Fatal(err)
	}
	workspacePage(t, e, "event01.txt", "Typed page")
	_ = e.Key("escape")
	s := e.Document().Edits.(*mapInspectionEdits)
	if !s.Dirty() {
		t.Fatal("the edits are not unsaved")
	}
	return f, e, s, folder
}

// holdsWork reports that the mod folder at dir opens in a new editor of f and
// holds the map bytes want with the typed page beside it.
func holdsWork(t *testing.T, f *testPlayFixture, dir string, want []byte) {
	t.Helper()
	x := &MapInspector{archives: f.x.archives, tiles: f.x.tiles, font: f.x.font, testPlay: f.x.testPlay}
	if err := x.SetMod(dir); err != nil {
		t.Fatalf("the saved folder does not open: %v", err)
	}
	for _, name := range x.mod.files {
		if !isMapExt(filepath.Ext(name), func(a, b string) bool { return a == b }) {
			continue
		}
		d, err := x.Open(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("the saved map does not open: %v", err)
		}
		s := d.Edits.(*mapInspectionEdits)
		if err := s.prepareWorkspace(); err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(s.model.Bytes(), want) && string(s.workspace.Pages["event01.txt"]) == "Typed page" {
			return
		}
	}
	t.Fatalf("no map of %s holds the work: %v", dir, x.mod.files)
}

// Whatever stands against a save, the work is on the disk after it: in its
// place, or whole in a recovery copy the answer names while the window still
// counts it as unsaved.
func TestSaveKeepsTheWorkWhateverRefusesIt(t *testing.T) {
	inPlace := func(s *mapInspectionEdits, _ string) (string, error) { return s.SaveIntoMod() }
	hold := func(name, text string) func(*testing.T, *testPlayFixture, *mapInspectionEdits, string) {
		return func(t *testing.T, f *testPlayFixture, s *mapInspectionEdits, folder string) {
			s.workspace = cloneWorkspace(s.workspace)
			s.workspace.Project.Files[name] = []byte(text)
			s.workspaceImage = workspaceBytes(s.workspace)
		}
	}
	disk := func(name, text string) func(*testing.T, *testPlayFixture, *mapInspectionEdits, string) {
		return func(t *testing.T, f *testPlayFixture, s *mapInspectionEdits, folder string) {
			writeTestPlayInput(t, filepath.Join(folder, filepath.FromSlash(name)), []byte(text))
			if err := f.x.SetMod(folder); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		plant func(*testing.T, *testPlayFixture, *mapInspectionEdits, string)
		save  func(*mapInspectionEdits, string) (string, error)
		copy  bool // the work goes into a recovery copy and stays unsaved
		part  bool // the map is written and the rows stay unsaved, with a copy
		own   bool // the save reports it: an error of the open map itself
	}{
		{name: "error of the map", own: true, plant: func(t *testing.T, f *testPlayFixture, s *mapInspectionEdits, folder string) {
			f.x.rules = []mapRule{{ID: "always", Error: true, run: func(*mapCheck) []mapHit { return []mapHit{{Text: "an error"}} }}}
			s.reported = nil
		}},
		{name: "rows of a page", plant: hold(mod.ItemsFile, "[[weapon]]\nnonsense = {\n")},
		{name: "mission set", plant: func(t *testing.T, f *testPlayFixture, s *mapInspectionEdits, folder string) {
			s.workspace = cloneWorkspace(s.workspace)
			s.workspace.Package.After = 4999
			s.workspaceImage = workspaceBytes(s.workspace)
		}},
		{name: "loader", plant: disk(mod.EntryName, "def init(game, settings):\n    fail('synthetic refusal')\n")},
		{name: "speakers without a picture", plant: hold(mod.SpeakersFile, "[[speaker]]\nid = 5000\npicture = \"assets/none.png\"\n")},
		{name: "towns that do not read", plant: disk(mod.TownsFile, "[[town]\n")},
		{name: "changed by another program", plant: func(t *testing.T, f *testPlayFixture, s *mapInspectionEdits, folder string) {
			writeTestPlayInput(t, s.source, []byte("another program"))
		}},
		{name: "row that does not write", part: true, plant: func(t *testing.T, f *testPlayFixture, s *mapInspectionEdits, folder string) {
			s.workspace = cloneWorkspace(s.workspace)
			d := s.workspace.Project
			row := mod.CloneMission(d.Missions[0])
			row.Key = "twice"
			d.Missions = append(d.Missions, row)
			s.workspaceImage = workspaceBytes(s.workspace)
		}},
		{name: "refused id", part: true, plant: func(t *testing.T, f *testPlayFixture, s *mapInspectionEdits, folder string) {
			s.workspace = cloneWorkspace(s.workspace)
			s.workspace.Package.ID = "BAD ID"
			s.workspaceImage = workspaceBytes(s.workspace)
		}},
		{name: "refused id of the mod", part: true, plant: func(t *testing.T, f *testPlayFixture, s *mapInspectionEdits, folder string) {
			s.workspace = cloneWorkspace(s.workspace)
			s.workspace.Package.ID = "BAD ID"
			s.workspaceImage = workspaceBytes(s.workspace)
		}, save: func(s *mapInspectionEdits, _ string) (string, error) { return s.SaveMapInMod() }},
		{name: "folder of another name", copy: true, save: func(s *mapInspectionEdits, folder string) (string, error) {
			return s.settleSave(s.saveWorkspacePackage(filepath.Join(filepath.Dir(folder), "other"), packageSaveOptions{save: true}))
		}},
		{name: "folder made by hand", copy: true, save: func(s *mapInspectionEdits, folder string) (string, error) {
			at := filepath.Join(filepath.Dir(folder), "hand", "workspace")
			if err := os.MkdirAll(at, 0o755); err != nil {
				return "", err
			}
			return s.settleSave(s.saveWorkspacePackage(at, packageSaveOptions{save: true}))
		}},
		{name: "install fence", copy: true, save: func(s *mapInspectionEdits, _ string) (string, error) {
			return s.SaveAs(filepath.Join(s.inspector.archives.Root, "mine.alm"))
		}},
		{name: "folder that is gone", copy: true, save: func(s *mapInspectionEdits, folder string) (string, error) {
			return s.SaveAs(filepath.Join(filepath.Dir(folder), "gone", "mine.alm"))
		}},
		{name: "name that is taken", copy: true, save: func(s *mapInspectionEdits, folder string) (string, error) {
			return s.SaveAs(filepath.Join(folder, mod.ManifestName))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, e, s, folder := savedWork(t)
			if tc.plant != nil {
				tc.plant(t, f, s, folder)
			}
			save := tc.save
			if save == nil {
				save = inPlace
			}
			want := mustSaveBytes(t, s)
			before := tree(t, folder)
			target, err := save(s, folder)
			if !tc.copy {
				if err != nil {
					t.Fatalf("the save is refused: %v", err)
				}
				if e.Dirty() != tc.part || hasError(s.SaveProblems()) != tc.own {
					t.Fatalf("dirty %v, note %q, problems %v", e.Dirty(), s.SaveNote(), s.SaveProblems())
				}
				if b, err := os.ReadFile(target); err != nil || !bytes.Equal(b, want) {
					t.Fatalf("the saved map: %v", err)
				}
				holdsWork(t, f, folder, want)
				for name, b := range before {
					if b != "another program" {
						continue
					}
					kept, _ := filepath.Glob(filepath.Join(folder, filepath.FromSlash(name)+".disk-*"))
					if len(kept) != 1 || !strings.Contains(s.SaveNote(), kept[0]) {
						t.Fatalf("the other program's file is kept as %q, note %q", kept, s.SaveNote())
					}
				}
				if tc.name == "refused id" {
					if s.MapDirty() || !strings.Contains(s.SaveNote(), f.x.recovery) {
						t.Fatalf("map dirty %v, note %q", s.MapDirty(), s.SaveNote())
					}
					return
				}
				if tc.name == "refused id of the mod" { // the save of the map says nothing of it
					if s.MapDirty() || s.SaveNote() != "" || homeMarksOf(s) != ui.ModAboutPage {
						t.Fatalf("map dirty %v, note %q, unsaved %q", s.MapDirty(), s.SaveNote(), homeMarksOf(s))
					}
					return
				}
				if tc.part {
					rows := tree(t, f.x.recovery)["workspace/"+mod.MissionsFile+".unfinished"]
					if !strings.Contains(rows, "twice") || !strings.Contains(s.SaveNote(), f.x.recovery) || len(s.workspace.Project.Missions) != 2 {
						t.Fatalf("the unfinished rows are kept as %q, note %q", rows, s.SaveNote())
					}
					return
				}
				if left, _ := os.ReadDir(filepath.Join(f.x.MapsFolder(), editorRecoveryFolder)); len(left) != 0 {
					t.Fatal("a whole save left a recovery copy")
				}
				return
			}
			var r *ui.RecoveredSave
			if !errors.As(err, &r) || r.Copy == "" || !strings.Contains(err.Error(), r.Copy) || !strings.HasPrefix(r.Copy, f.x.MapsFolder()) {
				t.Fatalf("the save answered %q, %v", target, err)
			}
			if !s.Dirty() {
				t.Fatal("work that is not in its place counts as saved")
			}
			if after := tree(t, folder); len(after) != len(before) {
				t.Fatalf("the refused save changed the folder: %d files, %d before", len(after), len(before))
			}
			holdsWork(t, f, r.Copy, want)
		})
	}
}

// A write that breaks at one file leaves every older file whole; once the
// file is free the same save writes in place and the copy goes.
func TestBrokenWriteLeavesTheOlderFilesWhole(t *testing.T) {
	f, e, s, folder := savedWork(t)
	if _, err := s.SaveIntoMod(); err != nil || e.Dirty() {
		t.Fatal(err)
	}
	for _, v := range [][2]string{{"page", "event01.txt"}, {"body", "Second text"}} {
		if _, err := s.SetWorkspaceField("pages", v[0], v[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SetWorkspaceField("metadata", "name", "Second name"); err != nil {
		t.Fatal(err)
	}
	// The page sorts after the map: the map is already swapped in when the
	// page's own folder refuses.
	page := filepath.Join(mapTextFolder(s.source), s.inspector.pageLanguage(), "event01.txt")
	release := holdFile(t, page)
	before := tree(t, folder)
	_, err := s.SaveIntoMod()
	var r *ui.RecoveredSave
	if !errors.As(err, &r) || r.Copy == "" {
		t.Fatalf("the broken write answered %v", err)
	}
	after := tree(t, folder)
	if len(after) != len(before) {
		t.Fatalf("the broken write left %d files of %d", len(after), len(before))
	}
	for name, b := range before {
		if after[name] != b {
			t.Fatalf("the broken write changed %s", name)
		}
	}
	if !e.Dirty() {
		t.Fatal("the broken write counts as saved")
	}
	release()
	if _, err := s.SaveIntoMod(); err != nil || e.Dirty() {
		t.Fatalf("the save after the release: %v", err)
	}
	if b, _ := os.ReadFile(page); string(b) != "Second text" {
		t.Fatalf("the page reads %q", b)
	}
	if left, _ := os.ReadDir(filepath.Join(f.x.MapsFolder(), editorRecoveryFolder)); len(left) != 0 {
		t.Fatal("the copy stays after a whole save")
	}
}

// holdFile keeps path from being replaced until the answer is called: an open
// handle does on Windows, a folder without write permission elsewhere.
func holdFile(t *testing.T, path string) func() {
	t.Helper()
	h, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	done := false
	release := func() {
		if !done {
			done = true
			_ = os.Chmod(dir, 0o755)
			_ = h.Close()
		}
	}
	t.Cleanup(release)
	return release
}

// The way that lost a tester's work: a map saved as a file of the open mod's
// folder is saved again and again after it, and a page taken back by Undo
// after a save leaves the folder with the next one.
func TestSaveAsIntoTheOpenModIsNoLastSave(t *testing.T) {
	f, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	_ = e.Key("escape")
	s := e.Document().Edits.(*mapInspectionEdits)
	to := filepath.Join(dir, "maps", "99999.alm")
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAs(to); err != nil {
		t.Fatal(err)
	}
	e.Document().Source = to
	for _, name := range []string{"First", "Second", "Third"} {
		if err := workspaceField(e, "metadata", 0, name); err != nil {
			t.Fatal(err)
		}
		workspacePage(t, e, "event01.txt", "Typed page")
		_ = e.Key("escape")
		if err := pastNotice(e, "saveas"); err != nil || e.Dirty() {
			t.Fatalf("the save of %s: %v, dirty %v", name, err, e.Dirty())
		}
		if s.source != to || strings.Contains(e.StatusLine(), "Not saved") {
			t.Fatalf("the save of %s wrote %s, status %q", name, s.source, e.StatusLine())
		}
	}
	holdsWork(t, f, dir, mustSaveBytes(t, s))
	page := filepath.Join(mapTextFolder(to), "en", "event02.txt")
	workspacePage(t, e, "event02.txt", "Second page")
	_ = e.Key("escape")
	if err := pastNotice(e, "saveas"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(page); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the page's text and its name
		if s.workspace.Pages["event02.txt"] != nil {
			if err := e.Key("undo"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !s.MapDirty() {
		t.Fatal("Undo of the saved page left the tab clean")
	}
	if err := pastNotice(e, "saveas"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(page); !os.IsNotExist(err) {
		t.Fatalf("the page taken back is still in the folder: %v", err)
	}
	// Save As out of the mod writes a copy: Save then writes the mod's own map,
	// and a version another program left there is kept beside it.
	out, own := filepath.Join(t.TempDir(), "out.alm"), s.source
	if _, err := s.SaveAs(out); err != nil || s.source != own {
		t.Fatalf("Save As out of the mod left the map at %s: %v", s.source, err)
	}
	copied, _ := os.ReadFile(out)
	if !bytes.Equal(copied, mustSaveBytes(t, s)) {
		t.Fatal("the copy does not hold the map")
	}
	writeTestPlayInput(t, own, []byte("another program's map"))
	if err := workspaceField(e, "metadata", 0, "Outside"); err != nil {
		t.Fatal(err)
	}
	_ = e.Key("escape")
	if _, err := s.SaveIntoMod(); err != nil || s.source != own {
		t.Fatalf("the save after Save As out of the mod wrote %s: %v", s.source, err)
	}
	if b, _ := os.ReadFile(own); !bytes.Equal(b, mustSaveBytes(t, s)) {
		t.Fatal("the mod's map does not hold the work")
	}
	if b, _ := os.ReadFile(out); !bytes.Equal(b, copied) {
		t.Fatal("Save wrote the copy")
	}
	kept, _ := filepath.Glob(own + ".disk-*")
	if len(kept) != 1 {
		t.Fatalf("copies of the other version: %v", kept)
	}
	if b, _ := os.ReadFile(kept[0]); string(b) != "another program's map" {
		t.Fatalf("the kept copy reads %q", b)
	}
}

// A save of one map writes that map and answers nothing else, whatever another
// mission of the mod lacks: the record still names the files of a map deleted
// from the disk, and another mission has no map. The pages of another mission do
// not enter the map that holds its texts inside, and a second save changes no
// byte.
func TestSaveOfOneMapDoesNotDependOnTheRestOfTheMod(t *testing.T) {
	f, e, s, folder := savedWork(t)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTextsInside(true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil || e.Dirty() {
		t.Fatalf("the first save: %v, note %q", err, s.SaveNote())
	}
	record := filepath.Join(folder, editorPackageRecord)
	old, err := missionPackageOwnership(folder, editorPackageRecord, nil)
	if err != nil {
		t.Fatal(err)
	}
	lang := s.inspector.pageLanguage()
	other := "maps/124.text/" + lang + "/tips01.txt"
	writeTestPlayInput(t, filepath.Join(folder, filepath.FromSlash(other)), []byte("another mission"))
	old = append(old, other, "maps/125.alm", "maps/125.text/"+lang+"/briefing.txt")
	writeTestPlayInput(t, record, testPlayRecordBytes(old))
	rows, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(mod.MissionsFile)))
	if err != nil {
		t.Fatal(err)
	}
	rows = append(rows, "\n[[mission]]\nkind = \"campaign\"\nkey = \"gone\"\nnumber = 125\nmap = \"maps/125.alm\"\n"...)
	writeTestPlayInput(t, filepath.Join(folder, filepath.FromSlash(mod.MissionsFile)), rows)
	source := s.source
	for _, first := range []bool{true, false} { // the mod is opened before the map, or follows it
		x := &MapInspector{archives: f.x.archives, tiles: f.x.tiles, font: f.x.font, testPlay: f.x.testPlay}
		if first {
			if err := x.SetMod(folder); err != nil {
				t.Fatal(err)
			}
		}
		e := x.Editor()
		if err := e.Open(source); err != nil {
			t.Fatal(err)
		}
		s := e.Document().Edits.(*mapInspectionEdits)
		before := tree(t, folder)
		if target, err := s.SaveIntoMod(); err != nil || !sameSaveName(target, source) || s.SaveNote() != "" || len(s.SaveProblems()) != 0 {
			t.Fatalf("a save with nothing changed: %q, %v, note %q, problems %v", target, err, s.SaveNote(), s.SaveProblems())
		}
		for name, b := range tree(t, folder) {
			if before[name] != b {
				t.Fatalf("a save with nothing changed wrote %s", name)
			}
		}
		page := "Changed page"
		if first {
			page = "Changed first"
		}
		if _, err := s.SetWorkspaceField("pages", "page", "event01.txt"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetWorkspaceField("pages", "body", page); err != nil {
			t.Fatal(err)
		}
		if target, err := s.SaveIntoMod(); err != nil || !sameSaveName(target, source) || e.Dirty() || s.SaveNote() != "" || len(s.SaveProblems()) != 0 {
			t.Fatalf("the save: %q, %v, dirty %v, note %q, problems %v", target, err, e.Dirty(), s.SaveNote(), s.SaveProblems())
		}
		b, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		pages, inside, err := alm.TextsOf(b)
		if err != nil || !inside || string(pages[lang+"/event01.txt"]) != page || pages[lang+"/tips01.txt"] != nil {
			t.Fatalf("the texts inside the map: %v %v %q", inside, err, pages)
		}
		if left, _ := os.ReadDir(filepath.Join(x.MapsFolder(), editorRecoveryFolder)); len(left) != 0 {
			t.Fatal("a whole save left a recovery copy")
		}
	}
	// A mod that does not open at all takes the map just the same.
	writeTestPlayInput(t, filepath.Join(folder, filepath.FromSlash(mod.ManifestName)), []byte("id = \n"))
	x := &MapInspector{archives: f.x.archives, tiles: f.x.tiles, font: f.x.font, testPlay: f.x.testPlay}
	e = x.Editor()
	if err := e.Open(source); err != nil {
		t.Fatal(err)
	}
	s = e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("metadata", "name", "Alone"); err != nil {
		t.Fatal(err)
	}
	if target, err := s.SaveInPlace(); err != nil || x.mod != nil || !sameSaveName(target, source) || e.Dirty() || s.SaveNote() != "" {
		t.Fatalf("a map of a mod that does not open: %q, %v, note %q", target, err, s.SaveNote())
	}
	want, err := s.mapBytes(mapSave)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(source); err != nil || !bytes.Equal(b, want) {
		t.Fatalf("the saved map: %v", err)
	}
}

func TestSavingAnotherTabKeepsTheExternalMapAndTheDraft(t *testing.T) {
	_, e := workspaceFixture(t)
	openMapsMod(t, e, 2)
	a := e.Document().Edits.(*mapInspectionEdits)
	t.Cleanup(a.inspector.dropRecovery)
	if err := workspaceField(e, "package", 9, "2"); err != nil {
		t.Fatal(err)
	}
	b := e.Document().Edits.(*mapInspectionEdits)
	outside := b.model.Clone()
	if err := outside.SetDescription("Outside"); err != nil {
		t.Fatal(err)
	}
	if err := workspaceField(e, "metadata", 0, "Draft"); err != nil {
		t.Fatal(err)
	}
	if err := workspaceField(e, "package", 9, "1"); err != nil {
		t.Fatal(err)
	}
	if err := workspaceField(e, "metadata", 0, "First"); err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, b.source, outside.Bytes())
	if _, err := a.SaveMapInMod(); err != nil {
		t.Fatal(err)
	}
	x := a.inspector
	x.awaitCopy()
	if x.recovery == "" || x.copies.failed != nil {
		t.Fatal("missing recovery before first tick", x.copies.failed)
	}
	if err := b.Shown(a, []ui.InspectionEdits{a, b}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SaveMapInMod(); err != nil {
		t.Fatal(err)
	}
	copies, err := filepath.Glob(b.source + ".disk-*")
	if err != nil || len(copies) != 1 || checkWritten(copies[0], outside.Bytes()) != nil || !strings.Contains(b.SaveNote(), filepath.Base(copies[0])) {
		t.Fatalf("outside map: %v, %v, %s", copies, err, b.SaveNote())
	}
}

func TestMapOnlySaveKeepsEachOutsideVersionOfAnUnchangedMap(t *testing.T) {
	s, _ := modSpeakerProject(t)
	cause := errors.New("unavailable package")
	path, err := s.saveMapAlone(cause)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	other := s.model.Clone()
	saveOver := func(text string) []byte {
		t.Helper()
		if err := other.SetDescription(text); err != nil {
			t.Fatal(err)
		}
		outside := other.Bytes()
		writeTestPlayInput(t, path, outside)
		if _, err := s.saveMapAlone(cause); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
			t.Fatalf("map after save: %v", err)
		}
		return outside
	}
	first := saveOver("first outside edit")
	second := saveOver("second outside edit")
	var keptFirst, keptSecond bool
	copies, err := filepath.Glob(path + ".disk-*")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range copies {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		keptFirst = keptFirst || bytes.Equal(b, first)
		keptSecond = keptSecond || bytes.Equal(b, second)
	}
	if !keptFirst || !keptSecond {
		t.Fatalf("outside edits lost after two saves, copies %v", copies)
	}
}

func TestRecoveryCopyKeepsAnUnreadableModFileAndDropsAGoneOne(t *testing.T) {
	s, dir := keptMod(t, insideMap(t, true))
	const name = "maps/second.almx"
	disk := filepath.Join(dir, filepath.FromSlash(name))
	folder, err := s.writeRecovery()
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(folder, filepath.FromSlash(name))
	want, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(folder, mod.ManifestName)
	for _, gone := range []bool{false, true} {
		if err := os.Remove(disk); err != nil {
			t.Fatal(err)
		}
		if !gone {
			if err := os.Mkdir(disk, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Remove(manifest); err != nil {
			t.Fatal(err)
		}
		if _, err := s.writeRecovery(); err != nil {
			t.Fatalf("file gone %v: %v", gone, err)
		}
		if _, err := os.Stat(manifest); err != nil {
			t.Fatalf("file gone %v: the rest is not copied: %v", gone, err)
		}
		got, err := os.ReadFile(kept)
		if gone && !errors.Is(err, fs.ErrNotExist) || !gone && !bytes.Equal(got, want) {
			t.Fatalf("file gone %v: the copy holds %q, %v", gone, got, err)
		}
	}
}
