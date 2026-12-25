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
	run        func(*MapEditor, json.RawMessage) (editorChange, error)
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

func fieldsArg() map[string]any {
	return map[string]any{"type": "array", "description": "Fields to write: key and value for a number field, key and text for a text field", "minItems": 1,
		"items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"key"}, "properties": map[string]any{
			"key": textArg("Field key, as the record reader names it"), "value": intArg("Number value"), "text": textArg("Text value")}}}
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
	newMap := typedCommand("new_map", "Open a new empty map of width x height cells, as the catalogue's new-map question does; unsaved changes still ask unless discard. The result names the playable area inside the 8-cell border ring",
		[]commandArg{req("width", intArg("Cells across")), req("height", intArg("Cells down")),
			opt("altitude", intArg("Starting height, 0..126; default 64")), opt("multiplayer", boolArg("A multiplayer map; default single-player")),
			opt("discard", boolArg("Drop unsaved changes, as the unsaved-changes question's open button does; default false, the question stays open"))},
		(*MapEditor).decodeNewMap, func(e *MapEditor, o mapOpening) (editorChange, error) { return e.commandNewMap(o.source, o.discard) })
	newMap.opens = true
	openCatalog := typedCommand("open_catalog_map", "Open the catalogue row named name, as Enter on it does; without name list the rows and change nothing",
		[]commandArg{opt("name", textArg("Row text; omit to list rows")),
			opt("discard", boolArg("Drop unsaved changes; default false"))},
		(*MapEditor).decodeOpenCatalogMap, (*MapEditor).commandOpenCatalogMap)
	openCatalog.opens = true
	return append(append(recentCommands(), []editorCommand{
		newMap,
		openCatalog,
		typedCommand("paint", "Paint one brush stroke over cells as one edit: terrain class, height change or set height, object code, or passability. "+
			"The brush covers radius cells around each centre; the line between two centres is not filled, so a line takes every centre on it. "+
			"Height without set: value is a change of -31..31, not 0; mode step adds it once to every covered cell, however many centres cover it; "+
			"level sets every covered cell to the first centre's height before the stroke plus value, clamped to 0..127, with no blend at the rim; "+
			"smooth adds it around each centre in turn, the whole value at the centre and less toward the rim by a cosine that reaches 0 one cell past the radius, so overlapping centres add again. "+
			"Height with set: value is a height 0..255, written clamped to 0..127; without flat only the first centre takes it and the cells of a circle of radius at least 1 around it move toward it by the cosine of their distance, the other centres unused; "+
			"with flat every covered cell of every centre takes it. "+
			"The brush bounds only some row steps, so a step above 31 can remain. Step, level, smooth and set with flat lower a covered cell that stands more than 31 above the cell in the row above it, and in the rows above the first centre's row first raise a covered cell that stands more than 31 below the cell under it. Set without flat bounds only the covered cells whose column distance from the first centre is less than their row distance, each against its neighbour towards the first centre's row; the first centre's row and the other covered cells are not bounded. A cell the stroke does not cover never changes, so a covered cell can stand 32 or more from an uncovered neighbour. "+
			"Bridge: value 1 lays bridge structures over the covered cells, 0 takes them away; each centre covers a rectangle of at least 3x2 cells, 2*radius+1 on a side, and takes no shape",
			[]commandArg{req("plane", textArg("Grid layer", "terrain", "height", "objects", "passability", "bridge")), req("cells", cellsArg("Stroke centres in order")),
				opt("value", intArg("Terrain class or object code from brushes; height change, or the height with set; passability 1 closes, 0 opens; bridge 1 lays, 0 takes away")),
				opt("radius", intArg("Cells around each centre; default 0, the centre alone")), opt("shape", textArg("Brush shape; default circle", "circle", "square")),
				opt("fill", textArg("Terrain centre fill; default pattern", "pattern", "random", "variant")), opt("variant", intArg("Terrain variant for fill variant, from 0")),
				opt("pool", map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Random fill's variants; default all"}),
				opt("mask", textArg("Ground it replaces; default all", brushMaskNames()...)),
				opt("set", boolArg("Height: value is the height the first centre takes, a circle of radius at least 1 blending toward it")), opt("flat", boolArg("Height with set: every covered cell of every centre takes value")),
				opt("mode", textArg("Height change: how it is laid; default step", "step", "level", "smooth")), opt("forest", forestArg()),
				opt("verbose", verboseArg())},
			(*MapEditor).decodePaint, (*MapEditor).commandPaint),
		typedCommand("add_record", "Add one record as a palette places it: values by step key (add_steps lists the steps and choices), x,y for a record on a cell; a Message takes parts and adds an action showing a new message page. "+
			"An Enchantment with area is the trap area tool's drag (Traps and spells palette): a trap of the first trap template on every cell of the area as one edit and one trap set, values spell and power alone; power is taken where the spell takes one",
			[]commandArg{req("kind", textArg("Record kind", kindWords(addCommandKinds()...)...)), opt("x", intArg("Cell x")), opt("y", intArg("Cell y")),
				opt("values", map[string]any{"type": "object", "description": "Step key to value: an integer, a text for a name step, a list of integers for a many step; a step left out takes its default",
					"additionalProperties": map[string]any{"type": []string{"integer", "string", "array"}}}),
				opt("parts", messagePartsArg()), opt("area", areaArg("For an Enchantment: the trap area, instead of x,y"))},
			(*MapEditor).decodeAddRecord, (*MapEditor).commandAdd),
		typedCommand("set_field", "Set one field of a record, as the field prompt does",
			[]commandArg{req("kind", textArg("Record kind")), req("index", intArg("Record index")), req("key", textArg("Field key")),
				opt("value", intArg("Number value")), opt("text", textArg("Text value"))},
			(*MapEditor).decodeSetField, (*MapEditor).commandSetField),
		typedCommand("set_fields", "Set several fields of one record as one edit, as a script record's popup Apply does",
			[]commandArg{req("kind", textArg("Record kind")), req("index", intArg("Record index")), req("fields", fieldsArg())},
			(*MapEditor).decodeSetFields, (*MapEditor).commandSetFields),
		typedCommand("set_object", "Set fields of a record and optionally move it, as one edit, as the object popup's Apply does",
			[]commandArg{req("kind", textArg("Record kind")), req("index", intArg("Record index")), opt("fields", fieldsArg()), opt("cell", pairArg("New cell x,y", 2))},
			(*MapEditor).decodeSetObject, (*MapEditor).commandSetObject),
		typedCommand("move_record", "Move a record on the map to cell x,y, as a drag does",
			[]commandArg{req("kind", textArg("Record kind")), req("index", intArg("Record index")), req("x", intArg("Cell x")), req("y", intArg("Cell y"))},
			(*MapEditor).decodeMoveRecord, (*MapEditor).commandMove),
		typedCommand("clone_record", "Copy a unit, structure or sack to cell x,y, as Clone does",
			[]commandArg{req("kind", textArg("Record kind")), req("index", intArg("Record index")), req("x", intArg("Cell x")), req("y", intArg("Cell y"))},
			(*MapEditor).decodeCloneRecord, (*MapEditor).commandClone),
		typedCommand("delete_record", "Delete one record, as Del does",
			[]commandArg{req("kind", textArg("Record kind")), req("index", intArg("Record index"))},
			(*MapEditor).decodeDeleteRecord, (*MapEditor).commandDelete),
		typedCommand("set_drop_cell", "Set the cell the party lands on, as the drop tool does on a map without drop zones",
			[]commandArg{req("x", intArg("Cell x")), req("y", intArg("Cell y"))},
			(*MapEditor).decodeDropCell, (*MapEditor).commandSetDropCell),
		typedCommand("add_drop_zone", "Add a drop zone on cell x,y, as the drop tool's click on an empty cell does; a drop zone is a drop action of the script, and the result's drop_zone names the zone, its cell and the map's zone count",
			[]commandArg{req("x", intArg("Cell x")), req("y", intArg("Cell y"))},
			(*MapEditor).decodeAddDropZone, (*MapEditor).commandAddDropZone),
		typedCommand("move_drop_zone", "Move drop zone zone (from 0, in the map reader's drops order) to cell x,y",
			[]commandArg{req("zone", intArg("Zone index")), req("x", intArg("Cell x")), req("y", intArg("Cell y"))},
			(*MapEditor).decodeMoveDropZone, (*MapEditor).commandMoveDropZone),
		typedCommand("delete_drop_zone", "Delete drop zone zone (from 0)",
			[]commandArg{req("zone", intArg("Zone index"))},
			(*MapEditor).decodeDeleteDropZone, (*MapEditor).commandDeleteDropZone),
		typedCommand("write_trigger", "Write a trigger from the wizard's ready items (trigger_items lists them): conditions and actions, each an item and its parameters",
			[]commandArg{opt("index", intArg("Trigger index to rewrite; default -1 adds a trigger")), req("name", textArg("Trigger name")),
				opt("once", boolArg("Run once; default true")), opt("conditions", triggerRowsArg(true)), req("actions", triggerRowsArg(false))},
			(*MapEditor).decodeWriteTrigger, (*MapEditor).commandWriteTriggerDialogue),
		typedCommand("copy_trigger", "Copy a trigger as one edit, as the trigger window's Copy does: the copy stands right after it, the later triggers one index on, with new conditions and actions of its own, a new page with the same text for each message it shows, and the name with a copy mark; a trigger with a drop zone is not copied",
			[]commandArg{req("index", intArg("Trigger index"))},
			(*MapEditor).decodeCopyTrigger, (*MapEditor).commandCopyTrigger),
		typedCommand("move_records", "Move several units, structures and sacks by dx,dy cells as one edit, as a drag of a selection does",
			[]commandArg{req("records", recordRefsArg("The records, as a selection holds them")), req("dx", intArg("Cells right")), req("dy", intArg("Cells down"))},
			(*MapEditor).decodeMoveRecords, (*MapEditor).commandMoveRecords),
		typedCommand("delete_records", "Delete several units, structures and sacks as one edit, as Del on a selection does",
			[]commandArg{req("records", recordRefsArg("The records, as a selection holds them"))},
			(*MapEditor).decodeDeleteRecords, (*MapEditor).commandDeleteRecords),
		typedCommand("apply_to_records", "Edit every record a rule selects (select_records lists them) or records names, as one edit and one undo step: set writes the fields on each as set_fields does, move takes each dx,dy cells as move_record does, delete deletes each unit, structure and sack as delete_record does. "+
			"Each value is checked per record as the field prompt checks it, and each record's command as the window's; when any record refuses, the call is refused naming each refusing record and its reason, and nothing changes. "+
			"The result's applied lists each record in the order its command ran, with what it changes; dry answers that, with each refusal, and changes nothing",
			[]commandArg{opt("rule", recordRuleArg()), opt("records", recordRefsArg("The records, instead of a rule")),
				opt("set", fieldsArg()), opt("move", pairArg("Cells right and down, dx,dy", 2)), opt("delete", boolArg("Delete the records")),
				opt("dry", boolArg("Answer what the call would change and change nothing; default false"))},
			(*MapEditor).decodeApplyToRecords, (*MapEditor).commandApplyToRecords),
		typedCommand("copy_records", "Copy records, or an area with its tiles, heights, objects and records, and paste the copy with its top-left on cell x,y as one edit, as Ctrl+C and a Ctrl+V click do",
			[]commandArg{opt("records", recordRefsArg("The records to copy")), opt("area", areaArg("The area to copy")), req("x", intArg("Paste cell x")), req("y", intArg("Paste cell y"))},
			(*MapEditor).decodeCopyRecords, (*MapEditor).commandPaste),
		typedCommand("paste_into_map", "Copy records, or an area with its tiles, heights, objects and records, of the map shown and paste the copy into open map map with its top-left on cell x,y as one edit of that map, as Ctrl+C, a click on that map's tab and a Ctrl+V click do; that map is then shown, and its own Undo takes the paste back. Into another map a pasted unit's group takes a number no unit and no script of that map uses",
			[]commandArg{req("map", intArg("The open map to paste into: its place in open_maps, from 0, not the map shown")), opt("records", recordRefsArg("The records to copy")), opt("area", areaArg("The area to copy")),
				req("x", intArg("Paste cell x on that map")), req("y", intArg("Paste cell y on that map"))},
			(*MapEditor).decodePasteIntoMap, (*MapEditor).commandPasteIntoMap),
		typedCommand("copy_between_maps", "Copy units, structures and sacks of open map from into open map to as Ctrl+C there, a click on to's tab and a Ctrl+V click do, the records named by records, by a rule as select_records reads it, or by an area with its tiles, heights and objects; each lands offset cells from where it stands. "+
			"With triggers, each trigger of from that names only copied records is copied as copy_trigger copies one, with its own new pages and dialogues, its unit, structure and group numbers naming the copies and its cells moved by offset; a trigger that also names a record left behind is listed in left and not copied. "+
			"Paste and triggers are one edit and one undo step of to, which is then shown. A record or trigger to refuses refuses the call, naming each with the window's reason, and nothing changes; dry answers each record's cell and the triggers that would come and changes nothing",
			[]commandArg{req("from", intArg("The open map to copy from: its place in open_maps, from 0")), req("to", intArg("The open map to copy into")),
				opt("records", recordRefsArg("The records to copy")), opt("rule", recordRuleArg()), opt("area", areaArg("The area to copy, on from")),
				opt("offset", pairArg("Cells right and down from where each record stands, dx,dy; default 0,0", 2)),
				opt("triggers", boolArg("Also copy the triggers that name only copied records; default false")),
				opt("dry", boolArg("Answer what the call would copy and change nothing; default false"))},
			(*MapEditor).decodeCopyBetweenMaps, (*MapEditor).commandCopyBetweenMaps),
		typedCommand("move_area", "Move the records and the objects of an area by dx,dy cells as one edit, as a drag of a selection box does; the tiles and heights stay",
			[]commandArg{req("area", areaArg("The area")), req("dx", intArg("Cells right")), req("dy", intArg("Cells down")),
				opt("records", recordRefsArg("The records to move with it; default every unit, structure and sack in the area"))},
			(*MapEditor).decodeMoveArea, (*MapEditor).commandMoveArea),
		typedCommand("set_units_group", "Put units in a group, or take them out with group 0, as one edit, as the group keys and the To group question do",
			[]commandArg{req("units", map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "minItems": 1, "description": "Unit indices, one player's"}),
				req("group", intArg("Group number; 0 takes the units out of their groups; -1 is a new group, the lowest free number"))},
			(*MapEditor).decodeSetUnitsGroup, (*MapEditor).commandSetUnitsGroup),
		typedCommand("select_group", "Recall group 1 to 9 and frame it, as the number keys do",
			[]commandArg{req("group", intArg("Group"))},
			(*MapEditor).decodeSelectGroup, (*MapEditor).commandSelectGroup),
		typedCommand("add_stock", "Create a unit's shop stock, as K on a selected unit does",
			[]commandArg{req("unit", intArg("Unit index"))},
			(*MapEditor).decodeAddStock, (*MapEditor).commandAddStock),
		typedCommand("add_item_recipe", "Add an item recipe to a stock or a sack, as I and its item prompt do",
			[]commandArg{req("kind", textArg("Record kind", kindWords(KindStock, KindSack)...)), req("index", intArg("Record index")), req("item", intArg("Item number, from 1"))},
			(*MapEditor).decodeAddItemRecipe, (*MapEditor).commandAddItemRecipe),
		typedCommand("write_message", "Write a message's parts as the message editor's Apply does: page alone rewrites that page; action alone gives the action a new page; both point the action at the page and rewrite it",
			[]commandArg{opt("page", intArg("Message page, from messages")), opt("action", intArg("Action record index whose message parameter takes the page")), req("parts", messagePartsArg())},
			(*MapEditor).decodeWriteMessage, (*MapEditor).commandWriteMessage),
		typedCommand("add_box_area", "Add a box area over cells to a trigger as one more condition pair, or to a new trigger, as the drawarea (L) tool does",
			[]commandArg{req("area", areaArg("The box")), opt("trigger", intArg("Trigger index; default -1, a new trigger"))},
			(*MapEditor).decodeAddBoxArea, (*MapEditor).commandAddBoxArea),
		typedCommand("set_goal_target", "Point a script goal at a unit or structure, as a pick from the Goals (G) report does; goals lists the goals and the kind each takes",
			[]commandArg{req("goal", intArg("Goal index, from goals")), req("kind", textArg("Record kind", kindWords(KindUnit, KindStructure)...)), req("index", intArg("Record index"))},
			(*MapEditor).decodeSetGoalTarget, (*MapEditor).commandSetGoalTarget),
		typedCommand("set_map_field", "Set a map property, as the Metadata (M) and Pages (X) prompts and the mod package window (W) do; map_fields lists the keys",
			[]commandArg{req("scope", textArg("Field group", "metadata", "pages", "package")), req("key", textArg("Field key")), req("value", textArg("Value as typed"))},
			(*MapEditor).decodeMapField, (*MapEditor).commandSetMapField),
		typedCommand("randomize", "Redraw terrain or heights at random (Ctrl+E, Ctrl+Shift+R). Settings: heights only; sizes are radii",
			append([]commandArg{req("plane", textArg("What to redraw", "terrain", "heights")), opt("verbose", verboseArg())}, reliefArgs()...),
			(*MapEditor).decodeRandomize, (*MapEditor).commandRandomize),
		typedCommand("resize_map", "Give the open map width x height cells as one edit and one undo step. The old tiles, heights and objects keep their place at anchor; a new cell holds the new map's tile and height and no object. "+
			"Every unit, structure, sack, trap with its source and target cells, script cell and area, and music area moves with the old cells. "+
			"A record or script node with a cell that would fall outside, or on a cell add_record refuses its kind, refuses the call, naming each, unless crop removes each as delete_record does, a drop zone as delete_drop_zone does, a trap alone; a removal those refuse refuses the call. "+
			"The result's moved and removed list each with kind, index, from and to; removed is every record the removals took, one without a cell by kind and index; dry answers them, and outside instead of a refusal, and changes nothing",
			[]commandArg{req("width", intArg("Cells across")), req("height", intArg("Cells down")),
				opt("anchor", textArg("The edge or corner that keeps the old cells; default top-left", resizeAnchors...)),
				opt("crop", boolArg("Remove what would fall outside; default false")),
				opt("dry", boolArg("Answer what the call would move, remove or leave outside and change nothing; default false"))},
			(*MapEditor).decodeResizeMap, (*MapEditor).commandResizeMap),
		typedCommand("add_global", "Add a global variable to the open map's mod as the trigger wizard's New global choice does: the Globals page's adder gives it the first free number and the name global<number>, as one edit. The result's global and name name it; write_trigger takes either at a global parameter, and set_mod_field scope globals renames it",
			nil, (*MapEditor).decodeAddGlobal, (*MapEditor).commandNewGlobal),
		typedCommand("name_variable", "Name, renumber or make a variable of the open map as one edit. Triggers, fields and once replies take a variable's number, never the cell the editor keeps it in",
			[]commandArg{req("number", intArg("The variable; a number no variable has makes one")), opt("to", intArg("Its new number")),
				opt("name", textArg("Its name, empty for none; default unchanged"))},
			(*MapEditor).decodeNameVariable, (*MapEditor).commandNameVariable),
		typedCommand("move_variables", "Give each variable a variable-cell warning names a free cell, as the report's button does; the numbers stay",
			nil, (*MapEditor).decodeMoveVariables, func(e *MapEditor, _ struct{}) (editorChange, error) { return e.commandMoveVariables() }),
		typedCommand("set_texts_inside", "Turn the File menu's Texts inside the map switch on or off, as its row and the save window's do: on, the save writes the map's pages into the map. The switch takes no undo step, as in the window. An original map asks the extended map question first: extend true answers it as its Extend button does, extending the map as one edit, else the call is refused and nothing changes",
			[]commandArg{req("on", boolArg("The switch's new state")), opt("extend", boolArg("Extend an original map first; default false"))},
			(*MapEditor).decodeTextsInside, (*MapEditor).commandSetTextsInside),
		typedCommand("set_layer", "Turn a toolbar switch on or off, as its button does",
			[]commandArg{req("layer", textArg("Switch", layerSwitchKeys()...)), req("on", boolArg("New state"))},
			(*MapEditor).decodeSetLayer, (*MapEditor).commandSetLayer),
		typedCommand("fold_script", "Move the map's triggers between the original trigger records and the Againrom script record as one edit, as the script form question's buttons do: by default fold an extended map's script back into the original records (the question a save under an .alm name asks), with extend move an original map's triggers into the Againrom record (the question an edit the original records cannot hold asks). A script the original records cannot hold is refused in the question's words",
			[]commandArg{opt("extend", boolArg("Extend instead of fold; default false"))},
			(*MapEditor).decodeScriptForm, func(e *MapEditor, fold bool) (editorChange, error) { return e.commandScriptForm(fold) }),
		typedCommand("test_play", "Play the open map in the game as Test play (F5) does: the map as it stands, unsaved edits included; the map, its file and its history stay as they are. A report error refuses it and opens the report, as in the window. Warnings the notice before a test play lists refuse it unless confirmed is true, as the notice's play button does. Where the party window asks who plays, hero, party and standard are its choices: without party it plays the choice the window would open with; the result lists cards and rows",
			[]commandArg{opt("hero", intArg("Kind of hero: 0 man fighter, 1 woman fighter, 2 man mage, 3 woman mage; default the party window's last")),
				opt("party", testPartyArg()), opt("standard", boolArg("For a mission that declares its party: play that party, as the window's Standard does; default the window's last choice")),
				opt("confirmed", boolArg("Play over the notice's warnings; default false"))},
			(*MapEditor).decodeTestPlay, (*MapEditor).commandTestPlay),
		typedCommand("undo", "Undo the last edit of the history the window shares", nil, (*MapEditor).decodeUndo, func(e *MapEditor, _ struct{}) (editorChange, error) { return e.commandHistory(false) }),
		typedCommand("redo", "Redo the next edit of the history the window shares", nil, (*MapEditor).decodeRedo, func(e *MapEditor, _ struct{}) (editorChange, error) { return e.commandHistory(true) }),
		typedCommand("write_dialogue", "Write a dialogue file of the open map's mod as one edit, as the dialogue window's Apply does, or replace the dialogue of that name in place: every trigger that starts it keeps starting it. read_dialogue answers the same shape",
			[]commandArg{req("name", textArg("Dialogue name: 1 to 32 of a-z, 0-9 and _")), req("nodes", dialogueNodesArg()), dialogueFolderArg()},
			(*MapEditor).decodeWriteDialogue, (*MapEditor).commandWriteDialogue),
		typedCommand("delete_dialogue", "Delete a dialogue file and the nodes only it names, as the dialogue window's Delete does; a dialogue a trigger starts is refused, naming the triggers and their actions",
			[]commandArg{req("name", textArg("Dialogue name")), dialogueFolderArg()},
			(*MapEditor).decodeDeleteDialogue, (*MapEditor).commandDeleteDialogue),
		typedCommand("replace_text", "Search and replace a text over the open map's message pages (each part), its triggers' text fields, its dialogues (each node in every language and hero variant, and each reply) and the open mod's strings files, which hold the mission titles and briefings and every page's texts. "+
			"Each hit is listed with scope, where, lang (none for a map text), old and new. A real call writes the changed pages, trigger fields and dialogues as write_message, set_fields and write_dialogue write them, as one edit and one undo step of the map, and the changed strings as one more undo step of the mod; a part the map refuses refuses the call and nothing changes. dry lists the hits and changes nothing",
			[]commandArg{req("find", textArg("The text to find, or with regex a regular expression")), req("replace", textArg("The text it becomes; with regex $1 names a group")),
				opt("scope", textArg("What is searched; default all", textScopes...)), opt("lang", textArg("Only texts of this language code (en, ru); a map text, which has none, is then left")),
				opt("regex", boolArg("find is a regular expression; default false")), opt("dry", boolArg("List the hits and change nothing; default false"))},
			(*MapEditor).decodeReplaceText, (*MapEditor).commandReplaceText),
		windowCommand("new_mod", "Create a mod as the mod window's (W) start page does: its id and title, then Create; W opens when it is not shown",
			[]commandArg{req("id", textArg("Mod id, the new folder's name")), req("title", textArg("Mod title"))},
			(*MapEditor).decodeNewMod, (*MapEditor).commandNewMod),
		windowCommand("add_map_to_mod", "Add a map to the open mod as W's Maps page does: path is a map the page offers (maps/name.alm) or a map file of the computer, which Add maps copies in first; kind guest makes a guest mission, replace a replacement of mission number, draft adds the map alone. The result's map is the map's path in the mod",
			[]commandArg{req("path", textArg("Map path in the mod, or a map file")), req("kind", textArg("What the map becomes", "guest", "replace", "draft")), opt("number", intArg("For replace: the mission number it replaces"))},
			(*MapEditor).decodeAddMapToMod, (*MapEditor).commandAddMapToMod),
		windowCommand("place_mission", "Change the kind and place of a map of the open mod as W's Maps page does on that mission: draft takes the mission row away and keeps the map, guest makes a guest mission played after the win of mission after, replace a replacement of campaign mission number, campaign a chain mission after mission after (the Graph page's place). The game's mod reader checks the change, the mission keeps its key, and the Graph page shows it at its new place. state's missions lists each map with its key, kind, number and after",
			[]commandArg{req("mission", textArg("Mission key, or the map's path in the mod for a draft")), req("kind", textArg("What the map becomes", "draft", "guest", "replace", "campaign")),
				opt("number", intArg("For replace: the campaign mission it replaces; for guest, campaign: the number it runs as")), opt("after", intArg("For guest, campaign: the mission whose win starts it")), linkClassArg, linkSexArg},
			(*MapEditor).decodePlaceMission, (*MapEditor).commandPlaceMission),
		windowCommand("press", "Press a control of the shown popup by its key, as a click does: state's buttons list each key with its field, value and caption; field and value pick one of several of a key",
			[]commandArg{req("key", textArg("Control key")), opt("field", textArg("The field key of the control's row")), opt("value", textArg("The value a mod window row button carries"))},
			(*MapEditor).decodePress, (*MapEditor).commandPress),
		windowCommand("set_popup_field", "Set a field of the shown popup as the person does: a choice by its number or label from the field's drop-down, a text or number typed over the field; W applies it as Enter does, other popups keep it until apply is pressed. state's fields list the keys",
			[]commandArg{req("key", textArg("Field key, as state's fields name it")), req("value", textArg("Choice number or label, or the text"))},
			(*MapEditor).decodeSetPopupField, (*MapEditor).commandSetPopupField),
		windowCommand("mod_page", "Show a page of the mod window (W) as its tab does; W opens when it is not shown. state's mod_pages lists the pages shown",
			[]commandArg{req("name", textArg("Page name"))},
			(*MapEditor).decodeModPage, (*MapEditor).commandModPage),
		windowCommand("editor_mode", "Switch the window between the Map mode and the Mod mode, as the switch under the top bar does; state's home.mode is the mode shown. The tools work alike in both",
			[]commandArg{req("mode", textArg("map or mod"))},
			(*MapEditor).decodeMode, (*MapEditor).commandMode),
		windowCommand("set_mod_field", "Set a field of a scope of the mod window (W), or press one of its action fields or buttons (add, remove, up, down, makemission, publish, save, moveold and the rest the page offers), as W's field and button routes do: one call is one undo step, and a value the page refuses is refused in its words and changes nothing. A choice takes its number or label, a field that names a file of the computer its path; folder, folder-open, output, source, map, closemod, newmod and unpack open, close or switch what W edits. A question W asks first is the result's asks: its key with value confirmed answers it. W opens when it is not shown; mod_fields lists each scope's keys",
			[]commandArg{req("scope", textArg("Mod window scope: "+strings.Join(modWindowScopes(), ", ")+"; campaign.N is the graph's mission N")), req("key", textArg("Field or button key, as mod_fields lists it")),
				req("value", textArg("Value as typed; for an action field or a button the value mod_fields lists, or a file's path"))},
			(*MapEditor).decodeSetModField, (*MapEditor).commandSetModField),
	}...), append(modMissionCommands(), modPageCommands()...)...)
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
	_ = e.adoptTerrainEdit(next, nil)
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
	next, err := host.SetWorkspaceField(f.Scope, f.Key, f.Value)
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
		// With no map open, a mod that names a mission opens its map.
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

