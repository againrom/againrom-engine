package ui

import (
	"againrom/pkg/ui/widgetkit"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
)

// InspectionFinding is one line of a map report: the rule a record breaks.
// Kind and Index address the record as InspectionRecord does; an empty Kind
// names the whole map. Cell is the cell the finding names, when HasCell.
type InspectionFinding struct {
	Error   bool
	Rule    string
	Kind    RecordKind
	Index   int
	Cell    image.Point
	HasCell bool
	Text    string
	// Records are all the records of a finding about several.
	Records []RecordRef
}

// Same reports that o is this finding over again.
func (f InspectionFinding) Same(o InspectionFinding) bool {
	return f.Line() == o.Line() && slices.Equal(f.Records, o.Records)
}

// Line is the finding as one line of text: the window's report rows and the
// command-line check print the same line.
func (f InspectionFinding) Line() string {
	severity := "warning"
	if f.Error {
		severity = "error"
	}
	at := "map"
	if f.Kind != "" {
		at = fmt.Sprintf("%s #%d", f.Kind, f.Index)
	}
	if f.HasCell {
		at += fmt.Sprintf(" cell %d,%d", f.Cell.X, f.Cell.Y)
	}
	return fmt.Sprintf("%s %s %s: %s", severity, f.Rule, at, f.Text)
}

// InspectionChecker is implemented by edits whose host checks the map against
// a rule table. Report answers the findings for the map as it now stands,
// errors first.
type InspectionChecker interface {
	Report() []InspectionFinding
}

// ReportRefusal is the error of a package or a test play the report refuses:
// the map holds at least one error finding. Why is the host's reason in the
// host's language, empty for the plain text. A save is never refused so.
type ReportRefusal struct {
	Findings []InspectionFinding
	Why      string
}

func (r *ReportRefusal) Error() string {
	e, w := CountFindings(r.Findings)
	if r.Why != "" {
		return fmt.Sprintf(r.Why, e, w)
	}
	return fmt.Sprintf("the map has %d errors and %d warnings", e, w)
}

// RecoveredSave is the error of a save that could not write in place. Text is
// the host's whole sentence; Copy is the folder the work was written to
// instead, empty when that failed too. The work stays unsaved in the window.
type RecoveredSave struct {
	Cause error
	Copy  string
	Text  string
}

func (r *RecoveredSave) Error() string { return r.Text }
func (r *RecoveredSave) Unwrap() error { return r.Cause }

// InspectionRecovery is implemented by edits whose host writes a recovery
// copy of all unsaved work of the open maps and the mod, and answers its
// folder.
type InspectionRecovery interface {
	WriteRecovery() (string, error)
}

// InspectionSaveNote is implemented by edits whose host can finish a save
// without a part of it. SaveNote answers, in the host's words, what the last
// save did not write; it is empty when the save was whole.
type InspectionSaveNote interface {
	SaveNote() string
}

// SaveWarningLines marks the leading lines of one edit's save note.
// A new marker distinguishes repeated edits with the same warning text.
type SaveWarningLines struct {
	Speakers, Messages int
}

type InspectionSaveWarnings interface {
	InspectionSaveNote
	WarningLines() *SaveWarningLines
}

func (e *MapEditor) referenceWarnings() (*SaveWarningLines, string) {
	if host, ok := Seam[InspectionSaveWarnings](e.modEdits()); ok {
		if lines := host.WarningLines(); lines != nil {
			note := host.SaveNote()
			if note != "" && strings.Count(note, "\n")+1 >= lines.Speakers+lines.Messages {
				return lines, note
			}
		}
	}
	return nil, ""
}

func (e *MapEditor) showEditWarnings(s *popupSpec, width int) {
	if _, note := e.referenceWarnings(); note != "" {
		for _, line := range strings.Split(note, "\n") {
			e.addNote(s, NoteWarning, e.noteHead(NoteWarning), line, width)
		}
	}
}

// InspectionSaveProblems is implemented by edits whose host saves files the
// game would refuse. SaveProblems answers what it would refuse of the last
// save; the report after the save lists them.
type InspectionSaveProblems interface {
	SaveProblems() []InspectionFinding
}

// CountFindings is the number of error and of warning findings.
func CountFindings(f []InspectionFinding) (errs, warnings int) {
	for _, x := range f {
		if x.Error {
			errs++
		} else {
			warnings++
		}
	}
	return errs, warnings
}

