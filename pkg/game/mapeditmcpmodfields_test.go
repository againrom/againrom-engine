package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/editormcp"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// modHarness is an editor at 1920x1080, its mod's folder and an MCP client
// on the editor.
type modHarness struct {
	x          *MapInspector
	e          *ui.MapEditor
	dir        string
	tool, must func(string, any) editormcp.Result
}

// modFieldsMod is an editor over the fixture install install makes, with a
// new mod made through set's folder in mods (a temporary folder
// when ""); the map open in the editor goes into the mod.
func modFieldsMod(t *testing.T, install func(*testing.T, *MapInspector) string) modHarness {
	t.Helper()
	f, e := workspaceFixture(t)
	withInstallTable(f.x)
	mods := install(t, f.x)
	if mods == "" {
		mods = t.TempDir()
	}
	e.Layout(1920, 1080)
	tool, must := editorMCP(t, e)
	h := modHarness{x: f.x, e: e, dir: filepath.Join(mods, "authored-map"), tool: tool, must: must}
	h.set(t, "package", "folder", h.dir)
	return h
}

// pagesInstall is the install of the character pages.
func pagesInstall(t *testing.T, x *MapInspector) string {
	charactersInstall(t, x, "en")
	return ""
}

// set is one set call that must be taken.
func (h modHarness) set(t *testing.T, scope, key, value string) map[string]any {
	t.Helper()
	if scope == ui.ModItemsScope && isSeedItemKey(key) {
		seedItem(t, h.edits(), key, value)
		return map[string]any{}
	}
	if p, ok := ui.ModRowPageOf(scope); ok {
		scope = p.Name()
	}
	r := h.tool("set", map[string]any{"at": "mod/" + scope, "fields": map[string]any{key: value}})
	if r.IsError {
		t.Fatalf("set %s %s = %q: %s", scope, key, value, r.Content[0].Text)
	}
	return commandReport(t, r)
}

// modFieldsRead is read of scope as plain values.
type modFieldsRead struct {
	Fields  []modFieldRead
	Buttons []struct{ Key, Value, Caption string }
	Asks    map[string]any
}

// modFieldRead is one field read lists.
type modFieldRead struct {
	Key, Kind, Value, Group, Of string
	Enabled                     bool
	Choices                     []struct {
		Value int64
		Label string
	}
}

