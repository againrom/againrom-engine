package ui

import (
	"cmp"
	"fmt"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
)

// leaveStep retains a close, map-open or mod-open continuation.
type leaveStep struct {
	open      bool
	source    string
	workspace bool
	afterMod  *string // startup only, empty for a mod alone
	closeMap  bool    // close the open map shown, the other open maps stay
	heights   *Relief // random heights to lay over the opened map
	tiles     bool    // redraw the opened map's tiles among their look-alikes
	fresh     bool    // a new map or mod whose next question is still to be asked
	list      bool    // show the list of maps
}

// The question's buttons, in order.
const (
	leaveSave = iota
	leaveGo
	leaveStay
)

// askLeave asks what to do with the unsaved changes before step runs.
// A step that leaves every open map asks about each one with unsaved
// changes of its own, one after another, showing the map it asks about.
func (e *MapEditor) askLeave(step leaveStep) {
	e.leaveQueue, e.leaveDeclined = nil, nil
	if !step.closeMap {
		e.queueLeave()
		if e.askNextLeave(step) {
			return
		}
	}
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptLeave, then: step})
}

// runLeave leaves the question and does the step it held: it closes the
// window or opens the map, without saving.
func (e *MapEditor) runLeave(step leaveStep) error {
	e.leave(leavePrompt)
	e.saveThen = nil
	if e.windowDraft() {
		// The answer drops the typed values with the map's other changes.
		if e.windowRules().scope != nil {
			e.dropObject()
		} else {
			e.leave(leaveObject)
		}
	}
	if step.closeMap {
		e.dropOpenMapAt(e.shownMap)
		return nil
	}
	if e.doc != nil && mapDirty(e.doc) {
		e.leaveDeclined = append(e.leaveDeclined, e.doc.Edits)
	}
	if e.askNextLeave(step) {
		return nil
	}
	if step.workspace {
		e.modDiscarding = true
		defer func() { e.modDiscarding = false }()
		return e.modAction("folder-open", step.source)
	}
	if step.open {
		return e.openStep(step)
	}
	e.exitAsked = true
	return ebiten.Termination
}

// discardLeave answers an open question that holds a map open as its open
// button does: the map opens and the unsaved changes are dropped.
func (e *MapEditor) discardLeave() error {
	if !e.prompt.open() || e.prompt.kind != promptLeave || !e.prompt.then.open {
		return nil
	}
	return e.runLeave(e.prompt.then)
}

// leaveSaveAs saves what the step leaves, the whole mod or the map, and runs
// the step once that is saved. A map the question was answered to leave unsaved
// is not saved with the mod.
func (e *MapEditor) leaveSaveAs() error {
	step := e.prompt.then
	e.leave(leavePrompt)
	e.saveThen = &step
	if _, ok := e.modSave(); ok && !step.closeMap {
		declined := e.leaveDeclined
		return e.saveFromDraft(func() error { return e.saveModWithout(declined) })
	}
	return e.keySaveAs("")
}

// leaveSaved runs the step a Save As carried, when it had one. Typed values
// the open window could not apply keep the map open.
func (e *MapEditor) leaveSaved(step *leaveStep) error {
	if step == nil || e.windowDraft() {
		return nil
	}
	return e.runLeave(*step)
}

// leaveSpec is the question as a popup description.
func (e *MapEditor) leaveSpec() popupSpec {
	title, proceed := e.word("editor.leave.title.close"), e.word("editor.leave.close")
	if e.prompt.then.open {
		title, proceed = e.word("editor.leave.title.open"), e.word("editor.leave.open")
	}
	if e.prompt.then.workspace {
		// The step is W's: it closes the mod (no folder to open) or opens another.
		title = e.word("editor.leave.title.openmod")
		if _, fresh := NewModGame(e.prompt.then.source); fresh {
			title, proceed = e.word("editor.mod.start.new"), e.word("editor.leave.close")
		}
		if e.prompt.then.source == "" {
			title, proceed = e.word("editor.leave.title.closemod"), e.word("editor.leave.close")
		}
	}
	if e.prompt.then.closeMap {
		title = e.word("editor.leave.title.map")
	}
	save := e.word("editor.leave.saveas")
	if _, ok := e.modSave(); ok && !e.prompt.then.closeMap || !e.editable() {
		save = e.word("editor.mod.save")
	}
	return e.questionSpec(question{title: title, notes: []string{fmt.Sprintf(e.word("editor.leave.text"), e.leaveSubject())},
		buttons: []string{save, proceed, e.word("editor.button.cancel")}})
}

// leaveSubject names what the question is about: the map shown, or the mod
// when no map is open.
func (e *MapEditor) leaveSubject() string {
	if e.doc != nil {
		return e.leaveName(e.doc.Source)
	}
	return cmp.Or(e.currentModStatus().ID, e.word("editor.addmod.head.mod"))
}

// leaveName is the map as the question names it: a file by its own name, a
// scenario or new map by its source.
func (e *MapEditor) leaveName(source string) string {
	if k := ParseMapSource(source).Kind; k != SourceScenario && k != SourceNew {
		source = filepath.Base(filepath.FromSlash(source))
	}
	return source
}
