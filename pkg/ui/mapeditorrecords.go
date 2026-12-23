package ui

import (
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"
)

// selectedRecord is the kind and file-order index of the selected editable
// record, or index -1.
func (e *MapEditor) selectedRecord() (RecordKind, int) {
	if e.windowRules().scope != nil && e.editable() {
		return KindMod, 0
	}
	if !e.editable() || e.catalog || e.selected < 0 || e.selected >= len(e.doc.Records) {
		return "", -1
	}
	if r := e.doc.Records[e.selected]; r.Kind.Fielded() {
		return r.Kind, r.Index
	}
	return "", -1
}

// promptFields are the rows the field prompt cycles through: the recipe's
// item, the workspace's fields, else the selected record's fields.
func (e *MapEditor) promptFields() []InspectionField {
	switch e.prompt.kind {
	case promptWorkspace:
		if host, ok := e.workspace(); ok {
			source := e.listSource(host, false)
			if source.stamp == nil {
				return host.WorkspaceFields(e.prompt.scope)
			}
			if rows := e.prompt.workspace; rows != nil && rows.source == source {
				return rows.fields
			}
			fields := host.WorkspaceFields(e.prompt.scope)
			e.prompt.workspace = &workspaceRows{source: e.listSource(host, false), fields: fields}
			return fields
		}
		return nil
	case promptVariableLabel:
		return nil
	case promptItemRecipe:
		return e.recipeItemField()
	case promptModChoice:
		if e.prompt.pick == nil {
			return nil
		}
		return []InspectionField{e.prompt.pick.field}
	}
	kind, index := e.selectedRecord()
	if index < 0 {
		return nil
	}
	return e.doc.Edits.Fields(kind, index)
}

// sectionField is the first field Tab focuses in the person window's shown
// tab, or in the next one when advance; a tab with no such field, as the bag
// whose sack opens in its own window, is passed over. -1 for none.
func (e *MapEditor) sectionField(advance bool) int {
	for range 4 {
		if advance {
			e.obj.section = (e.obj.section + 1) % 4
			if e.unitWindowWidth() >= 1100 && e.obj.section < 3 {
				e.obj.section = 3
			}
			e.objectTop = 0
			e.objectSpec()
		}
		if next := e.nextObjectField(-1); next >= 0 {
			return next
		}
		advance = true
	}
	return -1
}

