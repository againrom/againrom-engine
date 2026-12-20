package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/editormcp"
)

// commandToolJSON decodes the JSON report of a tool call.
func commandToolJSON(t *testing.T, p *mcpPipe, name string, args any, out any) {
	t.Helper()
	r := p.tool(t, name, args)
	if err := json.Unmarshal([]byte(r.Content[0].Text), out); err != nil {
		t.Fatalf("%s: %v: %s", name, err, r.Content[0].Text)
	}
}

// commandToolRefused reports that a tool call is refused and answers its text.
func commandToolRefused(t *testing.T, p *mcpPipe, name string, args any) string {
	t.Helper()
	b := p.request(t, "tools/call", map[string]any{"name": name, "arguments": args})
	var r editormcp.Result
	if err := json.Unmarshal(b, &r); err != nil || !r.IsError {
		t.Fatalf("%s %v accepted: %s", name, args, b)
	}
	if len(r.Content) == 0 {
		return string(b)
	}
	return r.Content[0].Text
}

// The command table's layer switch, group recall and catalogue open: set_layer
// flips a toolbar switch only when its state differs and refuses an unknown
// or disabled row, select_group recalls and frames a group and answers its
// units, and open_catalog_map lists the choosable rows or opens the one named
// even with no map open.
func TestEditorCommandLayerGroupAndCatalogueTools(t *testing.T) {
	t.Run("set_layer", func(t *testing.T) {
		e, _ := newModesEditor(t, "full")
		p := newMCPPipe(t, e)
		if on, closed, ok := e.ToolbarState("grid"); !ok || closed || on {
			t.Fatalf("the grid starts on %v disabled %v ok %v", on, closed, ok)
		}
		type layerReport struct {
			Changed bool
			Layer   string
			On      bool
		}
		var got layerReport
		commandToolJSON(t, p, "set_layer", map[string]any{"layer": "grid", "on": true}, &got)
		if got.Changed || got.Layer != "grid" || !got.On {
			t.Fatalf("set_layer reports %+v", got)
		}
		if on, _, _ := e.ToolbarState("grid"); !on {
			t.Fatal("set_layer did not switch the grid on")
		}
		// The same state calls nothing: a second press would switch it back.
		got = layerReport{}
		commandToolJSON(t, p, "set_layer", map[string]any{"layer": "grid", "on": true}, &got)
		if !got.On {
			t.Fatalf("the second set_layer reports %+v", got)
		}
		if on, _, _ := e.ToolbarState("grid"); !on {
			t.Fatal("a call for the state it had switched the grid off")
		}
		got = layerReport{}
		commandToolJSON(t, p, "set_layer", map[string]any{"layer": "grid", "on": false}, &got)
		if got.On {
			t.Fatalf("set_layer off reports %+v", got)
		}
		if on, _, _ := e.ToolbarState("grid"); on {
			t.Fatal("set_layer did not switch the grid off")
		}
		// An unknown row and a disabled row are refused.
		commandToolRefused(t, p, "set_layer", map[string]any{"layer": "lava", "on": true})
		if _, closed, ok := e.ToolbarState("textsinside"); !ok || !closed {
			t.Fatalf("this host shows texts inside enabled: closed %v ok %v", closed, ok)
		}
		commandToolRefused(t, p, "set_layer", map[string]any{"layer": "textsinside", "on": true})
		if _, closed, _ := e.ToolbarState("textsinside"); !closed {
			t.Fatal("a refused set_layer enabled texts inside")
		}
	})

	t.Run("select_group", func(t *testing.T) {
		e, _ := groupsEditor(t)
		p := newMCPPipe(t, e)
		type selectionReport struct {
			Changed  bool
			Selected []RecordRef
			Note     string
		}
		var got selectionReport
		commandToolJSON(t, p, "select_group", map[string]any{"group": 1}, &got)
		want := []RecordRef{{Kind: "Unit", Index: 0}, {Kind: "Unit", Index: 1}}
		if got.Changed || !slices.Equal(got.Selected, want) {
			t.Fatalf("select_group 1 reports %+v", got)
		}
		if members := e.GroupMembers(); !slices.Equal(members, []int{0, 1}) {
			t.Fatalf("group 1 holds %v", members)
		}
		var second selectionReport
		commandToolJSON(t, p, "select_group", map[string]any{"group": 2}, &second)
		if !slices.Equal(second.Selected, []RecordRef{{Kind: "Unit", Index: 3}}) {
			t.Fatalf("select_group 2 reports %+v", second)
		}
		// A number no group carries leaves the selection and says so.
		var missing selectionReport
		commandToolJSON(t, p, "select_group", map[string]any{"group": 7}, &missing)
		if !slices.Equal(missing.Selected, []RecordRef{{Kind: "Unit", Index: 3}}) || !strings.Contains(missing.Note, "no group 7") {
			t.Fatalf("select_group 7 reports %+v", missing)
		}
		before := slices.Clone(e.selection.refs)
		for _, bad := range []int{0, 10, -1} {
			commandToolRefused(t, p, "select_group", map[string]any{"group": bad})
			if !slices.Equal(e.selection.refs, before) {
				t.Fatalf("select_group %d changed the selection to %v", bad, e.selection.refs)
			}
		}
	})

	t.Run("open_catalog_map without a map", func(t *testing.T) {
		e, _ := newModesEditor(t, "full")
		e.doc, e.catalog = nil, true
		p := newMCPPipe(t, e)
		type listReport struct {
			Changed bool
			Maps    []string
		}
		var list listReport
		commandToolJSON(t, p, "open_catalog_map", map[string]any{}, &list)
		if list.Changed || len(list.Maps) != 14 || list.Maps[0] != "Map 0" || list.Maps[13] != "Map 13" {
			t.Fatalf("open_catalog_map lists %+v", list)
		}
		if e.doc != nil || !e.catalog {
			t.Fatalf("listing left doc %v and catalogue %v", e.doc != nil, e.catalog)
		}
		if text := commandToolRefused(t, p, "open_catalog_map", map[string]any{"name": "Nope"}); !strings.Contains(text, "no map") {
			t.Fatalf("the unknown row refusal reads %q", text)
		}
		if e.doc != nil || !e.catalog {
			t.Fatal("a refused open changed the window")
		}
		type openReport struct {
			Changed  bool
			Map      string
			Width    int
			Height   int
			Playable string
		}
		var open openReport
		commandToolJSON(t, p, "open_catalog_map", map[string]any{"name": "  Map 1  "}, &open)
		if !open.Changed || open.Map != "Map 1" || open.Width != 50 || open.Height != 50 {
			t.Fatalf("open_catalog_map opens %+v", open)
		}
		if e.doc == nil || e.doc.Source != "map1" || e.catalog {
			t.Fatalf("the catalogue open left doc %+v catalogue %v", e.doc, e.catalog)
		}
	})

	t.Run("open_catalog_map honours unsaved changes", func(t *testing.T) {
		e, _ := newModesEditor(t, "full")
		host := e.doc.Edits.(*modesFull)
		host.dirty = true
		p := newMCPPipe(t, e)
		type isListReport struct {
			Changed bool
			Maps    []string
		}
		var list isListReport
		commandToolJSON(t, p, "open_catalog_map", map[string]any{}, &list)
		if list.Changed || len(list.Maps) != 14 || e.catalog || e.doc.Source != "map0" {
			t.Fatalf("listing changed the window: catalogue %v doc %q", e.catalog, e.doc.Source)
		}
		var ask struct {
			Changed    bool
			PromptOpen bool `json:"prompt_open"`
		}
		commandToolJSON(t, p, "open_catalog_map", map[string]any{"name": "Map 5"}, &ask)
		if ask.Changed || !ask.PromptOpen || e.doc.Source != "map0" || e.prompt.kind != promptLeave || !e.prompt.then.open || e.prompt.then.source != "map5" {
			t.Fatalf("the dirty open asked %+v, prompt %+v, doc %q", ask, e.prompt, e.doc.Source)
		}
		_ = p.tool(t, "key", map[string]any{"name": "escape"})
		if e.prompt.open() || e.doc.Source != "map0" {
			t.Fatal("escape did not close the unsaved-changes question")
		}
		type openReport struct {
			Changed bool
			Map     string
			Width   int
			Height  int
		}
		var open openReport
		commandToolJSON(t, p, "open_catalog_map", map[string]any{"name": "Map 5", "discard": true}, &open)
		if !open.Changed || open.Map != "Map 5" || open.Width != 50 || open.Height != 50 {
			t.Fatalf("the discarded open reports %+v", open)
		}
		if e.doc == nil || e.doc.Source != "map5" || e.prompt.open() {
			t.Fatalf("discard left doc %+v prompt open %v", e.doc, e.prompt.open())
		}
		commandToolRefused(t, p, "open_catalog_map", map[string]any{"name": "Nope"})
		if e.doc == nil || e.doc.Source != "map5" {
			t.Fatal("a refused open moved the map")
		}
	})
}
