package game

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/internal/synth"
	"againrom/pkg/mod"
)

func TestMapPagesSaveAsCarriesPages(t *testing.T) {
	f, e := workspaceFixture(t)
	before := bytes.Clone(e.Document().SourceBytes)
	workspacePage(t, e, "event01.txt", "<part=1>\nMap page")
	s := e.Document().Edits.(*mapInspectionEdits)
	path := filepath.Join(t.TempDir(), "saved.alm")
	if _, err := s.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, before) {
		t.Fatalf("ALM bytes changed: %v", err)
	}
	page, err := os.ReadFile(filepath.Join(filepath.Dir(path), "saved.text", "en", "event01.txt"))
	if err != nil || string(page) != "<part=1>\nMap page" || s.Dirty() {
		t.Fatalf("page/checkpoint: %q dirty=%v: %v", page, s.Dirty(), err)
	}
	d, err := f.x.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	loaded := d.Edits.(*mapInspectionEdits)
	if !reflect.DeepEqual(loaded.workspace.Pages, s.workspace.Pages) {
		t.Fatal("cold editor reopen lost pages")
	}
	m := s.workspace.Package.mission(b, s.workspace.Pages, s.place())
	files, err := s.workspace.Package.missionPackageFiles(m, "en", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["maps/saved.text/en/event01.txt"], page) || !strings.Contains(string(files[mod.MissionsFile]), `= "maps/saved.alm"`) || strings.Contains(string(files[mod.MissionsFile]), "texts") {
		t.Fatalf("package did not copy the saved page bytes beside its map: %v\n%s", slices.Sorted(maps.Keys(files)), files[mod.MissionsFile])
	}
	t.Logf("ALM=%d bytes identical; page=%d bytes identical in SaveAs, cold Open and W builder", len(b), len(page))
}

func TestUndoRemovesTheLastSavedLocalPage(t *testing.T) {
	_, e := workspaceFixture(t)
	s := e.Document().Edits.(*mapInspectionEdits)
	target, err := s.SaveAs(filepath.Join(t.TempDir(), "hill.alm"))
	if err != nil {
		t.Fatal(err)
	}
	const page = "event01.txt"
	if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		return s.withPage(w, page, "Hand the letter over.")
	}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(mapTextFolder(target), "en", page)
	if _, err := s.SaveInPlace(); err != nil || checkWritten(file, s.workspace.Pages[page]) != nil {
		t.Fatal("page missing before Undo", err)
	}
	if _, err := s.travelWorkspace(true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("undone page still on disk: %v", err)
	}
}

func TestMapPagesSourceOrder(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		for _, arm := range []string{"language", "unlanguaged", "absent", "install", "campaign"} {
			t.Run(lang+"/"+arm, func(t *testing.T) {
				f := newTestPlayFixture(t)
				f.x.archives.Base.Profile.Language = map[string]string{"en": "english", "ru": "russian"}[lang]
				source := filepath.Join(t.TempDir(), "map.alm")
				writeTestPlayInput(t, source, synth.ALM(synth.ALMOptions{Width: 4, Height: 4}))
				folder := filepath.Join(filepath.Dir(source), "map.text")
				writeTestPlayInput(t, filepath.Join(folder, map[string]string{"en": "ru", "ru": "en"}[lang], "event02.txt"), []byte("Wrong language"))
				if arm != "absent" && arm != "campaign" {
					f.x.mod = &editorMod{dir: filepath.Dir(source), id: "map", missions: mod.MissionData{Missions: []mod.Mission{{Kind: mod.MissionReplace, Number: 20, Map: "map.alm"}}}}
				}
				want := ""
				if arm == "absent" {
					want = "Wrong language"
				}
				if arm == "language" || arm == "unlanguaged" {
					writeTestPlayInput(t, filepath.Join(folder, "event02.txt"), []byte("Fallback"))
					want = "Fallback"
				}
				if arm == "language" {
					writeTestPlayInput(t, filepath.Join(folder, lang, "event02.txt"), []byte("Local "+lang))
					want = "Local " + lang
				}
				if arm == "install" {
					want = "Page two"
				}
				if arm == "campaign" {
					source, want = "scenario/20.alm", "Page two"
				}
				p := f.x.editorPages(source)
				if p.Err != nil || string(p.Files()["event02.txt"]) != want {
					t.Fatalf("source: %q want %q: %v", p.Files()["event02.txt"], want, p.Err)
				}
				m, err := f.x.testPlayMission(source, nil, nil)
				if err != nil || !reflect.DeepEqual(m.TextFiles, p.Files()) {
					t.Fatalf("test play chose another source: %v", err)
				}
			})
		}
	}
}

