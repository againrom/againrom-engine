package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/pathdialog"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

// gamesFixture is an editor over an install of the first game, with one of the
// second in root whose folder it does not know. Each holds the mission map
// 10.alm, and raw is the second's.
type gamesFixture struct {
	t         *testing.T
	x, second *MapInspector
	games     *EditorGames
	e         *ui.MapEditor
	root      string
	raw       []byte
	kept      []string // what the starter is handed
}

func newGamesFixture(t *testing.T) *gamesFixture {
	t.Helper()
	f := &gamesFixture{t: t, second: secondTestInspector(t), root: t.TempDir(), raw: secondFixtureMap()}
	f.x, _ = noMapEditor(t)
	f.x.font.Selector = 0
	f.second.font, f.second.archives.Base.Profile.Language = &text.Font{Selector: text.SelectorConverting}, "russian"
	f.second.archives.Root = f.root
	for _, name := range RequiredArchives() {
		writeFileAll(t, filepath.Join(f.root, name), synth.Archive(nil))
	}
	writeFileAll(t, filepath.Join(f.root, WorldArchive), synth.Archive([]synth.File{{Path: "data/itemname.bin", Data: []byte{1}}}))
	ten := MapEntry{Source: "10.alm", FromArchive: true, Name: "Ten"}
	f.x.Maps, f.second.Maps = []MapEntry{ten}, []MapEntry{ten}
	f.second.archives.Containers.Overlay("scenario/10.alm", func() ([]byte, error) { return f.raw, nil })
	f.games = NewEditorGames(f.x, EditorGamesHost{
		Open: func(dir string) (*MapInspector, error) {
			if dir != f.root {
				t.Errorf("the install read is %s", dir)
			}
			return f.second, nil
		},
		Keep: func(game, dir string) error { f.kept = append(f.kept, game, dir); return nil },
	})
	f.e = f.x.Editor()
	f.e.SetPanelProfile([]byte(`{"recent":{"maps":[{"path":"scenario/10.alm","name":"Ten"}]}}`), nil, func([]byte) error { return nil })
	f.e.Layout(1920, 1080)
	return f
}

// answer presses a button of the open question, which says notes.
func (f *gamesFixture) answer(button int, notes ...string) {
	f.t.Helper()
	for _, want := range notes {
		if !strings.Contains(strings.Join(f.e.PromptNotes(), "\n"), want) {
			f.t.Fatalf("the question says %q, not %q", f.e.PromptNotes(), want)
		}
	}
	// A path dialog takes the release of the press that opened it: the buttons are up before the next.
	f.e.Pointer(ui.Input{}, time.Unix(10, 0))
	r, ok := f.e.FindControl(ui.ControlQuery{Role: ui.ControlPromptButton, N: button})
	mockClicker(f.t).click(f.e, r, ok, "the question's button")
}

