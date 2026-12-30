package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"fmt"
	"image"
	"slices"
	"strings"
)

// The copy between maps is Ctrl+C on one open map, a click on another map's tab
// and a Ctrl+V click there, with the records named by a list, a rule or an
// area and the paste cell named by an offset. The paste and the triggers it
// brings are one group of edits of the target map: one undo step, all or
// nothing.

// mapsCopy is the values of a copy between maps.
type mapsCopy struct {
	From, To      int
	Records       []RecordRef
	Rule          *recordRule
	Area          []int
	Offset        image.Point
	Triggers, Dry bool
	region        *mapRegion
}

func (e *MapEditor) decodeCopyBetweenMaps(raw json.RawMessage) (mapsCopy, error) {
	a, err := decodeArgs[struct {
		From, To      int
		Records       []RecordRef
		Rule          *recordRule
		Area          []int
		Offset        []int
		Triggers, Dry bool
	}](raw, mapKeys("from to ?records ?rule ?area ?offset ?triggers ?dry"))
	if err != nil {
		return mapsCopy{}, err
	}
	c := mapsCopy{From: a.From, To: a.To, Records: a.Records, Rule: a.Rule, Area: a.Area, Triggers: a.Triggers, Dry: a.Dry}
	for _, n := range []int{a.From, a.To} {
		if n < 0 || n >= len(e.openMaps) || e.openDocAt(n) == nil {
			return c, words.Refuse("editor.refusal.from_open_maps_open", e.OpenMapCount())
		}
	}
	if a.From == a.To {
		return c, words.Refuse("editor.refusal.from_two_open_maps")
	}
	if n := len(slices.DeleteFunc([]bool{a.Records != nil, a.Rule != nil, a.Area != nil}, func(b bool) bool { return !b })); n != 1 {
		return c, words.Refuse("editor.refusal.name_records_records_rule")
	}
	if a.Offset != nil {
		if len(a.Offset) != 2 {
			return c, words.Refuse("editor.refusal.offset_two_integers")
		}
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
			return nil, image.Rectangle{}, words.Refuse("editor.refusal.map_copies_records_areas")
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
			return err != nil || !e.takesSelection(r.Kind) || !r.Spatial
		})
		if len(refs) == 0 {
			return nil, image.Rectangle{}, words.Refuse("editor.refusal.rule_selects_no_unit")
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
	source := e
	if c.region != nil {
		source = &MapEditor{doc: c.region.source}
	} else if !e.ShowOpenMap(c.From) {
		return refused(words.Refuse("editor.refusal.no_open_map", c.From))
	}
	if _, ok := source.selectionHost(); !ok {
		return refused(errNoEditHost)
	}
	refs, box, err := source.copyRefs(c)
	if err != nil {
		return refused(err)
	}
	// The clip's origin, which a paste puts on its cell: the area's
	// top-left cell, else the top-left of the records' cells.
	cells := make([]image.Point, len(refs))
	for i, ref := range refs {
		r, _ := source.recordOf(ref.Kind, ref.Index)
		cells[i] = r.Cell
	}
	origin := box.Min
	if box.Empty() && len(cells) > 0 {
		origin = cells[0]
		for _, p := range cells {
			origin = image.Pt(min(origin.X, p.X), min(origin.Y, p.Y))
		}
	}
	clip, _, err := source.copyOf(refs, box)
	if err != nil {
		return refused(err)
	}
	var plan []ClipTrigger
	carry, _ := Seam[InspectionClipTriggers](source.doc.Edits)
	if c.Triggers {
		if carry == nil {
			return refused(errNoEditHost)
		}
		if plan, err = carry.ClipTriggers(clip); err != nil {
			return refused(err)
		}
	}
	target := e
	if c.region != nil {
		target = &MapEditor{doc: c.region.target}
	} else if !e.ShowOpenMap(c.To) {
		return refused(words.Refuse("editor.refusal.no_open_map", c.To))
	}
	group, ok := Seam[InspectionEditGroup](target.doc.Edits)
	if _, pastes := target.selectionHost(); !ok || !pastes {
		return refused(errNoEditHost)
	}
	if c.Triggers {
		if carry, ok = Seam[InspectionClipTriggers](target.doc.Edits); !ok {
			return refused(errNoEditHost)
		}
	}
	if moved := box.Add(c.Offset); !box.Empty() && (moved.Min.X < 0 || moved.Min.Y < 0 || moved.Max.X > target.doc.Width || moved.Max.Y > target.doc.Height) {
		return refused(words.Refuse("editor.refusal.area_moved_outside_open", c.Offset.X, c.Offset.Y, moved.Min.X, moved.Min.Y, moved.Max.X-1, moved.Max.Y-1, c.To))
	}
	before := target.doc
	var report RegionReport
	if c.region != nil {
		host, ok := Seam[InspectionRegions](before.Edits)
		if !ok {
			return refused(errNoEditHost)
		}
		report, err = host.PlanRegion(clip, plan, c.Triggers, c.region.Players)
	} else if c.Triggers {
		report, err = carry.PlanClipTriggers(clip, plan)
	}
	if err != nil {
		return refused(err)
	}
	if len(report.Refused) != 0 {
		if c.Dry {
			detail, _ := e.copyReport(c, refs, cells, SelectionEdit{}, plan, nil, nil)
			if c.region != nil {
				c.region.describe(detail, report, nil)
			} else {
				detail["variables"], detail["refusals"] = report.Variables, report.Refused
				e.ShowOpenMap(shown)
			}
			detail["dry"] = true
			return editorChange{detail: detail}, nil
		}
		return refused(words.Refuse("editor.refusal.copy_between_maps_changed", strings.Join(report.Refused, "; ")))
	}
	paste, copied, next, refusals, err := target.pasteWithTriggers(group, carry, clipPaste{clip: clip, cell: origin.Add(c.Offset), offset: c.Offset, records: len(refs), plan: plan, dry: c.Dry})
	if err != nil {
		return refused(err)
	}
	detail, problems := e.copyReport(c, refs, cells, paste, plan, copied, refusals)
	if c.region != nil {
		c.region.describe(detail, report, problems)
	} else if c.Triggers {
		detail["variables"] = report.Variables
	}
	if c.Dry {
		detail["dry"] = true
		e.ShowOpenMap(shown)
		return editorChange{detail: detail}, nil
	}
	if len(problems) > 0 {
		return refused(words.Refuse("editor.refusal.copy_between_maps_changed", strings.Join(problems, "; ")))
	}
	if c.region != nil && c.region.closed && next != nil {
		if e.doc == nil {
			e.showOpened(next)
		} else if err := e.appendMap(next, nil); err != nil {
			return refused(err)
		}
		return editorChange{doc: next, from: before, detail: detail}, nil
	}
	ch, err := e.adopted(next, nil)
	ch.from, ch.detail = before, detail
	return ch, err
}

