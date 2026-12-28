package main

import (
	"encoding/binary"
	"os"
	"reflect"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// triggerClosureCases is the table for the first four trigger closure buckets:
// the 52-key denominator filter, the drop cells, the exact check silence and
// the trigger pair/short-circuit/decision/latch record. Every assertion is
// made at the production value and fails if the named behaviour changes.
func TestTriggerClosureRejectsExtraOperationAndDropCells(t *testing.T) {
	// Direct calls, so the gated-test scan sees the asset-root subtests.
	t.Run("52-key filter rejects an extra operation", func(t *testing.T) { triggerClosureDenominator(t) })
	t.Run("drop nodes inspect DropCells and coordinates", func(t *testing.T) { triggerClosureDropCells(t) })
	t.Run("checks assert exact silence and a two-result census", func(t *testing.T) { triggerClosureCheckSilence(t) })
	t.Run("triggers assert pair, short-circuit, decision and latch", func(t *testing.T) { triggerClosureTriggers(t) })
}

func triggerClosureDenominator(t *testing.T) {
	keys := operationKeys()
	if len(keys) != 52 {
		t.Fatalf("operation denominator has %d rows, want the 52-key filter population", len(keys))
	}
	if len(claimOracle) != 52 {
		t.Fatalf("claim oracle has %d rows, want 52; an extra operation would not be rejected", len(claimOracle))
	}
	seen := map[operationKey]bool{}
	for _, k := range keys {
		if seen[k] {
			t.Fatalf("operation denominator repeats %+v", k)
		}
		seen[k] = true
		if claimOracle[k] == "" {
			t.Fatalf("operation denominator row %+v has no claim", k)
		}
	}
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("AGAINROM_ASSETS is unset; the 52-key reachable-row check needs a shipped asset root")
	}
	firstgame.SkipOnSecondGame(t)
	result, _, err := loadCoverage(root)
	if err != nil {
		t.Fatalf("loadCoverage: %v", err)
	}
	if err := validateDenominator(result); err != nil {
		t.Fatal(err)
	}
	// indexMap records the build-time constant and drop rows as reachable
	// rows, and validateDenominator counts them in the same 52 keys, so no
	// operation family is excluded here; trigger rows are not operation keys.
	reachable := map[operationKey]bool{}
	for _, row := range result.Nodes {
		if !row.Reachable || row.Family == "trigger" {
			continue
		}
		key := operationKey{row.Family, row.Opcode}
		if claimOracle[key] == "" {
			t.Errorf("reachable operation %s:%d is outside the 52 claim-backed keys", row.Family, row.Opcode)
			continue
		}
		reachable[key] = true
	}
	if len(reachable) != 52 {
		t.Errorf("full population exposes %d reachable claim-backed operation rows, want 52", len(reachable))
	}
}