func TestMapPagesWriteFenceAndCollisions(t *testing.T) {
	f, e := workspaceFixture(t)
	workspacePage(t, e, "event01.txt", "Page")
	s := e.Document().Edits.(*mapInspectionEdits)
	before := tree(t, f.root)
	if _, err := s.SaveAs(filepath.Join(f.root, "forbidden.alm")); err == nil || !reflect.DeepEqual(before, tree(t, f.root)) {
		t.Fatalf("install page fence: %v", err)
	}
	dir := t.TempDir()
	writeTestPlayInput(t, filepath.Join(dir, "taken.text", "en", "event01.txt"), []byte("Keep"))
	// The map and its pages are written; the folder that is not ours is kept
	// whole under the name the note gives.
	if _, err := s.SaveAs(filepath.Join(dir, "taken.alm")); err != nil || s.Dirty() {
		t.Fatalf("page collision lost the map: %v note %q", err, s.SaveNote())
	}
	kept, _ := filepath.Glob(filepath.Join(dir, "taken.text.disk-*"))
	if len(kept) != 1 || !strings.Contains(s.SaveNote(), kept[0]) || tree(t, kept[0])["en/event01.txt"] != "Keep" || tree(t, filepath.Join(dir, "taken.text"))["en/event01.txt"] != "Page" {
		t.Fatalf("page collision: the folder is kept as %q, note %q", kept, s.SaveNote())
	}
	if _, err := s.SaveAs(filepath.Join(dir, "free.alm")); err != nil {
		t.Fatalf("outside-install loss control: %v", err)
	}
}

func TestMapPagesSaveAsKeepsTheTypedNewModForm(t *testing.T) {
	_, e := workspaceFixture(t)
	if err := workspaceField(e, "package", 1, "unsaved-route"); err != nil {
		t.Fatal(err)
	}
	workspacePage(t, e, "event01.txt", "Page")
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.SaveAs(filepath.Join(t.TempDir(), "map.alm")); err != nil {
		t.Fatal(err)
	}
	if s.workspace.Package.ID != "unsaved-route" || s.Dirty() {
		t.Fatalf("map SaveAs lost the typed form %q or left the editor unsaved", s.workspace.Package.ID)
	}
}

func TestMapPagesPackagePreservesOtherLanguage(t *testing.T) {
	_, e := workspaceFixture(t)
	workspacePage(t, e, "event01.txt", "English page")
	s := e.Document().Edits.(*mapInspectionEdits)
	folder := filepath.Join(t.TempDir(), s.workspace.Package.ID)
	if _, err := s.saveWorkspacePackage(folder); err != nil {
		t.Fatal(err)
	}
	pages := s.place().Pages("")
	other := pages + "/ru/event01.txt"
	page := []byte("<part=1>Русская страница")
	writeTestPlayInput(t, filepath.Join(folder, filepath.FromSlash(other)), page)
	old, err := missionPackageOwnership(folder, editorPackageRecord, nil)
	if err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, filepath.Join(folder, editorPackageRecord), testPlayRecordBytes(append(old, other)))
	if err := workspaceField(e, "package", 0, folder); err != nil {
		t.Fatal(err)
	}
	s = e.Document().Edits.(*mapInspectionEdits)
	workspacePage(t, e, "event01.txt", "Changed English page")
	if _, err := s.saveWorkspacePackage(folder); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(other)))
	if err != nil || !bytes.Equal(got, page) {
		t.Fatalf("W lost the other language: %q: %v", got, err)
	}
	got, err = os.ReadFile(filepath.Join(folder, filepath.FromSlash(pages), "en", "event01.txt"))
	if err != nil || string(got) != "Changed English page" {
		t.Fatalf("W lost the active edit: %q: %v", got, err)
	}
}