// refusal reports the report refusal err carries, if any.
func refusal(err error) (*ReportRefusal, bool) {
	var r *ReportRefusal
	return r, errors.As(err, &r)
}

// reportState is the window's report panel: the findings it lists, the one
// selected and the records they flag.
type reportState struct {
	open    bool
	rows    []InspectionFinding
	note    string
	outcome string
	sel     int
	flagged map[RecordRef]bool
	goals   []InspectionGoal // set while the rows are the script panel's arms
	// copies holds, by row, the text Ctrl+C copies when it differs from the
	// row's own text; hint is a line the panel shows under its rows.
	copies []string
	hint   string
	// corner marks the MCP server connection window: the report stands in
	// the top right corner of the editor window instead of the list popup.
	corner bool
	// fromSave marks the report a save opened, through later checks of it.
	fromSave bool
}

// ReportOpen reports whether the report panel is showing, and its findings.
func (e *MapEditor) ReportOpen() ([]InspectionFinding, bool) {
	return e.report.rows, e.report.open
}

// ReportSelected is the index of the selected finding, or -1.
func (e *MapEditor) ReportSelected() int {
	if !e.report.open || len(e.report.rows) == 0 {
		return -1
	}
	return e.report.sel
}

// checkShown reports that the report shows the map's check findings: not the
// script panel's arms, nor a list whose rows are keyListRule rows (the F1 key
// list and the MCP connection list).
func (e *MapEditor) checkShown() bool {
	r := e.report
	return r.open && len(r.goals) == 0 && (len(r.rows) == 0 || r.rows[0].Rule != keyListRule)
}

// reportKey is the report key: it checks the map as it now stands and shows
// the findings in the bottom panel, restored for them, in place of any other
// list the report shows, or closes the findings and minimizes that panel when
// they already show.
func (e *MapEditor) reportKey() {
	if e.checkShown() {
		docked := e.listDocked()
		e.leave(leaveReport)
		if docked {
			e.showPanel(panelBottom, false)
		}
		return
	}
	c, ok := e.checker()
	if !ok || e.catalog {
		return
	}
	e.leave(leaveDrag | leavePick | leavePrompt | leaveReport)
	e.showPanel(panelBottom, true)
	rows := c.Report()
	e.openReportAtFirstFinding(rows, e.checkReportTitle(rows))
	e.report.outcome = e.word("editor.report.checked")
}

func (e *MapEditor) windowedResult() bool {
	return e.listKind() == "report" && e.report.outcome != "" && !e.listDocked()
}

func (e *MapEditor) checkReportTitle(rows []InspectionFinding) string {
	errs, warnings := CountFindings(rows)
	return fmt.Sprintf(e.word("editor.report.summary"), errs, warnings)
}

func (e *MapEditor) checker() (InspectionChecker, bool) {
	if !e.editable() {
		return nil, false
	}
	c, ok := Seam[InspectionChecker](e.doc.Edits)
	return c, ok
}

func (e *MapEditor) refreshBarReport() {
	if e.barOwner == "" {
		e.closeReport()
		return
	}
	if !e.report.open {
		return
	}
	selected := e.report.sel
	if len(e.report.goals) > 0 {
		if host, ok := e.script(); ok {
			e.openGoals(host, selected, false)
		}
	} else if host, ok := e.checker(); ok && e.checkShown() {
		rows, fromSave := host.Report(), e.report.fromSave
		e.openReport(rows, e.checkReportTitle(rows), nil)
		e.report.outcome, e.report.fromSave = e.word("editor.report.checked"), fromSave
	}
	e.report.sel = max(0, min(selected, len(e.report.rows)-1))
}

// afterSave shows the findings of the map or the mod just saved and answers
// how many are errors.
func (e *MapEditor) afterSave() int {
	var rows []InspectionFinding
	if c, ok := e.checker(); ok {
		rows = c.Report()
	}
	if p, ok := Seam[InspectionSaveProblems](e.doc.Edits); ok {
		rows = slices.Clone(rows)
		for _, f := range p.SaveProblems() {
			if !slices.ContainsFunc(rows, f.Same) {
				rows = append(rows, f)
			}
		}
	}
	errs, warnings := CountFindings(rows)
	if errs > 0 {
		e.openReport(rows, fmt.Sprintf(e.word("editor.report.saved.errors"), errs, warnings), nil)
		e.report.outcome, e.report.fromSave = e.word("editor.report.saved"), true
	} else if e.report.fromSave {
		e.closeReport() // the errors of an earlier save are gone
	}
	return errs
}