// recordKey handles the authoring keys: C arms a clone onto the next clicked
// cell, S opens the Sacks palette, Delete removes the selected
// record, E opens the field prompt and Tab moves it to the next field. Each
// accepted change is one history entry.
func (e *MapEditor) recordKey(key string) error {
	if key == "tab" && e.prompt.kind == promptVariableLabel {
		e.switchVariableRow()
		return nil
	}
	if key == "tab" && !e.objectTyping() && !e.objectHidden && e.doc != nil {
		e.loadObject()
		if e.nativeUnitWindow() {
			e.objectSpec()
			e.focusObjectField(e.sectionField(false))
			return nil
		}
	}
	if key == "tab" && e.objectTyping() {
		e.objectSpec()
		next := e.nextObjectField(e.obj.focus)
		if e.nativeUnitWindow() && e.fieldRow(next) <= e.fieldRow(e.obj.focus) {
			next = e.sectionField(true)
		}
		e.focusObjectField(next)
		return nil
	}
	if key == "tab" && e.prompt.kind == promptPlace {
		return nil
	}
	if key == "tab" && e.prompt.kind == promptRelief {
		// The next number field the window shows.
		e.reliefFocus((e.prompt.field + 1) % len(reliefNumbers))
		return nil
	}
	if key == "tab" {
		fields := e.promptFields()
		if len(fields) > 0 {
			if e.prompt.open() {
				e.prompt.field = (e.prompt.field + 1) % len(fields)
				e.prompt.path = fieldInput(fields[e.prompt.field])
				e.prompt.list, e.prompt.gridTop = nil, 0
			}
			e.message = ""
		}
		return nil
	}
	if !e.editable() {
		return nil
	}
	if key == "sack" {
		if !e.catalog {
			e.showRecords(3)
		}
		return nil
	}
	if key == "drop" || key == "goals" {
		e.scriptKey(key)
		return nil
	}
	if key == "delete" && e.deleteDropZone() {
		return nil
	}
	if key == "delete" && e.selectionShown() {
		return e.deleteSelection()
	}
	if i := e.selectedScenery(); key == "delete" && i >= 0 {
		e.leave(leaveDrag | leavePick)
		return e.deleteSelected(KindScenery, i)
	}
	if key == "field" && e.report.open && len(e.objectBack) == 0 && e.goalRecord(e.report.sel) >= 0 {
		e.openGoal(e.report.sel)
		return nil
	}
	if key == "field" && e.report.open && len(e.report.goals) == 0 && len(e.objectBack) == 0 {
		if f, ok := e.selectedFinding(); ok && f.Kind == "" && f.Rule != keyListRule && f.Text != "" {
			e.message = e.editorSearchText(f.Text)
			return nil
		}
	}
	kind, index := e.selectedRecord()
	if index < 0 || (key != "field" && !kind.Editable() && !(key == "delete" && kind.Fielded())) {
		if key == "clone" {
			e.message = e.plainWord("editor.record.clonefirst")
		} else {
			e.message = e.plainWord("editor.record.selectfirst")
		}
		return nil
	}
	e.leave(leaveDrag)
	switch key {
	case "clone":
		e.leave(leavePrompt)
		e.armPick(pickClone)
	case "delete":
		e.leave(leavePick)
		if kind == KindUnit && e.askDelete([]RecordRef{{kind, index}}, true) {
			return nil
		}
		if kind == KindPlayer && e.barWindow() != "players" {
			// Only the Players window deletes a player.
			return nil
		}
		if kind == KindPlayer && index > 0 {
			e.askPlayerDelete(index)
			return nil
		}
		return e.deleteSelected(kind, index)
	case "field":
		e.leave(leavePick | leavePrompt)
		if kind == KindPlayer {
			if e.barWindow() != "players" {
				e.openRecords(editorPlayersFilter)
			}
			e.typePlayerName(index)
			return nil
		}
		e.loadObject()
		if e.nativeUnitWindow() {
			e.objectHidden = false
			if e.unitSummaryOpen && e.unitWindowShown() {
				// The card has no field to edit: the view switch turns it to the profile's mode.
				e.switchView()
			}
			e.objectSpec()
			e.focusObjectField(e.nextObjectField(-1))
			return nil
		}
		fields := e.promptFields()
		if len(fields) == 0 {
			e.message = e.plainWord("editor.record.nofields")
			return nil
		}
		e.openPrompt(editorPrompt{kind: promptField, path: fieldInput(fields[0])})
	}
	return nil
}

// fieldInput is field f's value as its edit shows it; an inheriting value
// shows empty.
func fieldInput(f InspectionField) string {
	if f.Text {
		return f.TextValue
	}
	if f.Inherit && f.Value == f.Absent {
		return ""
	}
	return strconv.FormatInt(f.Value, 10)
}

// errStoredAsInherited refuses a typed 0 in a field whose record stores 0 as
// "inherit".
var errStoredAsInherited = errors.New("0 is stored as inherited")

// fieldNumber is the number text writes into field f: an empty inheriting
// field writes its Absent value.
func fieldNumber(f InspectionField, text string) (int64, error) {
	text = strings.TrimSpace(text)
	if f.Inherit && text == "" {
		return f.Absent, nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, err
	}
	if f.Inherit && f.Absent == 0 && n == 0 {
		return 0, errStoredAsInherited
	}
	return n, nil
}

// fieldNumberNote is the popup's reason a typed value of field f is refused.
func (e *MapEditor) fieldNumberNote(f InspectionField, err error) string {
	if errors.Is(err, errStoredAsInherited) {
		return fmt.Sprintf(e.plainWord("editor.unit.zero.error"), e.hostUTF8(f.Label))
	}
	return fmt.Sprintf("%s: %s", e.hostUTF8(f.Label), e.plainWord("editor.object.number"))
}

// fieldTitle is a field prompt's title, the field's name: for a record's
// field the plain view's word where the record's plain table names one,
// else the field's own label.
func (e *MapEditor) fieldTitle() string {
	fields := e.promptFields()
	if e.prompt.field >= len(fields) {
		return e.word("editor.prompt.field")
	}
	f := fields[e.prompt.field]
	if kind, _ := e.selectedRecord(); e.prompt.kind == promptField {
		if label, ok := e.plainLabel(kind, f.Key); ok {
			return label
		}
	}
	return f.Label
}

