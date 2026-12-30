package ui

import (
	"image"

	"againrom/pkg/scriptprofile"
)

// InspectionScriptModel is the map's script as the trigger editor reads it:
// its nodes and triggers with the document record each one is, the places
// the triggers name, and what each kind of node parameter can name.
type InspectionScriptModel struct {
	Conditions, Actions []InspectionScriptNode
	Triggers            []InspectionTrigger
	Areas               []InspectionArea
	// Targets are named values by host parameter kind.
	Targets map[uint32][]InspectionScriptTarget
	// Labels are the mapmaker's names of variables (UTF-8) by number; a named
	// one is a variable before any node addresses it. Cells are the registers
	// the game keeps the variables in, by number.
	Labels map[uint32]string
	Cells  map[uint32]uint32
	// Taken are the numbers a new variable may not have, in order: those of
	// the variables and of the dialogue replies shown once.
	Taken []uint32
	// Catalog is what the host's decoder knows of the operations.
	Catalog InspectionScriptCatalog
	// Extended is set on a map whose triggers are the Againrom script
	// record's (DIV-4599): any number of conditions in OR groups and of
	// actions, up to scriptprofile.Extended, and Variables variables.
	Extended  bool
	Variables int
	// Limits is the script profile of the map's game; its zero value is the
	// first game's.
	Limits scriptprofile.Profile
}

// Profile is the limits and operation vocabulary of the map's script: the
// editor's profile the host set in Limits.
func (m *InspectionScriptModel) Profile() scriptprofile.Profile {
	if m == nil {
		return scriptprofile.Profile{}
	}
	return m.Limits
}

// ScriptFormNeeded answers an edit of an original map that needs the extended
// script: the 184-byte trigger record or the original counts cannot hold it,
// Why the host's refusal. Nothing is written; the editor asks before it
// changes the form.
type ScriptFormNeeded struct {
	Why string
}

func (n *ScriptFormNeeded) Error() string { return n.Why }

// InspectionScriptForm is implemented by edits whose host moves the map's
// triggers between the two forms, each as one edit: ExtendScript into the
// Againrom script record, FoldScript back into type-7 trigger records.
// SaveFolds reports that a save to path takes the original form and loses
// nothing by it.
type InspectionScriptForm interface {
	ExtendScript() (*InspectionDocument, error)
	FoldScript() (*InspectionDocument, error)
	SaveFolds(path string) bool
}

// InspectionScriptCatalog is the operations a node can run: the opcodes of
// each family with whether a claim names them, the group commands, and each
// operation's parameter signature where a claim states one.
type InspectionScriptCatalog struct {
	Checks, Actions []InspectionScriptOperation
	GroupCommands   []uint32
	Signature       func(condition bool, opcode, command uint32) ([10]InspectionScriptSlot, bool)
	ParameterKind   func(condition bool, opcode uint32, types [10]uint32, slot int) uint32
	// Decoded is the host's test of an operation a claim reads, by which it
	// takes or refuses an edit of a node. Checks and Actions list only the
	// operations a new node is offered.
	Decoded func(condition bool, opcode uint32) bool
}

// InspectionScriptOperation is one opcode and whether a claim names it.
type InspectionScriptOperation struct {
	Opcode uint32
	Named  bool
	// Againrom marks an operation the original lacks; a map holding one is
	// Againrom-only (DIV-4009).
	Againrom bool
}

// InspectionScriptSlot is one parameter slot of a signature: its type code
// and the role a claim gives it; a cell's Y slot has no role.
type InspectionScriptSlot struct {
	Type uint32
	Role string
}

// The parameter type codes of a node slot (ALM-TRIG-046).
const (
	scriptNone uint32 = iota
	scriptInt
	scriptGroup
	scriptPlayer
	scriptUnit
	scriptX
	scriptY
	scriptConst
	scriptItem
	scriptStructure
)

// ScriptVariableParameter is a view kind, not an ALM type.
const ScriptVariableParameter = scriptprofile.ParamVariable

const ScriptMessageParameter = scriptprofile.ParamMessage

const NewMessageChoice int64 = 1 << 32

// NewGlobalChoice is the choice that adds a global variable to the mod.
const NewGlobalChoice int64 = 1 << 33

// NewVariableChoice is the choice that asks a new variable's number and name.
const NewVariableChoice int64 = 1 << 34

