package ui

import (
	"image"
	"image/color"
	"path/filepath"

	"againrom/pkg/render/text"
)

type LoadWindowWords struct{ Title, Subtitle, OK, Delete, Cancel, Confirm string }

type SaveRowChanged string

func (e SaveRowChanged) Error() string { return string(e) }

func defaultLoadWindowWords() LoadWindowWords {
	return LoadWindowWords{"Load Saved Game", "Load the Game", "OK", "Delete", "Cancel", "Delete selected saved game?"}
}

// loadWindow is one open page's pointer and confirmation state.
type loadWindow struct {
	// session shows the character list again with the running multiplayer
	// session's character row selected and a message on its line; nil while
	// the map screen runs no session's map.
	session       func(message string)
	quick         QuickSaveControls
	words         LoadWindowWords
	press         buttonLatch
	bar           scrollBarInput
	confirm       bool
	canDelete     func(string) bool
	prepareDelete func(string) (func() error, error)
	remove        func() error
	// rowPressed is set by a single press on a save row. A double click
	// loads only after one; focus loss, a key or wheel step, a scroll bar
	// gesture, a press off the rows, a load and a closed list clear it.
	rowPressed bool
	// besidePressed is a held press on no control of a HeldPick page.
	besidePressed bool
	// doubled: a double click's second press; its release loads.
	doubled   bool
	doubleRow int
	// place is where the open page last saw the pointer: only a move gives a
	// control the focus (pointFocus).
	place pointerPlace
	// completed counts the loads that replaced the session, so presentation can
	// tell a fresh load from an unchanged screen. It is never reset.
	completed uint32
	// mismatch is the open notice window: a refusal over the mods, or why a
	// character was not stored whole. It owns the page's input until it
	// closes; closed, when set, then goes on, to a completed load's town say.
	mismatch *dialogRun
	closed   func()
	// refusal is the log text of the last load's refusal, empty for a load
	// that opened, for a run that draws no window.
	refusal string
	// question is the delete or overwrite question of a page that asks in a
	// window; it owns the page's input until its answer.
	question dialogRun
	// connect is the multiplayer connection box over the character page; it
	// owns the page's input while open.
	connect connection
	// renaming: the character list's Rename field stands over the selected
	// row and owns the page's input.
	renaming bool
	// choice is the Select map to play page's chat, players list and network game.
	choice mapChoiceState
	// sheet is the character page's selected character as last read.
	sheet characterSheetCache
	// role is the list page's open role; nil is the Load page (openRole).
	role *listRole
	// edit is the edit state of a page the flow holds; the save page keeps
	// its own beside its list.
	edit pageEdit
}

func (w *loadWindow) resetPointer() {
	w.press.Clear()
	w.bar.reset()
	w.choice.chatBar.reset()
	w.choice.playersBar.reset()
	w.rowPressed, w.besidePressed = false, false
	w.doubled = false
}

func (a *App) SetLoadWindowWords(w LoadWindowWords) { a.flow.loadUI.words = w }
func (a *App) SetSaveDelete(can func(string) bool, prepare func(string) (func() error, error)) {
	a.flow.loadUI.canDelete, a.flow.loadUI.prepareDelete = can, prepare
}

const loadVisibleRows = 10

var (
	loadPanel        = image.Rect(76, 60, 556, 412)
	loadListArg      = image.Rect(116, 152, 497, 342)
	loadMessageBox   = image.Rect(116, 346, 516, 366)
	loadSelectedText = color.RGBA{218, 183, 71, 255}
	loadDisabledText = color.RGBA{112, 122, 115, 255}
)

// The three page buttons, as button latch ids.
const (
	loadOKButton = iota
	loadDeleteButton
	loadCancelButton
)

var pageButtonControls = [...]saveControl{
	loadOKButton:     saveWriteControl,
	loadDeleteButton: saveDeleteControl,
	loadCancelButton: saveCancelControl,
}

func loadButtonRect(i int) image.Rectangle { return firstLoadPage(LoadWindowWords{}).layout().rect(i) }

// pageListBox is a page's shared list.
func (a *App) pageListBox(v pageView) listBox { return v.page.listBox(a.flow.menuFont) }

