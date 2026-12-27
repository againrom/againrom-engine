package ui

import (
	"errors"
	"strings"
	"testing"
)

func TestMCPSwitchRowTogglesAndReportsAFailedStart(t *testing.T) {
	e := NewMapEditor(nil, nil, nil)
	state := func() (bool, bool) {
		on, disabled, ok := e.ToolbarState("mcp")
		if !ok {
			t.Fatal("no mcp switch row")
		}
		return on, disabled
	}
	if on, _ := state(); on {
		t.Fatal("no switch given: shown on")
	}
	fail := false
	e.SetMCPSwitch(func(on bool) error {
		if !on {
			e.CloseMCP()
			return nil
		}
		e.EnableMCP(0)
		if fail {
			e.CloseMCP()
			return errors.New("port taken")
		}
		return nil
	}, false)
	for i := 0; i < 3; i++ {
		if err := e.Key("mcp"); err != nil {
			t.Fatal(err)
		}
		if on, _ := state(); !on {
			t.Fatalf("round %d: switch did not turn on", i)
		}
		if err := e.Key("mcp"); err != nil {
			t.Fatal(err)
		}
		if on, _ := state(); on || e.mcp.connection != e.word("editor.mcp.off") {
			t.Fatalf("round %d: switch did not turn off: %q", i, e.mcp.connection)
		}
	}
	fail = true
	if err := e.Key("mcp"); err != nil {
		t.Fatal(err)
	}
	if on, _ := state(); on || !strings.Contains(e.mcp.connection, e.word("editor.mcp.failed")) {
		t.Fatalf("failed start: on %v, line %q", on, e.mcp.connection)
	}
	e.SetMCPSwitch(func(bool) error { return nil }, true)
	if err := e.Key("mcp"); err != nil {
		t.Fatal(err)
	}
	if on, _ := state(); on {
		t.Fatal("a fixed transport was switched on")
	}
}

// The connection window never opens by itself: its Window menu row opens and
// closes it, keeps its rows and copied values, and shows a failed start; a
// stored-switch failure writes the status line and the menu row's reason, and
// a failed press of the switch opens the window.
func TestMCPConnectionRowOpensTheWindowAndShowsAFailure(t *testing.T) {
	e := NewMapEditor(panelFont(), nil, nil)
	e.Layout(1280, 800)
	if _, off, ok := e.ToolbarState(mcpConnectionKey); !ok || !off {
		t.Fatal("MCP connection is not grey with nothing to show")
	}
	if err := e.Key(mcpConnectionKey); err != nil || e.serverShown() {
		t.Fatalf("MCP connection with nothing to show: %v shown %v", err, e.serverShown())
	}
	url := "http://127.0.0.1:8765/mcp"
	e.SetMCPConnection("MCP "+url, MCPDetail{Value: url}, MCPDetail{Label: "Bearer token: ", Value: "0123"})
	if e.serverShown() {
		t.Fatal("SetMCPConnection opened the window")
	}
	if rows, open := e.ReportOpen(); open || len(rows) != 0 {
		t.Fatalf("SetMCPConnection opened a report: %v %d", open, len(rows))
	}
	if _, off, _ := e.ToolbarState(mcpConnectionKey); off {
		t.Fatal("MCP connection is grey with rows to show")
	}
	if !strings.Contains(e.StatusLine(), "MCP "+url) {
		t.Fatalf("the status strip lost the line: %q", e.StatusLine())
	}
	if err := e.Key(mcpConnectionKey); err != nil || !e.serverShown() {
		t.Fatalf("MCP connection row did not open the window: %v %v", err, e.serverShown())
	}
	if rows, open := e.ReportOpen(); !open || len(rows) != 2 || rows[1].Text != "Bearer token: 0123" {
		t.Fatalf("the connection window rows: %v %v", open, rows)
	}
	if err := e.Key(mcpConnectionKey); err != nil || e.serverShown() {
		t.Fatalf("MCP connection row did not close the window: %v %v", err, e.serverShown())
	}
	if err := e.Key(mcpConnectionKey); err != nil || !e.serverShown() {
		t.Fatalf("MCP connection row did not reopen the window: %v %v", err, e.serverShown())
	}
	if rows, _ := e.ReportOpen(); len(rows) != 2 || e.report.copies[0] != url || e.report.copies[1] != "0123" {
		t.Fatalf("the kept rows or values changed: %v %v", rows, e.report.copies)
	}
	_ = e.Key(mcpConnectionKey)

	reason := errors.New("port taken")
	stored := NewMapEditor(panelFont(), nil, nil)
	stored.Layout(1280, 800)
	stored.ReportMCPFailure(reason)
	if stored.serverShown() {
		t.Fatal("a stored-switch failure opened the window by itself")
	}
	if !strings.Contains(stored.mcp.connection, stored.word("editor.mcp.failed")) {
		t.Fatalf("the status line lacks the failure: %q", stored.mcp.connection)
	}
	if _, off, _ := stored.ToolbarState(mcpConnectionKey); off {
		t.Fatal("MCP connection is grey after a failure")
	}
	label := ""
	for _, it := range stored.menuItems("window") {
		if it.key == mcpConnectionKey {
			label = it.label
		}
	}
	if !strings.Contains(label, reason.Error()) || !strings.Contains(label, stored.word("editor.mcp.failed")) {
		t.Fatalf("the menu row reads %q, not the reason", label)
	}
	if err := stored.Key(mcpConnectionKey); err != nil || !stored.serverShown() {
		t.Fatalf("the connection row did not show the failure: %v %v", err, stored.serverShown())
	}
	if rows, _ := stored.ReportOpen(); len(rows) != 1 || !strings.Contains(rows[0].Text, reason.Error()) {
		t.Fatalf("the connection window rows: %v", rows)
	}

	pressed := NewMapEditor(panelFont(), nil, nil)
	pressed.Layout(1280, 800)
	pressed.SetMCPSwitch(func(bool) error { return reason }, false)
	if err := pressed.Key("mcp"); err != nil {
		t.Fatal(err)
	}
	if !pressed.serverShown() {
		t.Fatal("a failed switch press did not open the window")
	}
	if rows, _ := pressed.ReportOpen(); len(rows) != 1 || !strings.Contains(rows[0].Text, reason.Error()) {
		t.Fatalf("the switch failure rows: %v", rows)
	}

	started := NewMapEditor(panelFont(), nil, nil)
	started.Layout(1280, 800)
	started.SetMCPSwitch(func(on bool) error {
		if on {
			started.EnableMCP(0)
			started.SetMCPConnection("MCP "+url, MCPDetail{Value: url})
		} else {
			started.CloseMCP()
		}
		return nil
	}, false)
	if err := started.Key("mcp"); err != nil {
		t.Fatal(err)
	}
	if started.serverShown() {
		t.Fatal("a successful switch start opened the window")
	}
	if _, off, _ := started.ToolbarState(mcpConnectionKey); off {
		t.Fatal("MCP connection is grey after a successful start")
	}
	if err := started.Key(mcpConnectionKey); err != nil || !started.serverShown() {
		t.Fatal("the running server has no connection window", err)
	}
	if err := started.Key("mcp"); err != nil || started.serverShown() || started.mcpConnectionShowable() {
		t.Fatal("the stopped server still offers its connection details", err)
	}
}
