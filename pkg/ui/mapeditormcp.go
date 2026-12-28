package ui

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"againrom/pkg/editormcp"
	"againrom/pkg/pathdialog"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type editorMCP struct {
	queue            *editormcp.Queue
	rows             []editorTool
	call             *editormcp.Call
	args             editorToolArgs
	read             func(*MapEditor, editorToolArgs) (any, error)
	err              error
	steps            []Input
	input            Input
	drawn, cursor    bool
	last, connection string
	// connectionRows and connectionCopies are the rows of the connection
	// window and the value each copies; they stay while the window is closed.
	connectionRows   []InspectionFinding
	connectionCopies []string
	connectionWhy    string
	pace             time.Duration
	next             time.Time
	gone             bool
	nativeAt         image.Point
	nativeKnown      bool
	// brief is the window state the running call answers without verbose;
	// nil answers the whole state.
	brief []string
	// saved is the file a save of the running call wrote; empty: none.
	saved string
	// game is the game the running call names for a mod of both, and refused
	// why the call opened nothing: an answer about a game is missing.
	game    string
	refused error
	// closed is the mod the running call closed without saving it whole: its
	// name, the parts left out and their recovery copy.
	closed map[string]any
}

const mcpGoneLine = "MCP client disconnected (stdio input ended)"

// mcpConnectionKey is Window's row for the MCP connection window.
const mcpConnectionKey = "mcpconnection"

func (m *editorMCP) mcpHeld() bool {
	return m.input.PrimaryDown || m.input.SecondaryDown || m.input.MiddleDown
}

func (e *MapEditor) mcpWatch() {
	m := &e.mcp
	if m.queue != nil && !m.gone && m.queue.Disconnected() {
		m.gone, m.connection = true, mcpGoneLine
	}
}

func (e *MapEditor) mcpTrackNative() {
	m := &e.mcp
	if m.queue == nil || m.mcpHeld() {
		return
	}
	c := e.readNative().canvas
	m.nativeAt, m.nativeKnown = image.Pt(c.CursorX, c.CursorY), true
}

func (e *MapEditor) mcpCanvas(native Input) Input {
	m := &e.mcp
	if m.queue == nil {
		return native
	}
	at := image.Pt(native.CursorX, native.CursorY)
	moved := m.nativeKnown && at != m.nativeAt
	m.nativeAt, m.nativeKnown = at, true
	if !m.mcpHeld() {
		return native
	}
	person := native.PrimaryDown || native.SecondaryDown || native.MiddleDown || wheeled(native) ||
		native.PanLeft || native.PanRight || native.PanUp || native.PanDown || moved
	if !person && !m.queue.Closed() && !m.queue.Disconnected() {
		held := m.input
		held.WheelY = 0
		return held
	}
	m.input.PrimaryDown, m.input.SecondaryDown, m.input.MiddleDown, m.input.WheelY = false, false, false, 0
	e.Pointer(m.input, time.Now())
	return native
}

type editorToolArgs struct {
	Name    string  `json:"name"`
	Text    string  `json:"text"`
	Path    string  `json:"path"`
	Action  string  `json:"action"`
	Button  string  `json:"button"`
	X       int     `json:"x"`
	Y       int     `json:"y"`
	ToX     int     `json:"to_x"`
	ToY     int     `json:"to_y"`
	Wheel   float64 `json:"wheel"`
	Shift   bool    `json:"shift"`
	Ctrl    bool    `json:"ctrl"`
	Alt     bool    `json:"alt"`
	At      string  `json:"at"`
	Actions bool    `json:"actions"`
	// Discard drops unsaved changes on open, as the unsaved-changes
	// question's open button does.
	Discard bool `json:"discard"`
	// Verbose answers the whole window state, or a reader's whole result.
	Verbose bool `json:"verbose"`
}

type editorTool struct {
	editormcp.Tool
	apply func(*MapEditor, editorToolArgs) error
	read  func(*MapEditor, editorToolArgs) (any, error)
	// typed decodes its own arguments: a command of the editor command
	// table, or one of its readers.
	typed func(*MapEditor, json.RawMessage) (any, error)
	// brief is the window state the tool answers without verbose; nil
	// answers the whole state.
	brief []string
	// routed reports a call typed answers, not apply.
	routed func(mapInput) bool
	// form is the arguments, in mapKeys' form, apply takes for a call.
	form func(mapInput) string
}

// The window state a window tool answers without verbose: what a key, text,
// pointer or open call concerns, and what a save concerns.
var (
	windowResult = []string{"last_call", "status", "message", "mode", "dirty", "path", "game", "home", "closed_mod", "saved", "prompt", "prompt_open", "prompt_text", "recent_maps_open", "recent_mods_open", "unit_view", "popup", "dropdown", "report_open", "report_note", "selected"}
	saveResult   = []string{"last_call", "saved", "path", "home", "dirty", "status", "message", "prompt", "prompt_open", "report_open", "report_note"}
	// commandWindowResult is the state a window command answers.
	commandWindowResult = []string{"last_call", "message", "mode", "dirty", "path", "game", "closed_mod", "prompt", "prompt_open", "recent_maps_open", "recent_mods_open", "unit_view", "popup", "dropdown", "note", "fields", "buttons", "mod", "mod_page", "mod_pages", "missions"}
)