// resizeAnchors are the anchors resize_map takes, row by row: anchor i keeps
// the old cells at column i%3 and row i/3 of MapResize's anchor.
var resizeAnchors = []string{"top-left", "top", "top-right", "left", "center", "right", "bottom-left", "bottom", "bottom-right"}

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
		out := make([]map[string]any, len(list))
		for i, it := range list {
			out[i] = map[string]any{"kind": it.Kind, "index": it.Index}
			if !it.Cellless {
				out[i]["from"], out[i]["to"] = []int{it.From.X, it.From.Y}, []int{it.To.X, it.To.Y}
			}
		}
		return out
	}
	detail := map[string]any{"anchor": resizeAnchors[3*r.Anchor.Y+r.Anchor.X], "offset": []int{rep.Offset.X, rep.Offset.Y},
		"moved": rows(rep.Moved), "removed": rows(rep.Removed)}
	if r.Dry {
		detail["dry"], detail["outside"] = true, rows(rep.Outside)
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
	}](raw, editorCommandArgs("new_map"))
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
	source := newMapAltitudeSource(fmt.Sprintf("new/%dx%d", a.Width, a.Height), h)
	if a.Multiplayer {
		source += NewMapMultiplayer
	}
	return mapOpening{source: source, discard: a.Discard}, nil
}

