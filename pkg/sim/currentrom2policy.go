package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"

	"againrom/pkg/scriptprofile"
)

// CurrentROM2GroupActivity is one Group's script activity, in the World and
// in a save's policy.
type CurrentROM2GroupActivity struct {
	Owner, Group uint32
	Forced       bool
}

type CurrentROM2CellExtra struct {
	Cell               uint16
	UnresolvedBuilding uint32             `json:",omitempty"`
	HasFootprints      bool               `json:",omitempty"`
	FootGround         SavedCellActorSlot `json:",omitempty"`
	FootAir            SavedCellActorSlot `json:",omitempty"`
	HasEmbeddedKey     bool               `json:",omitempty"`
	EmbeddedKey        uint16             `json:",omitempty"`
}

// OutpostCount is the countdown of an Outpost, named by its owner and Group.
type OutpostCount struct {
	Owner, Group uint32
	Countdown    int32
	Counting     bool
}

type CurrentROM2Policy struct {
	innRecords
	Scenario  [1024]int32
	Groups    []CurrentROM2GroupActivity
	Registers []int32 `json:",omitempty"`
	// WideStances are the relation's cells outside the first game's square,
	// in the wide Players form's order; absent when every one is zero.
	WideStances []byte                 `json:",omitempty"`
	Session     *SessionExtras         `json:",omitempty"`
	CellExtras  []CurrentROM2CellExtra `json:",omitempty"`
	CellOrder   []uint16               `json:",omitempty"`
	Commands    []SavedCommand         `json:",omitempty"`
	Players     []SavedPlayerTable     `json:",omitempty"`
	Outposts    []OutpostCount         `json:",omitempty"`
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
		Session     *SessionExtras
		CellExtras  json.RawMessage
		CellOrder   json.RawMessage
		Commands    json.RawMessage
		Players     json.RawMessage
		Outposts    json.RawMessage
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
	if len(fields.Groups) == 0 {
		return fmt.Errorf("sim: current ROM2 policy names no group activity")
	}
	groups, err := currentROM2Rows[CurrentROM2GroupActivity](fields.Groups, maxROM2Groups)
	if err != nil {
		return err
	}
	registers, err := currentROM2Rows[int32](fields.Registers, scriptprofile.SecondRegisters-scriptRegisters)
	if err != nil {
		return err
	}
	cellExtras, err := currentROM2Rows[CurrentROM2CellExtra](fields.CellExtras, 65536)
	if err != nil {
		return err
	}
	cellOrder, err := currentROM2Rows[uint16](fields.CellOrder, 65536)
	if err != nil {
		return err
	}
	commands, err := currentROM2Rows[SavedCommand](fields.Commands, 65536)
	if err != nil {
		return err
	}
	players, err := currentROM2Rows[SavedPlayerTable](fields.Players, maxSavedPlayerTables)
	if err != nil {
		return err
	}
	outposts, err := currentROM2Rows[OutpostCount](fields.Outposts, maxROM2Groups)
	if err != nil {
		return err
	}
	next := CurrentROM2Policy{
		Outposts: outposts,
		Groups:   groups, Registers: registers, WideStances: fields.WideStances,
		Session: fields.Session, CellExtras: cellExtras, CellOrder: cellOrder, Commands: commands, Players: players,
	}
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
	if err := groupActivityFault(p.Groups); err != nil {
		return err
	}
	if len(p.Outposts) > maxROM2Groups {
		return fmt.Errorf("sim: current ROM2 outposts exceed group limit")
	}
	if want := scriptprofile.SecondRegisters - scriptRegisters; len(p.Registers) != 0 && len(p.Registers) != want {
		return fmt.Errorf("sim: current ROM2 registers must hold %d values, got %d", want, len(p.Registers))
	}
	if len(p.WideStances) != 0 && len(p.WideStances) != wideStanceLen {
		return fmt.Errorf("sim: current ROM2 wide stances must hold %d values, got %d", wideStanceLen, len(p.WideStances))
	}
	if len(p.CellExtras) > 65536 || len(p.CellOrder) > 65536 {
		return fmt.Errorf("sim: current ROM2 cell extras exceed cell space")
	}
	for i, c := range p.CellExtras {
		if i > 0 && c.Cell <= p.CellExtras[i-1].Cell {
			return fmt.Errorf("sim: current ROM2 cell extras are not canonical")
		}
		if (!c.FootGround.Bound && c.FootGround.Entity != 0) || (!c.FootAir.Bound && c.FootAir.Entity != 0) {
			return fmt.Errorf("sim: current ROM2 cell footprint carries unbound entity")
		}
	}
	if err := validSavedCommands(p.Commands); err != nil {
		return err
	}
	if err := validSavedPlayerTables(p.Players); err != nil {
		return err
	}
	if len(p.CellOrder) != 0 {
		seen := make(map[uint16]bool, len(p.CellOrder))
		for _, k := range p.CellOrder {
			if seen[k] {
				return fmt.Errorf("sim: current ROM2 cell order has duplicate key %04x", k)
			}
			seen[k] = true
		}
	}
	return nil
}

