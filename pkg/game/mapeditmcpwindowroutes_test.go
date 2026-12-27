package game

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/editormcp"
	"againrom/pkg/herokind"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// refusedCall fails the test unless the call named is refused and leaves
// bytes as they were.
func refusedCall(t *testing.T, tool func(string, any) editormcp.Result, bytesOf func() []byte, name string, args map[string]any) string {
	t.Helper()
	before := bytes.Clone(bytesOf())
	text := toolError(t, tool(name, args))
	if !bytes.Equal(before, bytesOf()) {
		t.Fatalf("the refused %s %v changed the map: %s", name, args, text)
	}
	return text
}

// undoneOnce fails the test unless one typed undo brings bytesOf back to
// before.
func undoneOnce(t *testing.T, must func(string, any) editormcp.Result, bytesOf func() []byte, before []byte, what string) {
	t.Helper()
	must("undo", map[string]any{})
	if !bytes.Equal(before, bytesOf()) {
		t.Fatalf("one undo did not take %s back", what)
	}
}

func modelBytes(e *ui.MapEditor) func() []byte {
	return func() []byte { return formHost(e).model.Bytes() }
}

// add_record with an area adds the traps the trap area tool's drag adds over
// the same cells, as one undo step.
func TestAddRecordToolAddsTheTrapAreaTheDragAdds(t *testing.T) {
	box := image.Rect(10, 10, 13, 12)
	window := cellSpellFixtureWithPower(t, 40)
	window.Layout(1920, 1080)
	palettePress(t, window, ui.ControlQuery{Role: ui.ControlBar, Key: "cellspells"})
	palettePress(t, window, ui.ControlQuery{Role: ui.ControlListRow, N: 0})
	if err := window.Key("traparea"); err != nil {
		t.Fatal(err)
	}
	dragCell(window, box.Min, box.Max.Sub(image.Pt(1, 1)))
	want := formHost(window).model.Bytes()

	e := cellSpellFixtureWithPower(t, 40)
	current := modelBytes(e)
	before := bytes.Clone(current())
	if bytes.Equal(before, want) {
		t.Fatal("the drag added nothing")
	}
	tool, must := editorMCP(t, e)
	area := []int{box.Min.X, box.Min.Y, box.Max.X - 1, box.Max.Y - 1}
	text := refusedCall(t, tool, current, "add", map[string]any{"at": "Enchantment", "area": []int{0, 0, 2, 1}, "values": map[string]any{"spell": 13, "power": 40}})
	if !strings.Contains(text, words.For("").Text("editor.err.traparea")) {
		t.Fatalf("an area over cell 0,0 is refused with %q", text)
	}
	refusedCall(t, tool, current, "add", map[string]any{"at": "Unit", "area": area})
	refusedCall(t, tool, current, "add", map[string]any{"at": "Enchantment", "area": area, "values": map[string]any{"spell": 13, "link": 1}})
	must("add", map[string]any{"at": "Enchantment", "area": area, "values": map[string]any{"spell": 13, "power": 40}})
	if !bytes.Equal(want, current()) {
		t.Fatal("add_record with an area differs from the trap area drag")
	}
	undoneOnce(t, must, current, before, "the trap area")
}

// add_global adds the global the wizard's New global adds, through the
// Globals page's adder, as one undo step; a map outside a mod is refused.
func TestAddGlobalToolAddsTheGlobalTheWizardAdds(t *testing.T) {
	_, e, _ := millMod(t, "")
	s := formHost(e)
	tool, must := editorMCP(t, e)
	report := commandReport(t, must("add", map[string]any{"at": "globals"}))
	held := heldGlobals(t, s)
	if len(held) != 1 || report["global"] != float64(held[0].ID) || report["name"] != held[0].Name || held[0].Name != "global1" {
		t.Fatalf("add_global answers %v, the mod holds %+v", report, held)
	}
	must("undo", map[string]any{})
	if held := heldGlobals(t, s); len(held) != 0 {
		t.Fatalf("one undo left %+v", held)
	}

	loose, _ := kindsEditor(t, oneTriggerMap(t), "")
	tool, _ = editorMCP(t, loose)
	refusedCall(t, tool, modelBytes(loose), "add", map[string]any{"at": "globals"})
}