func triggerClosureDropCells(t *testing.T) {
	const dropOpcode = 0x10002
	src := alm.Script{Actions: []alm.ScriptNode{
		{Label: "drop", Opcode: dropOpcode, ID: 1, Type: [10]uint32{1, 1}, Value: [10]uint32{17, 66}},
		{Label: "other", Opcode: 2, ID: 2, Type: [10]uint32{1, 1}, Value: [10]uint32{9, 9}},
		{Label: "high", Opcode: dropOpcode, ID: 3, Type: [10]uint32{1, 1}, Value: [10]uint32{0x1211, 0x13}},
	}}
	_, rep, err := mapload.FirstGameScript.CompileFrom(src, mapload.ScriptRefs{})
	if err != nil {
		t.Fatalf("FirstGameScript.CompileFrom: %v", err)
	}
	wantReport := []uint16{0x4211, 0x1311}
	if !reflect.DeepEqual(rep.PackedCoordinates, wantReport) {
		t.Fatalf("report PackedCoordinates = %+v, want %+v", rep.PackedCoordinates, wantReport)
	}
	m := triggerClosureDropMap(alm.ScriptNode{Opcode: dropOpcode, Value: [10]uint32{17, 66}},
		alm.ScriptNode{Opcode: 2, Value: [10]uint32{9, 9}},
		alm.ScriptNode{Opcode: dropOpcode, Value: [10]uint32{0x1211, 0x13}})
	got := mapload.DropCells(m)
	want := []mapload.Cell{{X: 17, Y: 66}, {X: 0x11, Y: 0x13}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DropCells = %+v, want %+v", got, want)
	}
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		return
	}
	result, maps, err := loadCoverage(root)
	if err != nil {
		t.Fatalf("loadCoverage: %v", err)
	}
	drops := 0
	for _, m := range maps {
		cells := mapload.DropCells(m.Started.Map)
		var authored []mapload.Cell
		for _, a := range m.Source.Actions {
			if a.Opcode != dropOpcode {
				continue
			}
			authored = append(authored, mapload.Cell{X: int32(byte(a.Value[0])), Y: int32(byte(a.Value[1]))})
		}
		if len(authored) != 1 || !reflect.DeepEqual(cells, authored) {
			t.Errorf("mission %d DropCells = %+v, authored = %+v, want one exact cell", m.Mission, cells, authored)
		}
		for _, row := range result.Nodes {
			if row.Mission != m.Mission || row.Family != "instant-build" {
				continue
			}
			drops++
			if row.Opcode != int32(buildTimeOpcode) || !row.Effect || row.Disposition != "PASS" {
				t.Errorf("mission %d drop node %d = %+v", m.Mission, row.Node, row)
			}
			a := m.Source.Actions[row.Node]
			if len(cells) != 1 || cells[0] != (mapload.Cell{X: int32(byte(a.Value[0])), Y: int32(byte(a.Value[1]))}) {
				t.Errorf("mission %d node %d drops %+v, want (%d,%d)", m.Mission, row.Node, cells,
					byte(a.Value[0]), byte(a.Value[1]))
			}
		}
	}
	if drops != len(maps) {
		t.Errorf("campaign has %d drop-node rows over %d maps, want one per map", drops, len(maps))
	}
}

func triggerClosureDropMap(nodes ...alm.ScriptNode) *alm.Map {
	const nodeSize, opcodeAt, valuesAt = 796, 0x40, 0x4c
	var body []byte
	for _, n := range nodes {
		rec := make([]byte, nodeSize)
		binary.LittleEndian.PutUint32(rec[opcodeAt:], n.Opcode)
		binary.LittleEndian.PutUint32(rec[valuesAt:], n.Value[0])
		binary.LittleEndian.PutUint32(rec[valuesAt+4:], n.Value[1])
		body = append(body, rec...)
	}
	word := func(v uint32) []byte {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, v)
		return b
	}
	body = append(body, word(0)...)
	body = append(body, word(0)...)
	return &alm.Map{Triggers: alm.Triggers{EntryCount: uint32(len(nodes)), Body: body}}
}