// windowReport is a window command's result: the window state it concerns,
// whether the map changed and what the command adds.
func (e *MapEditor) windowReport(ch editorChange, write *windowEdit) map[string]any {
	var out map[string]any
	if write != nil {
		out = write.result(e, ch)
	} else {
		out = briefState(e.mcpState(), commandWindowResult)
	}
	out["changed"] = ch.doc != nil
	if values, ok := out["changed_fields"].(map[string]any); ok && len(values) != 0 {
		out["changed"] = true
	}
	maps.Copy(out, ch.detail)
	return out
}

// mcpWindowState is the state of the shown popup's fields and buttons and of
// the mod window: its mod, its pages and the page shown.
func (e *MapEditor) mcpWindowState(state map[string]any) {
	state["fields"], state["note"] = e.windowFields(), e.mcpDisplay(e.obj.note)
	buttons := e.windowControls()
	if buttons == nil {
		buttons = []windowControl{}
	}
	state["buttons"] = buttons
	if e.windowRules().buttons == nil {
		return
	}
	st := e.currentModStatus()
	mod := mcpModState(st)
	if q, ok := e.modPending(); ok {
		mod["asks"] = e.mcpDisplay(q.text)
	}
	state["mod"], state["mod_pages"] = mod, e.modPageNames()
	if st.Open {
		state["missions"] = e.modMissionState()
	}
	if e.modPage >= 0 && e.modPage < len(modPageWords) {
		state["mod_page"] = modPageWords[e.modPage].name
	}
}

// everyToolOwnResult makes every tool answer its own result; the whole window
// state comes with verbose true or through state. False keeps the whole state
// on every tool but save and key.
const everyToolOwnResult = true

// ownResult reports that tool answers its own result unless verbose is true.
func ownResult(tool string) bool {
	return everyToolOwnResult || tool == "save" || tool == "key"
}

func windowWrite(tool string) bool {
	return tool == "set" || tool == "add" || tool == "move" || tool == "remove"
}

func mcpModState(st ModStatus) map[string]any {
	return map[string]any{"open": st.Open, "id": st.ID, "packed": st.Packed}
}

// briefState is the keys of state the brief names.
func briefState(state map[string]any, brief []string) map[string]any {
	out := make(map[string]any, len(brief))
	for _, k := range brief {
		if v, ok := state[k]; ok {
			out[k] = v
		}
	}
	return out
}

func editorToolSchema(fields map[string]string, required ...string) map[string]any {
	props := map[string]any{}
	for name, kind := range fields {
		props[name] = map[string]any{"type": kind}
	}
	return map[string]any{"type": "object", "properties": props, "required": append([]string{}, required...), "additionalProperties": false}
}

