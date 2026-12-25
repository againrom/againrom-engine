package ui

// draftAsk is what the question about typed values holds: the prompt that
// stood, empty for the record's window, and its message.
type draftAsk struct {
	held    editorPrompt
	message string
}

// closeWindow closes the foremost window as Esc and its cross do. Values typed
// in it and not applied are asked about first; the window's own Cancel button
// drops them.
func (e *MapEditor) closeWindow() {
	if e.prompt.kind == promptDraft {
		e.draftStay()
		return
	}
	asks := e.promptDraft()
	if !e.prompt.open() && e.windowRules().commitField == nil {
		asks = e.windowDraft()
	}
	if !asks {
		e.cancelPopup()
		return
	}
	e.prompt = editorPrompt{kind: promptDraft, draft: &draftAsk{held: e.prompt, message: e.message}}
	e.message, e.input = "", editorInputState{}
	e.popupOpened(popPrompt)
}

// draftSpec is the question.
func (e *MapEditor) draftSpec() popupSpec {
	return e.questionSpec(question{title: e.word("editor.draft.title"), notes: []string{e.word("editor.draft.text")},
		buttons: []string{e.word("editor.button.apply"), e.word("editor.draft.drop"), e.word("editor.button.cancel")}})
}

// draftStay returns to the window with what is typed in it.
func (e *MapEditor) draftStay() {
	d := e.prompt.draft
	e.prompt, e.message, e.input = d.held, d.message, editorInputState{}
	e.popupOpened(popPrompt)
}

// draftDrop closes the window without what is typed in it.
func (e *MapEditor) draftDrop() {
	e.draftStay()
	e.cancelPopup()
}

// draftApply applies what is typed and closes the window; a window that
// refuses a value stays with its reason.
func (e *MapEditor) draftApply() error {
	e.draftStay()
	if e.prompt.open() {
		return e.Key("enter")
	}
	if e.applyWindowDraft() == nil && !e.prompt.open() {
		e.cancelPopup()
	}
	return nil
}

// dropFreshTrigger takes out the trigger the one-click add made while nothing
// was ever applied to it, and reports whether it did: a window closed over an
// empty new trigger leaves none behind.
func (e *MapEditor) dropFreshTrigger() bool {
	v, ok := e.scriptPopup()
	if !ok || v.trigger == nil || e.fresh.doc == nil || e.fresh.doc != e.doc || e.fresh.index != v.index {
		return false
	}
	h, sided := Seam[InspectionStepSide](e.modEdits())
	e.fresh = freshTrigger{}
	e.closeObject()
	var err error
	if sided && !h.StepOnMap(false) {
		_, err = e.commandDelete(RecordRef{Kind: KindTrigger, Index: v.index})
	} else {
		_, err = e.commandHistory(false)
	}
	if err != nil {
		e.message = err.Error()
	}
	e.selected = -1
	return true
}
