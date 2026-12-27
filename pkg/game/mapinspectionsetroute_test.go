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
			return "move", map[string]any{"at": "selection", "records": refArgs(groupRefs...), "by": []int{2, 1}}
		}, map[string]any{"at": "records", "records": refArgs(groupRefs...), "by": []int{2, 1}}},
		{"delete", func() (string, map[string]any) {
			return "remove", map[string]any{"at": "selection", "records": refArgs(groupRefs...)}
		}, map[string]any{"at": "records", "records": refArgs(groupRefs...)}},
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
			rule(name, c.rule)
			if !bytes.Equal(got, viaRule()) {
				t.Fatalf("the selection %s and apply_to_records write different bytes", c.name)
			}
			undoneOnce(t, rule, viaRule, before, "the rule "+c.name)
		})
	}
}