func editorTools() []editorTool {
	routed := map[string]editorCommand{}
	for _, c := range routedCommands() {
		routed[c.name] = c
	}
	empty := editorToolSchema(nil)
	rows := []editorTool{
		{Tool: editormcp.Tool{Name: "key", Description: "Press name, a window key (state with actions lists them; ctrl/shift use the native text-navigation policy), type text into the focused field, or press button, a control of the shown popup by its key as a click does (state's buttons list key, field, value; field and value pick one of several). Give one of name, text, button", InputSchema: commandSchema(keyArgs())},
			typed: routed["key"].mcpRun, brief: windowResult,
			routed: func(m mapInput) bool { return m["button"] != nil },
			form: func(m mapInput) string {
				if m["text"] != nil {
					return "text ?verbose"
				}
				return "name ?ctrl ?shift ?verbose"
			},
			apply: func(e *MapEditor, a editorToolArgs) error {
				if a.Name == "" {
					e.TextInput(a.Text)
					return nil
				}
				if editorKeyByName[a.Name] == nil {
					return fmt.Errorf("unknown key %q", a.Name)
				}
				key := a.Name
				if a.Ctrl || a.Shift {
					_, policy := e.inputModel()
					key = policy.modifiedKey(key, a.Ctrl, a.Shift)
				}
				e.mcp.last = "MCP: key " + key
				return e.Key(key)
			}},
		{Tool: editormcp.Tool{Name: "pointer", Description: "Window pixels: move, press, release, click, double_click, drag, wheel; button left/right/middle; drag ends at to_x,to_y. On a unit click selects, double_click or right click opens, Ctrl+left/right turns it clockwise/back one step, or all selected units if it is selected", InputSchema: editorToolSchema(map[string]string{"action": "string", "button": "string", "x": "integer", "y": "integer", "to_x": "integer", "to_y": "integer", "wheel": "number", "shift": "boolean", "ctrl": "boolean", "alt": "boolean"}, "action", "x", "y")}, apply: (*MapEditor).mcpPointer},
		{Tool: editormcp.Tool{Name: "state", Description: "Read window status, panels, recent_maps_open, recent_mods_open, unit_view (empty, summary or detailed), visible fields and buttons, prompts, selection, path, dirty flag and help, the roots an address starts from and the keys heard; actions true lists every window key with its label, help and input gate", InputSchema: editorToolSchema(map[string]string{"actions": "boolean"})}, read: func(e *MapEditor, a editorToolArgs) (any, error) {
			if a.Actions {
				return map[string]any{"actions": e.EditorActions()}, nil
			}
			state, keys := e.mcpState(), []string{}
			for _, action := range e.EditorActions() {
				if action.Heard {
					keys = append(keys, action.Name)
				}
			}
			state["roots"], state["keys"] = addressRoots(), keys
			return state, nil
		}},
		{Tool: editormcp.Tool{Name: "frame", Description: "PNG of the window's drawn frame, including the agent pointer", InputSchema: empty}},
		{Tool: editormcp.Tool{Name: "open", Description: "Open path as the window's path prompt does; unsaved changes ask unless discard is true. In a mod the map opens beside the open maps; a map of no mod saves and closes the mod, and closed_mod names what that save left out and its recovery copy. Or open an address: tabs/N shows that open map, map or mod switches the mode, map with x,y scrolls a cell into view and gives its pixels, mod/PAGE shows a page, groups/N recalls a group, recent/maps/N, recent/mods/N and catalog/NAME open an entry", InputSchema: commandSchema(openArgs())},
			typed: routed["open"].mcpRun, brief: windowResult,
			routed: func(m mapInput) bool {
				var at string
				_ = json.Unmarshal(m["at"], &at)
				t, _, _ := targetOf(at)
				return m["at"] != nil && t.verbs["open"].act == nil && !(at == "map" && cellCall(m))
			},
			form: func(m mapInput) string {
				switch {
				case m["at"] == nil:
					return "path ?discard ?verbose"
				case cellCall(m):
					return "at x y ?verbose"
				}
				return "at ?verbose"
			},
			apply: func(e *MapEditor, a editorToolArgs) error {
				switch {
				case a.At == "map":
					return e.openCell(a)
				case a.At != "":
					return e.actAt("open", a.At)
				}
				if err := e.mcpPath(pathdialog.OpenFile, a.Path); err != nil || !a.Discard {
					return err
				}
				return e.discardLeave()
			}},
		{Tool: editormcp.Tool{Name: "save", Description: "Save the open map and its texts, as Ctrl+S does: in its mod, or over its own file; the mod's other unsaved work stays (home.unsaved names it) and what was not written is in home.left with its recovery copy. A map without its own file is refused, path saves it there as Save As does: a path in a mod's folder adds a map of no mod to that mod, one outside writes a copy. at mod saves the whole mod as File > Save mod does; at mod/package publishes it, output setting the publish folder, and a question it asks is answered with confirmed", InputSchema: commandSchema(saveArgs())},
			typed: routed["save"].mcpRun, brief: saveResult,
			routed: func(m mapInput) bool {
				var at string
				_ = json.Unmarshal(m["at"], &at)
				t, _, _ := targetOf(at)
				return m["at"] != nil && t.verbs["save"].act == nil
			},
			form: func(m mapInput) string {
				if m["at"] != nil {
					return "at ?verbose"
				}
				return "?path ?verbose"
			},
			apply: func(e *MapEditor, a editorToolArgs) error {
				if a.At == "" && a.Path != "" {
					return e.mcpSave(func() error { return e.mcpPath(pathdialog.SaveFile, a.Path) })
				}
				if err := e.mcpBusy(); err != nil {
					return err
				}
				if a.At != "" {
					return e.actAt("save", a.At)
				}
				return e.mcpSave(func() error { return e.Key("saveas") })
			}},
	}
	for _, c := range editorCommandRows() {
		rows = append(rows, editorTool{Tool: editormcp.Tool{Name: c.name, Description: c.help, InputSchema: commandSchema(c.args)}, typed: c.mcpRun})
	}
	for _, r := range editorReaders() {
		rows = append(rows, editorTool{Tool: editormcp.Tool{Name: r.name, Description: r.help, InputSchema: commandSchema(r.args)}, typed: r.read})
	}
	return rows
}

func (e *MapEditor) EnableMCP(pace time.Duration) *editormcp.Server {
	// A server switched off in the middle of a drag leaves no button held.
	if old := &e.mcp; old.queue != nil && old.mcpHeld() {
		old.input.PrimaryDown, old.input.SecondaryDown, old.input.MiddleDown, old.input.WheelY = false, false, false, 0
		e.Pointer(old.input, time.Now())
	}
	q := editormcp.NewQueue()
	e.mcp = editorMCP{queue: q, rows: editorTools(), pace: pace}
	tools := make([]editormcp.Tool, 0, len(e.mcp.rows))
	for _, row := range e.mcp.rows {
		tools = append(tools, row.Tool)
	}
	return editormcp.New(tools, q)
}

