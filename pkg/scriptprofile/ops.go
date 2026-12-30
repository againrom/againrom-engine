package scriptprofile

import (
	"fmt"
	"slices"
	"strconv"
)

// The one table of script operations: a row per (game profile, family, id)
// holding the operation's name, its editor word, its parameter signature and
// whether it addresses a variable register. The decoder's names, the editor's
// operation words, the catalog and the inspection's operation text all read
// these rows; a difference between the games is a row or a Vocabulary field.

// The parameter type codes of a node slot.
const (
	slotInt       = 1
	slotGroup     = 2
	slotPlayer    = 3
	slotUnit      = 4
	slotX         = 5
	slotY         = 6
	slotConst     = 7
	slotItem      = 8
	slotStructure = 9
)

// Slot is one parameter slot of a signature: its type code and the role word
// of what the operation reads it as. A cell is an X slot followed by a Y
// slot, and the X slot carries the role.
type Slot struct {
	Type uint32
	Role string
}

// Shape is the map area a condition draws beyond its named cells.
type Shape uint8

const (
	ShapeNone Shape = iota
	ShapeBox
	ShapeSquare
	ShapeUnitSquare
	ShapeDistance
)

// Op is one operation row. Name is the decoder's text ("" where no claim
// names it), Word the editor's word key ("" where the editor shows the
// fallback of the game's Vocabulary). Decoded is that a claim reads what the
// operation does; Offered that the editor lists it, in table order. Again is
// an Againrom operation. Register is that the operation addresses a variable
// register in its first parameter. Signature is the parameter slots, nil
// where none is stated.
type Op struct {
	Ops       Ops
	Condition bool
	ID        uint32
	Name      string
	Word      string
	Decoded   bool
	Offered   bool
	NoOp      bool
	BuildOnly bool
	Again     bool
	Register  bool
	Shape     Shape
	Signature []Slot
	// CopyRefused is the word of the refusal of a trigger copy holding a
	// node of the operation, which takes the node's id; "" where it copies.
	CopyRefused string
	// CopyNamed is that a trigger copy names the operation's node itself
	// rather than a copy of it.
	CopyNamed bool
	// EffectUnread is that a claim reads the operation's slots but not what
	// it does: the trigger wizard offers no ready row of it.
	EffectUnread bool
	// Order variants omit the command in slot 0. A group goes in the last
	// slot unless the signature places it. Other variants hold every slot.
	Variants []Variant
	Grouped  bool
	// Fallback is the command a grouped node takes where its own states no
	// signature; 0 for none.
	Fallback        uint32
	Presets         []WizardPreset
	WizardSignature []Slot // editor-authored slots when the raw signature is unknown
}

// WizardPreset describes one reading of an operation in the trigger wizard.
// Fields selects a control by slot role. Compared names an editable constant,
// PeerWord a second node, and Fixed the values of trailing, uneditable slots.
type WizardPreset struct {
	Order                   int
	Word, Hint, SubjectWord string
	Command                 uint32
	GroupFirst, Variant     bool
	Fields                  map[string]string
	ExtraSlots              []Slot
	Fixed                   []uint32
	Cmp                     int
	ChooseCmp, Holds        bool
	Right                   int64
	RightType               uint32
	Also                    [][2]int64
	Compared, PeerWord      string
	DialogSource            string
}

// ReadyPresets returns the authored readings, or the ordinary reading of an
// offered, decoded operation. An explicit empty list omits an operation.
func (o Op) ReadyPresets() []WizardPreset {
	if o.Presets != nil || !o.Offered || !o.Decoded || o.Again || o.EffectUnread || o.ID >= constantOp {
		return o.Presets
	}
	if o.Condition {
		return []WizardPreset{{ChooseCmp: true, Compared: "value", Right: 1}}
	}
	return []WizardPreset{{}}
}

// Slots combines the operation's signature with any additional authored
// slots. Fixed values take their types from the end of that layout.
func (p WizardPreset) Slots(op Op, command uint32) ([10]Slot, [][2]uint32, bool) {
	if !op.HasSignature() {
		op.Signature = op.WizardSignature
	}
	slots, ok := op.Slots(command)
	end := len(slots)
	for end > 0 && slots[end-1].Type == 0 {
		end--
	}
	if !ok || end+len(p.ExtraSlots) > len(slots) {
		return slots, nil, false
	}
	end += copy(slots[end:], p.ExtraSlots)
	if len(p.Fixed) > end {
		return slots, nil, false
	}
	var fixed [][2]uint32
	for i, value := range p.Fixed {
		at := end - len(p.Fixed) + i
		fixed = append(fixed, [2]uint32{slots[at].Type, value})
		slots[at] = Slot{}
	}
	return slots, fixed, true
}

// Variant is the reading of a node whose first parameter holds Value: its
// name, word key ("" where the command panel names it) and slots. Follows maps
// a cell's X slot to the X slot of the cell it copies while they hold one cell.
type Variant struct {
	Value     uint32
	Name      string
	Word      string
	Signature []Slot
	Defaults  map[int]uint32
	Follows   map[int]int
}

// Variant is the variant for first parameter value, false where none is.
func (o Op) Variant(value uint32) (Variant, bool) {
	for _, v := range o.Variants {
		if v.Value == value {
			return v, true
		}
	}
	return Variant{}, false
}

const groupSlotType = 2

func (o Op) IsOrder() bool { return o.Grouped || !o.Condition && o.ID == UnitOrderOp }

// OrderSlot is the first group slot of types when o is the group command row.
func (o Op) OrderSlot(types [10]uint32) (int, bool) {
	if !o.Grouped {
		return 0, false
	}
	for slot, t := range types {
		if t == groupSlotType {
			return slot, true
		}
	}
	return 0, false
}

// Values are the variants' first-parameter values, in order.
func (o Op) Values() []uint32 {
	var out []uint32
	for _, v := range o.Variants {
		out = append(out, v.Value)
	}
	return out
}

// HasSignature reports that a claim states the operation's parameter slots.
func (o Op) HasSignature() bool { return o.Signature != nil }

// Slots are the ten parameter slots of the operation, false where no claim
// states them; value is the first parameter of an operation with variants.
func (o Op) Slots(value uint32) ([10]Slot, bool) {
	var out [10]Slot
	s, ok := o.Signature, o.HasSignature()
	v, found := o.Variant(value)
	if o.IsOrder() {
		s, ok = v.Signature, found
		if ok && o.Grouped && !slices.ContainsFunc(s, func(x Slot) bool { return x.Type == slotGroup }) {
			out[9] = group[0]
		}
		s = append([]Slot{{slotConst, "command"}}, s...)
	} else if found {
		s = v.Signature
	}
	if ok {
		copy(out[:], s)
	}
	return out, ok
}

// Vocabulary is what differs between the games' operation vocabularies
// beyond the rows: the fallback word of an operation with no word, whether
// the inspection names an undecoded operation by its number, whether its
// parameters carry the first game's message, spell, property and variable
// kinds, and whether an undecoded operation's fields stay read-only.
type Vocabulary struct {
	CheckWord, ActionWord string
	Naming                NameRule
	Kinds                 KindRule
	Fields                FieldRule
	// ObjectType is the parameter type whose value is the identity of a
	// type-4 object of the same map, 0 where no type is.
	ObjectType uint32
	// CellMove is the cell event that moves a unit reaching the cell's
	// centre to the event's target cell, 0 where no event does.
	CellMove uint32
	// Unknown and Edges are the inspection's notes (InspectRule).
	// Unknown: an operation with no word is an issue.
	Unknown InspectRule
	// Edges: a box condition's edge rules are noted as unknown.
	Edges InspectRule
	// ActionCells is the last action with a dispatch cell, ActionNoCell the
	// ones inside that range with none; 0: not read.
	ActionCells  uint32
	ActionNoCell []uint32
}

// ActionOutcome is what the game does with an action no row decodes.
type ActionOutcome uint8

const (
	// ActionUnread: no claim states it.
	ActionUnread ActionOutcome = iota
	// ActionNoBody: it compiles and the dispatch runs an arm with no body.
	ActionNoBody
	// ActionDropped: the compiler gives it no slot.
	ActionDropped
)

// ActionOutcomeOf is the outcome of operation op (R2-ENGINE-2657,
// R2-ENGINE-2503): above the compiler parameter's number the signed operation
// is dropped, below it compiles.
func (v Vocabulary) ActionOutcomeOf(op uint32) ActionOutcome {
	if v.ActionCells == 0 {
		return ActionUnread
	}
	switch signed := int32(op); {
	case signed > constantOp:
		return ActionDropped
	case signed < 1 || signed > int32(v.ActionCells) || slices.Contains(v.ActionNoCell, op):
		return ActionNoBody
	}
	return ActionUnread
}

// InspectRule is whether the inspection makes one of its notes.
type InspectRule uint8

const (
	// NoNote makes no note.
	NoNote InspectRule = iota
	// Noted makes the note.
	Noted
)

