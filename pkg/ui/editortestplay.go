package ui

import (
	"fmt"
	"strings"
)

// InspectionTestPlay is implemented by edits whose host can play the map in
// the game. TestPlay writes the map as it now stands, unsaved edits included,
// where the game reads it and starts the game; it answers the line the window
// shows. A *ReportRefusal error means the report holds an error and nothing
// was written or started.
type InspectionTestPlay interface {
	TestPlay() (string, error)
}

// InspectionTestPlayGate is implemented by edits whose host can refuse every
// test play of the open map before it looks at the map; the answer is the
// refusal, nil when test play is open to the map.
type InspectionTestPlayGate interface {
	TestPlayRefusal() error
}

// applyUnitDraft writes the unit window's draft as Apply does.
func (e *MapEditor) applyUnitDraft() {
	if e.unitWindowShown() && e.objectDirty() {
		e.applyObject()
	}
}

// promptDraft reports a text typed in the prompt of a page, a map property or
// a field that Enter has not written. The name of a page only chooses one.
func (e *MapEditor) promptDraft() bool {
	if !e.prompt.edits() || e.doc == nil {
		return false
	}
	fields := e.promptFields()
	if e.prompt.field >= len(fields) {
		return false
	}
	f := fields[e.prompt.field]
	return !(e.prompt.scope == "pages" && f.Key == "page") && e.prompt.path != fieldInput(f)
}

// windowDraft reports that the open window or prompt holds typed values it
// has not applied: they are in no map and in no mod yet. A path typed in the
// mod window is a question, not an edit.
func (e *MapEditor) windowDraft() bool {
	return e.hasWindowDraft(false)
}

func (e *MapEditor) toolDraft() bool {
	return e.hasWindowDraft(true)
}

func (e *MapEditor) hasWindowDraft(includePath bool) bool {
	if e.promptDraft() {
		return true
	}
	o := &e.obj
	if e.doc == nil && e.windowRules().commitField == nil || e.objectHidden || o.doc != e.doc || o.record != e.objectRecord() {
		return false
	}
	if e.windowRules().commitField != nil {
		f, ok := e.modFocusField()
		return ok && !e.modApplying && !f.Action && !f.ReadOnly && (includePath || modPathRows[f.Key] == nil) && o.buf[o.focus] != fieldInput(f)
	}
	return e.objectDirty()
}

// applyWindowDraft applies what is typed in the open window or prompt before
// a save, a test play or a step to another record, map or window; it answers why the
// window keeps it.
func (e *MapEditor) applyWindowDraft() error {
	if e.draftApplying {
		return nil
	}
	e.draftApplying = true
	defer func() { e.draftApplying = false }()
	if e.promptDraft() {
		if err := e.setField(e.prompt.path); err != nil {
			return err
		}
	}
	if !e.windowDraft() {
		return nil
	}
	e.applyObject()
	if !e.windowDraft() {
		return nil
	}
	if e.obj.note == "" {
		e.obj.note = e.word("editor.save.draftleft")
	}
	return fmt.Errorf("%s", e.obj.note)
}

// draftMayLeave applies the open window's draft before the window turns to
// another record or closes; false when the window keeps it, with the reason.
func (e *MapEditor) draftMayLeave() bool { return e.applyWindowDraft() == nil }

// draftBeforeRecord is draftMayLeave before the window turns to the record or
// variable row index, and that row's index in the document after the apply.
func (e *MapEditor) draftBeforeRecord(index int) (int, bool) {
	if !e.windowDraft() {
		return index, true
	}
	var r InspectionRecord
	v, variable := e.scriptVariableRow(index)
	if index >= 0 && index < len(e.doc.Records) {
		r = e.doc.Records[index]
	}
	if !e.draftMayLeave() {
		return index, false
	}
	if variable {
		for i, now := range e.scriptVariables() {
			if now.register == v.register {
				return -2 - i, true
			}
		}
		return -1, true
	}
	if i := e.linkedRecord(RecordRef{}, r.Key); i >= 0 {
		return i, true
	}
	return e.linkedRecord(RecordRef{Kind: r.Kind, Index: r.Index}), true
}

// draftBeforeSave applies the open window's draft before a save. What the
// window refuses, or asks the script's form for, stays typed in it with the
// reason and does not stop the save, which closes the prompts: the answer
// shows a prompt with a refused text again after the save.
func (e *MapEditor) draftBeforeSave() func() {
	if e.applyWindowDraft() == nil {
		return func() {}
	}
	if e.prompt.kind == promptScriptForm {
		e.leave(leavePrompt)
	}
	prompt, why := e.prompt, e.message
	return func() { e.restorePrompt(prompt, why) }
}

// keyTestPlay plays the open map in the game. The editor stays open; the map,
// its saved file and its history are unchanged. A host refusal comes before
// any window; where the host offers characters the party window asks who
// plays and holds the notice's lines, else the notice asks on its own.
func (e *MapEditor) keyTestPlay(string) error {
	if !e.editable() {
		return nil
	}
	if err := e.applyWindowDraft(); err != nil {
		return err
	}
	e.leave(leaveDrag | leavePick | leavePrompt)
	if g, ok := Seam[InspectionTestPlayGate](e.doc.Edits); ok && g.TestPlayRefusal() != nil {
		return e.testPlay()
	}
	if e.askTestParty() || e.askNotice(noticeTestPlay) {
		return nil
	}
	return e.testPlay()
}

// testPlay starts the test play; a refusal shows the report.
func (e *MapEditor) testPlay() error {
	p, ok := Seam[InspectionTestPlay](e.doc.Edits)
	if !ok {
		e.message = e.plainWord("editor.testplay.unavailable")
		return nil
	}
	return e.testPlayBy(p.TestPlay)
}

// testPlayBy runs the host's test play and shows its line, or the report
// when it refuses.
func (e *MapEditor) testPlayBy(play func() (string, error)) error {
	line, err := play()
	if err != nil {
		if r, ok := refusal(err); ok {
			errs, warnings := CountFindings(r.Findings)
			e.openReportAtFirstFinding(r.Findings, fmt.Sprintf(e.word("editor.testplay.refused"), errs, warnings))
			return err
		}
		e.message = err.Error()
		return err
	}
	e.message = line
	return nil
}

// SetProgramFailures names where the host puts what a game it started ended
// on: the last error line and, on a second line, the crash report it left.
func (e *MapEditor) SetProgramFailures(ended <-chan string) { e.programEnded = ended }

// showProgramFailure says in the message window why a started game ended.
func (e *MapEditor) showProgramFailure() {
	select {
	case said := <-e.programEnded:
		line, report, _ := strings.Cut(said, "\n")
		e.message = fmt.Sprintf(e.plainWord("editor.testplay.ended"), line)
		if report != "" {
			e.message += ". " + fmt.Sprintf(e.plainWord("editor.testplay.report"), report)
		}
	default:
	}
}
