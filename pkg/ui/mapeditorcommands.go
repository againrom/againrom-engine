package ui

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/render/terrain"
	"againrom/pkg/words"
)

// The editor command table. A command is one typed edit of the open map: its
// apply method makes the edit through the host operation the window's own
// route uses and adopts the document the host returns, so the edit enters the
// one undo history. The window's routes call these apply methods with the
// values their controls hold; MCP decodes a command's named arguments with
// the checks the window's controls make and calls the same method. No other
// editor file calls a host operation a command owns (internal/archtest).

// editorChange is what an applied command did: the document it adopted, nil
// when the host changed nothing, the record it names, a group edit's outcome
// and the message page a message command wrote.
type editorChange struct {
	doc    *InspectionDocument
	record *RecordRef
	group  *SelectionEdit
	page   *uint32
	// removed marks a record the command deleted: the reference names
	// where it stood.
	removed bool
	// touched is the cells a height stroke covers, each once.
	touched []image.Point
	// zone is the drop zone a drop-zone command added, moved or deleted.
	zone *zoneChange
	// detail is what a command adds to its result.
	detail map[string]any
	// from is the document the change report compares with when the
	// command showed another open map before its edit.
	from *InspectionDocument
}

// zoneChange is a drop zone a command changed: its index in the map's drop
// zones, its cell, and whether the command deleted it.
type zoneChange struct {
	zone    int
	cell    image.Point
	removed bool
}

// commandArg is one named argument: its JSON schema and whether it is
// required.
type commandArg struct {
	name     string
	schema   map[string]any
	required bool
}

// editorCommand is a row of the table. run decodes MCP arguments and applies
// the command; opens marks the command that opens a map, which needs no
// editable one; window marks a command of the window's own controls and of
// the mod package window, which needs no open map and answers the window's
// state.
type editorCommand struct {
	name, help string
	args       []commandArg
	opens      bool
	window     bool
	// page marks a set at a mod page, which answers the leave question.
	page bool
	run  func(*MapEditor, json.RawMessage) (editorChange, error)
}

// editorReader is a typed read of the open map through the window's readers.
type editorReader struct {
	name, help string
	args       []commandArg
	read       func(*MapEditor, json.RawMessage) (any, error)
}

// argumentError is a refusal of the arguments, before anything is applied.
type argumentError struct{ error }

func typedCommand[A any](name, help string, args []commandArg, decode func(*MapEditor, json.RawMessage) (A, error), apply func(*MapEditor, A) (editorChange, error)) editorCommand {
	return editorCommand{name: name, help: help, args: args, run: func(e *MapEditor, raw json.RawMessage) (editorChange, error) {
		a, err := decode(e, raw)
		if err != nil {
			return editorChange{}, argumentError{err}
		}
		return apply(e, a)
	}}
}

func intArg(help string) map[string]any {
	return map[string]any{"type": "integer", "description": help}
}
func boolArg(help string) map[string]any {
	return map[string]any{"type": "boolean", "description": help}
}
func textArg(help string, enum ...string) map[string]any {
	s := map[string]any{"type": "string", "description": help}
	if len(enum) > 0 {
		s["enum"] = enum
	}
	return s
}

// pairArg is a list of n integers, such as a cell's x,y.
func pairArg(help string, n int) map[string]any {
	return map[string]any{"type": "array", "description": help, "items": map[string]any{"type": "integer"}, "minItems": n, "maxItems": n}
}

func cellsArg(help string) map[string]any {
	return map[string]any{"type": "array", "description": help, "items": pairArg("x,y", 2), "minItems": 1}
}

func req(name string, schema map[string]any) commandArg {
	return commandArg{name: name, schema: schema, required: true}
}
func opt(name string, schema map[string]any) commandArg {
	return commandArg{name: name, schema: schema}
}

// commandSchema is the JSON schema of an argument list.
func commandSchema(args []commandArg) map[string]any {
	props := map[string]any{}
	required := []string{}
	for _, a := range args {
		props[a.name] = a.schema
		if a.required {
			required = append(required, a.name)
		}
	}
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

// decodeArgs reads raw into D: an object whose keys args name, with no null at
// any depth and every required key present.
func decodeArgs[D any](raw json.RawMessage, args []commandArg) (D, error) {
	var d D
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return d, words.Refuse("editor.refusal.arguments_must_object")
	}
	for key := range top {
		known := false
		for _, a := range args {
			known = known || a.name == key
		}
		if !known {
			return d, words.Refuse("editor.refusal.unknown_argument", key)
		}
	}
	for _, a := range args {
		if a.required && top[a.name] == nil {
			return d, words.Refuse("editor.refusal.missing_argument", a.name)
		}
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return d, err
	}
	if hasNull(tree) {
		return d, words.Refuse("editor.refusal.arguments_must_hold_null")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, err
	}
	return d, nil
}

func hasNull(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case map[string]any:
		for _, x := range v {
			if hasNull(x) {
				return true
			}
		}
	case []any:
		for _, x := range v {
			if hasNull(x) {
				return true
			}
		}
	}
	return false
}

// editorCommandRows is the table, in the order a map is built from nothing.
func editorCommandRows() []editorCommand {
	return []editorCommand{
		mapCommand("paint", "Paint a stroke of cells or redraw a whole map. read brushes gives the plane choices. "+
			"At height, set writes value at the first centre alone and slopes to the ground around it, or with flat at every covered cell. "+
			"Without set, mode step adds value once to each covered cell, level brings all to the first centre's height plus value, "+
			"smooth adds value at each centre, fading to the rim, and overlapping centres add up.", append([]commandArg{
			req("plane", textArg("Grid layer", "terrain", "height", "objects", "passability", "bridge", "heights")), opt("cells", cellsArg("Stroke centres in order")),
			opt("whole", boolArg("Redraw terrain or heights using relief options")),
			opt("value", intArg("Class, code, height or delta, passability or bridge bit")), opt("radius", intArg("Cells around each centre")),
			opt("shape", textArg("Stroke or hill shape", "circle", "square", "smooth", "step")), opt("fill", textArg("Terrain fill", "pattern", "random", "variant")),
			opt("variant", intArg("Variant from zero")), opt("pool", map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}),
			opt("mask", textArg("Ground to replace", brushMaskNames()...)), opt("set", boolArg("Set absolute height")), opt("flat", boolArg("Set every covered cell")),
			opt("mode", textArg("Height change", "step", "level", "smooth")), opt("forest", forestArg()), opt("verbose", verboseArg())}, reliefArgs()...)),
		mapCommand("add", "Create at an address: map, zones, a record kind, Stock, box, globals, a recipe at Sack/N or Stock/N, mod, mod/missions, mod/handout or mod/assets/KIND. A verbose read of the address gives the arguments it takes.", []commandArg{
			req("at", textArg("Address")), opt("x", intArg("Cell x")), opt("y", intArg("Cell y")), opt("values", map[string]any{"type": "object"}),
			opt("area", areaArg("Trap or box")), opt("trigger", intArg("Box trigger")), opt("unit", intArg("Stock owner")), opt("structure", intArg("Shop owner")), opt("item", intArg("Recipe item")),
			opt("width", intArg("Map width")), opt("height", intArg("Map height")), opt("altitude", intArg("Initial height")), opt("multiplayer", boolArg("Multiplayer map")), opt("discard", boolArg("Discard unsaved changes")),
			opt("game", textArg("Game of a new map or mod: rom1 or rom2")),
			opt("parts", messagePartsArg()), opt("name", textArg("Trigger name")), opt("once", boolArg("Run once")), opt("conditions", triggerRowsArg(true)), opt("actions", triggerRowsArg(false)),
			opt("id", textArg("Mod id")), opt("title", textArg("Mod title")), opt("open_map", boolArg("Mod of the open map")), opt("path", textArg("Map or file")),
			opt("kind", textArg("Kind of added map", "guest", "replace", "draft")), opt("number", intArg("Mission replaced")), opt("folder", textArg("Folder of maps")),
			opt("after", intArg("Mission a guest follows")), linkClassArg, linkSexArg,
			opt("town", intArg("Town chapter")), opt("building", textArg("Building add key")), opt("mission", intArg("Mission handed out")), opt("npc", intArg("Tavern visitor")),
			opt("fields", addressFieldsArg()), opt("confirmed", boolArg("Answer the question asked"))}),
		mapCommand("set", "Edit at an address: a mod field, row or page batch, mod/missions/KEY, mod/handout/PICK, the popup, a record or a map property. For atomic batches at records or a kind use rule or records. Read the address first.", []commandArg{
			req("at", textArg("Address")), opt("fields", addressFieldsArg()), opt("rows", addressRowsArg()), opt("confirmed", boolArg("Confirm file replacement")),
			opt("apply", boolArg("Popup transaction")), opt("cell", pairArg("Move the record too", 2)), opt("records", recordRefsArg("Explicit records")), opt("rule", recordRuleArg()), opt("dry", boolArg("Preview batch or resize")),
			opt("width", intArg("Resize width")), opt("height", intArg("Resize height")), opt("anchor", textArg("Fixed point", resizeAnchors...)), opt("crop", boolArg("Allow crop")),
			opt("x", intArg("Drop x")), opt("y", intArg("Drop y")), opt("units", map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}), opt("group", intArg("Unit group, -1 allocates")),
			opt("target", textArg("Goal target address")), opt("parts", messagePartsArg()), opt("page", intArg("Message page to attach to an action")), opt("nodes", dialogueNodesArg()),
			opt("name", textArg("Trigger or variable name")), opt("once", boolArg("Run once")), opt("conditions", triggerRowsArg(true)), opt("actions", triggerRowsArg(false)),
			opt("to", intArg("New variable number")), opt("on", boolArg("Switch value")), opt("extend", boolArg("Use extended script")),
			opt("kind", textArg("Mission kind", ModMissionDraft, "guest", "replace", ModMissionCampaign)), opt("number", intArg("Mission number")), opt("after", intArg("Mission it follows")),
			opt("successor", intArg("Next mission")), linkClassArg, linkSexArg}),
		mapCommand("move", "Move at an address: one record or zone to x,y, records or an area by a delta, variables, a mission, or old mod files at mod/assets. At selection a drag can partially succeed.", []commandArg{
			req("at", textArg("Address")), opt("x", intArg("Cell x")), opt("y", intArg("Cell y")), opt("by", pairArg("Delta", 2)), opt("area", areaArg("Move objects")), opt("rule", recordRuleArg()), opt("records", recordRefsArg("Explicit records")), opt("dry", boolArg("Preview batch")),
			opt("number", intArg("Mission number")), opt("step", textArg("Mission row order", "up", "down")), opt("place", textArg("Graph place")), linkClassArg, linkSexArg}),
		mapCommand("remove", "Delete at an address: a record, zone, dialogue, batch, mission or recent entry. At selection keep individual refusals.", []commandArg{
			req("at", textArg("Address")), opt("rule", recordRuleArg()), opt("records", recordRefsArg("Explicit records")), opt("dry", boolArg("Preview batch")), opt("confirmed", boolArg("Answer the question asked"))}),
		mapCommand("copy", "Clone a record or trigger, paste at x,y, copy across tabs, import rows or maps, or export the open map. At records, copy an area between mods.", []commandArg{
			req("at", textArg("Address")), opt("x", intArg("Paste x")), opt("y", intArg("Paste y")), opt("area", areaArg("Copy terrain and records")), opt("rule", recordRuleArg()), opt("records", recordRefsArg("Explicit records")),
			opt("from", intArg("Source tab")), opt("to", intArg("Destination tab")), opt("offset", pairArg("Delta", 2)), opt("triggers", boolArg("Bring local triggers")), opt("dry", boolArg("Preview")),
			opt("from_map", textArg("Key or path")), opt("to_map", textArg("Key or path")),
			opt("players", map[string]any{"type": "object", "description": "Source to target", "additionalProperties": map[string]any{"type": "integer", "minimum": 1}}),
			opt("from_mod", textArg("Other mod folder")), opt("to_mod", textArg("Mod that takes the copy")), opt("maps", stringsArg("Maps to copy")), opt("keys", stringsArg("Rows to copy")),
			opt("rename", map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}}), opt("replace", boolArg("Replace held pictures"))}),
		typedCommand("test_play", "Play the open map (F5) including unsaved edits. Map, file and history stay intact. Report errors block play and open the report. Use hero, party and standard only for the party window. Omit party for its opening selection. Returns cards and rows",
			[]commandArg{opt("hero", intArg("0 man fighter, 1 woman fighter, 2 man mage, 3 woman mage (defaults to last hero chosen)")),
				opt("party", testPartyArg()), opt("standard", boolArg("Only for missions declaring a party. Use that party (defaults to last setting)")),
				opt("confirmed", boolArg("Notice warnings block play unless true (default false)"))},
			(*MapEditor).decodeTestPlay, (*MapEditor).commandTestPlay),
		typedCommand("undo", "Undo the last edit of the history the window shares; redo true redoes the next one", []commandArg{opt("redo", boolArg("Redo"))},
			(*MapEditor).decodeUndo, (*MapEditor).commandHistory),
		windowCommand("replace_text", "Replace across the mod, including closed maps. Preview with dry true for hits, skips and refusals. Undo on the starting tab.",
			append([]commandArg{req("find", textArg("Text or regular expression")), req("replace", textArg("New text, ${1} names a group with regex")), opt("dry", boolArg("Preview only"))}, textOptions()...),
			(*MapEditor).decodeReplaceText, (*MapEditor).commandReplaceText),
		windowCommand("renumber", "Give a mission or a global of the open mod a new number as one edit. kind mission writes the Maps page's number field of its row, as move number at its mod/missions address does: a guest or added mission moves its chain and hand-outs with it and the graph shows it at the new number. kind global moves the Globals page's row (name, start value and notes stay), every script node of every map of the mod that names the global (checks and actions) and every hand-out row whose condition names it, as one undo step; the open map's nodes change in the editor and the other maps of the mod as drafts the next Save writes. A number another global holds or a map names is refused naming it, a number outside the globals' range is refused with the range, a node whose first slot is not a plain number (int, constant, X or Y) refuses the call naming its map, node and slot type, and a map open in another tab that names the global refuses the call. A game saved before the call loads the global at its default value, and the reply's note says so. dry (global only) lists the page row, each map with its node count and the hand-outs, and changes nothing",
			[]commandArg{req("kind", textArg("What is renumbered", "mission", "global")), req("from", intArg("The number it has, as read mod/missions or the Globals page lists it")), req("to", intArg("The number it takes")),
				opt("dry", boolArg("kind global: list what would move and change nothing"))},
			(*MapEditor).decodeRenumber, (*MapEditor).commandRenumber),
	}
}