func (e *MapEditor) CloseMCP() {
	if e.mcp.queue != nil {
		e.mcp.queue.Close()
	}
}

// MCPSwitchStored reports the MCP server switch recorded in the profile
// directory.
func MCPSwitchStored(profile string) bool { return editormcp.StoredEnabled(profile) }

// SetMCPSwitchStored records the MCP server switch in the profile directory.
func SetMCPSwitchStored(profile string, on bool) error { return editormcp.SetEnabled(profile, on) }

// SetMCPSwitch gives the window its MCP server switch: set(true) starts the
// server and set(false) stops it. fixed is set for a
// server started on a transport the window cannot restart, which a press
// leaves as it is.
func (e *MapEditor) SetMCPSwitch(set func(on bool) error, fixed bool) {
	e.mcpSwitch, e.mcpFixed = set, fixed
}

// mcpRunning reports that an MCP server serves the window.
func (e *MapEditor) mcpRunning() bool { return e.mcp.queue != nil && !e.mcp.queue.Closed() }

// mcpSwitchOff reports that the switch has nothing to do.
func (e *MapEditor) mcpSwitchOff() bool { return e.mcpSwitch == nil || e.mcpFixed }

// keyMCP turns the MCP server on or off. A failed start leaves the switch
// off and says why in the connection panel. A call in flight keeps the
// switch still: the server answering it is the one asking.
func (e *MapEditor) keyMCP(string) error {
	if e.mcpSwitchOff() || e.mcp.call != nil {
		return nil
	}
	if e.mcpRunning() {
		if err := e.mcpSwitch(false); err != nil {
			return err
		}
		e.SetMCPConnection(e.word("editor.mcp.off"))
		return nil
	}
	if err := e.mcpSwitch(true); err != nil {
		e.ReportMCPFailure(err)
		if !e.serverShown() {
			e.showMCPConnection()
		}
	}
	return nil
}

// keyMCPConnection is Window > MCP connection: the window opens or closes.
func (e *MapEditor) keyMCPConnection(string) error {
	if e.serverShown() {
		e.closeServer()
		return nil
	}
	e.showMCPConnection()
	return nil
}

// mcpConnectionShowable reports that the connection window has rows to show.
func (e *MapEditor) mcpConnectionShowable() bool { return len(e.mcp.connectionRows) > 0 }

// mcpConnectionNote is the reason of a failed start, for the menu row.
func (e *MapEditor) mcpConnectionNote() string { return e.mcp.connectionWhy }

// showMCPConnection opens the connection window with the rows and values kept.
func (e *MapEditor) showMCPConnection() {
	if e.mcpConnectionShowable() {
		e.openServerReport(e.mcp.connectionRows, "MCP connection", e.mcp.connectionCopies)
	}
}

// ReportMCPFailure records in the connection window that the MCP server did
// not start, and why.
func (e *MapEditor) ReportMCPFailure(err error) {
	line := e.word("editor.mcp.failed")
	e.SetMCPConnection(line, MCPDetail{Label: line + ": ", Value: err.Error()})
	e.mcp.connectionWhy = line + ": " + err.Error()
}

// MCPDetail is one row of the MCP connection panel: its label and its value.
// Ctrl+C on the row copies the value alone.
type MCPDetail struct{ Label, Value string }

func (e *MapEditor) SetMCPConnection(line string, details ...MCPDetail) {
	e.mcp.connection, e.mcp.connectionWhy = line, ""
	if len(details) == 0 {
		e.mcp.connectionRows, e.mcp.connectionCopies = nil, nil
		e.closeServer()
		return
	}
	rows := make([]InspectionFinding, 0, len(details))
	copies := make([]string, 0, len(details))
	for _, detail := range details {
		rows = append(rows, InspectionFinding{Rule: keyListRule, Text: detail.Label + detail.Value})
		copies = append(copies, detail.Value)
	}
	e.mcp.connectionRows, e.mcp.connectionCopies = rows, copies
	if e.serverShown() {
		e.openServerReport(rows, "MCP connection", copies)
	}
}

// serverShown reports that the MCP server connection window stands.
func (e *MapEditor) serverShown() bool { return e.report.open && e.report.corner }

// serverCovered reports that a window of the popup stack is open, which is
// drawn over the MCP server connection window: Esc closes that window first.
func (e *MapEditor) serverCovered() bool {
	for _, id := range e.popupStack() {
		if id == popList && e.listDocked() {
			continue
		}
		if _, ok := e.popupLayoutOf(id); ok {
			return true
		}
	}
	return false
}

