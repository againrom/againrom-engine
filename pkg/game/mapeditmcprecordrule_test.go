package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/editormcp"
	"againrom/pkg/ui"
)

// ruleRefs is what a select_records answer lists, as references, and its
// count.
func ruleRefs(t *testing.T, r editormcp.Result) ([]ui.RecordRef, int) {
	t.Helper()
	var out struct {
		Count   int
		Records []ui.RecordRef
	}
	if r.IsError || len(r.Content) == 0 || json.Unmarshal([]byte(r.Content[0].Text), &out) != nil {
		t.Fatalf("select_records answers %+v", r)
	}
	return out.Records, out.Count
}

// recordRead is a record as the record tool reads it.
func recordRead(t *testing.T, must func(string, any) editormcp.Result, ref ui.RecordRef) (ui.InspectionRecord, map[string]string) {
	t.Helper()
	var out struct {
		Record ui.InspectionRecord
		Fields []struct{ Key, Value string }
	}
	if err := json.Unmarshal([]byte(must("read", map[string]any{"at": fmt.Sprintf("%s/%v", ref.Kind, ref.Index)}).Content[0].Text), &out); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, f := range out.Fields {
		values[f.Key] = f.Value
	}
	return out.Record, values
}

// groupRuleMap is groupMap's map of two players in an editor with an MCP
// client, and its bytes.
func groupRuleMap(t *testing.T, overlay ...image.Point) (*ui.MapEditor, func() []byte, func(string, any) editormcp.Result, func(string, any) editormcp.Result) {
	t.Helper()
	e := groupEditor(t, groupMap(t, 2, overlay...))
	tool, must := editorMCP(t, e)
	return e, modelBytes(e), tool, must
}

// select_records picks exactly the records the window's own reads show for
// each term: the owner and group record reads, the cell range records
// reads, the search field's hits for a name, a field's value, and their
// conjunction.
func TestSelectRecordsPicksWhatTheWindowShows(t *testing.T) {
	e, current, _, must := groupRuleMap(t)
	before := bytes.Clone(current())
	var all []ui.RecordRef
	for _, r := range e.Document().Records {
		all = append(all, ui.RecordRef{Kind: r.Kind, Index: r.Index})
	}
	got, n := ruleRefs(t, must("find", map[string]any{"at": "records", "rule": map[string]any{}}))
	if n != len(all) || !slices.Equal(got, all) {
		t.Fatalf("the empty rule picks %v, the map holds %v", got, all)
	}
	// Each read-based term against the record read of every record.
	terms := []struct {
		rule map[string]any
		want func(ui.InspectionRecord, map[string]string) bool
	}{
		{map[string]any{"player": 1}, func(r ui.InspectionRecord, _ map[string]string) bool {
			return (r.Kind == ui.KindUnit || r.Kind == ui.KindStructure) && r.Player == 1
		}},
		{map[string]any{"group": 0}, func(r ui.InspectionRecord, _ map[string]string) bool { return r.Kind == ui.KindUnit && r.Group == 0 }},
		{map[string]any{"kinds": []string{"Unit"}, "fields": map[string]any{"owner": 2}}, func(r ui.InspectionRecord, f map[string]string) bool {
			return r.Kind == ui.KindUnit && f["owner"] == "2"
		}},
		{map[string]any{"fields": map[string]any{"owner": "1: Self", "group": 0}}, func(r ui.InspectionRecord, f map[string]string) bool {
			return f["owner"] == "1" && f["group"] == "0"
		}},
		{map[string]any{"kinds": []string{"Unit", "Structure"}, "player": 1}, func(r ui.InspectionRecord, _ map[string]string) bool {
			return (r.Kind == ui.KindUnit || r.Kind == ui.KindStructure) && r.Player == 1
		}},
	}
	for _, term := range terms {
		var want []ui.RecordRef
		for _, ref := range all {
			if r, f := recordRead(t, must, ref); term.want(r, f) {
				want = append(want, ref)
			}
		}
		if got, n := ruleRefs(t, must("find", map[string]any{"at": "records", "rule": term.rule})); len(want) == 0 || n != len(want) || !slices.Equal(got, want) {
			t.Errorf("rule %v picks %v, the record reads show %v", term.rule, got, want)
		}
	}
	// An area beside the rule is the rule's area term.
	want, _ := ruleRefs(t, must("find", map[string]any{"at": "records", "area": []int{11, 11, 14, 13}}))
	if got, _ := ruleRefs(t, must("find", map[string]any{"at": "records", "rule": map[string]any{"area": []int{11, 11, 14, 13}}})); len(want) != 2 || !slices.Equal(got, want) {
		t.Errorf("the rule's area picks %v, the area %v", got, want)
	}
	// The name term against the search field's record hits.
	var hits struct {
		Hits []struct{ Record string }
	}
	if err := json.Unmarshal([]byte(must("find", map[string]any{"at": "map", "text": "LOOT"}).Content[0].Text), &hits); err != nil {
		t.Fatal(err)
	}
	var found, picked []string
	for _, h := range hits.Hits {
		if h.Record != "" {
			found = append(found, h.Record)
		}
	}
	got, _ = ruleRefs(t, must("find", map[string]any{"at": "records", "rule": map[string]any{"name": "LOOT"}}))
	for _, r := range got {
		picked = append(picked, fmt.Sprintf("%s/%d", r.Kind, r.Index))
	}
	if len(found) != 1 || !slices.Equal(picked, found) {
		t.Errorf("the name picks %v, search finds %v", picked, found)
	}
	if !bytes.Equal(before, current()) || e.Document().Edits.CanUndo() {
		t.Fatal("select_records changed the map")
	}
}