// stringsArg is a non-empty list of strings.
func stringsArg(help string) map[string]any {
	return map[string]any{"type": "array", "minItems": 1, "description": help, "items": map[string]any{"type": "string"}}
}

const windowVerboseHelp = "Full window state (default false)"

// openArgs, saveArgs and keyArgs are the arguments of the tools of those
// names, whose path, text and key forms the window takes itself.
func openArgs() []commandArg {
	return []commandArg{opt("path", textArg("Map path")), opt("at", textArg("Address")), opt("x", intArg("Cell x")), opt("y", intArg("Cell y")),
		opt("discard", boolArg("Drop unsaved changes")), opt("game", textArg("Game a mod for both games opens in: rom1 or rom2")), opt("verbose", boolArg(windowVerboseHelp))}
}

func saveArgs() []commandArg {
	return []commandArg{opt("at", textArg("mod or mod/package")), opt("path", textArg("Save as this path")), opt("output", textArg("Publish folder")),
		opt("confirmed", boolArg("Answer the question asked")), opt("verbose", boolArg(windowVerboseHelp))}
}

func keyArgs() []commandArg {
	return []commandArg{opt("name", textArg("Window key")), opt("ctrl", boolArg("With Ctrl")), opt("shift", boolArg("With Shift")),
		opt("text", textArg("Text typed into the focused field")), opt("button", textArg("Popup control key")),
		opt("field", textArg("The control's row")), opt("value", textArg("The control's value")), opt("verbose", boolArg(windowVerboseHelp))}
}

// routedCommands run the address forms of open, save and key.
func routedCommands() []editorCommand {
	return []editorCommand{mapCommand("open", "", openArgs()), mapCommand("save", "", saveArgs()),
		windowCommand("key", "", keyArgs(), (*MapEditor).pressed, (*MapEditor).commandPress)}
}

// windowCommand is a row of the window's own controls: it needs no open map
// and answers the window's state.
func windowCommand[A any](name, help string, args []commandArg, decode func(*MapEditor, json.RawMessage) (A, error), apply func(*MapEditor, A) (editorChange, error)) editorCommand {
	c := typedCommand(name, help, args, decode, apply)
	c.window = true
	return c
}

// adopted takes the document a host operation returned.
func (e *MapEditor) adopted(next *InspectionDocument, ref *RecordRef) (editorChange, error) {
	_ = e.adoptEdit(next, nil)
	return editorChange{doc: next, record: ref}, nil
}

// adoptedTerrain takes a document whose terrain the operation redrew.
func (e *MapEditor) adoptedTerrain(next *InspectionDocument) (editorChange, error) {
	_ = e.adoptDocument(next, nil, true)
	return editorChange{doc: next}, nil
}

var errNoEditHost = words.Refuse("editor.refusal.map_cannot_take_edit")

// commandNewMap opens the new map of source; with discard it answers the
// unsaved-changes question as its open button does.
func (e *MapEditor) commandNewMap(source string, discard bool) (editorChange, error) {
	before := e.doc
	err := e.Open(source)
	if err == nil && discard {
		err = e.discardLeave()
	}
	ch := editorChange{}
	if e.doc != before {
		ch.doc = e.doc
	}
	return ch, err
}

// InspectionImportNote is implemented by edits whose host can take a class of
// the other game into the mod. ImportNote answers once what the last edit
// took: the row it made, or the row it used.
type InspectionImportNote interface {
	ImportNote() string
}

// saysImport puts what the edit of ch took from the other game on the status
// line and into the command's result.
func (e *MapEditor) saysImport(ch *editorChange) {
	host, ok := Seam[InspectionImportNote](e.modEdits())
	if !ok {
		return
	}
	if note := host.ImportNote(); note != "" {
		ch.detail = map[string]any{importNoteKey: note}
		e.message = note
	}
}

// importNoteKey is the result's key of what an edit took from the other game.
const importNoteKey = "import"

func (e *MapEditor) commandPaint(op BrushStroke) (editorChange, error) {
	host := e.brushHost()
	if host == nil {
		return editorChange{}, errNoEditHost
	}
	var touched []image.Point
	if op.Plane == BrushPlaneHeight {
		touched = host.BrushCells(op)
	}
	next, err := host.Paint(op)
	if err != nil {
		return editorChange{}, err
	}
	ch, err := e.adoptedTerrain(next)
	ch.touched = touched
	e.saysImport(&ch)
	return ch, err
}

func (e *MapEditor) commandAddRecord(rec InspectionNewRecord) (editorChange, error) {
	host, ok := e.addHost()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := host.AddRecord(rec)
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	if next != nil {
		ref = &next.AddedRecord
	}
	ch, err := e.adopted(next, ref)
	e.saysImport(&ch)
	return ch, err
}

// fieldEdit is one field of a record: a number, or a text when Text.
type fieldEdit struct {
	Kind  RecordKind
	Index int
	Value InspectionFieldValue
}

func (e *MapEditor) commandSetField(f fieldEdit) (editorChange, error) {
	var next *InspectionDocument
	var err error
	if f.Value.Text {
		host, ok := Seam[InspectionTextFields](e.doc.Edits)
		if !ok {
			return editorChange{}, words.Refuse("editor.refusal.host_cannot_edit_text")
		}
		next, err = host.SetTextField(f.Kind, f.Index, f.Value.Key, f.Value.TextValue)
	} else {
		next, err = e.doc.Edits.SetField(f.Kind, f.Index, f.Value.Key, f.Value.Value)
	}
	if err != nil {
		return editorChange{}, err
	}
	return e.adopted(next, &RecordRef{Kind: f.Kind, Index: f.Index})
}

// recordFields is several fields of one record and, for the object popup, the
// cell it moves to.
type recordFields struct {
	Kind   RecordKind
	Index  int
	Values []InspectionFieldValue
	Move   *image.Point
}

func (e *MapEditor) commandSetFields(o recordFields) (editorChange, error) {
	next, err := e.setFields(o.Kind, o.Index, o.Values)
	if err != nil {
		return editorChange{}, err
	}
	return e.adopted(next, &RecordRef{Kind: o.Kind, Index: o.Index})
}

func (e *MapEditor) commandSetObject(o recordFields) (editorChange, error) {
	var next *InspectionDocument
	var err error
	if host, ok := Seam[InspectionObjectSet](e.doc.Edits); ok {
		next, err = host.SetObject(o.Kind, o.Index, o.Values, o.Move)
	} else if o.Move != nil {
		next, err = e.doc.Edits.Move(o.Kind, o.Index, *o.Move)
	} else {
		next, err = e.setFields(o.Kind, o.Index, o.Values)
	}
	if err != nil {
		return editorChange{}, err
	}
	return e.adopted(next, &RecordRef{Kind: o.Kind, Index: o.Index})
}

