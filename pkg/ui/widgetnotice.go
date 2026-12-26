package ui

import (
	"image"
	"image/color"

	"againrom/pkg/render/text"
)

// A menu notice window is one description (the popup spec's window fields):
// a window framed like the page under it, its rows, answers and shape all
// data. A row is a sequence of runs; an alert run is drawn in the alert ink,
// every other run in the page's ink. A long row wraps, so no row runs off the
// window.

// inkRun is one run of a notice row; Alert draws it in the alert ink.
type inkRun struct {
	Text  string
	Alert bool
}

// noticeRow is one row of a notice window.
type noticeRow []inkRun

// dialogRun is one open notice window: its description, the first visible
// line, the answer press latch and the bar's held gesture.
type dialogRun struct {
	Dialog
	top   int
	press windowRun
	bar   scrollBarInput
	// under is a window another one stands over: no answer has the focus.
	under bool
	// fielded: the window's edit line is its first control.
	fielded bool
	// took is set by a step in which a mouse press took an answer that can
	// act; the caller reads it and clears it.
	took bool
	// seen runs once the menu draws the last line of a crash message.
	seen    func()
	seenTop int
}

// noticeLine is one wrapped line of a row: its runs, as the font draws them,
// and its indent from the row's start.
type noticeLine struct {
	runs   []inkRun
	indent int
}

const (
	noticeHintLines    = 3
	noticeWrapIndent   = 12
	noticeWindowMargin = 16
	noticeWindowInset  = 12
	noticeOKWidth      = 96
	noticeOKHeight     = 24
)

var noticeAlertInk = color.RGBA{236, 76, 60, 255}

// spec is the window's description as drawn: over panel, in art, with the
// display and the first line the state holds.
func (w *dialogRun) spec(panel image.Rectangle, art *DialogFrame, display func(string) string) Dialog {
	s := w.Dialog
	s.Panel, s.Frame, s.Display, s.Top, s.Latch = panel, art, display, w.top, &w.press.buttonLatch
	if len(s.Answers) > 1 && !w.under {
		s.Focus = w.press.focused(w.window()) + 1
	}
	s.RowUnlit = s.Focus > 0
	return s
}

// dialogField is the edit line or the chosen row's list among a window's
// controls.
const dialogField = -1

// window is the window's answers as controls, the Default focused first. An
// edit line or a list with a chosen row stands before them with the focus,
// and a line's keys give it back.
func (w *dialogRun) window() windowSpec {
	s := windowSpec{First: w.Default, Enter: w.Default, Sound: func(int) { w.took = true }}
	if w.fielded || w.HasSelectedRow {
		field := controlSpec{ID: dialogField, Field: true}
		if w.fielded {
			field.Keys = textKeyed
		}
		s.First = dialogField
		s.Controls = append(s.Controls, field)
	}
	for i := range max(len(w.Answers), 1) {
		s.Controls = append(s.Controls, controlSpec{ID: i, Disabled: w.answer(i).Disabled})
	}
	return s
}

// layout lays w out over panel, the page under it, by its shape.
func (w *dialogRun) layout(f *text.Font, panel image.Rectangle) dialogLayout {
	return layoutDialog(w.spec(panel, nil, nil), f)
}

// noticeAnswers places n answers of size, gap apart, centred in b and bottom
// pixels above its bottom.
func noticeAnswers(b image.Rectangle, size image.Point, gap, bottom, n int) []image.Rectangle {
	x := (b.Min.X+b.Max.X)/2 - (n*size.X+(n-1)*gap)/2
	y := b.Max.Y - bottom - size.Y
	out := make([]image.Rectangle, n)
	for i := range out {
		out[i] = image.Rect(x, y, x+size.X, y+size.Y)
		x += size.X + gap
	}
	return out
}

// answerAt is the answer under p.
func (l dialogLayout) answerAt(p image.Point) (int, bool) {
	for i, r := range l.Answers {
		if p.In(r) {
			return i, true
		}
	}
	return 0, false
}

