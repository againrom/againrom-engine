package ui

import (
	"maps"
	"slices"
)

type barWindowSet struct {
	list, panel, object bool
	filter              int
	record              objectPlace
	back                []objectPlace
	selection           []uint64
	page                uint32
	metadata            string
	document            *InspectionDocument
	report              reportState
	brush               brushState
	// placing is the kind a palette was placing, choice its grid's value.
	placing           RecordKind
	choice            int64
	chosen            OwnPlace // the mod's record choice stands for
	gridTop, brushTop int
	places            [popCount]popupStanding
}

func (e *MapEditor) barWindowSet() barWindowSet {
	s := barWindowSet{list: e.listShown, panel: e.panel, filter: e.filter,
		object: !e.objectHidden, record: e.objectPlace(), page: e.messagePage,
		brush: e.brush, report: e.barReportCopy(), places: e.places,
		gridTop: e.place.top, brushTop: e.place.brushTop}
	s.record.group.members = nil
	s.document = e.doc
	s.back = slices.Clone(e.objectBack)
	for i := range s.back {
		s.back[i].draft, s.back[i].group.members = nil, nil
	}
	s.brush.endStroke()
	s.brush.forest.ticks = maps.Clone(e.brush.forest.ticks)
	if e.selectionWindow() {
		for _, ref := range e.selection.refs {
			s.selection = append(s.selection, e.barRecordKey(ref))
		}
	}
	if e.prompt.kind == promptWorkspace && e.prompt.scope == "metadata" {
		if fields := e.promptFields(); e.prompt.field >= 0 && e.prompt.field < len(fields) {
			s.metadata = fields[e.prompt.field].Key
		}
	}
	if run, ok := e.addRunning(); ok {
		s.placing = run.kind
		_, s.choice, _ = e.placing(recordKinds[run.kind].grid.step)
		s.chosen = e.place.ownOf[run.kind][s.choice]
	}
	return s
}

func (e *MapEditor) restoreBarWindows(s barWindowSet) {
	e.closeObject()
	if !s.list {
		e.leave(leaveRecords)
	}
	if !s.panel {
		e.leave(leavePanel)
	}
	if s.brush.mode == brushOff {
		e.leave(leaveBrush)
	} else {
		e.restoreBarBrush(s.brush)
	}
	e.filter = s.filter
	e.place.top, e.place.brushTop = s.gridTop, s.brushTop
	if s.object {
		opened := false
		switch p := s.record; {
		case p.kind == KindVariable:
			for _, v := range e.scriptVariables() {
				if v.register == p.register {
					e.selectVariable(p.register)
					opened = true
					break
				}
			}
		case p.group.set:
			for _, g := range e.groups() {
				if g.player == p.group.player && g.group == p.group.group {
					e.chooseGroup(g, false)
					opened = true
					break
				}
			}
		default:
			if n := e.linkedRecord(RecordRef{Kind: p.kind, Index: p.index}, p.identity); n >= 0 {
				opened = e.Select(n, false)
			}
		}
		if opened {
			e.objectBack = s.back
			e.ShowTriggerDetails(s.record.details != 0)
			e.obj.doc = nil
			e.loadObject()
			e.obj.section = s.record.section
			e.objectTop = s.record.top
		}
		if s.page != 0 && s.page != NewMessagePage {
			if host, ok := Seam[InspectionMessages](e.doc.Edits); ok && len(host.MessageFields(s.page)) != 0 {
				e.openMessage(s.page)
				e.objectBack = s.back
			}
		}
	}
	if s.report.open && !s.report.corner {
		e.openReport(s.report.rows, s.report.note, s.report.goals)
		e.report.sel, e.report.copies, e.report.hint = s.report.sel, s.report.copies, s.report.hint
		e.report.outcome, e.report.fromSave = s.report.outcome, s.report.fromSave
		if s.document != e.doc {
			e.refreshBarReport()
		}
	}
	if len(s.selection) > 0 {
		var refs []RecordRef
		for _, key := range s.selection {
			if n := e.linkedRecord(RecordRef{}, key); n >= 0 {
				r := e.doc.Records[n]
				refs = append(refs, RecordRef{Kind: r.Kind, Index: r.Index})
			}
		}
		e.setSelection(refs)
	}
	shown := e.placeShown()
	switch kind := s.placing; {
	case kind == KindSack && len(e.place.sack) > 0:
		e.placeStart(kind, nil)
	case kind != "":
		if v, ok := ownChoice(e.place.own, shown, s.choice, s.chosen); ok {
			e.placeStart(kind, map[string]int64{recordKinds[kind].grid.step: v})
		}
	}
	if s.metadata != "" {
		e.openMetadata(s.metadata)
	}
	e.restoreBarPlaces(s.places)
	e.cancelRestore, e.listRestore = nil, nil
	e.input = editorInputState{}
	e.message = ""
}
