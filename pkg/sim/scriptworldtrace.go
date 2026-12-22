package sim

// ScriptWorldState is a copy of all a script action can change, the one list
// of it: a new action or World field joins here. It is observer data only and
// enters neither the World, its byte form nor its digest.
type ScriptWorldState struct {
	Entities    map[EntityID]Entity
	EntityOrder []EntityID
	// Carried counts the items of each code; CarriedOrder is the codes as the
	// stacks first name them.
	Carried      map[EntityID]map[uint16]uint32
	CarriedOrder map[EntityID][]uint16
	MissionDolls map[EntityID]int32
	Attached     []ActiveEffect
	Cell         []CellEffect
	Tails        []CellTail
	Structures   []Structure
	Sacks        []Sack
	Casts        []ScriptCast
	Groups       map[uint32][]ScriptGroupState // by the raw id a script names
	// Registry maps each registry Group member to its Group's ID and size;
	// nil for a World without a Group registry.
	Registry     map[EntityID][2]uint32
	Registers    []int32
	Globals      []ScriptGlobal
	Scenario     ScenarioBank
	ScenarioHeld bool
	Won, Lost    uint32
	Objectives   [ObjectiveSlots]int32
	Documents    []DocumentRegister
	Purses       []uint32
	Formations   []uint8
	Relations    Relations
}

// Register returns register r, or zero for a subscript outside the file.
func (s ScriptWorldState) Register(r int32) int32 {
	if r < 0 || int(r) >= len(s.Registers) {
		return 0
	}
	return s.Registers[r]
}

// Purse returns slot's gold, or zero for a slot past the World's width.
func (s ScriptWorldState) Purse(slot uint32) uint32 {
	if slot >= uint32(len(s.Purses)) {
		return 0
	}
	return s.Purses[slot]
}

// Formation returns player's formation mode, or the default past the width.
func (s ScriptWorldState) Formation(player uint32) uint8 {
	if player >= uint32(len(s.Formations)) {
		return formationDefault
	}
	return s.Formations[player]
}

// Relation returns the relation byte at [from][to], zero outside the matrix.
func (s ScriptWorldState) Relation(from, to uint32) byte {
	return s.Relations.Byte(from, to)
}

// ObserveScriptWorld reads the World state every script action can change.
// Groups holds every entity's raw group id and every id in groups.
func ObserveScriptWorld(w *World, groups ...uint32) ScriptWorldState {
	if w == nil {
		return ScriptWorldState{}
	}
	s := ScriptWorldState{
		Entities:     map[EntityID]Entity{},
		Carried:      map[EntityID]map[uint16]uint32{},
		CarriedOrder: map[EntityID][]uint16{},
		MissionDolls: map[EntityID]int32{},
		Groups:       map[uint32][]ScriptGroupState{},
	}
	wanted := map[uint32]bool{}
	for _, g := range groups {
		wanted[g] = true
	}
	for _, e := range w.Entities() {
		s.Entities[e.ID] = e
		s.EntityOrder = append(s.EntityOrder, e.ID)
		s.MissionDolls[e.ID] = w.MissionDollOf(e.ID)
		counts, order := map[uint16]uint32{}, []uint16(nil)
		stacks, _ := w.CarriedStacks(e.ID)
		for _, stack := range stacks {
			if _, seen := counts[stack.Code]; !seen {
				order = append(order, stack.Code)
			}
			counts[stack.Code] += stack.Count
		}
		s.Carried[e.ID], s.CarriedOrder[e.ID] = counts, order
		wanted[e.Group] = true
	}
	for id := range wanted {
		s.Groups[id] = ObserveScriptGroups(w, id)
	}
	s.Attached = w.ActiveEffects()
	s.Cell = w.CellEffects()
	s.Tails = w.CellTails()
	s.Structures = w.Structures()
	s.Sacks = w.Sacks()
	s.Casts = w.ScriptCasts()
	if saved, _, held := w.SavedGroups(); held {
		s.Registry = map[EntityID][2]uint32{}
		for _, g := range saved {
			for _, m := range g.Members {
				if m.Bound {
					s.Registry[m.Entity] = [2]uint32{g.ID, uint32(len(g.Members))}
				}
			}
		}
	}
	program := w.Script()
	if program.Extended() {
		s.Registers = make([]int32, program.Variables())
		for r := range s.Registers {
			s.Registers[r] = w.ScriptRegister(int32(r))
		}
	} else {
		first := w.ScriptRegisters()
		s.Registers = append(first[:], w.ScriptRegistersBeyond()...)
	}
	s.Globals = w.ScriptGlobals()
	s.Scenario, s.ScenarioHeld = w.ROM2ScenarioState()
	s.Won, s.Lost = w.ScriptCounters()
	for n := range ObjectiveSlots {
		s.Objectives[n] = w.ObjectiveState(n)
	}
	s.Documents = w.DocumentRegisters()
	n := int(w.players())
	s.Purses, s.Formations = make([]uint32, n), make([]uint8, n)
	for i := range n {
		s.Purses[i], s.Formations[i] = w.Purse(uint32(i)), w.FormationMode(uint32(i))
	}
	s.Relations = w.Relations()
	return s
}