// serverSpec is the MCP server connection window as data: the window
// description of the connection panel, its rows with the chosen one marked,
// the hint of the copy key and the corner the placement store keeps. It
// opens at the top right of the editor window, out of the centre the Map
// window takes.
func (e *MapEditor) serverSpec() (popupSpec, bool) {
	var none popupSpec
	if !e.serverShown() {
		return none, false
	}
	sc := &popupScope{Lists: map[string][]popupScope{}}
	for _, f := range e.report.rows {
		sc.Lists["rows"] = append(sc.Lists["rows"], popupScope{Values: map[string]string{"text": reportLabel(f)}})
	}
	s, _ := mcpConnectionDesc().build(sc, e.word)
	for i := range s.Rows {
		s.Rows[i].Focus = i == e.report.sel
		s.Rows[i].Press = func() { e.report.sel = i }
	}
	s.TitleHelp = e.report.hint
	if s.TitleHelp == "" && len(s.Rows) > 0 {
		s.TitleHelp = e.word("editor.report.copyhint")
	}
	s.Acts.Close = e.closeServer
	s.At, s.Bounds = e.keptCorner(popServer), e.popupBounds()
	e.fitListPopupWidth(popServer, &s)
	e.slackSpec(popServer, &s)
	e.placeSpec(popServer, &s)
	if e.places[popServer].size == (image.Point{}) {
		e.cornerStand(popServer, &s)
	}
	return s, true
}

type EditorAction struct {
	Name  string   `json:"name"`
	Label string   `json:"label"`
	Help  []string `json:"help"`
	Heard bool     `json:"heard"`
}

func (e *MapEditor) EditorActions() []EditorAction {
	out := []EditorAction{}
	for _, row := range editorKeyRows {
		if row.key == "" {
			continue
		}
		lines := []string{}
		for _, h := range row.help {
			line := e.editorSearchText(e.word(h.line.Word))
			if !containsString(lines, line) {
				lines = append(lines, line)
			}
		}
		out = append(out, EditorAction{Name: row.key, Label: row.label, Help: lines, Heard: e.keyRowHeard(&row)})
	}
	return out
}

func (e *MapEditor) keyRowHeard(row *keyRow) bool {
	if e.pathDialog.pending != nil {
		return false
	}
	if row.typing && e.prompt.edits() || !e.prompt.modal() && e.objectTyping() && (row.typing || e.unitWindowShown() && row.unitTyping) {
		return true
	}
	if e.prompt.modal() || e.objectTyping() {
		return row.live == promptHears || row.live == promptFields && (promptTable[e.prompt.kind].step != nil || e.objectTyping() || row.key == "tab" && e.prompt.tabs())
	}
	return true
}

// actAt runs the act of verb the address table has at at.
func (e *MapEditor) actAt(verb, at string) error {
	t, key, _ := targetOf(at)
	v := t.verbs[verb]
	err := v.act(e, key)
	if err != nil && v.need != nil && !v.need(e, key) {
		err = e.notTaken(at, verb, err)
	}
	return err
}

// emptyArgument refuses a text argument given empty, which a command would
// take as left out.
func emptyArgument(tool string, fields map[string]json.RawMessage) error {
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if string(bytes.TrimSpace(fields[key])) == `""` && !lawfulEmpty(tool, key, fields) {
			return fmt.Errorf("empty argument %q; leave it out instead", key)
		}
	}
	return nil
}

// lawfulEmpty reports an argument whose empty text is itself asked for: the
// replacement that deletes, a control's or a variable's empty value and the
// filter that clears the list.
func lawfulEmpty(tool, key string, fields map[string]json.RawMessage) bool {
	var at string
	_ = json.Unmarshal(fields["at"], &at)
	switch key {
	case "replace":
		return tool == "replace_text"
	case "value":
		return tool == "key" && fields["button"] != nil
	case "filter":
		return tool == "read"
	case "name":
		return tool == "set" && strings.Contains(at, "variables/")
	}
	return false
}

func decodeEditorTool(row editorTool, raw json.RawMessage) (editorToolArgs, error) {
	var a editorToolArgs
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return a, fmt.Errorf("arguments must be an object")
	}
	props := row.InputSchema["properties"].(map[string]any)
	for key := range fields {
		if _, ok := props[key]; !ok {
			return a, fmt.Errorf("unknown argument %q", key)
		}
		if bytes.Equal(bytes.TrimSpace(fields[key]), []byte("null")) {
			return a, fmt.Errorf("null argument %q", key)
		}
	}
	for _, key := range row.InputSchema["required"].([]string) {
		if fields[key] == nil {
			return a, fmt.Errorf("missing argument %q", key)
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&a); err != nil {
		return a, err
	}
	if row.Name == "pointer" && a.Action == "drag" && (fields["to_x"] == nil || fields["to_y"] == nil) {
		return a, fmt.Errorf("drag requires to_x and to_y")
	}
	if row.form != nil {
		if _, err := decodeArgs[mapInput](raw, mapKeys(row.form(fields))); err != nil {
			return a, err
		}
	}
	return a, nil
}

