package game

import (
	"bytes"
	"reflect"
	"testing"

	"againrom/pkg/editormcp"
	"againrom/pkg/ui"
)

// textsMill is the mill mod with the dialogue talk (talkNodes), a message
// page "Will you help the mill?" and the mission's title in both languages,
// every window closed.
func textsMill(t *testing.T) (*ui.MapEditor, *mapInspectionEdits, func(string, any) editormcp.Result, func(string, any) editormcp.Result) {
	t.Helper()
	e, s, _, tool, must := millDialogueMod(t)
	must("write_dialogue", map[string]any{"name": "talk", "nodes": talkNodes})
	must("add_record", map[string]any{"kind": "Message", "parts": []any{map[string]any{"body": "Will you help the mill?"}}})
	// The Missions page's title field of the chosen row, in each language.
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
	_, s, _, must := textsMill(t)
	before := textsState(t, s)
	report := commandReport(t, must("replace_text", map[string]any{"find": "help", "replace": "aid", "dry": true}))
	want := [][4]any{
		{"message 1 part 0", nil, "Will you help the mill?", "Will you aid the mill?"},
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

func TestReplaceTextOverTheMapAndTheStringsTakesTwoUndoSteps(t *testing.T) {
	_, s, _, must := textsMill(t)
	before := textsState(t, s)
	report := commandReport(t, must("replace_text", map[string]any{"find": "mill", "replace": "tower"}))
	if report["steps"] != float64(2) {
		t.Fatalf("replace_text answers %v", report)
	}
	if parts := s.MessageParts(1); len(parts) != 1 || parts[0].Body != "Will you help the tower?" {
		t.Fatalf("message page 1 reads %+v", parts)
	}
	must("undo", map[string]any{})
	after := textsState(t, s)
	if !reflect.DeepEqual(after[2], before[2]) {
		t.Fatal("the first undo did not take the strings back")
	}
	if parts := s.MessageParts(1); len(parts) != 1 || parts[0].Body != "Will you help the tower?" {
		t.Fatalf("the first undo also took the page back: %+v", parts)
	}
	must("undo", map[string]any{})
	if after := textsState(t, s); !reflect.DeepEqual(after, before) {
		t.Fatal("two undos did not restore the map and the strings")
	}
	if parts := s.MessageParts(1); len(parts) != 1 || parts[0].Body != "Will you help the mill?" {
		t.Fatalf("two undos left the page %+v", parts)
	}
}
