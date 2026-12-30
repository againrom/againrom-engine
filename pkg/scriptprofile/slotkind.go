package scriptprofile

// The view kinds of a parameter slot beyond the stored type codes 1..9.
const (
	// ParamVariable is a variable register.
	ParamVariable uint32 = 10
	// ParamMessage is the number an action 2 names its text by.
	ParamMessage uint32 = 11
)

const (
	// ParamSpell is a spell parameter.
	ParamSpell uint32 = 12 + iota
	// ParamEntrySpell is an entry spell parameter.
	ParamEntrySpell
	// ParamAreaSpell is an area spell parameter.
	ParamAreaSpell
	// ParamProperty is the unit property action 34's selector names.
	ParamProperty
	// ParamGlobal is a global variable of the open mod.
	ParamGlobal
	// ParamObjective is the sub-objective action 36 sets, ParamObjectiveState
	// the state it sets.
	ParamObjective
	ParamObjectiveState
	// ParamDoll is the doll the change-doll action gives.
	ParamDoll
	// ParamHeroClass is the class the hero class check names.
	ParamHeroClass
	// ParamRegister and ParamEntry are a register of the open mod's
	// documents and an entry of one: lists the trigger wizard offers. No slot
	// reads as either.
	ParamRegister
	ParamEntry
	ParamHeroSex
)

// objectiveKind is the kind action 36's slot has: its first number names
// the sub-objective, its second the state, a plain number or an untyped
// slot; 0 for any other slot.
func objectiveKind(condition bool, opcode uint32, types [10]uint32, slot int) uint32 {
	if condition || opcode != ObjectiveOp || !plainNumber(types[slot]) || slot > 1 {
		return 0
	}
	return ParamObjective + uint32(slot)
}

// plainNumber reports a slot that states a number: the integer type, or none,
// which both games read as one (TRIG-PARAM-030, R2-ENGINE-1680).
func plainNumber(t uint32) bool { return t == slotInt || t == 0 }

// NamesPlayer covers plain numbers the operation reads as roster slots.
func (s Slot) NamesPlayer(tag uint32) bool {
	return tag == slotPlayer || (plainNumber(tag) || tag == slotConst) &&
		(s.Type == slotPlayer || s.Role == "player" || s.Role == "player2")
}

// ComparesUnit reports a check against a unit's number.
func ComparesUnit(ops Ops, check, other, tag uint32) bool {
	if other != constantOp || tag != slotInt && tag != slotConst {
		return false
	}
	row, _ := OpRow(ops, true, check)
	for _, preset := range row.Presets {
		if preset.Compared == "targetunit" {
			return true
		}
	}
	return false
}

// VariableSlot is the slot of a node that names a variable, -1 for none.
func VariableSlot(condition bool, opcode uint32, types [10]uint32) int {
	if !AddressesRegister(condition, opcode) {
		return -1
	}
	return RegisterSlot(types)
}

// SlotTypes are the type codes a node's slots have in the vocabulary of p. A
// slot that stores no type reads as the cell axis the operation's row states
// for it: a plain number, which the operation's arm reads as that cell. Every
// other slot keeps its stored type.
func SlotTypes(p Profile, condition bool, opcode uint32, types [10]uint32) [10]uint32 {
	row, ok := OpRow(p.Ops, condition, opcode)
	if !ok || row.Grouped || len(row.Variants) > 0 || !row.HasSignature() {
		return types
	}
	slots, _ := row.Slots(0)
	for i, t := range types {
		if t == 0 && (slots[i].Type == slotX || slots[i].Type == slotY) {
			types[i] = slots[i].Type
		}
	}
	return types
}

// SlotKind is the kind of parameter slot of a node in the vocabulary of p:
// the one reading of what a slot means.
func SlotKind(p Profile, condition bool, opcode uint32, types [10]uint32, slot int) uint32 {
	types = SlotTypes(p, condition, opcode, types)
	if kind := objectiveKind(condition, opcode, types, slot); kind != 0 {
		return kind
	}
	if !condition && opcode == MissionDollOp && slot == 1 && plainNumber(types[slot]) {
		return ParamDoll
	}
	if condition && slot == 0 && plainNumber(types[slot]) {
		switch opcode {
		case HeroClassOp:
			return ParamHeroClass
		case HeroSexOp:
			return ParamHeroSex
		}
	}
	if VocabularyOf(p.Ops).Kinds == FirstKinds {
		return firstKind(condition, opcode, types, slot)
	}
	if ShowsText(condition, opcode, types, slot) {
		return ParamMessage
	}
	if !condition && plainNumber(types[slot]) && castSpell(opcode, plainArgument(types, slot)) {
		return ParamSpell
	}
	if types[slot] >= ParamVariable {
		return 0
	}
	return types[slot]
}

// ShowsText is the first number of action 2, which names the text the action
// shows: the first game's message page, the second game's event section.
func ShowsText(condition bool, opcode uint32, types [10]uint32, slot int) bool {
	return !condition && opcode == 2 && slot == 0 && types[slot] == slotInt
}

// RegisterSlot is the first slot of types that holds a plain number, the one
// a register operation names its register by; -1 where none does.
func RegisterSlot(types [10]uint32) int {
	for p, tag := range types {
		if tag == slotInt || tag == slotX || tag == slotY || tag == slotConst {
			return p
		}
	}
	return -1
}

// plainArgument is the index among the node's plain arguments of slot: the
// slots before it that name no player, group, unit, item or structure.
func plainArgument(types [10]uint32, slot int) int {
	argument := 0
	for _, tag := range types[:slot] {
		switch tag {
		case 2, 3, 4, 8, 9:
		default:
			argument++
		}
	}
	return argument
}

// castSpell is the spell argument of the casts both games' actions 21 and
// 24 build (TRIG-CAST-033, R2-ENGINE-1741, R2-ENGINE-1742).
func castSpell(opcode uint32, argument int) bool {
	return opcode == 21 && argument == 4 || opcode == 24 && argument == 2
}

func firstKind(condition bool, opcode uint32, types [10]uint32, slot int) uint32 {
	if slot == 0 && AddressesGlobal(condition, opcode) {
		return ParamGlobal
	}
	if ShowsText(condition, opcode, types, slot) {
		return ParamMessage
	}
	if !condition && (types[slot] == slotInt || types[slot] == slotConst) {
		argument := plainArgument(types, slot)
		switch {
		case castSpell(opcode, argument), opcode == 30 && argument == 0:
			return ParamSpell
		case opcode == 25 && argument == 0:
			return ParamEntrySpell
		case opcode == 29 && argument == 2:
			return ParamAreaSpell
		case opcode == 34 && argument == 0:
			return ParamProperty
		}
	}
	if AddressesRegister(condition, opcode) && RegisterSlot(types) == slot {
		return ParamVariable
	}
	if types[slot] >= ParamVariable && types[slot] <= ParamGlobal {
		return 0
	}
	return types[slot]
}
