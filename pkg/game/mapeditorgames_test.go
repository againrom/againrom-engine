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

// A map or a mod of the other game makes the editor that game's, and what does
// not open leaves the map, the mod and the game as they were: a map that does
// not read, a game with no folder, a tool call that lacks an answer, a
// cancelled question and a folder of another game. Names of things follow the
// install shown, a Russian one here, and the menu stays English.
func TestEditorBecomesTheGameOfWhatItOpens(t *testing.T) {
	x, _ := noMapEditor(t)
	second := secondTestInspector(t)
	x.font.Selector = 0
	second.font, second.archives.Base.Profile.Language = &text.Font{Selector: text.SelectorConverting}, "russian"
	root := t.TempDir()
	second.archives.Root = root
	for _, name := range RequiredArchives() {
		writeFileAll(t, filepath.Join(root, name), synth.Archive(nil))
	}
	writeFileAll(t, filepath.Join(root, WorldArchive), synth.Archive([]synth.File{{Path: "data/itemname.bin", Data: []byte{1}}}))
	raw := secondFixtureMap()
	ten := MapEntry{Source: "10.alm", FromArchive: true, Name: "Ten"}
	x.Maps, second.Maps = []MapEntry{ten}, []MapEntry{ten}
	second.archives.Containers.Overlay("scenario/10.alm", func() ([]byte, error) { return raw, nil })
	var kept []string
	games := NewEditorGames(x, EditorGamesHost{
		Open: func(dir string) (*MapInspector, error) {
			if dir != root {
				t.Errorf("the install read is %s", dir)
			}
			return second, nil
		},
		Keep: func(game, dir string) error { kept = append(kept, game, dir); return nil },
	})
	e := x.Editor()
	e.SetPanelProfile([]byte(`{"recent":{"maps":[{"path":"scenario/10.alm","name":"Ten"}]}}`), nil, func([]byte) error { return nil })
	e.Layout(1920, 1080)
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
	answer := func(button int, notes ...string) {
		t.Helper()
		for _, want := range notes {
			if !strings.Contains(strings.Join(e.PromptNotes(), "\n"), want) {
				t.Fatalf("the question says %q, not %q", e.PromptNotes(), want)
			}
		}
		// A path dialog takes the release of the press that opened it: the buttons are up before the next.
		e.Pointer(ui.Input{}, time.Unix(10, 0))
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPromptButton, N: button})
		mockClicker(t).click(e, r, ok, "the question's button")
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
	if !slices.Equal(kept, []string{rom2, root}) {
		t.Fatalf("the starter is handed %q", kept)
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
}
