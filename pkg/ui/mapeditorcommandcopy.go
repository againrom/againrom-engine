package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"slices"
	"strings"
)

// copy_between_maps is Ctrl+C on one open map, a click on another map's tab
// and a Ctrl+V click there, with the records named by a list, a rule or an
// area and the paste cell named by an offset. The paste and the triggers it
// brings are one group of edits of the target map: one undo step, all or
// nothing.

// mapsCopy is copy_between_maps' values.
type mapsCopy struct {
	From, To      int
	Records       []RecordRef
	Rule          *recordRule
	Area          []int
	Offset        image.Point
	Triggers, Dry bool
}

func (e *MapEditor) decodeCopyBetweenMaps(raw json.RawMessage) (mapsCopy, error) {
	a, err := decodeArgs[struct {
		From, To      int
		Records       []RecordRef
		Rule          *recordRule
		Area          []int
		Offset        []int
		Triggers, Dry bool
	}](raw, editorCommandArgs("copy_between_maps"))
	if err != nil {
		return mapsCopy{}, err
	}
	c := mapsCopy{From: a.From, To: a.To, Records: a.Records, Rule: a.Rule, Area: a.Area, Triggers: a.Triggers, Dry: a.Dry}
	for _, n := range []int{a.From, a.To} {
		if n < 0 || n >= len(e.openMaps) || e.openDocAt(n) == nil {
			return c, fmt.Errorf("from and to are open maps; open_maps lists %d", e.OpenMapCount())
		}
	}
	if a.From == a.To {
		return c, fmt.Errorf("from and to are two open maps; copy_records copies within one")
	}
	if n := len(slices.DeleteFunc([]bool{a.Records != nil, a.Rule != nil, a.Area != nil}, func(b bool) bool { return !b })); n != 1 {
		return c, fmt.Errorf("name the records by records, rule or area, one of them")
	}
	if a.Offset != nil {
		c.Offset = image.Pt(a.Offset[0], a.Offset[1])
	}
	return c, nil
}

// openDocAt is the document of open map n, the shown one's as it stands.
func (e *MapEditor) openDocAt(n int) *InspectionDocument {
	if n == e.shownMap {
		return e.doc
	}
	return e.openMaps[n].doc
}

// copyRefs are the records c names on the map shown, the source, and the
// cell rectangle of an area: what Ctrl+C takes.
func (e *MapEditor) copyRefs(c mapsCopy) ([]RecordRef, image.Rectangle, error) {
	switch {
	case c.Area != nil:
		if _, ok := Seam[InspectionAreaCopy](e.doc.Edits); !ok {
			return nil, image.Rectangle{}, fmt.Errorf("this map copies records, not areas")
		}
		box, err := e.boxOf(c.Area)
		return e.cellRecords(box, nil), box, err
	case c.Rule != nil:
		s, err := e.selectionOf(*c.Rule)
		if err != nil {
			return nil, image.Rectangle{}, err
		}
		refs, _ := e.ruleRecords(s)
		refs = slices.DeleteFunc(refs, func(ref RecordRef) bool {
			r, err := e.recordOf(ref.Kind, ref.Index)
			return err != nil || !r.Kind.Placed() || !r.Spatial
		})
		if len(refs) == 0 {
			return nil, image.Rectangle{}, fmt.Errorf("the rule selects no unit, structure or sack")
		}
		return refs, image.Rectangle{}, nil
	}
	refs, err := e.groupRefs(c.Records)
	return refs, image.Rectangle{}, err
}