// setFields writes values through the host's one-edit seam, or field by
// field on a host without it.
func (e *MapEditor) setFields(kind RecordKind, index int, values []InspectionFieldValue) (*InspectionDocument, error) {
	if host, ok := Seam[InspectionFieldSet](e.doc.Edits); ok {
		return host.SetFields(kind, index, values)
	}
	var next *InspectionDocument
	for _, v := range values {
		var d *InspectionDocument
		var err error
		if v.Text {
			host, ok := Seam[InspectionTextFields](e.doc.Edits)
			if !ok {
				return nil, words.Refuse("editor.refusal.host_cannot_edit_text")
			}
			d, err = host.SetTextField(kind, index, v.Key, v.TextValue)
		} else {
			d, err = e.doc.Edits.SetField(kind, index, v.Key, v.Value)
		}
		if err != nil {
			return next, err
		}
		if d != nil {
			next = d
		}
	}
	return next, nil
}

// recordAt is a record and the cell a command takes it to.
type recordAt struct {
	Ref  RecordRef
	Cell image.Point
}

func (e *MapEditor) commandMove(m recordAt) (editorChange, error) {
	next, err := e.doc.Edits.Move(m.Ref.Kind, m.Ref.Index, m.Cell)
	if err != nil {
		return editorChange{}, err
	}
	return e.adopted(next, &m.Ref)
}

func (e *MapEditor) commandClone(m recordAt) (editorChange, error) {
	next, err := e.doc.Edits.Clone(m.Ref.Kind, m.Ref.Index, m.Cell)
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	if next != nil {
		ref = newestOf(next, m.Ref.Kind)
	}
	return e.adopted(next, ref)
}

// newestOf is the record of kind with the highest index in d.
func newestOf(d *InspectionDocument, kind RecordKind) *RecordRef {
	var out *RecordRef
	for _, r := range d.Records {
		if r.Kind == kind && (out == nil || r.Index > out.Index) {
			out = &RecordRef{Kind: kind, Index: r.Index}
		}
	}
	return out
}

func (e *MapEditor) commandDelete(ref RecordRef) (editorChange, error) {
	next, err := e.doc.Edits.Delete(ref.Kind, ref.Index)
	if err != nil {
		return editorChange{}, err
	}
	ch, err := e.adopted(next, &ref)
	ch.removed = true
	return ch, err
}

func (e *MapEditor) commandSetDropCell(cell image.Point) (editorChange, error) {
	s, ok := e.script()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := s.SetDropCell(cell)
	if err != nil {
		return editorChange{}, err
	}
	return e.adopted(next, nil)
}

// zoneAt is drop zone Zone and the cell it takes.
type zoneAt struct {
	Zone int
	Cell image.Point
}

func (e *MapEditor) commandAddDropZone(cell image.Point) (editorChange, error) {
	z, ok := e.dropZones()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := z.AddDropZone(cell)
	if err != nil {
		return editorChange{}, err
	}
	ch, err := e.adopted(next, nil)
	if next != nil {
		ch.zone = &zoneChange{zone: slices.Index(next.Drops, cell), cell: cell}
	}
	return ch, err
}

func (e *MapEditor) commandMoveDropZone(m zoneAt) (editorChange, error) {
	z, ok := e.dropZones()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := z.MoveDropZone(m.Zone, m.Cell)
	if err != nil {
		return editorChange{}, err
	}
	ch, err := e.adopted(next, nil)
	ch.zone = &zoneChange{zone: m.Zone, cell: m.Cell}
	return ch, err
}

func (e *MapEditor) commandDeleteDropZone(zone int) (editorChange, error) {
	z, ok := e.dropZones()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	var cell image.Point
	if zone >= 0 && zone < len(e.doc.Drops) {
		cell = e.doc.Drops[zone]
	}
	next, err := z.DeleteDropZone(zone)
	if err != nil {
		return editorChange{}, err
	}
	ch, err := e.adopted(next, nil)
	ch.zone = &zoneChange{zone: zone, cell: cell, removed: true}
	return ch, err
}

func (e *MapEditor) commandWriteTrigger(t WizardTrigger) (editorChange, error) {
	host, ok := Seam[InspectionTriggerWizard](e.doc.Edits)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	next, err := host.WriteTrigger(t)
	if err != nil {
		return editorChange{}, err
	}
	var ref *RecordRef
	if next != nil && next.Script != nil {
		index := t.Index
		if index < 0 {
			index = len(next.Script.Triggers) - 1
		}
		if index >= 0 && index < len(next.Script.Triggers) {
			ref = &RecordRef{Kind: KindTrigger, Index: index}
		}
	}
	return e.adopted(next, ref)
}

// commandScriptForm moves the map's triggers into the Againrom script record,
// or with fold back into type-7 records, as one edit.
func (e *MapEditor) commandScriptForm(fold bool) (editorChange, error) {
	host, ok := Seam[InspectionScriptForm](e.doc.Edits)
	if !ok {
		return editorChange{}, errNoEditHost
	}
	move := host.ExtendScript
	if fold {
		move = host.FoldScript
	}
	kind, index := e.selectedRecord()
	doc, err := move()
	if err != nil {
		return editorChange{}, err
	}
	change, err := e.adopted(doc, nil)
	// The form moves the trigger records, whose keys are their places: the
	// record shown is found again by kind and position.
	if index >= 0 && e.selected < 0 {
		e.selected = e.linkedRecord(RecordRef{Kind: kind, Index: index})
	}
	return change, err
}

// textsInside is the Texts inside the map switch's new state; Extend answers
// the extended map question an original map asks first.
type textsInside struct {
	On, Extend bool
}

// commandSetTextsInside sets the switch, which takes no undo step. On an
// original map the host answers *ScriptFormNeeded; with Extend the map is
// extended first as one edit, as the question's Yes does.
func (e *MapEditor) commandSetTextsInside(t textsInside) (editorChange, error) {
	host, ok := e.textsInsideHost()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	err := host.SetTextsInside(t.On)
	var need *ScriptFormNeeded
	var ch editorChange
	if errors.As(err, &need) && t.Extend {
		if ch, err = e.commandScriptForm(false); err != nil {
			return editorChange{}, err
		}
		if host, ok = e.textsInsideHost(); !ok {
			return editorChange{}, errNoEditHost
		}
		err = host.SetTextsInside(t.On)
	}
	if err != nil {
		return editorChange{}, err
	}
	ch.detail = map[string]any{"texts_inside": host.TextsInside()}
	return ch, nil
}

// mapField is one map property: its field group, key and typed value.
type mapField struct {
	Scope, Key, Value string
}

// commandAddGlobal adds a global to the open mod through the Globals page's
// own adder and returns the document it reads the mod's globals from; the
// shown window and its rows stay as they are.
func (e *MapEditor) commandAddGlobal() (*InspectionDocument, error) {
	host, ok := e.workspace()
	if !ok {
		return nil, errNoEditHost
	}
	return host.SetWorkspaceField(ModGlobalsScope, GlobalNewKey, "")
}

func (e *MapEditor) commandSetMapField(f mapField) (editorChange, error) {
	ch, err := e.setMapField(f)
	if err == nil {
		e.saysImport(&ch)
	}
	return ch, err
}

func (e *MapEditor) setMapField(f mapField) (editorChange, error) {
	host, ok := e.workspace()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	game := e.gameNow()
	next, err := host.SetWorkspaceField(f.Scope, f.Key, f.Value)
	if e.gameNow() != game {
		// A mod of the other game opened: no map open is one of it.
		e.closeMaps()
		return editorChange{}, err
	}
	var open *MapOpen
	if errors.As(err, &open) && e.showOpenEdits(open.Edits) {
		// The map is open: its tab is shown, and the field is set there.
		if host, ok = e.workspace(); !ok {
			return editorChange{}, nil
		}
		next, err = host.SetWorkspaceField(f.Scope, f.Key, f.Value)
	}
	var ask *WorkspaceConfirmation
	if err != nil && !(next != nil && errors.As(err, &ask)) {
		return editorChange{}, err
	}
	if err == nil && f.Scope == "pages" {
		// A page edit can change the texts the mod window's fields show.
		e.refreshModFields()
	}
	if next != nil && e.doc != nil && next.Edits != e.doc.Edits {
		if checkErr := checkOpened(next); checkErr != nil {
			return editorChange{}, checkErr
		}
		if _, ok := e.mapSet(); ok && f.Scope == "package" && (f.Key == "source" || f.Key == "map" || f.Key == ModMapOpenKey) {
			// Another mission's map opens beside the open maps.
			if addErr := e.addOpenMap(next); addErr != nil {
				return editorChange{}, addErr
			}
			return editorChange{doc: next}, err
		}
		// Another mod opened: its map is the one map open.
		e.openMaps, e.shownMap, e.leaveQueue = nil, 0, nil
		e.saveStatus = saveNotice{}
		defer e.nameOpenMaps(nil)
	}
	defer e.mergeOpenMaps()
	if e.doc == nil {
		// An explicit map choice can open the first tab.
		if next == nil {
			return editorChange{}, err
		}
		if checkErr := checkOpened(next); checkErr != nil {
			return editorChange{}, checkErr
		}
		e.showOpened(next)
		return editorChange{doc: next}, err
	}
	change, adoptErr := e.adopted(next, nil)
	if adoptErr != nil {
		return editorChange{}, adoptErr
	}
	return change, err
}

// wholeMap is a whole-map redraw: heights as Relief says when Heights, else
// terrain.
type wholeMap struct {
	Heights bool
	Relief  Relief
}

func (e *MapEditor) commandRandomize(w wholeMap) (editorChange, error) {
	h, ok := e.wholeMapHost()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	run := h.RandomTerrain
	if w.Heights {
		run = func() (*InspectionDocument, error) { return h.RandomHeights(w.Relief) }
	}
	next, err := run()
	if err != nil {
		return editorChange{}, err
	}
	return e.adoptedTerrain(next)
}

// resizeAnchors are the anchors a resize takes, row by row: anchor i keeps
// the old cells at column i%3 and row i/3 of MapResize's anchor.
var resizeAnchors = []string{"top-left", "top", "top-right", "left", "center", "right", "bottom-left", "bottom", "bottom-right"}

// cutOf answers, without changing the map, what a cut to r's sides would
// remove and leave, and whether it is to be asked about: not where the resize
// only grows or leaves nothing outside.
func (e *MapEditor) cutOf(r MapResize) (rep MapResizeReport, asks bool, err error) {
	h, ok := e.wholeMapHost()
	if !ok || r.Width >= e.doc.Width && r.Height >= e.doc.Height {
		return rep, false, nil
	}
	r.Dry = true
	if rep, _, err = h.ResizeMap(r); err != nil || len(rep.Outside) == 0 {
		return rep, false, err
	}
	r.Crop = true
	rep, _, err = h.ResizeMap(r)
	return rep, err == nil, err
}