const (
	ScriptSpellParameter      = scriptprofile.ParamSpell
	ScriptEntrySpellParameter = scriptprofile.ParamEntrySpell
	ScriptAreaSpellParameter  = scriptprofile.ParamAreaSpell
	ScriptPropertyParameter   = scriptprofile.ParamProperty // the unit property action 34's selector names
	ScriptGlobalParameter     = scriptprofile.ParamGlobal   // a global variable of the open mod
	// The sub-objective action 36 sets and the state it sets.
	ScriptObjectiveParameter      = scriptprofile.ParamObjective
	ScriptObjectiveStateParameter = scriptprofile.ParamObjectiveState
	// The doll the change-doll action gives.
	ScriptDollParameter = scriptprofile.ParamDoll
	// The class the hero class check names.
	ScriptHeroClassParameter = scriptprofile.ParamHeroClass
	ScriptHeroSexParameter   = scriptprofile.ParamHeroSex
	// A register of the open mod's documents and an entry of one.
	ScriptRegisterParameter = scriptprofile.ParamRegister
	ScriptEntryParameter    = scriptprofile.ParamEntry
)

// operations are the catalog's operations of a family.
func (c InspectionScriptCatalog) operations(condition bool) []InspectionScriptOperation {
	if condition {
		return c.Checks
	}
	return c.Actions
}

// againrom reports that the catalog marks opcode as an Againrom operation.
func (c InspectionScriptCatalog) againrom(condition bool, opcode uint32) bool {
	for _, op := range c.operations(condition) {
		if op.Opcode == opcode {
			return op.Againrom
		}
	}
	return false
}

// named reports that a claim names the opcode.
func (c InspectionScriptCatalog) named(condition bool, opcode uint32) bool {
	if c.Decoded != nil {
		return c.Decoded(condition, opcode)
	}
	for _, op := range c.operations(condition) {
		if op.Opcode == opcode {
			return op.Named
		}
	}
	return false
}

// signature is the operation's signature, false where none is stated.
func (c InspectionScriptCatalog) signature(condition bool, opcode, command uint32) ([10]InspectionScriptSlot, bool) {
	if c.Signature == nil {
		return [10]InspectionScriptSlot{}, false
	}
	return c.Signature(condition, opcode, command)
}

// nodeSignature is the signature a node of opcode with command takes, and
// that command: a group command whose command states none takes its row's
// fallback command.
func (e *MapEditor) nodeSignature(condition bool, opcode, command uint32) ([10]InspectionScriptSlot, uint32, bool) {
	c := e.doc.Script.Catalog
	sig, ok := c.signature(condition, opcode, command)
	if row, found := scriptprofile.OpRow(e.doc.Script.Profile().Ops, condition, opcode); !ok && found && row.Fallback != 0 {
		command = row.Fallback
		sig, ok = c.signature(condition, opcode, command)
	}
	return sig, command, ok
}

// InspectionScriptNode is one condition or action node.
type InspectionScriptNode struct {
	Record            int // its document record
	ID, Opcode        uint32
	Label             string // UTF-8, the text its name field edits
	VariableLabel     string // the label that names the variable of a preset node, "" for none
	Types, Values     [10]uint32
	AddressesVariable bool
	VariableRegister  uint32
	// Texts are the text fields the node's format states beside its name,
	// each in UTF-8; nil: none.
	Texts []InspectionField
}

// InspectionTrigger is one trigger: its condition pairs, comparisons,
// actions and once flag. An original trigger spells every slot of its
// record, three pairs and four actions, an empty one 0; an extended one
// spells the conditions and actions it holds, Group naming each
// condition's OR group.
type InspectionTrigger struct {
	Record                  int
	Name                    string // UTF-8, the text its name field edits
	Left, Right, Cmp, Group []uint32
	Acts                    []uint32
	Once                    uint32
	// Heroes names the starting hero condition of each row that states one
	// in place of a condition pair, in step with Left; a dialogue reply's
	// hero conditions use it.
	Heroes []string
}

// GroupOf is condition p's OR group, 0 past the groups t spells.
func (t *InspectionTrigger) GroupOf(p int) uint32 {
	if p < 0 || p >= len(t.Group) {
		return 0
	}
	return t.Group[p]
}

// The shapes of an area.
const (
	AreaCell   = iota // one cell
	AreaBox           // a box between two corners
	AreaSquare        // the cells within a distance of a centre
)

// InspectionArea is one place a trigger names: the cells Rect covers (Max
// exclusive), drawn as Shape.
type InspectionArea struct {
	Trigger int // the index in Triggers
	Node    int // the document record of the node that names it
	Shape   int
	Rect    image.Rectangle
	Centre  image.Point
	Radius  int
	// Slots are the node's parameter slots the cells come from: a box's
	// X, Y, X2, Y2, a cell's or a square's centre X, Y in the first two;
	// -1 where none. An area with no slots has no handles.
	Slots [4]int
	// RadiusNode is the document record of the condition whose slot
	// RadiusSlot holds a square's radius plus RadiusBias; -1 for none.
	RadiusNode, RadiusSlot, RadiusBias int
}