// copyReport is the answer of a copy between maps: each record with the cell it
// takes on the target and the record it becomes or the target's refusal,
// each trigger copied with its index there, each trigger left with the
// records it names outside the copy; and the refusals, one line each.
func (e *MapEditor) copyReport(c mapsCopy, refs []RecordRef, cells []image.Point, paste SelectionEdit, plan []ClipTrigger, copied map[int]int, refusals []error) (map[string]any, []string) {
	from, to := tabPrefix(c.From), tabPrefix(c.To)
	if c.region != nil && c.From < 0 {
		from = ""
	}
	var problems []string
	why := map[RecordRef]string{}
	for k, r := range paste.Refused {
		if k < len(paste.Refusals) {
			why[r.Ref] = paste.Refusals[k]
		}
	}
	records := make([]map[string]any, 0, len(refs))
	for i, ref := range refs {
		cell := cells[i].Add(c.Offset)
		row := map[string]any{"at": from + recordPath(ref), "kind": ref.Kind, "index": ref.Index, "cell": []int{cell.X, cell.Y}}
		if text, ok := why[ref]; ok {
			row["refused"] = e.mcpDisplay(text)
			problems = append(problems, fmt.Sprintf("%s %d: %s", ref.Kind, ref.Index, text))
		} else if len(paste.Refused) == 0 && i < len(paste.Selected) {
			row["placed"] = to + recordPath(paste.Selected[i])
		}
		records = append(records, row)
	}
	if len(paste.Refused) == 0 && len(refusals) > 0 && refusals[0] != nil {
		problems = append(problems, e.refusalText(refusals[0]))
	}
	triggers, left := []map[string]any{}, []map[string]any{}
	step := 1
	for k, t := range plan {
		row := map[string]any{"at": from + recordPath(RecordRef{Kind: KindTrigger, Index: t.Index}), "index": t.Index, "name": e.mcpDisplay(t.Name)}
		if len(t.Left) > 0 {
			var named []map[string]any
			for _, r := range t.Left {
				named = append(named, map[string]any{"at": from + recordPath(r), "kind": r.Kind, "index": r.Index})
			}
			row["names"] = named
			left = append(left, row)
			continue
		}
		if len(t.SharedConstants) > 0 {
			row["shared_constants"] = t.SharedConstants
		}
		if at, ok := copied[k]; ok {
			row["copy"] = to + recordPath(RecordRef{Kind: KindTrigger, Index: at})
		}
		if step < len(refusals) && refusals[step] != nil {
			row["refused"] = e.mcpDisplay(e.refusalText(refusals[step]))
			problems = append(problems, fmt.Sprintf("trigger %d: %s", t.Index, e.refusalText(refusals[step])))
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
