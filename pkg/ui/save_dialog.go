package ui

import (
	"fmt"
	"image"
	"path/filepath"

	"againrom/pkg/namefold"
	"againrom/pkg/savename"
	"againrom/pkg/ui/widgetkit"
)

type saveControl int

const (
	saveDirectoryControl saveControl = iota
	saveOpenControl
	saveUpControl
	saveListControl
	saveNameControl
	saveWriteControl
	saveDeleteControl
	saveCancelControl
	// saveRenameControl is the character page's Rename plaque.
	saveRenameControl
)

func (a *App) SetSaveDialogSeams(seams SaveDialogSeams) {
	if a != nil && a.flow != nil {
		a.flow.saveDialogSeams = seams
	}
}

func saveListName(name string) string {
	return savename.Hide(name)
}

// A name with two format suffixes must still address the listed disk file.
func saveFieldName(name string) string {
	shown := saveListName(name)
	if ext := filepath.Ext(shown); savename.Is(shown) || namefold.HostEqual(ext, ".ags") {
		return name
	}
	return shown
}

// named reports whether the page has a name field.
func (v pageView) named() bool { return v.role().named || v.ui.renaming }

// nameField is the text the name field edits: the file name on a page that
// names files, else the label.
func (v pageView) nameField() *string {
	if v.page.browser {
		return &v.edit.request.Name
	}
	return &v.edit.request.Label
}

// editField is the text the keys edit now, or nil while they edit none.
func (v pageView) editField() *string {
	if !v.named() {
		return nil
	}
	if v.edit.focus == saveDirectoryControl && !v.page.DirectoryBox.Empty() {
		return &v.edit.request.Directory
	}
	if v.edit.focus == saveNameControl || !v.page.browser {
		return v.nameField()
	}
	return nil
}

func (v pageView) setFocus(c saveControl) {
	v.edit.focus = c
	v.edit.selectedText, v.edit.selFrom, v.edit.selTo = false, 0, 0
	if field := v.editField(); field != nil {
		v.edit.caret = len([]rune(*field))
	}
}

func (v pageView) controls() []saveControl {
	if v.confirming() && !v.page.Confirm.windowed() && v.page.confirmRows > 0 {
		if v.ui.confirm || v.ui.remove != nil {
			return []saveControl{saveCancelControl, saveDeleteControl}
		}
		return []saveControl{saveCancelControl, saveWriteControl}
	}
	if len(v.page.focusOrder) != 0 {
		return v.page.focusOrder
	}
	controls := []saveControl{saveNameControl, saveListControl, saveWriteControl, saveDeleteControl, saveCancelControl}
	if !v.page.rename.Rect.Empty() {
		controls = append(controls, saveRenameControl)
	}
	return controls
}

func (v pageView) moveFocus(delta int) {
	controls := v.controls()
	for i, c := range controls {
		if c == v.edit.focus {
			v.setFocus(controls[(i+delta+len(controls))%len(controls)])
			return
		}
	}
	v.setFocus(controls[0])
}

// pick fills the name field from the selected row.
func (v pageView) pick() {
	value := ""
	if e, _, ok := v.selected(); ok {
		value = e.Label
		if v.page.browser {
			value = saveFieldName(e.Name)
		}
	}
	*v.nameField() = value
	v.edit.selectedText, v.edit.selFrom, v.edit.selTo = v.page.browser, 0, 0
	v.edit.caret = len([]rune(value))
}

// typeText applies the frame's text keys to the edited field. The name's
// whole width plus 8 stays below its box's (SAV-1576).
func (v pageView) typeText(in appInput, width func(string) int) {
	keys := textInputKeys(in)
	keys.Shift = in.ShiftHeld
	v.applyText(keys, width)
}

// applyText runs keys on the edited field and keeps its caret and selection.
func (v pageView) applyText(keys TextInputKeys, width func(string) int) {
	field := v.editField()
	if field == nil {
		return
	}
	e := v.edit
	name := field == v.nameField()
	keys.Clamp = true
	rules := TextInputRules{Limit: v.page.NameLimit, Selection: TextDetachedSelection, SplitLineBreaks: true, LiteralArrows: true,
		PlainBackspace: name} // the generic edit's own (MENU-369, R2-ENGINE-5964)
	if box := v.page.NameBox; name && width != nil && !box.Empty() {
		rules.Fits = func(text string) bool {
			return width(text)+8 < box.Dx() && (!v.ui.renaming || v.clanFits(text))
		}
	}
	state := widgetkit.EditText(TextInputState{Text: *field, Caret: e.caret, SelectedAll: e.selectedText, Start: e.selFrom, End: e.selTo}, keys, rules)
	*field, e.caret, e.selectedText = state.Text, state.Caret, state.SelectedAll
	e.selFrom, e.selTo = state.Start, state.End
}

// editControl is the control of the edited field.
func (v pageView) editControl() saveControl {
	if v.editField() == &v.edit.request.Directory {
		return saveDirectoryControl
	}
	return saveNameControl
}