func (e *MapEditor) commandResizeMap(r MapResize) (editorChange, error) {
	h, ok := e.wholeMapHost()
	if !ok {
		return editorChange{}, errNoEditHost
	}
	rep, next, err := h.ResizeMap(r)
	if err != nil {
		return editorChange{}, err
	}
	rows := func(list []MapResizeRecord) []map[string]any {
		records, scenery := SplitResizeScenery(list)
		out := make([]map[string]any, len(records), len(records)+1)
		for i, it := range records {
			out[i] = map[string]any{"kind": it.Kind, "index": it.Index}
			if !it.Cellless {
				out[i]["from"], out[i]["to"] = []int{it.From.X, it.From.Y}, []int{it.To.X, it.To.Y}
			}
		}
		if scenery > 0 {
			out = append(out, map[string]any{"kind": KindScenery, "count": scenery})
		}
		return out
	}
	detail := map[string]any{"anchor": resizeAnchors[3*r.Anchor.Y+r.Anchor.X], "offset": []int{rep.Offset.X, rep.Offset.Y},
		"moved": rows(rep.Moved), "removed": rows(rep.Removed), "stays": rows(rep.Stays)}
	if r.Dry {
		detail["dry"], detail["outside"] = true, rows(rep.Outside)
		detail["message"] = e.mcpDisplay(rep.OutsideMessage)
		return editorChange{detail: detail}, nil
	}
	if next == nil {
		return editorChange{detail: detail}, nil
	}
	ch, err := e.adoptedTerrain(next)
	ch.detail = detail
	return ch, err
}

// historyHost is the edits Undo and Redo step: the mod window's while it is
// the window worked in, else the map's; nil for none.
func (e *MapEditor) historyHost() InspectionEdits {
	if e.windowRules().scope != nil {
		host, _ := e.modEdits().(InspectionEdits)
		return host
	}
	if e.editable() {
		return e.doc.Edits
	}
	return nil
}

// canStep reports that Undo, or Redo, has a step to take.
func (e *MapEditor) canStep(redo bool) bool {
	host := e.historyHost()
	if host == nil {
		return false
	}
	if redo {
		return host.CanRedo()
	}
	return host.CanUndo()
}

// commandHistory is the window's Undo, or its Redo: it leaves a drag or a
// pick, takes one history step when there is one, and keeps the open message
// page on a page the map still holds.
func (e *MapEditor) commandHistory(redo bool) (editorChange, error) {
	e.leave(leaveDrag | leavePick)
	if !e.canStep(redo) {
		return editorChange{}, nil
	}
	host := e.historyHost()
	var next *InspectionDocument
	var err error
	if redo {
		next, err = host.Redo()
	} else {
		next, err = host.Undo()
	}
	if e.doc == nil {
		return editorChange{}, err
	}
	if err != nil {
		return editorChange{}, err
	}
	ch, _ := e.adopted(next, nil)
	e.refreshMessagePage()
	e.mergeOpenMaps()
	return ch, nil
}

// The decoders: MCP arguments to a command's values, with the checks the
// window's controls make before they call the command.

// mapOpening is a map to open and whether its open drops unsaved changes.
type mapOpening struct {
	source  string
	discard bool
}

func (e *MapEditor) decodeNewMap(raw json.RawMessage) (mapOpening, error) {
	a, err := decodeArgs[struct {
		Width, Height int
		Altitude      *int
		Multiplayer   bool
		Discard       bool
		Game          string
	}](raw, mapKeys(newMapKeys))
	if err != nil {
		return mapOpening{}, err
	}
	if a.Width <= 0 || a.Height <= 0 {
		return mapOpening{}, words.Refuse("editor.refusal.width_height_must_positive")
	}
	h := NewMapDefaultAltitude
	if a.Altitude != nil {
		var ok bool
		if h, ok = newAltitude(strconv.Itoa(*a.Altitude)); !ok {
			return mapOpening{}, words.Refuse("editor.refusal.altitude_must", NewMapTopAltitude)
		}
	}
	game, err := e.takeNewGame(a.Game)
	if err != nil {
		return mapOpening{}, err
	}
	source := newMapAltitudeSource(e.ownSource(NewMapOfGame(game, fmt.Sprintf("%dx%d", a.Width, a.Height))), h)
	if a.Multiplayer {
		source += NewMapMultiplayer
	}
	return mapOpening{source: source, discard: a.Discard}, nil
}

// editorCommandArgs is the argument list of the command named name.
func editorCommandArgs(name string) []commandArg {
	for _, c := range append(editorCommandRows(), routedCommands()...) {
		if c.name == name {
			return c.args
		}
	}
	for _, r := range editorReaders() {
		if r.name == name {
			return r.args
		}
	}
	return nil
}

// cellOn is x,y as a cell of the open map.
func (e *MapEditor) cellOn(x, y int) (image.Point, error) {
	c := image.Pt(x, y)
	if e.doc == nil || !c.In(image.Rect(0, 0, e.doc.Width, e.doc.Height)) {
		return c, words.Refuse("editor.refusal.cell_outside_this_map", x, y)
	}
	return c, nil
}

func (e *MapEditor) decodePaint(raw json.RawMessage) (BrushStroke, error) {
	a, err := decodeArgs[struct {
		Plane, Shape, Fill, Mode, Mask string
		Cells                          [][]int
		Pool                           []int
		Value, Radius, Variant         int
		Set, Flat                      bool
		Forest                         *forestArgs
	}](raw, mapKeys("plane cells ?value ?radius ?shape ?fill ?variant ?pool ?mask ?set ?flat ?mode ?forest"))
	if err != nil {
		return BrushStroke{}, err
	}
	host := e.brushHost()
	if host == nil {
		return BrushStroke{}, errNoEditHost
	}
	op := BrushStroke{Value: a.Value, Radius: a.Radius, Set: a.Set, Flat: a.Flat}
	if a.Radius < 0 || a.Radius > host.BrushMaxRadius() {
		return op, words.Refuse("editor.refusal.radius_must", host.BrushMaxRadius())
	}
	for _, c := range a.Cells {
		if len(c) != 2 {
			return op, words.Refuse("editor.refusal.cell_two_integers_x_y")
		}
		cell, err := e.cellOn(c[0], c[1])
		if err != nil {
			return op, err
		}
		op.Cells = append(op.Cells, cell)
	}
	if len(op.Cells) == 0 {
		return op, words.Refuse("editor.refusal.cells_must_name_least")
	}
	shapes := map[string]BrushShape{"": BrushCircle, "circle": BrushCircle, "square": BrushSquare}
	shape, ok := shapes[a.Shape]
	if !ok {
		return op, words.Refuse("editor.refusal.shape_must_circle_square")
	}
	op.Shape = shape
	if (a.Fill != "" || a.Variant != 0 || a.Pool != nil || a.Mask != "") && a.Plane != "terrain" || (a.Set || a.Flat || a.Mode != "") && a.Plane != "height" || a.Forest != nil && a.Plane != "objects" || a.Shape != "" && a.Plane == "bridge" {
		return op, words.Refuse("editor.refusal.fill_variant_terrain_arguments")
	}
	switch a.Plane {
	case "bridge":
		op.Plane = BrushPlaneBridge
		if a.Value != 0 && a.Value != 1 {
			return op, words.Refuse("editor.refusal.bridge_value_lay_bridge")
		}
	case "terrain":
		op.Plane = BrushPlaneTerrain
		known := false
		for _, t := range host.BrushTerrains() {
			known = known || t.Class == a.Value
		}
		if !known {
			return op, words.Refuse("editor.refusal.terrain_class_brushes_list", a.Value)
		}
		fills := map[string]BrushFillMode{"": BrushFillPattern, "pattern": BrushFillPattern, "random": BrushFillRandom, "variant": BrushFillVariant}
		mode, ok := fills[a.Fill]
		if !ok {
			return op, words.Refuse("editor.refusal.fill_must_pattern_random")
		}
		op.Fill = BrushFill{Mode: mode, Variant: a.Variant}
		n := 1
		if f, ok := Seam[InspectionBrushFill](e.doc.Edits); ok {
			n = f.BrushVariants(a.Value)
		}
		if mode == BrushFillVariant && (a.Variant < 0 || a.Variant >= n) {
			return op, words.Refuse("editor.refusal.variant_must", n-1)
		}
		for _, v := range a.Pool {
			if v < 0 || v >= min(n, 64) {
				return op, words.Refuse("editor.refusal.pool_must", min(n, 64)-1)
			}
			op.Fill.Pool |= 1 << v
		}
		mask := slices.Index(brushMaskNames(), cmp.Or(a.Mask, brushMasks[BrushMaskAll].name))
		if mask < 0 {
			return op, words.Refuse("editor.refusal.mask_must")
		}
		op.Mask = BrushMask(mask)
	case "height":
		op.Plane = BrushPlaneHeight
		modes := map[string]BrushHeightMode{"": HeightModeStep, "step": HeightModeStep, "level": HeightModeLevel, "smooth": HeightModeSmooth}
		if op.Mode, ok = modes[a.Mode]; !ok {
			return op, words.Refuse("editor.refusal.mode_must_step_level")
		}
		if a.Flat && !a.Set || a.Mode != "" && a.Set {
			return op, words.Refuse("editor.refusal.flat_needs_set_mode")
		}
		if a.Set && (a.Value < 0 || a.Value > 255) || !a.Set && (a.Value == 0 || a.Value < -brushMaxStrength || a.Value > brushMaxStrength) {
			return op, words.Refuse("editor.refusal.set_height_height_change", brushMaxStrength, brushMaxStrength)
		}
	case "objects":
		op.Plane = BrushPlaneObjects
		known := false
		for _, o := range host.BrushObjects() {
			known = known || o.Code == a.Value
		}
		if !known {
			return op, words.Refuse("editor.refusal.object_code_brushes_list", a.Value)
		}
		if a.Forest != nil {
			if a.Value != 0 {
				return op, words.Refuse("editor.refusal.forest_stroke_takes_forest")
			}
			if op.Forest, err = e.forestOf(*a.Forest); err != nil {
				return op, err
			}
		}
	case "passability":
		op.Plane = BrushPlanePassability
		if a.Value != 0 && a.Value != 1 {
			return op, words.Refuse("editor.refusal.passability_value_close_cell")
		}
	default:
		return op, words.Refuse("editor.refusal.plane_must_terrain_height")
	}
	return op, nil
}

// addCommandKinds are the kinds add takes: each kind with steps
// (addKindForms), then the script kinds; the command's schema lists them
// all, and each install's host offers its own.
func addCommandKinds() []RecordKind {
	var out []RecordKind
	for _, k := range addKindForms {
		if len(k.Steps) > 0 {
			out = append(out, k.Kind)
		}
	}
	return append(out, KindAction, KindCondition, KindMessage)
}