func (p SavePage) listBox(font *text.Font) listBox {
	box := newListBox(p.List, p.Rows, font)
	if p.rowPitch > 0 {
		box = listAtPitch(p.List, p.Rows, p.rowPitch)
	}
	box.Look = p.rowLook
	box.Columns, box.ColumnsFromRow = p.Columns, p.columnsFromRow
	box.Ruled, box.Framed, box.BarGap = p.Ruled, p.Framed, p.BarGap
	box.Dark = p.Ruled
	return box
}

// loadListBox is the Load window's shared list.
func (a *App) loadListBox() listBox { return a.pageListBox(a.flow.loadView()) }

// buttonAt is the page button under p.
func (v pageView) buttonAt(p image.Point) (int, bool) {
	layout := v.page.layout()
	for i := range v.page.Buttons {
		if layout.holds(i, p) {
			return i, true
		}
	}
	return 0, false
}

// pageButtonDisabled reports whether page button i is disabled: the controls
// the buttons stand for, in order Ok, Delete and Cancel.
func (f *flow) pageButtonDisabled(v pageView, i int) bool {
	return i >= 0 && i < len(pageButtonControls) && f.controlDisabled(v, pageButtonControls[i])
}

// canDeletePage reports whether the selected row is a save the page may
// delete.
func (f *flow) canDeletePage(v pageView) bool {
	entry, _, ok := v.selected()
	return ok && f.pageCanDelete(v, entry)
}

func (f *flow) pageCanDelete(v pageView, e SaveEntry) bool {
	can, prepare := f.deleteSeams(v)
	return can != nil && prepare != nil && can(e.Name)
}

func (f *flow) pagePrepareDelete(v pageView, e SaveEntry) (func() error, error) {
	_, prepare := f.deleteSeams(v)
	return prepare(e.Name)
}

// deleteSeams are the open role's delete seams; a role without them deletes
// no row.
func (f *flow) deleteSeams(v pageView) (func(string) bool, func(string) (func() error, error)) {
	if deletes := v.role().deletes; deletes != nil {
		return deletes(f)
	}
	return nil, nil
}

// acceptPage is Ok: the role's accept on the selection, or the deletion or
// write once confirmed.
func (a *App) acceptPage(v pageView) {
	v.ui.resetPointer()
	a.activateControl(v, saveWriteControl)
}

// enterPage is Enter: Delete, Cancel or Rename while it has the focus, else Ok.
func (a *App) enterPage(v pageView) {
	switch c := v.edit.focus; {
	case v.confirming() || c != saveDeleteControl && c != saveCancelControl && c != saveRenameControl:
		a.acceptPage(v)
	case !a.flow.controlState(v, c).disabled:
		v.ui.resetPointer()
		a.activateControl(v, c)
	}
}

// submitPage is Ok with nothing awaiting an answer: the role's accept.
func (a *App) submitPage(v pageView) {
	role := v.role()
	if role.chooses {
		a.flow.chooseLoad()
		a.syncViewerLayout()
		return
	}
	if role.accept != nil {
		role.accept(a.flow)
	}
}

// activateControl runs control c of the open page: with a question awaiting
// its answer, Cancel leaves it and Ok or Delete answers it; otherwise each
// control does its own part.
func (a *App) activateControl(v pageView, c saveControl) {
	f := a.flow
	e := v.edit
	if v.confirming() {
		deleting := v.ui.confirm || v.ui.remove != nil
		switch c {
		case saveCancelControl:
			f.cancelPage(v)
		case saveWriteControl:
			if deleting {
				f.commitDelete(v)
			} else {
				a.submitPage(v)
			}
		case saveDeleteControl:
			if deleting {
				f.commitDelete(v)
			}
		}
		return
	}
	switch c {
	case saveDirectoryControl, saveOpenControl, saveUpControl:
		if c == saveUpControl {
			e.request.Directory = filepath.Dir(e.request.Directory)
		}
		f.refreshPage(v)
		if nv, ok := f.openPage(); ok {
			nv.setFocus(saveListControl)
		}
	case saveListControl:
		v.page.rules().chosen(a, v)
	case saveDeleteControl:
		f.confirmDeletePage(v)
	case saveRenameControl:
		f.renameSelected(v)
	case saveNameControl, saveWriteControl:
		a.submitPage(v)
	case saveCancelControl:
		f.cancelPage(v)
	}
}