// noticeLines wraps every row to the list's text width, or a text window's
// width with no indent. display turns a run's text into the bytes the font
// draws.
func (w *dialogRun) noticeLines(f *text.Font, l dialogLayout, display func(string) string) []noticeLine {
	s := w.Dialog
	s.Display = display
	return noticeWindowLines(s, f, l)
}

// noticeRowLines breaks a row at spaces into lines no wider than width; the
// lines after the first are indented by indent. A word wider than a line is
// broken where it reaches the edge. display turns a run's text into the bytes
// the font draws.
func noticeRowLines(f *text.Font, row noticeRow, width, indent int, display func(string) string) []noticeLine {
	runs := make([]inkRun, len(row))
	for i, r := range row {
		runs[i] = inkRun{Text: display(r.Text), Alert: r.Alert}
	}
	lines := noticeRowRule.lines(lineBox{Measure: advanceOf(f), Width: width, Indent: indent}, runs...)
	out := make([]noticeLine, len(lines))
	for i, l := range lines {
		out[i] = noticeLine{runs: l.Runs, indent: l.Indent}
	}
	return out
}

// noticeMaxTop is the last first line that still fills a list of rows.
func noticeMaxTop(lines, rows int) int { return max(lines-rows, 0) }

// step runs one tick of the window's input and reports the answer that
// closes it: Enter takes the focused one, a released press the answer it
// began on. In a list window the arrow, page, Home and End keys, the wheel and the
// bar scroll the list. Escape is the caller's.
func (w *dialogRun) step(in appInput, p image.Point, ok bool, l dialogLayout, lines int) (int, bool) {
	if in.Unfocused {
		w.press.Clear()
		w.bar.reset()
		return 0, false
	}
	s := w.window()
	if in.PrimaryPressed {
		w.took = false
	}
	w.press.keys(s, in)
	if answer, ok := w.press.enter(s, in); ok {
		return answer, true
	}
	if l.LinePitch == 0 && w.scrollStep(in, p, ok, l, lines) {
		return 0, false
	}
	at, on := l.answerAt(p)
	if w.fielded && l.Edit != nil && p.In(l.Edit.Field.Rect) || w.HasSelectedRow && p.In(l.List.Rect) {
		at, on = dialogField, true
	}
	return w.press.point(s, in, at, ok && on)
}

// stepDialog is step with the sound of a press an answer took.
func (a *App) stepDialog(w *dialogRun, in appInput, p image.Point, ok bool, l dialogLayout, lines int) (int, bool) {
	w.took = false
	answer, done := w.step(in, p, ok, l, lines)
	if w.took {
		a.controlClick(answer)
	}
	return answer, done
}

// scrollStep scrolls a list window by keys, wheel and bar and reports whether
// the bar took the input.
func (w *dialogRun) scrollStep(in appInput, p image.Point, ok bool, l dialogLayout, lines int) bool {
	rows := l.List.Rows
	w.top = textTop(noticeList, in, w.top, rows, noticeMaxTop(lines, rows))
	owner := scrollOwner{Bar: lineBar(l.List.Bar(), w.top, lines, rows), Spec: noticeList, Visible: rows, Set: func(n int) { w.top = n }}
	if w.bar.drive(&owner, p, ok, in) != barNone {
		return true
	}
	return w.bar.active()
}

// compose draws the window over dst, through the one dialog painter, and
// keeps a scrolled list's first line inside its rows.
func (w *dialogRun) compose(dst *image.RGBA, f *text.Font, panel image.Rectangle, art *DialogFrame, frames []*image.RGBA, display func(string) string, pointer image.Point, pointerOK bool) {
	s := w.spec(panel, art, display)
	l := layoutDialog(s, f)
	if l.LinePitch == 0 {
		w.top = l.TopClamped
	}
	paintDialog(dst, f, frames, s, l, pointer, pointerOK)
}