// decodeAddRecord is a record its kind's steps assemble, or for a
// Message the message editor's first Apply: an action showing a new page.
func (e *MapEditor) decodeAddRecord(raw json.RawMessage) (addValue, error) {
	a, err := decodeArgs[struct {
		Kind   RecordKind
		X, Y   *int
		Values map[string]json.RawMessage
		Parts  []messagePartArgs
		Area   []int
	}](raw, mapKeys("kind ?x ?y ?area ?parts ?values"))
	if err != nil {
		return addValue{}, err
	}
	if a.Area != nil {
		if a.Kind != KindEnchantment || a.X != nil || a.Y != nil || a.Parts != nil {
			return addValue{}, words.Refuse("editor.refusal.area_enchantment_given_instead")
		}
		rec, err := e.trapAreaOf(a.Area, a.Values)
		return addValue{record: rec}, err
	}
	if a.Kind != KindMessage {
		if a.Parts != nil {
			return addValue{}, words.Refuse("editor.refusal.parts_message")
		}
		rec, err := e.newRecordOf(a.Kind, a.X, a.Y, a.Values, nil)
		return addValue{record: rec}, err
	}
	host, ok := Seam[InspectionMessages](e.doc.Edits)
	if !ok {
		return addValue{}, errNoEditHost
	}
	if a.X != nil || a.Y != nil || a.Values != nil || a.Parts == nil {
		return addValue{}, words.Refuse("editor.refusal.message_takes_parts_alone")
	}
	parts, units, err := e.messageParts(host, NewMessagePage, a.Parts)
	return addValue{message: &messageWrite{Owner: &InspectionMessageOwner{Kind: KindMessage}, Page: NewMessagePage, Parts: parts, Units: units}}, err
}

// addStepSeen is one step as newRecordOf walked it: the host's offer, whether
// the step is left out, and the host's refusal of its value.
type addStepSeen func(st addStep, offer InspectionNewStep, skipped bool, refused error)

// newRecordOf is the record kind's steps (addKindForms) assemble with the given
// values, the one assembly the palettes place through: addOffer gives each
// step's offer and skip, each step takes its value or the host's default,
// each value passes the host's check of its step, and addRecord assembles
// the record. With seen it reads instead of refusing: a missing cell or
// many value is left out and a refused value is reported to seen.
func (e *MapEditor) newRecordOf(kind RecordKind, x, y *int, values map[string]json.RawMessage, seen addStepSeen) (InspectionNewRecord, error) {
	row, ok := addKindOf(kind)
	host, hok := e.addHost()
	if !ok || !hok || kind == KindMessage || !e.offersKind(kind) {
		return InspectionNewRecord{}, words.Refuse("editor.refusal.add_record_adds_no", kind)
	}
	r := &addRun{kind: kind}
	r.setSteps(row.Steps)
	used, onCell := map[string]bool{}, false
	check := func(i int, offer InspectionNewStep) error {
		err := host.CheckNewRecord(e.addRecord(r, i+1), r.steps[i].Key)
		if seen != nil {
			seen(r.steps[i], offer, false, err)
			return nil
		}
		return err
	}
	for i, st := range r.steps {
		if st.Control == addCell {
			onCell = true
			if x == nil || y == nil {
				if seen != nil {
					seen(st, InspectionNewStep{}, false, nil)
					continue
				}
				return InspectionNewRecord{}, words.Refuse("editor.refusal.needs_x_y", kind)
			}
			c, err := e.cellOn(*x, *y)
			if err != nil {
				return InspectionNewRecord{}, err
			}
			r.texts[i] = fmt.Sprintf("%d,%d", c.X, c.Y)
			if err := check(i, InspectionNewStep{}); err != nil {
				return InspectionNewRecord{}, err
			}
			continue
		}
		var offer InspectionNewStep
		offer, r.skip[i] = e.addOffer(host, r, i)
		given, has := values[st.Key]
		used[st.Key] = true
		if r.skip[i] {
			if has {
				return InspectionNewRecord{}, words.Refuse("editor.refusal.step_asked", st.Key, kind)
			}
			if seen != nil {
				seen(st, offer, true, nil)
			}
			continue
		}
		if st.Given && !has {
			r.skip[i] = true
			if seen != nil {
				seen(st, offer, false, nil)
			}
			continue
		}
		r.texts[i] = addDefault(st, offer)
		switch st.Control {
		case addName:
			if has && json.Unmarshal(given, &r.texts[i]) != nil {
				return InspectionNewRecord{}, words.Refuse("editor.refusal.step_takes_text", st.Key)
			}
		case addMany:
			var many []int64
			var one int64
			switch {
			case !has && seen != nil:
				seen(st, offer, false, nil)
				continue
			case !has:
				return InspectionNewRecord{}, words.Refuse("editor.refusal.step_needs_least_one", st.Key)
			case json.Unmarshal(given, &one) == nil:
				many = []int64{one}
			case json.Unmarshal(given, &many) != nil || len(many) == 0:
				return InspectionNewRecord{}, words.Refuse("editor.refusal.step_takes_integer_list", st.Key)
			}
			for _, v := range many {
				r.many[i] = append(r.many[i], v)
				if err := check(i, offer); err != nil {
					return InspectionNewRecord{}, err
				}
			}
			continue
		default:
			v := offer.Value
			if has && json.Unmarshal(given, &v) != nil {
				return InspectionNewRecord{}, words.Refuse("editor.refusal.step_takes_integer", st.Key)
			}
			r.texts[i] = strconv.FormatInt(v, 10)
		}
		if err := check(i, offer); err != nil {
			return InspectionNewRecord{}, err
		}
	}
	for key := range values {
		if !used[key] {
			return InspectionNewRecord{}, words.Refuse("editor.refusal.has_no_step", kind, key)
		}
	}
	if (x != nil || y != nil) && !onCell {
		return InspectionNewRecord{}, words.Refuse("editor.refusal.stands_no_cell", kind)
	}
	return e.addRecord(r, len(r.steps)), nil
}

// recordOf is the open document's record ref names.
func (e *MapEditor) recordOf(kind RecordKind, index int) (InspectionRecord, error) {
	if e.doc != nil {
		for _, r := range e.doc.Records {
			if r.Kind == kind && r.Index == index {
				return r, nil
			}
		}
	}
	return InspectionRecord{}, words.Refuse("editor.refusal.map_has_no_record", kind, index)
}

// fieldValue is the value of field key of a record: a number, or a text for
// a text field, checked against the record's fields as the popup offers them.
// A number passes the window's fieldNumber as the field prompt's text: no
// value in an inheriting field is its empty text and inherits, and a 0 that
// the field stores as inherited is refused with the prompt's words.
func (e *MapEditor) fieldValue(kind RecordKind, index int, key string, value *int64, text *string) (InspectionFieldValue, error) {
	if _, err := e.recordOf(kind, index); err != nil {
		return InspectionFieldValue{}, err
	}
	for _, f := range e.doc.Edits.Fields(kind, index) {
		if f.Key != key || f.Action {
			continue
		}
		switch {
		case f.ReadOnly:
			return InspectionFieldValue{}, words.Refuse("editor.refusal.field_read_only", key)
		case f.Text && text == nil, f.Text && value != nil:
			return InspectionFieldValue{}, words.Refuse("editor.refusal.field_takes_text", key)
		case !f.Text && value == nil && !f.Inherit, !f.Text && text != nil:
			return InspectionFieldValue{}, words.Refuse("editor.refusal.field_takes_number_value", key)
		case f.Text:
			return InspectionFieldValue{Key: key, Text: true, TextValue: *text}, nil
		case value != nil && newRecordRowOf(*value) != nil:
			return InspectionFieldValue{}, errors.New(newRecordRowOf(*value).refusal)
		}
		typed := ""
		if value != nil {
			typed = strconv.FormatInt(*value, 10)
		}
		n, err := fieldNumber(f, typed)
		if err != nil {
			return InspectionFieldValue{}, errors.New(e.fieldNumberNote(f, err))
		}
		return InspectionFieldValue{Key: key, Value: n}, nil
	}
	return InspectionFieldValue{}, words.Refuse("editor.refusal.has_no_field", kind, index, key)
}

type fieldArgs struct {
	Key   string
	Value *int64
	Text  *string
}

func (e *MapEditor) objectValues(kind RecordKind, index int, fields []fieldArgs) (recordFields, error) {
	o := recordFields{Kind: kind, Index: index}
	for _, f := range fields {
		v, err := e.fieldValue(kind, index, f.Key, f.Value, f.Text)
		if err != nil {
			return o, err
		}
		o.Values = append(o.Values, v)
	}
	return o, nil
}

func (e *MapEditor) objectEdit(kind RecordKind, index int, fields []fieldArgs, cell []int) (recordFields, error) {
	o, err := e.objectValues(kind, index, fields)
	if err != nil {
		return o, err
	}
	if cell != nil {
		r, _ := e.recordOf(kind, index)
		if !kind.Editable() || !r.Spatial {
			return o, words.Refuse("editor.refusal.does_move", kind)
		}
		if len(cell) != 2 {
			return o, words.Refuse("editor.refusal.cell_is_two_integers")
		}
		c, err := e.cellOn(cell[0], cell[1])
		if err != nil {
			return o, err
		}
		o.Move = &c
	}
	if len(o.Values) == 0 && o.Move == nil {
		return o, words.Refuse("editor.refusal.set_object_needs_fields")
	}
	return o, nil
}

type recordArgs struct {
	Kind  RecordKind
	Index int
	X, Y  int
}

func (e *MapEditor) recordAtOf(clone bool, raw json.RawMessage) (recordAt, error) {
	a, err := decodeArgs[recordArgs](raw, mapKeys("kind index x y"))
	if err != nil {
		return recordAt{}, err
	}
	r, err := e.recordOf(a.Kind, a.Index)
	if err != nil {
		return recordAt{}, err
	}
	if !r.Spatial || clone && !a.Kind.Editable() {
		return recordAt{}, words.Refuse("editor.refusal.record_does_stand_map", a.Kind)
	}
	c, err := e.cellOn(a.X, a.Y)
	return recordAt{Ref: RecordRef{Kind: a.Kind, Index: a.Index}, Cell: c}, err
}

func (e *MapEditor) decodeMoveRecord(raw json.RawMessage) (recordAt, error) {
	return e.recordAtOf(false, raw)
}

func (e *MapEditor) decodeCloneRecord(raw json.RawMessage) (recordAt, error) {
	return e.recordAtOf(true, raw)
}

