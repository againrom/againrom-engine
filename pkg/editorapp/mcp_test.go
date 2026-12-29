package editorapp

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

func TestMCPFlagValidationIsHeadless(t *testing.T) {
	for _, args := range [][]string{
		{"-mcp", "bad"}, {"-mcp", "stdio", "-check"}, {"-mcp", "stdio", "-snapshot", "out.png"},
		{"-mcp-pace", "-1s"}, {"-mcp-pace", "2m"},
		{"-windowless"}, {"-windowless", "-mcp", "http"},
		{"-windowless", "-mcp", "stdio", "-list"},
		{"-windowless", "-mcp", "stdio", "-check"},
		{"-windowless", "-mcp", "stdio", "-snapshot", "out.png"},
		{"-windowless", "-mcp", "stdio", "-new", "32x32", "-out", "map.alm"},
	} {
		if err := run(args, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "-mcp") {
			t.Fatalf("expected MCP refusal for %v, got %v", args, err)
		}
	}
	for _, option := range []string{"-debug-log=frames.log", "-debug-slow=1s", "-debug-cpu", "-debug-log=", "-debug-slow=20ms", "-debug-cpu=false"} {
		args := []string{"-windowless", "-mcp", "stdio", option}
		if err := run(args, io.Discard, io.Discard); err == nil || err.Error() != "-windowless excludes -debug-log, -debug-slow and -debug-cpu" {
			t.Fatalf("expected windowless refusal for %v, got %v", args, err)
		}
	}
}

func TestMCPHTTPKeepsItsTokenAcrossStartsUnlessAskedToRotate(t *testing.T) {
	t.Setenv("AGAINROM_PROFILE", t.TempDir())
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := probe.Addr().String()
	_ = probe.Close()
	start := func(newToken bool) (string, func()) {
		var diagnostic bytes.Buffer
		stop, err := startMCP(ui.NewMapEditor(nil, nil, nil), "http", address, newToken, 0, "", "", t.TempDir(), nil, io.Discard, &diagnostic)
		if err != nil {
			t.Fatal(err)
		}
		return diagnostic.String(), stop
	}
	first, stop := start(false)
	stop()
	second, stop := start(false)
	stop()
	if !strings.Contains(first, "new bearer token") || strings.Contains(second, "new bearer token") || !strings.Contains(second, "mapedit-mcp.json") {
		t.Fatal(first, second)
	}
	third, stop := start(true)
	stop()
	if !strings.Contains(third, "-mcp-new-token") {
		t.Fatal(third)
	}
}

func TestMCPStdioStartupAndShutdown(t *testing.T) {
	e := ui.NewMapEditor(nil, nil, nil)
	inRead, inWrite := io.Pipe()
	outRead, outWrite := io.Pipe()
	var diagnostic bytes.Buffer
	stop, err := startMCP(e, "stdio", "", false, 0, "", "", "", inRead, outWrite, &diagnostic)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { stop(); _ = inWrite.Close(); _ = outRead.Close(); _ = outWrite.Close() }()
	if _, err := fmt.Fprintln(inWrite, `{"jsonrpc":"2.0","id":1,"method":"ping"}`); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(outRead).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(line, `"result":{}`) || diagnostic.Len() != 0 {
		t.Fatal(line, diagnostic.String())
	}
}