func triggerClosureCheckSilence(t *testing.T) {
	ents := []sim.Entity{{ID: 1, X: 5, Y: 5, HP: 10, MaxHP: 10}}
	cases := []struct {
		name       string
		check      sim.ScriptCheck
		dispatched bool
		wrote      bool
		silence    sim.ScriptSilence
	}{
		{"writing check", sim.ScriptCheck{Op: sim.ScriptCheckAlive, Register: 0, Unit: 1, HasUnit: true}, true, true, sim.ScriptSilenceNone},
		{"unsupported check", sim.ScriptCheck{Op: 0x7e, Register: 0}, false, false, sim.ScriptSilenceUnsupported},
		{"build-time constant", sim.ScriptCheck{Op: sim.ScriptCheckConstant, Register: 0, Args: [10]int32{1}}, false, false, sim.ScriptSilenceBuildTimeConstant},
		{"unresolved unit", sim.ScriptCheck{Op: sim.ScriptCheckAlive, Register: 0, Unit: 99, HasUnit: true}, true, false, sim.ScriptSilenceNoUnit},
		{"absent group", sim.ScriptCheck{Op: sim.ScriptCheckGroupCount, Register: 0}, true, false, sim.ScriptSilenceNoGroup},
		{"absent player", sim.ScriptCheck{Op: sim.ScriptCheckPopulation, Register: 0}, true, false, sim.ScriptSilenceNoPlayer},
		{"absent structure", sim.ScriptCheck{Op: sim.ScriptCheckStructField, Register: 0}, true, false, sim.ScriptSilenceNoStructure},
		{"VIP writes no value", sim.ScriptCheck{Op: sim.ScriptCheckVIP, Register: 0, Unit: 1, HasUnit: true}, true, false, sim.ScriptSilenceVIPNoValue},
		{"dispatched dead check", sim.ScriptCheck{Op: sim.ScriptCheckDead11, Register: 0}, true, false, sim.ScriptSilenceDeadCheck},
		{"health gate", sim.ScriptCheck{Op: sim.ScriptCheckHealth, Register: 0, Unit: 1, HasUnit: true, Args: [10]int32{5}}, true, false, sim.ScriptSilenceHealthGate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := triggerClosureRunCheck(t, ents, tc.check)
			if run.Dispatched != tc.dispatched || run.Wrote != tc.wrote {
				t.Errorf("disposition = dispatched %v wrote %v, want %v/%v: %+v",
					run.Dispatched, run.Wrote, tc.dispatched, tc.wrote, run)
			}
			if tc.wrote {
				if run.HasSilence || run.Silence != sim.ScriptSilenceNone {
					t.Errorf("writing check claims silence %v/%d", run.HasSilence, run.Silence)
				}
			} else if !run.HasSilence || run.Silence != tc.silence {
				t.Errorf("silence = (%v,%d), want (true,%d)", run.HasSilence, run.Silence, tc.silence)
			}
		})
	}
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		return
	}
	firstgame.SkipOnSecondGame(t)
	result, maps, err := loadCoverage(root)
	if err != nil {
		t.Fatalf("loadCoverage: %v", err)
	}
	byMission := map[int]*loadedMap{}
	for _, m := range maps {
		byMission[m.Mission] = m
	}
	wrote, silent, wantTotal := 0, 0, 0
	for _, row := range result.Nodes {
		if !row.Reachable || row.Family != "check" {
			continue
		}
		wantTotal++
		m := byMission[row.Mission]
		run, wroteWant, c, ok := triggerClosureObserveCheck(t, m, row.Node)
		if !ok {
			t.Fatalf("mission %d check %d has no production observation", row.Mission, row.Node)
		}
		if run.Wrote != wroteWant {
			t.Errorf("mission %d check %d wrote=%v, expectedCheck says %v", row.Mission, row.Node, run.Wrote, wroteWant)
		}
		wantSilent, why := triggerClosureSilence(c, wroteWant)
		if run.HasSilence != wantSilent || run.Silence != why {
			t.Errorf("mission %d check %d op %d silence = (%v,%d), want (%v,%d)",
				row.Mission, row.Node, c.Op, run.HasSilence, run.Silence, wantSilent, why)
		}
		if run.Wrote == run.HasSilence {
			t.Errorf("mission %d check %d has two-result census wrote=%v silence=%v",
				row.Mission, row.Node, run.Wrote, run.HasSilence)
		}
		if run.Wrote {
			wrote++
		} else {
			silent++
		}
	}
	if wrote+silent != wantTotal {
		t.Errorf("check census wrote %d + silent %d = %d, want %d reachable shipped checks",
			wrote, silent, wrote+silent, wantTotal)
	}
}

func triggerClosureRunCheck(t *testing.T, ents []sim.Entity, c sim.ScriptCheck) sim.ScriptCheckRun {
	t.Helper()
	s, err := sim.NewScript([]sim.ScriptCheck{c}, nil, nil)
	if err != nil {
		t.Fatalf("NewScript: %v", err)
	}
	w, err := sim.NewScriptedWorld(7, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, ents, s)
	if err != nil {
		t.Fatalf("NewScriptedWorld: %v", err)
	}
	advanceToScriptPass(w)
	tr := sim.StepTraced(w, nil)
	if !tr.Pass || len(tr.Checks) != 1 {
		t.Fatalf("StepTraced returned %d checks on pass=%v", len(tr.Checks), tr.Pass)
	}
	return tr.Checks[0]
}