func (e *MapEditor) updateMCP() bool {
	m := &e.mcp
	if m.queue == nil {
		return false
	}
	if m.call != nil {
		if m.drawn && len(m.steps) > 0 {
			e.mcpStep()
			m.drawn = false
		}
		return true
	}
	if !reached(m.next, time.Now()) {
		return false
	}
	c := m.queue.Next()
	if c == nil {
		return false
	}
	m.call, m.err, m.read, m.drawn = c, nil, nil, false
	m.args, m.brief, m.saved, m.closed, m.game, m.refused = editorToolArgs{}, nil, "", nil, "", nil
	m.last = "MCP: " + c.Name
	if l := activeFrameLog; l != nil {
		l.mcpStart("mcp " + c.Name)
	}
	for _, row := range m.rows {
		if row.Name != c.Name {
			continue
		}
		m.brief = row.brief
		var fields mapInput
		_ = json.Unmarshal(c.Arguments, &fields)
		if m.err = emptyArgument(row.Name, fields); m.err != nil {
			break
		}
		if row.typed != nil && (row.routed == nil || row.routed(fields)) {
			value, err := row.typed(e, c.Arguments)
			m.err, m.read = err, func(*MapEditor, editorToolArgs) (any, error) { return value, nil }
			break
		}
		m.args, m.err = decodeEditorTool(row, c.Arguments)
		if m.err == nil {
			m.read = row.read
			if c.Name == "key" {
				m.last += " " + m.args.Name
			}
			if row.apply != nil {
				m.err = row.apply(e, m.args)
			}
		}
		break
	}
	if len(m.steps) > 0 {
		e.mcpStep()
	}
	return true
}

func (e *MapEditor) mcpStep() {
	m := &e.mcp
	m.input, m.steps = m.steps[0], m.steps[1:]
	m.cursor = true
	e.Pointer(m.input, time.Now())
}

func (e *MapEditor) CompleteMCPFrame(read func() (image.Image, error)) {
	m := &e.mcp
	if m.call == nil {
		return
	}
	m.drawn = true
	if len(m.steps) > 0 {
		return
	}
	result := editormcp.Result{}
	if m.err != nil {
		result = editormcp.Failure(errors.New(e.refusalText(m.err)))
	} else if m.call.Name == "frame" {
		pic, err := read()
		if err == nil && pic == nil {
			err = fmt.Errorf("window frame is unavailable")
		}
		var b bytes.Buffer
		if err == nil {
			err = png.Encode(&b, pic)
		}
		if err != nil {
			result = editormcp.Failure(err)
		} else {
			result.Content = []editormcp.Content{{Type: "image", MimeType: "image/png", Data: base64.StdEncoding.EncodeToString(b.Bytes())}}
		}
	} else {
		var value any
		var err error
		if m.read != nil {
			value, err = m.read(e, m.args)
			value = addressAnswer(value, "")
		} else if state := e.mcpState(); m.brief != nil && !m.args.Verbose && ownResult(m.call.Name) {
			value = briefState(state, m.brief)
		} else {
			value = state
		}
		if err != nil {
			result = editormcp.Failure(errors.New(e.refusalText(err)))
		} else {
			result = editormcp.Text(value)
		}
	}
	if l := activeFrameLog; l != nil {
		l.mcpEnd()
	}
	m.call.Finish(result)
	m.call = nil
	m.next = time.Now().Add(m.pace)
}

func (e *MapEditor) drawMCP(screen *ebiten.Image) {
	if e.mcp.cursor {
		x, y := float32(e.mcp.input.CursorX), float32(e.mcp.input.CursorY)
		vector.StrokeLine(screen, x-8, y, x+8, y, 2, editorLight, false)
		vector.StrokeLine(screen, x, y-8, x, y+8, 2, editorLight, false)
	}
	e.CompleteMCPFrame(func() (image.Image, error) {
		pic := image.NewRGBA(screen.Bounds())
		screen.ReadPixels(pic.Pix)
		return pic, nil
	})
}

