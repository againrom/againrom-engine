package game

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/editormcp"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// asJSON is v through JSON, so a tool's answer and the call's arguments
// compare as the same plain values.
func asJSON(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// toolError is the text of a refused call.
func toolError(t *testing.T, r editormcp.Result) string {
	t.Helper()
	if !r.IsError || len(r.Content) == 0 {
		t.Fatalf("the call was not refused: %+v", r)
	}
	return r.Content[0].Text
}

// millDialogueMod is the mill mod at 1920x1080 with its script extended and
// an MCP client on its editor.
func millDialogueMod(t *testing.T) (*ui.MapEditor, *mapInspectionEdits, string, func(string, any) editormcp.Result, func(string, any) editormcp.Result) {
	t.Helper()
	_, e, own := millMod(t, "", 1920, 1080)
	s := formHost(e)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	tool, must := editorMCP(t, e)
	return e, s, own, tool, must
}

// startedMill is the mill mod whose trigger Mill starts the dialogue the
// window built, the window closed, and the host's users of that dialogue.
func startedMill(t *testing.T) (*mapInspectionEdits, any, func(string, any) editormcp.Result, func(string, any) editormcp.Result) {
	t.Helper()
	e, s, _, tool, must := millDialogueMod(t)
	buildMill(t, e)
	dlgApply(t, e)
	dlgCancel(t, e)
	_ = e.Key("escape")
	users := s.DialogueUsers("dialogue")
	if len(users) != 1 {
		t.Fatalf("the built dialogue is started by %+v", users)
	}
	return s, users, tool, must
}

// readStartedBy is read_dialogue's started_by of name.
func readStartedBy(t *testing.T, must func(string, any) editormcp.Result, name string) []any {
	t.Helper()
	users, _ := commandReport(t, must("read", map[string]any{"at": "dialogues/" + name}))["started_by"].([]any)
	return users
}

// talkNodes is a dialogue with hero variants by sex on its first page and by
// class on its second, a once reply with its mark that runs two map actions,
// and a reply that ends it.
var talkNodes = []map[string]any{
	{"id": 1, "name": "ask", "text": map[string]string{"en": "Will you help?", "ru": "Поможешь?",
		"en_woman": "Will you help, lady?", "ru_woman": "Поможешь, госпожа?", "en_man": "Will you help, sir?", "ru_man": "Поможешь, господин?"},
		"replies": []map[string]any{
			{"text": map[string]string{"en": "Yes", "ru": "Да"}, "next": 2, "once": true, "mark": 40, "do": []int{2, 3}},
			{"text": map[string]string{"en": "No", "ru": "Нет"}},
		}},
	{"id": 2, "name": "thanks", "text": map[string]string{"en": "Thank you.", "ru": "Спасибо.", "en_mage": "Thank you, mage.", "en_fighter": "Thank you, fighter."}},
}

func TestDialogueToolsWriteAndReadADialogueTheModLoads(t *testing.T) {
	e, s, own, _, must := millDialogueMod(t)
	report := commandReport(t, must("set", map[string]any{"at": "dialogues/talk", "nodes": talkNodes}))
	if report["changed"] != true {
		t.Fatalf("write_dialogue changed nothing: %v", report)
	}
	read := commandReport(t, must("read", map[string]any{"at": "dialogues/talk"}))
	if got, want := asJSON(t, read["nodes"]), asJSON(t, talkNodes); !reflect.DeepEqual(got, want) {
		t.Fatalf("read_dialogue answers\n%v\nwant\n%v", got, want)
	}
	if users := read["started_by"].([]any); len(users) != 0 {
		t.Fatalf("no trigger starts it, started_by %v", users)
	}
	list := commandReport(t, must("find", map[string]any{"at": "dialogues"}))
	want := asJSON(t, []map[string]any{{"at": "dialogues/talk", "name": "talk", "nodes": 2, "started_by": []any{}}})
	if got := asJSON(t, list["dialogues"]); !reflect.DeepEqual(got, want) {
		t.Fatalf("dialogues lists %v, want %v", got, want)
	}
	d, err := s.ReadDialogue("talk")
	if err != nil || len(d.Nodes[0].Replies[0].Actions) != 2 || d.Nodes[0].Replies[0].Mark != 40 {
		t.Fatalf("the host reads %+v (%v)", d, err)
	}
	_ = e.Key("escape")
	saveMod(t, e)
	entries, err := mod.Resolve(filepath.Dir(own), []string{filepath.Base(own)})
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	res, err := modrt.Load(entries, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatalf("the saved mod is refused: %v", err)
	}
	if len(res.Missions.Missions) != 1 || len(res.Missions.Missions[0].DialogueFiles["talk"]) == 0 {
		t.Fatalf("the saved mission holds no dialogue talk: %+v", res.Missions.Missions)
	}
}

func TestWriteDialogueReplacesAStartedDialogueInPlace(t *testing.T) {
	s, users, _, must := startedMill(t)
	before := readStartedBy(t, must, "dialogue")
	nodes := []map[string]any{{"id": 1, "name": "ask", "text": map[string]string{"en": "The mill is quiet now."},
		"replies": []map[string]any{{"text": map[string]string{"en": "Good."}}}}}
	must("set", map[string]any{"at": "dialogues/dialogue", "nodes": nodes})
	if got := any(s.DialogueUsers("dialogue")); !reflect.DeepEqual(got, users) {
		t.Fatalf("after the replace the dialogue is started by %+v, before by %+v", got, users)
	}
	read := commandReport(t, must("read", map[string]any{"at": "dialogues/dialogue"}))
	if got, want := asJSON(t, read["nodes"]), asJSON(t, nodes); !reflect.DeepEqual(got, want) {
		t.Fatalf("read_dialogue answers %v, want %v", got, want)
	}
	if got := asJSON(t, read["started_by"]); len(before) != 1 || !reflect.DeepEqual(got, asJSON(t, before)) {
		t.Fatalf("started_by %v, before the replace %v", got, before)
	}
}

func TestDeleteDialogueIsRefusedWhileATriggerStartsIt(t *testing.T) {
	s, _, tool, must := startedMill(t)
	by := readStartedBy(t, must, "dialogue")
	if len(by) != 1 {
		t.Fatalf("started_by %v", by)
	}
	first, _ := by[0].(map[string]any)
	acts, _ := first["actions"].([]any)
	if first["trigger"] != "Mill" || len(acts) != 1 {
		t.Fatalf("started_by %v", by)
	}
	msg := toolError(t, tool("remove", map[string]any{"at": "dialogues/dialogue"}))
	if want := fmt.Sprintf("Mill (#%v)", acts[0]); !strings.Contains(msg, want) {
		t.Fatalf("the refusal %q does not name %s", msg, want)
	}
	if !slices.Contains(s.DialogueNames(), "dialogue") {
		t.Fatal("the refused delete removed the dialogue")
	}
}

func TestNewModToolCreatesAModTheReaderLists(t *testing.T) {
	x, e := noMapEditor(t)
	mods := filepath.Join(t.TempDir(), "mods")
	x.testPlay.ModsFolder = mods
	_, must := editorMCP(t, e)
	report := commandReport(t, must("add", map[string]any{"at": "mod", "id": "fresh", "title": "Fresh"}))
	if m, _ := report["mod"].(map[string]any); m["open"] != true || m["id"] != "fresh" {
		t.Fatalf("add at mod answers %v", report)
	}
	entries, err := mod.Scan(mods)
	if err != nil || len(entries) != 1 || entries[0].Err != nil || entries[0].Manifest.ID != "fresh" {
		t.Fatalf("the mods folder lists %+v (%v)", entries, err)
	}
}

func TestAddMapToModToolMakesGuestAndReplaceMissions(t *testing.T) {
	f, e, spare, dir := makeMapEditor(t, "")
	e.Layout(1920, 1080)
	raw := spare.model.Bytes()
	for _, name := range []string{"scenario/30.alm", "scenario/40.alm", "scenario/50.alm"} {
		f.x.archives.Containers.Overlay(name, func() ([]byte, error) { return raw, nil })
	}
	f.x.missionHeld = nil
	host := filepath.Join(t.TempDir(), "ford.alm")
	if err := os.WriteFile(host, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	_, must := editorMCP(t, e)
	must("add", map[string]any{"at": "mod/missions", "path": "maps/spare.alm", "kind": "guest"})
	report := commandReport(t, must("add", map[string]any{"at": "mod/missions", "path": host, "kind": "replace", "number": 30}))
	added, _ := report["map"].(string)
	if !strings.HasPrefix(added, "maps/ford") {
		t.Fatalf("the map file went to %q: %v", added, report)
	}
	_ = e.Key("escape")
	saveMod(t, e)
	d := reopened(t, f, dir)
	if row, ok := rowOf(d, "maps/spare.alm"); !ok || row.Kind != mod.MissionGuest || row.Key != "spare" {
		t.Fatalf("the guest row %+v", row)
	}
	if row, ok := rowOf(d, added); !ok || row.Kind != mod.MissionReplace || row.Number != 30 {
		t.Fatalf("the replace row %+v", row)
	}
}

// windowField is the state's field of key.
func windowField(t *testing.T, report map[string]any, key string) map[string]any {
	t.Helper()
	fields, _ := report["fields"].([]any)
	for _, f := range fields {
		if m := f.(map[string]any); m["key"] == key {
			return m
		}
	}
	t.Fatalf("the window shows no field %s: %v", key, fields)
	return nil
}

func TestPressAndSetPopupFieldWorkTheDialogueWindow(t *testing.T) {
	e, s, _, tool, must := millDialogueMod(t)
	startDialogueRow(t, e)
	refuseSave := func() {
		t.Helper()
		msg := toolError(t, tool("save", map[string]any{}))
		if !strings.Contains(msg, "button apply") || !strings.Contains(msg, "button cancel") {
			t.Fatalf("save over a dialogue draft: %s", msg)
		}
	}
	must("set", map[string]any{"at": "popup", "fields": map[string]any{ui.DialogueLineText: "Hello"}})
	refuseSave()
	report := commandReport(t, must("set", map[string]any{"at": "popup", "fields": map[string]any{"d.after": "Reply choice"}, "verbose": true}))
	refuseSave()
	if f := windowField(t, report, "d.after"); f["kind"] != "choice" || f["choice"] != "Reply choice" || f["enabled"] != true {
		t.Fatalf("d.after reads %v", f)
	}
	report = commandReport(t, must("set", map[string]any{"at": "popup", "fields": map[string]any{"d.rt": "Hi"}, "verbose": true}))
	if f := windowField(t, report, "d.rt"); f["value"] != "Hi" || f["focus"] != true {
		t.Fatalf("d.rt reads %v", f)
	}
	if len(s.DialogueNames()) != 0 {
		t.Fatal("a field wrote the dialogue before Apply")
	}
	must("key", map[string]any{"button": "addreply"})
	must("set", map[string]any{"at": "popup", "fields": map[string]any{"d.rt": "Bye"}})
	must("key", map[string]any{"button": "apply"})
	names := s.DialogueNames()
	if len(names) != 1 {
		t.Fatalf("apply wrote %v:\n%s", names, trigLines(e))
	}
	d, err := s.ReadDialogue(names[0])
	if err != nil || len(d.Nodes) != 1 || len(d.Nodes[0].Replies) != 2 || d.Nodes[0].Replies[1].Text["en"] != "Bye" {
		t.Fatalf("the written dialogue %+v (%v)", d, err)
	}
}

func TestModPageToolTurnsTheModWindowPage(t *testing.T) {
	e, _, _, tool, must := millDialogueMod(t)
	report := commandReport(t, must("open", map[string]any{"at": "mod/dialogues"}))
	if lines := trigLines(e); !strings.Contains(lines, "no dialogues yet") {
		t.Fatalf("the empty Dialogues page:\n%s", lines)
	}
	// The page draws each dialogue's name and summary, whatever the field's
	// own lines are.
	buildMill(t, e)
	dlgApply(t, e)
	dlgCancel(t, e)
	if err := e.NewDialogue(); err != nil {
		t.Fatal(err)
	}
	dlgType(t, e, "d.file", "second")
	dlgType(t, e, ui.DialogueLineText, "Hello")
	dlgApply(t, e)
	dlgCancel(t, e)
	must("open", map[string]any{"at": "mod/dialogues"})
	lines := e.PopupLines()
	for _, name := range []string{"dialogue: ", "second: "} {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, name) && strings.Contains(l, "node") }) {
			t.Fatalf("the Dialogues page lists no %q line:\n%s", name, trigLines(e))
		}
	}
	if report["mod_page"] != "dialogues" || !slices.Contains(asJSON(t, report["mod_pages"]).([]any), any("missions")) {
		t.Fatalf("open of a page answers %v", report)
	}
	windowField(t, report, ui.DialogueNewKey)
	if msg := toolError(t, tool("open", map[string]any{"at": "mod/nowhere"})); !strings.Contains(msg, "missions") {
		t.Fatalf("the refusal %q does not list the pages", msg)
	}
}

