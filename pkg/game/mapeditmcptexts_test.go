package game

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"againrom/pkg/editormcp"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// textsMill is the mill mod with the dialogue talk (talkNodes), a message
// page "Will you help the mill?" and the mission's title in both languages,
// every window closed.
func textsMill(t *testing.T) (*ui.MapEditor, *mapInspectionEdits, func(string, any) editormcp.Result, func(string, any) editormcp.Result) {
	t.Helper()
	e, s, _, tool, must := millDialogueMod(t)
	must("set", map[string]any{"at": "dialogues/talk", "nodes": talkNodes})
	must("add", map[string]any{"at": "Message", "parts": []any{map[string]any{"body": "Will you help the mill?"}}})
	// The Maps page's title field of the chosen row, in each language.
	for key, title := range map[string]string{"missiontitle.en": "Help the mill", "missiontitle.ru": "Помоги мельнице"} {
		if _, err := s.editKind(func(k kindFiles) error { return s.editMissionText(k.w, key, title) }); err != nil {
			t.Fatal(err)
		}
	}
	for range 4 {
		_ = e.Key("escape")
	}
	return e, s, tool, must
}

// textsState is what replace_text can change: the map's bytes, the dialogue
// talk and the mod's strings.
func textsState(t *testing.T, s *mapInspectionEdits) []any {
	t.Helper()
	d, err := s.ReadDialogue("talk")
	if err != nil {
		t.Fatal(err)
	}
	texts, err := s.ModTexts()
	if err != nil {
		t.Fatal(err)
	}
	return []any{bytes.Clone(s.model.Bytes()), asJSON(t, d), asJSON(t, texts)}
}

// textHits is the hits of a replace_text answer, each where, lang, old, new.
func textHits(t *testing.T, report map[string]any) [][4]any {
	t.Helper()
	var out [][4]any
	hits, _ := report["hits"].([]any)
	for _, h := range hits {
		m := h.(map[string]any)
		out = append(out, [4]any{m["where"], m["lang"], m["old"], m["new"]})
	}
	return out
}

func TestReplaceTextDryRunListsTheHitsAndChangesNothing(t *testing.T) {
	e, s, _, must := textsMill(t)
	before := textsState(t, s)
	report := commandReport(t, must("replace_text", map[string]any{"find": "help", "replace": "aid", "dry": true}))
	want := [][4]any{
		{"message 1 part 0", "en", "Will you help the mill?", "Will you aid the mill?"},
		{"dialogue talk node 1", "en", "Will you help?", "Will you aid?"},
		{"dialogue talk node 1 variant man", "en", "Will you help, sir?", "Will you aid, sir?"},
		{"dialogue talk node 1 variant woman", "en", "Will you help, lady?", "Will you aid, lady?"},
	}
	if got := textHits(t, report); !reflect.DeepEqual(got, want) || report["count"] != float64(len(want)) || report["dry"] != true {
		t.Fatalf("the dry run answers %v\nhits %v\nwant %v", report, got, want)
	}
	if after := textsState(t, s); !reflect.DeepEqual(after, before) {
		t.Fatal("the dry run changed the map, the dialogue or the strings")
	}
	if err := e.Key("search"); err != nil {
		t.Fatal(err)
	}
	e.TextInput("Will you help, lady?")
	for range e.SearchLines() {
		_ = e.Key("down")
	}
	_ = e.Key("enter")
	e.TextInput("Can you help?")
	_ = e.Key("enter")
	if !reflect.DeepEqual(textsState(t, s), before) {
		t.Fatal("the window wrote before confirmation")
	}
	_ = e.Key("enter")
	d, err := s.ReadDialogue("talk")
	if err != nil || len(d.Nodes) == 0 || d.Nodes[0].Variants["woman"]["en"] != "Can you help?" {
		t.Fatalf("window replacement: %+v %v", d, err)
	}
}

