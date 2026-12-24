package editorapp

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

type recordView struct {
	URL, Token string
	Port       int
	Enabled    bool
}

func newTestHost(t *testing.T) (*mcpHost, string) {
	t.Helper()
	t.Setenv("AGAINROM_PROFILE", t.TempDir())
	root := t.TempDir()
	h := &mcpHost{editor: ui.NewMapEditor(nil, nil, nil), address: "127.0.0.1:0", root: root, diagnostic: io.Discard}
	t.Cleanup(h.close)
	directory, err := mcpProfileDirectory("", "", root)
	if err != nil {
		t.Fatal(err)
	}
	// The record wants a port the test opened, so no start reaches the default.
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	seed := `{"token":"` + strings.Repeat("ab", 32) + `","port":` + strconv.Itoa(port) + `}`
	if err := os.WriteFile(filepath.Join(directory, "mapedit-mcp.json"), []byte(seed), 0600); err != nil {
		t.Fatal(err)
	}
	return h, directory
}

func readView(t *testing.T, directory string) recordView {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(directory, "mapedit-mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r recordView
	if err := json.Unmarshal([]byte(strings.ToLower(string(b))), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func listening(port int) bool {
	c, err := net.Dial("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func TestMCPSwitchStartsStopsAndReusesPortAndToken(t *testing.T) {
	h, directory := newTestHost(t)
	if err := h.switchTo(true); err != nil {
		t.Fatal(err)
	}
	first := readView(t, directory)
	if !first.Enabled || first.Port == 0 || len(first.Token) != 64 || !listening(first.Port) {
		t.Fatalf("switch on: record %+v, listening %v", first, listening(first.Port))
	}
	if err := h.switchTo(false); err != nil {
		t.Fatal(err)
	}
	if off := readView(t, directory); off.Enabled || off.Token != first.Token || off.Port != first.Port {
		t.Fatalf("switch off changed the record: %+v", off)
	}
	if listening(first.Port) {
		t.Fatal("port still open after switch off")
	}
	for i := 0; i < 2; i++ {
		if err := h.switchTo(true); err != nil {
			t.Fatal(err)
		}
		again := readView(t, directory)
		if again.Port != first.Port || again.Token != first.Token || !again.Enabled || !listening(again.Port) {
			t.Fatalf("restart %d: %+v, want port %d and the same token", i, again, first.Port)
		}
		if err := h.switchTo(false); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMCPStoredChoiceStartsAtStartupAndFlagWinsOverIt(t *testing.T) {
	h, directory := newTestHost(t)
	if h.storedOn() {
		t.Fatal("a fresh profile reads as on")
	}
	if err := h.startConfigured("", false, nil, io.Discard); err != nil || h.stop != nil {
		t.Fatalf("stored off started a server: %v", err)
	}
	if err := h.switchTo(true); err != nil {
		t.Fatal(err)
	}
	port := readView(t, directory).Port
	h.close()
	if listening(port) {
		t.Fatal("port open after close")
	}
	if err := h.startConfigured("", false, nil, io.Discard); err != nil || h.stop == nil || !listening(port) {
		t.Fatalf("stored on did not start the recorded port %d: %v", port, err)
	}
	h.close()
	reader, writer := io.Pipe()
	defer writer.Close()
	if err := h.startConfigured("stdio", false, reader, io.Discard); err != nil {
		t.Fatal(err)
	}
	if listening(port) {
		t.Fatal("the stored choice started HTTP beside an explicit -mcp stdio")
	}
	if got := readView(t, directory); !got.Enabled {
		t.Fatal("-mcp changed the stored choice")
	}
}

func TestMCPSwitchFailureLeavesTheSwitchOff(t *testing.T) {
	h, directory := newTestHost(t)
	if err := h.switchTo(true); err != nil {
		t.Fatal(err)
	}
	port := readView(t, directory).Port
	h.close()
	taken, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Skip("recorded port was taken before the test")
	}
	defer taken.Close()
	h.address = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if err := h.switchTo(true); err == nil {
		t.Fatal("start on a taken port succeeded")
	}
	if h.stop != nil {
		t.Fatal("a failed start kept a server")
	}
}