// CellMoveEvent is the second game's cell event 23, a move to the target
// cell, whether action 25 or a type-9 record writes it (R2-ENGINE-1776,
// R2-ENGINE-1778).
const CellMoveEvent = 23

// FirstCellMoveEvent is the first game's cell record spell 26: a unit whose
// step ends centred on the cell moves to tail bytes 4 and 5 (TRIG-CELLTAIL-035,
// MOVE-129). A type-9 record writes it; instant 25 stores x 0 there.
const FirstCellMoveEvent = 26

// NameRule is how an operation's name is written where no claim reads it.
type NameRule uint8

const (
	// NameWord writes the name a claim reads, or the raw id where none does.
	NameWord NameRule = iota
	// NumberedUndecoded writes an undecoded operation by its number.
	NumberedUndecoded
)

// KindRule is whether parameters carry the first game's message, spell,
// property and variable kinds.
type KindRule uint8

const (
	// EventKinds types a parameter by the type its node stores, but for the
	// number a send-event action names its mission text section by
	// (R2-ENGINE-050).
	EventKinds KindRule = iota
	// FirstKinds types a parameter by the first game's kinds.
	FirstKinds
)

// FieldRule is whether an undecoded operation's fields stay read-only.
type FieldRule uint8

const (
	// FieldsEditable leaves every field of a node editable.
	FieldsEditable FieldRule = iota
	// UndecodedReadOnly keeps the fields of an undecoded operation read-only.
	UndecodedReadOnly
)

// Undecoded is the fallback word key of a condition or an action.
func (v Vocabulary) Undecoded(condition bool) string {
	if condition {
		return v.CheckWord
	}
	return v.ActionWord
}

var vocabularies = [...]Vocabulary{
	OpsFirst: {CheckWord: "editor.check.unnamed", ActionWord: "editor.action.unnamed", Kinds: FirstKinds,
		Unknown: Noted, Edges: Noted, CellMove: FirstCellMoveEvent},
	// A type-9 value is a type-4 id of the map (R2-ENGINE-1725). The loader
	// tests no node or trigger word and the compiler reads a node's word
	// +0x48 nowhere found, so a new node holds zero there and in its texts
	// (R2-ENGINE-1728).
	OpsSecond: {CheckWord: "editor.op.undecoded", ActionWord: "editor.op.undecoded", Naming: NumberedUndecoded, Fields: UndecodedReadOnly, ObjectType: 9,
		CellMove: CellMoveEvent, Kinds: EventKinds, ActionCells: 39, ActionNoCell: []uint32{37}},
}

// VocabularyOf is the vocabulary of a game's operations.
func VocabularyOf(ops Ops) Vocabulary { return vocabularies[ops] }

type opKey struct {
	ops       Ops
	condition bool
	id        uint32
}

var (
	opIndex = map[opKey]Op{}
	opLists = map[opKey][]Op{} // by (ops, condition), id 0
)

func init() {
	for _, group := range [][]Op{firstChecks, firstActions, secondChecks, secondActions} {
		for _, o := range group {
			opIndex[opKey{o.Ops, o.Condition, o.ID}] = o
			k := opKey{o.Ops, o.Condition, 0}
			opLists[k] = append(opLists[k], o)
		}
	}
}

// OpRow is the row of an operation, false where the game has none.
func OpRow(ops Ops, condition bool, id uint32) (Op, bool) {
	o, ok := opIndex[opKey{ops, condition, id}]
	return o, ok
}

// PartyHeroesGroup is the group parameter value that names every live hero of
// the player's party. It is an extension of both games: a map record's group
// word is a full dword and the shipped authored ids are small, so the next to
// last dword is one the unit group field refuses and the editor's group counter
// stops below. A map that already holds it keeps its bytes and the value
// shadows that group.
const PartyHeroesGroup uint32 = 0xfffffffe

// The Player's group values are the group parameter values that name every
// live unit of one player, mercenaries included. The map format holds one
// dword per parameter, so the player number rides in the value: PlayerGroupBase
// plus the player's 1-based roster slot. A game's Player's groups are those of
// the Player numbers its relation matrix indexes, 1 through Players-1. The
// band 0xffffff01..0xffffff31 of the first game and ..0xffffff45 of the second
// sit above every group id the editor hands out and below PartyHeroesGroup,
// so no two reserved values meet. A value past a game's band is an ordinary
// group there.
const PlayerGroupBase uint32 = 0xffffff00

// PlayerGroupValue is the group parameter value of player's group.
func PlayerGroupValue(player uint32) uint32 { return PlayerGroupBase + player }

// PlayerGroupOf is the Player a Player's group value names in p's game, false
// for any other value. It is the one resolver of a Player's group value.
func (p Profile) PlayerGroupOf(v uint32) (uint32, bool) {
	if v > PlayerGroupBase && v-PlayerGroupBase < p.Players {
		return v - PlayerGroupBase, true
	}
	return 0, false
}

// ReservedGroup reports a group value the engine gives a meaning in p's game
// and the unit group field refuses to an authored group: Main Heroes, or the
// Player's group of a Player p's game has. A value past that band is an
// ordinary authored group. It is the one rule of the reserved band.
func (p Profile) ReservedGroup(v uint32) bool {
	if v == PartyHeroesGroup {
		return true
	}
	_, ok := p.PlayerGroupOf(v)
	return ok
}

// OrderGroup reports a group value a group command can name in p's game: Main
// Heroes and every authored group, not a Player's group. It is the one rule of
// both the write that refuses a Player's group and the lists that offer groups.
func (p Profile) OrderGroup(v uint32) bool {
	return v == PartyHeroesGroup || !p.ReservedGroup(v)
}

// GroupRow is the game's action row whose first parameter is a group
// command, false where it has none.
func GroupRow(ops Ops) (Op, bool) {
	for _, o := range opLists[opKey{ops, false, 0}] {
		if o.Grouped {
			return o, true
		}
	}
	return Op{}, false
}

// OpRows are every row of a game's family, in table order.
func OpRows(ops Ops, condition bool) []Op { return opLists[opKey{ops, condition, 0}] }

// AddressesRegister reports that operation id of the family addresses a
// variable register; every game's rows name the same ids.
func AddressesRegister(condition bool, id uint32) bool {
	for ops := range opsProfiles.Rows() {
		if o, ok := OpRow(Ops(ops), condition, id); ok && o.Register {
			return true
		}
	}
	return false
}

// globalRole is the role of the slot that names a mod global.
const globalRole = "global"

// AddressesGlobal reports that operation id of the family names a mod global
// in its first parameter; every game's rows name the same ids (DIV-5108).
func AddressesGlobal(condition bool, id uint32) bool {
	for ops := range opsProfiles.Rows() {
		if o, ok := OpRow(Ops(ops), condition, id); ok && len(o.Signature) > 0 && o.Signature[0].Role == globalRole {
			return true
		}
	}
	return false
}

func unit(role string) []Slot   { return []Slot{{slotUnit, role}} }
func number(role string) []Slot { return []Slot{{slotInt, role}} }
func cell(role string) []Slot   { return []Slot{{slotX, role}, {slotY, ""}} }
func player(role string) []Slot { return []Slot{{slotPlayer, role}} }

var (
	group     = []Slot{{slotGroup, "group"}}
	item      = []Slot{{slotItem, "item"}}
	structure = []Slot{{slotStructure, "structure"}}
)