// editorCommandArgs is the argument list of the command named name.
func editorCommandArgs(name string) []commandArg {
	for _, c := range editorCommandRows() {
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
	}](raw, editorCommandArgs("paint"))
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

// addCommandKinds are the kinds add_record adds: each kind with steps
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
	}](raw, editorCommandArgs("add_record"))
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

func (e *MapEditor) decodeSetField(raw json.RawMessage) (fieldEdit, error) {
	a, err := decodeArgs[struct {
		Kind  RecordKind
		Index int
		fieldArgs
	}](raw, editorCommandArgs("set_field"))
	if err != nil {
		return fieldEdit{}, err
	}
	v, err := e.fieldValue(a.Kind, a.Index, a.Key, a.Value, a.Text)
	return fieldEdit{Kind: a.Kind, Index: a.Index, Value: v}, err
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

func (e *MapEditor) decodeSetFields(raw json.RawMessage) (recordFields, error) {
	a, err := decodeArgs[struct {
		Kind   RecordKind
		Index  int
		Fields []fieldArgs
	}](raw, editorCommandArgs("set_fields"))
	if err != nil {
		return recordFields{}, err
	}
	if len(a.Fields) == 0 {
		return recordFields{}, words.Refuse("editor.refusal.fields_must_name_least")
	}
	return e.objectValues(a.Kind, a.Index, a.Fields)
}

func (e *MapEditor) decodeSetObject(raw json.RawMessage) (recordFields, error) {
	a, err := decodeArgs[struct {
		Kind   RecordKind
		Index  int
		Fields []fieldArgs
		Cell   []int
	}](raw, editorCommandArgs("set_object"))
	if err != nil {
		return recordFields{}, err
	}
	o, err := e.objectValues(a.Kind, a.Index, a.Fields)
	if err != nil {
		return o, err
	}
	if a.Cell != nil {
		r, _ := e.recordOf(a.Kind, a.Index)
		if !a.Kind.Editable() || !r.Spatial {
			return o, words.Refuse("editor.refusal.does_move", a.Kind)
		}
		if len(a.Cell) != 2 {
			return o, words.Refuse("editor.refusal.cell_is_two_integers")
		}
		c, err := e.cellOn(a.Cell[0], a.Cell[1])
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

func (e *MapEditor) recordAtOf(name string, raw json.RawMessage) (recordAt, error) {
	a, err := decodeArgs[recordArgs](raw, editorCommandArgs(name))
	if err != nil {
		return recordAt{}, err
	}
	r, err := e.recordOf(a.Kind, a.Index)
	if err != nil {
		return recordAt{}, err
	}
	if !r.Spatial || name == "clone_record" && !a.Kind.Editable() {
		return recordAt{}, words.Refuse("editor.refusal.record_does_stand_map", a.Kind)
	}
	c, err := e.cellOn(a.X, a.Y)
	return recordAt{Ref: RecordRef{Kind: a.Kind, Index: a.Index}, Cell: c}, err
}

func (e *MapEditor) decodeMoveRecord(raw json.RawMessage) (recordAt, error) {
	return e.recordAtOf("move_record", raw)
}

func (e *MapEditor) decodeCloneRecord(raw json.RawMessage) (recordAt, error) {
	return e.recordAtOf("clone_record", raw)
}

func (e *MapEditor) decodeDeleteRecord(raw json.RawMessage) (RecordRef, error) {
	a, err := decodeArgs[recordArgs](raw, editorCommandArgs("delete_record"))
	if err != nil {
		return RecordRef{}, err
	}
	_, err = e.recordOf(a.Kind, a.Index)
	return RecordRef{Kind: a.Kind, Index: a.Index}, err
}

type zoneArgs struct{ Zone, X, Y int }

func (e *MapEditor) decodeDropCell(raw json.RawMessage) (image.Point, error) {
	a, err := decodeArgs[zoneArgs](raw, editorCommandArgs("set_drop_cell"))
	if err != nil {
		return image.Point{}, err
	}
	if _, ok := e.dropZones(); ok {
		return image.Point{}, words.Refuse("editor.refusal.map_keeps_drop_zones")
	}
	return e.cellOn(a.X, a.Y)
}

func (e *MapEditor) decodeAddDropZone(raw json.RawMessage) (image.Point, error) {
	a, err := decodeArgs[zoneArgs](raw, editorCommandArgs("add_drop_zone"))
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
	a, err := decodeArgs[zoneArgs](raw, editorCommandArgs("move_drop_zone"))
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
	a, err := decodeArgs[zoneArgs](raw, editorCommandArgs("delete_drop_zone"))
	if err != nil {
		return 0, err
	}
	return a.Zone, e.zoneOf(a.Zone)
}

// triggerRowsArg is the schema of a write_trigger row list.
func triggerRowsArg(condition bool) map[string]any {
	props := map[string]any{"item": textArg("Item key from trigger_items"),
		"params": map[string]any{"type": "array", "description": "One entry per item parameter: an integer, a list of integers for a cell x,y or an area x1,y1,x2,y2, or a text: a dialogue file's name for a dialogue parameter, a global's name for a global parameter (a global also takes its number); missing trailing ones take their defaults",
			"items": map[string]any{"type": []string{"integer", "array", "string"}}}}
	help, most := "Actions, up to 4", 4
	if condition {
		props["comparison"] = intArg("For an item whose comparison the row chooses: 0..5")
		help, most = "Conditions, up to 3", 3
	} else if writeTriggerDialogue {
		parts := messagePartsArg()
		parts["description"] = "For one action row of a call whose item shows a message page (a.dialog): the parts of a new page the action shows, written with the trigger as one edit, as write_message writes them; the item's message parameter is then left out"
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

// writeTriggerDialogue lets a write_trigger action row whose item shows a
// message page carry parts: the trigger and the new page are one edit through
// the message builder write_message uses. False keeps three calls:
// write_trigger, the action index from its result, then write_message.
const writeTriggerDialogue = true

// triggerWrite is the trigger write_trigger writes and, with dialogue, the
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
	}](raw, editorCommandArgs("write_trigger"))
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
	a, err := decodeArgs[mapField](raw, editorCommandArgs("set_map_field"))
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

// packageWindowOnly are the mod package fields set_map_field leaves to W's
// route, which set_mod_field takes: the working folder, the output folder
// and the project's mission choice open or switch what the window edits, not
// a value of the package.
var packageWindowOnly = map[string]bool{"folder": true, "folder-open": true, "newmod": true, "closemod": true, "unpack": true, "unpack-replace": true, "output": true, "source": true, "map": true}

func (e *MapEditor) decodeResizeMap(raw json.RawMessage) (MapResize, error) {
	a, err := decodeArgs[struct {
		Width, Height int
		Anchor        string
		Crop, Dry     bool
	}](raw, editorCommandArgs("resize_map"))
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

// reliefArgs are randomize's settings of the random heights, the window's
// fields.
// The names say what they hold, so the numbers carry no description and the
// tool list stays small.
func reliefArgs() []commandArg {
	var args []commandArg
	for _, name := range []string{"cells_per_hill", "size_from", "size_to", "height_from", "height_to", "hollows", "even_height", "lowest", "highest"} {
		args = append(args, opt(name, map[string]any{"type": "integer"}))
	}
	return append(args,
		opt("shape", map[string]any{"type": "string", "enum": []string{"smooth", "step"}}),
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
	}](raw, editorCommandArgs("randomize"))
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

func (e *MapEditor) decodeUndo(raw json.RawMessage) (struct{}, error) {
	if _, err := decodeArgs[struct{}](raw, nil); err != nil {
		return struct{}{}, err
	}
	if !e.canStep(false) {
		return struct{}{}, words.Refuse("editor.refusal.there_nothing_undo")
	}
	return struct{}{}, nil
}

func (e *MapEditor) decodeRedo(raw json.RawMessage) (struct{}, error) {
	if _, err := decodeArgs[struct{}](raw, nil); err != nil {
		return struct{}{}, err
	}
	if !e.canStep(true) {
		return struct{}{}, words.Refuse("editor.refusal.there_nothing_redo")
	}
	return struct{}{}, nil
}

// mcpRun applies the command for an MCP call. It refuses while a window
// prompt waits for the person, as the path tools do; a host refusal shows on
// the status line as the window's own routes show it; the result names what
// changed.
func (c editorCommand) mcpRun(e *MapEditor, raw json.RawMessage) (any, error) {
	busy := e.mcpBusy()
	if c.window && e.objectTyping() && e.pathDialog.pending == nil && !e.prompt.modal() {
		// A window command works the popup whose field holds the keyboard.
		busy = nil
	}
	if busy != nil && c.name == "set_mod_field" && e.modLeavePending() && e.pathDialog.pending == nil {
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
	cells := true
	if commandTakes(c.args, "verbose") {
		var err error
		if raw, cells, err = takeVerbose(raw); err != nil {
			return nil, err
		}
	}
	ch, err := c.run(e, raw)
	if err != nil {
		var bad argumentError
		if !errors.As(err, &bad) {
			e.message = e.refusalText(err)
		}
		return nil, errors.New(e.mcpDisplay(e.formQuestionText(err, c.name)))
	}
	if c.window {
		return e.windowReport(ch), nil
	}
	if ch.from != nil {
		before = ch.from
	}
	return e.changeReport(before, ch, cells), nil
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
// an edit met is named by its title, with the call that answers it as the
// question's button does.
func (e *MapEditor) formQuestionText(err error, command string) string {
	var need *ScriptFormNeeded
	if !errors.As(err, &need) {
		return e.refusalText(err)
	}
	why := need.Why
	if why == "" {
		why = e.plainWord("editor.scriptform.title.help")
	}
	answer := "fold_script with extend true extends the map first"
	if command == "set_texts_inside" {
		answer = "extend true extends the map first"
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
	for i := 0; i < after.Width*after.Height; i++ {
		changed := false
		for _, p := range cellPlanes {
			if p.changed(a, b, i) {
				planes[p.name]++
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