// openRow opens the selected directory, or puts the selected file in the name
// field.
func (a *App) openRow(v pageView) {
	f, e := a.flow, v.edit
	if v.list == nil {
		return
	}
	i, ok := v.list.Choose()
	if !ok {
		return
	}
	if i < len(e.directory.Directories) {
		e.request.Directory = filepath.Join(e.directory.Path, e.directory.Directories[i])
		f.refreshPage(v)
		return
	}
	v.setFocus(saveNameControl)
	v.pick()
	f.clearMessage()
}

// refreshPage lists the open page's rows again.
func (f *flow) refreshPage(v pageView) { f.openListPage(f.loadBack, v.role()) }

// confirmDeletePage is Delete on the selected row: its deletion is prepared
// and asked for.
func (f *flow) confirmDeletePage(v pageView) {
	entry, _, ok := v.selected()
	if !ok || !f.pageCanDelete(v, entry) {
		return
	}
	remove, err := f.pagePrepareDelete(v, entry)
	if err != nil {
		f.finishDelete(v, err)
		return
	}
	v.ui.remove, v.ui.confirm = remove, true
	v.edit.removePath = filepath.Join(v.edit.directory.Path, entry.Name)
	v.edit.confirmTop = 0
	v.setFocus(saveCancelControl)
	if c := v.page.Confirm; c.windowed() {
		v.ui.question = c.question(f.menuDisplayText(entry.Label))
	}
	f.clearMessage()
}

// commitDelete removes the confirmed row, lists the page again and picks the
// row the page's rules name.
func (f *flow) commitDelete(v pageView) {
	rules := v.page.rules()
	if rules.deletable != nil && !rules.deletable(f, v) {
		v.dropQuestion()
		return
	}
	if v.ui.remove == nil {
		return
	}
	f.finishDelete(v, v.ui.remove())
}

func (f *flow) finishDelete(v pageView, err error) {
	if _, changed := err.(SaveRowChanged); err != nil && !changed {
		if v.ui.remove != nil {
			v.dropQuestion()
			v.setFocus(saveListControl)
		}
		f.sayEngine(err.Error())
		return
	}
	i := v.list.Selection()
	entry, _, _ := v.selected()
	v.setFocus(saveListControl)
	v.takeFocus(saveListControl)
	v.edit.request.Directory = v.edit.directory.Path
	f.refreshPage(v)
	nv, _ := f.openPage()
	if err != nil {
		for j, row := range nv.saves {
			if row.Name == entry.Name {
				i = nv.first() + j
				break
			}
		}
		f.sayEngine(err.Error())
	}
	nv.page.rules().reselect(nv, i)
}

// dropQuestion forgets the write or deletion that awaits its answer.
func (v pageView) dropQuestion() {
	v.edit.prepared, v.ui.remove, v.ui.confirm, v.edit.removePath = nil, nil, false, ""
}

// stepPageQuestion drives the open question: its first answer deletes or
// writes as Ok does, any other leaves it with the row still chosen. Without a
// font the window has no layout and no buttons, and the keys answer it.
func (a *App) stepPageQuestion(v pageView, in appInput) {
	w := &v.ui.question
	var l dialogLayout
	if font := a.flow.menuFont; font != nil {
		l = w.layout(font, v.page.Panel)
	}
	p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY)
	answer, done := a.stepDialog(w, in, p, ok, l, 0)
	switch {
	case !done:
	case answer == 0:
		a.acceptPage(v)
	default:
		a.flow.cancelPage(v)
	}
}

// cancelPage is Cancel: it leaves a question or the Rename field, else
// closes the page.
func (f *flow) cancelPage(v pageView) {
	if v.ui.renaming {
		f.endRename(v)
		return
	}
	if v.confirming() {
		focus := saveNameControl
		if v.ui.confirm || v.ui.remove != nil {
			focus = saveListControl
		}
		v.dropQuestion()
		v.setFocus(focus)
		f.clearMessage()
		return
	}
	exit := f.failureLoad()
	f.closeLoad()
	if exit {
		f.takeNoticeAction(NoticeExitMain)
	}
}

