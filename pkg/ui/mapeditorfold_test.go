package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"againrom/pkg/editormcp"
)

func TestEditorMCPKeyRowsHaveNoTools(t *testing.T) {
	e := newMapEditorFixture(t)
	e.Layout(800, 600)
	p := newMCPPipe(t, e)
	raw := p.request(t, "tools/list", map[string]any{})
	var list struct{ Tools []editormcp.Tool }
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	t.Logf("tools=%d bytes=%d", len(list.Tools), len(raw))
	for _, tool := range list.Tools {
		if strings.HasPrefix(tool.Name, "action_") {
			t.Fatalf("tool %s is listed", tool.Name)
		}
	}
	if len(raw) > 41000 {
		t.Fatalf("tools/list is %d bytes", len(raw))
	}
	var state struct{ Actions []EditorAction }
	if err := json.Unmarshal([]byte(p.tool(t, "state", map[string]any{"actions": true}).Content[0].Text), &state); err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, a := range state.Actions {
		listed[a.Name] = true
	}
	for _, row := range editorKeyRows {
		if row.key == "" {
			continue
		}
		if editorKeyByName[row.key] == nil || !listed[row.key] {
			t.Fatalf("key row %s: key accepts %v, state lists %v", row.key, editorKeyByName[row.key] != nil, listed[row.key])
		}
	}
}

func TestEditorMCPKeyAnswersBriefAndVerbose(t *testing.T) {
	e := newMapEditorFixture(t)
	e.Layout(800, 600)
	p := newMCPPipe(t, e)
	var brief map[string]any
	if err := json.Unmarshal([]byte(p.tool(t, "key", map[string]any{"name": "help"}).Content[0].Text), &brief); err != nil {
		t.Fatal(err)
	}
	if brief["last_call"] != "MCP: key help" || brief["report_open"] != true {
		t.Fatalf("brief result %v", brief)
	}
	if _, whole := brief["mode_help"]; whole || len(brief) > len(windowResult) {
		t.Fatalf("brief result holds the whole state: %v", brief)
	}
	var full map[string]any
	if err := json.Unmarshal([]byte(p.tool(t, "key", map[string]any{"name": "escape", "verbose": true}).Content[0].Text), &full); err != nil {
		t.Fatal(err)
	}
	if _, whole := full["mode_help"]; !whole || full["last_call"] != "MCP: key escape" {
		t.Fatalf("verbose result %v", full)
	}
}
