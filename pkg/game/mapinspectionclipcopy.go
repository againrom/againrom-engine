package game

import (
	"image"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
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
	renamed := map[uint32]map[uint32]uint32{mapload.ScriptUnit: {}, mapload.ScriptStructure: {}, mapload.ScriptGroup: {}}
	for k, r := range clip.records {
		p := placed[k]
		switch {
		case r.ref.Kind == ui.KindUnit && p.Index < len(to.Units):
			u := to.Units[p.Index]
			if v, ok := named[mapload.ScriptUnit][r.ref]; ok {
				renamed[mapload.ScriptUnit][v] = uint32(u.UnitID)
			}
			if v, ok := named[mapload.ScriptGroup][r.ref]; ok {
				renamed[mapload.ScriptGroup][v] = u.GroupID
			}
		case r.ref.Kind == ui.KindStructure && p.Index < len(to.Objects):
			if v, ok := named[mapload.ScriptStructure][r.ref]; ok {
				renamed[mapload.ScriptStructure][v] = mapload.StructureKey(to.Objects[p.Index])
			}
		}
	}
	rename := func(condition bool, n *alm.ScriptNode) error {
		for slot := range n.Type {
			v, k := &n.Value[slot], scriptKindIn(m.Profile(), condition, n.Opcode, n.Type, slot)
			switch k {
			case mapload.ScriptUnit, mapload.ScriptStructure, mapload.ScriptGroup:
				if w, ok := renamed[k][*v]; ok {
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
	vars := numbersOf(clip.source, clip.host.workspace)
	d, at, err := s.copyTrigger(trigger, &triggerSource{host: clip.host, model: numberedModel(clip.source, vars), vars: vars, rename: rename})
	return at, d, err
}
