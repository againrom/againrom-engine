package game

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// Program presence distinguishes an intentionally empty current program from
// an older SAV whose mission program must still come from the installed map.
//
// Extended is present for an extended program alone: its variable count and
// its state past the session block, which holds the first hundred variables
// and the first thousand latches (DIV-4602, DIV-4604).
//
// Globals are the live values of the mod globals the World holds, under any
// program (DIV-5108); absent, as in an older save, the mission's entry seats
// the initials.
type currentScriptProgram struct {
	Dialect  sim.ScriptDialect `json:",omitempty"`
	Checks   []sim.ScriptCheck
	Instants []sim.ScriptInstant
	Triggers []sim.ScriptTrigger
	Extended *currentExtendedScript `json:",omitempty"`
	Globals  []sim.ScriptGlobal     `json:",omitempty"`
	// Objectives are the sub-objective states of a first-game World, whose
	// bank is not the second game's policy record (DIV-6220); absent, as in
	// an older save, every state is 0.
	Objectives []int32 `json:",omitempty"`
	// Registers are the live mod document registers the World holds; absent,
	// as in an older save, the mission's entry seats the campaign store's.
	Registers []sim.DocumentRegister `json:",omitempty"`
	// Dolls are the mission dolls triggers gave units (DIV-6673); absent, as
	// in an older save, every unit keeps its own doll.
	Dolls []sim.MissionDoll `json:",omitempty"`
}

// currentExtendedScript is an extended program's machine and state.
type currentExtendedScript struct {
	Variables int32
	State     sim.ScriptExtendedState
}

const maxCurrentScriptNodes = 65536

func captureCurrentScriptProgram(w *sim.World) *currentScriptProgram {
	p := w.Script()
	state := w.ScriptExtendedState()
	out := &currentScriptProgram{Dialect: p.Dialect(), Checks: p.Checks(), Instants: p.Instants(), Triggers: p.Triggers(), Globals: state.Globals, Objectives: w.Objectives(), Registers: w.DocumentRegisters(), Dolls: w.MissionDolls()}
	if p.Extended() {
		out.Extended = &currentExtendedScript{Variables: p.Variables(), State: state}
	}
	return out
}

func (p *currentScriptProgram) compile() (*sim.Script, error) {
	checks := p.Dialect.Profile().Registers
	if p.Extended != nil {
		checks = maxCurrentScriptNodes
	}
	if len(p.Checks) > checks || len(p.Instants) > maxCurrentScriptNodes || len(p.Triggers) > maxCurrentScriptNodes {
		return nil, fmt.Errorf("current script program exceeds its register/node bounds")
	}
	// A negative action slot is refused, as the World byte form refuses it.
	if slices.ContainsFunc(p.Instants, func(in sim.ScriptInstant) bool { return in.Slot < 0 }) {
		return nil, fmt.Errorf("current script program has a negative action slot")
	}
	triggers := slices.Clone(p.Triggers)
	for i := range triggers {
		triggers[i].Inert = false
	}
	var program *sim.Script
	var err error
	switch {
	case !p.Dialect.Known():
		return nil, fmt.Errorf("invalid current script dialect")
	case p.Extended != nil:
		program, err = sim.NewExtendedScript(p.Dialect, p.Extended.Variables, p.Checks, p.Instants, triggers)
	case !p.Dialect.HoldsScriptState():
		program, err = sim.NewScript(p.Checks, p.Instants, triggers)
	default:
		program, err = sim.NewROM2Script(p.Checks, p.Instants, triggers)
	}
	if err != nil {
		return nil, err
	}
	if !sim.EqualTriggers(program.Triggers(), p.Triggers) {
		return nil, fmt.Errorf("current script has inconsistent derived trigger state")
	}
	return program, nil
}