func (h modHarness) fields(t *testing.T, scope string) modFieldsRead {
	t.Helper()
	if p, ok := ui.ModRowPageOf(scope); ok {
		scope = p.Name()
	}
	r := h.must("read", map[string]any{"at": "mod/" + scope, "controls": true})
	var out modFieldsRead
	if err := json.Unmarshal([]byte(r.Content[0].Text), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// value is the value read gives field key of scope; false when the
// scope lists no such field.
func (h modHarness) value(t *testing.T, scope, key string) (string, bool) {
	t.Helper()
	for _, f := range h.fields(t, scope).Fields {
		if f.Key == key {
			return f.Value, true
		}
	}
	return "", false
}

// edits is the host of the map the editor shows.
func (h modHarness) edits() *mapInspectionEdits { return h.e.Document().Edits.(*mapInspectionEdits) }

// loaded is the saved mod as the game's mod reader loads it.
func (h modHarness) loaded(t *testing.T) (mod.Entry, modrt.Result) {
	t.Helper()
	entries, err := mod.Resolve(filepath.Dir(h.dir), []string{filepath.Base(h.dir)})
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	res, err := modrt.Load(entries, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatalf("the saved mod is refused: %v", err)
	}
	return entries[0], res
}

// modPageCase is one page's round: the calls that add a row, a field set
// (keyOf names its key where set gives none) and what read then
// lists, a value the page refuses with its words, and what the game's mod
// reader finds of the set in the saved mod. listed, where set, is the key
// prefix of a field the set adds; else the set field reads the set value.
type modPageCase struct {
	scope  string
	add    func(t *testing.T, h modHarness)
	set    [2]string
	keyOf  func(modFieldsRead) string
	listed string
	refuse [3]string
	finds  func(e mod.Entry, res modrt.Result) bool
	// draft, where set, is the held file the mod reader reads from the
	// draft instead of the saved mod: the fixture install cannot build the
	// game's context a save of that kind checks.
	draft string
}

// round reads the page, adds, sets, is refused with the page's words and no
// change, saves, and finds the set through the mod reader.
func (c modPageCase) round(t *testing.T, h modHarness) {
	t.Helper()
	if r := h.fields(t, c.scope); len(r.Fields)+len(r.Buttons) == 0 {
		t.Fatalf("%s lists no fields and no buttons", c.scope)
	}
	if c.add != nil {
		c.add(t, h)
	}
	if c.keyOf != nil {
		c.set[0] = c.keyOf(h.fields(t, c.scope))
	}
	h.set(t, c.scope, c.set[0], c.set[1])
	if read := h.fields(t, c.scope); c.listed != "" {
		if !slices.ContainsFunc(read.Fields, func(f modFieldRead) bool { return strings.HasPrefix(f.Key, c.listed) }) {
			t.Fatalf("%s lists no %s after the set: %+v", c.scope, c.listed, read.Fields)
		}
	} else if got, ok := h.value(t, c.scope, c.set[0]); !ok || got != c.set[1] {
		t.Fatalf("%s %s reads %q (%v) after the set, want %q", c.scope, c.set[0], got, ok, c.set[1])
	}
	s := h.edits()
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	scope := c.scope
	if p, ok := ui.ModRowPageOf(scope); ok {
		scope = p.Name()
	}
	msg := toolError(t, h.tool("set", map[string]any{"at": "mod/" + scope, "fields": map[string]any{c.refuse[0]: c.refuse[1]}}))
	if !strings.Contains(msg, c.refuse[2]) {
		t.Fatalf("%s %s = %q refused with %q, want the page's %q", c.scope, c.refuse[0], c.refuse[1], msg, c.refuse[2])
	}
	if s = h.edits(); !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatalf("the refused %s %s changed the mod or its history", c.scope, c.refuse[0])
	}
	if c.draft != "" {
		s := h.edits()
		d, err := s.heldRows(s.workspace.Project, nil, c.draft)
		if err != nil || !c.finds(mod.Entry{}, modrt.Result{Data: d}) {
			t.Fatalf("the mod reader does not find %s %s = %q in the draft: %+v %v", c.scope, c.set[0], c.set[1], d, err)
		}
		return
	}
	h.set(t, "package", "save", "")
	if e, res := h.loaded(t); !c.finds(e, res) {
		t.Fatalf("the mod reader does not find %s %s = %q: %+v", c.scope, c.set[0], c.set[1], res.Data)
	}
}

// addFirstChoice adds a row by a press of begin and the first choice of key.
func addFirstChoice(begin, key string) func(*testing.T, modHarness) {
	return func(t *testing.T, h modHarness) {
		t.Helper()
		scope := ui.ModCharactersScope
		h.set(t, scope, begin, "")
		for _, f := range h.fields(t, scope).Fields {
			if f.Key == key && len(f.Choices) > 1 {
				h.set(t, scope, key, f.Choices[1].Label)
				return
			}
		}
		t.Fatalf("%s offers no choice", key)
	}
}

// adds is a row added by each key and value in turn.
func adds(scope string, kv ...string) func(*testing.T, modHarness) {
	return func(t *testing.T, h modHarness) {
		t.Helper()
		for i := 0; i+1 < len(kv); i += 2 {
			h.set(t, scope, kv[i], kv[i+1])
		}
	}
}

// Every page of the mod window reads through read and sets through
// set: a row added by its action field or adder, a field set that
// the game's mod reader loads from the saved mod, and a value the page
// refuses in its words with the mod unchanged.
func TestModFieldsSetEveryPageTheModReaderLoads(t *testing.T) {
	size := speakerPictureSize()
	// The bodies of the install come after the mod is made, as on the
	// Bodies page's own fixture.
	addBody := func(t *testing.T, h modHarness) {
		t.Helper()
		bodiesInstall(t, h.x)
		h.set(t, ui.ModBodiesScope, bodiesAddKey, sheetFile(t, "Hammer Two.png", color.NRGBA{R: 0x30, G: 0x50, B: 0xc0, A: 0xff}))
	}
	spells := func(t *testing.T, x *MapInspector) string { withSpellTable(x); return "" }
	items := func(t *testing.T, x *MapInspector) string {
		x.setEditorMod(nil)
		x.table = fixtureItemTable(10, 5, 5)
		itemIcons(x)
		return ""
	}
	files := func(t *testing.T, x *MapInspector) string { return filesInstall(t, x, &[]string{}) }
	for _, p := range []struct {
		install func(*testing.T, *MapInspector) string
		c       func(t *testing.T, x *MapInspector) modPageCase
	}{
		{pagesInstall, func(t *testing.T, _ *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModTerrainScope, add: adds(ui.ModTerrainScope, terrainAddKey, groundPNG(t, "Glacier.png", squaresPicture(3, 2))),
				set: [2]string{"13.name", "Ice"}, refuse: [3]string{terrainAddKey, groundPNG(t, "wide.png", squaresPicture(8, 8)), "64 squares"},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Terrain.Groups) == 1 && res.Terrain.Groups[0].Name == "Ice"
				}}
		}},
		{pagesInstall, func(t *testing.T, _ *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModCharactersScope, add: addFirstChoice("begin", "new"),
				set: [2]string{"character.0.name.en", "Visitor"}, refuse: [3]string{"character.0.face", "99", "no longer available"},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Characters.Rows) == 1 && strings.Contains(fmt.Sprint(res.Characters.Rows[0]), "Visitor")
				}}
		}},
		{pagesInstall, func(t *testing.T, x *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModScreensScope, add: adds(ui.ModScreensScope, screensAddKey, ""),
				set: [2]string{"screen.0.key", "facts"}, refuse: [3]string{"screen.0.key", "Bad Key", "key"},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Screens.Screens) == 1 && res.Screens.Screens[0].Key == "facts"
				}}
		}},
		{pagesInstall, func(t *testing.T, _ *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModSettingsScope, add: adds(ui.ModSettingsScope, settingsAddKey, ""),
				set: [2]string{"setting.0.max", "3"}, refuse: [3]string{"setting.0.min", "9", "9"},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Settings.Settings) == 1 && res.Settings.Settings[0].Max == 3
				}}
		}},
		{pagesInstall, func(t *testing.T, _ *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModSpeakersScope, add: adds(ui.ModSpeakersScope, speakersAddKey, facePNGSized(t, size.X, size.Y)),
				set: [2]string{"speaker.0.name", "Karl"}, refuse: [3]string{speakersAddKey, "", "path of a PNG"},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Speakers.Speakers) == 1 && res.Speakers.Speakers[0].Name == "Karl"
				}}
		}},
		{pagesInstall, func(t *testing.T, x *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModGlobalsScope, add: adds(ui.ModGlobalsScope, ui.GlobalNewKey, ""),
				set: [2]string{"global.0.name", "mill_coins"}, refuse: [3]string{"global.0.name", "Bad Name", x.word("editor.globals.err.name")},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Globals.Globals) == 1 && res.Globals.Globals[0].Name == "mill_coins"
				}}
		}},
		{pagesInstall, func(t *testing.T, x *MapInspector) modPageCase {
			return modPageCase{scope: "package", set: [2]string{"title", "Ford of the mill"}, refuse: [3]string{"kind", "ford", x.word("editor.mod.err.routekind")},
				finds: func(e mod.Entry, _ modrt.Result) bool { return e.Manifest.Title == "Ford of the mill" }}
		}},
		{pagesInstall, func(t *testing.T, _ *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModBodiesScope, add: addBody, draft: mod.BodiesFile,
				set: [2]string{"body.0.moveframes", "4"}, refuse: [3]string{"body.0.moveframes", "99", "1 to 64"},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Bodies.Bodies) == 1 && res.Bodies.Bodies[0].Move.Frames == 4
				}}
		}},
		{spells, func(t *testing.T, _ *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModSpellsScope, add: adds(ui.ModSpellsScope, spellsGridKey, "1"),
				set: [2]string{"spell.mana", "20"}, refuse: [3]string{"spell.mana", "lots", "lots"},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Spells.Rows) == 1 && strings.Contains(fmt.Sprint(res.Spells.Rows[0].Mana), "20")
				}}
		}},
		{items, func(t *testing.T, x *MapInspector) modPageCase {
			return modPageCase{scope: ui.ModItemsScope, add: adds(ui.ModItemsScope, itemsNewArmour, "Soft Mail"),
				set: [2]string{"item.armour.price", "55"}, refuse: [3]string{"item.armour.price", "a lot", x.word("editor.items.price")},
				finds: func(_ mod.Entry, res modrt.Result) bool {
					return len(res.Items.Rows) == 1 && res.Items.Rows[0].Price == 55
				}}
		}},
		{files, func(t *testing.T, _ *MapInspector) modPageCase {
			picture, _ := assetFile(t, "replacement.bmp", filesBMP(4, 3))
			wide, _ := assetFile(t, "wide.bmp", filesBMP(5, 3))
			return modPageCase{scope: ui.ModFilesScope, set: [2]string{importKey("common", filesPicture), picture}, listed: "held.",
				refuse: [3]string{importKey("en", filesPicture), wide, "the picture is 5x3; the install's is 4x3"},
				finds:  func(_ mod.Entry, res modrt.Result) bool { return len(res.Files.Files) == 1 }}
		}},
	} {
		h := modFieldsMod(t, p.install)
		c := p.c(t, h.x)
		t.Run(c.scope, func(t *testing.T) { c.round(t, h) })
	}
}

