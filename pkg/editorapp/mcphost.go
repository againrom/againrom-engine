package editorapp

import (
	"fmt"
	"io"
	"time"

	"againrom/pkg/game"
	"againrom/pkg/ui"
)

// mcpHost owns the editor's running MCP server: the command-line flag, the
// stored choice at startup and the window's switch all start it through
// startMCP and stop it here.
type mcpHost struct {
	editor             *ui.MapEditor
	address            string
	pace               time.Duration
	self, config, root string
	diagnostic         io.Writer
	stop               func()
}

// start starts the server on transport and keeps its stop.
func (h *mcpHost) start(transport string, newToken bool, in io.ReadCloser, out io.Writer) error {
	stop, err := startMCP(h.editor, transport, h.address, newToken, h.pace, h.self, h.config, h.root, in, out, h.diagnostic)
	if err != nil {
		return err
	}
	h.stop = stop
	return nil
}

// startConfigured starts the server at editor start. An explicit -mcp
// transport wins over the stored choice and its failure ends the run; the
// stored choice starts the HTTP server, and its failure writes the line in
// the status strip and leaves the editor running with the switch off.
func (h *mcpHost) startConfigured(flag string, newToken bool, in io.ReadCloser, out io.Writer) error {
	switch {
	case flag != "":
		return h.start(flag, newToken, in, out)
	case h.storedOn():
		if err := h.start("http", false, nil, out); err != nil {
			h.editor.ReportMCPFailure(err)
		}
	}
	return nil
}

// close stops the running server, if any.
func (h *mcpHost) close() {
	if h.stop != nil {
		h.stop()
		h.stop = nil
	}
}

// switchTo is the window's switch: it starts or stops the HTTP server and
// records the choice in the profile for the next editor start. A choice that
// cannot be recorded is reported and does not undo the switch.
func (h *mcpHost) switchTo(on bool) error {
	if on {
		if err := h.start("http", false, nil, io.Discard); err != nil {
			return err
		}
	} else {
		h.close()
	}
	directory, err := mcpProfileDirectory(h.self, h.config, h.root)
	if err == nil {
		err = ui.SetMCPSwitchStored(directory, on)
	}
	if err != nil {
		fmt.Fprintf(h.diagnostic, "MCP: the choice is not recorded: %v\n", err)
	}
	return nil
}

// storedOn reports that the profile's MCP record has the switch on. It
// creates nothing in the profile.
func (h *mcpHost) storedOn() bool {
	profile, err := game.ResolveRuntimeProfile("", h.self, h.config, h.root)
	return err == nil && profile.Directory != "" && ui.MCPSwitchStored(profile.Directory)
}
