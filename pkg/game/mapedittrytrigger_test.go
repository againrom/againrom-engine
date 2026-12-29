package game

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// One trigger holds and sets a register, the other does not hold and fires
// only when its conditions are taken as held. Neither try writes anything.
func TestTryTriggerRunsOneTriggerAndWritesNothing(t *testing.T) {
	f, _, _ := partyFixture(t)
	actions := []scriptNode{
		{label: "drop", opcode: 0x10002, id: 1, values: []uint32{5, 6}, tags: []uint32{5, 6}},
		{label: "set", opcode: 3, id: 2, values: []uint32{50, 7}, tags: []uint32{1, 1}},
		{label: "win", opcode: 4, id: 3},
	}
	conditions := []scriptNode{
		{label: "one", opcode: 0x10002, id: 1, values: []uint32{1}, tags: []uint32{7}},
		{label: "two", opcode: 0x10002, id: 2, values: []uint32{2}, tags: []uint32{7}},
	}
	b := built(t, synth.ALMOptions{Width: 32, Height: 32, Type7Payload: goalScript(actions, conditions, []goalTrigger{
		{name: "holds", left: 1, right: 1, actions: []uint32{2}},
		{name: "fails", left: 1, right: 2, actions: []uint32{3}},
	})}, nil, nil).Bytes()
	path := filepath.Join(t.TempDir(), "try.alm")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	e := f.x.Editor()
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Layout(1280, 800)
	_, must := editorMCP(t, e)
	open := e.Document().SourceBytes
	dirs := []string{f.root, f.profile, filepath.Dir(path)}
	var before []map[string]string
	for _, d := range dirs {
		before = append(before, tree(t, d))
	}
	try := func(args map[string]any) (got ui.TriggerTrial) {
		t.Helper()
		if err := json.Unmarshal([]byte(must("check", args).Content[0].Text), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	holds := try(map[string]any{"at": "Trigger/0"})
	if !holds.Fires || len(holds.Conditions) != 1 || !holds.Conditions[0].Holds || len(holds.Actions) != 1 {
		t.Fatalf("the trigger that holds: %+v", holds)
	}
	did := holds.Actions[0].Did
	if did.Total != 1 || did.List[0].What != "register" || *did.List[0].ID != 50 || did.List[0].To != 7.0 {
		t.Errorf("its action did %+v", did)
	}
	fails := try(map[string]any{"at": "Trigger/1", "ticks": 20})
	pair := fails.Conditions[0]
	if fails.Fires || fails.Why == "" || pair.Left.Why != "" || pair.Right.Why != "" || len(fails.Actions) != 0 || pair.Holds || pair.Left.Value != 1 || pair.Right.Value != 2 || pair.Compare != "==" {
		t.Errorf("the trigger that does not hold: %+v", fails)
	}
	if held := try(map[string]any{"at": "Trigger/1", "ticks": 20, "hold": true}); !held.Fires || held.Conditions[0].Holds || held.Outcome != "won" {
		t.Errorf("the same trigger held: %+v", held)
	}

	for i, d := range dirs {
		if !reflect.DeepEqual(tree(t, d), before[i]) {
			t.Errorf("a try wrote under %s", d)
		}
	}
	if e.Dirty() || !bytes.Equal(open, e.Document().SourceBytes) {
		t.Error("a try changed the open map")
	}

	items := shieldWearTable(t)
	table := f.x.table
	table.Shapes, table.Materials, table.Weapons, table.Shields, table.Armors = items.Shapes, items.Materials, items.Weapons, items.Shields, items.Armors
	actions = actions[:1:1]
	var ids []uint32
	for _, code := range []uint16{swLongbowCode, eqShieldCode} {
		for _, op := range []uint32{12, scriptprofile.WearOp} {
			id := uint32(len(actions) + 1)
			ids = append(ids, id)
			actions = append(actions, scriptNode{label: "Gear", opcode: op, id: id, values: []uint32{mapload.ScriptHeroBandLow, mapload.ScriptItemValue(data.ItemCode(code))}, tags: []uint32{mapload.ScriptUnit, mapload.ScriptItem}})
		}
	}
	base := synth.ALM(synth.ALMOptions{Width: 32, Height: 32, Type7Payload: scriptPayload(actions, nil)})
	extended, err := alm.AppendScriptRecord(base, alm.ScriptRecord{Variables: 100, Triggers: []alm.ScriptTrigger{{Name: "Dress", Once: 1, Acts: ids}}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := f.x.inspect(extended, "try.almx")
	if err != nil {
		t.Fatal(err)
	}
	trial, err := doc.Edits.(*mapInspectionEdits).TryTrigger(0, 1, false)
	if err != nil || !trial.Fires || len(trial.Actions) != 4 {
		t.Fatal("equipment trial", trial, err)
	}
	for _, slot := range []int64{1, 2} {
		if !slices.ContainsFunc(trial.Actions[3].Did.List, func(c ui.TrialChange) bool { return c.What == "worn" && c.ID != nil && *c.ID == slot }) {
			t.Fatalf("putting on a shield after a bow missed place %d: %+v", slot, trial.Actions)
		}
	}
}