// A press of a page's add then of the row's remove through set
// adds the row and takes it away again, on the Globals, Settings and
// Screens pages; each press is one undo step.
func TestModFieldsAddThenRemoveARowOnThreePages(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	for _, p := range []struct{ scope, add, row, remove string }{
		{ui.ModGlobalsScope, ui.GlobalNewKey, "global.0.name", "global.0.remove"},
		{ui.ModSettingsScope, settingsAddKey, "setting.0.max", "setting.0.remove"},
		{ui.ModScreensScope, screensAddKey, "screen.0.key", "screen.0.remove"},
	} {
		steps := len(h.edits().undoWorkspace)
		h.set(t, p.scope, p.add, "")
		if _, ok := h.value(t, p.scope, p.row); !ok || len(h.edits().undoWorkspace) != steps+1 {
			t.Fatalf("%s %s added no row in one step", p.scope, p.add)
		}
		h.set(t, p.scope, p.remove, "")
		if _, ok := h.value(t, p.scope, p.row); ok || len(h.edits().undoWorkspace) != steps+2 {
			t.Fatalf("%s %s left the row", p.scope, p.remove)
		}
	}
}

// One undo after a set takes that set back and no more.
func TestModFieldsSetIsOneUndoStep(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	h.set(t, ui.ModGlobalsScope, ui.GlobalNewKey, "")
	h.set(t, ui.ModGlobalsScope, "global.0.name", "mill_coins")
	h.must("undo", map[string]any{})
	if got, _ := h.value(t, ui.ModGlobalsScope, "global.0.name"); got != "global1" {
		t.Fatalf("undo left the name %q", got)
	}
	h.must("undo", map[string]any{})
	if _, ok := h.value(t, ui.ModGlobalsScope, "global.0.name"); ok {
		t.Fatal("the second undo left the global")
	}
}

