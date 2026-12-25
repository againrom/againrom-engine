package ui

import (
	"slices"
	"strconv"
	"strings"
)

// personHidden are the keys of the person window's fields it shows in
// neither view: the speaker line and the map keys. Their values stay on the
// unit; Apply writes only the fields a row edits.
var personHidden = []string{"speaker", "keys"}

// cardSection is the section whose fields the card edits: the card stands
// in the identity column, the section has no column of its own.
const cardSection = "stats"

// personColumnWidth is the least width of a unit window's column.
const personColumnWidth = 400

// personQuiet are the keys of the person window's fields shown without the
// lines that explain them.
var personQuiet = []string{"name"}

// hiddenField reports that the window of record r does not show field f:
// a field of the person window, which alone gives fields a section, named
// in personHidden.
func hiddenField(r InspectionRecord, f InspectionField) bool {
	return r.Kind == KindUnit && f.Section != "" && slices.Contains(personHidden, f.Key)
}

// linkedRecord is the document index of the record ref names, -1 for none.
func (e *MapEditor) linkedRecord(ref RecordRef, identity ...uint64) int {
	if e.doc == nil {
		return -1
	}
	if len(identity) > 0 {
		return slices.IndexFunc(e.doc.Records, func(r InspectionRecord) bool { return identity[0] != 0 && r.Key == identity[0] })
	}
	if ref.Kind == "" {
		return -1
	}
	return slices.IndexFunc(e.doc.Records, func(r InspectionRecord) bool { return r.Kind == ref.Kind && r.Index == ref.Index })
}

type objectPlace struct {
	kind       RecordKind
	index, top int
	group      editorGroup
	register   uint32
	draft      *objectEdit
	goals      bool
	listTop    int
	goalRow    int
	hidden     bool
	details    int // the trigger details view shown, as triggerDetails
	section    int // the person window's tab shown
	identity   uint64
	summary    bool // the unit window showed its small mode
}

func objectParameter(t uint32) bool {
	return t == scriptUnit || t == scriptGroup || t == scriptPlayer || t == scriptStructure || t == scriptItem || t == ScriptVariableParameter || t == ScriptMessageParameter
}

func (e *MapEditor) objectPlace() objectPlace {
	p := objectPlace{index: -1, top: e.objectTop, group: e.groupSel, details: e.triggerDetails, section: e.obj.section, summary: e.unitSummaryOpen}
	if v, ok := e.scriptVariableRow(e.selected); ok {
		p.kind, p.register = KindVariable, v.register
		return p
	}
	if e.selected >= 0 && e.selected < len(e.doc.Records) {
		r := e.doc.Records[e.selected]
		p.kind, p.index = r.Kind, r.Index
		p.identity = r.Key
	}
	return p
}

// openObjectRecord turns the window to record, with a way back.
func (e *MapEditor) openObjectRecord(record int, jump bool) {
	record, ok := e.draftBeforeRecord(record)
	if !ok {
		return
	}
	back := append(e.objectBack, e.objectPlace())
	if e.Select(record, jump) {
		e.objectBack = back
	}
}

func (e *MapEditor) objectBackButton(s *popupSpec) {
	if len(e.objectBack) == 0 {
		return
	}
	s.button(e.word("editor.trigger.back"), false, e.backObject)
	fitButtons(s, e.bodyFont())
}

// fitButtons widens s so its whole button row lies inside the popup, each
// button at the width popupButtonWidths gives it in the font body.
func fitButtons(s *popupSpec, body *editorFace) {
	s.Width = max(s.Width, buttonRowWidth(specWindow(*s), body))
}

// buttonRowWidth is the width the popup needs for its button row.
func buttonRowWidth(s uiWindow, body *editorFace) int {
	row := popupPad
	for _, bw := range popupButtonWidths(s, body) {
		row += bw + popupPad
	}
	if sw := switchButtonWidth(s, body); sw > 0 {
		row += sw + popupPad
	}
	return row
}

// backObject is the Back button: what is typed is applied, then the window
// goes back.
func (e *MapEditor) backObject() {
	if len(e.objectBack) != 0 && e.draftMayLeave() {
		e.returnObject()
	}
}

// returnObject shows the place the window came from.
func (e *MapEditor) returnObject() {
	if len(e.objectBack) == 0 {
		return
	}
	p := e.objectBack[len(e.objectBack)-1]
	back := e.objectBack[:len(e.objectBack)-1]
	e.messagePage, e.dialog, e.unitBook = 0, nil, unitBookView{}
	if p.goals {
		if s, ok := e.script(); ok && !e.report.open {
			e.openGoals(s, p.goalRow)
			e.listSpec()
		}
		e.selectFinding(p.goalRow)
		e.objectBack, e.objectHidden, e.objectTop = back, p.hidden, p.top
		e.obj.open, e.obj.focus = -1, -1
		if e.model != nil {
			top, _ := e.model.Visible()
			e.model.Scroll(p.listTop - top)
		}
		return
	}
	if p.kind == KindVariable {
		for i, v := range e.scriptVariables() {
			if v.register == p.register {
				e.Select(-2-i, false)
				break
			}
		}
	} else if p.group.set {
		e.chooseGroup(p.group, true)
		e.refreshGroup()
	} else {
		if i := e.linkedRecord(RecordRef{Kind: p.kind, Index: p.index}, p.identity); i >= 0 {
			e.Select(i, false)
		}
		if p.kind == KindUnit {
			e.unitSummaryOpen = p.summary
		}
	}
	e.objectBack, e.objectTop, e.triggerDetails = back, p.top, p.details
	e.obj.doc = nil
	e.loadObject()
	e.obj.section = p.section
	if p.draft != nil {
		if len(p.draft.pending) > 0 && e.nativeUnitWindow() {
			// The unit window holds a draft as the values it asked the host
			// for and the fields the host answered with them.
			o := &e.obj
			o.pending, o.fields, o.buf = slices.Clone(p.draft.pending), slices.Clone(p.draft.fields), nil
			for _, f := range o.fields {
				o.buf = append(o.buf, fieldInput(f))
			}
		}
		for i, f := range p.draft.fields {
			if p.draft.buf[i] == fieldInput(f) {
				continue
			}
			for j, current := range e.obj.fields {
				if current.Key == f.Key {
					e.obj.buf[j] = p.draft.buf[i]
				}
			}
		}
	}
}

