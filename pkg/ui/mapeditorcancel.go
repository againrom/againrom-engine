package ui

func (e *MapEditor) rememberCancel() {
	if e.cancelRestore != nil {
		return
	}
	e.cancelRestore = e.cancelCheckpoint()
}

// keepCancel makes restore, the cancel point before a step, that of the
// question the step opened over document. The window of a save tells what is
// done: closing it takes nothing back.
func (e *MapEditor) keepCancel(restore func(), document *InspectionDocument) {
	if e.prompt.open() && e.prompt.kind != promptSaveResult && e.doc == document && restore != nil {
		e.cancelRestore = restore
	}
}

// cancelsBefore runs a step that opens a window and may then ask: a cancel of
// that question goes back to before the window.
func (e *MapEditor) cancelsBefore(step func() error) error {
	held := e.cancelRestore != nil
	e.rememberCancel()
	restore, document := e.cancelRestore, e.doc
	err := step()
	if e.keepCancel(restore, document); !held && !e.prompt.open() {
		e.cancelRestore = nil
	}
	return err
}

func (e *MapEditor) cancelCheckpoint() func() {
	mode, chrome := e.editorMode, e.editorChrome
	chrome.buttonPress = buttonPress{}
	mode.brush.endStroke()
	previousCancel, previousList := e.cancelRestore, e.listRestore
	var restoreCamera func()
	if e.doc != nil {
		view := e.doc.Viewer
		cam := *view.cam
		restoreCamera = func() {
			*view.cam = cam
			e.Layout(e.window.X, e.window.Y)
		}
	}
	selected, filter, focused, mapKept := e.selected, e.filter, e.focusedReference, e.mapKept
	message := e.message
	if chrome.model != nil {
		model := *chrome.model
		chrome.model = &model
	}
	chrome.obj.buf = append([]string(nil), chrome.obj.buf...)
	chrome.obj.pending = append([]InspectionFieldValue(nil), chrome.obj.pending...)
	if chrome.obj.choice != nil {
		choice := *chrome.obj.choice
		chrome.obj.choice = &choice
	}
	return func() {
		press := e.buttonPress
		chromeImage, passInk := e.chromeImage, e.passInk
		saved, note, noteFor := e.saveStatus, e.saveNote, e.saveNoteFor
		e.restoreMode(mode)
		e.editorChrome = chrome
		e.buttonPress = press
		e.chromeImage, e.passInk = chromeImage, passInk
		e.saveStatus, e.saveNote, e.saveNoteFor = saved, note, noteFor // a save is not taken back
		e.cancelRestore, e.listRestore = previousCancel, previousList
		e.selected, e.filter, e.focusedReference, e.mapKept = selected, filter, focused, mapKept
		e.message = message
		if restoreCamera != nil {
			restoreCamera()
		}
		e.scroll = editorScroll{}
		e.drag, e.dragEdge, e.dragCard, e.uiDown = popNone, 0, 0, press.latch.Holds()
		e.carry = nil
	}
}

func (e *MapEditor) rememberListCancel(kind string) {
	if e.listRestore != nil && e.listKind() == kind {
		return
	}
	e.listRestore = e.cancelCheckpoint()
}

func (e *MapEditor) listChildStands() bool {
	for _, id := range e.popupStack() {
		if id == popList {
			continue
		}
		if _, ok := e.movableSpec(id); ok {
			return true
		}
	}
	return false
}

func (e *MapEditor) cancelPopup(target ...editorPopupID) {
	if len(target) > 0 && target[0] == popPrompt && !e.prompt.open() {
		e.cancelRestore, e.saveThen = nil, nil
		e.message = ""
		return
	}
	if len(target) > 0 && target[0] == popList {
		child := e.listChildStands()
		e.closeList()
		if restore := e.listRestore; restore != nil {
			e.listRestore = nil
			if !child {
				restore()
			}
		}
		return
	}
	if e.cancelRestore != nil || e.prompt.open() || e.pathDialog.pending != nil {
		if restore := e.cancelRestore; restore != nil {
			e.cancelRestore = nil
			restore()
		} else {
			// A placing that has added copies keeps no checkpoint; one the
			// object brush began goes back to that brush.
			r, placing := e.addRunning()
			e.leave(leavePick | leavePrompt)
			e.message = ""
			if placing && r.brush && e.shownBrush().list != brushListObjects {
				e.objectBrush(false)
			}
		}
		e.saveThen = nil
		return
	}
	if e.closeDialogue() {
		return
	}
	if len(e.objectBack) == 0 && e.dropFreshTrigger() {
		return
	}
	e.obj.doc = nil
	e.loadObject()
	if len(e.objectBack) > 0 {
		e.returnObject()
		return
	}
	e.closeObject()
}