// A map or a mod of the other game makes the editor that game's, and what does
// not open leaves the map, the mod and the game as they were: a map that does
// not read, a game with no folder, a tool call that lacks an answer, a
// cancelled question and a folder of another game. Names of things follow the
// install shown, a Russian one here, and the menu stays English.
func TestEditorBecomesTheGameOfWhatItOpens(t *testing.T) {
	for _, mode := range []string{"known", "choose", "cancel", "broken", "blocked", "blocked alone", "ordinary open"} {
		t.Run("mod and map/"+mode, func(t *testing.T) {
			f := newGamesFixture(t)
			parent, source := t.TempDir(), "rom2:scenario/10.alm"
			blocked := mode == "blocked" || mode == "blocked alone"
			if blocked {
				parent = f.root
			}
			if mode == "blocked alone" {
				source = ""
			}
			dir := writeEditorMod(t, parent, "[[mission]]\nkind='replace'\nkey='ambush'\nnumber=10\nmap='maps/ten.alm'\n")
			writeFileAll(t, filepath.Join(dir, "mod.toml"), []byte(strings.ReplaceAll(editorModManifest, "rom1", "rom2")))
			writeFileAll(t, filepath.Join(dir, "maps", "ten.alm"), f.raw)
			if mode == "ordinary open" {
				f.e.OpenPath(dir)
				if f.e.PromptTitle() == "" {
					t.Fatal("no question about the mod")
				}
				path := recentListMap(t, t.TempDir(), "ordinary")
				if err := f.e.Open(path); err != nil || f.e.Document() == nil || !sameSaveName(f.e.Document().Source, path) {
					t.Fatalf("ordinary open while the mod is pending: %v, %s", err, f.e.Message())
				}
				return
			}
			known := mode == "known" || blocked
			if known {
				if _, err := f.games.TakeGameFolder("rom2", f.root); err != nil {
					t.Fatal(err)
				}
			}
			if err := f.e.OpenStartupMod(dir, source); err != nil {
				t.Fatal(err)
			}
			if mode == "cancel" {
				f.answer(1, f.games.GameName("rom2"))
			} else if !known {
				if mode == "broken" {
					writeFileAll(t, filepath.Join(dir, "mod.toml"), []byte("id = ["))
				}
				called := installInspectionDialog(f.e, "", pathdialog.Result{Path: f.root})
				f.answer(0, f.games.GameName("rom2"))
				finishInspectionDialog(t, f.e, called, pathdialog.ChooseFolder)
			}
			d, m := f.e.Document(), f.second.mod
			if blocked && !strings.Contains(f.e.Message(), dir) {
				t.Fatalf("missing mod refusal for %s: %q", dir, f.e.Message())
			}
			if mode == "cancel" || mode == "broken" || blocked {
				if d != nil || m != nil || f.x.mod != nil || f.games.GameNow() != "rom1" || f.e.ModWindowOpen() {
					t.Fatalf("partial start after %s: %s", mode, f.e.Message())
				}
				return
			}
			if d == nil || d.Source != "scenario/10.alm" || f.games.GameNow() != "rom2" || m == nil || !sameSaveName(m.dir, dir) {
				t.Fatalf("expected scenario/10.alm in %s: %s", dir, f.e.Message())
			}
			if _, ok := m.entryFor(d.Source); !ok {
				t.Fatal("the opened map lacks its mod entry")
			}
		})
	}
	f := newGamesFixture(t)
	x, second, games, e, root, raw, answer := f.x, f.second, f.games, f.e, f.root, f.raw, f.answer
	dir := t.TempDir()
	first, other, broken := recentListMap(t, dir, "first"), filepath.Join(dir, "other.alm"), filepath.Join(dir, "broken.alm")
	writeFileAll(t, other, raw)
	writeFileAll(t, broken, raw[:len(raw)/2])
	shows := func(when string, game base.Game, source string) {
		t.Helper()
		if d := e.Document(); games.GameNow() != string(game) || d == nil || !sameSaveName(d.Source, source) || e.OpenMapCount() != 1 {
			t.Fatalf("%s: game %s, document %v, %d maps open: %q", when, games.GameNow(), d != nil, e.OpenMapCount(), e.Message())
		}
	}
	open := func(path string) {
		t.Helper()
		if err := e.Open(path); err != nil {
			t.Fatal(err)
		}
	}
	rom1, rom2 := string(base.GameROM1), string(base.GameROM2)

	open(first)
	shows("the first map", base.GameROM1, first)
	if err := e.Open(broken); err == nil {
		t.Fatal("a broken map of the other game opened")
	}
	shows("the broken map", base.GameROM1, first)

	tool, must := editorMCP(t, e)
	if r := tool("open", map[string]any{"path": other}); !r.IsError || !strings.Contains(r.Content[0].Text, games.GameName(rom2)) {
		t.Fatalf("a call for a game with no folder answers %+v", r)
	}
	shows("the refused call", base.GameROM1, first)

	open(other)
	answer(1, games.GameName(rom2))
	shows("the cancelled question", base.GameROM1, first)
	if notes := strings.Join(e.PromptNotes(), "\n"); strings.Contains(notes, games.GameName(rom2)) {
		t.Fatalf("the cancelled question stays: %q", notes)
	}

	open(other)
	for _, folder := range []string{t.TempDir(), root} {
		called := installInspectionDialog(e, "", pathdialog.Result{Path: folder})
		answer(0, games.GameName(rom2))
		finishInspectionDialog(t, e, called, pathdialog.ChooseFolder)
		if folder != root {
			shows("the wrong folder", base.GameROM1, first)
			answer(0, folder)
			finishInspectionDialog(t, e, called, pathdialog.ChooseFolder)
		}
	}
	shows("the other game's map", base.GameROM2, other)
	if !slices.Equal(f.kept, []string{rom2, root}) {
		t.Fatalf("the starter is handed %q", f.kept)
	}
	def, _ := fieldOfKey(e.Document().Edits.(*mapInspectionEdits).Fields(ui.KindUnit, 0), "definition")
	if len(def.Choices) == 0 || def.Choices[0].Label != "600: Гоблин с копьем" || second.word("editor.unit.kind.creature") != "Creature" {
		t.Fatalf("the unit's choices are %+v beside the menu word %q", def.Choices, second.word("editor.unit.kind.creature"))
	}
	if second.letters() != second {
		t.Fatal("the names of a Russian install are not written by its code page")
	}
	x.font.Selector = text.SelectorConverting
	if second.letters() != x {
		t.Fatal("a Russian menu is not written by its own code page")
	}
	x.font.Selector = 0
	if got := must("state", map[string]any{}).Content[0].Text; !strings.Contains(got, `"game":"`+rom2+`"`) {
		t.Fatal("state does not name the game shown")
	}
	if b, err := os.ReadFile(other); err != nil || string(b) != string(raw) {
		t.Fatalf("opening wrote the map: %v", err)
	}
	if second.menuLanguage() != x.menuLanguage() {
		t.Fatal("the menu changed its language with the game")
	}

	// A mod is of the games its manifest names.
	mods := t.TempDir()
	manifest := func(id, serves string) string {
		dir := writeNamedEditorMod(t, mods, id, "")
		writeFileAll(t, filepath.Join(dir, "mod.toml"), []byte(strings.NewReplacer(`"ambush"`, `"`+id+`"`, "applies-to = [\"rom1\"]\n", serves).Replace(editorModManifest)))
		return dir
	}
	mod := func(when, dir string) {
		t.Helper()
		if games.GameNow() != rom1 || x.mod == nil || !sameSaveName(x.mod.dir, dir) || second.mod != nil || e.Document() != nil || !e.ModWindowOpen() {
			t.Fatalf("%s: game %s, mod %v, document %v: %q", when, games.GameNow(), x.mod, e.Document() != nil, e.Message())
		}
	}
	one := manifest("one", "applies-to = [\"rom1\"]\n")
	e.OpenPath(one)
	mod("the first game's mod", one)
	open(other)
	shows("the map after the mod", base.GameROM2, other)
	if x.mod != nil {
		t.Fatal("the mod of the game left stays open")
	}
	both := manifest("shared", "applies-to = [\"rom1\", \"rom2\"]\n")
	e.OpenPath(both)
	shows("the question about both games", base.GameROM2, other)
	answer(0, "shared")
	mod("the mod for both games", both)
	open(other)
	e.OpenPath(both)
	mod("the mod asked about before", both)
	must("set", map[string]any{"at": "mod/package", "fields": map[string]any{"closemod": ""}})
	if x.mod != nil {
		t.Fatal("the shared mod stayed open")
	}
	manifest("shared", "applies-to = [\"rom2\"]\n")
	e.OpenPath(filepath.Join(both, "mod.toml"))
	if games.GameNow() != rom2 || second.mod == nil || !sameSaveName(second.mod.dir, both) {
		t.Fatalf("the mod now serves only the second game, reopened for %s: %q", games.GameNow(), e.Message())
	}
	open(first)

	// A mod that names no game is of the game its maps are of.
	silent := manifest("silent", "")
	writeModText(t, silent, "maps/en/map.alm", string(raw))
	for _, c := range []struct {
		path  string
		isMod bool
	}{{silent, true}, {"rom2:scenario/10.alm", false}} {
		if need, err := games.GameNeed(c.path, c.isMod); err != nil || need.Game != rom2 || need.Missing || len(need.Choices) != 0 {
			t.Fatalf("%s needs %+v: %v", c.path, need, err)
		}
	}
	if got := games.GameSource("scenario/10.alm"); got != "rom1:scenario/10.alm" {
		t.Fatalf("an old recent line reads %q", got)
	}

	// Both installs hold a map of the same key, and the last maps tell them apart.
	open("rom2:scenario/10.alm")
	shows("the other install's map", base.GameROM2, "scenario/10.alm")
	e.ShowRecentList(false)
	of1, of2 := recentListRow(e, games.GameName(rom1)), recentListRow(e, x.word("editor.start.home.game"))
	if lines := e.RecentListLines(); of1 < 0 || of2 < 0 || of1 == of2 || strings.Contains(strings.Join(lines, "\n"), ":scenario/") {
		t.Fatalf("the last maps are %q", lines)
	}

	// A map that a mod without text pages holds is not changed by being opened.
	e.OpenPath(silent)
	if err := e.OpenModMap(1); err != nil || e.Document() == nil || second.mod == nil || e.Dirty() || second.modHost().(*mapInspectionEdits).Dirty() {
		t.Fatalf("the map of the mod without pages opens unsaved: %v, %q", err, e.Message())
	}
	if b, err := os.ReadFile(filepath.Join(silent, "maps", "en", "map.alm")); err != nil || string(b) != string(raw) {
		t.Fatalf("opening wrote the map of the mod: %v", err)
	}
}