// The graph's scopes and the Towns page of a campaign mod: a town's offer
// added and its talk set, a mission's successor, a hand-out selected by its
// pick and changed, and the Add map form opened and closed.
func TestModFieldsSetTheGraphScopesAndTowns(t *testing.T) {
	e, _, dir := handoutEditFixture(t, "english", "")
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, dir: dir, tool: tool, must: must}
	h.x = h.edits().inspector
	x := h.x
	talk := func(r modFieldsRead) string {
		for _, f := range r.Fields {
			if strings.HasSuffix(f.Key, "talk.en") {
				return f.Key
			}
		}
		return "no talk field"
	}
	modPageCase{scope: ui.ModTownsScope, add: adds(ui.ModTownsScope, "add", "5"), keyOf: talk, set: [2]string{"", "Words of the tavern"},
		refuse: [3]string{"town.1.name.en", "Harbor", "glyph"},
		finds: func(_ mod.Entry, res modrt.Result) bool {
			return len(res.Towns.Offers) == 1 && res.Towns.Offers[0].Row.NPC == 5
		}}.round(t, h)
	modPageCase{scope: ui.ModCompanionsScope, add: adds(ui.ModCompanionsScope, companionsAddKey, ""),
		set: [2]string{"join.0.talk", "5"}, refuse: [3]string{"join.0.talk", "0", "1 to 65535"},
		finds: func(_ mod.Entry, res modrt.Result) bool {
			return len(res.Companions.Joins) == 1 && res.Companions.Joins[0].Talk == 5
		}}.round(t, h)
	modPageCase{scope: "campaign.10", set: [2]string{"AutoGetMission", "-1"}, refuse: [3]string{"AutoGetMission", "x", x.word("editor.graph.err.successor")},
		finds: func(_ mod.Entry, res modrt.Result) bool {
			m := res.Missions.Missions
			return len(m) == 1 && m[0].AutoGetMission != nil && *m[0].AutoGetMission == -1
		}}.round(t, h)
	pick := ""
	for _, b := range h.fields(t, "handout").Buttons {
		if b.Key == "select" && strings.HasPrefix(b.Value, "row shop 1 30 0 31") {
			pick = b.Value
		}
	}
	modPageCase{scope: "handout", add: adds("handout", "select", pick), set: [2]string{"from", "1"},
		refuse: [3]string{"won", "x", x.word("editor.handout.won")},
		finds:  func(_ mod.Entry, res modrt.Result) bool { return len(res.Towns.Offers) > 0 }}.round(t, h)
	h.set(t, ui.GraphAddScope, ui.GraphAddOpen, "")
	if read := h.fields(t, ui.GraphAddScope); !slices.ContainsFunc(read.Fields, func(f modFieldRead) bool { return f.Key == ui.GraphAddCancel }) {
		t.Fatalf("the open Add map form lists %+v", read.Fields)
	}
	h.set(t, ui.GraphAddScope, ui.GraphAddCancel, "")
}