func (e *MapEditor) mcpState() map[string]any {
	path := ""
	if d := e.Document(); d != nil {
		path = d.Source
	}
	fields := e.ObjectFields()
	if e.objectHidden {
		fields = nil
	} else {
		shown := fields[:0]
		for i, f := range fields {
			if e.shownUnitField(i) {
				shown = append(shown, f)
			}
		}
		fields = shown
	}
	report, reportOpen := e.ReportOpen()
	report = append([]InspectionFinding(nil), report...)
	for i := range report {
		report[i].Text = e.mcpDisplay(report[i].Text)
	}
	fieldList, _ := e.fieldStates(fields, true)
	state := map[string]any{
		"status": e.mcpDisplay(e.StatusLine()), "message": e.Message(),
		"panel": e.mcpLines(e.PanelLines()), "popup": e.mcpLines(e.PopupLines()),
		"prompt": e.mcpLines(e.PromptNotes()), "prompt_open": e.prompt.modal(), "prompt_text": e.prompt.path,
		"report": report, "report_open": reportOpen, "groups": e.mcpLines(e.GroupsText()), "tree": e.mcpLines(e.TreeLines()),
		"dropdown": e.mcpLines(e.DropdownChoices()), "catalog_open": e.catalog && !e.recentShown, "recent_maps_open": e.RecentListOpen() && !e.recentList.mods, "recent_mods_open": e.RecentListOpen() && e.recentList.mods, "unit_view": e.UnitWindowMode(), "mode": e.helpScreen(),
		"selection": e.SelectedRecords(), "selected": e.Selected(), "object_fields": fieldList,
		"dirty": e.unsaved(), "path": path, "game": e.gameNow(), "help": e.mcpLines(e.allHelpLines()),
		"mode_help": e.mcpLines(e.helpLines()), "last_call": e.mcp.last, "window": e.window,
		"saved": e.mcp.saved, "report_note": e.mcpDisplay(e.report.note), "home": e.homeReport(),
	}
	if e.mcp.closed != nil {
		state["closed_mod"] = e.mcp.closed
	}
	e.mcpWindowState(state)
	return state
}

func (e *MapEditor) mcpDisplay(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	return e.editorSearchText(s)
}

func (e *MapEditor) mcpLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, s := range lines {
		out[i] = e.mcpDisplay(s)
	}
	return out
}

func (e *MapEditor) mcpCellCheck(a editorToolArgs) error {
	d := e.Document()
	if d == nil || a.X < 0 || a.Y < 0 || a.X >= d.Width || a.Y >= d.Height {
		return fmt.Errorf("cell is outside the open map")
	}
	return nil
}

func (e *MapEditor) mcpMap(a editorToolArgs) (any, error) {
	if err := e.mcpCellCheck(a); err != nil {
		return nil, err
	}
	d := e.Document()
	cell := image.Pt(a.X, a.Y)
	records := map[string][]InspectionRecord{"players": {}, "units": {}, "structures": {}, "loot": {}, "triggers": {}, "other": {}}
	objects := []InspectionRecord{}
	for _, r := range d.Records {
		group := "other"
		switch {
		case r.Kind == KindPlayer:
			group = "players"
		case r.Kind == KindUnit:
			group = "units"
		case r.Kind == KindStructure:
			group = "structures"
		case r.Kind == KindSack:
			group = "loot"
		case r.Kind.Scripted():
			group = "triggers"
		}
		r = e.plainRecord(r)
		records[group] = append(records[group], r)
		if r.Spatial && cell.In(r.footprint()) {
			objects = append(objects, r)
		}
	}
	g := d.Viewer.grid
	n := a.Y*g.Width + a.X
	var tile any
	if n >= 0 && n < len(g.Tiles) {
		tile = g.Tiles[n]
	}
	height, ok := e.cellHeightAt(cell)
	var pass any
	if n < len(d.Passability) {
		pass = e.passArmAt(cell)
	}
	var overlay any
	if n < len(g.Overlay) {
		overlay = g.Overlay[n]
	}
	out := map[string]any{"width": d.Width, "height": d.Height, "playable": PlayableText(d.Playable), "cell": map[string]any{"x": a.X, "y": a.Y, "terrain": tile, "height": height, "height_known": ok, "objects": objects, "overlay": overlay, "passability": pass, "border": e.BorderCell(cell)}}
	if a.Verbose || !ownResult("read") {
		groups := map[string]any{}
		for group, list := range records {
			groups[group] = addressedRows(list, func(r InspectionRecord) RecordRef { return RecordRef{Kind: r.Kind, Index: r.Index} })
		}
		out["records"] = groups
		out["cell"].(map[string]any)["objects"] = addressedRows(objects, func(r InspectionRecord) RecordRef { return RecordRef{Kind: r.Kind, Index: r.Index} })
		if s := d.Script; s != nil {
			node := func(n InspectionScriptNode) RecordRef { return e.recordAtPlace(n.Record) }
			out["script"] = map[string]any{"areas": s.Areas, "conditions": addressedRows(s.Conditions, node), "actions": addressedRows(s.Actions, node),
				"triggers": addressedRows(s.Triggers, func(t InspectionTrigger) RecordRef { return e.recordAtPlace(t.Record) })}
		}
		return out, nil
	}
	counts := map[string]int{}
	for group, list := range records {
		counts[group] = len(list)
	}
	out["record_counts"] = counts
	return out, nil
}

// recordAtPlace is the record at place i of the document.
func (e *MapEditor) recordAtPlace(i int) RecordRef {
	if i < 0 || i >= len(e.doc.Records) {
		return RecordRef{}
	}
	return RecordRef{Kind: e.doc.Records[i].Kind, Index: e.doc.Records[i].Index}
}

