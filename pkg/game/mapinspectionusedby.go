package game

import (
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// triggerNodeIDs are the ids of the condition and action nodes trigger t runs:
// the nodes it names, and the reply nodes of each dialogue its actions start
// and of each dialogue those replies start. dialogue reads one; a name it
// cannot read starts nothing.
func triggerNodeIDs(sc alm.Script, t alm.ScriptTrigger, untyped bool, dialogue func(string) (ui.DialogueData, error)) (conds, acts map[uint32]bool) {
	conds, acts = map[uint32]bool{}, map[uint32]bool{}
	started := map[string]bool{}
	var visit func(condition bool, id uint32)
	start := func(name string) {
		if started[name] {
			return
		}
		started[name] = true
		d, err := dialogue(name)
		if err != nil {
			return
		}
		for _, dn := range d.Nodes {
			for _, r := range dn.Replies {
				for _, p := range r.Pairs {
					visit(true, p.Left.ID)
					visit(true, p.Right.ID)
				}
				for _, a := range r.Actions {
					visit(false, a.ID)
				}
			}
		}
	}
	visit = func(condition bool, id uint32) {
		set, nodes := acts, sc.Actions
		if condition {
			set, nodes = conds, sc.Conditions
		}
		if id == 0 || set[id] {
			return
		}
		set[id] = true
		if condition || dialogue == nil {
			return
		}
		for _, n := range nodes {
			if n.ID == id && n.InteractiveMessage(untyped) {
				start(n.Label)
			}
		}
	}
	for _, id := range conditionIDs(t) {
		visit(true, id)
	}
	for _, id := range t.Acts {
		visit(false, id)
	}
	return conds, acts
}

// inspectScriptUses fills the uses of every target of d's script: the
// parameter that names it and the triggers that run that parameter's node.
func inspectScriptUses(d *ui.InspectionDocument, sc alm.Script, dialogue func(string) (ui.DialogueData, error)) {
	m := d.Script
	if m == nil {
		return
	}
	type reach struct{ conds, acts map[uint32]bool }
	runs := make([]reach, len(sc.Triggers))
	for i, t := range sc.Triggers {
		runs[i].conds, runs[i].acts = triggerNodeIDs(sc, t, m.Profile().UntypedAsInt, dialogue)
	}
	for _, family := range []struct {
		nodes     []ui.InspectionScriptNode
		condition bool
	}{{m.Conditions, true}, {m.Actions, false}} {
		for _, n := range family.nodes {
			var triggers []int
			if n.ID != 0 {
				for i, t := range m.Triggers {
					if i >= len(runs) {
						break
					}
					set := runs[i].acts
					if family.condition {
						set = runs[i].conds
					}
					if set[n.ID] {
						triggers = append(triggers, t.Record)
					}
				}
			}
			for slot, value := range n.Values {
				kind := scriptKindIn(m.Profile(), family.condition, n.Opcode, n.Types, slot)
				if target := m.OpenTarget(kind, value); target != nil {
					target.Uses = append(target.Uses, ui.InspectionScriptUse{Node: n.Record, Slot: slot, Triggers: triggers})
				}
			}
		}
	}
}

// scriptRecordKinds are the parameter kinds whose targets are records of a
// map that a trigger copy brings along.
var scriptRecordKinds = []uint32{mapload.ScriptUnit, mapload.ScriptGroup, mapload.ScriptStructure}

// scriptTargetRecords are the document records target holds: its own record,
// and for a group each unit in it.
func scriptTargetRecords(d *ui.InspectionDocument, t *ui.InspectionScriptTarget) []ui.RecordRef {
	var out []ui.RecordRef
	for _, i := range append([]int{t.Record}, t.Held...) {
		if i >= 0 && i < len(d.Records) {
			out = append(out, ui.RecordRef{Kind: d.Records[i].Kind, Index: d.Records[i].Index})
		}
	}
	return out
}

// scriptNamedRecords are the unit and structure records the targets name that
// the parameters run by trigger i of d's script use, in target order.
func scriptNamedRecords(d *ui.InspectionDocument, i int) []ui.RecordRef {
	if d.Script == nil || i < 0 || i >= len(d.Script.Triggers) {
		return nil
	}
	record := d.Script.Triggers[i].Record
	var out []ui.RecordRef
	for _, kind := range scriptRecordKinds {
		for k := range d.Script.Targets[kind] {
			t := &d.Script.Targets[kind][k]
			if !slices.ContainsFunc(t.Uses, func(u ui.InspectionScriptUse) bool { return slices.Contains(u.Triggers, record) }) {
				continue
			}
			for _, r := range scriptTargetRecords(d, t) {
				if !slices.Contains(out, r) {
					out = append(out, r)
				}
			}
		}
	}
	return out
}

// scriptRecordValues are, per parameter kind, the value a parameter names each
// record of d by: the targets an open parameter can follow.
func scriptRecordValues(d *ui.InspectionDocument) map[uint32]map[ui.RecordRef]uint32 {
	out := map[uint32]map[ui.RecordRef]uint32{}
	if d.Script == nil {
		return out
	}
	for _, kind := range scriptRecordKinds {
		out[kind] = map[ui.RecordRef]uint32{}
		for k := range d.Script.Targets[kind] {
			t := &d.Script.Targets[kind][k]
			if d.Script.OpenTarget(kind, t.Value) != t {
				continue
			}
			for _, r := range scriptTargetRecords(d, t) {
				out[kind][r] = t.Value
			}
		}
	}
	return out
}