// Stream each array under a count bound before allocating its full slice.
// The enclosing native leaf also has its own eight MiB byte bound.
func currentScriptRows[T any](raw []byte, limit int) ([]T, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	token, err := d.Token()
	if err != nil || token != json.Delim('[') {
		return nil, fmt.Errorf("current script field is not an array")
	}
	var rows []T
	for d.More() {
		if len(rows) == limit {
			return nil, fmt.Errorf("current script array exceeds %d nodes", limit)
		}
		var row T
		if err := d.Decode(&row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	var tail any
	if err := d.Decode(&tail); err != io.EOF {
		return nil, fmt.Errorf("current script array contains trailing data")
	}
	return rows, nil
}

func (p *currentScriptProgram) UnmarshalJSON(raw []byte) error {
	if len(raw) > sav.MaxNativeActions {
		return fmt.Errorf("current script program exceeds native leaf bound")
	}
	var fields struct {
		Dialect                    sim.ScriptDialect
		Checks, Instants, Triggers json.RawMessage
		Extended                   *currentExtendedScript
		Globals                    []sim.ScriptGlobal
		Objectives                 []int32
		Registers                  []sim.DocumentRegister
		Dolls                      []sim.MissionDoll
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&fields); err != nil {
		return err
	}
	if len(fields.Globals) > scriptprofile.LastGlobal {
		return fmt.Errorf("current script program holds %d globals", len(fields.Globals))
	}
	if len(fields.Objectives) > sim.ObjectiveSlots {
		return fmt.Errorf("current script program holds %d objective states", len(fields.Objectives))
	}
	if len(fields.Registers) > sim.MaxDocumentRegisters {
		return fmt.Errorf("current script program holds %d document registers", len(fields.Registers))
	}
	if len(fields.Dolls) > sim.MaxMissionDolls {
		return fmt.Errorf("current script program holds %d mission dolls", len(fields.Dolls))
	}
	next := currentScriptProgram{Dialect: fields.Dialect, Extended: fields.Extended, Globals: fields.Globals, Objectives: fields.Objectives, Registers: fields.Registers, Dolls: fields.Dolls}
	checks := next.Dialect.Profile().Registers
	if next.Extended != nil {
		checks = maxCurrentScriptNodes
	}
	var err error
	if next.Checks, err = currentScriptRows[sim.ScriptCheck](fields.Checks, checks); err != nil {
		return err
	}
	if next.Instants, err = currentScriptRows[sim.ScriptInstant](fields.Instants, maxCurrentScriptNodes); err != nil {
		return err
	}
	if next.Triggers, err = currentScriptRows[sim.ScriptTrigger](fields.Triggers, maxCurrentScriptNodes); err != nil {
		return err
	}
	if _, err := next.compile(); err != nil {
		return err
	}
	*p = next
	return nil
}

func (p *currentScriptProgram) remap(ref func(sim.EntityID, bool) (sim.EntityID, error)) error {
	actor := func(id *sim.EntityID, present bool) error {
		if !present {
			return nil
		}
		var err error
		*id, err = ref(*id, false)
		return err
	}
	structure := func(id *sim.StructureID, present bool) error {
		if !present {
			return nil
		}
		mapped, err := ref(sim.EntityID(*id), true)
		if err == nil {
			*id = sim.StructureID(mapped)
		}
		return err
	}
	for i := range p.Checks {
		c := &p.Checks[i]
		if err := actor(&c.Unit, c.HasUnit); err != nil {
			return err
		}
		if err := actor(&c.Unit2, c.HasUnit2); err != nil {
			return err
		}
		if err := structure(&c.Structure, c.HasStructure); err != nil {
			return err
		}
	}
	for i := range p.Instants {
		in := &p.Instants[i]
		if err := actor(&in.Unit, in.HasUnit); err != nil {
			return err
		}
		if err := actor(&in.Unit2, in.HasUnit2); err != nil {
			return err
		}
		if err := structure(&in.Structure, in.HasStructure); err != nil {
			return err
		}
	}
	for i := range p.Dolls {
		if err := actor(&p.Dolls[i].Unit, true); err != nil {
			return err
		}
	}
	slices.SortFunc(p.Dolls, func(a, b sim.MissionDoll) int { return cmp.Compare(a.Unit, b.Unit) })
	return nil
}

func restoreCurrentScriptProgram(ms *Mission, table *mapload.Table, p *currentScriptProgram) error {
	if p == nil {
		if err := restoreCurrentScriptBindings(ms, table); err != nil {
			return err
		}
		return restoreTerminalScriptBindings(ms, table)
	}
	program, err := p.compile()
	if err != nil {
		return err
	}
	if err := ms.World.RestoreScriptProgram(program); err != nil {
		return err
	}
	if ms.Map != nil && p.Extended == nil && mapload.BindsScriptRecords(p.Dialect.Profile()) {
		if src, err := ms.Map.Script(); err == nil && !src.Extended {
			ms.Raises = mapload.ScriptRaises(src, p.Instants, p.Triggers)
		}
	}
	if err := ms.World.RestoreObjectives(p.Objectives); err != nil {
		return err
	}
	if p.Registers != nil {
		if err := ms.World.SeatDocumentRegisters(p.Registers); err != nil {
			return err
		}
	}
	if err := ms.World.SeatMissionDolls(p.Dolls); err != nil {
		return err
	}
	if p.Extended == nil && p.Globals == nil {
		return nil
	}
	var state sim.ScriptExtendedState
	if p.Extended != nil {
		state = p.Extended.State
	}
	state.Globals = p.Globals
	return ms.World.RestoreScriptExtendedState(state)
}