func TestReplaceTextChangesTheHitsAsOneUndoStep(t *testing.T) {
	_, s, _, must := textsMill(t)
	before := textsState(t, s)
	report := commandReport(t, must("replace_text", map[string]any{"find": "help", "replace": "aid"}))
	if report["count"] != float64(4) || report["steps"] != float64(1) {
		t.Fatalf("replace_text answers %v", report)
	}
	d, err := s.ReadDialogue("talk")
	if err != nil {
		t.Fatal(err)
	}
	node := d.Nodes[0]
	if node.Text["en"] != "Will you aid?" || node.Text["ru"] != "Поможешь?" || node.Variants["woman"]["en"] != "Will you aid, lady?" || node.Variants["woman"]["ru"] != "Поможешь, госпожа?" {
		t.Fatalf("the dialogue reads %+v", node)
	}
	if parts := s.MessageParts(1); len(parts) != 1 || parts[0].Body != "Will you aid the mill?" {
		t.Fatalf("message page 1 reads %+v", parts)
	}
	if again := commandReport(t, must("replace_text", map[string]any{"find": "help", "replace": "aid", "dry": true})); again["count"] != float64(0) {
		t.Fatalf("hits remain: %v", again)
	}
	must("undo", map[string]any{})
	if after := textsState(t, s); !reflect.DeepEqual(after, before) {
		t.Fatal("one undo did not take the whole replace back")
	}
}

func TestReplaceTextInOneLanguageWritesTheModStrings(t *testing.T) {
	_, s, _, must := textsMill(t)
	before := textsState(t, s)
	report := commandReport(t, must("replace_text", map[string]any{"find": "мельниц(е|ы)", "replace": "башне", "regex": true, "lang": "ru"}))
	want := [][4]any{{"strings mission_mill_name (mill title)", "ru", "Помоги мельнице", "Помоги башне"}}
	if got := textHits(t, report); !reflect.DeepEqual(got, want) || report["steps"] != float64(1) {
		t.Fatalf("replace_text answers %v\nhits %v\nwant %v", report, got, want)
	}
	texts, err := s.ModTexts()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, x := range texts {
		got[x.Lang+" "+x.Key] = x.Text
	}
	if got["ru mission_mill_name"] != "Помоги башне" || got["en mission_mill_name"] != "Help the mill" {
		t.Fatalf("the strings read %v", got)
	}
	must("undo", map[string]any{})
	if after := textsState(t, s); !reflect.DeepEqual(after, before) {
		t.Fatal("one undo did not take the strings back")
	}
}

// firstMissionTitle is the title mod_missions shows for the first mission row.
func firstMissionTitle(t *testing.T, must func(string, any) editormcp.Result) any {
	t.Helper()
	rows := modMissionsRead(t, must)["missions"].([]any)
	return rows[0].(map[string]any)["title"]
}

func TestReplaceTextRefreshesTheMissionTitleTheEditorShows(t *testing.T) {
	_, _, _, must := textsMill(t)
	if got := firstMissionTitle(t, must); got != "Help the mill" {
		t.Fatalf("the title reads %v before the replacement", got)
	}
	must("replace_text", map[string]any{"find": "Help the mill", "replace": "Guard the tower", "lang": "en"})
	if got := firstMissionTitle(t, must); got != "Guard the tower" {
		t.Fatalf("the title reads %v after the replacement", got)
	}
}

func TestReplaceTextWithNothingRemovesTheEmptiedKey(t *testing.T) {
	_, s, _, must := textsMill(t)
	must("replace_text", map[string]any{"find": "Help the mill|Помоги мельнице", "replace": "", "regex": true})
	texts, err := s.ModTexts()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range texts {
		if x.Key == "mission_mill_name" {
			t.Fatalf("the emptied key stays: %+v", x)
		}
	}
	if got := firstMissionTitle(t, must); got != nil && got != "" {
		t.Fatalf("the title reads %v after the key left", got)
	}
}