func TestEditorWindowAsksForAnotherModAfterACommandChoseItsGame(t *testing.T) {
	mods := t.TempDir()
	shared := func(id string) string {
		dir := writeNamedEditorMod(t, mods, id, "")
		body := strings.NewReplacer(`"ambush"`, `"`+id+`"`, `["rom1"]`, `["rom1", "rom2"]`).Replace(editorModManifest)
		writeFileAll(t, filepath.Join(dir, "mod.toml"), []byte(body))
		writeFileAll(t, filepath.Join(dir, "main.star"), []byte("def init(game, settings):\n    pass\n"))
		return dir
	}
	f := newGamesFixture(t)
	if _, err := f.games.TakeGameFolder("rom2", f.root); err != nil {
		t.Fatal(err)
	}
	_, must := editorMCP(t, f.e)
	north, south := shared("north"), shared("south")
	must("set", map[string]any{"at": "mod/package", "fields": map[string]any{"folder-open": north, "game": "rom1"}})
	if f.x.mod == nil || !sameSaveName(f.x.mod.dir, north) {
		t.Fatalf("the command did not open north: %q", f.e.Message())
	}
	f.e.OpenPath(filepath.Join(south, "mod.toml"))
	if f.x.mod == nil || !sameSaveName(f.x.mod.dir, north) {
		t.Fatalf("opening south replaced north before asking its game: %q", f.e.Message())
	}
	f.answer(0, "south")
	if f.x.mod == nil || !sameSaveName(f.x.mod.dir, south) {
		t.Fatalf("south did not open for the chosen game: %q", f.e.Message())
	}
}

