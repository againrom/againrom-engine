package game

import (
	"image"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A paste of a clip from another open map may bring that map's triggers:
// each trigger that names only records of the clip is copied by the trigger
// copy, its references to those records pointed at their pasted copies. The
// records a trigger names are the ones the target table of the clip's map
// holds for it, the table the used-by lists read.

// clipOf is c as this host's clip, with the map it came from.
func clipOf(c ui.InspectionClip) (*selectionClip, error) {
	clip, ok := c.(*selectionClip)
	if !ok || clip == nil || clip.source == nil || clip.host == nil {
		return nil, wordErr("editor.err.pastenone")
	}
	return clip, nil
}

// sourceTable is the document of the clip's map, built when a trigger copy
// first asks for it.
func (c *selectionClip) sourceTable() (*ui.InspectionDocument, error) {
	if c.table != nil {
		return c.table, nil
	}
	if err := c.host.prepareWorkspace(); err != nil {
		return nil, err
	}
	d, err := c.host.inspector.inspectModel(c.source, c.host.source, c.host.workspace)
	if err != nil {
		return nil, err
	}
	if d.Script == nil {
		return nil, wordErr("editor.err.pastenone")
	}
	c.table = d
	return d, nil
}

// ClipTriggers are the triggers of the clip's map that name a record of the
// clip, in the script's order, each with the records it names outside it.
func (s *mapInspectionEdits) ClipTriggers(c ui.InspectionClip) (_ []ui.ClipTrigger, said error) {
	defer s.worded(&said)
	clip, err := clipOf(c)
	if err != nil {
		return nil, err
	}
	table, err := clip.sourceTable()
	if err != nil {
		return nil, err
	}
	held := map[ui.RecordRef]bool{}
	for _, r := range clip.records {
		held[r.ref] = true
	}
	var out []ui.ClipTrigger
	for i, t := range table.Script.Triggers {
		named := scriptNamedRecords(table, i)
		if !slices.ContainsFunc(named, func(r ui.RecordRef) bool { return held[r] }) {
			continue
		}
		ct := ui.ClipTrigger{Index: i, Name: t.Name}
		for _, r := range named {
			if !held[r] {
				ct.Left = append(ct.Left, r)
			}
		}
		out = append(out, ct)
	}
	return out, nil
}

// PlanClipTriggers assigns numbers once for the whole paste between tabs.
func (s *mapInspectionEdits) PlanClipTriggers(c ui.InspectionClip, plan []ui.ClipTrigger) (_ ui.RegionReport, said error) {
	defer s.worded(&said)
	clip, err := clipOf(c)
	if err != nil {
		return ui.RegionReport{}, err
	}
	p := newTriggerPlan(clip)
	if err := p.planTriggerNumbers(clip, s, plan); err != nil {
		return ui.RegionReport{}, err
	}
	clip.triggerPlan = p
	return p.RegionReport, nil
}

func (p *regionPlan) attackTargets(sc alm.Script, t alm.ScriptTrigger, row *ui.ClipTrigger, refs map[uint32]int, copied map[uint32]bool) {
	row.SharedConstants = nil
	for k := range t.Pairs() {
		left, right, cmp := t.Pair(k)
		if cmp > 1 || left == 0 || right == 0 {
			continue
		}
		a, b := nodeIndex(sc.Conditions, left), nodeIndex(sc.Conditions, right)
		if a < 0 || b < 0 {
			continue
		}
		if sc.Conditions[a].Opcode == mapload.ScriptConstant {
			a, b = b, a
		}
		check, number := sc.Conditions[a], sc.Conditions[b]
		if check.Opcode != uint32(sim.ScriptCheckTargetID) || number.Opcode != mapload.ScriptConstant ||
			(number.Type[0] != mapload.ScriptInt && number.Type[0] != mapload.ScriptConst) || !copied[number.Value[0]] ||
			!sc.Extended && p.vars.uses(uint32(b)) {
			continue
		}
		if refs[number.ID] > 1 {
			row.SharedConstants = append(row.SharedConstants, map[string]uint32{"condition": number.ID, "value": number.Value[0], "pair": uint32(k)})
			continue
		}
		if p.victims == nil {
			p.victims = map[uint32]bool{}
		}
		p.victims[number.ID] = true
	}
}

const copySpeaker = ^uint32(0)

type copyReference struct{ kind, value uint32 }

func copyParameters(profile scriptprofile.Profile, condition bool, n alm.ScriptNode) [10]copyReference {
	var refs [10]copyReference
	sig, _ := mapload.ScriptSignatureIn(profile.Ops, condition, n.Opcode, n.Value[0])
	variable := variableSlot(condition, n.Opcode, n.Type)
	for slot, value := range n.Value {
		kind := scriptKindIn(profile, condition, n.Opcode, n.Type, slot)
		switch {
		case sig[slot].NamesPlayer(n.Type[slot]):
			kind = mapload.ScriptPlayer
		case kind == mapload.ScriptInt && (sig[slot].Type == mapload.ScriptX || sig[slot].Type == mapload.ScriptY):
			kind = sig[slot].Type
		case slot == variable:
			kind = ui.ScriptVariableParameter
		}
		refs[slot] = copyReference{kind, value}
	}
	return refs
}

// CopyClipTrigger copies trigger of the clip's map into this map through the
// trigger copy, as one edit: each unit, structure and group number naming a
// record of the clip names its pasted copy among placed, and each cell moves
// by offset.
func (s *mapInspectionEdits) CopyClipTrigger(c ui.InspectionClip, placed []ui.RecordRef, offset image.Point, trigger int) (_ int, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	clip, err := clipOf(c)
	if err != nil {
		return -1, nil, err
	}
	if len(placed) != len(clip.records) {
		return -1, nil, wordErr("editor.err.pastenone")
	}
	m := s.model
	if s.batch != nil {
		m = s.batch
	}
	to, err := m.Map()
	if err != nil {
		return -1, nil, err
	}
	table, err := clip.sourceTable()
	if err != nil {
		return -1, nil, err
	}
	// A value the table names a clip record by becomes the value the table of
	// this map names the pasted record by; a group follows the pasted unit's.
	named := scriptRecordValues(table)
	renamed := map[copyReference]uint32{}
	if clip.region != nil {
		maps.Copy(renamed, clip.region.refs)
	}
	for k, r := range clip.records {
		p := placed[k]
		switch {
		case r.ref.Kind == ui.KindUnit && p.Index < len(to.Units):
			u := to.Units[p.Index]
			if v, ok := named[mapload.ScriptUnit][r.ref]; ok {
				renamed[copyReference{mapload.ScriptUnit, v}] = uint32(u.UnitID)
			}
			if v, ok := named[mapload.ScriptGroup][r.ref]; ok {
				renamed[copyReference{mapload.ScriptGroup, v}] = u.GroupID
			}
		case r.ref.Kind == ui.KindStructure && p.Index < len(to.Objects):
			if v, ok := named[mapload.ScriptStructure][r.ref]; ok {
				renamed[copyReference{mapload.ScriptStructure, v}] = mapload.StructureKey(to.Objects[p.Index])
			}
		}
	}
	plan := clip.triggerPlan
	if plan == nil {
		plan = newTriggerPlan(clip)
		if err := plan.planTriggerNumbers(clip, s, []ui.ClipTrigger{{Index: trigger}}); err != nil {
			return -1, nil, err
		}
		if len(plan.Refused) > 0 {
			return -1, nil, wordErr("editor.refusal.copy_between_maps_changed", strings.Join(plan.Refused, "; "))
		}
	}
	rename := func(condition bool, n *alm.ScriptNode) error {
		if condition && plan.victims[n.ID] {
			if v, ok := renamed[copyReference{mapload.ScriptUnit, n.Value[0]}]; ok {
				n.Value[0] = v
			}
		}
		for slot, ref := range copyParameters(m.Profile(), condition, *n) {
			v, checked := renamed[ref]
			if ref.kind == mapload.ScriptX || ref.kind == mapload.ScriptY {
				if clip.region != nil && !checked {
					return wordErr("editor.trigger.copyoffmap", offset.X, offset.Y)
				}
				d, size := offset.X, to.Width
				if ref.kind == mapload.ScriptY {
					d, size = offset.Y, to.Height
				}
				moved := int(int32(ref.value)) + d
				if moved < 0 || moved >= size {
					return wordErr("editor.trigger.copyoffmap", offset.X, offset.Y)
				}
				n.Value[slot] = uint32(moved)
			} else if checked {
				n.Value[slot] = v
			}
		}
		return nil
	}
	vars := plan.vars
	d, at, err := s.copyTrigger(trigger, &triggerSource{host: clip.host, model: numberedModel(clip.source, vars), vars: vars, rename: rename})
	if err == nil && clip.region != nil && s.batch != nil {
		clip.region.countStaged(s)
	}
	return at, d, err
}