func triggerClosureObserveCheck(t *testing.T, m *loadedMap, raw int) (sim.ScriptCheckRun, bool, sim.ScriptCheck, bool) {
	t.Helper()
	checks := m.Started.World.Script().Checks()
	ci := -1
	for i, r := range m.checkRawOf {
		if r == raw {
			ci = i
			break
		}
	}
	if ci < 0 || ci >= len(checks) {
		t.Fatalf("mission %d check %d has no compiled check", m.Mission, raw)
	}
	c := checks[ci]
	program, err := sim.NewScript([]sim.ScriptCheck{c}, nil, nil)
	if err != nil {
		t.Fatalf("NewScript: %v", err)
	}
	w, err := sim.NewControlledScriptWorld(m.Started.World, program)
	if err != nil {
		t.Fatalf("NewControlledScriptWorld: %v", err)
	}
	advanceToScriptPass(w)
	_, wrote, _, _, expErr := expectedCheck(w, c)
	if expErr != nil {
		return sim.ScriptCheckRun{}, false, c, false
	}
	tr := sim.StepTraced(w, nil)
	if !tr.Pass || len(tr.Checks) != 1 {
		t.Fatalf("mission %d check %d StepTraced = %d checks on pass=%v", m.Mission, raw, len(tr.Checks), tr.Pass)
	}
	return tr.Checks[0], wrote, c, true
}

func triggerClosureSilence(c sim.ScriptCheck, wrote bool) (bool, sim.ScriptSilence) {
	if wrote {
		return false, sim.ScriptSilenceNone
	}
	if c.Late {
		return true, sim.ScriptSilenceLateReference
	}
	switch c.Op {
	case sim.ScriptCheckConstant:
		return true, sim.ScriptSilenceBuildTimeConstant
	case sim.ScriptCheckVIP:
		return true, sim.ScriptSilenceVIPNoValue
	case sim.ScriptCheckGroupCount:
		return true, sim.ScriptSilenceNoGroup
	case sim.ScriptCheckPopulation, sim.ScriptCheckNearest, sim.ScriptCheckRelation:
		return true, sim.ScriptSilenceNoPlayer
	case sim.ScriptCheckStructField:
		return true, sim.ScriptSilenceNoStructure
	case sim.ScriptCheckDead11, sim.ScriptCheckDead13:
		return true, sim.ScriptSilenceDeadCheck
	case sim.ScriptCheckHealth:
		if c.Args[0] != 6 {
			return true, sim.ScriptSilenceHealthGate
		}
	}
	return true, sim.ScriptSilenceNoUnit
}