// failureLoad reports a load page opened from the failure panel. Leaving it
// without a chosen save is Exit to Main Menu (MISSION-DEFEAT-059, MISSION-067).
func (f *flow) failureLoad() bool {
	if f.loadBack != ScreenMap || f.viewer == nil || f.advance == nil {
		return false
	}
	_, kind, open := f.viewer.NoticeState()
	return open && kind == NoticeFailure
}

// stepPage drives one frame of the open page: the question or window that
// owns the input, the keys, the scroll bar, the pointer on the list and the
// controls, and Ok, Delete and Cancel.
func (a *App) stepPage(v pageView, in appInput) {
	f := a.flow
	l := v.list
	e := v.edit
	rules := v.page.rules()
	if v.ui.mismatch != nil {
		a.stepModMismatch(v, in)
		return
	}
	if v.ui.connect.open() {
		a.stepConnection(v, in)
		return
	}
	if v.ui.renaming {
		a.stepRename(v, in)
		return
	}
	if v.asking() {
		a.stepPageQuestion(v, in)
		return
	}
	role := v.role()
	if role.side.polls() {
		if role.side.pollOnce(f) {
			a.syncViewerLayout()
			return
		}
		defer func() {
			if f.screen == role.shownOn && f.loadUI.openRole() == role && role.side.pollOnce(f) {
				a.syncViewerLayout()
			}
		}()
	}
	if in.Unfocused || l == nil {
		v.ui.resetPointer()
		e.textHeld = false
		return
	}
	if in.Delete || in.Backspace || in.Typed != "" {
		v.ui.rowPressed, v.ui.doubled = false, false
	} else if in.PrimaryPressed {
		v.ui.doubled = false
	}
	p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY)
	if role.side.takes(a, v, in, p, ok) {
		return
	}
	if by := windowWalk(in); by != 0 && !role.noTab {
		a.walkPage(v, by)
		return
	}
	before, pressed := l.Selection(), false
	defer func() {
		now, ok := f.openPage()
		if !ok || !role.named || rules.moved == nil || f.screen != role.shownOn {
			return
		}
		// A press on the chosen save gives its title back too: Ok looks for the
		// title first (MENU-602, R2-ENGINE-5961). The Empty Slot has none, and
		// the typed one stays (DIV-7451).
		_, _, save := now.selected()
		if now.list.Selection() != before || pressed && save {
			rules.moved(now)
		}
	}()
	a.pointFocus(v, p, ok, in)
	if in.Enter && rules.enter != nil {
		rules.enter(a, v)
		return
	}
	if v.confirming() {
		if rows := v.page.confirmRows; rows != 0 {
			e.confirmTop = textTop(confirmList, in, e.confirmTop, rows, max(0, len(a.confirmationLines(v))-rows))
		}
	} else {
		if in.Delete && v.editField() == nil && f.canDeletePage(v) {
			f.confirmDeletePage(v)
			return
		}
		f.editText(v, in)
		keyed := in
		if v.named() { // Home and End are the name line's (MENU-602)
			keyed.Home, keyed.End = false, false
		}
		if pageListKeyed(keyed) {
			v.ui.rowPressed, v.ui.doubled = false, false
			v.takeFocus(saveListControl)
		}
		if v.hasKeys(saveListControl) {
			if role.side.moves(f) {
				stepPageListKeys(l, in, v.page.wheel, !role.named)
			}
		} else if wheeled(in) {
			if p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY); ok && v.page.saveLayout().holds(int(saveListControl), p) {
				l.Move(v.page.hoverWheel.WheelStep(in))
			}
		}
	}
	if in.Enter {
		a.activateControl(v, e.focus)
		return
	}
	if !v.confirming() {
		if a.stepPageBar(v, l, p, ok, in, func() { v.setFocus(saveListControl) }) {
			return
		}
	}
	e.textHeld = e.textHeld && in.Viewer.PrimaryDown && !in.PrimaryPressed
	if e.textHeld && ok {
		a.pointText(v, p, true)
	}
	if v.page.plaques != nil {
		forgetOffPanel(&v.ui.press, p, ok, func(id int) bool {
			return id < 1<<8 // a row or an arrow is above it (latchID)
		}, v.page.plaques.Layout.Detail.Nav.Rect.Rectangle())
	}
	if !in.PrimaryPressed && !in.PrimaryReleased {
		v.ui.besidePressed = v.ui.besidePressed && in.Viewer.PrimaryDown
		if (v.ui.rowPressed || v.ui.besidePressed) && in.Viewer.PrimaryDown && ok && !v.confirming() && role.side.moves(f) {
			// The choice follows the held pointer (R2-ENGINE-5961).
			if row, on := a.rowAt(v, p); on {
				l.Select(row)
			}
		}
		return
	}
	if in.PrimaryReleased && v.ui.doubled {
		if !v.confirming() && l.Selection() == v.ui.doubleRow {
			a.acceptPage(v)
		} else {
			v.ui.resetPointer()
		}
		return
	}
	if !ok {
		v.ui.press.Clear()
		v.ui.rowPressed = false
		return
	}
	if in.PrimaryPressed && !v.confirming() && role.side.moves(f) && v.pressArrow(p) {
		return
	}
	c, hit := v.controlAt(p)
	box := a.pageListBox(v)
	if !v.confirming() && !hit && (p.In(box.Rect) || p.In(box.Bar())) {
		c, hit = saveListControl, true
	}
	row, rowOK := 0, hit && c != saveListControl
	if hit && c == saveListControl {
		row, rowOK = a.rowAt(v, p)
	}
	if in.PrimaryPressed {
		v.ui.besidePressed = v.page.HeldPick && !hit
		if !v.confirming() {
			if hit && !f.controlState(v, c).disabled {
				v.takeFocus(c)
			}
			if p.In(box.Rect) || p.In(box.Bar()) {
				v.takeFocus(saveListControl)
			}
		}
		if hit {
			v.setFocus(c)
		}
		if hit && !v.confirming() && v.editField() != nil && c == v.editControl() {
			a.pointText(v, p, false)
		}
		_, onRow := box.RowAt(p)
		took := rowOK && c != saveListControl && in.buttonPress() && f.controlState(v, c).takesPress()
		if !v.confirming() && hit && c == saveListControl && role.side.moves(f) {
			second := false
			if took, second = rules.pick(v.ui, l, onRow, rowOK, row, in.PrimaryDouble && !role.pressOnly); second {
				return
			}
			pressed = rowOK
		} else {
			v.ui.rowPressed = false
		}
		v.ui.press.Press(v.latchID(c, row), took)
		if took {
			a.pageWindow(v).ask(int(c))
		}
	}
	if in.PrimaryReleased {
		_, activate := v.ui.press.Release(v.latchID(c, row), rowOK)
		if activate && c != saveDirectoryControl && c != saveNameControl {
			v.page.released(a, c)
			if !f.controlState(v, c).disabled {
				a.activateControl(v, c)
			}
		}
	}
}