// InspectionScriptTarget is one value a parameter can name, the document
// record link (-1 none, <=-2 a variable row), member count and display name.
type InspectionScriptTarget struct {
	Value   uint32
	Record  int
	Members int
	Name    string
	Choice  string
	// Of is the register an entry target belongs to.
	Of uint32
	// NewChoice is the create row's marker this target stands for, 0 for a
	// record.
	NewChoice int64
	// Text is a message page's whole text, line by line; the choice label
	// shows its first line.
	Text string
	// Page is the page of the workspace's pages scope that holds the text;
	// "": the message window opens it.
	Page string
	Uses []InspectionScriptUse
	// Held are the document records a group value names: the units in it.
	Held []int
}

// newRecordRow is one choice that creates a record from a parameter list: its
// marker, the refusal a command or host edit gives it, the script parameter
// kind whose fields offer it, whether the editor's field offers it, the
// creation a list handler runs on that field, and whether a host edit makes
// the record itself rather than refusing the choice.
type newRecordRow struct {
	choice  int64
	refusal string
	param   uint32
	fits    func(*MapEditor, int) bool
	create  func(*MapEditor, int) error
	host    func(InspectionMessageMaker, InspectionMessageOwner) (*InspectionDocument, error)
}

// InspectionMessageMaker is the host edit a create row makes a message with.
type InspectionMessageMaker interface {
	NewMessage(owner InspectionMessageOwner) (*InspectionDocument, error)
}

// newRecordRows is the one table of create choices, in the order the list
// handlers try them; init sets it, as its creations reach the table's readers.
var newRecordRows []newRecordRow

func init() {
	newRecordRows = []newRecordRow{
		{NewGlobalChoice, "a new global is added on the Globals page", ScriptGlobalParameter, (*MapEditor).globalChoiceField, (*MapEditor).newGlobal, nil},
		{NewVariableChoice, "a new variable is named by a number no variable has yet", ScriptVariableParameter, (*MapEditor).variableChoiceField, (*MapEditor).newVariable, nil},
		{NewMessageChoice, "a new message is written in the window's message editor", ScriptMessageParameter, (*MapEditor).messageField, newMessageRow, InspectionMessageMaker.NewMessage},
	}
}

// HostCreate is the host edit that makes the record a create choice names,
// and the parameter kind it fills; ok is false when the row has none.
func HostCreate(value int64) (param uint32, make func(InspectionMessageMaker, InspectionMessageOwner) (*InspectionDocument, error), ok bool) {
	if r := newRecordRowOf(value); r != nil && r.host != nil {
		return r.param, r.host, true
	}
	return 0, nil, false
}

// createChoice is the create choice of a script parameter kind, read from the
// table.
func createChoice(param uint32) int64 {
	for i := range newRecordRows {
		if newRecordRows[i].param == param {
			return newRecordRows[i].choice
		}
	}
	return 0
}

func newMessageRow(e *MapEditor, f int) error {
	e.newMessage(f)
	return nil
}

// newRecordRowOf is the create row value names, nil for a record value.
func newRecordRowOf(value int64) *newRecordRow {
	for i := range newRecordRows {
		if newRecordRows[i].choice == value {
			return &newRecordRows[i]
		}
	}
	return nil
}

// NewChoiceRefusal is the word a command or host edit gives a create choice
// value; ok is false for a record value.
func NewChoiceRefusal(value int64) (word string, ok bool) {
	if r := newRecordRowOf(value); r != nil {
		return r.refusal, true
	}
	return "", false
}

func (t InspectionScriptTarget) ChoiceValue() int64 {
	if t.NewChoice != 0 {
		return t.NewChoice
	}
	return int64(t.Value)
}

// InspectionScriptUse is one parameter and the triggers naming its node.
type InspectionScriptUse struct {
	Node, Slot int
	Triggers   []int
}

// targetOpen reports that OpenTarget admits t for kind and value.
func targetOpen(t *InspectionScriptTarget, kind, value uint32) bool {
	return t.NewChoice == 0 && t.Value == value && (t.Record >= 0 || kind == ScriptVariableParameter && t.Record <= -2 || kind == scriptGroup && value != 0 && t.Members > 0 || kind == ScriptMessageParameter)
}

// OpenTarget admits exactly the host choices that parameter Open can follow.
func (m *InspectionScriptModel) OpenTarget(kind, value uint32) *InspectionScriptTarget {
	if m == nil || kind == scriptItem || kind == scriptUnit && value >= 10001 {
		return nil
	}
	for i := range m.Targets[kind] {
		if t := &m.Targets[kind][i]; targetOpen(t, kind, value) {
			return t
		}
	}
	return nil
}

func (t InspectionScriptTarget) ChoiceText() string {
	if t.Choice != "" {
		return t.Choice
	}
	return t.Name
}
