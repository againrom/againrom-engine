package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"slices"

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

// nameField is the text the name field edits.
func (v pageView) nameField() *string { return v.page.rules().field(v.edit) }

// lacksName reports a page that needs a name while its field is empty.
func (v pageView) lacksName() bool { return v.page.rules().needsName && *v.nameField() == "" }

// editField is the text the keys edit now, or nil while they edit none.
func (v pageView) editField() *string {
	if !v.named() {
		return nil
	}
	if v.edit.focus == saveDirectoryControl && !v.page.DirectoryBox.Empty() {
		return &v.edit.request.Directory
	}
	if v.hasKeys(saveNameControl) {
		return v.nameField()
	}
	return nil
}

// hasKeys reports whether control c hears the keys: always where the page's
// focus order leaves it out, else while it has the focus.
func (v pageView) hasKeys(c saveControl) bool {
	return v.edit.focus == c || !slices.Contains(v.page.focusOrder, c)
}

// setFocus gives control c the focus where the page's focus order holds it.
func (v pageView) setFocus(c saveControl) {
	if slices.Contains(v.page.focusOrder, c) {
		v.focusOn(c)
	}
}

func (v pageView) focusOn(c saveControl) {
	v.edit.focus = c
	v.edit.selectedText, v.edit.selFrom, v.edit.selTo = false, 0, 0
	if field := v.editField(); field != nil {
		v.edit.caret = len([]rune(*field))
	}
}

// takeFocus gives control c the focus of a page without a focus order, where
// typed text reaches the name field from every control and Enter runs a
// focused button (enterPage). The list is lit only while it has the focus.
func (v pageView) takeFocus(c saveControl) {
	free := len(v.page.focusOrder) == 0
	if free {
		v.edit.focus = c
	}
	if free || c == saveListControl || c == saveNameControl {
		v.edit.listFocus = c == saveListControl
	}
}

// pointFocus gives the focus to the enabled list, field or button the pointer
// moved over, on a page without a focus order. Leaving one changes nothing,
// and a scroll bar never takes it (R2-ENGINE-5966, MENU-588).
func (a *App) pointFocus(v pageView, p image.Point, ok bool, in appInput) {
	moved := v.ui.place.moved(in, p) && ok
	if !moved || in.Viewer.PrimaryDown || len(v.page.focusOrder) != 0 || v.confirming() {
		return
	}
	box := a.pageListBox(v)
	c, hit := v.controlAt(p)
	if !hit || c == saveListControl {
		c, hit = saveListControl, p.In(box.Rect) && v.role().side.moves(a.flow)
	}
	if hit && !p.In(box.Bar()) && !a.flow.controlState(v, c).disabled {
		v.takeFocus(c)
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

// pageWindow is the open page's controls. A page without a name box has no name
// to reach, and a list that moves for nobody is passed over. The list and the
// two lines are fields: a press on them is silent.
func (a *App) pageWindow(v pageView) windowSpec {
	free := len(v.page.focusOrder) == 0
	s := windowSpec{Sound: func(id int) { v.page.pressed(a, saveControl(id)) }}
	for _, c := range v.controls() {
		off := a.flow.controlState(v, c).disabled ||
			free && c == saveNameControl && v.page.NameBox.Empty() ||
			c == saveListControl && !v.role().side.moves(a.flow)
		s.Controls = append(s.Controls, controlSpec{ID: int(c), Disabled: off,
			Field: c == saveListControl || c == saveNameControl || c == saveDirectoryControl})
	}
	return s
}

// walkPage moves the focus of the open page by Tab.
func (a *App) walkPage(v pageView, by int) {
	c := saveControl(a.pageWindow(v).walk(int(v.edit.focus), by))
	if len(v.page.focusOrder) == 0 {
		v.takeFocus(c)
		return
	}
	v.setFocus(c)
}

// pick fills the name field from the selected row.
func (v pageView) pick() {
	e, _, _ := v.selected()
	value, selected := v.page.rules().fill(e)
	*v.nameField() = value
	v.edit.selectedText, v.edit.selFrom, v.edit.selTo = selected, 0, 0
	v.edit.caret = len([]rune(value))
}

// typeText applies the frame's text keys to the edited field. The name's
// whole width plus 8 stays below its box's (SAV-1576).
func (v pageView) typeText(in appInput, width func(string) int) {
	keys := textInputKeys(in)
	keys.Shift = in.ShiftHeld
	if v.editField() == v.nameField() {
		keys.Typed = typedWithout(keys.Typed, v.page.RefusedText)
	}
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

// letterAt is the caret place a pointer at x of an edit line gives, start
// being the first letter shown: before the letter under it (MENU-583).
func letterAt(runes []rune, start, x int, measure func(string) int) int {
	if x < editTextX {
		return 0
	}
	at := start
	for at < len(runes) && editTextX+measure(string(runes[start:at+1])) <= x {
		at++
	}
	return at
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
	at := letterAt(runes, start, p.X-r.Min.X, measure)
	keys := TextInputKeys{MoveTo: &at}
	if extend {
		keys = TextInputKeys{StretchTo: &at}
	}
	v.applyText(keys, nil)
}

// editText is the frame's text keys on the page: they edit the field and
// clear the refusal.
func (f *flow) editText(v pageView, in appInput) {
	if v.editField() == nil {
		return
	}
	v.encode = f.menuEncoder()
	v.typeText(in, f.fieldWidth(v.page))
	if in.Backspace || in.Delete || in.Typed != "" {
		if keeps := v.page.rules().keepsLine; keeps == nil || !keeps(in) {
			f.clearMessage()
		}
		v.takeFocus(saveNameControl)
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

// rowInView reports whether pt lies in the row view; an empty view
// holds every point.
func (p SavePage) rowInView(pt image.Point) bool {
	return p.View.Empty() || pt.In(p.View)
}

// rowAt is the list row under p, none outside the page's row view. A list
// with its own look takes no press below its last entry (R2-ENGINE-6058).
func (a *App) rowAt(v pageView, p image.Point) (int, bool) {
	if v.list == nil || !v.page.rowInView(p) {
		return 0, false
	}
	box := a.pageListBox(v)
	i, ok := box.RowAt(p)
	if !ok {
		return 0, false
	}
	if _, n := v.list.Visible(); i >= n && (box.Look != nil || !v.page.rules().blankRows) {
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
// control's action: its release acts on nothing. live draws a disabled control
// enabled, and pressed lets it take the press and give its feedback.
type controlState struct{ disabled, live, pressed bool }

// looksDisabled reports whether the control is drawn disabled.
func (s controlState) looksDisabled() bool { return s.disabled && !s.live }

// takesPress reports whether the control takes a press.
func (s controlState) takesPress() bool { return !s.disabled || s.pressed }

// blockedRule is the state a page gives a control with nothing to act on.
type blockedRule uint8

const (
	blockedDisabled blockedRule = iota
	blockedLive
	blockedPressed
)

var blockedStates = [...]controlState{blockedDisabled: {disabled: true}, blockedLive: {disabled: true, live: true, pressed: true},
	blockedPressed: {disabled: true, pressed: true}}

// controlState is control c's state: free while it has something to act on,
// else the state the page's blocked rule gives it.
func (f *flow) controlState(v pageView, c saveControl) controlState {
	if !f.controlBlocked(v, c) {
		return controlState{}
	}
	return blockedStates[v.page.blocked]
}

// controlDisabled reports whether control c is drawn disabled.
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
		return v.page.OKNeedsSave && len(v.saves) == 0 || v.named() && v.lacksName()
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