// noteSave sets the status line after a save: the errors the map was saved
// with, then what the host did not write.
func (e *MapEditor) noteSave(errs int) {
	e.saveStatus.errs = errs
	var parts []string
	if errs > 0 {
		parts = append(parts, fmt.Sprintf(e.word("editor.saved.errors"), errs))
	}
	if n, ok := Seam[InspectionSaveNote](e.doc.Edits); ok && n.SaveNote() != "" {
		parts = append(parts, n.SaveNote())
	}
	e.saveNote, e.saveNoteFor = strings.Join(parts, ". "), e.doc.Source
}

// Open the report above its automatically selected record.
func (e *MapEditor) openReportAtFirstFinding(rows []InspectionFinding, note string) {
	e.openReport(rows, note, nil)
	e.selectFinding(0)
	if !e.listDocked() {
		e.raisePopup(popList)
	}
}

// selectFinding selects the record finding i names and scrolls the map to it;
// a finding that names a cell and no spatial record scrolls to the cell.
func (e *MapEditor) selectFinding(i int) {
	if i < 0 || i >= len(e.report.rows) {
		return
	}
	e.report.sel = i
	if e.doc == nil {
		return
	}
	f := e.report.rows[i]
	// What a finding is about lies on the map, which the Mod mode covers.
	if !e.draftMayLeave() || e.modMode() && e.showMapMode() != nil {
		return
	}
	e.selected, e.focusedReference = -1, 0
	jumped := false
	if f.Kind != "" {
		for n, r := range e.doc.Records {
			if r.Kind == f.Kind && r.Index == f.Index {
				e.Select(n, true)
				jumped = r.Spatial
				break
			}
		}
	}
	if !jumped && f.HasCell {
		e.centerOn(f.Cell)
	}
}

// selectedFinding is the selected finding of the open report.
func (e *MapEditor) selectedFinding() (InspectionFinding, bool) {
	if !e.report.open || e.report.sel < 0 || e.report.sel >= len(e.report.rows) {
		return InspectionFinding{}, false
	}
	return e.report.rows[e.report.sel], true
}

// reportCopyText is the text Ctrl+C copies from report row n: the value the
// row was opened with, a script arm's list text, a key list row's own text, or
// a finding's line.
func (e *MapEditor) reportCopyText(n int) string {
	switch {
	case n < 0 || n >= len(e.report.rows):
		return ""
	case n < len(e.report.copies) && e.report.copies[n] != "":
		return e.report.copies[n]
	case n < len(e.report.goals):
		return e.goalText(e.report.goals[n])
	case e.report.rows[n].Rule == keyListRule:
		return e.report.rows[n].Text
	}
	return e.report.rows[n].Line()
}

// keyCopy is Ctrl+C: with a report panel showing or the MCP server
// connection window, it copies the selected row to the text clipboard, unless
// a group of records is selected; otherwise it copies the map selection.
func (e *MapEditor) keyCopy(key string) error {
	if (e.listKind() != "report" && !e.serverShown()) || e.selectionShown() || e.report.sel >= len(e.report.rows) {
		return e.selectionKey(key)
	}
	if err := widgetkit.TextClipboard.Write(e.reportCopyText(e.report.sel)); err != nil {
		e.message = err.Error()
		return err
	}
	return nil
}

// reportStep moves the selected finding by delta, as the arrow keys do.
func (e *MapEditor) reportStep(delta int) {
	if n := len(e.report.rows); e.report.open && n > 0 {
		e.selectFinding(max(0, min(n-1, e.report.sel+delta)))
	}
}

// keyListRule is the rule of the F1 key list's rows, which the report window
// shows; each row is one help line.
const keyListRule = "keys"

// reportLabel is the finding as one list row; a key list row is its line.
func reportLabel(f InspectionFinding) string {
	if f.Rule == keyListRule {
		return f.Text
	}
	mark := "W"
	if f.Error {
		mark = "E"
	}
	if f.Kind == "" {
		return fmt.Sprintf("%s %s map", mark, f.Rule)
	}
	return fmt.Sprintf("%s %s %s #%d", mark, f.Rule, f.Kind, f.Index)
}

// reportMarkers are the cell marks of the selected finding that names a cell.
func (e *MapEditor) reportCrosses() []image.Point {
	if !e.report.open || e.report.sel >= len(e.report.rows) {
		return nil
	}
	if f := e.report.rows[e.report.sel]; f.HasCell {
		return []image.Point{f.Cell}
	}
	return nil
}