func TestMapPagesOtherLanguageFillsAndSaveAsKeepsTree(t *testing.T) {
	f, e := workspaceFixture(t)
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "a.alm"), filepath.Join(dir, "b.alm"), filepath.Join(dir, "c.alm")
	if _, err := e.Document().Edits.(*mapInspectionEdits).SaveAs(a); err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, filepath.Join(dir, "a.text", "ru", "event01.txt"), []byte("Russian one"))
	writeTestPlayInput(t, filepath.Join(dir, "a.text", "ru", "event02.txt"), []byte("Russian two"))
	want := map[string][]byte{"event01.txt": []byte("Russian one"), "event02.txt": []byte("Russian two")}
	if p := f.x.editorPages(a); p.Err != nil || !reflect.DeepEqual(p.Files(), want) {
		t.Fatalf("EN pages of a Russian-only map=%q: %v", p.Files(), p.Err)
	}
	d, err := f.x.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Edits.(*mapInspectionEdits)
	if _, err := s.SaveAs(b); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, filepath.Join(dir, "b.text")); !reflect.DeepEqual(got, map[string]string{"ru/event01.txt": "Russian one", "ru/event02.txt": "Russian two"}) {
		t.Fatalf("Save As of unchanged fallback pages wrote %q", got)
	}
	d, err = f.x.Open(b)
	if err != nil {
		t.Fatal(err)
	}
	s = d.Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("pages", "page", "event02.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("pages", "body", "English two"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAs(c); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, filepath.Join(dir, "c.text")); !reflect.DeepEqual(got, map[string]string{"ru/event01.txt": "Russian one", "ru/event02.txt": "Russian two", "en/event02.txt": "English two"}) {
		t.Fatalf("Save As of a changed fallback page wrote %q", got)
	}
	if p := f.x.editorPages(c); p.Err != nil || string(p.Files()["event01.txt"]) != "Russian one" || string(p.Files()["event02.txt"]) != "English two" {
		t.Fatalf("EN pages of a map holding both languages=%q: %v", p.Files(), p.Err)
	}
	f.x.archives.Base.Profile.Language = "russian"
	if p := f.x.editorPages(c); p.Err != nil || string(p.Files()["event02.txt"]) != "Russian two" {
		t.Fatalf("RU pages=%q: %v", p.Files(), p.Err)
	}
}

// A new map saved beside the texts folder another map left is written, takes
// none of its pages, and the folder is kept whole under another name.
func TestMapPagesSaveAsSetsAStaleTreeAside(t *testing.T) {
	_, e := workspaceFixture(t)
	dir := t.TempDir()
	writeTestPlayInput(t, filepath.Join(dir, "stale.text", "en", "event01.txt"), []byte("Another map"))
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.SaveAs(filepath.Join(dir, "stale.alm")); err != nil || s.Dirty() {
		t.Fatalf("the save beside a stale tree: %v, dirty %v", err, s.Dirty())
	}
	kept, _ := filepath.Glob(filepath.Join(dir, "stale.text.disk-*"))
	if len(kept) != 1 || !strings.Contains(s.SaveNote(), kept[0]) || !reflect.DeepEqual(tree(t, kept[0]), map[string]string{"en/event01.txt": "Another map"}) {
		t.Fatalf("the stale tree is kept as %q, note %q", kept, s.SaveNote())
	}
	if got := tree(t, filepath.Join(dir, "stale.text")); len(got) != 0 {
		t.Fatalf("the new map took the pages %q", got)
	}
}

func TestMapPagesSaveAsPreservesLanguageTree(t *testing.T) {
	f, e := workspaceFixture(t)
	workspacePage(t, e, "event01.txt", "English")
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.alm"), filepath.Join(dir, "b.alm")
	if _, err := e.Document().Edits.(*mapInspectionEdits).SaveAs(a); err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, filepath.Join(dir, "a.text", "ru", "event01.txt"), []byte("Russian"))
	writeTestPlayInput(t, filepath.Join(dir, "a.text", "event02.txt"), []byte("Plain"))
	d, err := f.x.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Edits.(*mapInspectionEdits).SaveAs(b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tree(t, filepath.Join(dir, "a.text")), tree(t, filepath.Join(dir, "b.text"))) {
		t.Fatal("SaveAs changed source page tree")
	}
	s := d.Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("pages", "page", "event02.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("pages", "body", "Changed common on EN"); err != nil {
		t.Fatal(err)
	}
	c := filepath.Join(dir, "c.alm")
	if _, err := s.SaveAs(c); err != nil {
		t.Fatal(err)
	}
	got := tree(t, filepath.Join(dir, "c.text"))
	if len(got) != 4 || string(got["event02.txt"]) != "Plain" || string(got["en/event02.txt"]) != "Changed common on EN" {
		t.Fatalf("common edit tree=%q", got)
	}
	f.x.archives.Base.Profile.Language = "russian"
	pa, pb := f.x.editorPages(a), f.x.editorPages(b)
	if pa.Err != nil || pb.Err != nil || !reflect.DeepEqual(pa.Files(), pb.Files()) {
		t.Fatalf("RU pages: a=%q b=%q errors=%v/%v", pa.Files(), pb.Files(), pa.Err, pb.Err)
	}
	if pc := f.x.editorPages(c); pc.Err != nil || !reflect.DeepEqual(pa.Files(), pc.Files()) {
		t.Fatalf("EN edit changed RU view=%q: %v", pc.Files(), pc.Err)
	}
}

