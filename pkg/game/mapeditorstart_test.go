package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/internal/synth"
	"againrom/pkg/ui"

	"github.com/hajimehoshi/ebiten/v2"
)

// recentListSettle waits until the disk has answered for every line.
func recentListSettle(e *ui.MapEditor) {
	for end := time.Now().Add(10 * time.Second); e.RecentListReading() && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
}

// recentListRow is the page's row whose text holds want, -1 for none.
func recentListRow(e *ui.MapEditor, want string) int {
	recentListSettle(e)
	return slices.IndexFunc(e.RecentListLines(), func(l string) bool { return strings.Contains(l, want) })
}

func recentListPress(t *testing.T, e *ui.MapEditor, row, button int) {
	t.Helper()
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPanelRow, N: row, K: button})
	mockClicker(t).click(e, r, ok, "the recent list's row")
}

// The recent list keeps the last maps and mods over a restart, opens a map with
// its mod, stands over an open map without closing it, and says in one line
// that a mod's folder is gone; its dead line is taken off with its button.
func TestRecentListOpensAndForgetsTheLastMapsAndMods(t *testing.T) {
	s, dir, path := mapInModFolder(t)
	x := s.inspector
	var kept []byte
	start := func(data []byte) *ui.MapEditor {
		x.setEditorMod(nil)
		x.noMap, x.openMaps = nil, nil
		e := x.Editor()
		e.SetPanelProfile(data, nil, func(b []byte) error { kept = b; return nil })
		e.Layout(1280, 800)
		e.ShowRecentList(false)
		return e
	}
	e := start(nil)
	if !e.RecentListOpen() || recentListRow(e, x.word("editor.start.none")) < 0 {
		t.Fatalf("the first start shows %q", e.RecentListLines())
	}
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	if e.RecentListOpen() {
		t.Fatal("the page stands over the map just opened")
	}
	opened := e.Document()
	e.ShowRecentList(false)
	if !e.RecentListOpen() || e.Document() != opened {
		t.Fatal("the page closed the open map")
	}
	if err := e.Key("escape"); err != nil || e.RecentListOpen() || e.Document() != opened {
		t.Fatalf("Esc does not return to the map: %v", err)
	}
	recentListSettle(e)

	e = start(kept)
	home := strings.TrimSpace(strings.SplitN(x.word("editor.start.home.mod"), "%s", 2)[0])
	row := recentListRow(e, home)
	if row < 0 {
		t.Fatalf("no map with its mod in %q", e.RecentListLines())
	}
	recentListPress(t, e, row, 0)
	if d := e.Document(); d == nil || !sameSaveName(d.Source, path) || x.mod == nil || !sameSaveName(x.mod.dir, dir) {
		t.Fatalf("the row opened %v with mod %v", e.Document(), x.mod)
	}

	recentListSettle(e)
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	e = start(kept)
	if row = recentListRow(e, filepath.Base(path)); row < 0 {
		t.Fatalf("the gone map's path is not shown in %q", e.RecentListLines())
	}
	recentListPress(t, e, row, 0)
	why := strings.TrimSpace(strings.SplitN(x.word("editor.start.gone.home"), "%s", 2)[0])
	if e.Document() != nil || !e.RecentListOpen() || recentListRow(e, strings.Fields(why)[0]) != 0 {
		t.Fatalf("the gone map says %q", e.RecentListLines())
	}
	recentListPress(t, e, recentListRow(e, filepath.Base(path)), 1)
	if recentListRow(e, filepath.Base(path)) >= 0 || strings.Contains(string(kept), filepath.Base(path)) {
		t.Fatalf("the line taken off stays: %q, %s", e.RecentListLines(), kept)
	}

	// A call names no path, refuses the dead mod and takes it off too.
	tool, must := editorMCP(t, e)
	listed := must("find", map[string]any{"at": "recent"}).Content[0].Text
	var lists struct{ Maps, Mods []struct{ Gone bool } }
	if err := json.Unmarshal([]byte(listed), &lists); err != nil || len(lists.Maps) != 0 || len(lists.Mods) != 1 || !lists.Mods[0].Gone || strings.Contains(listed, filepath.Base(dir)+`\`) {
		t.Fatalf("open of a recent line lists %s: %v", listed, err)
	}
	if r := tool("open", map[string]any{"at": "recent/mods/1"}); !r.IsError || strings.Contains(r.Content[0].Text, filepath.Dir(dir)) {
		t.Fatalf("the dead mod opens: %+v", r)
	}
	must("remove", map[string]any{"at": "recent/mods/1"})
	if n := recentListRow(e, x.word("editor.start.none")); n < 0 || strings.Contains(string(kept), "recent") {
		t.Fatalf("the lists are not empty: %q, %s", e.RecentListLines(), kept)
	}

	// The command line's mod folder opens as a mod, and two copies of one
	// mod are two lines read apart by their paths.
	if err := os.Rename(dir+"-moved", dir); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(t.TempDir(), filepath.Base(dir))
	if err := os.CopyFS(second, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{dir, second} {
		e.OpenPath(folder)
		if x.mod == nil || !sameSaveName(x.mod.dir, folder) {
			t.Fatalf("%s opened the mod %v: %q", folder, x.mod, e.Message())
		}
		e.ShowRecentList(true)
	}
	for _, folder := range []string{dir, second} {
		if !slices.ContainsFunc(e.RecentListLines(), func(l string) bool { return strings.HasSuffix(l, "   "+folder) }) {
			t.Fatalf("no line of the mod at %s in %q", folder, e.RecentListLines())
		}
	}

	recentListKeepsWork(t)
	recentListCallsTellNoPath(t)
}

// recentListOf is an editor with no map open on its recent list, whose lists
// hold the maps and the mods given.
func recentListOf(t *testing.T, maps, mods []ui.RecentEntry) (*MapInspector, *ui.MapEditor) {
	t.Helper()
	b, err := json.Marshal(map[string]any{"recent": map[string]any{"maps": maps, "mods": mods}})
	if err != nil {
		t.Fatal(err)
	}
	x, e := noMapEditor(t)
	e.SetPanelProfile(b, nil, func([]byte) error { return nil })
	e.ShowRecentList(false)
	return x, e
}

func recentListMap(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name+".alm")
	writeFileAll(t, path, synth.ALM(synth.ALMOptions{Width: 8, Height: 8, Name: name}))
	return path
}

// recentListKeepsWork leaves a changed mod with no map. A loose map's line
// saves it unasked; another mod's line and closing ask. A changed map's own
// line goes back to it.
func recentListKeepsWork(t *testing.T) {
	loose := recentListMap(t, t.TempDir(), "loose")
	maps := []ui.RecentEntry{{Path: loose, Name: "loose"}}
	other := snowFieldMod(t, nil)
	mods := []ui.RecentEntry{{Path: other, Name: "other"}}
	changed := func(title string) (*MapInspector, *ui.MapEditor, string) {
		x, e := recentListOf(t, maps, mods)
		dir := snowFieldMod(t, nil)
		e.OpenPath(filepath.Join(dir, "mod.toml"))
		if x.mod == nil || !sameSaveName(x.mod.dir, dir) || e.Document() != nil {
			t.Fatalf("the manifest opened the mod %v: %q", x.mod, e.Message())
		}
		if _, err := x.modHost().SetWorkspaceField("package", "title", title); err != nil {
			t.Fatal(err)
		}
		return x, e, filepath.Join(dir, "mod.toml")
	}
	written := func(manifest, title string) bool {
		b, err := os.ReadFile(manifest)
		return err == nil && strings.Contains(string(b), title)
	}
	x, e, manifest := changed("Kept by a line")
	e.ShowRecentList(false)
	recentListPress(t, e, recentListRow(e, "loose"), 0)
	if !written(manifest, "Kept by a line") || len(e.PromptNotes()) != 0 || x.mod != nil || e.Document() == nil || !sameSaveName(e.Document().Source, loose) {
		t.Fatalf("the line wrote the mod %v, asks %q and opened %v: %q", written(manifest, "Kept by a line"), e.PromptNotes(), e.Document(), e.Message())
	}
	was := e.Document()
	if _, err := was.Edits.(*mapInspectionEdits).SetWorkspaceField("metadata", "name", "changed"); err != nil {
		t.Fatal(err)
	}
	e.ShowRecentList(false)
	recentListPress(t, e, recentListRow(e, "loose"), 0)
	if e.Document() != was || !e.Dirty() || len(e.PromptNotes()) != 0 || e.RecentListOpen() {
		t.Fatalf("the open map's line does not go back to it: %q", e.PromptNotes())
	}

	x, e, manifest = changed("Kept by a mod")
	e.ShowRecentList(true)
	recentListPress(t, e, recentListRow(e, other), 0)
	if len(e.PromptNotes()) == 0 || sameSaveName(x.mod.dir, other) || written(manifest, "Kept by a mod") {
		t.Fatalf("the changed mod is left for another without a question: %q", e.Message())
	}
	if err := e.Key("enter"); err != nil || !written(manifest, "Kept by a mod") || !sameSaveName(x.mod.dir, other) {
		t.Fatalf("Save wrote %v and opened the mod %s: %v", written(manifest, "Kept by a mod"), x.mod.dir, err)
	}

	_, e, manifest = changed("Kept by the close")
	e.ShowRecentList(false)
	recentListSettle(e)
	if err := e.Key("close"); err != nil || len(e.PromptNotes()) == 0 {
		t.Fatalf("the close asks %q: %v", e.PromptNotes(), err)
	}
	if err := e.Key("enter"); err != ebiten.Termination || !written(manifest, "Kept by the close") {
		t.Fatalf("Save and close: %v, written %v", err, written(manifest, "Kept by the close"))
	}
}

// recentListCallsTellNoPath opens by a call a map whose mod is gone from its
// folder, a mod whose id is not its folder's name and a map that does not: no answer holds
// a folder of the user, and what did not open is an error.
func recentListCallsTellNoPath(t *testing.T) {
	root := t.TempDir()
	secret := filepath.Base(filepath.Dir(root))
	left := recentListMap(t, filepath.Join(root, "left"), "in")
	broken := filepath.Join(root, "broken")
	writeFileAll(t, filepath.Join(broken, "mod.toml"), []byte("id = \"other\"\ntitle = \"Broken\"\nversion = \"1.0.0\"\napi = 1\napplies-to = [\"rom1\"]\n"))
	writeFileAll(t, filepath.Join(root, "bad.alm"), []byte("no map"))
	_, e := recentListOf(t,
		[]ui.RecentEntry{{Path: left, Name: "in", Dir: filepath.Dir(left), Home: "Left"}, {Path: filepath.Join(root, "bad.alm"), Name: "bad"}},
		[]ui.RecentEntry{{Path: broken, Name: "Broken"}})
	e.ShowRecentList(true)
	recentListPress(t, e, recentListRow(e, "Broken"), 0)
	if !e.RecentListOpen() || recentListRow(e, "Broken: ") != 0 {
		t.Fatalf("the page does not say why the mod did not open: %q", e.RecentListLines())
	}
	tool, _ := editorMCP(t, e)
	for _, c := range []struct {
		name    string
		args    map[string]any
		refused bool
	}{
		{"open", map[string]any{"at": "recent/mods/1"}, true},
		{"open", map[string]any{"at": "recent/maps/2"}, true},
		{"open", map[string]any{"at": "recent/maps/2", "discard": true}, true},
		{"find", map[string]any{"at": "recent"}, false},
		{"open", map[string]any{"at": "recent/maps/1"}, false},
		{"remove", map[string]any{"at": "recent/mods/1"}, false},
	} {
		r := tool(c.name, c.args)
		if text := r.Content[0].Text; r.IsError != c.refused || strings.Contains(text, secret) {
			t.Fatalf("%s %v answers error %v: %s", c.name, c.args, r.IsError, text)
		}
	}
	recentListSettle(e)
}