func (e *MapEditor) decodeDeleteRecord(raw json.RawMessage) (RecordRef, error) {
	a, err := decodeArgs[recordArgs](raw, mapKeys("kind index"))
	if err != nil {
		return RecordRef{}, err
	}
	_, err = e.recordOf(a.Kind, a.Index)
	return RecordRef{Kind: a.Kind, Index: a.Index}, err
}

type zoneArgs struct{ Zone, X, Y int }

func (e *MapEditor) decodeDropCell(raw json.RawMessage) (image.Point, error) {
	a, err := decodeArgs[zoneArgs](raw, mapKeys("x y"))
	if err != nil {
		return image.Point{}, err
	}
	if _, ok := e.dropZones(); ok {
		return image.Point{}, words.Refuse("editor.refusal.map_keeps_drop_zones")
	}
	return e.cellOn(a.X, a.Y)
}

func (e *MapEditor) decodeAddDropZone(raw json.RawMessage) (image.Point, error) {
	a, err := decodeArgs[zoneArgs](raw, mapKeys("x y"))
	if err != nil {
		return image.Point{}, err
	}
	c, err := e.cellOn(a.X, a.Y)
	if err == nil {
		for _, d := range e.doc.Drops {
			if d == c {
				return c, words.Refuse("editor.refusal.drop_zone_already_stands", c.X, c.Y)
			}
		}
	}
	return c, err
}

func (e *MapEditor) zoneOf(zone int) error {
	if zone < 0 || zone >= len(e.doc.Drops) {
		return words.Refuse("editor.refusal.map_has_no_drop", zone)
	}
	return nil
}

func (e *MapEditor) decodeMoveDropZone(raw json.RawMessage) (zoneAt, error) {
	a, err := decodeArgs[zoneArgs](raw, mapKeys("zone x y"))
	if err != nil {
		return zoneAt{}, err
	}
	if err := e.zoneOf(a.Zone); err != nil {
		return zoneAt{}, err
	}
	c, err := e.cellOn(a.X, a.Y)
	return zoneAt{Zone: a.Zone, Cell: c}, err
}

func (e *MapEditor) decodeDeleteDropZone(raw json.RawMessage) (int, error) {
	a, err := decodeArgs[zoneArgs](raw, mapKeys("zone"))
	if err != nil {
		return 0, err
	}
	return a.Zone, e.zoneOf(a.Zone)
}

