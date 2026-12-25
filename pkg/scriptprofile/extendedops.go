package scriptprofile

// The opcodes of Againrom's operations only the extended script record
// runs, named here alone: the operation rows, the editor and the
// simulation read these names.
const (
	ReadGlobalOp   = 0x4102 // DIV-5108
	SetGlobalOp    = 0x4103
	AddGlobalOp    = 0x4104
	UnitLeftCellOp = 0x4105 // DIV-5204
	TeleportCellOp = 0x4106 // DIV-5200
	// The document register operations: give a register's folder, add an
	// entry, and the two events of the documents screen's close.
	GiveFolderOp     = 0x4107
	AddEntryOp       = 0x4108
	RegisterOpenedOp = 0x4109
	EntryReadOp      = 0x410a
	UnitOrderOp      = 0x410b
	// MissionDollOp gives a unit a mod doll for the rest of its mission.
	MissionDollOp = 0x410c // DIV-6673
	// HeroClassOp checks the class of the campaign's starting hero.
	HeroClassOp = 0x410d
	// UndressOp takes off everything a unit wears into its pack.
	UndressOp = 0x410e // DIV-6908
)

// The classes the hero class check's slot names by number.
const (
	HeroClassFighter = iota
	HeroClassMage
	HeroClassCount
)

// messageOp is the original's message action. One that asks for an
// interactive dialogue runs only on the extended record.
const messageOp = 2

// SendsMessage reports whether instant id is the message action.
func SendsMessage(id uint32) bool { return id == messageOp }

// OpID is one opcode of an operation, a check (Condition) or an instant.
type OpID struct {
	Condition bool
	ID        uint32
}

// ExtendedOp is one operation only the extended script record runs. Name
// keys the row; Ops are its opcodes. Interactive narrows the row to a
// message node that asks for an interactive dialogue. Held is how many of
// its nodes the original record holds. Word is the key of the refusal's
// words, which take the node count where Counted. Original is that
// Againrom's simulation runs it on a script of the original record too.
type ExtendedOp struct {
	Name        string
	Ops         []OpID
	Interactive bool
	Held        int
	Word        string
	Counted     bool
	Original    bool
}

// ExtendedOps is the one table of extended-record operations, in the order
// the editor's refusal names them. A new such operation is one row here.
var ExtendedOps = []ExtendedOp{
	{Name: "dialogue", Ops: []OpID{{false, messageOp}}, Interactive: true, Word: "editor.script.limit.dialogue", Counted: true},
	{Name: "leftcell", Ops: []OpID{{true, UnitLeftCellOp}}, Word: "editor.script.limit.leftcell"},
	{Name: "global", Ops: []OpID{{true, ReadGlobalOp}, {false, SetGlobalOp}, {false, AddGlobalOp}}, Word: "editor.script.limit.global", Counted: true, Original: true},
	{Name: "teleport", Ops: []OpID{{false, TeleportCellOp}}, Word: "editor.script.limit.teleport", Counted: true, Original: true},
	{Name: "documents", Ops: []OpID{{false, GiveFolderOp}, {false, AddEntryOp}, {true, RegisterOpenedOp}, {true, EntryReadOp}}, Word: "editor.script.limit.documents", Counted: true, Original: true},
	{Name: "unitorder", Ops: []OpID{{false, UnitOrderOp}}, Word: "editor.script.limit.unitorder", Original: true},
	{Name: "doll", Ops: []OpID{{false, MissionDollOp}}, Word: "editor.script.limit.doll", Counted: true, Original: true},
	{Name: "heroclass", Ops: []OpID{{true, HeroClassOp}}, Word: "editor.script.limit.heroclass", Counted: true, Original: true},
	{Name: "undress", Ops: []OpID{{false, UndressOp}}, Word: "editor.script.limit.undress", Counted: true, Original: true},
}

// ExtendedOpAt is the index in ExtendedOps of the row of a node of the
// family with opcode id, -1 where the original record runs it.
// interactive is that the node asks for an interactive dialogue.
func ExtendedOpAt(condition bool, id uint32, interactive bool) int {
	for i, o := range ExtendedOps {
		if o.Interactive && !interactive {
			continue
		}
		for _, op := range o.Ops {
			if op == (OpID{condition, id}) {
				return i
			}
		}
	}
	return -1
}

// InteractiveParam is the second parameter that makes a message interactive.
const InteractiveParam = 1

// InteractiveDialogue reports whether an action node of opcode id with second plain parameter second is the interactive dialogue.
func InteractiveDialogue(id uint32, second int32) bool {
	if second != InteractiveParam {
		return false
	}
	for _, o := range ExtendedOps {
		if !o.Interactive {
			continue
		}
		for _, op := range o.Ops {
			if op == (OpID{false, id}) {
				return true
			}
		}
	}
	return false
}

// ExtendedRuns reports whether Againrom's simulation runs a node of the
// family with opcode id that the row of an extended-record operation
// names, on the extended machine where extended, else on the original.
// False for an opcode no row names.
func ExtendedRuns(condition bool, id uint32, extended bool) bool {
	i := ExtendedOpAt(condition, id, false)
	return i >= 0 && (extended || ExtendedOps[i].Original)
}