// The package keys that open, close or switch what W edits run through
// set: the output folder, Publish with its question, the mission
// row and the map list, Close mod (refused while changes are unsaved), and
// folder-open of the packed mod with its Unpack question. The keys that ask
// a person's file window are refused with that reason.
func TestModFieldsReachThePackageKeysTheWindowKept(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	for key, words := range map[string]string{"folder.pick": "system folder window", "output.pick": "system folder window", "open": "system file window"} {
		if msg := toolError(t, h.tool("set", map[string]any{"at": "mod/package", "fields": map[string]any{key: ""}})); !strings.Contains(msg, words) {
			t.Fatalf("%s refused with %q, want %q", key, msg, words)
		}
	}
	out := t.TempDir()
	h.set(t, "package", "output", out)
	if got, _ := h.value(t, "package", "output"); got != out {
		t.Fatalf("output reads %q, want %q", got, out)
	}
	h.set(t, ui.ModGlobalsScope, ui.GlobalNewKey, "")
	if asks, _ := h.set(t, "package", "closemod", "")["asks"].(map[string]any); asks["key"] != "closemod" {
		t.Fatalf("closemod over unsaved changes asks %v, want its own question and not the open-another-map one", asks)
	}
	if _, ok := h.value(t, "package", "newmod"); ok {
		t.Fatal("closemod closed the mod before the question was answered")
	}
	h.must("key", map[string]any{"name": "escape"})
	asks, _ := h.set(t, "package", "publish", "")["asks"].(map[string]any)
	if asks["key"] != "publish-save" || asks["scope"] != "package" {
		t.Fatalf("publish asks %v", asks)
	}
	h.set(t, "package", "publish-save", "confirmed")
	packed := filepath.Join(out, mod.PackedName(filepath.Base(h.dir)))
	if _, err := os.Stat(packed); err != nil {
		t.Fatalf("publish wrote no packed mod: %v", err)
	}
	h.set(t, "package", "source", "1")
	h.set(t, "package", "map", "1")
	h.set(t, "package", "closemod", "")
	if _, ok := h.value(t, "package", "newmod"); !ok {
		t.Fatalf("closemod left the mod open: %+v", h.fields(t, "package").Fields)
	}
	asks, _ = h.set(t, "package", "folder-open", packed)["asks"].(map[string]any)
	if asks["key"] != "unpack" {
		t.Fatalf("the packed mod asks %v", asks)
	}
	h.must("key", map[string]any{"name": "escape"})
	if h.fields(t, "package").Asks != nil {
		t.Fatal("escape left the question pending")
	}
	if msg := toolError(t, h.tool("set", map[string]any{"at": "mod/package", "fields": map[string]any{"unpack": "confirmed"}})); !strings.Contains(msg, "asks no question") && !strings.Contains(msg, "no field or button") {
		t.Fatalf("unpack confirmed after Back: %q", msg)
	}
	if _, err := os.Stat(filepath.Join(out, filepath.Base(h.dir))); err == nil {
		t.Fatal("the refused unpack unpacked the mod")
	}
	asks, _ = h.set(t, "package", "folder-open", packed)["asks"].(map[string]any)
	if asks["key"] != "unpack" {
		t.Fatalf("the packed mod asks again %v", asks)
	}
	h.set(t, "package", "unpack", "confirmed")
	if got, _ := h.value(t, "package", "folder"); got != filepath.Join(out, filepath.Base(h.dir)) {
		t.Fatalf("the unpacked mod is open at %q", got)
	}
}