// set_texts_inside turns the switch as the File menu's row does; an original
// map is refused unless extend extends it as one undo step.
func TestSetTextsInsideToolTurnsTheSwitchAsTheFileMenuDoes(t *testing.T) {
	_, twin, _ := millMod(t, "")
	if _, err := formHost(twin).ExtendScript(); err != nil {
		t.Fatal(err)
	}
	if err := formHost(twin).SetTextsInside(true); err != nil {
		t.Fatal(err)
	}
	want := formHost(twin).model.Bytes()

	_, e, _ := millMod(t, "")
	current := modelBytes(e)
	before := bytes.Clone(current())
	tool, must := editorMCP(t, e)
	text := refusedCall(t, tool, current, "set", map[string]any{"at": "texts", "on": true})
	if !strings.Contains(text, words.For("").Text("editor.scriptform.title")) || formHost(e).TextsInside() {
		t.Fatalf("the switch on an original map: %q", text)
	}
	report := commandReport(t, must("set", map[string]any{"at": "texts", "on": true, "extend": true}))
	if report["texts_inside"] != true || !formHost(e).TextsInside() || !bytes.Equal(want, current()) {
		t.Fatalf("extend and switch on: %v", report)
	}
	if r := commandReport(t, must("set", map[string]any{"at": "texts", "on": false})); r["texts_inside"] != false || formHost(e).TextsInside() || !bytes.Equal(want, current()) {
		t.Fatalf("switch off: %v", r)
	}
	undoneOnce(t, must, current, before, "the extension")
}

// fold_script moves the triggers as the script form question's buttons do,
// each move one undo step; a move the map's form does not take is refused.
func TestFoldScriptToolMovesTheTriggersAsTheQuestionDoes(t *testing.T) {
	_, twin, _ := millMod(t, "")
	if _, err := formHost(twin).ExtendScript(); err != nil {
		t.Fatal(err)
	}
	extended := formHost(twin).model.Bytes()
	if _, err := formHost(twin).FoldScript(); err != nil {
		t.Fatal(err)
	}
	folded := formHost(twin).model.Bytes()

	_, e, _ := millMod(t, "")
	current := modelBytes(e)
	original := bytes.Clone(current())
	tool, must := editorMCP(t, e)
	refusedCall(t, tool, current, "set", map[string]any{"at": "script"})
	must("set", map[string]any{"at": "script", "extend": true})
	if !bytes.Equal(extended, current()) {
		t.Fatal("fold_script extend differs from the question's Extend")
	}
	refusedCall(t, tool, current, "set", map[string]any{"at": "script", "extend": true})
	must("set", map[string]any{"at": "script"})
	if !bytes.Equal(folded, current()) {
		t.Fatal("fold_script differs from the question's Fold")
	}
	undoneOnce(t, must, current, extended, "the fold")
	undoneOnce(t, must, current, original, "the extension")
}

// paste_into_map pastes into another open map as its host pastes the same
// copy, as one undo step of that map.
func TestPasteIntoMapToolPastesIntoAnotherOpenMap(t *testing.T) {
	_, e := workspaceFixture(t)
	e.SetWords(words.For(""))
	e.Layout(1280, 800)
	openMapsMod(t, e, 2)
	if err := workspaceField(e, "package", 9, "2"); err != nil {
		t.Fatal(err)
	}
	if e.OpenMapCount() != 2 || e.ShownMap() != 1 {
		t.Fatalf("open maps %d, shown %d", e.OpenMapCount(), e.ShownMap())
	}
	for len(e.OpenWindows()) > 0 {
		if err := e.Key("escape"); err != nil {
			t.Fatal(err)
		}
	}
	tool, must := editorMCP(t, e)
	must("paint", map[string]any{"plane": "height", "cells": [][]int{{12, 12}}, "radius": 1, "value": 90, "set": true, "flat": true})
	source := formHost(e)
	e.ShowOpenMap(0)
	target := formHost(e)
	before := bytes.Clone(target.model.Bytes())
	e.ShowOpenMap(1)
	both := func() []byte { return append(bytes.Clone(source.model.Bytes()), target.model.Bytes()...) }
	area := []int{11, 11, 13, 13}
	refusedCall(t, tool, both, "copy", map[string]any{"at": "records", "area": area, "x": 20, "y": 20, "to": 1})
	refusedCall(t, tool, both, "copy", map[string]any{"at": "records", "area": area, "x": 400, "y": 20, "to": 0})
	if e.ShownMap() != 1 {
		t.Fatal("a refused paste changed the map shown")
	}
	report := commandReport(t, must("copy", map[string]any{"at": "records", "area": area, "x": 20, "y": 20, "to": 0}))
	pasted := bytes.Clone(target.model.Bytes())
	if e.ShownMap() != 0 || formHost(e) != target || bytes.Equal(before, pasted) || report["map"] != float64(0) || report["cells_total"] == float64(0) {
		t.Fatalf("paste_into_map: shown %d, report %v", e.ShownMap(), report)
	}
	undoneOnce(t, must, func() []byte { return target.model.Bytes() }, before, "the paste")
	clip, _, err := source.CopyArea(nil, image.Rect(11, 11, 14, 14))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.PasteRecords(clip, image.Pt(20, 20)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pasted, target.model.Bytes()) {
		t.Fatal("paste_into_map differs from the host's paste of the same copy")
	}
}