func TestReplaceTextOverTheMapAndTheStringsTakesOneUndoStep(t *testing.T) {
	_, s, _, must := textsMill(t)
	before := textsState(t, s)
	report := commandReport(t, must("replace_text", map[string]any{"find": "mill", "replace": "tower"}))
	if report["steps"] != float64(1) {
		t.Fatalf("replace_text answers %v", report)
	}
	if parts := s.MessageParts(1); len(parts) != 1 || parts[0].Body != "Will you help the tower?" {
		t.Fatalf("message page 1 reads %+v", parts)
	}
	must("undo", map[string]any{})
	if after := textsState(t, s); !reflect.DeepEqual(after, before) {
		t.Fatal("one undo did not restore the map and strings")
	}
	if parts := s.MessageParts(1); len(parts) != 1 || parts[0].Body != "Will you help the mill?" {
		t.Fatalf("undo left the page %+v", parts)
	}
}

func TestModTextSourcesSharePreviewUndoAndSave(t *testing.T) {
	e, _, dir := globalsMillEditor(t, "")
	if err := modMapsOpen(t, e, 1); err != nil {
		t.Fatal(err)
	}
	s := formHost(e)
	tool, must := editorMCP(t, e)
	const yard = "maps/yard.dialogs/yard.toml"
	const mill = "maps/mill.dialogs/mill.toml"
	const talk = mod.ModDialogs + "/news.toml"
	must("set", map[string]any{"at": "mod/talk/news", "nodes": []map[string]any{{"id": 1, "text": map[string]string{"en": "Not now.", "ru": "Позже."}}}})
	const loose = "files/en/main/text/sample.txt"
	const names = "maps/yard.text/ru/units.txt"
	original := s.workspace
	s.workspace = cloneWorkspace(original)
	const shared = "shared/en/event04.txt"
	for i := range s.workspace.Project.Missions {
		s.workspace.Project.Missions[i].Texts = "shared/{lang}"
	}
	s.workspace.Project.Files[shared] = []byte("Black oak")
	s.workspace.Project.Files[mod.SpeakersFile] = []byte("[[speaker]]\nid=20007\nname='Black oak'\nmap='maps/yard.almx'\nunit=3\n")
	s.workspace.Project.Files[loose] = []byte("Black oak")
	s.workspace.Project.Files[names] = []byte("1=Дуб\r\n")
	s.workspace.Pages["event05.txt"] = []byte("Inherited message")
	savedImage := s.savedWorkspace
	s.savedWorkspace = workspaceBytes(s.workspace)
	if r := commandReport(t, must("find", map[string]any{"at": "texts", "text": "Inherited message"})); r["count"] != float64(1) {
		t.Fatal(r)
	}
	s.savedWorkspace = savedImage
	files := s.workspace.Project.Files
	files[mod.SettingsName] = []byte("[hard]\nlabel = { en = 'Difficulty', ru = 'Сложность' }\ntype = 'bool'\ndefault = false\n")
	files[mod.ItemsFile] = []byte("[[position]]\nkey='cape'\nname_en='Cape'\nname_ru='Накидка'\nfighter=6\nmage=5\n")
	files["assets/structures/arch.png"] = assetPNG(t, 32, 32, color.RGBA{R: 80, A: 255})
	files[mod.StructuresFile] = []byte("[[structure]]\nkey='arch'\nname='tower.name'\npicture='assets/structures/arch.png'\nwidth=1\nheight=1\n")
	en := mod.StringsFile("en")
	files[en] = append(files[en], []byte("\n\"tower.name\" = \"Stone tower\"\n")...)
	reportNames := commandReport(t, must("replace_text", map[string]any{"find": "Difficulty|Накидка|tower", "replace": "keep", "regex": true, "dry": true,
		"sources": []string{mod.SettingsName, mod.ItemsFile, mod.StructuresFile, en}}))
	bySource := reportNames["sources"].(map[string]any)
	if reportNames["blocked"] != false || bySource[mod.SettingsName] != float64(1) || bySource[mod.ItemsFile] != float64(1) ||
		bySource[en] != float64(1) || bySource[mod.StructuresFile] != nil || len(reportNames["skipped"].([]any)) != 0 {
		t.Fatal(reportNames)
	}
	russian := commandReport(t, must("replace_text", map[string]any{"find": "(Дуб)", "replace": "$1ов", "regex": true, "dry": true, "sources": []string{names}}))
	if hits := russian["hits"].([]any); len(hits) != 1 || hits[0].(map[string]any)["new"] != "Дубов" {
		t.Fatal(russian)
	}
	if got := toolError(t, tool("find", map[string]any{"at": "texts", "text": "\\bДуб\\b", "regex": true})); !strings.Contains(got, "\\b") {
		t.Fatal(got)
	}
	extra := commandReport(t, must("find", map[string]any{"at": "texts", "text": "Black oak|Дуб", "regex": true}))
	if extra["count"] != float64(4) || extra["sources"].(map[string]any)[shared] != float64(1) {
		t.Fatal(extra)
	}
	s.workspace = original
	before := workspaceBytes(s.workspace)
	old := tree(t, dir)[yard]
	steps := len(s.undoWorkspace)
	long := map[string]any{"find": "Setup", "replace": strings.Repeat("q", 200), "scope": "triggers"}
	if got := toolError(t, tool("replace_text", long)); !strings.Contains(got, "trigger") || len(s.undoWorkspace) != steps {
		t.Fatal(got)
	}
	find := func() map[string]any {
		return commandReport(t, must("find", map[string]any{"at": "texts", "text": "Not now."}))
	}
	report := find()
	sources := report["sources"].(map[string]any)
	for _, src := range []string{yard, mill, talk} {
		if sources[src] != float64(1) {
			t.Fatalf("%s in %v", src, report)
		}
	}
	if report["count"] != float64(3) || !reflect.DeepEqual(report["no_hit"], []any{"ru"}) {
		t.Fatal(report)
	}
	args := map[string]any{"find": "Not now.", "replace": "Not now. Later.", "dry": true}
	preview := commandReport(t, must("replace_text", args))
	if !reflect.DeepEqual(sources, preview["sources"]) || !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatal(preview)
	}
	args["dry"] = false
	apply := func() {
		result := commandReport(t, must("replace_text", args))
		if result["steps"] != float64(1) || result["count"] != float64(3) {
			t.Fatal(result)
		}
	}
	apply()
	if len(s.undoWorkspace) != steps+1 || tree(t, dir)[yard] != old || !bytes.Contains(s.workspace.Project.Files[yard], []byte("Not now. Later.")) {
		t.Fatal("the closed map was not changed in one draft")
	}
	must("undo", map[string]any{})
	if !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatal("undo left a draft")
	}
	const missing = "maps/unread.alm"
	s.workspace = cloneWorkspace(s.workspace)
	s.workspace.Project.Files[missing] = []byte("bad map")
	s.workspace.Project.Files[yard] = append([]byte("# handwritten\n"), []byte(old)...)
	s.workspaceImage = workspaceBytes(s.workspace)
	args["dry"] = true
	preview = commandReport(t, must("replace_text", args))
	if len(preview["skipped"].([]any)) == 0 {
		t.Fatal(preview)
	}
	args["dry"] = false
	result := commandReport(t, must("replace_text", args))
	if result["count"] != float64(3) || result["blocked"] != false || len(s.undoWorkspace) != steps+1 ||
		len(result["skipped"].([]any)) == 0 || !strings.Contains(result["skipped"].([]any)[0].(string), missing) ||
		!bytes.HasPrefix(s.workspace.Project.Files[yard], []byte("# handwritten\n")) ||
		string(s.workspace.Project.Files[missing]) != "bad map" {
		t.Fatal(result)
	}
	must("undo", map[string]any{})
	for range 4 {
		_ = e.Key("escape")
	}
	if err := e.Key("search"); err != nil {
		t.Fatal(err)
	}
	e.TextInput("Not now.")
	for range e.SearchLines() {
		_ = e.Key("down")
	}
	_ = e.Key("enter")
	e.TextInput("Tomorrow.")
	_ = e.Key("enter")
	first := ui.ControlQuery{Role: ui.ControlPromptListRow}
	row, ok := e.FindControl(first)
	if !ok || row.Empty() || !strings.Contains(e.Message(), "3") || len(s.undoWorkspace) != steps {
		t.Fatalf("preview %q, first row %v", e.Message(), row)
	}
	point := row.Min.Add(row.Max).Div(2)
	e.Pointer(ui.Input{CursorX: point.X, CursorY: point.Y, WheelY: -20}, time.Unix(1, 0))
	if _, visible := e.FindControl(first); visible {
		t.Fatal("the preview did not scroll")
	}
	_ = e.Key("enter")
	if !bytes.Contains(s.workspace.Project.Files[yard], []byte("Tomorrow.")) || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("confirmation after a skipped file: %q", e.Message())
	}
	must("undo", map[string]any{})
	args["sources"] = []string{yard}
	if result := commandReport(t, must("replace_text", args)); result["count"] != float64(1) {
		t.Fatal(result)
	}
	must("undo", map[string]any{})
	delete(args, "sources")
	delete(s.workspace.Project.Files, missing)
	s.workspaceImage = workspaceBytes(s.workspace)
	apply()
	saveMod(t, e)
	saved := tree(t, dir)
	for _, src := range []string{yard, mill, talk} {
		if strings.Count(saved[src], "Not now. Later.") != 1 || strings.Contains(saved[src], "Later. Later.") {
			t.Fatalf("%s = %s", src, saved[src])
		}
	}
	if err := modMapsOpen(t, e, 2); err != nil {
		t.Fatal(err)
	}
	reopened, err := formHost(e).ReadDialogue("yard")
	if err != nil || len(reopened.Nodes) != 1 || len(reopened.Nodes[0].Replies) != 2 {
		t.Fatalf("%+v %v", reopened, err)
	}
	replies := reopened.Nodes[0].Replies
	if replies[1].Text["en"] != "Not now. Later." || replies[1].Text["ru"] != "Не сейчас." || len(replies[0].Pairs) != 1 || len(replies[0].Actions) != 2 {
		t.Fatal(replies)
	}
	other := formHost(e)
	if _, err := other.setMapMetadata("description", "An earlier change"); err != nil {
		t.Fatal(err)
	}
	e.ShowOpenMap(0)
	both := map[string]any{"find": "Not now. Later.", "replace": "Tomorrow.", "scope": "dialogues"}
	if r := commandReport(t, must("replace_text", both)); r["count"] != float64(2) {
		t.Fatal(r)
	}
	read := func(want string) {
		for _, tab := range formHost(e).openEdits() {
			name := tab.DialogueNames()[0]
			d, err := tab.ReadDialogue(name)
			if err != nil || d.Nodes[0].Replies[1].Text["en"] != want {
				t.Fatalf("%s %+v %v", name, d, err)
			}
		}
	}
	read("Tomorrow.")
	e.ShowOpenMap(1)
	if _, err := other.Undo(); err == nil || !strings.Contains(err.Error(), "mill") {
		t.Fatalf("undo in the other tab = %v", err)
	}
	read("Tomorrow.")
	e.ShowOpenMap(0)
	must("undo", map[string]any{})
	read("Not now. Later.")
	must("undo", map[string]any{"redo": true})
	read("Tomorrow.")

	for _, storage := range []string{"folder", "record"} {
		t.Run(storage, func(t *testing.T) {
			e, _, dir := globalsMillEditor(t, "")
			const mapFile = "maps/yard.almx"
			const old, next = "Not now.", "Tomorrow."
			pages := map[string][]byte{
				"en/event01.txt": []byte("<part=1>\r\nNot now.\r\n"),
				"ru/event01.txt": []byte("<part=1>\r\nNot now. ru\r\n"),
			}
			file := filepath.Join(dir, mapFile)
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ = alm.WithoutTextsRecord(raw)
			if storage == "record" {
				raw = withInside(t, raw, pages)
			} else {
				for key, b := range pages {
					writeTestPlayInput(t, filepath.Join(dir, "maps/yard.text", key), b)
				}
			}
			if err := os.WriteFile(file, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			copyDir := filepath.Join(t.TempDir(), filepath.Base(dir))
			if err := os.CopyFS(copyDir, os.DirFS(dir)); err != nil {
				t.Fatal(err)
			}
			if err := workspaceField(e, "package", 0, copyDir); err != nil {
				t.Fatal(err)
			}
			for range 3 {
				_ = e.Key("escape")
			}
			if err := modMapsOpen(t, e, 1); err != nil {
				t.Fatal(err)
			}
			tool, must := editorMCP(t, e)
			check := func(want string) {
				t.Helper()
				for _, word := range []string{old, next} {
					count := 0
					if word == want {
						count = 4
					}
					r := commandReport(t, must("find", map[string]any{"at": "texts", "text": word}))
					if r["count"] != float64(count) {
						t.Fatalf("want %d hits for %q, got %v", count, word, r)
					}
				}
			}
			open := func(want string, byPath bool) {
				t.Helper()
				var err error
				if byPath {
					err = e.Open(filepath.Join(copyDir, mapFile))
				} else {
					err = modMapsOpen(t, e, 2)
				}
				if err != nil {
					t.Fatal(err)
				}
				tab := formHost(e)
				if parts := tab.MessageParts(1); len(parts) != 1 || parts[0].Body != want {
					t.Fatalf("yard shows %+v, want %q", parts, want)
				}
				check(want)
			}
			closeYard := func() {
				t.Helper()
				if !e.ShowOpenMap(1) {
					t.Fatal("cannot show the yard")
				}
				e.CloseOpenMap()
				if _, asked := e.PromptRect(); asked {
					openMapsAnswer(t, e, 1)
				}
				if e.OpenMapCount() != 1 || formHost(e).ownMap() != "maps/mill.almx" {
					t.Fatal("closing the yard did not return to the mill")
				}
			}
			save := func(want string) {
				t.Helper()
				saveMod(t, e)
				files := tree(t, copyDir)
				for _, src := range []string{mill, yard} {
					if strings.Count(files[src], want) != 1 {
						t.Fatalf("%s on disk = %q", src, files[src])
					}
				}
				var record map[string][]byte
				if storage == "record" {
					record = pagesOf(t, filepath.Join(copyDir, mapFile))
					if got := string(record["en/event02.txt"]); got != "Page two" {
						t.Fatalf("inherited event02.txt on disk = %q", got)
					}
				}
				for key, b := range pages {
					got := files["maps/yard.text/"+key]
					if storage == "record" {
						got = string(record[key])
					}
					if got != strings.ReplaceAll(string(b), old, want) {
						t.Fatalf("%s on disk = %q, want %q", key, got, want)
					}
				}
			}
			must("replace_text", map[string]any{"find": old, "replace": next})
			for _, redo := range []bool{false, true} {
				current, target := next, old
				if redo {
					current, target = old, next
				}
				args := map[string]any{"redo": redo}
				for _, edit := range []bool{false, true} {
					open(current, edit)
					tab := formHost(e)
					if edit {
						if _, err := tab.setMapMetadata("description", "A later edit"); err != nil {
							t.Fatal(err)
						}
					}
					if !e.ShowOpenMap(0) {
						t.Fatal("cannot show the mill")
					}
					model, workspace := tab.model, tab.workspace
					if msg := toolError(t, tool("undo", args)); !strings.Contains(msg, mapFile) || !strings.Contains(msg, "Close") {
						t.Fatal(msg)
					}
					if tab.model != model || tab.workspace != workspace {
						t.Fatal("refusal changed the yard")
					}
					check(current)
					closeYard()
					check(current)
				}
				must("undo", args)
				check(target)
			}
			open(next, false)
			save(next)
			closeYard()
			must("undo", map[string]any{})
			check(old)
			save(old)
			must("undo", map[string]any{"redo": true})
			check(next)
			save(next)
			if storage != "record" {
				return
			}
			file = filepath.Join(copyDir, mapFile)
			later := pagesOf(t, file)
			later["ru/event01.txt"] = []byte("<part=1>\r\nLater.\r\n")
			bare, _ := alm.WithoutTextsRecord(raw)
			writeTestPlayInput(t, file, withInside(t, bare, later))
			host := formHost(e)
			before := workspaceBytes(host.workspace)
			if msg := toolError(t, tool("undo", map[string]any{})); !strings.Contains(msg, mapFile+"#ru/event01.txt") {
				t.Fatal(msg)
			}
			if !bytes.Equal(before, workspaceBytes(host.workspace)) || !reflect.DeepEqual(pagesOf(t, file), later) {
				t.Fatal("a conflicting page changed the group")
			}

			for _, openFirst := range []bool{true, false} {
				e, _, dir := globalsMillEditor(t, "")
				file := filepath.Join(dir, mapFile)
				en := "<part=1>\r\nOak.\r\n"
				writeTestPlayInput(t, file, withInside(t, bare, map[string][]byte{
					"en/event01.txt": []byte(en),
					"ru/event01.txt": []byte("<part=1>\r\nOak ru.\r\n"),
				}))
				if err := modMapsOpen(t, e, 1); err != nil {
					t.Fatal(err)
				}
				openYard := func() {
					t.Helper()
					if err := modMapsOpen(t, e, 2); err != nil {
						t.Fatal(err)
					}
				}
				if openFirst {
					openYard()
				}
				_, must := editorMCP(t, e)
				must("replace_text", map[string]any{"find": "Oak", "replace": "Ash"})
				if !openFirst {
					openYard()
				}
				tab := formHost(e)
				if _, err := tab.SetWorkspaceField("pages", "page", "event01.txt"); err != nil {
					t.Fatal(err)
				}
				if _, err := tab.SetWorkspaceField("pages", "body", en); err != nil {
					t.Fatal(err)
				}
				for pass := 1; pass <= 2; pass++ {
					if pass == 2 {
						if _, err := tab.setMapMetadata("description", "Yard"); err != nil {
							t.Fatal(err)
						}
					}
					saveMod(t, e)
					got := pagesOf(t, file)
					if string(got["en/event01.txt"]) != en || string(got["ru/event01.txt"]) != "<part=1>\r\nAsh ru.\r\n" {
						t.Fatalf("open first %v, save %d on disk: en %q, ru %q", openFirst, pass, got["en/event01.txt"], got["ru/event01.txt"])
					}
				}
			}
		})
	}
}