// apply_to_records sets a field on every record a rule picks as one undo
// step: the bytes are those of set_fields on each record in turn, one undo
// takes them all back, and the saved map reads back the value.
func TestApplyToRecordsSetsAFieldOnAllAsOneUndoStep(t *testing.T) {
	_, perRecord, _, one := groupRuleMap(t)
	for _, i := range []int{0, 1} {
		one("set", map[string]any{"at": fmt.Sprintf("Unit/%v", i), "fields": []any{map[string]any{"key": "group", "value": 7}}})
	}
	want := bytes.Clone(perRecord())

	e, current, _, must := groupRuleMap(t)
	before := bytes.Clone(current())
	r := commandReport(t, must("set", map[string]any{"at": "records", "rule": map[string]any{"kinds": []string{"Unit"}}, "fields": []any{map[string]any{"key": "group", "value": 7}}}))
	if r["changed"] != true || r["count"] != float64(2) || r["can_undo"] != true {
		t.Fatalf("apply_to_records reports %v", r)
	}
	if !bytes.Equal(current(), want) {
		t.Fatal("the bulk set differs from set_fields on each record")
	}
	path := filepath.Join(t.TempDir(), "grouped.alm")
	// The fixture's map holds a report error; Enter saves it, as in the window.
	must("save_as", map[string]any{"path": path})
	must("key", map[string]any{"name": "enter"})
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	again := groupEditor(t, saved)
	_, read := editorMCP(t, again)
	for _, i := range []int{0, 1} {
		if _, f := recordRead(t, read, ui.RecordRef{Kind: ui.KindUnit, Index: i}); f["group"] != "7" {
			t.Fatalf("the saved unit %d reads group %q", i, f["group"])
		}
	}
	if got, n := ruleRefs(t, read("find", map[string]any{"at": "records", "rule": map[string]any{"group": 7}})); n != 2 || got[0].Index != 0 || got[1].Index != 1 {
		t.Fatalf("the saved map's group 7 holds %v", got)
	}
	undoneOnce(t, must, current, before, "the bulk set")
	if e.Document().Edits.CanUndo() {
		t.Fatal("the bulk set took more than one undo step")
	}
}