// addressedRows are list as rows of an answer, each with the address of the
// record ref names for it.
func addressedRows[T any](list []T, ref func(T) RecordRef) []map[string]any {
	out := []map[string]any{}
	for _, item := range list {
		row := map[string]any{}
		if b, err := json.Marshal(item); err == nil {
			d := json.NewDecoder(bytes.NewReader(b))
			d.UseNumber()
			_ = d.Decode(&row)
		}
		if r := ref(item); r.Kind != "" {
			row["at"] = recordPath(r)
		}
		out = append(out, row)
	}
	return out
}

// mcpBusy refuses a call while the window waits for an answer: it names
// what waits and how a call answers it.
func (e *MapEditor) mcpBusy() error {
	switch {
	case e.pathDialog.pending != nil:
		return fmt.Errorf("the system file dialog is open and waits for the person at the window")
	case e.prompt.modal():
		title := ""
		if s, ok := e.promptSpec(); ok {
			title = e.mcpDisplay(s.Title)
		}
		return fmt.Errorf("the window prompt %q is open: key enter answers it, key escape closes it; state shows it", title)
	case e.toolDraft():
		advice := "key enter keeps the text, key escape drops it"
		switch {
		case e.windowRules().commitField == nil:
			advice = "key with button apply keeps the text, key with button cancel drops it"
		case e.multilineField(e.obj.focus):
			advice = "key tab keeps the text, key escape drops it"
		}
		if e.dropdownOpen() {
			advice = "close the list first with key escape, then " + advice
		}
		return fmt.Errorf("a popup field is being typed: %s", advice)
	}
	return nil
}

// mcpPath answers the window's typed path prompt with path. A path the
// window refuses closes the prompt again, so the next call finds the
// window free; the refusal is the call's error.
func (e *MapEditor) mcpPath(kind pathdialog.Kind, path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("path must not be empty")
	}
	if err := e.mcpBusy(); err != nil {
		return err
	}
	if kind == pathdialog.SaveFile && !e.editable() {
		return fmt.Errorf("no editable map")
	}
	e.rememberCancel()
	e.pathFallback(kind, nil)
	e.TextInput(path)
	err := e.Key("enter")
	if err != nil && e.prompt.open() && (e.prompt.kind == promptSave || e.prompt.kind == promptOpen) {
		e.cancelPopup()
	}
	return err
}

// mcpSave runs a save route for an MCP call. A save that wrote its file
// answers no error; a save that opened the Save As prompt, on a map without
// its own file, closes it and names the save with a path.
func (e *MapEditor) mcpSave(run func() error) error {
	err := run()
	if e.mcp.saved != "" {
		return nil
	}
	if err == nil && e.prompt.open() && e.prompt.kind == promptSave {
		e.cancelPopup()
		return fmt.Errorf("this map has no file of its own yet: save with path takes one")
	}
	return err
}

func (e *MapEditor) mcpPointer(a editorToolArgs) error {
	if math.Abs(a.Wheel) > 1000 {
		return fmt.Errorf("wheel must be between -1000 and 1000")
	}
	if a.Button != "" && a.Button != "left" && a.Button != "right" && a.Button != "middle" {
		return fmt.Errorf("button must be left, right or middle")
	}
	validPoint := func(x, y int) bool { return x >= 0 && y >= 0 && x < e.window.X && y < e.window.Y }
	if !validPoint(a.X, a.Y) {
		return fmt.Errorf("pointer is outside the window")
	}
	if a.Action == "drag" && !validPoint(a.ToX, a.ToY) {
		return fmt.Errorf("drag endpoint is outside the window")
	}
	in := e.mcp.input
	in.CursorX, in.CursorY, in.WheelY, in.Shift, in.Ctrl, in.Alt = a.X, a.Y, 0, a.Shift, a.Ctrl, a.Alt
	button := func(down bool) error {
		switch a.Button {
		case "", "left":
			in.PrimaryDown = down
		case "right":
			in.SecondaryDown = down
		case "middle":
			in.MiddleDown = down
		default:
			return fmt.Errorf("button must be left, right or middle")
		}
		return nil
	}
	steps := []Input{}
	push := func() { steps = append(steps, in) }
	switch a.Action {
	case "move":
		push()
	case "wheel":
		in.WheelY = a.Wheel
		push()
		in.WheelY = 0
	case "press", "release":
		if err := button(a.Action == "press"); err != nil {
			return err
		}
		push()
	case "click", "double_click", "drag":
		if a.Action == "double_click" {
			e.mapClicks.cancelPair()
		}
		if err := button(false); err != nil {
			return err
		}
		push()
		_ = button(true)
		push()
		if a.Action == "drag" {
			for i := 1; i <= 8; i++ {
				in.CursorX = a.X + (a.ToX-a.X)*i/8
				in.CursorY = a.Y + (a.ToY-a.Y)*i/8
				push()
			}
		}
		_ = button(false)
		push()
		if a.Action == "double_click" {
			_ = button(true)
			push()
			_ = button(false)
			push()
		}
	default:
		return fmt.Errorf("unknown pointer action %q", a.Action)
	}
	e.mcp.steps = steps
	return nil
}