// The editor starts with no game asked. The list of maps names the maps of both
// games and finds the folder it lacks, a new map and a new mod ask their game,
// and a tool call names it.
func TestNewWorkAsksItsGameAndTheListShowsBoth(t *testing.T) {
	f := newGamesFixture(t)
	x, second, games, e := f.x, f.second, f.games, f.e
	mods := t.TempDir()
	x.SetTestPlay(TestPlayHost{ModsFolder: mods})
	second.SetTestPlay(TestPlayHost{ModsFolder: mods})
	rom1, rom2 := string(base.GameROM1), string(base.GameROM2)
	name1, name2 := games.GameName(rom1), games.GameName(rom2)
	tool, must := editorMCP(t, e)
	for _, args := range []map[string]any{{"at": "map", "width": 48, "height": 48}, {"at": "mod", "id": "none", "title": "None"}, {"at": "map", "width": 48, "height": 48, "game": "other"}} {
		if r := tool("add", args); !r.IsError || !strings.Contains(r.Content[0].Text, rom1+", "+rom2) {
			t.Fatalf("add %v with nothing open answers %+v", args, r)
		}
	}
	if len(e.PromptNotes()) != 0 || e.Document() != nil {
		t.Fatalf("the editor starts with %q", e.PromptNotes())
	}

	// The list: the folder it lacks is chosen from its own row.
	if err := e.Key("catalog"); err != nil {
		t.Fatal(err)
	}
	at := func(lines []string, want string) int {
		return slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == want })
	}
	ten := func(x *MapInspector) string {
		rows := x.editorMaps()
		return rows[len(rows)-1].Label
	}
	lines := e.ListLines()
	missing := at(lines, name2+": "+x.word("editor.picker.nofolder"))
	if at(lines, name1+": "+x.word("editor.picker.new")) != 0 || at(lines, ten(x)) < 0 || missing < 0 {
		t.Fatalf("with one folder the list is %q", lines)
	}
	called := installInspectionDialog(e, "", pathdialog.Result{Path: f.root})
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlListRow, N: missing + 1})
	if !ok {
		t.Fatalf("row %d is out of view: %q", missing+1, lines)
	}
	openMapsClick(e, r.Min.Add(r.Size().Div(2)))
	if err := e.Key("enter"); err != nil && len(e.PromptNotes()) == 0 {
		t.Fatal(err)
	}
	f.answer(0, name2)
	finishInspectionDialog(t, e, called, pathdialog.ChooseFolder)
	lines = e.ListLines()
	ten2 := ten(second)
	if ten2 == ten(x) {
		ten2 += " (" + name2 + ")"
	}
	for _, want := range []string{name1 + ": " + x.word("editor.picker.single"), name2 + ": " + x.word("editor.picker.new"), name2 + ": " + x.word("editor.picker.single"), ten(x), ten2, "48 x 48", "48 x 48 (" + name2 + ")", "144 x 144"} {
		if at(lines, want) < 0 {
			t.Fatalf("the list of both games lacks %q: %q", want, lines)
		}
	}
	if games.GameNow() != rom1 || x.letters() != second {
		t.Fatalf("the list made the editor %s's, or draws the second game's names without its code page", games.GameNow())
	}

	// A new mod asks, keeps what is typed when its game changes, and is of the game chosen.
	file := func(row string) {
		t.Helper()
		e.Pointer(ui.Input{}, time.Unix(11, 0))
		mockBarOpen(t, e, "file")
		n, _ := e.MenuRow("file", row)
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlMenuRow, N: n})
		mockClicker(t).click(e, r, ok, row)
	}
	form := func(game string) {
		t.Helper()
		line, _ := fieldOfKey(e.ObjectFields(), startGameKey)
		if games.GameNow() != game || !e.ModWindowOpen() || x.mod != nil || second.mod != nil || line.TextValue != games.GameName(game) {
			t.Fatalf("the form of a mod of %s: game %s names %q", game, games.GameNow(), line.TextValue)
		}
	}
	file("newmod")
	f.answer(0, x.word("editor.game.which.newmod"))
	form(rom1)
	for key, value := range map[string]string{"id": "typed", "title": "Typed"} {
		if _, err := x.modHost().SetWorkspaceField("package", key, value); err != nil {
			t.Fatal(err)
		}
	}
	must("set", map[string]any{"at": "mod/package", "fields": map[string]any{ui.ModNewGameKey: ""}})
	f.answer(1, x.word("editor.game.which.newmod"))
	form(rom2)
	if _, err := second.modHost().SetWorkspaceField("package", "newmod", ""); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(mods, "typed", "mod.toml")); err != nil || !strings.Contains(string(b), `"rom2"`) || strings.Contains(string(b), `"rom1"`) {
		t.Fatalf("the new mod's manifest: %v\n%s", err, b)
	}
	must("set", map[string]any{"at": "mod/package", "fields": map[string]any{"closemod": ""}})
	report := commandReport(t, must("add", map[string]any{"at": "mod", "id": "called", "title": "Called", "game": rom1}))
	if m, _ := report["mod"].(map[string]any); m["id"] != "called" || games.GameNow() != rom1 || x.mod == nil {
		t.Fatalf("a call for a mod of the first game answers %v in %s", report, games.GameNow())
	}

	// Straight after that a new map asks its game, then its size and its mode. A
	// cancel of either question comes back to the mod.
	file("new")
	f.answer(2, x.word("editor.game.which.newmap"))
	for range 2 {
		if e.PromptTitle() != "" || !e.ModWindowOpen() || x.mod == nil {
			t.Fatalf("a cancelled new map leaves the question %q, the mod window %v", e.PromptTitle(), e.ModWindowOpen())
		}
		file("new")
		f.answer(1, x.word("editor.game.which.newmap"))
		f.answer(1)
	}
	file("new")
	f.answer(1, x.word("editor.game.which.newmap"))
	f.answer(0)
	f.answer(0)
	if d := e.Document(); d == nil || games.GameNow() != rom2 || !strings.HasPrefix(d.Source, "new/80x80") || x.mod != nil {
		t.Fatalf("the new map: document %v, game %s: %q", d != nil, games.GameNow(), e.Message())
	}
	must("add", map[string]any{"at": "map", "width": 64, "height": 64, "game": rom1, "discard": true})
	if d := e.Document(); games.GameNow() != rom1 || !strings.HasPrefix(d.Source, "new/64x64") {
		t.Fatalf("a call for a map of the first game leaves %s in %s", d.Source, games.GameNow())
	}

	// A new mod or a mod of the other game over unsaved work, cancelled, leaves the
	// window as it was.
	must("set", map[string]any{"at": "map", "width": 72, "height": 72})
	source := e.Document().Source
	for what, ask := range map[string]func(){
		"New mod":    func() { file("newmod"); f.answer(1) },
		"Open a mod": func() { e.OpenPath(filepath.Join(mods, "typed")) },
	} {
		if ask(); len(e.PromptNotes()) == 0 || !e.ModWindowOpen() {
			t.Fatalf("%s over unsaved work does not ask: %q", what, e.Message())
		}
		f.answer(2)
		if d := e.Document(); e.PromptTitle() != "" || e.ModWindowOpen() || games.GameNow() != rom1 || d == nil || d.Source != source || !e.Dirty() {
			t.Fatalf("%s, cancelled: question %q, mod window %v, game %s, unsaved %v", what, e.PromptTitle(), e.ModWindowOpen(), games.GameNow(), e.Dirty())
		}
	}
}
