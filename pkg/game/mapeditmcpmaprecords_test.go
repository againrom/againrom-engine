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

	"againrom/pkg/data"
	"againrom/pkg/editormcp"
	"againrom/pkg/ui"
)

// recordKindMaps opens, per game, a map that holds a record of each kind the
// game's Add window makes on it, the same bytes at every call.
func recordKindMaps(t *testing.T) map[string]func(t *testing.T) *ui.MapEditor {
	t.Helper()
	second, _ := secondCellRecordsMap()
	hosts := map[string]func(t *testing.T) *ui.MapEditor{
		"first": func(t *testing.T) *ui.MapEditor {
			x := overlapInspector()
			x.table.Names = data.ItemNames{0x0101: "first", 0x0202: "second"}
			return x.Editor()
		},
		"second": func(t *testing.T) *ui.MapEditor { return secondTestInspector(t).Editor() },
	}
	out := map[string]func(t *testing.T) *ui.MapEditor{}
	for game, host := range hosts {
		path := filepath.Join(t.TempDir(), game+".alm")
		open := func(t *testing.T) *ui.MapEditor {
			e := host(t)
			if err := e.Open(path); err != nil {
				t.Fatal(err)
			}
			e.Layout(1280, 800)
			return e
		}
		var e *ui.MapEditor
		if game == "second" {
			if err := os.WriteFile(path, second, 0o600); err != nil {
				t.Fatal(err)
			}
			e = open(t)
		} else {
			e = host(t)
		}
		_, must := editorMCP(t, e)
		if game == "first" {
			must("add", map[string]any{"at": "map", "width": 32, "height": 32})
			must("add", map[string]any{"at": "Unit", "x": 12, "y": 12, "values": map[string]any{"identity": 1}})
			must("add", map[string]any{"at": "Unit", "x": 14, "y": 12, "values": map[string]any{"identity": 1}})
			must("add", map[string]any{"at": "Structure", "x": 16, "y": 17, "values": map[string]any{"kind": 5}})
			must("add", map[string]any{"at": "Sack", "x": 20, "y": 20, "values": map[string]any{"item": []int{0x0101}}})
			must("add", map[string]any{"at": "Enchantment", "x": 21, "y": 21, "values": map[string]any{"spell": 13, "power": 40}})
			must("add", map[string]any{"at": "Player"})
		}
		for _, kind := range []string{"Action", "Condition", "Trigger"} {
			must("add", map[string]any{"at": kind})
		}
		if err := os.WriteFile(path, e.Document().SourceBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		out[game] = open
	}
	return out
}

// Every record of a map of each game reads as a form naming its verbs, and
// set, move, copy and remove write the bytes the window's own edit writes,
// each one undo step; a verb the form leaves out is one the edit refuses, and
// a verb it names is one the edit takes from some record of the kind.
func TestMapRecordCommandsWriteTheWindowsBytesInBothGames(t *testing.T) {
	offered, taken := map[ui.RecordKind]map[string]bool{}, map[ui.RecordKind]map[string]bool{}
	for game, open := range recordKindMaps(t) {
		t.Run(game, func(t *testing.T) {
			window, m := open(t), open(t)
			host := window.Document().Edits
			start := bytes.Clone(m.Document().SourceBytes)
			tool, must := editorMCP(t, m)
			done := map[ui.RecordKind]map[string]bool{}
			// same runs edit on the window's host and, when it wrote something,
			// the command; both go back by one undo.
			same := func(ref ui.RecordRef, verb string, listed bool, args map[string]any, edit func() (*ui.InspectionDocument, error)) bool {
				t.Helper()
				at := fmt.Sprintf("%s/%d", ref.Kind, ref.Index)
				doc, err := edit()
				if err != nil || doc == nil || bytes.Equal(doc.SourceBytes, start) {
					if err == nil && host.CanUndo() {
						if _, err := host.Undo(); err != nil {
							t.Fatal(err)
						}
					}
					return false
				}
				if !listed {
					t.Fatalf("%s takes %s, which its form leaves out", at, verb)
				}
				want := bytes.Clone(doc.SourceBytes)
				args["at"] = at
				if r := tool(verb, args); r.IsError {
					t.Fatalf("%s %v: %s", verb, args, r.Content[0].Text)
				}
				if !bytes.Equal(m.Document().SourceBytes, want) {
					t.Fatalf("%s %v wrote other bytes than the window", verb, args)
				}
				must("undo", map[string]any{})
				if back, err := host.Undo(); err != nil || !bytes.Equal(back.SourceBytes, start) || !bytes.Equal(m.Document().SourceBytes, start) || m.Document().Edits.CanUndo() {
					t.Fatalf("%s %v is not one undo step: %v", verb, args, err)
				}
				if done[ref.Kind] == nil {
					done[ref.Kind] = map[string]bool{}
				}
				done[ref.Kind][verb] = true
				return true
			}
			for _, r := range slices.Clone(m.Document().Records) {
				took := map[string]bool{}
				ref := ui.RecordRef{Kind: r.Kind, Index: r.Index}
				var form struct {
					Verbs   []string
					Fields  []map[string]any
					Schemas map[string]any
				}
				text := must("read", map[string]any{"at": fmt.Sprintf("%s/%d", r.Kind, r.Index), "verbose": true}).Content[0].Text
				if err := json.Unmarshal([]byte(text), &form); err != nil || len(form.Schemas) != len(form.Verbs) {
					t.Fatalf("%s %d reads %.300s: %v", r.Kind, r.Index, text, err)
				}
				tried := func(verb string, args map[string]any, edit func() (*ui.InspectionDocument, error)) bool {
					t.Helper()
					ok := same(ref, verb, slices.Contains(form.Verbs, verb), args, edit)
					took[verb] = took[verb] || ok
					return ok
				}
				has := func(verb string) bool { return slices.Contains(form.Verbs, verb) }
				if fields := host.Fields(r.Kind, r.Index); len(form.Fields) < len(fields) {
					t.Fatalf("%s %d reads %d of %d fields", r.Kind, r.Index, len(form.Fields), len(fields))
				} else {
					for _, f := range fields {
						values := []int64{f.Value + 1, f.Value - 1}
						for _, c := range f.Choices {
							values = append(values, c.Value)
						}
						if f.Text || f.ReadOnly || !slices.ContainsFunc(values, func(v int64) bool {
							return v != f.Value && tried("set", map[string]any{"fields": map[string]any{f.Key: v}}, func() (*ui.InspectionDocument, error) {
								return host.SetField(r.Kind, r.Index, f.Key, v)
							})
						}) {
							continue
						}
						break
					}
				}
				for verb, edit := range map[string]func(ui.RecordKind, int, image.Point) (*ui.InspectionDocument, error){"move": host.Move, "copy": host.Clone} {
					for _, c := range []image.Point{r.Cell.Add(image.Pt(1, 0)), {X: 18, Y: 11}, {X: 11, Y: 19}} {
						if tried(verb, map[string]any{"x": c.X, "y": c.Y}, func() (*ui.InspectionDocument, error) { return edit(r.Kind, r.Index, c) }) {
							break
						}
					}
				}
				tried("remove", map[string]any{}, func() (*ui.InspectionDocument, error) { return host.Delete(r.Kind, r.Index) })
				if r.Kind == ui.KindTrigger && has("copy") {
					// A trigger has no cell: its copy is the window's Duplicate.
					must("copy", map[string]any{"at": fmt.Sprintf("%s/%d", r.Kind, r.Index)})
					must("undo", map[string]any{})
					took["copy"] = true
				}
				if offered[ref.Kind] == nil {
					offered[ref.Kind], taken[ref.Kind] = map[string]bool{}, map[string]bool{}
				}
				for _, verb := range form.Verbs {
					offered[ref.Kind][verb] = true
					taken[ref.Kind][verb] = taken[ref.Kind][verb] || took[verb]
				}
			}
			takes := map[ui.RecordKind]string{ui.KindUnit: "set move copy remove", ui.KindStructure: "set move copy remove", ui.KindSack: "set move copy remove",
				ui.KindTrigger: "set remove", ui.KindAction: "remove", ui.KindCondition: "remove", ui.KindPlayer: "set", ui.KindEnchantment: "set move remove"}
			if game == "first" {
				takes[ui.KindAction], takes[ui.KindCondition], takes[ui.KindPlayer] = "set remove", "set remove", "set remove"
			}
			for kind, verbs := range takes {
				for _, verb := range strings.Fields(verbs) {
					if !done[kind][verb] {
						t.Errorf("no %s took %s: %v", kind, verb, done[kind])
					}
				}
			}
		})
	}
	for kind, verbs := range offered {
		for verb := range verbs {
			if verb != "read" && verb != "add" && !taken[kind][verb] {
				t.Errorf("%s offers %s, which no edit took", kind, verb)
			}
		}
	}
}

// A batch by rule or by explicit records is one undo step in both games; one
// record that refuses leaves the map and the history as they were.
func TestMapRecordBatchIsWholeOrNothingInBothGames(t *testing.T) {
	for game, open := range recordKindMaps(t) {
		t.Run(game, func(t *testing.T) {
			m := open(t)
			start := bytes.Clone(m.Document().SourceBytes)
			tool, must := editorMCP(t, m)
			refused := func(verb string, args map[string]any, want string) {
				t.Helper()
				r := tool(verb, args)
				if !r.IsError || !strings.Contains(r.Content[0].Text, want) || !bytes.Equal(m.Document().SourceBytes, start) || m.Document().Edits.CanUndo() {
					t.Fatalf("%s %v: %+v", verb, args, r)
				}
			}
			good := map[string]any{"kind": "Unit", "index": 0}
			refused("move", map[string]any{"at": "records", "records": []any{good, "Structure/0"}, "by": []int{-9, 0}}, "batch changed nothing")
			refused("remove", map[string]any{"at": "records", "records": []any{"Unit/0", "Player/0"}}, "")
			refused("set", map[string]any{"at": "Unit", "rule": map[string]any{}, "records": []any{"Unit/0"}, "fields": map[string]any{"group": 7}}, "either")
			refused("set", map[string]any{"at": "Unit", "records": []any{"Structure/0"}, "fields": map[string]any{"group": 7}}, "must be Unit")
			// A refused argument leaves the window's status line alone.
			said := m.Message()
			refused("set", map[string]any{"at": "zones/0", "fields": map[string]any{"x": 9}}, "move, remove")
			refused("set", map[string]any{"at": "goals/0"}, "target")
			refused("remove", map[string]any{"at": "mod/items/x"}, "takes set")
			if m.Message() != said {
				t.Fatalf("refused arguments left %q on the status line", m.Message())
			}
			// The records a copy answers are the ones a move and a remove take.
			copied := commandReport(t, must("copy", map[string]any{"at": "Unit", "records": []any{"Unit/0"}, "x": 20, "y": 14}))
			list, _ := copied["selected"].([]any)
			if len(list) != 1 || list[0] == "Unit/0" || !slices.Contains(copied["records"].([]any), list[0]) {
				t.Fatalf("copy names %v of %v", copied["selected"], copied["records"])
			}
			moved := commandReport(t, must("move", map[string]any{"at": "records", "records": list, "by": []int{0, 1}}))
			if row := moved["applied"].([]any)[0].(map[string]any); row["at"] != list[0] {
				t.Fatalf("move answers %v for %v", row, list)
			}
			must("remove", map[string]any{"at": "tabs/0/selection", "records": []any{"tabs/0/" + list[0].(string)}})
			for range 3 {
				must("undo", map[string]any{})
			}
			if !bytes.Equal(m.Document().SourceBytes, start) {
				t.Fatal("the undo of the copy, its move and its removal left the map changed")
			}
			var found struct {
				Count   int
				Records []struct{ At string }
			}
			if err := json.Unmarshal([]byte(must("find", map[string]any{"at": "Unit"}).Content[0].Text), &found); err != nil || found.Count < 2 || found.Records[0].At != "Unit/0" {
				t.Fatalf("find Unit: %+v, %v", found, err)
			}
			batches := []struct {
				verb string
				args map[string]any
			}{
				{"set", map[string]any{"at": "Unit", "rule": map[string]any{}, "fields": map[string]any{"group": 7}}},
				{"move", map[string]any{"at": "Unit", "records": []any{good, found.Records[1].At}, "by": []int{0, 1}}},
				{"remove", map[string]any{"at": "Unit", "rule": map[string]any{}}},
			}
			for _, b := range batches {
				dry := map[string]any{"dry": true}
				for k, v := range b.args {
					dry[k] = v
				}
				must(b.verb, dry)
				if !bytes.Equal(m.Document().SourceBytes, start) {
					t.Fatalf("a dry %s wrote the map", b.verb)
				}
				rep := commandReport(t, must(b.verb, b.args))
				if rep["count"] == nil || bytes.Equal(m.Document().SourceBytes, start) {
					t.Fatalf("%s reports %v", b.verb, rep)
				}
				must("undo", map[string]any{})
				if !bytes.Equal(m.Document().SourceBytes, start) || m.Document().Edits.CanUndo() {
					t.Fatalf("%s is not one undo step", b.verb)
				}
			}
		})
	}
}

// Each address read of a map lists reads as a form in both games, and every
// verb it names has a schema that asks for the address.
func TestEveryMapAddressReadsAsAFormInBothGames(t *testing.T) {
	for game, open := range recordKindMaps(t) {
		t.Run(game, func(t *testing.T) {
			tool, must := editorMCP(t, open(t))
			var read struct{ Targets []string }
			if err := json.Unmarshal([]byte(must("read", map[string]any{"at": "map"}).Content[0].Text), &read); err != nil || len(read.Targets) == 0 {
				t.Fatalf("read map: %v, %v", read, err)
			}
			answer := func(at string) (editormcp.Result, map[string]any) {
				args := map[string]any{"at": at, "verbose": true}
				if at == "heights" {
					args["area"] = []int{8, 8, 9, 9}
				}
				r := tool("read", args)
				var out map[string]any
				_ = json.Unmarshal([]byte(r.Content[0].Text), &out)
				return r, out
			}
			for _, at := range read.Targets {
				if strings.HasSuffix(at, "/") || at == "mod/talk" || at == "dialogues" || at == "map/package" {
					continue
				}
				r, out := answer(at)
				if r.IsError {
					t.Errorf("read %s: %s", at, r.Content[0].Text)
					continue
				}
				schemas, _ := out["schemas"].(map[string]any)
				verbs, _ := out["verbs"].([]any)
				for _, verb := range verbs {
					s, _ := schemas[verb.(string)].(map[string]any)
					if props, _ := s["properties"].(map[string]any); props == nil || verb != "paint" && props["at"] == nil {
						t.Errorf("%s names %v without a schema", at, verb)
					}
				}
				rows, _ := out[at].([]any)
				for _, row := range rows[:min(1, len(rows))] {
					if one, _ := row.(map[string]any)["at"].(string); one != "" {
						if r, _ := answer(one); r.IsError {
							t.Errorf("read %s lists %s, which reads %s", at, one, r.Content[0].Text)
						}
					}
				}
			}
		})
	}
	// Every address an answer about another open map gives names that map.
	t.Run("another open map", func(t *testing.T) {
		c := newCopyMapsOf(t, goalMap(t, true))
		c.e.ShowOpenMap(0)
		var within func(at, key string, v any)
		within = func(at, key string, v any) {
			switch v := v.(type) {
			case []any:
				for _, item := range v {
					within(at, key, item)
				}
			case map[string]any:
				for k, item := range v {
					within(at, k, item)
				}
			case string:
				if (key == "at" || key == "record" || key == "targets") && !strings.HasPrefix(v, "tabs/1/") {
					t.Errorf("%s answers %s %q", at, key, v)
				}
			}
		}
		ask := func(verb string, args map[string]any) any {
			t.Helper()
			var out any
			if err := json.Unmarshal([]byte(c.must(verb, args).Content[0].Text), &out); err != nil {
				t.Fatal(err)
			}
			within(fmt.Sprint(verb, args), "", out)
			return out
		}
		before := c.both()
		for _, at := range []string{"map", "goals", "goals/0", "zones", "zones/0", "variables", "messages", "Unit/0", "records"} {
			ask("read", map[string]any{"at": "tabs/1/" + at})
		}
		layers := ask("read", map[string]any{"at": "tabs/1/layers"}).(map[string]any)["layers"].([]any)
		ask("read", map[string]any{"at": layers[0].(map[string]any)["at"]})
		for _, args := range []map[string]any{{"at": "tabs/1/zones"}, {"at": "tabs/1/Unit"}, {"at": "tabs/1/map", "text": "unit"}, {"at": "tabs/1/dialogues"}} {
			ask("find", args)
		}
		goals := ask("find", map[string]any{"at": "tabs/1/goals"}).([]any)
		if len(goals) == 0 || goals[0].(map[string]any)["at"] != "tabs/1/goals/0" {
			t.Fatalf("find of the other map's goals: %v", goals)
		}
		if msg := toolError(t, c.tool("set", map[string]any{"at": goals[0].(map[string]any)["at"], "target": "Unit/3"})); !strings.Contains(msg, "show_map for tabs/1") || !bytes.Equal(before, c.both()) {
			t.Fatalf("a goal of the other map: %s", msg)
		}
		all := ask("find", map[string]any{"at": "tabs/1/records", "area": []int{0, 0, 31, 31}}).(map[string]any)
		if rows := all["records"].([]any); len(rows) == 0 || all["count"] != float64(len(rows)) {
			t.Fatalf("find of an area: %v", all)
		}
		copied := commandReport(t, c.must("copy", map[string]any{"at": "records", "from": 1, "to": 0, "records": []any{"tabs/1/Unit/0"}, "offset": []int{1, 1}, "dry": true}))
		if row := copied["records"].([]any)[0].(map[string]any); row["at"] != "tabs/1/Unit/0" || row["refused"] == nil && !strings.HasPrefix(fmt.Sprint(row["placed"]), "tabs/0/Unit/") {
			t.Fatalf("a copy between maps answers %v", row)
		}
	})
}