func (w *World) currentROM2Policy() *CurrentROM2Policy {
	if w.rom2 == nil {
		return nil
	}
	p := &CurrentROM2Policy{Scenario: w.rom2.Scenario, Registers: w.ScriptRegistersBeyond()}
	p.innRecords = w.inn.saved()
	if outer := w.relations.appendOuter(nil); slices.ContainsFunc(outer, func(c byte) bool { return c != 0 }) {
		p.WideStances = outer
	}
	p.Groups = append(p.Groups, w.rom2.Groups...)
	if w.sessionExtras != (SessionExtras{}) {
		ex := w.sessionExtras
		p.Session = &ex
	}
	for _, r := range w.savedCellRecords {
		if !r.hasROM2Extra() {
			continue
		}
		p.CellExtras = append(p.CellExtras, CurrentROM2CellExtra{
			Cell: r.Cell, UnresolvedBuilding: r.UnresolvedBuilding,
			HasFootprints: r.HasFootprints, FootGround: r.FootGround, FootAir: r.FootAir,
			HasEmbeddedKey: r.HasEmbeddedKey, EmbeddedKey: r.EmbeddedKey,
		})
	}
	if len(w.cellChain) != 0 {
		p.CellOrder = slices.Clone(w.cellChain)
	}
	p.Commands, p.Players = w.SavedCommands(), w.SavedPlayerTables()
	for _, o := range w.outposts {
		p.Outposts = append(p.Outposts, OutpostCount{o.Owner, o.Group, o.Countdown, o.Counting})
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
	state := &rom2ScriptState{Scenario: p.Scenario, Groups: append([]CurrentROM2GroupActivity(nil), p.Groups...)}
	w.rom2, w.inn, w.relations = state, p.innRecords.saved(), relations
	if len(p.Registers) != 0 {
		copy(w.scriptVars, p.Registers)
	}
	if p.Session != nil {
		w.sessionExtras = *p.Session
	} else {
		w.sessionExtras = SessionExtras{}
	}
	for i := range w.savedCellRecords {
		w.savedCellRecords[i].UnresolvedBuilding = 0
		w.savedCellRecords[i].HasFootprints = false
		w.savedCellRecords[i].FootGround = SavedCellActorSlot{}
		w.savedCellRecords[i].FootAir = SavedCellActorSlot{}
		w.savedCellRecords[i].HasEmbeddedKey = false
		w.savedCellRecords[i].EmbeddedKey = 0
	}
	if len(p.CellExtras) != 0 {
		records := slices.Clone(w.savedCellRecords)
		for _, c := range p.CellExtras {
			idx := sort.Search(len(records), func(i int) bool { return records[i].Cell >= c.Cell })
			if idx == len(records) || records[idx].Cell != c.Cell {
				records = append(records, SavedCellRecord{})
				copy(records[idx+1:], records[idx:])
				records[idx] = SavedCellRecord{Cell: c.Cell}
			}
			records[idx].UnresolvedBuilding = c.UnresolvedBuilding
			records[idx].HasFootprints = c.HasFootprints
			records[idx].FootGround, records[idx].FootAir = c.FootGround, c.FootAir
			records[idx].HasEmbeddedKey = c.HasEmbeddedKey
			records[idx].EmbeddedKey = c.EmbeddedKey
		}
		w.savedCellRecords = records
	}
	w.cellChain = slices.Clone(p.CellOrder)
	w.savedCommands = cloneSavedCommands(p.Commands)
	w.savedPlayerTables = cloneSavedPlayerTables(p.Players)
	w.restoreOutpostCounts(p.Outposts)
	return nil
}

// restoreOutpostCounts gives w's Outposts the counts of saved. The map supplies
// the templates and the delay for files without counts.
func (w *World) restoreOutpostCounts(saved []OutpostCount) {
	if len(saved) == 0 {
		return
	}
	counts := make(map[[2]uint32][]OutpostCount)
	for _, c := range saved {
		key := [2]uint32{c.Owner, c.Group}
		counts[key] = append(counts[key], c)
	}
	w.outposts = slices.Clone(w.outposts)
	for i, o := range w.outposts {
		key := [2]uint32{o.Owner, o.Group}
		if rows := counts[key]; len(rows) != 0 {
			w.outposts[i].Countdown, w.outposts[i].Counting = rows[0].Countdown, rows[0].Counting
			counts[key] = rows[1:]
		}
	}
}

// currentROM2Rows reads an array of at most limit rows; an absent field and a
// null hold none.
func currentROM2Rows[T any](raw []byte, limit int) ([]T, error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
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