// bridgeEditor is the forest fixture with the bridge structure class.
func bridgeEditor(t *testing.T) *ui.MapEditor {
	t.Helper()
	e, x := forestEditor(t, forestMap(t))
	c := &terrain.StructureClass{ID: 33, VariableSize: true, VariableLayout: terrain.VariableStructureVerticalNinePatch}
	for i := 0; i < 9; i++ {
		c.Frames = append(c.Frames, structurePreviewFrame(color.RGBA{R: uint8(20*i + 40), G: 80, A: 255}))
	}
	x.structures.Classes[33] = c
	return e
}

// paint with plane bridge lays and takes away bridges as the Bridge brush's
// drag does with each button, each stroke one undo step.
func TestPaintToolLaysABridgeAsTheBridgeDragDoes(t *testing.T) {
	window := bridgeEditor(t)
	button, ok := window.FindControl(ui.ControlQuery{Role: ui.ControlToolbar, Key: "brush.bridge"})
	d := &forestDriver{t: t, e: window, c: &editorClicker{t: t}}
	d.c.click(window, button, ok, "Bridge")
	for range 20 {
		d.key("radiusdown")
	}
	d.stroke(false, image.Pt(20, 26), image.Pt(26, 26))
	laid := d.bytes()
	d.stroke(true, image.Pt(23, 26))
	cut := d.bytes()

	e := bridgeEditor(t)
	current := func() []byte { return e.Document().SourceBytes }
	before := bytes.Clone(current())
	tool, must := editorMCP(t, e)
	line := [][]int{{20, 26}, {21, 26}, {22, 26}, {23, 26}, {24, 26}, {25, 26}, {26, 26}}
	refusedCall(t, tool, current, "paint", map[string]any{"plane": "bridge", "cells": line, "value": 2})
	refusedCall(t, tool, current, "paint", map[string]any{"plane": "bridge", "cells": line, "value": 1, "shape": "square"})
	must("paint", map[string]any{"plane": "bridge", "cells": line, "value": 1})
	if !bytes.Equal(laid, current()) {
		t.Fatal("the bridge stroke differs from the Bridge drag")
	}
	must("paint", map[string]any{"plane": "bridge", "cells": [][]int{{23, 26}}, "value": 0})
	if !bytes.Equal(cut, current()) {
		t.Fatal("the bridge erase differs from the right-button drag")
	}
	undoneOnce(t, must, current, laid, "the erase")
	undoneOnce(t, must, current, before, "the bridge")
}

// write_trigger takes a dialogue file's name and a global's name as text,
// each write one undo step; a name the wizard would not take is refused.
func TestWriteTriggerToolTakesADialogueNameAndAGlobalName(t *testing.T) {
	e, s, _, tool, must := millDialogueMod(t)
	current := modelBytes(e)
	must("set", map[string]any{"at": "dialogues/talk", "nodes": talkNodes})
	must("add", map[string]any{"at": "globals"})
	before := bytes.Clone(current())
	text := refusedCall(t, tool, current, "add", map[string]any{"at": "Trigger", "name": "Talk", "actions": []map[string]any{{"item": "a.dialog", "params": []any{1, "Bad Name"}}}})
	if !strings.Contains(text, words.For("").Text("editor.dialogue.err.name")) {
		t.Fatalf("a bad dialogue name is refused with %q", text)
	}
	refusedCall(t, tool, current, "add", map[string]any{"at": "Trigger", "name": "Pay", "actions": []map[string]any{{"item": "a.setglobal", "params": []any{"nosuch", 5}}}})
	refusedCall(t, tool, current, "add", map[string]any{"at": "Trigger", "name": "Pay", "actions": []map[string]any{{"item": "a.setglobal", "params": []any{"global1", "five"}}}})

	must("add", map[string]any{"at": "Trigger", "name": "Talk", "actions": []map[string]any{{"item": "a.dialog", "params": []any{1, "talk"}}}})
	users := readStartedBy(t, must, "talk")
	if len(users) != 1 || len(s.DialogueUsers("talk")) != 1 || !strings.Contains(string(asJSONBytes(t, users)), "Talk") {
		t.Fatalf("the trigger written with a dialogue name starts %v", users)
	}
	undoneOnce(t, must, current, before, "the dialogue trigger")

	must("add", map[string]any{"at": "Trigger", "name": "Pay", "actions": []map[string]any{{"item": "a.setglobal", "params": []any{"global1", 5}}}})
	named := bytes.Clone(current())
	undoneOnce(t, must, current, before, "the global trigger")
	must("add", map[string]any{"at": "Trigger", "name": "Pay", "actions": []map[string]any{{"item": "a.setglobal", "params": []any{1, 5}}}})
	if !bytes.Equal(named, current()) {
		t.Fatal("the global named writes another trigger than its number")
	}
}