func triggerClosureTriggers(t *testing.T) {
	none := [4]int32{sim.ScriptNone, sim.ScriptNone, sim.ScriptNone, sim.ScriptNone}
	eq := func(l, r int32) sim.ScriptPair {
		return sim.ScriptPair{Left: l, Right: r, Cmp: sim.ScriptCmpEQ, Used: true}
	}
	s, err := sim.NewScript(
		[]sim.ScriptCheck{
			{Op: sim.ScriptCheckConstant, Register: 0, Args: [10]int32{1}},
			{Op: sim.ScriptCheckConstant, Register: 1, Args: [10]int32{2}},
			{Op: sim.ScriptCheckConstant, Register: 2, Args: [10]int32{3}},
			{Op: 0x7e, Register: 3},
		}, nil,
		[]sim.ScriptTrigger{
			{Pairs: [3]sim.ScriptPair{eq(3, 0)}, Instants: none, Latch: 0},
			{Pairs: [3]sim.ScriptPair{eq(0, 0)}, Instants: none, Once: true, Latch: 1},
			{Pairs: [3]sim.ScriptPair{
				{Left: 0, Right: 0, Cmp: sim.ScriptCmpEQ, Used: true},
				{Left: 0, Right: 0, Cmp: sim.ScriptCmpNE, Used: true},
				{Left: 1, Right: 1, Cmp: sim.ScriptCmpEQ, Used: true},
			}, Instants: none, Latch: 2},
			{Pairs: [3]sim.ScriptPair{
				{Left: 0, Right: 1, Cmp: sim.ScriptCmpLT, Used: true},
				{Left: 1, Right: 2, Cmp: sim.ScriptCmpLT, Used: true},
			}, Instants: none, Latch: 3},
			{Instants: none, Latch: 4},
		})
	if err != nil {
		t.Fatalf("NewScript: %v", err)
	}
	ents := []sim.Entity{{ID: 1, X: 5, Y: 5, HP: 10, MaxHP: 10}}
	w, err := sim.NewScriptedWorld(7, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, ents, s)
	if err != nil {
		t.Fatalf("NewScriptedWorld: %v", err)
	}
	advanceToScriptPass(w)
	first := sim.StepTraced(w, nil)
	if !first.Pass || len(first.Triggers) != 5 {
		t.Fatalf("first pass recorded %d triggers on pass=%v", len(first.Triggers), first.Pass)
	}
	if get := first.Triggers[0]; get.Decision != sim.ScriptTriggerInert || len(get.Pairs) != 0 || get.LatchBefore != 0 || get.LatchAfter != 0 || get.FirstFailed != sim.ScriptNone {
		t.Errorf("inert trigger = %+v", get)
	}
	if get := first.Triggers[1]; get.Decision != sim.ScriptTriggerFired || !get.Once || get.LatchBefore != 0 || get.LatchAfter != 1 || len(get.Pairs) != 1 || get.Pairs[0].Left != 1 || get.Pairs[0].Right != 1 || !get.Pairs[0].Result {
		t.Errorf("one-shot fired = %+v", get)
	}
	if get := first.Triggers[2]; get.Decision != sim.ScriptTriggerFailed || get.FirstFailed != 1 || len(get.Pairs) != 2 ||
		get.Pairs[0].Left != 1 || get.Pairs[0].Right != 1 || !get.Pairs[0].Result ||
		get.Pairs[1].Left != 1 || get.Pairs[1].Right != 1 || get.Pairs[1].Result || get.LatchBefore != 0 || get.LatchAfter != 0 {
		t.Errorf("short-circuited trigger = %+v", get)
	}
	if get := first.Triggers[3]; get.Decision != sim.ScriptTriggerFired || len(get.Pairs) != 2 ||
		get.Pairs[0].Left != 1 || get.Pairs[0].Right != 2 || !get.Pairs[0].Result ||
		get.Pairs[1].Left != 2 || get.Pairs[1].Right != 3 || !get.Pairs[1].Result || get.LatchBefore != 0 || get.LatchAfter != 1 {
		t.Errorf("pair-value trigger = %+v", get)
	}
	if get := first.Triggers[4]; get.Decision != sim.ScriptTriggerFired || len(get.Pairs) != 0 || get.LatchBefore != 0 || get.LatchAfter != 1 {
		t.Errorf("always trigger = %+v", get)
	}
	advanceToScriptPass(w)
	second := sim.StepTraced(w, nil)
	if !second.Pass || len(second.Triggers) != 5 {
		t.Fatalf("second pass recorded %d triggers on pass=%v", len(second.Triggers), second.Pass)
	}
	if get := second.Triggers[1]; get.Decision != sim.ScriptTriggerSpent || get.LatchBefore != 1 || get.LatchAfter != 1 || len(get.Pairs) != 0 {
		t.Errorf("spent one-shot = %+v", get)
	}
	if get := second.Triggers[3]; get.Decision != sim.ScriptTriggerHeld || get.LatchBefore != 1 || get.LatchAfter != 1 || len(get.Pairs) != 2 {
		t.Errorf("held repeating trigger with pairs = %+v", get)
	}
	if get := second.Triggers[4]; get.Decision != sim.ScriptTriggerHeld || get.LatchBefore != 1 || get.LatchAfter != 1 || len(get.Pairs) != 0 {
		t.Errorf("held repeating trigger = %+v", get)
	}
}
