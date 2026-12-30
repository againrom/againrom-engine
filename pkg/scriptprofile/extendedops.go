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
	HeroSexOp   = 0x4110
	// UndressOp takes off everything a unit wears into its pack.
	UndressOp = 0x410e // DIV-6908
	WearOp    = 0x410f // DIV-7965
)

// The classes the hero class check's slot names by number.
const (
	HeroClassFighter = iota
	HeroClassMage
	HeroClassCount
)

const (
	HeroSexMale = iota
	HeroSexFemale
	HeroSexCount
)

// messageOp is the original's message action. One that asks for an
// interactive dialogue runs only on the extended record.
const messageOp = 2

// SendsMessage reports whether instant id is the message action.
func SendsMessage(id uint32) bool { return id == messageOp }

// The editor needs only the opcode. The simulation supplies the action bodies.
type OpID = Opcode[struct{}]
type ExtendedOp = ExtendedRow[struct{}]

type Opcode[T any] struct {
	Condition bool
	ID        uint32
	Arm       T
}

// ExtendedRow is one operation only the extended script record runs. Name
// keys the row; Ops are its opcodes. Interactive narrows the row to a
// message node that asks for an interactive dialogue. Held is how many of
// its nodes the original record holds. Word is the key of the refusal's
// words, which take the node count where Counted. Original is that
// Againrom's simulation runs it on a script of the original record too.
type ExtendedRow[T any] struct {
	Name        string
	Ops         []Opcode[T]
	Interactive bool
	Held        int
	Word        string
	Counted     bool
	Original    bool
}

// ExtendedOps is the one table of extended-record operations, in the order
// the editor's refusal names them. A new such operation is one row here.
var ExtendedOps = ExtendedRows(ExtendedArms[struct{}]{})

type ExtendedArms[T any] struct {
	Message, SetGlobal, AddGlobal, Teleport, GiveFolder, AddEntry, UnitOrder, MissionDoll, Undress, Wear T
}

func ExtendedRows[T any](a ExtendedArms[T]) []ExtendedRow[T] {
	check := func(id uint32) Opcode[T] { return Opcode[T]{Condition: true, ID: id} }
	action := func(id uint32, arm T) Opcode[T] { return Opcode[T]{ID: id, Arm: arm} }
	return []ExtendedRow[T]{
		{Name: "dialogue", Ops: []Opcode[T]{action(messageOp, a.Message)}, Interactive: true, Word: "editor.script.limit.dialogue", Counted: true},
		{Name: "leftcell", Ops: []Opcode[T]{check(UnitLeftCellOp)}, Word: "editor.script.limit.leftcell"},
		{Name: "global", Ops: []Opcode[T]{check(ReadGlobalOp), action(SetGlobalOp, a.SetGlobal), action(AddGlobalOp, a.AddGlobal)}, Word: "editor.script.limit.global", Counted: true, Original: true},
		{Name: "teleport", Ops: []Opcode[T]{action(TeleportCellOp, a.Teleport)}, Word: "editor.script.limit.teleport", Counted: true, Original: true},
		{Name: "documents", Ops: []Opcode[T]{action(GiveFolderOp, a.GiveFolder), action(AddEntryOp, a.AddEntry), check(RegisterOpenedOp), check(EntryReadOp)}, Word: "editor.script.limit.documents", Counted: true, Original: true},
		{Name: "unitorder", Ops: []Opcode[T]{action(UnitOrderOp, a.UnitOrder)}, Word: "editor.script.limit.unitorder", Original: true},
		{Name: "doll", Ops: []Opcode[T]{action(MissionDollOp, a.MissionDoll)}, Word: "editor.script.limit.doll", Counted: true, Original: true},
		{Name: "heroclass", Ops: []Opcode[T]{check(HeroClassOp)}, Word: "editor.script.limit.heroclass", Counted: true, Original: true},
		{Name: "herosex", Ops: []Opcode[T]{check(HeroSexOp)}, Word: "editor.script.limit.herosex", Counted: true, Original: true},
		{Name: "undress", Ops: []Opcode[T]{action(UndressOp, a.Undress)}, Word: "editor.script.limit.undress", Counted: true, Original: true},
		{Name: "wear", Ops: []Opcode[T]{action(WearOp, a.Wear)}, Word: "editor.script.limit.wear", Counted: true, Original: false},
	}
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
			if op.Condition == condition && op.ID == id {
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
			if !op.Condition && op.ID == id {
				return true
			}
		}
	}
	return false
}

func (row ExtendedRow[T]) Admits(extended bool) bool { return extended || row.Original }

// ExtendedRuns checks the record format. An action also needs a handler.
func ExtendedRuns(condition bool, id uint32, extended bool) bool {
	i := ExtendedOpAt(condition, id, false)
	return i >= 0 && ExtendedOps[i].Admits(extended)
}
