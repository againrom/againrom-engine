package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// flatPageRead is read mod/<page>'s answer.
type flatPageRead struct {
	Page   string
	Fields []modFieldRead
	Rows   []struct {
		Key, Group string
		Fields     []modFieldRead
	}
}

func (h modHarness) pageRead(t *testing.T, scope string, verbose bool) flatPageRead {
	t.Helper()
	r := h.must("read", map[string]any{"at": "mod/" + scope, "verbose": verbose})
	var out flatPageRead
	if err := json.Unmarshal([]byte(r.Content[0].Text), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// pageShown is the value the page shows in field f, as text.
func pageShown(f ui.InspectionField) string {
	switch {
	case f.ReadOnly && len(f.Lines) > 0:
		var lines []string
		for _, l := range f.Lines {
			lines = append(lines, l.Text)
		}
		return strings.Join(lines, "\n")
	case f.Text || f.Action:
		return f.TextValue
	}
	return strconv.FormatInt(f.Value, 10)
}

// readMatchesPage checks read mod/<page> against the page's own fields: every
// field of a row "<kind>.<n>.<rest>" stands in the row of that key as rest
// with the value the page shows, in the page's rows and groups.
func readMatchesPage(t *testing.T, h modHarness, scope string) flatPageRead {
	t.Helper()
	read := h.pageRead(t, scope, false)
	rows := map[string]int{}
	for i, r := range read.Rows {
		rows[r.Key] = i
	}
	seen := map[string]bool{}
	for _, f := range h.edits().WorkspaceFields(scope) {
		kind, rest, _ := strings.Cut(f.Key, ".")
		n, field, _ := strings.Cut(rest, ".")
		if _, err := strconv.Atoi(n); err != nil || field == "" {
			continue
		}
		key := kind + "." + n
		seen[key] = true
		i, ok := rows[key]
		if !ok {
			t.Fatalf("read mod/%s has no row %s: %+v", scope, key, read.Rows)
		}
		if read.Rows[i].Group != f.Group {
			t.Fatalf("read mod/%s row %s is in group %q, the page shows %q", scope, key, read.Rows[i].Group, f.Group)
		}
		found := false
		for _, g := range read.Rows[i].Fields {
			if g.Key == field {
				found = true
				if g.Value != pageShown(f) {
					t.Fatalf("read mod/%s %s.%s = %q, the page shows %q", scope, key, field, g.Value, pageShown(f))
				}
			}
		}
		if !found {
			t.Fatalf("read mod/%s row %s has no field %s: %+v", scope, key, field, read.Rows[i].Fields)
		}
	}
	if len(seen) != len(read.Rows) || len(read.Rows) == 0 {
		t.Fatalf("read mod/%s gives %d rows, the page shows %d", scope, len(read.Rows), len(seen))
	}
	return read
}

// flatPageCase is one page's round: setup makes two rows through
// set, write changes both and adds one, finds is what the game's
// mod reader finds of it in the saved mod, and refuse is a write the page
// refuses in words.
type flatPageCase struct {
	scope  string
	setup  func(t *testing.T, h modHarness)
	write  func(read flatPageRead) []any
	finds  func(res modrt.Result) bool
	refuse []any
	words  string
	// draft, where set, is the held file the mod reader reads from the
	// draft instead of the saved mod: the fixture install's campaign
	// grants one companion, and its save gate refuses any other join.
	draft string
	// read, where set, checks read mod/<page> against the page instead of
	// readMatchesPage; same is a page whose write adds no row.
	read func(t *testing.T, h modHarness) flatPageRead
	same bool
}

func row(key string, kv ...string) map[string]any {
	fields := []any{}
	for i := 0; i+1 < len(kv); i += 2 {
		fields = append(fields, map[string]any{"key": kv[i], "value": kv[i+1]})
	}
	return map[string]any{"key": key, "fields": fields}
}

func newRow(add, value string, kv ...string) map[string]any {
	r := row("", kv...)
	delete(r, "key")
	r["add"], r["value"] = add, value
	return r
}

// round reads the page as it shows it, writes two changed rows and one new
// row as one undo step that one undo takes back, is refused with the page's
// words and no change, and saves a mod the game's mod reader loads as
// written.
func (c flatPageCase) round(t *testing.T, h modHarness) {
	t.Helper()
	c.setup(t, h)
	matches := c.read
	if matches == nil {
		matches = func(t *testing.T, h modHarness) flatPageRead { return readMatchesPage(t, h, c.scope) }
	}
	read := matches(t, h)
	s := h.edits()
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	rows := c.write(read)
	h.must("set", map[string]any{"at": "mod/" + c.scope, "rows": rows})
	if s = h.edits(); len(s.undoWorkspace) != steps+1 {
		t.Fatalf("set mod/%s took %d undo steps", c.scope, len(s.undoWorkspace)-steps)
	}
	want := len(read.Rows) + 1
	if c.same {
		want--
	}
	if got := matches(t, h); len(got.Rows) != want {
		t.Fatalf("set mod/%s left %d rows, want %d", c.scope, len(got.Rows), want)
	}
	h.must("undo", map[string]any{})
	if !bytes.Equal(before, workspaceBytes(h.edits().workspace)) {
		t.Fatalf("one undo did not take set mod/%s back", c.scope)
	}
	h.must("set", map[string]any{"at": "mod/" + c.scope, "rows": rows})
	s = h.edits()
	before, steps = workspaceBytes(s.workspace), len(s.undoWorkspace)
	msg := toolError(t, h.tool("set", map[string]any{"at": "mod/" + c.scope, "rows": c.refuse}))
	if !strings.Contains(msg, c.words) {
		t.Fatalf("set mod/%s refused with %q, want the page's %q", c.scope, msg, c.words)
	}
	if s = h.edits(); !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatalf("the refused set mod/%s changed the mod or its history", c.scope)
	}
	if c.draft != "" {
		d, err := s.heldRows(s.workspace.Project, nil, c.draft)
		if err != nil || !c.finds(modrt.Result{Data: d}) {
			t.Fatalf("the mod reader does not find set mod/%s in the draft: %+v %v", c.scope, d, err)
		}
		return
	}
	h.set(t, "package", "save", "")
	if _, res := h.loaded(t); !c.finds(res) {
		t.Fatalf("the mod reader does not find set mod/%s: %+v", c.scope, res.Data)
	}
}

func TestReadWriteSettingsPage(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	flatPageCase{scope: ui.ModSettingsScope,
		setup: adds(ui.ModSettingsScope, settingsAddKey, "", settingsAddKey, ""),
		write: func(flatPageRead) []any {
			return []any{row("setting.0", "label.en", "Speed", "max", "5"), row("setting.1", "label.ru", "Сложность", "type", "1"),
				newRow(settingsAddKey, "", "max", "3")}
		},
		finds: func(res modrt.Result) bool {
			st := res.Settings.Settings
			return len(st) == 3 && st[0].Labels["en"] == "Speed" && st[0].Max == 5 && st[1].Labels["ru"] == "Сложность" &&
				st[1].Kind == mod.KindBool && st[2].Max == 3
		},
		refuse: []any{row("setting.1", "label.en", "Kept"), row("setting.0", "min", "9")}, words: "9"}.round(t, h)
	h.must("set", map[string]any{"at": "mod/settings", "rows": []any{newRow(settingsAddKey, "", "type", "2", "choices", "red, blue", "default", "red")}})
	h.must("set", map[string]any{"at": "mod/settings", "rows": []any{row("setting.3", "choices", "blue, red", "default", "red")}})
	if got := heldSettings(t, h.edits())[3].Default.Str; got != "red" {
		t.Fatalf("reordered default = %q", got)
	}
}

// A removal goes after the rows above it are written, so a key of the read
// names its row in every part of one write; the result names each row's key
// after the write.
func TestWritePageRemovesWithoutMovingTheRowsItWrites(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	adds(ui.ModSettingsScope, settingsAddKey, "", settingsAddKey, "", settingsAddKey, "")(t, h)
	h.must("set", map[string]any{"at": "mod/settings", "rows": []any{row("setting.1", "label.en", "Second"), row("setting.2", "label.en", "Third")}})
	r := commandReport(t, h.must("set", map[string]any{"at": "mod/settings", "rows": []any{
		map[string]any{"key": "setting.0", "remove": true}, row("setting.2", "max", "7"), newRow(settingsAddKey, "", "label.en", "Fourth")}}))
	if got := fmt.Sprint(r["rows"]); got != "[ setting.1 setting.2]" {
		t.Fatalf("the write names its rows %s", got)
	}
	read := h.pageRead(t, ui.ModSettingsScope, false)
	var labels []string
	for _, row := range read.Rows {
		for _, f := range row.Fields {
			if f.Key == "label.en" || f.Key == "max" && row.Key == "setting.1" {
				labels = append(labels, f.Value)
			}
		}
	}
	if got := strings.Join(labels, ","); got != "Second,Third,7,Fourth" {
		t.Fatalf("the page reads %s after the write", got)
	}
}

func TestReadWriteGlobalsPage(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	flatPageCase{scope: ui.ModGlobalsScope,
		setup: adds(ui.ModGlobalsScope, ui.GlobalNewKey, "", ui.GlobalNewKey, ""),
		write: func(flatPageRead) []any {
			return []any{row("global.0", "name", "mill_coins", "initial", "7"), row("global.1", "note", "paid at the ford"),
				newRow(ui.GlobalNewKey, "", "name", "ferry_paid")}
		},
		finds: func(res modrt.Result) bool {
			g := res.Globals.Globals
			return len(g) == 3 && g[0].Name == "mill_coins" && g[0].Initial == 7 && g[1].Notes["en"] == "paid at the ford" && g[2].Name == "ferry_paid"
		},
		refuse: []any{row("global.0", "initial", "8"), row("global.1", "name", "Bad Name")}, words: h.x.word("editor.globals.err.name")}.round(t, h)
}

func TestReadWriteSpeakersPage(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	size := speakerPictureSize()
	flatPageCase{scope: ui.ModSpeakersScope,
		setup: adds(ui.ModSpeakersScope, speakersAddKey, facePNGSized(t, size.X, size.Y), speakersAddKey, facePNGSized(t, size.X, size.Y)),
		write: func(flatPageRead) []any {
			return []any{row("speaker.0", "name", "Karl"), row("speaker.1", "name", "Mila"),
				newRow(speakersAddKey, facePNGSized(t, size.X, size.Y), "name", "Otto")}
		},
		finds: func(res modrt.Result) bool {
			sp := res.Speakers.Speakers
			return len(sp) == 3 && sp[0].Name == "Karl" && sp[1].Name == "Mila" && sp[2].Name == "Otto" && len(sp[2].PictureBytes) > 0
		},
		refuse: []any{row("speaker.0", "name", "Kept"), row("speaker.1", "name", "")}, words: h.x.word("editor.speaker.add.noname")}.round(t, h)

	h = modFieldsMod(t, pagesInstall)
	bad := []string{"maps/broken.almx", "maps/other.dialogs/greeting.toml", "maps/other.text/event01.txt"}
	h.x.mod.files = append(h.x.mod.files, bad...)
	start := speakerNumberStart(h.x.mod.id)
	h.edits().workspace.Pages = map[string][]byte{"event01.txt": []byte(fmt.Sprintf("<part=1,npc=%d>Hello", start))}
	report := commandReport(t, h.must("set", map[string]any{"at": "mod/" + ui.ModSpeakersScope, "rows": []any{
		newRow(speakersAddKey, facePNGSized(t, size.X, size.Y), "name", "Otto"),
	}}))
	if rows := heldSpeakers(t, h.edits()); len(rows) != 1 || rows[0].ID == start {
		t.Fatalf("new speaker took a referenced number: %v", rows)
	}
	for _, name := range bad {
		if !strings.Contains(fmt.Sprint(report["speaker_warnings"]), name) || !strings.Contains(h.edits().SaveNote(), name) {
			t.Fatalf("missing %s in %v or %q", name, report, h.edits().SaveNote())
		}
	}
	lines := strings.Split(h.edits().SaveNote(), "\n")
	if status := h.e.StatusLine(); len(lines) < 2 || strings.ContainsAny(status, "\r\n") || !strings.Contains(status, strings.Join(lines, " ")) {
		t.Fatalf("status %q for warnings %q", status, lines)
	}
	report = h.set(t, ui.ModSpeakersScope, "speaker.0.name", "Karl")
	if report["speaker_warnings"] != nil || h.edits().WarningLines() != nil {
		t.Fatalf("stale warning on rename: %v", report)
	}
	s := h.edits()
	const broken = "maps/broken.dialogs/talk.toml"
	s.workspace.Project.Files[broken] = []byte("[[")
	pageRefused(t, s, ui.ModSpeakersScope, "speaker.0.remove", "", broken)
	pageRefused(t, s, ui.ModSpeakersScope, speakersAddKey, facePNGSized(t, size.X+1, size.Y), "")
	if s.WarningLines() != nil || strings.Contains(s.SaveNote(), broken) {
		t.Fatalf("refused edit left a warning %q", s.SaveNote())
	}
}

func TestReadWriteCharactersPage(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	source := ""
	flatPageCase{scope: ui.ModCharactersScope,
		setup: func(t *testing.T, h modHarness) {
			addFirstChoice("begin", "new")(t, h)
			for _, f := range h.pageRead(t, ui.ModCharactersScope, true).Fields {
				if f.Key == "new" && len(f.Choices) > 2 {
					source = f.Choices[2].Label
				}
			}
			h.set(t, ui.ModCharactersScope, "new", source)
		},
		write: func(flatPageRead) []any {
			return []any{row("character.0", "name.en", "Visitor"), row("character.1", "name.ru", "Гость", "name.en", "Guest"),
				newRow("new", source, "name.en", "Stranger")}
		},
		finds: func(res modrt.Result) bool {
			r := res.Characters.Rows
			return len(r) == 3 && strings.Contains(fmt.Sprint(r[0]), "Visitor") && strings.Contains(fmt.Sprint(r[1]), "Guest") && strings.Contains(fmt.Sprint(r[2]), "Stranger")
		},
		refuse: []any{row("character.1", "name.en", "Kept"), row("character.0", "face", "99")}, words: "no longer available"}.round(t, h)
	read := h.pageRead(t, ui.ModCharactersScope, false)
	for _, f := range read.Rows[1].Fields {
		if f.Key == "name.ru" && f.Value != "Гость" {
			t.Fatalf("read mod/characters gives name.ru %q", f.Value)
		}
	}
	addCharacter(t, h.edits(), "change")
	form := commandReport(t, h.must("read", map[string]any{"at": "mod/characters/character.3", "verbose": true}))
	if gold := readAddressField(t, form, "gold"); gold["min"] != float64(0) || gold["max"] != float64(mod.MaxTemplateGold) {
		t.Fatal(gold)
	}
}

func TestReadWriteCompanionsPage(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	// An install campaign of no chapters: the page takes any chapter and
	// companion, as numbers.
	h.x.flow = newCampaignFlow(Campaign{}, mod.MissionData{})
	flatPageCase{scope: ui.ModCompanionsScope,
		setup: adds(ui.ModCompanionsScope, companionsAddKey, "", companionsAddKey, ""),
		write: func(flatPageRead) []any {
			return []any{row("join.0", "talk", "5"), row("join.1", "chapter", "4"), newRow(companionsAddKey, "", "talk", "6")}
		},
		draft: mod.CompanionsFile,
		finds: func(res modrt.Result) bool {
			j := res.Companions.Joins
			return len(j) == 3 && j[0].Talk == 5 && j[1].Chapter == 4 && j[2].Talk == 6 && j[2].Companion == 3
		},
		refuse: []any{row("join.1", "talk", "9"), row("join.0", "chapter", "0")},
		words:  fmt.Sprintf(h.x.word("editor.companions.err.number"), 1, mod.MaxJoinNumber)}.round(t, h)
}

func TestReadDiscoversModPagesAndTheirRows(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	root := commandReport(t, h.must("read", map[string]any{"at": "mod"}))
	listed := map[string]bool{}
	for _, address := range root["pages"].([]any) {
		listed[address.(string)] = true
	}
	for _, r := range workspaceScopes {
		if r.rows == nil {
			continue
		}
		name := "mod/" + ui.ModPageName(r.scope)
		if !listed[name] {
			t.Errorf("missing %s", name)
			continue
		}
		got := commandReport(t, h.must("read", map[string]any{"at": name, "verbose": true}))
		if got["fields"] == nil || got["rows"] == nil || got["schemas"] == nil || got["help"] == nil {
			t.Fatalf("%s has no page form", name)
		}
		for _, v := range got["rows"].([]any) {
			row := v.(map[string]any)
			if !strings.HasPrefix(row["at"].(string), name+"/") {
				t.Fatal(row["at"])
			}
			for _, value := range row["fields"].([]any) {
				f := value.(map[string]any)
				if f["kind"] == nil || f["value"] == nil || f["writable"] == nil || f["enabled"] == nil {
					t.Fatalf("%s field %v", name, f)
				}
			}
		}
	}
	if msg := toolError(t, h.tool("read", map[string]any{"at": "mod/settngs"})); !strings.Contains(msg, "mod/settings") {
		t.Fatal(msg)
	}
}

func TestSetRowMatchesWindowAndPreviewLeavesHistoryAlone(t *testing.T) {
	h, window := modFieldsMod(t, pagesInstall), modFieldsMod(t, pagesInstall)
	const page = "mod/settings"
	const at = page + "/setting.0"
	h.must("set", map[string]any{"at": page, "fields": map[string]string{settingsAddKey: ""}})
	win := window.edits()
	if _, err := win.SetWorkspaceField(ui.ModSettingsScope, settingsAddKey, ""); err != nil {
		t.Fatal(err)
	}
	before, steps := workspaceBytes(h.edits().workspace), len(h.edits().undoWorkspace)
	preview := commandReport(t, h.must("read", map[string]any{"at": at, "values": map[string]int{"max": 6}, "verbose": true}))
	found := false
	for _, value := range preview["fields"].([]any) {
		f := value.(map[string]any)
		if f["key"] == "default" {
			found = f["min"] == float64(0) && f["max"] == float64(6) && f["writable"] == true
		}
	}
	if !found || !bytes.Equal(before, workspaceBytes(h.edits().workspace)) || len(h.edits().undoWorkspace) != steps {
		t.Fatalf("preview %v", preview)
	}
	pageRefuses(t, h, ui.ModSettingsScope, at, []any{row("setting.0", "max", "6"), row("setting.8", "max", "2")})
	values := []map[string]string{}
	for _, kv := range [][2]string{{"label.en", "Speed"}, {"max", "6"}, {"default", "5"}, {"type", "2"}, {"default", "second"}} {
		values = append(values, map[string]string{"key": kv[0], "value": kv[1]})
		v := kv[1]
		if v == "second" {
			v = "1"
		}
		if _, err := win.SetWorkspaceField(ui.ModSettingsScope, "setting.0."+kv[0], v); err != nil {
			t.Fatal(err)
		}
	}
	result := commandReport(t, h.must("set", map[string]any{"at": at, "fields": values}))
	got, want := h.edits().workspace.Project.Files[mod.SettingsName], win.workspace.Project.Files[mod.SettingsName]
	if len(got) == 0 || !bytes.Equal(got, want) || len(h.edits().undoWorkspace) != steps+1 || fmt.Sprint(result["addresses"]) != "["+at+"]" {
		t.Fatalf("set %s, window %s, result %v", got, want, result)
	}
	h.must("undo", map[string]any{})
	if !bytes.Equal(before, workspaceBytes(h.edits().workspace)) {
		t.Fatal("one undo did not restore the page")
	}
}

func readAddressField(t *testing.T, form map[string]any, key string) map[string]any {
	t.Helper()
	for _, v := range form["fields"].([]any) {
		if f := v.(map[string]any); f["key"] == key {
			return f
		}
	}
	t.Fatalf("no %s on %v", key, form["at"])
	return nil
}

func TestRowWriteKeepsTheFocusedText(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	adds(ui.ModSettingsScope, settingsAddKey, "", settingsAddKey, "")(t, h)
	h.must("open", map[string]any{"at": "mod/settings"})
	if !h.e.FocusModField("setting.0.label.en") {
		t.Fatal("no label")
	}
	h.e.TextInput("Draft")
	focus, from, to := h.e.FieldFocus()
	pageRefuses(t, h, ui.ModSettingsScope, "finish the current field", []any{row("setting.1", "max", "6")})
	if i, a, b := h.e.FieldFocus(); i < 0 || i != focus || a != from || b != to {
		t.Fatal("focus or caret moved")
	}
	if err := h.e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	if v, _ := h.value(t, ui.ModSettingsScope, "setting.0.label.en"); !strings.Contains(v, "Draft") {
		t.Fatalf("lost typed text: %q", v)
	}
}

func TestAdjustmentRowUsesTheSelectedMissionDraft(t *testing.T) {
	f, e := workspaceFixture(t)
	withInstallTable(f.x)
	charactersInstall(t, f.x, "en")
	dir := adjustmentMod(t, e, simpleAdjustmentMissions)
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, x: f.x, tool: tool, must: must}
	const key = "adjust.monk.0"
	const at = "mod/adjustments/" + key
	before := workspaceBytes(h.edits().workspace)
	preview := commandReport(t, must("read", map[string]any{"at": at, "values": map[string]int{"body": 46}}))
	if readAddressField(t, preview, "body")["value"] != "46" || !bytes.Equal(before, workspaceBytes(h.edits().workspace)) {
		t.Fatalf("body preview %v", preview)
	}
	pageRefuses(t, h, ui.ModAdjustmentsScope, "remove", []any{map[string]any{"key": key, "remove": true}})
	result := pageWrite(t, h, ui.ModAdjustmentsScope, []any{row(key, "armour", "1", "armour0", "0")})
	if fmt.Sprint(result["addresses"]) != "["+at+"]" {
		t.Fatalf("addresses %v", result["addresses"])
	}
	live := commandReport(t, must("read", map[string]any{"at": at}))
	if readAddressField(t, live, "armour0")["value"] != "0" {
		t.Fatal("missing override")
	}
}