func TestMapPagesLegacyPackagePreservesCommon(t *testing.T) {
	_, e := workspaceFixture(t)
	workspacePage(t, e, "event01.txt", "Legacy page")
	s := e.Document().Edits.(*mapInspectionEdits)
	folder := filepath.Join(t.TempDir(), s.workspace.Package.ID)
	if _, err := s.saveWorkspacePackage(folder); err != nil {
		t.Fatal(err)
	}
	old, err := missionPackageOwnership(folder, editorPackageRecord, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The page moves to the common folder beside the map, which each language
	// reads after its own folder.
	pages := s.place().Pages("")
	common := pages + "/event01.txt"
	for i, n := range old {
		if n == pages+"/en/event01.txt" {
			old[i] = common
		}
	}
	legacy := filepath.Join(folder, filepath.FromSlash(common))
	if err := os.Rename(filepath.Join(folder, filepath.FromSlash(pages), "en", "event01.txt"), legacy); err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, filepath.Join(folder, editorPackageRecord), testPlayRecordBytes(old))
	if _, err := s.SetWorkspaceField("package", "folder", folder); err != nil {
		t.Fatal(err)
	}
	s = e.Document().Edits.(*mapInspectionEdits)
	readRU := func() {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(folder, mod.MissionsFile))
		if err != nil {
			t.Fatal(err)
		}
		d, err := mod.ParseMissions(s.workspace.Package.ID, mod.MissionsFile, b, nil, "ru")
		if err != nil {
			t.Fatal(err)
		}
		m := d.Missions[0]
		if err := m.ReadFiles(folder); err != nil || string(m.TextFiles["event01.txt"]) != "Legacy page" {
			t.Fatalf("RU legacy page=%q: %v", m.TextFiles, err)
		}
	}
	readRU()
	workspacePage(t, e, "event02.txt", "Added on EN")
	if _, err := s.saveWorkspacePackage(folder); err != nil {
		t.Fatal(err)
	}
	readRU()
	owned, err := missionPackageOwnership(folder, editorPackageRecord, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range owned {
		found = found || n == common
	}
	if !found {
		t.Fatal("common fallback lost ownership record")
	}
}

func TestMapPagesPackageCopiesLooseTreeAndEdits(t *testing.T) {
	f, e := workspaceFixture(t)
	workspacePage(t, e, "event01.txt", "English")
	dir := t.TempDir()
	source := filepath.Join(dir, "a.alm")
	if _, err := e.Document().Edits.(*mapInspectionEdits).SaveAs(source); err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, filepath.Join(dir, "a.text", "ru", "event01.txt"), []byte("Russian"))
	writeTestPlayInput(t, filepath.Join(dir, "a.text", "event02.txt"), []byte("Plain"))
	d, err := f.x.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("pages", "page", "event01.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("pages", "body", "Changed EN"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("pages", "page", "event02.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("pages", "body", "Changed common on EN"); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), s.workspace.Package.ID)
	if _, err := s.saveWorkspacePackage(folder); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"en/event01.txt": "Changed EN", "ru/event01.txt": "Russian", "event02.txt": "Plain", "en/event02.txt": "Changed common on EN"}
	got := tree(t, filepath.Join(folder, "maps", "a.text"))
	if len(got) != len(want) {
		t.Fatalf("tree=%q", got)
	}
	for name, b := range want {
		if string(got[name]) != b {
			t.Fatalf("%s=%q want %q", name, got[name], b)
		}
	}
}

func TestMapPagesDiskEditsRefreshReport(t *testing.T) {
	f, e := workspaceFixture(t)
	workspacePage(t, e, "event01.txt", "Before")
	dir := t.TempDir()
	source := filepath.Join(dir, "map.alm")
	if _, err := e.Document().Edits.(*mapInspectionEdits).SaveAs(source); err != nil {
		t.Fatal(err)
	}
	d, err := f.x.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Edits.(*mapInspectionEdits)
	now := time.Unix(1000, 0)
	s.clock = func() time.Time { return now }
	f.x.rules = []mapRule{{ID: "page", run: func(c *mapCheck) []mapHit { return []mapHit{{Text: string(c.pages.Files()["event01.txt"])}} }}}
	if got := s.Report(); len(got) != 1 || got[0].Text != "Before" {
		t.Fatalf("initial report=%v", got)
	}
	writeTestPlayInput(t, filepath.Join(dir, "map.text", "en", "event01.txt"), []byte("After!"))
	now = now.Add(2 * time.Second)
	if got := s.Report(); len(got) != 1 || got[0].Text != "After!" {
		t.Fatalf("stale report=%v", got)
	}
	stamp := s.textsStamp()
	now = now.Add(2 * time.Second)
	writeTestPlayInput(t, filepath.Join(dir, "map.text", "ru", "event01.txt"), []byte("Other"))
	if stamp == s.textsStamp() {
		t.Fatal("other-language tree absent from cache stamp")
	}
	if _, err := s.SetWorkspaceField("pages", "page", "event01.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("pages", "body", "Workspace"); err != nil {
		t.Fatal(err)
	}
	if got := s.Report(); len(got) != 1 || got[0].Text != "Workspace" {
		t.Fatalf("workspace override=%v", got)
	}
}