// The Dialogues page's New dialogue opens the dialogue window, as its button
// does; a line the page shows takes no value.
func TestModFieldsOpenTheDialogueWindow(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	h.set(t, ui.ModDialoguesScope, ui.DialogueNewKey, "")
	if r := commandReport(t, h.must("state", map[string]any{})); r["popup"] == "" || r["popup"] == nil {
		t.Fatalf("New dialogue opened no window: %v", r)
	}
	if msg := toolError(t, h.tool("set", map[string]any{"at": "mod/package", "fields": map[string]any{"newpath": "x"}})); !strings.Contains(msg, "no field or button") {
		t.Fatalf("an unknown key: %q", msg)
	}
}

func TestModFieldsConfirmedAnswersOnlyAPendingQuestion(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	h.set(t, ui.ModGlobalsScope, ui.GlobalNewKey, "")
	for _, key := range []string{"unpack", "unpack-replace", "publish-save", "publish-replace", "remove", "closemod", "folder-open"} {
		msg := toolError(t, h.tool("set", map[string]any{"at": "mod/package", "fields": map[string]any{key: "confirmed"}}))
		if !strings.Contains(msg, "asks no question") && !strings.Contains(msg, "no field or button") {
			t.Fatalf("%s confirmed with no question: %q", key, msg)
		}
	}
	if !h.edits().Dirty() {
		t.Fatal("a refused call changed the open mod")
	}
	if got, _ := h.value(t, "package", "folder"); got != h.dir {
		t.Fatal("a refused call closed the mod")
	}
	asks, _ := h.set(t, "package", "folder-open", t.TempDir())["asks"].(map[string]any)
	if asks["key"] != "folder-open" {
		t.Fatalf("folder-open over unsaved changes asks %v", asks)
	}
	if msg := toolError(t, h.tool("set", map[string]any{"at": "mod/" + ui.ModGlobalsScope, "fields": map[string]any{"global.0.name": "mill_coins"}})); !strings.Contains(msg, "prompt") {
		t.Fatalf("another call went over the open question: %q", msg)
	}
	h.must("key", map[string]any{"name": "escape"})
	if msg := toolError(t, h.tool("set", map[string]any{"at": "mod/package", "fields": map[string]any{"folder-open": "confirmed"}})); !strings.Contains(msg, "asks no question") {
		t.Fatalf("a dropped question was answered: %q", msg)
	}
}