// pageListKeyed reports a key or wheel step on the list.
func pageListKeyed(in appInput) bool {
	return in.Up || in.Down || in.PageUp || in.PageDown || in.Home || in.End || wheeled(in)
}

// stepPageListKeys moves the list; home lets Home and End pick its ends.
func stepPageListKeys(l *Picker, in appInput, rule scrollSpec, home bool) {
	listKey(l, in.Up, in.Down, in.PageUp, in.PageDown)
	switch {
	case home && in.Home:
		l.Select(0)
	case home && in.End:
		l.Select(len(l.Rows()) - 1)
	case rule.WheelStep(in) != 0:
		l.Move(rule.WheelStep(in))
	}
}

// stepPageBar runs the scroll bar and reports whether it took the input.
func (a *App) stepPageBar(v pageView, l *Picker, p image.Point, ok bool, in appInput, onRequest func()) bool {
	owner := listOwner(a.pageListBox(v), l)
	owner.Before = func() {
		if onRequest != nil {
			onRequest()
		}
		v.ui.rowPressed = false
	}
	if v.ui.bar.drive(&owner, p, ok, in) != barNone {
		return true
	}
	if v.ui.bar.active() {
		v.ui.rowPressed = false
		return true
	}
	return false
}

// pressRow is a press on the rows of a list whose double click accepts; second
// is a double click's second press.
func (w *loadWindow) pressRow(l *Picker, onRow, rowOK bool, row int, double bool) (took, second bool) {
	if onRow && double && w.rowPressed {
		w.rowPressed, w.doubled = false, true
		w.doubleRow = l.Selection()
		return false, true
	}
	w.rowPressed = rowOK
	if rowOK {
		l.Select(row)
	}
	return false, false
}