func asJSONBytes(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// search answers the hits the search field lists for the same text, each
// with the record or group choosing it selects.
func TestSearchToolReadsTheSearchFieldsHits(t *testing.T) {
	_, e, _ := millMod(t, "")
	_ = e.Key("escape") // the search field is the map's
	if err := e.Key("search"); err != nil {
		t.Fatal(err)
	}
	e.TextInput("unit")
	want := e.SearchLines()
	_ = e.Key("escape")
	if len(want) == 0 {
		t.Fatal("the search field finds nothing")
	}
	tool, must := editorMCP(t, e)
	var got struct {
		Hits []struct {
			Label  string
			Record string
		}
	}
	if err := json.Unmarshal([]byte(must("find", map[string]any{"at": "map", "text": "unit"}).Content[0].Text), &got); err != nil {
		t.Fatal(err)
	}
	var labels []string
	records := 0
	for _, h := range got.Hits {
		labels = append(labels, h.Label)
		if h.Record != "" {
			records++
		}
	}
	if !reflect.DeepEqual(labels, want) || records == 0 {
		t.Fatalf("search answers %q (%d records), the field lists %q", labels, records, want)
	}
	refusedCall(t, tool, modelBytes(e), "find", map[string]any{"at": "map"})
}

// test_play plays as the party window's Start does, with the choice it opens
// with or the one party names; the map and its history stay.
func TestTestPlayToolPlaysThePartyTheWindowWouldStart(t *testing.T) {
	f, e, s := partyFixture(t)
	if err := e.Key("testplay"); err != nil || !e.TestPartyOpen() {
		t.Fatalf("F5 did not ask: %v", err)
	}
	_ = e.Key("enter")
	if len(f.started) != 1 {
		t.Fatalf("the window started %d", len(f.started))
	}
	windowArgs := f.started[0]
	windowMod := loadWorkspaceMod(t, f.root, testModFolder(f))

	current := modelBytes(e)
	before := bytes.Clone(current())
	tool, must := editorMCP(t, e)
	report := commandReport(t, must("test_play", map[string]any{}))
	if len(f.started) != 2 || report["played"] != true || !reflect.DeepEqual(windowArgs[1:], f.started[1][1:]) ||
		!reflect.DeepEqual(loadWorkspaceMod(t, f.root, testModFolder(f)).Party, windowMod.Party) {
		t.Fatalf("test_play started %q, the window %q", f.started, windowArgs)
	}
	refusedCall(t, tool, current, "test_play", map[string]any{"party": []map[string]any{{"card": "nobody"}}})
	refusedCall(t, tool, current, "test_play", map[string]any{"party": []map[string]any{{"card": "npc23", "rows": []string{"spells"}}}})
	if len(f.started) != 2 {
		t.Fatal("a refused test_play started the game")
	}
	must("test_play", map[string]any{"hero": herokind.FemaleMage.Index(), "party": []map[string]any{{"card": "hero", "rows": []string{"skills", "spells"}}, {"card": "npc22", "rows": []string{"spells"}}}})
	played := loadWorkspaceMod(t, f.root, testModFolder(f))
	if hero, _ := startedFlag(f, "hero"); hero != herokind.FemaleMage.Word() {
		t.Fatalf("test_play with hero 3 starts %q", f.started)
	}
	if _, err := s.TestPlayParty(herokind.FemaleMage.Index(), []ui.TestPlayMember{tpm(true, true, true, false), tpm(true, false, true, false), {}, {}, {}, {}}); err != nil {
		t.Fatal(err)
	}
	if want := loadWorkspaceMod(t, f.root, testModFolder(f)); !reflect.DeepEqual(played.Party, want.Party) || played.Class != want.Class || played.Sex != want.Sex {
		t.Fatalf("test_play wrote %+v, the window's Start %+v", played.Party, want.Party)
	}
	if !bytes.Equal(before, current()) || e.Document().Edits.CanUndo() {
		t.Fatal("test play changed the map or its history")
	}
}