func TestWorldMapSaveWaitsOnlyForUnfinishedText(t *testing.T) {
	rows := "[[mission]]\nkey = \"first\"\nnumber = 25\nmap = \"maps/first.alm\"\nafter = 20\n" +
		"[[mission]]\nkey = \"second\"\nnumber = 26\nmap = \"maps/detour.alm\"\nafter = 25\n"
	_, e, s, dir := graphEditFixtureRows(t, "", rows)
	s.inspector.worldArt = &worldMapAssets{
		desc: &WorldMapDescription{Records: "registry", Page: WorldMapPagePolicy{WinTravel: true}},
		data: &globalMapData{},
	}
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, dir: dir, tool: tool, must: must}
	must("open", map[string]any{"at": "mod/worldmap"})
	h.set(t, ui.ModWorldMapScope, worldMapMissionKey, "25")
	if !e.FocusModField(worldMapMissionKey) {
		t.Fatal("no mission choice")
	}
	h.set(t, ui.ModWorldMapScope, worldMapMissionKey, "26")
	if i, _, _ := e.FieldFocus(); i < 0 || s.worldMission != 26 {
		t.Fatalf("mission %d, focus %d", s.worldMission, i)
	}
	save := map[string]any{}
	must("save", save)
	if !e.FocusModField(worldMapKey) {
		t.Fatal("no map field")
	}
	must("save", save)
	for _, step := range []struct{ text, key string }{
		{"move 26 300,200", "enter"},
		{"move 26 400,300", "escape"},
	} {
		must("key", map[string]any{"name": "selectall"})
		must("key", map[string]any{"text": step.text})
		if msg := toolError(t, tool("save", save)); !strings.Contains(msg, "key enter keeps the text, key escape drops it") {
			t.Fatalf("save with %q typed: %s", step.text, msg)
		}
		must("key", map[string]any{"name": step.key})
		must("save", save)
		_, loaded := h.loaded(t)
		rows := loaded.Missions.Missions
		if len(rows) != 2 || rows[1].MapPoint == nil || !slices.Equal(rows[1].MapPoint.Point, []int{300, 200}) {
			t.Fatalf("after %s the saved missions read %+v", step.key, rows)
		}
	}

	must("open", map[string]any{"at": "mod/missions"})
	missionKey := func() any {
		t.Helper()
		return windowField(t, commandReport(t, must("state", map[string]any{})), "key")["value"]
	}
	setKey := func(value string) string {
		t.Helper()
		return toolError(t, tool("set", map[string]any{"at": "popup", "fields": map[string]any{"key": value}}))
	}
	before := missionKey()
	if msg := setKey("9ford"); !strings.Contains(msg, "a-z") {
		t.Fatalf("invalid mission key: %s", msg)
	}
	must("save", save)
	if got := missionKey(); got != before {
		t.Fatalf("refused edit changed %v to %v", before, got)
	}
	if !e.FocusModField("key") {
		t.Fatal("no mission key")
	}
	must("key", map[string]any{"name": "selectall"})
	must("key", map[string]any{"text": "bridge"})
	if msg := setKey("ford"); !strings.Contains(msg, "a popup field is being typed") {
		t.Fatalf("set over a draft: %s", msg)
	}
	if got := missionKey(); got != "bridge" {
		t.Fatalf("lost typed mission key: %v", got)
	}
}

// Every mod window page is selected by its name, reads its fields and
// companion rows on the Characters page, and the generic tools set a field
// and press a row button as a click does.
func TestModWindowPagesReadAndEditOverGenericTools(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	h.set(t, "package", "adjust.0.add", "")
	for _, c := range []struct{ page, scope string }{
		{"characters", ui.ModCharactersScope}, {"terrain", ui.ModTerrainScope},
		{"items", ui.ModItemsScope}, {"spells", ui.ModSpellsScope},
		{"towns", ui.ModTownsScope}, {"bodies", ui.ModBodiesScope},
		{"companions", ui.ModCompanionsScope}, {"screens", ui.ModScreensScope},
		{"settings", ui.ModSettingsScope}, {"speakers", ui.ModSpeakersScope},
		{"globals", ui.ModGlobalsScope}, {"structures", ui.ModStructuresScope}, {"objects", ui.ModObjectsScope},
		{"documents", ui.ModDocumentsScope}, {"dolls", ui.ModDollsScope},
		{"adjustments", ui.ModAdjustmentsScope}, {"worldmap", ui.ModWorldMapScope},
		{"dialogues", ui.ModDialoguesScope},
	} {
		want := c.page
		if want == "companions" {
			// Companion rows stand on the Characters page.
			want = "characters"
		}
		r := h.must("open", map[string]any{"at": "mod/" + c.page})
		var rep struct {
			Fields   []modFieldRead `json:"fields"`
			ModPage  string         `json:"mod_page"`
			ModPages []string       `json:"mod_pages"`
		}
		if err := json.Unmarshal(asJSONBytes(t, commandReport(t, r)), &rep); err != nil {
			t.Fatal(err)
		}
		if rep.ModPage != want || !slices.Contains(rep.ModPages, want) {
			t.Fatalf("open of a page %s shows %q, pages %v", c.page, rep.ModPage, rep.ModPages)
		}
		if c.page == "companions" && slices.Contains(rep.ModPages, "companions") {
			t.Fatalf("the held companions page is listed: %v", rep.ModPages)
		}
		read := h.fields(t, c.scope)
		if len(read.Fields) == 0 {
			t.Fatalf("read %s lists no fields", c.scope)
		}
		shown := map[string]bool{}
		for _, f := range rep.Fields {
			shown[f.Key] = true
		}
		for _, f := range read.Fields {
			if !shown[f.Key] {
				t.Fatalf("open of a page %s shows no field %s of read", c.page, f.Key)
			}
		}
	}
	// An empty adjustment page reads no field without a refusal.
	empty := modFieldsMod(t, pagesInstall)
	empty.must("open", map[string]any{"at": "mod/adjustments"})
	if read := empty.fields(t, ui.ModAdjustmentsScope); len(read.Fields) != 0 {
		t.Fatalf("the empty adjustments page lists %+v", read.Fields)
	}
	// A companion join added through the scope shows on Characters page.
	comp := modFieldsMod(t, pagesInstall)
	comp.must("open", map[string]any{"at": "mod/companions"})
	comp.set(t, ui.ModCompanionsScope, companionsAddKey, "")
	comp.must("open", map[string]any{"at": "mod/companions"})
	st := commandReport(t, comp.must("state", map[string]any{}))
	found := false
	for _, f := range asJSON(t, st["fields"]).([]any) {
		if f.(map[string]any)["key"] == "join.0.talk" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the Characters page shows no companion join field: %v", st["fields"])
	}
	// set sets one field as set at popup's click and typing do.
	set := modFieldsMod(t, pagesInstall)
	click := modFieldsMod(t, pagesInstall)
	for _, m := range []modHarness{set, click} {
		m.set(t, ui.ModGlobalsScope, ui.GlobalNewKey, "")
		m.must("open", map[string]any{"at": "mod/globals"})
	}
	set.set(t, ui.ModGlobalsScope, "global.0.name", "mill_coins")
	click.must("set", map[string]any{"at": "popup", "fields": map[string]any{"global.0.name": "mill_coins"}})
	if !bytes.Equal(workspaceBytes(set.edits().workspace), workspaceBytes(click.edits().workspace)) {
		t.Fatal("set differs from the click and typing of the field")
	}
	if got, ok := set.value(t, ui.ModGlobalsScope, "global.0.name"); !ok || got != "mill_coins" {
		t.Fatalf("global.0.name reads %q (%v)", got, ok)
	}
	// press presses a row's button, chosen or not, as set does.
	press, other := modFieldsMod(t, pagesInstall), modFieldsMod(t, pagesInstall)
	for _, m := range []modHarness{press, other} {
		m.must("open", map[string]any{"at": "mod/globals"})
		m.set(t, ui.ModGlobalsScope, ui.GlobalNewKey, "")
		m.set(t, ui.ModGlobalsScope, ui.GlobalNewKey, "")
	}
	press.must("key", map[string]any{"button": "global.0.remove"})
	other.set(t, ui.ModGlobalsScope, "global.0.remove", "")
	if !bytes.Equal(workspaceBytes(press.edits().workspace), workspaceBytes(other.edits().workspace)) {
		t.Fatal("press of a row's button differs from set")
	}
}

