package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"againrom/pkg/scriptprofile"
)

type CurrentROM2GroupActivity struct {
	Owner, Group uint32
	Forced       bool
}

type CurrentROM2Policy struct {
	innRecords
	Scenario  [1024]int32
	Groups    []CurrentROM2GroupActivity
	Registers []int32 `json:",omitempty"`
	// WideStances are the relation's cells outside the first game's square,
	// in the wide Players form's order; absent when every one is zero.
	WideStances []byte `json:",omitempty"`
}

// wideStanceLen is how many cells of the second game's relation lie outside
// the first game's square.
var wideStanceLen = scriptprofile.OuterCellCount(scriptprofile.SecondPlayers)

func (p *CurrentROM2Policy) UnmarshalJSON(raw []byte) error {
	var fields struct {
		innRecordFields
		Scenario    json.RawMessage
		Groups      json.RawMessage
		Registers   json.RawMessage
		WideStances []byte
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&fields); err != nil {
		return err
	}
	bank, err := currentROM2Rows[int32](fields.Scenario, 1024)
	if err != nil || len(bank) != 1024 {
		return fmt.Errorf("sim: current ROM2 scenario bank must contain 1024 values")
	}
	groups, err := currentROM2Rows[CurrentROM2GroupActivity](fields.Groups, maxROM2Groups)
	if err != nil {
		return err
	}
	var registers []int32
	if len(fields.Registers) != 0 {
		limit := scriptprofile.SecondRegisters - scriptRegisters
		registers, err = currentROM2Rows[int32](fields.Registers, limit)
		if err != nil {
			return err
		}
	}
	next := CurrentROM2Policy{Groups: groups, Registers: registers, WideStances: fields.WideStances}
	if next.innRecords, err = fields.decode(); err != nil {
		return err
	}
	copy(next.Scenario[:], bank)
	if err := next.validate(); err != nil {
		return err
	}
	*p = next
	return nil
}

func (p *CurrentROM2Policy) validate() error {
	if err := p.innRecords.validate(); err != nil {
		return err
	}
	if len(p.Groups) > maxROM2Groups {
		return fmt.Errorf("sim: current ROM2 group activity exceeds its bound")
	}
	for i, g := range p.Groups {
		if i > 0 {
			prior := p.Groups[i-1]
			if g.Owner < prior.Owner || g.Owner == prior.Owner && g.Group <= prior.Group {
				return fmt.Errorf("sim: current ROM2 group activity is not canonical")
			}
		}
	}
	if want := scriptprofile.SecondRegisters - scriptRegisters; len(p.Registers) != 0 && len(p.Registers) != want {
		return fmt.Errorf("sim: current ROM2 registers must hold %d values, got %d", want, len(p.Registers))
	}
	if len(p.WideStances) != 0 && len(p.WideStances) != wideStanceLen {
		return fmt.Errorf("sim: current ROM2 wide stances must hold %d values, got %d", wideStanceLen, len(p.WideStances))
	}
	return nil
}

func (w *World) currentROM2Policy() *CurrentROM2Policy {
	if w.rom2 == nil {
		return nil
	}
	p := &CurrentROM2Policy{Scenario: w.rom2.Scenario, Registers: w.ScriptRegistersBeyond()}
	p.innRecords = w.rom2.innRecords.clone()
	if outer := w.relations.appendOuter(nil); slices.ContainsFunc(outer, func(c byte) bool { return c != 0 }) {
		p.WideStances = outer
	}
	for _, g := range w.rom2.Groups {
		p.Groups = append(p.Groups, CurrentROM2GroupActivity{g.Owner, g.Group, g.Forced})
	}
	return p
}

func (w *World) restoreCurrentROM2Policy(p *CurrentROM2Policy) error {
	if (p != nil) != w.script.Dialect().HoldsScriptState() {
		return fmt.Errorf("sim: current ROM2 policy and script dialect disagree")
	}
	if p == nil {
		return nil
	}
	if err := p.validate(); err != nil {
		return err
	}
	if len(p.Registers) != 0 && len(p.Registers) != len(w.scriptVars) {
		return fmt.Errorf("sim: current ROM2 registers hold %d values, world holds %d", len(p.Registers), len(w.scriptVars))
	}
	relations := w.relations
	if len(p.WideStances) != 0 {
		var ok bool
		if relations, ok = w.relations.withOuter(p.WideStances); !ok {
			return fmt.Errorf("sim: current ROM2 wide stances do not fit a %d-Player relation", w.players())
		}
	}
	state := &rom2ScriptState{Scenario: p.Scenario}
	state.innRecords = p.innRecords.clone()
	for _, g := range p.Groups {
		state.Groups = append(state.Groups, rom2GroupActivity{g.Owner, g.Group, g.Forced})
	}
	w.rom2, w.relations = state, relations
	if len(p.Registers) != 0 {
		copy(w.scriptVars, p.Registers)
	}
	return nil
}

func currentROM2Rows[T any](raw []byte, limit int) ([]T, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	token, err := d.Token()
	if err != nil || token != json.Delim('[') {
		return nil, fmt.Errorf("sim: current ROM2 field is not an array")
	}
	var rows []T
	for d.More() {
		if len(rows) == limit {
			return nil, fmt.Errorf("sim: current ROM2 field exceeds its bound")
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
		return nil, fmt.Errorf("sim: current ROM2 field has trailing data")
	}
	return rows, nil
}
