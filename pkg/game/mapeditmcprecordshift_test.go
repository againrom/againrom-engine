package game

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"againrom/pkg/editormcp"
	"againrom/pkg/ui"
)

// shiftRefused checks that apply_to_records with args is refused for a key that
// shifts record indexes, in the call and in its dry run, and that nothing
// changed.
func shiftRefused(t *testing.T, e *ui.MapEditor, tool func(string, any) editormcp.Result, args map[string]any, key string) {
	t.Helper()
	current := modelBytes(e)
	before := bytes.Clone(current())
	r := tool("set", args)
	if !r.IsError || !strings.Contains(r.Content[0].Text, "shifts the other records' indexes") || !strings.Contains(r.Content[0].Text, key) {
		t.Fatalf("a multi-record set of %q answers error=%v %s", key, r.IsError, r.Content[0].Text)
	}
	dry := map[string]any{"dry": true}
	for k, v := range args {
		dry[k] = v
	}
	var out struct{ Refused int }
	if err := json.Unmarshal([]byte(tool("set", dry).Content[0].Text), &out); err != nil || out.Refused != 2 {
		t.Fatalf("the dry run refuses %d records: %v", out.Refused, err)
	}
	if !bytes.Equal(current(), before) {
		t.Fatal("a refused set changed the map")
	}
}

// A set of a trigger's order on several triggers is refused: the reorder
// would move the records the later steps name.
func TestApplyToRecordsRefusesTriggerOrderOnSeveral(t *testing.T) {
	e, _ := openGoalMap(t, goalMap(t, true))
	tool, must := editorMCP(t, e)
	must("add", map[string]any{"at": "Trigger", "values": map[string]any{"once": 1}})
	must("add", map[string]any{"at": "Trigger", "values": map[string]any{"once": 0}})
	args := map[string]any{"at": "records", "records": refArgs(ui.RecordRef{Kind: ui.KindTrigger, Index: 0}, ui.RecordRef{Kind: ui.KindTrigger, Index: 1}),
		"fields": []any{map[string]any{"key": "order", "value": 4}}}
	shiftRefused(t, e, tool, args, "order")

	// One record per call is taken.
	must("set", map[string]any{"at": "records", "records": refArgs(ui.RecordRef{Kind: ui.KindTrigger, Index: 0}), "fields": args["fields"]})
}

// A set of a cast enchantment's spell to 0 on several enchantments is
// refused: each delete would renumber the records the later steps name.
func TestApplyToRecordsRefusesSpellZeroOnSeveral(t *testing.T) {
	e := cellSpellFixtureWithPower(t, 40)
	tool, must := editorMCP(t, e)
	args := map[string]any{"at": "records", "records": refArgs(ui.RecordRef{Kind: ui.KindEnchantment, Index: 0}, ui.RecordRef{Kind: ui.KindEnchantment, Index: 1}),
		"fields": []any{map[string]any{"key": "spell", "value": 0}}}
	shiftRefused(t, e, tool, args, "spell")

	// One record per call deletes the record it names.
	_, n := ruleRefs(t, must("find", map[string]any{"at": "records", "rule": map[string]any{"kinds": []string{"Enchantment"}}}))
	must("set", map[string]any{"at": "records", "records": refArgs(ui.RecordRef{Kind: ui.KindEnchantment, Index: 0}), "fields": args["fields"]})
	if _, after := ruleRefs(t, must("find", map[string]any{"at": "records", "rule": map[string]any{"kinds": []string{"Enchantment"}}})); after != n-1 {
		t.Fatalf("a single spell 0 left %d enchantments of %d", after, n)
	}
}

// A move of records that stand next to each other in the offset's direction
// takes the front record first, so each lands on a cell the one before it
// left; the records end where the offset puts them.
func TestApplyToRecordsMoveTakesNeighboursFrontFirst(t *testing.T) {
	_, _, _, must := groupRuleMap(t)
	cell := func(i int) [2]int {
		r, _ := recordRead(t, must, ui.RecordRef{Kind: ui.KindUnit, Index: i})
		return [2]int{r.Cell.X, r.Cell.Y}
	}
	from0, from1 := cell(0), cell(1)
	// Unit 0 stands at x 12 and unit 1 at x 14: a move of 2 puts unit 0 on unit 1's cell.
	must("move", map[string]any{"at": "records", "records": refArgs(ui.RecordRef{Kind: ui.KindUnit, Index: 0}, ui.RecordRef{Kind: ui.KindUnit, Index: 1}), "by": []int{2, 0}})
	if got := cell(0); got != [2]int{from0[0] + 2, from0[1]} || got != from1 {
		t.Fatalf("unit 0 stands at %v, not on the cell unit 1 left (%v)", got, from1)
	}
	if got := cell(1); got != [2]int{from1[0] + 2, from1[1]} {
		t.Fatalf("unit 1 stands at %v", got)
	}
}