// triggerRowsArg is the schema of a trigger's row list.
func triggerRowsArg(condition bool) map[string]any {
	props := map[string]any{"item": textArg("Item key from read Trigger"),
		"params": map[string]any{"type": "array", "description": "One entry per item parameter: an integer, a list of integers for a cell x,y or an area x1,y1,x2,y2, or a text: a dialogue file's name for a dialogue parameter, a global's name for a global parameter (a global also takes its number); missing trailing ones take their defaults",
			"items": map[string]any{"type": []string{"integer", "array", "string"}}}}
	help, most := "Actions, up to 4", 4
	if condition {
		props["comparison"] = intArg("For an item whose comparison the row chooses: 0..5")
		help, most = "Conditions, up to 3", 3
	} else if writeTriggerDialogue {
		parts := messagePartsArg()
		parts["description"] = "For one action row of a call whose item shows a message page (a.dialog): the parts of a new page the action shows; the item's message parameter is then left out"
		props["parts"] = parts
	}
	return map[string]any{"type": "array", "description": help, "maxItems": most,
		"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"item"}, "properties": props}}
}

// wizItemKey is an item's key: its label word without the wizard prefix.
func wizItemKey(it wizItem) string { return strings.TrimPrefix(it.labelWord, "editor.wizard.") }

type triggerRowArgs struct {
	Item       string
	Params     []json.RawMessage
	Comparison *int
	Parts      []messagePartArgs
}

// writeTriggerDialogue lets a trigger's action row whose item shows a
// message page carry parts: the trigger and the new page are one edit through
// the message builder set uses. False keeps two calls:
// add at Trigger, then set at the action its result names.
const writeTriggerDialogue = true

// triggerWrite is the trigger to write and, with dialogue, the
// new message page one of its actions shows, written in the same edit.
type triggerWrite struct {
	trigger  WizardTrigger
	dialogue *messageWrite
}

func (e *MapEditor) commandWriteTriggerDialogue(w triggerWrite) (editorChange, error) {
	if w.dialogue == nil {
		return e.commandWriteTrigger(w.trigger)
	}
	return e.commandWriteMessage(*w.dialogue)
}

// commandWizardRow is the wizard row an MCP row names, its parameter texts as the
// row's fields would hold them.
func (e *MapEditor) commandWizardRow(condition bool, a triggerRowArgs) (wizRow, error) {
	items := e.wizItems(condition)
	at := -1
	for i, it := range items {
		if wizItemKey(it) == a.Item && (at < 0 || !e.wizItemTakes(items[at], a.Params) && e.wizItemTakes(it, a.Params)) {
			at = i
		}
	}
	if at < 0 {
		return wizRow{}, words.Refuse("editor.refusal.no_ready_item_trigger", a.Item)
	}
	it := items[at]
	vals := e.wizardDefaults(condition, at)
	if len(a.Params) > len(it.params) {
		return wizRow{}, words.Refuse("editor.refusal.item_takes_parameters", a.Item, len(it.params))
	}
	for k, p := range a.Params {
		var one int64
		var many []int64
		var text string
		if json.Unmarshal(p, &text) == nil {
			v, err := e.wizardTextParam(it.params[k], text)
			if err != nil {
				return wizRow{}, words.Refuse("editor.refusal.item_parameter", a.Item, k, err)
			}
			vals[k+1] = v
			continue
		}
		if json.Unmarshal(p, &one) == nil {
			vals[k+1] = strconv.FormatInt(one, 10)
			continue
		}
		if json.Unmarshal(p, &many) != nil || len(many) == 0 {
			return wizRow{}, words.Refuse("editor.refusal.item_parameter_integer_list", a.Item, k)
		}
		parts := make([]string, len(many))
		for i, v := range many {
			parts[i] = strconv.FormatInt(v, 10)
		}
		vals[k+1] = strings.Join(parts, ",")
	}
	if a.Comparison != nil {
		if !condition || !it.chooseCmp {
			return wizRow{}, words.Refuse("editor.refusal.item_has_fixed_comparison", a.Item)
		}
		vals[len(it.params)+1] = strconv.Itoa(*a.Comparison)
	}
	for k, p := range it.params {
		if p.kind == wpCommand {
			command, err := strconv.ParseUint(vals[k+1], 10, 32)
			if err != nil || !slices.Contains(e.itemCommands(it), uint32(command)) {
				return wizRow{}, words.Refuse("editor.refusal.item_parameter", a.Item, k, e.plainWord("editor.wizard.range"))
			}
		}
		if p.kind != wpUnit && p.kind != wpGroup {
			continue
		}
		v, err := strconv.ParseInt(strings.TrimSpace(vals[k+1]), 10, 64)
		if err != nil || !e.wizardTargetAllowed(p, v) {
			return wizRow{}, words.Refuse("editor.refusal.item_parameter_names_which", a.Item, k, wizParamNames[p.kind], vals[k+1])
		}
	}
	return wizRow{condition: condition, item: at, origItem: -2, vals: vals}, nil
}

func (e *MapEditor) decodeWriteTrigger(raw json.RawMessage) (triggerWrite, error) {
	a, err := decodeArgs[struct {
		Index      *int
		Name       string
		Once       *bool
		Conditions []triggerRowArgs
		Actions    []triggerRowArgs
	}](raw, mapKeys("?index "+triggerKeys))
	if err != nil {
		return triggerWrite{}, err
	}
	if _, ok := Seam[InspectionTriggerWizard](e.doc.Edits); !ok || e.doc.Script == nil {
		return triggerWrite{}, errNoEditHost
	}
	t := WizardTrigger{Index: -1, Name: a.Name, Once: 1}
	if a.Index != nil {
		t.Index = *a.Index
		if t.Index < -1 || t.Index >= len(e.doc.Script.Triggers) {
			return triggerWrite{trigger: t}, words.Refuse("editor.refusal.map_has_no_trigger", t.Index)
		}
	}
	if a.Once != nil && !*a.Once {
		t.Once = 0
	}
	var rows []wizRow
	dialogue, shows := -1, -1
	for _, list := range []struct {
		condition bool
		rows      []triggerRowArgs
	}{{true, a.Conditions}, {false, a.Actions}} {
		for k, r := range list.rows {
			if r.Parts != nil {
				switch {
				case list.condition || !writeTriggerDialogue:
					return triggerWrite{trigger: t}, words.Refuse("editor.refusal.parts_go_action_row")
				case dialogue >= 0:
					return triggerWrite{trigger: t}, words.Refuse("editor.refusal.one_action_row_call")
				}
				dialogue = k
			}
			row, err := e.commandWizardRow(list.condition, r)
			if err != nil {
				return triggerWrite{trigger: t}, err
			}
			if dialogue == k && !list.condition {
				shows = slices.IndexFunc(e.wizItems(false)[row.item].params, func(p wizParam) bool { return p.kind == wpMessage })
				if shows < 0 {
					return triggerWrite{trigger: t}, words.Refuse("editor.refusal.item_shows_no_message", r.Item)
				}
				if shows < len(r.Params) {
					return triggerWrite{trigger: t}, words.Refuse("editor.refusal.item_parts_message_parameter", r.Item)
				}
			}
			rows = append(rows, row)
		}
	}
	if len(a.Actions) == 0 {
		return triggerWrite{trigger: t}, words.Refuse("editor.refusal.trigger_needs_least_one")
	}
	t, err = e.rowsPlan(t, rows)
	if err != nil {
		return triggerWrite{trigger: t}, errors.New(e.mcpDisplay(err.Error()))
	}
	w := triggerWrite{trigger: t}
	if dialogue < 0 {
		return w, nil
	}
	host, ok := Seam[InspectionMessages](e.doc.Edits)
	if !ok {
		return w, errNoEditHost
	}
	plan := t
	m := messageWrite{Owner: &InspectionMessageOwner{Kind: KindTrigger, Index: t.Index, Trigger: &plan, Action: dialogue}, Page: NewMessagePage}
	if m.Parts, m.Units, err = e.messageParts(host, NewMessagePage, a.Actions[dialogue].Parts); err != nil {
		return w, err
	}
	w.dialogue = &m
	return w, nil
}

func (e *MapEditor) decodeMapField(raw json.RawMessage) (mapField, error) {
	a, err := decodeArgs[mapField](raw, mapKeys("scope key value"))
	if err != nil {
		return a, err
	}
	if a.Scope != "metadata" && a.Scope != "pages" && a.Scope != "package" {
		return a, words.Refuse("editor.refusal.scope_must_metadata_pages")
	}
	host, ok := e.workspace()
	if !ok {
		return a, errNoEditHost
	}
	if a.Scope == "package" && packageWindowOnly[a.Key] {
		return a, words.Refuse("editor.refusal.package_field_opens_folder", a.Key)
	}
	for _, f := range host.WorkspaceFields(a.Scope) {
		if f.Key == a.Key && !f.ReadOnly && !f.Action {
			return a, nil
		}
	}
	return a, words.Refuse("editor.refusal.scope_has_no_field", a.Scope, a.Key)
}

// packageWindowOnly are the mod package fields set leaves to W's
// route, which set takes: the working folder, the output folder
// and the project's mission choice open or switch what the window edits, not
// a value of the package.
var packageWindowOnly = map[string]bool{"folder": true, "folder-open": true, "newmod": true, "closemod": true, "unpack": true, "unpack-replace": true, "output": true, "source": true, "map": true}

func (e *MapEditor) decodeResizeMap(raw json.RawMessage) (MapResize, error) {
	a, err := decodeArgs[struct {
		Width, Height int
		Anchor        string
		Crop, Dry     bool
	}](raw, mapKeys(resizeKeys))
	if err != nil {
		return MapResize{}, err
	}
	at := 0
	if a.Anchor != "" {
		if at = slices.Index(resizeAnchors, a.Anchor); at < 0 {
			return MapResize{}, words.Refuse("editor.refusal.anchor_must_one", strings.Join(resizeAnchors, ", "))
		}
	}
	if _, ok := e.wholeMapHost(); !ok {
		return MapResize{}, errNoEditHost
	}
	return MapResize{Width: a.Width, Height: a.Height, Anchor: image.Pt(at%3, at/3), Crop: a.Crop, Dry: a.Dry}, nil
}

// reliefArgs are the whole-map paint's settings of the random heights, the
// window's fields.
// The names say what they hold, so the numbers carry no description and the
// tool list stays small.
func reliefArgs() []commandArg {
	var args []commandArg
	for _, name := range []string{"cells_per_hill", "size_from", "size_to", "height_from", "height_to", "hollows", "even_height", "lowest", "highest"} {
		args = append(args, opt(name, map[string]any{"type": "integer"}))
	}
	return append(args,
		opt("start", map[string]any{"type": "string", "enum": []string{"present", "even"}}),
		opt("relief", map[string]any{"type": "string", "enum": []string{"hills", "noise"}}))
}

func (e *MapEditor) decodeRandomize(raw json.RawMessage) (wholeMap, error) {
	a, err := decodeArgs[struct {
		Plane   string
		Cells   *int `json:"cells_per_hill"`
		From    *int `json:"size_from"`
		To      *int `json:"size_to"`
		Low     *int `json:"height_from"`
		High    *int `json:"height_to"`
		Hollows *int
		Shape   *string
		Start   *string
		Relief  *string
		Even    *int `json:"even_height"`
		Lowest  *int
		Highest *int
	}](raw, mapKeys("plane ?shape ?relief ?start ?cells_per_hill ?size_from ?size_to ?height_from ?height_to ?hollows ?even_height ?lowest ?highest"))
	if err != nil {
		return wholeMap{}, err
	}
	if a.Plane != "terrain" && a.Plane != "heights" {
		return wholeMap{}, words.Refuse("editor.refusal.plane_must_terrain_heights")
	}
	h, ok := e.wholeMapHost()
	if !ok {
		return wholeMap{}, errNoEditHost
	}
	r, given := h.ReliefDefaults(), a.Shape != nil || a.Start != nil || a.Relief != nil
	for _, n := range []struct {
		from *int
		to   *int
	}{{a.Cells, &r.Cells}, {a.From, &r.SizeFrom}, {a.To, &r.SizeTo}, {a.Low, &r.HeightFrom}, {a.High, &r.HeightTo},
		{a.Hollows, &r.Hollows}, {a.Even, &r.Even}, {a.Lowest, &r.Low}, {a.Highest, &r.High}} {
		if n.from != nil {
			*n.to, given = *n.from, true
		}
	}
	if a.Plane == "terrain" {
		if given {
			return wholeMap{}, words.Refuse("editor.refusal.relief_heights_only")
		}
		return wholeMap{}, nil
	}
	for _, c := range []struct {
		value   *string
		off, on string
		to      *bool
	}{{a.Shape, "smooth", "step", &r.Step}, {a.Start, "present", "even", &r.FromEven}, {a.Relief, "hills", "noise", &r.Jitter}} {
		if c.value == nil {
			continue
		}
		if *c.value != c.off && *c.value != c.on {
			return wholeMap{}, words.Refuse("editor.refusal.relief_choice", *c.value, c.off, c.on)
		}
		*c.to = *c.value == c.on
	}
	if err := h.CheckRelief(r); err != nil {
		return wholeMap{}, err
	}
	return wholeMap{Heights: true, Relief: r}, nil
}

func (e *MapEditor) decodeUndo(raw json.RawMessage) (bool, error) {
	a, err := decodeArgs[struct{ Redo bool }](raw, mapKeys("?redo"))
	switch {
	case err != nil:
		return false, err
	case !e.canStep(a.Redo) && a.Redo:
		return false, words.Refuse("editor.refusal.there_nothing_redo")
	case !e.canStep(a.Redo):
		return false, words.Refuse("editor.refusal.there_nothing_undo")
	}
	return a.Redo, nil
}

// mcpRun applies the command for an MCP call. It refuses while a window
// prompt waits for the person, as the path tools do; a host refusal shows on
// the status line as the window's own routes show it; the result names what
// changed.
func (c editorCommand) mcpRun(e *MapEditor, raw json.RawMessage) (any, error) {
	var at string
	if commandTakes(c.args, "at") {
		var err error
		if c, raw, at, err = c.addressed(e, raw); err != nil {
			return nil, err
		}
	}
	busy := e.mcpBusy()
	if busy != nil && c.window && e.pathDialog.pending == nil && !e.prompt.modal() &&
		(c.name == "key" || c.page || at == "popup" && e.windowRules().commitField == nil) {
		// Popup controls edit the draft. A page edit checks it separately.
		busy = nil
	}
	if busy != nil && c.page && e.modLeavePending() && e.pathDialog.pending == nil {
		busy = nil
	}
	if busy != nil {
		return nil, busy
	}
	if !c.opens && !c.window && (!e.editable() || e.catalog) {
		return nil, words.Refuse("editor.refusal.no_editable_map_open")
	}
	before := e.doc
	if c.opens {
		before = nil
	}
	takesVerbose := commandTakes(c.args, "verbose")
	verbose := false
	if takesVerbose {
		var err error
		if raw, verbose, err = takeVerbose(raw); err != nil {
			return nil, err
		}
	}
	var write *windowEdit
	if c.window && windowWrite(c.name) && !verbose && ownResult(c.name) {
		write = &windowEdit{at: at, before: before}
		_ = json.Unmarshal(raw, &write.args)
		write.capture(e)
	}
	prior, _ := e.referenceWarnings()
	ch, err := c.run(e, raw)
	if err != nil {
		var bad argumentError
		if !errors.As(err, &bad) {
			e.message = e.refusalText(err)
		}
		return nil, errors.New(e.mcpDisplay(e.formQuestionText(err, at)))
	}
	if lines, note := e.referenceWarnings(); lines != nil && lines != prior && ch.detail["asks"] == nil {
		if ch.detail == nil {
			ch.detail = map[string]any{}
		}
		all := strings.Split(e.mcpDisplay(note), "\n")
		if lines.Speakers > 0 {
			ch.detail["speaker_warnings"] = all[:lines.Speakers]
		}
		if lines.Messages > 0 {
			ch.detail["message_warnings"] = all[lines.Speakers : lines.Speakers+lines.Messages]
		}
	}
	if c.window {
		return e.windowReport(ch, write), nil
	}
	if ch.from != nil {
		before = ch.from
	}
	prefix := ""
	if tabOf(at) != "" {
		prefix = tabPrefix(e.shownMap)
	}
	cells := !takesVerbose || windowWrite(c.name) || verbose
	return addressAnswer(e.changeReport(before, ch, cells), prefix), nil
}

// addressed is c as the address in raw asks for it: the address table says
// what the verb needs there, a mod page is the window's, and an address on
// another open map takes only the fields of a record. The shown map's own tab
// prefix is left out of raw; the address as written is answered too.
func (c editorCommand) addressed(e *MapEditor, raw json.RawMessage) (editorCommand, json.RawMessage, string, error) {
	var m mapInput
	var at string
	if json.Unmarshal(raw, &m) != nil || json.Unmarshal(m["at"], &at) != nil {
		return c, raw, "", nil
	}
	if isTabAddress(at) {
		return c, raw, at, nil
	}
	view, rest, err := e.addressView(at)
	if err != nil {
		return c, raw, at, err
	}
	t, _, named := targetOf(rest)
	v := t.verbs[c.name]
	routed := named && v.run != nil
	if routed {
		c.opens, c.window = v.mode == openVerb, v.mode == windowVerb
	}
	if c.name == "copy" && (rest == "records" || rest == "map") && m["from_map"] != nil {
		c.opens = true
	}
	c.page = !routed && c.name == "set" && isModAddress(rest)
	c.window = c.window || c.page
	switch {
	case c.page || rest == at:
		return c, raw, at, nil
	case view == nil:
		return c, m.put("at", rest).raw(), at, nil
	}
	if _, err := recordKey(rest); err != nil || c.name != "set" {
		return c, raw, at, words.Refuse("editor.refusal.other_tab", c.name, strings.TrimSuffix(at, "/"+rest))
	}
	c.window = true
	return c, raw, at, nil
}

// refusalText is err in the editor's language: a word refusal read in the
// editor's book, an argument refusal by the refusal it holds.
func (e *MapEditor) refusalText(err error) string {
	if bad, ok := err.(argumentError); ok {
		err = bad.error
	}
	return words.Said(e.editorBook(), err)
}

// formQuestionText is err's text for an MCP call. The script form question
// an edit at at met is named by its title, with the call that answers it as
// the question's button does.
func (e *MapEditor) formQuestionText(err error, at string) string {
	var need *ScriptFormNeeded
	if !errors.As(err, &need) {
		return e.refusalText(err)
	}
	why := need.Why
	if why == "" {
		why = e.plainWord("editor.scriptform.title.help")
	}
	answer := "set at script with extend true extends the map first"
	if at == "texts" || at == tabPrefix(e.shownMap)+"texts" {
		answer = "extend true in the same call extends the map first"
	}
	return fmt.Sprintf("%s: %s; %s, as %s does", e.plainWord("editor.scriptform.title"), e.mcpDisplay(why), answer, e.plainWord("editor.scriptform.go"))
}

func verboseArg() map[string]any {
	return boolArg("List every changed cell and, for a height stroke, every covered cell's height before and after; default false, the count, the bounding cells, the planes and a height stroke's least and greatest change alone")
}

// commandTakes reports that args has an argument named name.
func commandTakes(args []commandArg, name string) bool {
	for _, a := range args {
		if a.name == name {
			return true
		}
	}
	return false
}

// takeVerbose is raw without its verbose argument, and that argument's value.
func takeVerbose(raw json.RawMessage) (json.RawMessage, bool, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return raw, false, words.Refuse("editor.refusal.arguments_must_object")
	}
	given, ok := top["verbose"]
	if !ok {
		return raw, false, nil
	}
	var verbose bool
	if err := json.Unmarshal(given, &verbose); err != nil || string(given) == "null" {
		return raw, false, words.Refuse("editor.refusal.verbose_true_false")
	}
	delete(top, "verbose")
	out, err := json.Marshal(top)
	return out, verbose, err
}