// sig joins slot lists into one non-nil signature.
func sig(parts ...[]Slot) []Slot {
	out := []Slot{}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// The Againrom operations' opcodes both records run and the build-time
// constant operation; extendedops.go names the extended record's own.
const (
	constantOp  = 0x10002
	formOp      = 0x10003
	healthBelow = 0x4101
	undying     = 0x4100
)

// firstCommandVariants and secondCommandVariants are each game's action 6
// commands (ALM-TRIG-045, TRIG-GROUPBOUNDS-136; the second game's vectors are
// R2-ASSET-363's, its operands R2-ENGINE-1726's, selector 2's cell Medium).
// Follow (15) places the target group right after the command.
var firstCommandVariants = []Variant{
	{Value: 1, Signature: number("value")}, {Value: 2, Signature: cell("cell")}, {Value: 3, Signature: sig()},
	{Value: 4, Signature: cell("cell")}, {Value: 5, Signature: cell("cell")}, {Value: 10, Signature: unit("unit")},
	{Value: 11, Signature: sig(unit("unit"), number("range"))}, {Value: 14, Signature: cell("cell")},
	{Value: 15, Signature: sig(group, unit("unit"), number("range"))}, {Value: 17, Signature: sig()}, {Value: 18, Signature: sig()},
}

var secondCommandVariants = []Variant{
	{Value: 1, Signature: number("value")}, {Value: 2, Signature: cell("cell")}, {Value: 3, Signature: sig()},
	{Value: 4, Signature: cell("cell")}, {Value: 5, Signature: cell("cell")}, {Value: 10, Signature: unit("unit")},
	{Value: 11, Signature: sig(unit("unit"), number("value"))}, {Value: 14, Signature: cell("cell")},
	{Value: 15, Signature: sig(group, unit("unit"), number("value"))}, {Value: 17, Signature: sig()}, {Value: 18, Signature: number("value")},
}

// Put the recipient before any target so both bind in file order.
func unitOrderRow(ops Ops, commands []Variant, order int) Op {
	variants := []Variant{{Value: 0, Signature: unit("recipient")}}
	for _, v := range commands {
		slots := unit("recipient")
		for _, s := range v.Signature {
			if s.Type == slotGroup {
				continue
			}
			if s.Type == slotUnit {
				s.Role = "unit2"
			}
			slots = append(slots, s)
		}
		v.Signature = slots
		variants = append(variants, v)
	}
	return Op{Ops: ops, ID: UnitOrderOp, Name: "Order a unit", Word: "editor.wizard.a.unitorder", Decoded: true, Offered: true, Again: true,
		Variants: variants, Presets: []WizardPreset{{Order: order, Fields: map[string]string{"range": "range"}}}}
}

// worded is variants with the word key format gives each value.
func worded(variants []Variant, format string) []Variant {
	out := slices.Clone(variants)
	for i := range out {
		out[i].Word = fmt.Sprintf(format, out[i].Value)
	}
	return out
}

// The first game's rows. An operation with no row is read by its raw number.
var firstChecks = []Op{
	{Condition: true, ID: 1, Name: "Group count", Word: "editor.check.op1", Decoded: true, Offered: true, Signature: sig(group), // TRIG-COUNT-015
		Presets: []WizardPreset{{Order: 6, Word: "editor.wizard.c.groupcount", ChooseCmp: true, Compared: "count"}}},
	{Condition: true, ID: 2, Name: "Unit in box", Word: "editor.check.op2", Decoded: true, Offered: true, Shape: ShapeBox, Signature: sig(unit("unit"), cell("corner"), cell("corner2")), // TRIG-CHECKGEOM-130
		Presets: []WizardPreset{{Order: 1, Word: "editor.wizard.c.heroarea", Right: 1, Also: [][2]int64{{1, 0}}}}},
	{Condition: true, ID: 3, Name: "Unit in distance square", Word: "editor.check.op3", Decoded: true, Offered: true, Shape: ShapeSquare, Signature: sig(unit("unit"), cell("cell"), number("radius")), // TRIG-DIST-014
		Presets: []WizardPreset{{Order: 3, Word: "editor.wizard.c.unitnear", Right: 1, Fields: map[string]string{"radius": "radius"}}}},
	{Condition: true, ID: 4, Name: "Unit field (selector 6)", Word: "editor.check.op4", Decoded: true, Offered: true, Signature: sig(unit("unit"), number("selector")), // TRIG-CHECK-051
		Presets: []WizardPreset{{Order: 12, Word: "editor.wizard.c.health", Fixed: []uint32{6}, Cmp: 2, ChooseCmp: true, Compared: "health"}}},
	{Condition: true, ID: 5, Name: "Unit alive", Word: "editor.check.op5", Decoded: true, Offered: true, Signature: sig(unit("unit")), // TRIG-CHECKGEOM-130
		Presets: []WizardPreset{
			{Order: 5, Word: "editor.wizard.c.unitdead", Also: [][2]int64{{1, 1}}},
			{Order: 10, Word: "editor.wizard.c.unitalive", Cmp: 1, Also: [][2]int64{{0, 1}}},
		}},
	{Condition: true, ID: 6, Name: "Distance between units", Word: "editor.check.op6", Decoded: true, Offered: true, Shape: ShapeUnitSquare, Signature: sig(unit("unit"), unit("unit2")), // TRIG-DIST-014
		Presets: []WizardPreset{{Order: 4, Word: "editor.wizard.c.unitnearunit", Hint: "editor.wizard.c.unitnearunit.hint", Cmp: 5, ChooseCmp: true, Compared: "radius", Right: 3}}},
	{Condition: true, ID: 7, Name: "Point to unit distance", Word: "editor.check.op7", Decoded: true, Offered: true, Shape: ShapeDistance, Signature: sig(unit("unit"), cell("cell")), // TRIG-DIST-014
		Presets: []WizardPreset{{Order: 11, Word: "editor.wizard.c.unitcell", Cmp: 5, ChooseCmp: true, Compared: "radius", Right: 3}}},
	{Condition: true, ID: 8, Name: "Player population", Word: "editor.check.op8", Decoded: true, Offered: true, Signature: sig(player("player")), // TRIG-LISTREAD-131
		Presets: []WizardPreset{{Order: 7, Word: "editor.wizard.c.playercount", ChooseCmp: true, Compared: "count"}}},
	{Condition: true, ID: 9, Name: "Unit target ID", Word: "editor.check.op9", Decoded: true, Offered: true, Signature: sig(unit("unit")), // TRIG-TARGETID-032
		Presets: []WizardPreset{{Order: 13, Word: "editor.wizard.c.target", Hint: "editor.wizard.c.target.hint", ChooseCmp: true, Compared: "targetunit", Right: 1}}},
	{Condition: true, ID: 10, Name: "Player relation", Word: "editor.check.op10", Decoded: true, Offered: true, Signature: sig(player("player"), player("player2")), // TRIG-DIPLO-020
		Presets: []WizardPreset{{Order: 8, Word: "editor.wizard.c.relation", Hint: "editor.wizard.c.relation.hint", ChooseCmp: true, Compared: "relation"}}},
	{Condition: true, ID: 11, Name: "No-write arm", Word: "editor.check.op11", Decoded: true, Offered: true, Signature: sig(), // TRIG-COND-003, a dead arm
		Presets: []WizardPreset{}},
	{Condition: true, ID: 12, Name: "Item presence", Word: "editor.check.op12", Decoded: true, Offered: true, Signature: sig(unit("unit"), item), // TRIG-ITEMTEST-040
		Presets: []WizardPreset{}},
	{Condition: true, ID: 13, Name: "No-write arm", Word: "editor.check.op13", Decoded: true, Offered: true, Signature: sig(), // TRIG-COND-003, a dead arm
		Presets: []WizardPreset{}},
	{Condition: true, ID: 14, Name: "Sack at cell", Word: "editor.check.op14", Decoded: true, Offered: true, Signature: sig(cell("cell")), // TRIG-SACK-022
		Presets: []WizardPreset{
			{Order: 16, Word: "editor.wizard.c.sackgone", RightType: slotConst, Also: [][2]int64{{1, 1}}},
			{Order: 17, Word: "editor.wizard.c.sacklies", Right: 1, RightType: slotConst, Also: [][2]int64{{1, 0}}},
		}},
	{Condition: true, ID: 15, Name: "Nearest player unit distance", Word: "editor.check.op15", Decoded: true, Offered: true, Shape: ShapeDistance, Signature: sig(player("player"), cell("cell")), // TRIG-NEAREST-029
		Presets: []WizardPreset{{Order: 2, Word: "editor.wizard.c.playernear", Cmp: 5, ChooseCmp: true, Compared: "radius", Right: 3}}},
	{Condition: true, ID: 16, Name: "Item to point distance", Word: "editor.check.op16", Decoded: true, Offered: true, Shape: ShapeDistance, Signature: sig(unit("unit"), item, cell("cell")), // TRIG-CHECK-052
		Presets: []WizardPreset{{Order: 20, Word: "editor.wizard.c.itemnear", Hint: "editor.wizard.c.itemnear.hint", Cmp: 5, ChooseCmp: true, Compared: "radius", Right: 3}}},
	{Condition: true, ID: 17, Name: "Item presence", Word: "editor.check.op17", Decoded: true, Offered: true, Signature: sig(unit("unit"), item), // TRIG-ITEMTEST-040
		Presets: []WizardPreset{
			{Order: 18, Word: "editor.wizard.c.hasitem", Right: 1, RightType: slotConst, Also: [][2]int64{{1, 0}}},
			{Order: 19, Word: "editor.wizard.c.lacksitem", RightType: slotConst, Also: [][2]int64{{1, 1}}},
		}},
	{Condition: true, ID: 18, Name: "Lose if unit dies", Word: "editor.check.op18", Decoded: true, Offered: true, Signature: sig(unit("unit")), // MISSION-VIP-004
		Presets: []WizardPreset{
			{Order: 14, Word: "editor.wizard.c.lose", SubjectWord: "editor.wizard.s.mission", Hint: "editor.wizard.c.lose.hint", Cmp: 2, ChooseCmp: true, Compared: "value", Right: 1},
			{Order: 15, Word: "editor.wizard.c.losetwo", SubjectWord: "editor.wizard.s.mission", Hint: "editor.wizard.c.lose.hint", Cmp: 1, ChooseCmp: true, PeerWord: "editor.wizard.p.unit2"},
		}},
	{Condition: true, ID: 19, Name: "Read variable", Word: "editor.check.op19", Decoded: true, Offered: true, Register: true, Signature: sig(number("variable")), // TRIG-COND-003
		Presets: []WizardPreset{
			{Order: 22, Word: "editor.wizard.c.variable", Fields: map[string]string{"variable": "variable"}, ChooseCmp: true, Compared: "value"},
			{Order: 23, Word: "editor.wizard.c.variables", Fields: map[string]string{"variable": "variable"}, ChooseCmp: true, PeerWord: "editor.wizard.p.variable2"},
		}},
	playerStructuresRow(OpsFirst), // TRIG-CHECKCOUNT-132
	{Condition: true, ID: 21, Name: "Structure field", Word: "editor.check.op21", Decoded: true, Offered: true, Signature: sig(structure), // TRIG-CHECK-053
		Presets: []WizardPreset{{Order: 21, Word: "editor.wizard.c.structure", Cmp: 3, ChooseCmp: true, Compared: "value", Right: 1}}},
	cellMoveCheckRow(OpsFirst), // TRIG-CELLRESULT-133
	{Condition: true, ID: constantOp, Name: "Constant / variable preset", Word: "editor.check.op65538", Decoded: true, Offered: true, Signature: sig(number("value")), // TRIG-COND-003
		Presets: []WizardPreset{{Order: 9, Word: "editor.wizard.c.always", Right: 1, Fixed: []uint32{1}, Holds: true}}},
	{Condition: true, ID: healthBelow, Name: "Health below (Againrom)", Word: "editor.check.op16641", Decoded: true, Offered: true, Again: true, Signature: sig(unit("unit"), number("health"))}, // DIV-4009
	{Condition: true, ID: UnitLeftCellOp, Name: "Unit changed its cell", Word: "editor.check.op16645", Decoded: true, Again: true, Signature: sig(unit("unit")),
		Presets: []WizardPreset{{Order: 25, Word: "editor.wizard.c.leftcell", Right: 1}}},
	readGlobalRow(OpsFirst),
	registerOpenedRow(OpsFirst),
	entryReadRow(OpsFirst),
	heroClassRow(OpsFirst),
	heroSexRow(OpsFirst),
}

// The document register operations are rows of both games' tables, built
// once here: the second game follows the first. The events are the closes
// of a register's documents screen and an entry the player scrolled to
// before a close; the actions give a register's folder and add an entry.
func registerOpenedRow(ops Ops) Op {
	return Op{Ops: ops, Condition: true, ID: RegisterOpenedOp, Name: "Register opened (Againrom)", Word: "editor.check.op16649", Decoded: true, Offered: true, Again: true, Signature: sig(number("register")),
		Presets: []WizardPreset{{Order: 26, Word: "editor.wizard.c.registeropened", SubjectWord: "editor.wizard.s.items", Fields: map[string]string{"register": "register"}, ChooseCmp: true, Compared: "count", Right: 1, Cmp: 4}}}
}

func entryReadRow(ops Ops) Op {
	return Op{Ops: ops, Condition: true, ID: EntryReadOp, Name: "Entry read (Againrom)", Word: "editor.check.op16650", Decoded: true, Offered: true, Again: true, Signature: sig(number("register"), number("entry")),
		Presets: []WizardPreset{{Order: 27, Word: "editor.wizard.c.entryread", SubjectWord: "editor.wizard.s.items", Fields: map[string]string{"register": "register", "entry": "entry"}, Right: 1}}}
}

func heroClassRow(ops Ops) Op {
	return heroCheckRow(ops, "class", Op{ID: HeroClassOp, Word: "editor.check.op16653"},
		WizardPreset{Order: 28, Word: "editor.wizard.c.heroclass"})
}

func heroSexRow(ops Ops) Op {
	return heroCheckRow(ops, "sex", Op{ID: HeroSexOp, Word: "editor.check.op16656"},
		WizardPreset{Order: 29, Word: "editor.wizard.c.herosex"})
}

func heroCheckRow(ops Ops, axis string, row Op, preset WizardPreset) Op {
	role := "hero" + axis
	row.Ops = ops
	row.Condition, row.Decoded, row.Offered, row.Again = true, true, true, true
	row.Name = "Starting hero " + axis + " (Againrom)"
	row.Signature = sig(number(role))
	preset.SubjectWord = "editor.towns.when.hero"
	preset.Fields = map[string]string{role: role}
	preset.Right = 1
	row.Presets = []WizardPreset{preset}
	return row
}

func giveFolderRow(ops Ops) Op {
	return Op{Ops: ops, ID: GiveFolderOp, Name: "Give register folder (Againrom)", Word: "editor.action.op16647", Decoded: true, Offered: true, Again: true, Signature: sig(unit("unit"), number("register")),
		Presets: []WizardPreset{{Order: 37, Word: "editor.wizard.a.givefolder", SubjectWord: "editor.wizard.s.items", Fields: map[string]string{"register": "register"}}}}
}

func addEntryRow(ops Ops) Op {
	return Op{Ops: ops, ID: AddEntryOp, Name: "Add register entry (Againrom)", Word: "editor.action.op16648", Decoded: true, Offered: true, Again: true, Signature: sig(number("register"), number("entry")),
		Presets: []WizardPreset{{Order: 38, Word: "editor.wizard.a.addentry", SubjectWord: "editor.wizard.s.items", Fields: map[string]string{"register": "register", "entry": "entry"}}}}
}

// The wizard's two casts, one reading for both games' actions 21 and 24:
// the origin cell, the target, the spell from the spell list and the power.
// Only action 21 turns power 0 into 99 (TRIG-CAST-033, R2-ENGINE-1741).
var (
	castCellPreset = WizardPreset{Order: 24, Word: "editor.wizard.a.castcell", Hint: "editor.wizard.a.cast.hint", Fields: castFields}
	castUnitPreset = WizardPreset{Order: 25, Word: "editor.wizard.a.castunit", Fields: castFields}
	castFields     = map[string]string{"cell": "from", "spell": "spell", "power": "power"}
)

// missionDollRow is the action that gives a unit a mod doll for the rest of
// its mission, or its own doll back (DIV-6673): a row of both games' tables.
func missionDollRow(ops Ops) Op {
	return Op{Ops: ops, ID: MissionDollOp, Name: "Change doll (Againrom)", Word: "editor.action.op16652", Decoded: true, Offered: true, Again: true, Signature: sig(unit("unit"), number("doll")),
		Presets: []WizardPreset{{Order: 39, Word: "editor.wizard.a.doll", Fields: map[string]string{"doll": "doll"}}}}
}

// undressRow is the action that takes off everything a unit wears into its
// pack (DIV-6908): a row of both games' tables.
func undressRow(ops Ops) Op {
	return Op{Ops: ops, ID: UndressOp, Name: "Undress unit (Againrom)", Word: "editor.action.op16654", Decoded: true, Offered: true, Again: true, Signature: sig(unit("unit")),
		Presets: []WizardPreset{{Order: 21, Word: "editor.wizard.a.undress", SubjectWord: "editor.wizard.s.items"}}}
}

func wearRow(ops Ops) Op {
	return Op{Ops: ops, ID: WearOp, Name: "Wear item (Againrom)", Word: "editor.action.op16655", Decoded: true, Offered: true, Again: true, Signature: sig(unit("unit"), item),
		Presets: []WizardPreset{{Order: 21, Word: "editor.wizard.a.wear", SubjectWord: "editor.wizard.s.items"}}}
}

// The wizard's readings of the original's actions 11 and 20 in both games.
// They stand with the give-all row, after the take and give item rows.
var (
	handItemPreset = WizardPreset{Order: 21, Word: "editor.wizard.a.handitem", Fields: map[string]string{"unit2": "receiver"}}
	dropAllPreset  = WizardPreset{Order: 21, Word: "editor.wizard.a.dropall", SubjectWord: "editor.wizard.s.items"}
)

// The mod global operations are rows of both games' tables, built once here
// (DIV-5108): the same ids, words and wizard readings in each game.
func readGlobalRow(ops Ops) Op {
	return Op{Ops: ops, Condition: true, ID: ReadGlobalOp, Name: "Read global (Againrom)", Word: "editor.check.op16642", Decoded: true, Again: true, Signature: sig(number("global")),
		Presets: []WizardPreset{{Order: 24, Word: "editor.wizard.c.global", Fields: map[string]string{"global": "global"}, ChooseCmp: true, Compared: "count"}}}
}

func setGlobalRow(ops Ops) Op {
	return Op{Ops: ops, ID: SetGlobalOp, Name: "Set global (Againrom)", Word: "editor.action.op16643", Decoded: true, Again: true, Signature: sig(number("global"), number("value")),
		Presets: []WizardPreset{{Order: 17, Word: "editor.wizard.a.setglobal", Fields: map[string]string{"global": "global", "value": "value"}}}}
}

// playerStructuresRow is check 20: the count of a player's structures whose
// field +0x42 is positive, a row of both games' tables (TRIG-CHECKCOUNT-132,
// R2-ENGINE-1452).
func playerStructuresRow(ops Ops) Op {
	return Op{Ops: ops, Condition: true, ID: 20, Name: "Player's standing buildings", Word: "editor.check.op20",
		Decoded: true, Offered: true, Signature: sig(player("player")),
		Presets: []WizardPreset{{Order: 30, ChooseCmp: true, Compared: "value", Right: 1}}}
}

// cellMoveCheckRow is check 22: it moves the ground unit of a cell to another
// cell, a row of both games' tables (TRIG-CELLRESULT-133, R2-ENGINE-1450).
func cellMoveCheckRow(ops Ops) Op {
	return Op{Ops: ops, Condition: true, ID: 22, Name: "Move unit from cell", Word: "editor.check.op22",
		Decoded: true, Offered: true, Signature: sig(cell("cell"), cell("cell2")),
		Presets: []WizardPreset{{Order: 31, ChooseCmp: true, Compared: "value", Right: 1}}}
}

// counterActionRow is action 1: it adds 1 to the game's counter register, a
// row of both games' tables (TRIG-ACTIONWRITE-135, R2-ENGINE-1450).
func counterActionRow(ops Ops) Op {
	return Op{Ops: ops, ID: 1, Name: "Add 1 to the script counter", Word: "editor.action.op1",
		Decoded: true, Offered: true, Signature: sig(), Presets: []WizardPreset{{Order: 40}}}
}

// moveItemActionRow is action 11: it moves an item between two units' bags,
// a row of both games' tables (TRIG-XFERITEM-039, R2-ENGINE-1699).
func moveItemActionRow(ops Ops) Op {
	return Op{Ops: ops, ID: 11, Name: "Move item between units", Word: "editor.action.op11",
		Decoded: true, Offered: true, Signature: sig(unit("unit"), unit("unit2"), item),
		Presets: []WizardPreset{handItemPreset}}
}

// relocateUnitActionRow is action 27: it moves a unit to a cell, a row of both
// games' tables (AI-SCRIPTGUARD-625, R2-ENGINE-1700).
func relocateUnitActionRow(ops Ops) Op {
	return Op{Ops: ops, ID: 27, Name: "Move unit to cell", Word: "editor.action.op27",
		Decoded: true, Offered: true, Signature: sig(unit("unit"), cell("cell")),
		Presets: []WizardPreset{{Order: 7, Word: "editor.wizard.a.move"}}}
}

// outpostCountdownActionRow is action 31: it sets a group's Outpost respawn
// timer, a row of both games' tables (TRIG-ACTIONWRITE-135, MISSION-112,
// R2-ENGINE-1701).
func outpostCountdownActionRow(ops Ops) Op {
	return Op{Ops: ops, ID: 31, Name: "Set group's Outpost respawn timer", Word: "editor.action.op31",
		Decoded: true, Offered: true, Signature: sig(group, number("countdown")), Presets: []WizardPreset{{Order: 41}}}
}

// ObjectiveOp is the action that sets a sub-objective's state.
const ObjectiveOp = 36

// objectiveRow is action 36 (n, mode), which sets sub-objective n's state
// (R2-ENGINE-046): the second game's own, and the first game's by owner
// direction (DIV-6220).
func objectiveRow(ops Ops) Op {
	return Op{Ops: ops, ID: ObjectiveOp, Name: "Set sub-objective state", Word: "editor.action.op36", Decoded: true, Offered: true, Signature: sig(number("objective"), number("state")),
		Presets: []WizardPreset{{Order: 36, Word: "editor.wizard.a.objective"}}}
}

func addGlobalRow(ops Ops) Op {
	return Op{Ops: ops, ID: AddGlobalOp, Name: "Add to global (Againrom)", Word: "editor.action.op16644", Decoded: true, Again: true, Signature: sig(number("global"), number("delta")),
		Presets: []WizardPreset{{Order: 18, Word: "editor.wizard.a.addglobal", Fields: map[string]string{"global": "global", "delta": "delta"}}}}
}

var firstActions = []Op{
	counterActionRow(OpsFirst), // TRIG-ACTIONWRITE-135
	{ID: 2, Name: "Send message", Word: "editor.action.op2", Decoded: true, Offered: true, Signature: sig(number("message")), // TRIG-MSG-023
		Presets: []WizardPreset{
			{Order: 4, Word: "editor.wizard.a.dialog", DialogSource: "message", Fields: map[string]string{"message": "message"}},
			{Order: 34, Word: "editor.wizard.a.dialog", DialogSource: "file", Variant: true, ExtraSlots: number("source"), Fixed: []uint32{0, 1}},
		}},
	{ID: 3, Name: "Set variable", Word: "editor.action.op3", Decoded: true, Offered: true, Register: true, Signature: sig(number("variable"), number("value")), // TRIG-ACT-004
		Presets: []WizardPreset{{Order: 16, Word: "editor.wizard.a.setvar", Fields: map[string]string{"variable": "variable", "value": "value"}}}},
	{ID: 4, Name: "Win", Word: "editor.action.op4", Decoded: true, Offered: true, Signature: sig(), // TRIG-ACT-004
		Presets: []WizardPreset{{Order: 2, Word: "editor.wizard.a.win"}}},
	{ID: 5, Name: "Lose", Word: "editor.action.op5", Decoded: true, Offered: true, Signature: sig(), // TRIG-ACT-004
		Presets: []WizardPreset{{Order: 3, Word: "editor.wizard.a.lose"}}},
	{ID: 6, Name: "Group command", Word: "editor.action.op6", Decoded: true, Offered: true, Grouped: true, Fallback: 3, Variants: firstCommandVariants,
		Presets: []WizardPreset{
			{Order: 13, Word: "editor.wizard.a.order", Command: 4, GroupFirst: true},
			{Order: 30, Word: "editor.wizard.a.order.stand", Command: 3, GroupFirst: true, Variant: true},
			{Order: 31, Word: "editor.wizard.a.order.attack", Command: 10, GroupFirst: true, Variant: true},
			{Order: 32, Word: "editor.wizard.a.order.defend", Command: 11, GroupFirst: true, Variant: true, Fields: map[string]string{"range": "range"}},
			{Order: 33, Word: "editor.wizard.a.order.follow", Command: 15, GroupFirst: true, Variant: true, Fields: map[string]string{"range": "range"}},
		}},
	{ID: 7, Name: "Set formation", Offered: true, WizardSignature: sig(player("player"), number("value")),
		Presets: []WizardPreset{{Order: 29, Word: "editor.wizard.a.action7", Fields: map[string]string{"value": "value"}}}},
	{ID: 8, Name: "Increment variable", Word: "editor.action.op8", Decoded: true, Offered: true, Register: true, Signature: sig(number("variable")), // TRIG-ACT-004
		Presets: []WizardPreset{{Order: 15, Word: "editor.wizard.a.addvar", Fields: map[string]string{"variable": "variable"}}}},
	{ID: 9, Name: "No-op arm", NoOp: true, Word: "editor.action.op9", Decoded: true, Signature: sig()}, // TRIG-ACT-004, a dead arm
	{ID: 10, Name: "Set relation", Word: "editor.action.op10", Decoded: true, Offered: true, Signature: sig(number("player"), number("player2"), number("value")), // TRIG-DIPLO-019
		Presets: []WizardPreset{{Order: 14, Hint: "editor.wizard.a.relation.hint", Fields: map[string]string{"player": "player", "player2": "player2", "value": "relation"}}}},
	moveItemActionRow(OpsFirst), // TRIG-XFERITEM-039
	{ID: 12, Name: "Create item", Word: "editor.action.op12", Decoded: true, Offered: true, Signature: sig(unit("unit"), item), // TRIG-ADDITEM-027
		Presets: []WizardPreset{{Order: 20, Word: "editor.wizard.a.giveitem"}}},
	{ID: 13, Name: "Take item", Word: "editor.action.op13", Decoded: true, Offered: true, Signature: sig(unit("unit"), item), // TRIG-TAKEITEM-038
		Presets: []WizardPreset{{Order: 19, Word: "editor.wizard.a.takeitem"}}},
	{ID: 16, Name: "Take unit off map", Word: "editor.action.op16", Decoded: true, Offered: true, Signature: sig(unit("unit")), // TRIG-OFFMAP-041
		Presets: []WizardPreset{{Order: 8, Word: "editor.wizard.a.unitoff"}}},
	unitOrderRow(OpsFirst, firstCommandVariants, 8),
	{ID: 17, Name: "Return unit to map", Word: "editor.action.op17", Decoded: true, Offered: true, Signature: sig(unit("unit")), // TRIG-RETURN-042
		Presets: []WizardPreset{{Order: 9, Word: "editor.wizard.a.unitback"}}},
	{ID: 18, Name: "Replace unit on map", Word: "editor.action.op18", Decoded: true, Offered: true, Signature: sig(unit("unit"), unit("unit2")), // TRIG-MAPGROUP-043
		Presets: []WizardPreset{{Order: 22, Word: "editor.wizard.a.replace", Hint: "editor.wizard.a.replace.hint"}}},
	{ID: 19, Name: "Give unit to player", Word: "editor.action.op19", Decoded: true, Offered: true, Signature: sig(unit("unit"), player("player")), // PARTY-JOIN-025
		Presets: []WizardPreset{{Order: 5, Word: "editor.wizard.a.giveunit"}}},
	{ID: 20, Name: "Drop inventory", Word: "editor.action.op20", Decoded: true, Offered: true, Signature: sig(unit("unit")), // TRIG-DROPALL-024
		Presets: []WizardPreset{dropAllPreset}},
	{ID: 21, Name: "Cast at cell", Word: "editor.action.op21", Decoded: true, Offered: true, Signature: sig(cell("cell"), cell("cell2"), number("spell"), number("power")), // TRIG-CAST-033
		Presets: []WizardPreset{castCellPreset}},
	{ID: 22, Name: "Give group to player", Word: "editor.action.op22", Decoded: true, Offered: true, Signature: sig(group, player("player")), // PARTY-JOIN-025
		Presets: []WizardPreset{{Order: 6, Word: "editor.wizard.a.givegroup"}}},
	{ID: 23, Name: "Give money to player", Word: "editor.action.op23", Decoded: true, Offered: true, Signature: sig(player("player"), number("money")), // TRIG-MONEY-028
		Presets: []WizardPreset{{Order: 1, Fields: map[string]string{"money": "gold"}}}},
	{ID: 24, Name: "Cast at unit", Word: "editor.action.op24", Decoded: true, Offered: true, Signature: sig(cell("cell"), unit("unit"), number("spell"), number("power")), // TRIG-CAST-033
		Presets: []WizardPreset{castUnitPreset}},
	{ID: 25, Name: "Set cell tail", Word: "editor.action.op25", Decoded: true, Offered: true, Signature: sig(number("spell"), number("power"), cell("cell")), // TRIG-CELLTAIL-035
		Presets: []WizardPreset{{Order: 26, Word: "editor.wizard.a.trap", Fields: map[string]string{"spell": "spell", "power": "power"}}}},
	{ID: 26, Name: "Set structure field", Word: "editor.action.op26", Decoded: true, Offered: true, Signature: sig(structure, number("value")), // TRIG-CHECK-053
		Presets: []WizardPreset{}},
	relocateUnitActionRow(OpsFirst), // AI-SCRIPTGUARD-625
	{ID: 28, Name: "Give entire inventory", Word: "editor.action.op28", Decoded: true, Offered: true, Signature: sig(unit("unit"), unit("unit2")), // TRIG-GIVEALL-025
		Presets: []WizardPreset{{Order: 21, Word: "editor.wizard.a.giveall", SubjectWord: "editor.wizard.s.items", Fields: map[string]string{"unit2": "receiver"}}}},
	{ID: 29, Name: "Set cell effect duration", Word: "editor.action.op29", Decoded: true, Offered: true, Signature: sig(cell("cell"), number("spell"), number("time")), // TRIG-EFFECTTIME-034
		Presets: []WizardPreset{{Order: 27, Word: "editor.wizard.a.celltime", Fields: map[string]string{"spell": "spell", "time": "time"}}}},
	{ID: 30, Name: "Set unit effect duration", Word: "editor.action.op30", Decoded: true, Offered: true, Signature: sig(unit("unit"), number("spell"), number("time")), // TRIG-EFFECTTIME-034
		Presets: []WizardPreset{{Order: 28, Word: "editor.wizard.a.unittime", Fields: map[string]string{"spell": "spell", "time": "time"}}}},
	outpostCountdownActionRow(OpsFirst), // MISSION-112
	{ID: 32, Name: "Take group off map", Word: "editor.action.op32", Decoded: true, Offered: true, Signature: sig(group), // TRIG-MAPGROUP-043
		Presets: []WizardPreset{{Order: 10, Word: "editor.wizard.a.groupoff"}}},
	{ID: 33, Name: "Return group to map", Word: "editor.action.op33", Decoded: true, Offered: true, Signature: sig(group), // TRIG-MAPGROUP-043
		Presets: []WizardPreset{{Order: 11, Word: "editor.wizard.a.groupback"}}},
	{ID: 34, Name: "Set unit field", Word: "editor.action.op34", Decoded: true, Offered: true, Signature: sig(unit("unit"), number("selector"), number("value")), // TRIG-PROPERTY-036
		Presets: []WizardPreset{{Order: 23, Word: "editor.wizard.a.property", Fields: map[string]string{"selector": "property", "value": "value"}}}},
	objectiveRow(OpsFirst),
	{ID: constantOp, Name: "Drop location (build time)", BuildOnly: true, Word: "editor.action.op65538", Decoded: true, Offered: true, Signature: sig(cell("cell")), CopyRefused: "editor.trigger.copydropzone", // TRIG-DROP-013
		Presets: []WizardPreset{{Order: 12, Word: "editor.wizard.a.drop", SubjectWord: "editor.wizard.s.mission"}}},
	{ID: formOp, Name: "Object form (build time)", BuildOnly: true, Offered: true},
	{ID: undying, Name: "Set undying (Againrom)", Word: "editor.action.op16640", Decoded: true, Offered: true, Again: true, Signature: sig(unit("unit"), number("undying"))}, // DIV-4009
	setGlobalRow(OpsFirst),
	addGlobalRow(OpsFirst),
	giveFolderRow(OpsFirst),
	addEntryRow(OpsFirst),
	missionDollRow(OpsFirst),
	undressRow(OpsFirst),
	wearRow(OpsFirst),
	{ID: TeleportCellOp, Name: "Teleport (Againrom)", Word: "editor.action.op16646", Decoded: true, Offered: true, Again: true, Signature: sig(cell("source"), cell("cell2")), // DIV-5200
		Presets: []WizardPreset{{Order: 35, Word: "editor.wizard.a.teleport", Fields: map[string]string{"source": "teleportsource", "cell2": "teleporttarget"}}}},
}

// The second game's rows: the operations a claim reads the body of
// (R2-ENGINE-1313 to R2-ENGINE-1315, R2-ENGINE-1450), each named by what the
// body reads and by the final effects R2-ENGINE-1740 to R2-ENGINE-1749 read,
// with the type vector every installed node of the id stores (R2-ASSET-363).
// Action 6's vector follows its selector (R2-ENGINE-1726); check 65538
// stores two and carries none. An id absent here is shown by its raw number.
var secondChecks = []Op{
	{Ops: OpsSecond, Condition: true, ID: 1, Name: "Units in group", Word: "editor.second.check.1", Decoded: true, Offered: true, Signature: sig(group), // R2-ENGINE-1696, R2-ENGINE-1452
		Presets: []WizardPreset{{Order: 6, Word: "editor.wizard.c2.groupcount", ChooseCmp: true, Compared: "count"}}},
	// No installed node holds check 2; its body tests U's cell against the
	// four corner scalars, inclusive, and no other record holds an area
	// (R2-ENGINE-1730, R2-ENGINE-2134).
	{Ops: OpsSecond, Condition: true, ID: 2, Name: "Unit inside box", Word: "editor.second.check.2", Decoded: true, Offered: true, Shape: ShapeBox, Signature: sig(unit("unit"), cell("corner"), cell("corner2")),
		Presets: []WizardPreset{{Order: 1, Word: "editor.wizard.c2.unitarea", Right: 1, Also: [][2]int64{{1, 0}}}}},
	{Ops: OpsSecond, Condition: true, ID: 3, Name: "Unit within N cells of a cell", Word: "editor.second.check.3", Decoded: true, Offered: true, Shape: ShapeSquare, Signature: sig(unit("unit"), cell("cell"), number("radius")),
		Presets: firstReadings(3)}, // R2-ENGINE-4150
	{Ops: OpsSecond, Condition: true, ID: 4, Name: "Unit health", Word: "editor.second.check.4", Decoded: true, Offered: true, Signature: sig(unit("unit"), number("selector")), // R2-ENGINE-1315, R2-ENGINE-2916
		Presets: []WizardPreset{{Order: 12, Word: "editor.wizard.c.health", Fixed: []uint32{6}, Cmp: 2, ChooseCmp: true, Compared: "health"}}},
	{Ops: OpsSecond, Condition: true, ID: 5, Name: "Unit alive", Word: "editor.second.check.5", Decoded: true, Offered: true, Signature: sig(unit("unit")), // R2-ENGINE-1696
		Presets: []WizardPreset{
			{Order: 5, Word: "editor.wizard.c.unitdead", Also: [][2]int64{{1, 1}}},
			{Order: 10, Word: "editor.wizard.c.unitalive", Cmp: 1, Also: [][2]int64{{0, 1}}},
		}},
	{Ops: OpsSecond, Condition: true, ID: 6, Name: "Cells between two units", Word: "editor.second.check.6", Decoded: true, Offered: true, Shape: ShapeUnitSquare, Signature: sig(unit("unit"), unit("unit2")),
		Presets: firstReadings(6)}, // R2-ENGINE-4150
	{Ops: OpsSecond, Condition: true, ID: 7, Name: "Cells from unit to cell", Word: "editor.second.check.7", Decoded: true, Offered: true, Shape: ShapeDistance, Signature: sig(unit("unit"), cell("cell")),
		Presets: firstReadings(7)}, // R2-ENGINE-4150
	{Ops: OpsSecond, Condition: true, ID: 8, Name: "Units of player", Word: "editor.second.check.8", Decoded: true, Offered: true, Signature: sig(player("player")), // R2-ENGINE-1696, R2-ENGINE-1452
		Presets: []WizardPreset{{Order: 7, Word: "editor.wizard.c2.playercount", ChooseCmp: true, Compared: "count"}}},
	{Ops: OpsSecond, Condition: true, ID: 9, Name: "Map id of the unit's attack target", Word: "editor.second.check.9", Decoded: true, Offered: true, Signature: sig(unit("unit")),
		Presets: firstReadings(9)}, // R2-ENGINE-4151
	{Ops: OpsSecond, Condition: true, ID: 10, Name: "Relation between players", Word: "editor.second.check.10", Decoded: true, Offered: true, Signature: sig(player("player"), player("player2")),
		Presets: firstReadings(10)}, // R2-ENGINE-1315
	{Ops: OpsSecond, Condition: true, ID: 11, Name: "No effect", Word: "editor.second.check.11", Decoded: true},
	{Ops: OpsSecond, Condition: true, ID: 12, Name: "Item is in unit's bag", Word: "editor.second.check.12", Decoded: true, Offered: true, Signature: sig(unit("unit"), item)},
	{Ops: OpsSecond, Condition: true, ID: 13, Name: "No effect", Word: "editor.second.check.13", Decoded: true},
	{Ops: OpsSecond, Condition: true, ID: 14, Name: "Sack on cell", Word: "editor.second.check.14", Decoded: true, Offered: true, Signature: sig(cell("cell")),
		Presets: firstReadings(14)}, // R2-ENGINE-4152
	{Ops: OpsSecond, Condition: true, ID: 15, Name: "Cells from the nearest unit of a player to cell", Word: "editor.second.check.15", Decoded: true, Offered: true, Shape: ShapeDistance, Signature: sig(player("player"), cell("cell")),
		Presets: firstReadings(15)}, // R2-ENGINE-4150
	{Ops: OpsSecond, Condition: true, ID: 16, Name: "Cells from unit to cell, if it holds the item", Word: secondWord(true, 16), Decoded: true, Offered: true, Shape: ShapeDistance, Signature: sig(unit("unit"), item, cell("cell")),
		Presets: firstReadings(16)}, // R2-ENGINE-4150
	{Ops: OpsSecond, Condition: true, ID: 17, Name: "Unit holds item", Word: "editor.second.check.17", Decoded: true, Offered: true, Signature: sig(unit("unit"), item),
		Presets: firstReadings(17)}, // R2-ENGINE-1315
	{Ops: OpsSecond, Condition: true, ID: 18, Name: "Lose if unit dies", Word: "editor.second.check.18", Decoded: true, Offered: true, Signature: sig(unit("unit")),
		Presets: firstReadings(18)}, // R2-ENGINE-627
	{Ops: OpsSecond, Condition: true, ID: 19, Name: "Variable", Word: "editor.second.check.19", Decoded: true, Offered: true, Register: true, Signature: sig(number("variable")),
		Presets: firstReadings(19)}, // R2-ENGINE-1315
	playerStructuresRow(OpsSecond), // R2-ENGINE-1452
	{Ops: OpsSecond, Condition: true, ID: 21, Name: "Parameter 3 of the building with a type-4 id", Word: "editor.second.check.21", Decoded: true, Offered: true, Signature: []Slot{{slotStructure, ""}}}, // R2-ENGINE-1725
	cellMoveCheckRow(OpsSecond), // R2-ENGINE-1450
	{Ops: OpsSecond, Condition: true, ID: 23, Name: "Campaign variable", Word: "editor.second.check.23", Decoded: true, Offered: true, Signature: sig(number("scenariovar"))},
	{Ops: OpsSecond, Condition: true, ID: 24, Name: "Sub-objective state", Word: "editor.second.check.24", Decoded: true, Offered: true, Signature: sig(number("objective"))},
	{Ops: OpsSecond, Condition: true, ID: 25, Name: "Cell effect layer present", Word: "editor.second.check.25", Decoded: true, Offered: true, Signature: sig(cell("cell"), number("layer"))}, // R2-ENGINE-1315
	{Ops: OpsSecond, Condition: true, ID: 26, Name: "Unit effect active", Word: "editor.second.check.26", Decoded: true, Offered: true, Signature: sig(unit("unit"), number("effect"))},
	{Ops: OpsSecond, Condition: true, ID: 27, Name: "Unit on cell centre", Word: "editor.second.check.27", Decoded: true, Offered: true},
	// The engine's condition, on the extended machine alone (DIV-5204).
	{Ops: OpsSecond, Condition: true, ID: UnitLeftCellOp, Name: "Unit changed its cell", Word: "editor.check.op16645", Decoded: true, Again: true, Signature: sig(unit("unit")),
		Presets: []WizardPreset{{Word: "editor.wizard.c.leftcell", Right: 1}}},
	readGlobalRow(OpsSecond),
	registerOpenedRow(OpsSecond),
	entryReadRow(OpsSecond),
	heroClassRow(OpsSecond),
	heroSexRow(OpsSecond),
	{Ops: OpsSecond, Condition: true, ID: constantOp, Name: "Number", Word: "editor.second.check.65538", Decoded: true, Offered: true,
		WizardSignature: number("value"), Presets: firstReadings(constantOp)},
}

// firstReadings are the wizard readings of the first game's check id, for a
// second game's check a claim reads as the same test.
func firstReadings(id uint32) []WizardPreset {
	return firstChecks[slices.IndexFunc(firstChecks, func(o Op) bool { return o.ID == id })].Presets
}

// secondWord is the word key of a second-game operation. Rows whose literal
// key would end in ".16" use it: the art guard reads such a literal as a
// picture name.
func secondWord(condition bool, id uint32) string {
	if condition {
		return "editor.second.check." + strconv.Itoa(int(id))
	}
	return "editor.second.action." + strconv.Itoa(int(id))
}

var secondActions = []Op{
	counterActionRow(OpsSecond), // R2-ENGINE-1450
	{Ops: OpsSecond, ID: 2, Name: "Show event text", Word: "editor.second.action.2", Decoded: true, Offered: true, Signature: sig(number("eventtext"))},
	{Ops: OpsSecond, ID: 3, Name: "Set variable", Word: "editor.second.action.3", Decoded: true, Offered: true, Register: true, Signature: sig(number("variable"), number("value")),
		Presets: []WizardPreset{{Order: 16, Word: "editor.wizard.a.setvar", Fields: map[string]string{"variable": "variable", "value": "value"}}}},
	{Ops: OpsSecond, ID: 4, Name: "Win", Word: "editor.second.action.4", Decoded: true, Offered: true, Signature: sig(), // R2-ENGINE-1729
		Presets: []WizardPreset{{Order: 2, Word: "editor.wizard.a.win"}}},
	{Ops: OpsSecond, ID: 5, Name: "Lose", Word: "editor.second.action.5", Decoded: true, Offered: true, Signature: sig(number("reason")), // R2-ENGINE-1729
		Presets: []WizardPreset{{Order: 3, Word: "editor.wizard.a.lose", Fixed: []uint32{1}}}},
	{Ops: OpsSecond, ID: 6, Name: "Group command", Word: "editor.second.action.6", Decoded: true, Offered: true, Grouped: true, Fallback: 3,
		Variants: worded(secondCommandVariants, "editor.second.command.%d"), // R2-ENGINE-1726
		Presets:  []WizardPreset{{Order: 13, Word: "editor.wizard.a.order", GroupFirst: true}}},
	// Actions 7, 14 and 15 are read (R2-ENGINE-2657).
	{Ops: OpsSecond, ID: 7, Name: "Set player's formation mode", Word: "editor.second.action.7", Decoded: true, Offered: true, Signature: sig(player("player"), number("mode"))}, // R2-ENGINE-4155
	{Ops: OpsSecond, ID: 8, Name: "Add 1 to variable", Word: "editor.second.action.8", Decoded: true, Offered: true, Register: true, Signature: sig(number("variable")),
		Presets: []WizardPreset{{Order: 15, Word: "editor.wizard.a.addvar", Fields: map[string]string{"variable": "variable"}}}},
	{Ops: OpsSecond, ID: 9, Name: "No effect", NoOp: true, Word: "editor.second.action.9", Decoded: true},
	{Ops: OpsSecond, ID: 10, Name: "Change relation", Word: "editor.second.action.10", Decoded: true, Offered: true, Signature: sig(number("player"), number("player2"), number("value")), // R2-ENGINE-979
		Presets: []WizardPreset{{Order: 14, Hint: "editor.wizard.a.relation.hint", Fields: map[string]string{"player": "player", "player2": "player2", "value": "relation"}}}},
	moveItemActionRow(OpsSecond), // R2-ENGINE-1699
	{Ops: OpsSecond, ID: 12, Name: "Give new item", Word: "editor.second.action.12", Decoded: true, Offered: true, Signature: sig(unit("unit"), item), // R2-ENGINE-1747
		Presets: []WizardPreset{{Order: 20, Word: "editor.wizard.a.giveitem"}}},
	{Ops: OpsSecond, ID: 13, Name: "Destroy unit's item", Word: "editor.second.action.13", Decoded: true, Offered: true, Signature: sig(unit("unit"), item), // R2-ENGINE-1747
		Presets: []WizardPreset{{Order: 19, Word: "editor.wizard.a.takeitem"}}},
	{Ops: OpsSecond, ID: 14, Name: "No effect on play", NoOp: true, Word: "editor.second.action.14", Decoded: true, Offered: true, Signature: sig(unit("unit"))},
	{Ops: OpsSecond, ID: 15, Name: "No effect on play, same as action 14", NoOp: true, Word: "editor.second.action.15", Decoded: true, Offered: true, Signature: sig(unit("unit"))},
	{Ops: OpsSecond, ID: 16, Name: "Take unit off the map", Word: secondWord(false, 16), Decoded: true, Offered: true, Signature: sig(unit("unit")), // R2-ENGINE-1743
		Presets: []WizardPreset{{Order: 8, Word: "editor.wizard.a.unitoff"}}},
	unitOrderRow(OpsSecond, secondCommandVariants, 8),
	{Ops: OpsSecond, ID: 17, Name: "Return unit to map", Word: "editor.second.action.17", Decoded: true, Offered: true, Signature: sig(unit("unit")), // R2-ENGINE-1744
		Presets: []WizardPreset{{Order: 9, Word: "editor.wizard.a.unitback"}}},
	{Ops: OpsSecond, ID: 18, Name: "Put unit in place of unit", Word: "editor.second.action.18", Decoded: true, Offered: true, Signature: sig(unit("unit"), unit("unit2")), // R2-ENGINE-1744
		Presets: []WizardPreset{{Order: 22, Word: "editor.wizard.a.replace", Hint: "editor.wizard.a.replace.hint"}}},
	{Ops: OpsSecond, ID: 19, Name: "Give unit to player", Word: "editor.second.action.19", Decoded: true, Offered: true, Signature: sig(unit("unit"), player("player")), // R2-ENGINE-1745
		Presets: []WizardPreset{{Order: 5, Word: "editor.wizard.a.giveunit"}}},
	{Ops: OpsSecond, ID: 20, Name: "Drop unit's items", Word: "editor.second.action.20", Decoded: true, Offered: true, Signature: sig(unit("unit")), // R2-ENGINE-1748
		Presets: []WizardPreset{dropAllPreset}},
	{Ops: OpsSecond, ID: 21, Name: "Cast spell from cell at cell", Word: "editor.second.action.21", Decoded: true, Offered: true, Signature: sig(cell("cell"), cell("cell2"), number("spell"), number("power")), // R2-ENGINE-1741
		Presets: []WizardPreset{castCellPreset}},
	{Ops: OpsSecond, ID: 22, Name: "Give group to player", Word: "editor.second.action.22", Decoded: true, Offered: true, Signature: sig(group, player("player")), // R2-ENGINE-1745
		Presets: []WizardPreset{{Order: 6, Word: "editor.wizard.a.givegroup"}}},
	{Ops: OpsSecond, ID: 23, Name: "Give gold", Word: "editor.second.action.23", Decoded: true, Offered: true, Signature: sig(player("player"), number("money")), // R2-ENGINE-1746
		Presets: []WizardPreset{{Order: 1, Fields: map[string]string{"money": "gold"}}}},
	{Ops: OpsSecond, ID: 24, Name: "Cast spell from cell at unit", Word: "editor.second.action.24", Decoded: true, Offered: true, Signature: sig(cell("cell"), unit("unit"), number("spell"), number("power")), // R2-ENGINE-1742
		Presets: []WizardPreset{castUnitPreset}},
	// Action 25 writes the cell event (p0, p1, source, target) on cell
	// (p2, p3); the source and target are (p4, p5) and (p6, p7) when p4 is not
	// 0 (R2-ENGINE-1775). Event 23 moves a unit that reaches the cell's centre
	// to the target (R2-ENGINE-1778); its power and source are not read
	// (R2-ENGINE-1779, Medium). Every shipped node holds event 23 and the source
	// equal to the cell (R2-ASSET-387), the one of map 53 p1 255
	// (R2-ASSET-386). Any other nonzero event
	// casts that spell on the unit that enters (R2-ENGINE-673, R2-ENGINE-1698).
	{Ops: OpsSecond, ID: 25, Name: "Cell event", Word: "editor.second.action.25", Decoded: true, Offered: true, Signature: sig(number(""), number(""), cell("cell"), cell("cell2"), cell("")),
		Presets: []WizardPreset{{Order: 35, Word: "editor.second.action.25.teleport", Command: CellMoveEvent}},
		Variants: []Variant{{Value: CellMoveEvent, Name: "Teleport", Word: "editor.second.action.25.teleport",
			Signature: sig(number("event"), number("unreadpower"), cell("entry"), cell("source"), cell("exit")),
			Defaults:  map[int]uint32{1: 255}, Follows: map[int]int{4: 2}}}},
	{Ops: OpsSecond, ID: 26, Name: "Set parameter 3 of a building", Word: "editor.second.action.26", Decoded: true, Offered: true, Signature: sig(structure, number("value"))},
	relocateUnitActionRow(OpsSecond), // R2-ENGINE-1700
	{Ops: OpsSecond, ID: 28, Name: "Give all items", Word: "editor.second.action.28", Decoded: true, Offered: true, Signature: sig(unit("unit"), unit("unit2")), // R2-ENGINE-1748
		Presets: []WizardPreset{{Order: 21, Word: "editor.wizard.a.giveall", SubjectWord: "editor.wizard.s.items", Fields: map[string]string{"unit2": "receiver"}}}},
	{Ops: OpsSecond, ID: 29, Name: "Set effect time on cell", Word: "editor.second.action.29", Decoded: true, Offered: true, Signature: sig(cell("cell"), number("spell"), number("time")), // R2-ENGINE-1749
		Presets: []WizardPreset{{Order: 27, Word: "editor.wizard.a.celltime", Fields: map[string]string{"spell": "spell", "time": "time"}}}},
	{Ops: OpsSecond, ID: 30, Name: "Set effect time on unit", Word: "editor.second.action.30", Decoded: true, Offered: true, Signature: sig(unit("unit"), number("spell"), number("time")), // R2-ENGINE-1749
		Presets: []WizardPreset{{Order: 28, Word: "editor.wizard.a.unittime", Fields: map[string]string{"spell": "spell", "time": "time"}}}},
	outpostCountdownActionRow(OpsSecond), // R2-ENGINE-1701
	{Ops: OpsSecond, ID: 32, Name: "Take group off map", Word: "editor.second.action.32", Decoded: true, Offered: true, Signature: sig(group), // R2-ENGINE-1743
		Presets: []WizardPreset{{Order: 10, Word: "editor.wizard.a.groupoff"}}},
	{Ops: OpsSecond, ID: 33, Name: "Return group to map", Word: "editor.second.action.33", Decoded: true, Offered: true, Signature: sig(group), // R2-ENGINE-1744
		Presets: []WizardPreset{{Order: 11, Word: "editor.wizard.a.groupback"}}},
	{Ops: OpsSecond, ID: 34, Name: "Set unit property", Word: "editor.second.action.34", Decoded: true, Offered: true, Signature: sig(unit("unit"), number("selector"), number("value")), // R2-ENGINE-1749
		Presets: []WizardPreset{{Order: 23, Word: "editor.wizard.a.property", Fields: map[string]string{"selector": "property", "value": "value"}}}},
	{Ops: OpsSecond, ID: 35, Name: "Set campaign variable", Word: "editor.second.action.35", Decoded: true, Offered: true, Signature: sig(number("scenariovar"), number("value"))},
	objectiveRow(OpsSecond),
	{Ops: OpsSecond, ID: 38, Name: "Take an item out of listed units' bags", Word: "editor.second.action.38", Decoded: true, Offered: true, Signature: sig(item)}, // R2-ENGINE-1747
	{Ops: OpsSecond, ID: 39, Name: "Clear group forced activity", Word: "editor.second.action.39", Decoded: true, Offered: true, Signature: sig(group)},
	setGlobalRow(OpsSecond),
	addGlobalRow(OpsSecond),
	giveFolderRow(OpsSecond),
	addEntryRow(OpsSecond),
	missionDollRow(OpsSecond),
	undressRow(OpsSecond),
	wearRow(OpsSecond),
	// The compiler appends the node's value slots 0 and 1 as bytes to a list
	// whatever trigger names it (R2-ENGINE-042, R2-ENGINE-1727): a trigger
	// copy names the same node, so the list gains no entry. The list is the
	// party placement's drop list (R2-ENGINE-2650).
	{Ops: OpsSecond, ID: constantOp, Name: "Drop cell", BuildOnly: true, Word: "editor.second.action.65538", Decoded: true, Offered: true, Signature: sig(cell("")),
		CopyNamed: true,
		Presets:   []WizardPreset{{Order: 12, Word: "editor.wizard.a.drop", SubjectWord: "editor.wizard.s.mission"}}},
}
