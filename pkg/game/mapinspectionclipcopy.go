package game

import (
	"image"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
)

// A paste of a clip from another open map may bring that map's triggers:
// each trigger that names only records of the clip is copied by the trigger
// copy, its references to those records pointed at their pasted copies.

// clipOf is c as this host's clip, with the map it came from.
func clipOf(c ui.InspectionClip) (*selectionClip, error) {
	clip, ok := c.(*selectionClip)
	if !ok || clip == nil || clip.source == nil || clip.host == nil {
		return nil, wordErr("editor.err.pastenone")
	}
	return clip, nil
}

// parameterKindOf is what slot of a node of m's script names, by the
// parameter kinds rule of m's game.
func parameterKindOf(m *mapedit.Editor) func(condition bool, opcode uint32, types [10]uint32, slot int) uint32 {
	return kindRuleBodies[scriptprofile.VocabularyOf(m.Profile().Ops).Kinds].parameterKind
}

// triggerRecords are the unit, structure and sack records trigger t of view's
// script names by its nodes' parameters: a unit by its script number, a
// structure by its number, a group by every unit it holds. The reply nodes of
// each dialogue it starts, and of each dialogue those replies start, count as
// its own; dialogue reads one, and a name it cannot read starts nothing.
func triggerRecords(view *alm.Map, sc alm.Script, t alm.ScriptTrigger, kind func(bool, uint32, [10]uint32, int) uint32, untyped bool, dialogue func(string) (ui.DialogueData, error)) []ui.RecordRef {
	var out []ui.RecordRef
	add := func(ref ui.RecordRef) {
		if !slices.Contains(out, ref) {
			out = append(out, ref)
		}
	}
	seen := map[string]bool{}
	var scan func(condition bool, nodes []alm.ScriptNode, ids []uint32)
	start := func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		d, err := dialogue(name)
		if err != nil {
			return
		}
		for _, dn := range d.Nodes {
			for _, r := range dn.Replies {
				for _, p := range r.Pairs {
					scan(true, sc.Conditions, []uint32{p.Left.ID, p.Right.ID})
				}
				for _, a := range r.Actions {
					scan(false, sc.Actions, []uint32{a.ID})
				}
			}
		}
	}
	scan = func(condition bool, nodes []alm.ScriptNode, ids []uint32) {
		for _, id := range ids {
			at := nodeIndex(nodes, id)
			if id == 0 || at < 0 {
				continue
			}
			n := nodes[at]
			if !condition && dialogue != nil && n.InteractiveMessage(untyped) {
				start(n.Label)
			}
			for slot := range n.Type {
				v := n.Value[slot]
				switch kind(condition, n.Opcode, n.Type, slot) {
				case mapload.ScriptUnit:
					for i, u := range view.Units {
						if uint32(u.UnitID) == v {
							add(ui.RecordRef{Kind: ui.KindUnit, Index: i})
						}
					}
				case mapload.ScriptGroup:
					for i, u := range view.Units {
						if v != 0 && u.GroupID == v {
							add(ui.RecordRef{Kind: ui.KindUnit, Index: i})
						}
					}
				case mapload.ScriptStructure:
					for i, o := range view.Objects {
						if uint32(o.Field12) == v {
							add(ui.RecordRef{Kind: ui.KindStructure, Index: i})
						}
					}
				}
			}
		}
	}
	scan(true, sc.Conditions, conditionIDs(t))
	scan(false, sc.Actions, t.Acts)
	return out
}

// ClipTriggers are the triggers of the clip's map that name a record of the
// clip, in the script's order, each with the records it names outside it.
func (s *mapInspectionEdits) ClipTriggers(c ui.InspectionClip) (_ []ui.ClipTrigger, said error) {
	defer s.worded(&said)
	clip, err := clipOf(c)
	if err != nil {
		return nil, err
	}
	view, sc, err := wizardScript(clip.source)
	if err != nil {
		return nil, err
	}
	held := map[ui.RecordRef]bool{}
	for _, r := range clip.records {
		held[r.ref] = true
	}
	kind := parameterKindOf(clip.source)
	var out []ui.ClipTrigger
	for i, t := range sc.Triggers {
		named := triggerRecords(view, sc, t, kind, clip.source.Profile().UntypedAsInt, clip.host.ReadDialogue)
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
	from, err := clip.source.Map()
	if err != nil {
		return -1, nil, err
	}
	to, err := m.Map()
	if err != nil {
		return -1, nil, err
	}
	units, structures, groups := map[uint32]uint32{}, map[uint32]uint32{}, map[uint32]uint32{}
	for k, r := range clip.records {
		p := placed[k]
		switch {
		case r.ref.Kind == ui.KindUnit && r.ref.Index < len(from.Units) && p.Index < len(to.Units):
			a, b := from.Units[r.ref.Index], to.Units[p.Index]
			units[uint32(a.UnitID)] = uint32(b.UnitID)
			if a.GroupID != 0 {
				groups[a.GroupID] = b.GroupID
			}
		case r.ref.Kind == ui.KindStructure && r.ref.Index < len(from.Objects) && p.Index < len(to.Objects):
			structures[uint32(from.Objects[r.ref.Index].Field12)] = uint32(to.Objects[p.Index].Field12)
		}
	}
	kind := parameterKindOf(m)
	rename := func(condition bool, n *alm.ScriptNode) error {
		for slot := range n.Type {
			v, k := &n.Value[slot], kind(condition, n.Opcode, n.Type, slot)
			switch k {
			case mapload.ScriptUnit:
				if w, ok := units[*v]; ok {
					*v = w
				}
			case mapload.ScriptStructure:
				if w, ok := structures[*v]; ok {
					*v = w
				}
			case mapload.ScriptGroup:
				if w, ok := groups[*v]; ok {
					*v = w
				}
			case mapload.ScriptX, mapload.ScriptY:
				d, size := offset.X, int(to.Width)
				if k == mapload.ScriptY {
					d, size = offset.Y, int(to.Height)
				}
				moved := int(int32(*v)) + d
				if moved < 0 || moved >= size {
					return wordErr("editor.trigger.copyoffmap", offset.X, offset.Y)
				}
				*v = uint32(moved)
			}
		}
		return nil
	}
	d, at, err := s.copyTrigger(trigger, &triggerSource{host: clip.host, model: clip.source, rename: rename})
	return at, d, err
}