func TestModFieldsLeaveQuestionGuardsFolderOpen(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	h.set(t, ui.ModGlobalsScope, ui.GlobalNewKey, "")
	other := t.TempDir()
	for _, c := range []struct{ key, value string }{{"closemod", ""}, {"folder-open", other}, {"folder-open", ""}, {"folder", other}} {
		asks, _ := h.set(t, "package", c.key, c.value)["asks"].(map[string]any)
		want := map[string]string{"closemod": "closemod"}[c.key]
		if want == "" {
			want = "folder-open"
		}
		if asks["key"] != want || asks["value"] != "confirmed" {
			t.Fatalf("%s %q asks %v", c.key, c.value, asks)
		}
		if !h.edits().Dirty() {
			t.Fatalf("%s %q dropped the unsaved changes", c.key, c.value)
		}
		if got, _ := h.value(t, "package", "folder"); got != h.dir {
			t.Fatalf("%s %q moved the mod to %q", c.key, c.value, got)
		}
		if h.fields(t, "package").Asks == nil {
			t.Fatalf("read does not report the question after %s", c.key)
		}
		h.must("key", map[string]any{"name": "escape"})
	}
	// Cancel on the window's own question leaves its first field to type in.
	h.must("key", map[string]any{"name": "escape"})
	h.must("undo", map[string]any{})
	if _, ok := h.value(t, ui.ModGlobalsScope, "global.0.name"); ok {
		t.Fatal("the asked calls added an undo step: the global stays after one undo")
	}
	h.must("undo", map[string]any{"redo": true})
	h.set(t, "package", "folder-open", "")
	h.set(t, "package", "folder-open", "confirmed")
	if _, ok := h.value(t, "package", "newmod"); !ok {
		t.Fatalf("the answered question left the mod open: %+v", h.fields(t, "package").Fields)
	}
}