// commandCopyBetweenMaps copies c's records of map c.From into map c.To and,
// with c.Triggers, the triggers of c.From that name only copied records. A
// record or trigger the target refuses refuses the call, and a dry call
// answers what would come; either shows the map shown before again.
func (e *MapEditor) commandCopyBetweenMaps(c mapsCopy) (editorChange, error) {
	shown := e.shownMap
	refused := func(err error) (editorChange, error) {
		e.ShowOpenMap(shown)
		return editorChange{}, err
	}
	if !e.ShowOpenMap(c.From) {
		return refused(fmt.Errorf("no open map %d", c.From))
	}
	if _, ok := e.selectionHost(); !ok {
		return refused(errNoEditHost)
	}
	refs, box, err := e.copyRefs(c)
	if err != nil {
		return refused(err)
	}
	// The clip's origin, which a paste puts on its cell: the area's
	// top-left cell, else the top-left of the records' cells.
	cells := make([]image.Point, len(refs))
	for i, ref := range refs {
		r, _ := e.recordOf(ref.Kind, ref.Index)
		cells[i] = r.Cell
	}
	origin := box.Min
	if box.Empty() && len(cells) > 0 {
		origin = cells[0]
		for _, p := range cells {
			origin = image.Pt(min(origin.X, p.X), min(origin.Y, p.Y))
		}
	}
	clip, _, err := e.copyOf(refs, box)
	if err != nil {
		return refused(err)
	}
	var plan []ClipTrigger
	carry, _ := Seam[InspectionClipTriggers](e.doc.Edits)
	if c.Triggers {
		if carry == nil {
			return refused(errNoEditHost)
		}
		if plan, err = carry.ClipTriggers(clip); err != nil {
			return refused(err)
		}
	}
	e.ShowOpenMap(c.To)
	group, ok := Seam[InspectionEditGroup](e.doc.Edits)
	if _, pastes := e.selectionHost(); !ok || !pastes {
		return refused(errNoEditHost)
	}
	if c.Triggers {
		if carry, ok = Seam[InspectionClipTriggers](e.doc.Edits); !ok {
			return refused(errNoEditHost)
		}
	}
	if moved := box.Add(c.Offset); !box.Empty() && (moved.Min.X < 0 || moved.Min.Y < 0 || moved.Max.X > e.doc.Width || moved.Max.Y > e.doc.Height) {
		return refused(fmt.Errorf("the area moved by %d,%d is %d,%d..%d,%d, outside open map %d", c.Offset.X, c.Offset.Y, moved.Min.X, moved.Min.Y, moved.Max.X-1, moved.Max.Y-1, c.To))
	}
	before := e.doc
	paste, copied, next, refusals, err := e.pasteWithTriggers(group, carry, clipPaste{clip: clip, cell: origin.Add(c.Offset), offset: c.Offset, records: len(refs), plan: plan, dry: c.Dry})
	if err != nil {
		return refused(err)
	}
	detail, problems := e.copyReport(c, refs, cells, paste, plan, copied, refusals)
	if c.Dry {
		detail["dry"] = true
		e.ShowOpenMap(shown)
		return editorChange{detail: detail}, nil
	}
	if len(problems) > 0 {
		return refused(fmt.Errorf("copy_between_maps changed nothing: %s", strings.Join(problems, "; ")))
	}
	ch, err := e.adopted(next, nil)
	ch.from, ch.detail = before, detail
	return ch, err
}

// copyReport is copy_between_maps' answer: each record with the cell it
// takes on the target and the record it becomes or the target's refusal,
// each trigger copied with its index there, each trigger left with the
// records it names outside the copy; and the refusals, one line each.
func (e *MapEditor) copyReport(c mapsCopy, refs []RecordRef, cells []image.Point, paste SelectionEdit, plan []ClipTrigger, copied map[int]int, refusals []error) (map[string]any, []string) {
	var problems []string
	why := map[RecordRef]string{}
	for k, r := range paste.Refused {
		if k < len(paste.Refusals) {
			why[r.Ref] = paste.Refusals[k]
		}
	}
	records := make([]map[string]any, 0, len(refs))
	for i, ref := range refs {
		to := cells[i].Add(c.Offset)
		row := map[string]any{"kind": ref.Kind, "index": ref.Index, "cell": []int{to.X, to.Y}}
		if text, ok := why[ref]; ok {
			row["refused"] = e.mcpDisplay(text)
			problems = append(problems, fmt.Sprintf("%s %d: %s", ref.Kind, ref.Index, text))
		} else if len(paste.Refused) == 0 && i < len(paste.Selected) {
			row["placed"] = paste.Selected[i].Index
		}
		records = append(records, row)
	}
	if len(paste.Refused) == 0 && len(refusals) > 0 && refusals[0] != nil {
		problems = append(problems, refusals[0].Error())
	}
	triggers, left := []map[string]any{}, []map[string]any{}
	step := 1
	for k, t := range plan {
		row := map[string]any{"index": t.Index, "name": e.mcpDisplay(t.Name)}
		if len(t.Left) > 0 {
			var named []map[string]any
			for _, r := range t.Left {
				named = append(named, map[string]any{"kind": r.Kind, "index": r.Index})
			}
			row["names"] = named
			left = append(left, row)
			continue
		}
		if at, ok := copied[k]; ok {
			row["copy"] = at
		}
		if step < len(refusals) && refusals[step] != nil {
			row["refused"] = e.mcpDisplay(refusals[step].Error())
			problems = append(problems, fmt.Sprintf("trigger %d: %s", t.Index, refusals[step].Error()))
		}
		step++
		triggers = append(triggers, row)
	}
	detail := map[string]any{"from": c.From, "map": c.To, "count": len(refs), "records": records}
	if c.Triggers {
		detail["triggers"], detail["left"] = triggers, left
	}
	return detail, problems
}
