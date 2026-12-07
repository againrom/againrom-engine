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
