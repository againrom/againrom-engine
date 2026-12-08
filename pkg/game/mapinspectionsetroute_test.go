package game

import (
	"bytes"
	"testing"
)

// The window's selection (move_records, delete_records) and apply_to_records
// write a set of records the same bytes and each is one undo step.
func TestSelectionAndRuleSetEditsAreOneUndoStepWithTheSameBytes(t *testing.T) {
	for _, c := range []struct {
		name      string
		selection func() (string, map[string]any)
		rule      map[string]any
	}{
		{"move", func() (string, map[string]any) {
			return "move_records", map[string]any{"records": refArgs(groupRefs...), "dx": 2, "dy": 1}
		}, map[string]any{"records": refArgs(groupRefs...), "move": []int{2, 1}}},
		{"delete", func() (string, map[string]any) {
			return "delete_records", map[string]any{"records": refArgs(groupRefs...)}
		}, map[string]any{"records": refArgs(groupRefs...), "delete": true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, viaSelection, _, must := groupRuleMap(t)
			before := bytes.Clone(viaSelection())
			name, args := c.selection()
			must(name, args)
			got := bytes.Clone(viaSelection())
			if bytes.Equal(got, before) {
				t.Fatalf("the selection %s changed nothing", c.name)
			}
			undoneOnce(t, must, viaSelection, before, "the selection "+c.name)

			_, viaRule, _, rule := groupRuleMap(t)
			rule("apply_to_records", c.rule)
			if !bytes.Equal(got, viaRule()) {
				t.Fatalf("the selection %s and apply_to_records write different bytes", c.name)
			}
			undoneOnce(t, rule, viaRule, before, "the rule "+c.name)
		})
	}
}