func (e *MapEditor) parameterTarget(field int) (InspectionScriptTarget, bool) {
	o := &e.obj
	if field < 0 || field >= len(o.fields) {
		return InspectionScriptTarget{}, false
	}
	f := o.fields[field]
	t := ScriptMessageParameter
	if !e.messageField(field) {
		slot, err := strconv.Atoi(strings.TrimPrefix(f.Key, "value"))
		if err != nil || slot < 0 || slot >= len(o.types) {
			return InspectionScriptTarget{}, false
		}
		vw, ok := e.scriptPopup()
		if !ok || vw.node == nil {
			return InspectionScriptTarget{}, false
		}
		t = e.nodeParameterKind(vw, uint32(o.signature[0]), o.types, slot)
	}
	v, err := strconv.ParseUint(strings.TrimSpace(o.buf[field]), 10, 32)
	if err != nil {
		return InspectionScriptTarget{}, false
	}
	if target := e.doc.Script.OpenTarget(t, uint32(v)); target != nil {
		return *target, true
	}
	return InspectionScriptTarget{}, false
}

// draftBeforeField is draftMayLeave before field of the shown window opens
// another one, and that field's index after the apply.
func (e *MapEditor) draftBeforeField(field int) (int, bool) {
	key := e.obj.fields[field].Key
	if !e.draftMayLeave() {
		return field, false
	}
	e.loadObject()
	field = slices.IndexFunc(e.obj.fields, func(f InspectionField) bool { return f.Key == key })
	return field, field >= 0
}

func (e *MapEditor) openParameter(field int) {
	if _, ok := e.parameterTarget(field); !ok {
		return
	}
	field, ok := e.draftBeforeField(field)
	if !ok {
		return
	}
	target, ok := e.parameterTarget(field)
	if !ok {
		return
	}
	// A host with no message window opens a message's page in the pages
	// prompt.
	if _, window := Seam[InspectionMessages](e.doc.Edits); e.messageField(field) && !window && target.Page != "" {
		e.openPage(target.Page)
		return
	}
	if e.messageField(field) {
		e.openMessage(target.Value)
		return
	}
	if target.Record >= 0 || target.Record <= -2 {
		e.openObjectRecord(target.Record, false)
		return
	}
	// The members are the host's: the units the game's group of that number
	// holds, not those another player's group of the number has.
	if len(target.Held) == 0 {
		return
	}
	g := editorGroup{group: int(target.Value), set: true, player: e.doc.Records[target.Held[0]].Player, members: slices.Clone(target.Held)}
	back := append(e.objectBack, e.objectPlace())
	e.chooseGroup(g, true)
	e.objectBack = back
}

func (e *MapEditor) nodeParameterKind(v scriptView, opcode uint32, types [10]uint32, slot int) uint32 {
	if f := e.doc.Script.Catalog.ParameterKind; f != nil {
		return f(v.condition, opcode, types, slot)
	}
	if !v.condition && opcode == 2 && slot == 0 && types[slot] == scriptInt {
		return ScriptMessageParameter
	}
	if types[slot] == ScriptVariableParameter || types[slot] == ScriptMessageParameter {
		return scriptNone
	}
	return types[slot]
}

func (e *MapEditor) parameterChoices(kind uint32, value int64) []InspectionChoice {
	if kind == ScriptVariableParameter {
		return e.variableChoices(value)
	}
	var out []InspectionChoice
	found := false
	for _, target := range e.doc.Script.Targets[kind] {
		out = append(out, InspectionChoice{Value: target.ChoiceValue(), Label: target.ChoiceText()})
		found = found || target.ChoiceValue() == value
	}
	if !found {
		out = append(out, InspectionChoice{Value: value, Label: strconv.FormatInt(value, 10)})
	}
	return out
}

func (e *MapEditor) parameterRows(field int, s *popupSpec, add func(popupRow, int, ...string), text func(string, string)) {
	if body, ok := e.messageText(field); ok {
		for _, line := range strings.Split(body, "\n") {
			text("  "+line, "")
		}
	}
	if _, ok := e.parameterTarget(field); ok {
		e.obj.rowOpen[len(s.Rows)] = field
		add(popupRow{Kind: popupLink, Label: e.word("editor.param.open") + " " + e.obj.fields[field].Label}, -1)
	}
}