func (e *MapEditor) setField(text string) error {
	if e.prompt.kind == promptWorkspace {
		return e.setWorkspaceField(text)
	}
	fields := e.promptFields()
	if e.prompt.field >= len(fields) {
		e.leave(leavePrompt)
		return nil
	}
	field := fields[e.prompt.field]
	kind, index := e.selectedRecord()
	edit := fieldEdit{Kind: kind, Index: index, Value: InspectionFieldValue{Key: field.Key, Text: field.Text, TextValue: text}}
	if !field.Text {
		v, parseErr := fieldNumber(field, text)
		if errors.Is(parseErr, errStoredAsInherited) {
			e.message = e.fieldNumberNote(field, parseErr)
			return parseErr
		}
		if parseErr != nil {
			e.message = e.plainWord("editor.add.whole")
			return parseErr
		}
		if v == createChoice(ScriptMessageParameter) {
			if i := e.messageFieldOf(field.Key); i >= 0 {
				e.leave(leavePrompt)
				e.beginMessage(InspectionMessageOwner{Kind: kind, Index: index, Key: field.Key}, true)
				return nil
			}
		}
		edit.Value.TextValue, edit.Value.Value = "", v
	}
	if _, err := e.commandSetField(edit); err != nil {
		e.message = err.Error()
		return err
	}
	e.leave(leavePrompt)
	return nil
}

// messageFieldOf is the object popup's message field of key, -1 for none.
func (e *MapEditor) messageFieldOf(key string) int {
	e.loadObject()
	for i, f := range e.obj.fields {
		if f.Key == key && e.messageField(i) {
			return i
		}
	}
	return -1
}

// pickAt finishes an armed pick on the ground cell under p.
func (e *MapEditor) pickAt(p image.Point) {
	pick := e.pick
	e.leave(leavePick)
	if pick == pickGoal {
		e.goalAt(p)
		return
	}
	if pick == pickParamUnit || pick == pickParamArea {
		e.paramAt(pick, p)
		return
	}
	if pick == pickPaste {
		_ = e.pasteAt(p)
		return
	}
	x, y, ok := e.doc.Viewer.groundCellAt(float64(p.X), float64(p.Y))
	if !ok {
		e.message = e.plainWord("editor.record.clickcell")
		return
	}
	if pick == pickPlace {
		e.addPicked(p, image.Pt(x, y))
		return
	}
	if pick == pickDrop {
		e.dropAt(image.Pt(x, y))
		return
	}
	if pick == pickScriptCell {
		e.scriptCellPicked(image.Pt(x, y))
		return
	}
	if pick == pickMove {
		if kind, index := e.selectedRecord(); index >= 0 && kind.Editable() {
			cell := image.Pt(x, y)
			e.obj.move = &cell
		}
		return
	}
	kind, index := e.selectedRecord()
	if index < 0 || !kind.Editable() {
		e.message = e.plainWord("editor.record.clonefirst")
		return
	}
	ch, err := e.commandClone(recordAt{Ref: RecordRef{Kind: kind, Index: index}, Cell: image.Pt(x, y)})
	if err != nil {
		e.message = err.Error()
		return
	}
	if ch.doc == nil {
		return
	}
	e.selectNewest(kind)
}

// selectNewest selects the Add target, or the highest index of kind.
func (e *MapEditor) selectNewest(kind RecordKind, target ...RecordRef) {
	e.messagePage, e.dialog = 0, nil
	best := -1
	for i, r := range e.doc.Records {
		if len(target) > 0 && target[0].Kind == kind && r.Index != target[0].Index {
			continue
		}
		if r.Kind == kind && (best < 0 || r.Index > e.doc.Records[best].Index) {
			best = i
		}
	}
	e.selected = best
	if best >= 0 {
		visible := false
		for _, row := range e.rows() {
			visible = visible || row == best
		}
		if !visible {
			e.filter = 0
		}
		e.Select(best, false)
	}
}

// deleteSelected removes the selected record.
func (e *MapEditor) deleteSelected(kind RecordKind, index int) error {
	if _, err := e.commandDelete(RecordRef{Kind: kind, Index: index}); err != nil {
		e.message = err.Error()
		return err
	}
	e.selected = -1
	if kind == KindPlayer && e.filter == editorPlayersFilter {
		if rows := e.rows(); len(rows) > 0 {
			e.Select(rows[min(index, len(rows)-1)], false)
		}
	}
	return nil
}