// One refusing record refuses the whole call with the per-record command's
// own words, and nothing is written: a field the structure lacks, and a move
// of unit 0 into the border ring.
func TestApplyToRecordsRefusesWholeOnOneRefusal(t *testing.T) {
	e, current, tool, must := groupRuleMap(t)
	set := refusedCall(t, tool, current, "set", map[string]any{"at": "records", "rule": map[string]any{"kinds": []string{"Unit", "Structure"}}, "fields": []any{map[string]any{"key": "group", "value": 7}}})
	own := toolError(t, tool("set", map[string]any{"at": "Structure/0", "fields": map[string]any{"group": 7}}))
	if !strings.Contains(set, "1 of 3 records refuse") || !strings.Contains(set, "Structure 0: "+own) {
		t.Fatalf("the set is refused with %q; set_field says %q", set, own)
	}
	move := refusedCall(t, tool, current, "move", map[string]any{"at": "records", "rule": map[string]any{"kinds": []string{"Unit", "Sack", "Structure"}}, "by": []int{-5, 0}})
	own = refusedCall(t, tool, current, "move", map[string]any{"at": "Unit/0", "x": 7, "y": 12})
	if !strings.Contains(move, "1 of 4 records refuse") || !strings.Contains(move, "Unit 0: "+own) {
		t.Fatalf("the move is refused with %q; move_record says %q", move, own)
	}
	if e.Document().Edits.CanUndo() {
		t.Fatal("a refused call left an undo step")
	}
	// Control: without unit 0 the same move is taken.
	must("move", map[string]any{"at": "records", "records": refArgs(ui.RecordRef{Kind: "Unit", Index: 1}, ui.RecordRef{Kind: "Sack", Index: 0}), "by": []int{-5, 0}})
	if !e.Document().Edits.CanUndo() {
		t.Fatal("the control move was not taken")
	}
}

// A bulk move and a bulk delete write the bytes move_record and
// delete_record write on each record in the order the result lists, each as
// one undo step.
func TestApplyToRecordsMoveAndDeleteMatchThePerRecordCommand(t *testing.T) {
	type applied struct {
		Applied []struct {
			Kind  ui.RecordKind
			Index int
			To    []int
		}
	}
	for _, c := range []struct {
		name string
		args map[string]any
	}{
		{"move", map[string]any{"at": "records", "rule": map[string]any{"area": []int{8, 8, 31, 31}, "kinds": []string{"Unit", "Sack", "Structure"}}, "by": []int{2, 1}}},
		{"remove", map[string]any{"at": "records", "rule": map[string]any{"kinds": []string{"Unit", "Sack", "Structure"}}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, current, _, must := groupRuleMap(t)
			before := bytes.Clone(current())
			var a applied
			if err := json.Unmarshal([]byte(must(c.name, c.args).Content[0].Text), &a); err != nil || len(a.Applied) != 4 {
				t.Fatalf("apply_to_records lists %+v: %v", a, err)
			}
			got := bytes.Clone(current())
			undoneOnce(t, must, current, before, "the bulk "+c.name)

			_, perRecord, _, one := groupRuleMap(t)
			for _, r := range a.Applied {
				if c.name == "move" {
					one("move", map[string]any{"at": fmt.Sprintf("%s/%v", r.Kind, r.Index), "x": r.To[0], "y": r.To[1]})
				} else {
					one("remove", map[string]any{"at": fmt.Sprintf("%s/%v", r.Kind, r.Index)})
				}
			}
			if bytes.Equal(got, before) || !bytes.Equal(got, perRecord()) {
				t.Fatalf("the bulk %s differs from the per-record command in the listed order", c.name)
			}
		})
	}
}

// A dry call answers what each record would change, refusals included, and
// changes nothing.
func TestApplyToRecordsDryRunChangesNothing(t *testing.T) {
	e, current, _, must := groupRuleMap(t)
	before := bytes.Clone(current())
	var out struct {
		Changed bool
		Dry     bool
		Refused int
		Applied []struct {
			Kind    ui.RecordKind
			Index   int
			Fields  []struct{ Key, From, To string }
			Refused string
		}
	}
	text := must("set", map[string]any{"at": "records", "rule": map[string]any{"kinds": []string{"Unit"}}, "dry": true, "fields": []any{map[string]any{"key": "group", "value": 7}}}).Content[0].Text
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	if out.Changed || !out.Dry || out.Refused != 0 || len(out.Applied) != 2 || len(out.Applied[1].Fields) != 1 ||
		out.Applied[1].Fields[0] != (struct{ Key, From, To string }{"group", "0", "7"}) {
		t.Fatalf("the dry set answers %s", text)
	}
	text = must("move", map[string]any{"at": "records", "rule": map[string]any{"kinds": []string{"Unit"}}, "dry": true, "by": []int{-5, 0}}).Content[0].Text
	out.Applied = nil
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	if out.Changed || out.Refused != 1 || len(out.Applied) != 2 || out.Applied[0].Index != 0 || out.Applied[0].Refused == "" || out.Applied[1].Refused != "" {
		t.Fatalf("the dry move answers %s", text)
	}
	if !bytes.Equal(before, current()) || e.Document().Edits.CanUndo() || e.Dirty() {
		t.Fatal("a dry call changed the map or its history")
	}
}