// openReplyDraft is the mill mod's new dialogue fresh in its window, a valid
// draft that is not yet written: a line and its reply.
func openReplyDraft(t *testing.T, e *ui.MapEditor) {
	t.Helper()
	if err := e.NewDialogue(); err != nil || !e.DialogueOpen() {
		t.Fatalf("New dialogue showed no window: %v", err)
	}
	dlgType(t, e, "d.file", "fresh")
	dlgType(t, e, ui.DialogueLineText, "Hello")
	dlgChoose(t, e, "d.after", "Reply choice")
	dlgType(t, e, "d.rt", "Hi")
	if got := e.DialogueText("d.file"); got != "fresh" {
		t.Fatalf("the name field holds %q:\n%s", got, trigLines(e))
	}
}

// pressEnterInDropdown opens the drop-down of field key and presses Enter.
func pressEnterInDropdown(t *testing.T, e *ui.MapEditor, key string) {
	t.Helper()
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: dlgField(t, e, key)})
	trigClick(t, e, r, ok, key)
	if len(e.DropdownChoices()) == 0 {
		t.Fatalf("%s opened no drop-down", key)
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
}

func TestEnterInADialogueDropdownOnlyClosesIt(t *testing.T) {
	_, e, _ := millMod(t, "", 1920, 1080)
	s := formHost(e)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	openReplyDraft(t, e)
	pressEnterInDropdown(t, e, "d.after")
	if len(e.DropdownChoices()) != 0 {
		t.Fatal("Enter left the drop-down open")
	}
	if !e.DialogueOpen() || e.DialogueField("d.file") < 0 {
		t.Fatalf("Enter closed the window or its name field:\n%s", trigLines(e))
	}
	if got := s.DialogueNames(); len(got) != 0 {
		t.Fatalf("Enter in a drop-down wrote %v", got)
	}
}