func TestTextSectionsAndFieldLimitsUseOneDraft(t *testing.T) {
	s, doc := secondEventTextHost(t, eventTextFixture)
	e := summaryEditor(t, doc, "second.alm")
	tool, must := editorMCP(t, e)
	before := workspaceBytes(s.workspace)
	steps := len(s.undoWorkspace)
	args := map[string]any{"find": "gate|Nobody", "replace": "Castle", "regex": true, "scope": "messages"}
	report := commandReport(t, must("replace_text", args))
	if report["count"] != float64(2) || report["steps"] != float64(1) {
		t.Fatal(report)
	}
	for key, want := range map[string]string{"event5": "The Castle opens.\nRun!\n", "event7": "Castle reads this.\n", "briefing": "Go north.\n"} {
		if text, _ := s.inspector.pageText(s.workspace, key); text != want {
			t.Fatalf("%s=%q", key, text)
		}
	}
	must("undo", map[string]any{})
	if !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatal("undo left the event draft")
	}
	bad := map[string]any{"find": "gate", "replace": "#not-a-section", "dry": true}
	preview := commandReport(t, must("replace_text", bad))
	if len(preview["skipped"].([]any)) == 0 {
		t.Fatal(preview)
	}
	bad["dry"] = false
	if msg := toolError(t, tool("replace_text", bad)); !strings.Contains(msg, "event5") || !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatal(msg)
	}

	source := filepath.Join(t.TempDir(), "bridge.almx")
	original := insidePages()
	original["en/event01.txt"] = []byte("<part=1>\r\nThey come to Oak.\r\n")
	original["ru/event01.txt"] = []byte("<part=1>\r\nОни идут в Oak.\r\n")
	writeTestPlayInput(t, source, withInside(t, insideMap(t, true), original))
	bridge := insideHost(t, insideInspector(t), source)
	replace := func(old, next string, dry bool) int {
		t.Helper()
		hits := 0
		_, err := bridge.WalkTexts(ui.TextWalk{Scope: "messages", Dry: dry,
			Skip: func(src, why string) { t.Fatalf("%s %s", src, why) },
			Visit: func(_, _, _, _, text string) string {
				hits += strings.Count(text, old)
				return strings.ReplaceAll(text, old, next)
			}})
		if err != nil {
			t.Fatal(err)
		}
		return hits
	}
	save := func() {
		t.Helper()
		if _, err := bridge.SaveInPlace(); err != nil {
			t.Fatal(err)
		}
	}
	checkRecord := func(changed bool) {
		t.Helper()
		current, absent := "Oak", "Ash"
		if changed {
			current, absent = absent, current
		}
		checkSearch := func() {
			t.Helper()
			if replace(current, absent, true) != 2 || replace(absent, current, true) != 0 {
				t.Fatalf("search should find only %q in both languages", current)
			}
		}
		checkSearch()
		save()
		pages := pagesOf(t, source)
		for _, key := range []string{"en/event01.txt", "ru/event01.txt"} {
			want := original[key]
			if changed {
				want = bytes.ReplaceAll(want, []byte("Oak"), []byte("Ash"))
			}
			if !bytes.Equal(pages[key], want) {
				t.Fatalf("%s on disk = %q, want %q", key, pages[key], want)
			}
		}
		checkSearch()
	}
	if replace("Oak", "Ash", false) != 2 {
		t.Fatal("expected both stored messages")
	}
	checkRecord(true)
	if _, err := bridge.Undo(); err != nil {
		t.Fatal(err)
	}
	checkRecord(false)
	if _, err := bridge.Redo(); err != nil {
		t.Fatal(err)
	}
	checkRecord(true)
	if replace("They come", "They run", false) != 1 {
		t.Fatal("expected one stored message")
	}
	save()
	if _, err := bridge.SetWorkspaceField("pages", "page", "event01.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := bridge.SetWorkspaceField("pages", "body", "<part=1>\r\nTyped later.\r\n"); err != nil {
		t.Fatal(err)
	}
	if replace("They run", "stale", true) != 0 || replace("Typed later", "fresh", true) != 1 {
		t.Fatal("search disagrees with the open page")
	}
	save()
	if _, err := bridge.setMapMetadata("description", "Bridge"); err != nil {
		t.Fatal(err)
	}
	save()
	if b := pagesOf(t, source)["en/event01.txt"]; !bytes.Contains(b, []byte("Typed later.")) {
		t.Fatalf("the next save wrote %q", b)
	}
	if err := bridge.model.SetMapSpeakers([]alm.MapSpeaker{{Number: alm.FirstMapSpeaker, Unit: 1, Name: "Bridge keeper"}}); err != nil {
		t.Fatal(err)
	}
	_, err := bridge.WalkTexts(ui.TextWalk{Scope: "names",
		Skip:  func(src, why string) { t.Fatalf("%s %s", src, why) },
		Visit: func(_, _, _, _, text string) string { return strings.ReplaceAll(text, "Bridge keeper", "Guard") }})
	if err != nil {
		t.Fatal(err)
	}
	speakers, err := bridge.model.MapSpeakers()
	if err != nil || len(speakers) != 1 || speakers[0].Name != "Guard" {
		t.Fatalf("map speakers %v, %v", speakers, err)
	}
}
