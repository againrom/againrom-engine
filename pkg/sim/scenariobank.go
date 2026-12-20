package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// ScenarioBank is the second game's scenario.dll DWORD bank: 1024 slots
// (R2-ENGINE-045). Slots ObjectiveSlotBase..+ObjectiveSlots-1 hold the
// mission's objective states; objective n is slot 752 + n (R2-ENGINE-046,
// R2-ENGINE-888). The functions below are the bank's one slot writer: the
// script's instants 35 and 36, a location entry and NewGame all go through
// them. A LOAD restores the bank raw and keeps every slot (R2-SESSION-031,
// R2-SESSION-348).
type ScenarioBank = [1024]int32

const (
	ObjectiveSlotBase = 752
	ObjectiveSlots    = 16
)

// The events instant 36 raises: 253 on a completion from a state without
// bit 2, 254 on every mode 4 (R2-ENGINE-046, R2-ENGINE-891).
const (
	ObjectiveEventDone   int32 = 253
	ObjectiveEventMode4  int32 = 254
	objectiveNoEvent     int32 = 0
	scenarioLocationSlot       = 768
)

// NewGameScenarioBank is the bank NewGame leaves: every slot cleared, then
// slot 768 = 10 (R2-ENGINE-045).
func NewGameScenarioBank() ScenarioBank {
	var bank ScenarioBank
	bank[scenarioLocationSlot] = 10
	return bank
}

// EnterLocation clears the objective slots, as every location entry does
// (R2-ENGINE-046, R2-ENGINE-896).
func EnterLocation(bank *ScenarioBank) {
	clear(bank[ObjectiveSlotBase : ObjectiveSlotBase+ObjectiveSlots])
}

// SetScenario is instant 35's SetVar: slot index takes value. An index
// outside the bank writes nothing (DIV-2354).
func SetScenario(bank *ScenarioBank, index int64, value int32) bool {
	if index < 0 || index >= int64(len(bank)) {
		return false
	}
	bank[index] = value
	return true
}

// WriteObjective is instant 36 (n, mode) on slot 752 + n and answers the
// event it raises, 0 for none (R2-ENGINE-046): mode 1 stores 1 over 0 only;
// mode 2 leaves 4 alone, else stores 3 and raises 253 when bit 2 was clear;
// mode 4 stores 5 and raises 254; any other mode is stored as given. A slot
// outside the bank writes nothing (DIV-2354).
func WriteObjective(bank *ScenarioBank, n int64, mode int32) int32 {
	index := int64(ObjectiveSlotBase) + n
	if index < 0 || index >= int64(len(bank)) {
		return objectiveNoEvent
	}
	return writeObjectiveSlot(&bank[index], mode)
}

// writeObjectiveSlot is instant 36's store of mode into one objective slot
// and the event it raises: the one writer of an objective state.
func writeObjectiveSlot(slot *int32, mode int32) int32 {
	old := *slot
	switch mode {
	case 1:
		if old == 0 {
			*slot = 1
		}
	case 2:
		if old == 4 {
			return objectiveNoEvent
		}
		*slot = 3
		if old&2 == 0 {
			return ObjectiveEventDone
		}
	case 4:
		*slot = 5
		return ObjectiveEventMode4
	default:
		*slot = mode
	}
	return objectiveNoEvent
}

// objectiveStore is where a game keeps its objective states, a row of
// objectiveStores: the World's own span (DIV-6220), the zero row, or the
// second game's bank.
type objectiveStore uint8

const (
	objectivesOwn objectiveStore = iota
	objectivesInBank
)

// objectiveStoreRow is a store's slot row: objective n's state is slot
// base + n of the row's slots, nil when the World holds none.
type objectiveStoreRow struct {
	base  int64
	slots func(w *World) []int32
}

// objectiveStores are the slot rows of every store.
var objectiveStores = [...]objectiveStoreRow{
	objectivesOwn: {slots: func(w *World) []int32 { return w.objectives[:] }},
	// Bank slot 752 + n (R2-ENGINE-046); no slots while the World holds no
	// bank.
	objectivesInBank: {base: ObjectiveSlotBase, slots: func(w *World) []int32 {
		if _, ok := w.ROM2ScenarioValue(0); !ok {
			return nil
		}
		return w.rom2.Scenario[:]
	}},
}

// objectiveSlot is objective n's state slot in the game's store, nil outside
// it.
func (w *World) objectiveSlot(n int64) *int32 {
	row := objectiveStores[w.game.objectives]
	slots := row.slots(w)
	if index := row.base + n; index >= 0 && index < int64(len(slots)) {
		return &slots[index]
	}
	return nil
}

// writeObjective is instant 36 on w's objective n.
func (w *World) writeObjective(n int64, mode int32) int32 {
	if slot := w.objectiveSlot(n); slot != nil {
		return writeObjectiveSlot(slot, mode)
	}
	return objectiveNoEvent
}

// ObjectiveState is objective n's state as instant 36 left it, 0 for an n
// the World holds no state for.
func (w *World) ObjectiveState(n int) int32 {
	if slot := w.objectiveSlot(int64(n)); slot != nil {
		return *slot
	}
	return 0
}

// Objectives is the World's own objective span, nil when every state is 0,
// as in a game whose states stand in the second game's bank.
func (w *World) Objectives() []int32 {
	if w.objectives == [ObjectiveSlots]int32{} {
		return nil
	}
	return slices.Clone(w.objectives[:])
}

// RestoreObjectives seats the World's own objective span from states, at
// most ObjectiveSlots of them; nil clears it.
func (w *World) RestoreObjectives(states []int32) error {
	if len(states) > ObjectiveSlots {
		return fmt.Errorf("sim: %d objective states, at most %d", len(states), ObjectiveSlots)
	}
	w.objectives = [ObjectiveSlots]int32{}
	copy(w.objectives[:], states)
	return nil
}

// objectiveFormVersion carries the World's own objective span.
const objectiveFormVersion byte = 153

// appendObjectives is the outermost wrapper: the World's own objective
// span, written only when a state is nonzero, so a World without one keeps
// its bytes.
func (w *World) appendObjectives(b []byte) []byte {
	if w.objectives == [ObjectiveSlots]int32{} {
		return b
	}
	ws := beginWrapper(b)
	for _, v := range w.objectives {
		b = binary.LittleEndian.AppendUint32(b, uint32(v))
	}
	return endWrapper(b, ws, objectiveFormVersion)
}

func (w *World) unmarshalObjectives(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed objective section") }
	env, ok := readWrapper(data, objectiveFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) != 4*ObjectiveSlots {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	for i := range next.objectives {
		next.objectives[i] = int32(binary.LittleEndian.Uint32(s[4*i:]))
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