func TestCancelDiscardsADialogueDraft(t *testing.T) {
	_, e, _ := millMod(t, "", 1920, 1080)
	s := formHost(e)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	openReplyDraft(t, e)
	dlgApply(t, e)
	names := s.DialogueNames()
	if len(names) != 1 {
		t.Fatalf("Apply wrote %v: %s\n%s", names, e.ObjectNote(), trigLines(e))
	}
	dlgType(t, e, "d.rt", "Draft")
	pressEnterInDropdown(t, e, "d.after")
	dlgCancel(t, e)
	if err := e.OpenDialogue(names[0]); err != nil || !e.DialogueOpen() {
		t.Fatalf("the dialogue does not open again: %v", err)
	}
	if got := e.DialogueText("d.rt"); got != "Hi" {
		t.Fatalf("the reopened window shows %q, the stored reply is Hi", got)
	}
	if d, err := s.ReadDialogue(names[0]); err != nil || d.Nodes[0].Replies[0].Text["en"] != "Hi" {
		t.Fatalf("the stored dialogue %+v (%v)", d, err)
	}
}

func TestMissionKeyIsAFieldWithTheReadersCheck(t *testing.T) {
	f, e, own := millMod(t, "", 1920, 1080)
	tool, must := editorMCP(t, e)
	must("open", map[string]any{"at": "mod/missions"})
	if msg := toolError(t, tool("set", map[string]any{"at": "popup", "fields": map[string]any{"key": "9ford"}})); !strings.Contains(msg, "a-z") {
		t.Fatalf("a key that starts with a digit is refused with %q", msg)
	}
	report := commandReport(t, must("set", map[string]any{"at": "popup", "fields": map[string]any{"key": "ford"}, "verbose": true}))
	if k := windowField(t, report, "key"); k["value"] != "ford" || k["kind"] != "text" {
		t.Fatalf("the key field reads %v", k)
	}
	_ = e.Key("escape")
	saveMod(t, e)
	d := reopened(t, f, own)
	if len(d.Missions) != 1 || d.Missions[0].Key != "ford" || d.Missions[0].Number != 21 {
		t.Fatalf("the saved rows %+v", d.Missions)
	}
}