// The most cells and records a change report lists; the totals are given.
const (
	reportCells   = 1024
	reportRecords = 256
)

// InspectionStore is implemented by a host that reads what a document's map
// stores, for the change report.
type InspectionStore interface {
	Stored(d *InspectionDocument) (StoredMap, error)
}

// StoredMap is what a map stores: each cell's tile word with its passability
// bit, its height and its object byte, row-major, and the stored bytes of
// each record the host reads by reference.
type StoredMap struct {
	Tiles     []uint16
	Altitudes []uint8
	Overlay   []uint8
	Records   map[RecordRef][]byte
}

// storedMap is what d's map stores, through the host; a host without the
// seam gives the planes the view draws and no record bytes.
func storedMap(d *InspectionDocument) StoredMap {
	if h, ok := Seam[InspectionStore](d.Edits); ok {
		if s, err := h.Stored(d); err == nil {
			return s
		}
	}
	g := d.Viewer.grid
	return StoredMap{Tiles: g.Tiles, Altitudes: g.Altitudes, Overlay: g.Overlay}
}

// cellPlanes are the planes a cell stores, each with its test of change.
var cellPlanes = []struct {
	name    string
	changed func(a, b StoredMap, i int) bool
}{
	{"terrain", func(a, b StoredMap, i int) bool {
		return differs(a.Tiles, b.Tiles, i, func(w uint16) uint16 { return w &^ terrain.ImpassableBit })
	}},
	{"passability", func(a, b StoredMap, i int) bool {
		return differs(a.Tiles, b.Tiles, i, func(w uint16) uint16 { return w & terrain.ImpassableBit })
	}},
	{"height", func(a, b StoredMap, i int) bool { return differs(a.Altitudes, b.Altitudes, i, nil) }},
	{"objects", func(a, b StoredMap, i int) bool { return differs(a.Overlay, b.Overlay, i, nil) }},
}

// changeReport is what a command changed, compared on what the map stores:
// whether the host changed the map, the record the command names with its
// script id, the cells whose stored words differ (listed when cells) with
// their count, bounding cells and count per plane, the records added,
// removed or with other stored bytes, by reference, and the map check's
// findings on those records. A map newly opened, before nil, or one of
// another size names its size and playable area instead.
func (e *MapEditor) changeReport(before *InspectionDocument, ch editorChange, cells bool) map[string]any {
	out := map[string]any{"changed": ch.doc != nil, "record": ch.record, "dirty": e.unsaved(),
		"message": e.mcpDisplay(e.message), "prompt_open": e.prompt.modal()}
	if e.mcp.closed != nil {
		out["closed_mod"] = e.mcp.closed
	}
	for k, v := range ch.detail {
		out[k] = v
	}
	if r := ch.record; r != nil && !ch.removed {
		if _, err := e.recordOf(r.Kind, r.Index); err == nil {
			out["at"] = recordPath(*r)
		}
	}
	if r := ch.record; r != nil && !ch.removed && r.Kind.Addressed() {
		if rec, err := e.recordOf(r.Kind, r.Index); err == nil {
			out["script_id"] = rec.ScriptID
		}
	}
	if e.historyHost() != nil {
		out["can_undo"], out["can_redo"] = e.canStep(false), e.canStep(true)
	}
	if g := ch.group; g != nil {
		out["selected"], out["note"], out["refusals"] = g.Selected, g.Note, g.Refusals
	}
	if ch.page != nil {
		out["page"] = *ch.page
	}
	if z := ch.zone; z != nil && e.doc != nil {
		zone := map[string]any{"zone": z.zone, "cell": []int{z.cell.X, z.cell.Y}, "zones": len(e.doc.Drops)}
		if z.removed {
			zone["removed"] = true
		} else {
			out["at"] = "zones/" + strconv.Itoa(z.zone)
		}
		out["drop_zone"] = zone
	}
	if ch.doc == nil {
		return out
	}
	after := e.doc
	if before == nil || before.Width != after.Width || before.Height != after.Height || before.Viewer == nil || after.Viewer == nil {
		out["width"], out["height"], out["playable"] = after.Width, after.Height, PlayableText(after.Playable)
		return out
	}
	a, b := storedMap(before), storedMap(after)
	list := [][]int{}
	planes := map[string]int{}
	total := 0
	var box image.Rectangle
	var covered []bool
	if len(ch.touched) != 0 {
		covered = make([]bool, after.Width*after.Height)
		for _, c := range ch.touched {
			if c.X >= 0 && c.X < after.Width && c.Y >= 0 && c.Y < after.Height {
				covered[c.Y*after.Width+c.X] = true
			}
		}
	}
	for i := 0; i < after.Width*after.Height; i++ {
		changed := false
		for _, p := range cellPlanes {
			if p.changed(a, b, i) {
				planes[p.name]++
				if covered != nil && !covered[i] && p.name == "height" {
					ch.touched = append(ch.touched, image.Pt(i%after.Width, i/after.Width))
				}
				changed = true
			}
		}
		if changed {
			c := image.Pt(i%after.Width, i/after.Width)
			box = box.Union(image.Rectangle{Min: c, Max: c.Add(image.Pt(1, 1))})
			if total++; len(list) < reportCells {
				list = append(list, []int{c.X, c.Y})
			}
		}
	}
	if cells {
		out["cells"] = list
	}
	out["cells_total"], out["planes"] = total, planes
	if total > 0 {
		out["cells_box"] = []int{box.Min.X, box.Min.Y, box.Max.X - 1, box.Max.Y - 1}
	}
	if len(ch.touched) > 0 {
		change, heights := heightChange(a, b, ch.touched, after.Width)
		out["height_change"] = change
		if cells {
			out["heights"] = heights
		}
	}
	refs := changedRecords(before.Records, after.Records, a.Records, b.Records)
	out["records_total"] = len(refs)
	out["records"] = refs[:min(len(refs), reportRecords)]
	out["warnings"] = e.editWarnings(refs, ch.record)
	return out
}

// heightChange is what a height stroke did to the cells it covers, each once:
// their count, how many changed, their bounding cells, and the least and
// greatest change; and, up to reportCells of them, each cell as x, y, the
// stored height before and after.
func heightChange(a, b StoredMap, touched []image.Point, width int) (map[string]any, [][]int) {
	var box image.Rectangle
	low, high, changed := 0, 0, 0
	heights := [][]int{}
	for _, c := range touched {
		i := c.Y*width + c.X
		if i < 0 || i >= len(a.Altitudes) || i >= len(b.Altitudes) {
			continue
		}
		was, now := int(a.Altitudes[i]), int(b.Altitudes[i])
		d := now - was
		if box.Empty() {
			low, high = d, d
		}
		low, high = min(low, d), max(high, d)
		if d != 0 {
			changed++
		}
		box = box.Union(image.Rectangle{Min: c, Max: c.Add(image.Pt(1, 1))})
		if len(heights) < reportCells {
			heights = append(heights, []int{c.X, c.Y, was, now})
		}
	}
	return map[string]any{"cells": len(touched), "changed": changed, "box": []int{box.Min.X, box.Min.Y, box.Max.X - 1, box.Max.Y - 1}, "min": low, "max": high}, heights
}

// editWarnings are the map check's findings on the records an edit touched:
// the records it changed and the one it names.
func (e *MapEditor) editWarnings(refs []RecordRef, named *RecordRef) []map[string]any {
	out := []map[string]any{}
	touched := map[RecordRef]bool{}
	for _, r := range refs {
		touched[r] = true
	}
	if named != nil {
		touched[*named] = true
	}
	c, ok := e.checker()
	if !ok || len(touched) == 0 {
		return out
	}
	for _, f := range c.Report() {
		if f.Kind != "" && touched[RecordRef{Kind: f.Kind, Index: f.Index}] {
			out = append(out, e.findingRow(f))
		}
	}
	return out
}

// PlayableText names a playable area as the editor's results give it: its
// corner cells x0,y0..x1,y1, both included, or none.
func PlayableText(r image.Rectangle) string {
	if r.Empty() {
		return "none"
	}
	return fmt.Sprintf("%d,%d..%d,%d", r.Min.X, r.Min.Y, r.Max.X-1, r.Max.Y-1)
}

// differs is whether cell i differs between two planes, each value seen
// through part when part is set.
func differs[T comparable](a, b []T, i int, part func(T) T) bool {
	if i >= len(a) || i >= len(b) {
		return len(a) != len(b)
	}
	if part != nil {
		return part(a[i]) != part(b[i])
	}
	return a[i] != b[i]
}

// changedRecords are the references whose record differs between two
// documents, in the order of the later one, then the removed ones: a record
// the host stores by reference differs when its stored bytes do, any other
// when its list entry does.
func changedRecords(before, after []InspectionRecord, was, now map[RecordRef][]byte) []RecordRef {
	old := map[uint64]InspectionRecord{}
	for _, r := range before {
		r.Preview = nil
		old[r.Key] = r
	}
	out := []RecordRef{}
	for _, r := range after {
		ref := RecordRef{Kind: r.Kind, Index: r.Index}
		r.Preview = nil
		prior, ok := old[r.Key]
		delete(old, r.Key)
		storedWas, okWas := was[RecordRef{Kind: prior.Kind, Index: prior.Index}]
		storedNow, okNow := now[ref]
		switch {
		case !ok:
			out = append(out, ref)
		case okWas && okNow:
			if !bytes.Equal(storedWas, storedNow) {
				out = append(out, ref)
			}
		case !reflect.DeepEqual(prior, r):
			out = append(out, ref)
		}
	}
	for _, r := range before {
		if ref := (RecordRef{Kind: r.Kind, Index: r.Index}); old[r.Key].Kind != "" {
			out = append(out, ref)
			delete(old, r.Key)
		}
	}
	return out
}