// fieldStart is the first shown character of e's edit field width wide with
// its caret at caret.
func (a *App) fieldStart(e *pageEdit, runes []rune, caret, width int, measure func(string) int) int {
	if e.textHeld {
		return min(e.heldStart, caret)
	}
	start := 0
	for start < caret && measure(string(runes[start:caret])) > width-16 {
		start++
	}
	return start
}

// pointText puts the edited field's caret before the character under p; with
// extend the selection grows to it (MENU-091, R2-ENGINE-5964).
func (a *App) pointText(v pageView, p image.Point, extend bool) {
	field, r := v.editField(), v.page.saveLayout().rect(int(v.editControl()))
	if field == nil || extend && !p.In(r) {
		return
	}
	runes := []rune(*field)
	measure := a.flow.fieldWidth(v.page)
	start := a.fieldStart(v.edit, runes, min(v.edit.caret, len(runes)), r.Dx(), measure)
	if !extend {
		v.edit.textHeld, v.edit.heldStart = true, start
	}
	at := start
	if p.X < r.Min.X+editTextX {
		at = 0
	}
	for at >= start && at < len(runes) && r.Min.X+editTextX+measure(string(runes[start:at+1])) <= p.X {
		at++
	}
	v.applyText(TextInputKeys{MoveTo: &at, Shift: extend}, nil)
}

// editText is the frame's text keys on the page: they edit the field and
// clear the refusal.
func (f *flow) editText(v pageView, in appInput) {
	if v.editField() == nil {
		return
	}
	v.encode = f.menuEncoder()
	v.typeText(in, f.fieldWidth(v.page))
	if (!v.page.browser || !in.SelectText) && (in.Backspace || in.Delete || in.Typed != "") {
		f.clearMessage()
	}
	if in.Backspace || in.Delete || in.Typed != "" {
		v.edit.listFocus = false
	}
}

func (v pageView) controlAt(p image.Point) (saveControl, bool) {
	layout := v.page.saveLayout()
	for _, c := range v.controls() {
		if layout.holds(int(c), p) {
			return c, true
		}
	}
	return 0, false
}

// rowAt is the list row under p.
func (a *App) rowAt(v pageView, p image.Point) (int, bool) {
	if v.list == nil {
		return 0, false
	}
	box := a.pageListBox(v)
	i, ok := box.RowAt(p)
	if !ok {
		return 0, false
	}
	if _, n := v.list.Visible(); i >= n && v.page.browser {
		return 0, false
	}
	if n, found := box.EntryAt(v.list, p); found {
		return n, true
	}
	return -1, true
}

func (v pageView) latchID(c saveControl, row int) int {
	ids := []int{3, 4, 5, 6, 7, 0, 1, 2, 8}
	if len(v.page.latchIDs) != 0 {
		ids = v.page.latchIDs
	}
	if c == saveListControl {
		return ids[c] + (row+1)<<8
	}
	return ids[c]
}

// controlState is a control's one disabled value. disabled refuses the
// control's action: its release acts on nothing. live is the control's look:
// a live control is drawn enabled and gives press feedback though it is
// disabled; a control that is not live is drawn disabled and takes no press.
type controlState struct{ disabled, live bool }

// looksDisabled reports whether the control is drawn disabled and takes no press.
func (s controlState) looksDisabled() bool { return s.disabled && !s.live }

// blockedRule is the state a page gives a control with nothing to act on.
type blockedRule uint8

const (
	blockedDisabled blockedRule = iota
	blockedLive
)

var blockedStates = [...]controlState{blockedDisabled: {disabled: true}, blockedLive: {disabled: true, live: true}}

// controlState is control c's state: free while it has something to act on,
// else the state the page's blocked rule gives it.
func (f *flow) controlState(v pageView, c saveControl) controlState {
	if !f.controlBlocked(v, c) {
		return controlState{}
	}
	return blockedStates[v.page.blocked]
}

// controlDisabled reports whether control c is drawn disabled and takes no press.
func (f *flow) controlDisabled(v pageView, c saveControl) bool {
	return f.controlState(v, c).looksDisabled()
}

// controlBlocked reports whether control c has nothing to act on: Write while
// the page needs a listed save and none is, or while its name field is empty;
// Delete while no save can be deleted or a question awaits its answer in the
// page's body; Rename while no character row is selected.
func (f *flow) controlBlocked(v pageView, c saveControl) bool {
	switch c {
	case saveWriteControl:
		if v.confirming() {
			return false
		}
		if can, set := v.role().side.gate(f, v); set {
			return !can
		}
		return v.page.OKNeedsSave && len(v.saves) == 0 || v.named() && !v.page.browser && *v.nameField() == ""
	case saveDeleteControl:
		if v.confirmingInPage() && v.page.confirmRows > 0 && v.ui.remove != nil {
			return false
		}
		return !f.canDeletePage(v) || v.confirmingInPage()
	case saveRenameControl:
		_, _, picked := v.selected()
		return !picked || f.pages.characterFiles.Rename == nil || v.confirmingInPage()
	}
	return false
}

func saveDialogError(action string) error {
	return fmt.Errorf("save dialog: %s is unavailable on this screen", action)
}
