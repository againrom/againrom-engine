package ui

import (
	"fmt"
	"time"

	"againrom/pkg/render/textfit"

	"github.com/hajimehoshi/ebiten/v2"
)

// ClockCopyEvery is how long unsaved work waits for its next recovery copy.
const ClockCopyEvery = 5 * time.Minute

// InspectionClockCopy is implemented by edits whose host keeps a recovery copy
// of unsaved work by the clock. ClockCopy writes it when the work changed and
// stalls no frame, ClockCopyError answers a failed write once, DropClockCopy
// removes the copy once nothing is unsaved.
type InspectionClockCopy interface {
	ClockCopy()
	ClockCopyError() error
	DropClockCopy()
}

// LeftWork is a recovery copy an earlier run left, newer than its file: Name
// is that file, Open opens the copy, More counts the others and Forget stops
// naming them.
type LeftWork struct {
	Name, Open string
	At         time.Time
	More       int
	Forget     func()
}

// clockState is when the window last looked at its unsaved work and when the
// next recovery copy is due; due is zero while nothing is unsaved.
type clockState struct{ looked, due time.Time }

// SetClock replaces the clock the save notices and the recovery copy are
// timed by.
func (e *MapEditor) SetClock(now func() time.Time) { e.saveClock = now }

// Guarded is the editor's frame loop: a panic in it writes the recovery copy
// and ends the run with its report.
func (e *MapEditor) Guarded() ebiten.Game { return e.frameGuard() }

func (e *MapEditor) frameGuard() *frameGuard { return &frameGuard{game: e, rescue: e.rescueWork} }

// recoveryEdits is the edits that copy the unsaved work, and whether there is
// any.
func (e *MapEditor) recoveryEdits() (edits InspectionEdits, dirty bool) {
	for _, d := range e.openDocs() {
		dirty = dirty || mapDirty(d) || d.Edits != nil && d.Edits.Dirty()
	}
	if e.doc != nil {
		return e.doc.Edits, dirty
	}
	if e.modHost != nil {
		if h, ok := e.modHost().(InspectionEdits); ok {
			return h, h.Dirty()
		}
	}
	return nil, false
}

// clockTick keeps the recovery copy of the unsaved work, once a second.
func (e *MapEditor) clockTick() {
	now := e.saveNow()
	if !cadence(time.Second).step(&e.clock.looked, now) {
		return
	}
	edits, dirty := e.recoveryEdits()
	h, ok := Seam[InspectionClockCopy](edits)
	if !ok {
		return
	}
	if err := h.ClockCopyError(); err != nil {
		e.saveStatus = saveNotice{state: saveFailed, detail: fmt.Sprintf(e.plainWord("editor.recovery.failed"), err)}
	}
	switch {
	case !dirty:
		e.clock.due = time.Time{}
		h.DropClockCopy()
	case e.clock.due.IsZero():
		e.clock.due = now.Add(ClockCopyEvery)
	case reached(e.clock.due, now):
		e.clock.due = now.Add(ClockCopyEvery)
		h.ClockCopy()
	}
}

// clockEnd removes the copy when the author ends the editor: what stays
// unsaved then was closed without saving. Every open map is asked, also a
// format whose row does not offer the timed copy; with no map open, the mod
// host is asked.
func (e *MapEditor) clockEnd() {
	for _, d := range e.openDocs() {
		if d == nil {
			continue
		}
		if h, ok := d.Edits.(InspectionClockCopy); ok {
			h.DropClockCopy()
		}
	}
	if e.doc != nil || e.modHost == nil {
		return
	}
	if h, ok := e.modHost().(InspectionClockCopy); ok {
		h.DropClockCopy()
	}
}

// ShowLeftWork names a recovery copy in a window with one press to open it.
func (e *MapEditor) ShowLeftWork(w LeftWork) {
	e.openPrompt(editorPrompt{kind: promptRecovery, left: &w})
}

var recoveryDesc = embeddedPopupDesc("recovery")

// The window's buttons after Open, in order.
const recoveryForget = 1

func (e *MapEditor) recoverySpec() popupSpec {
	w := e.prompt.left
	width := e.popupWide(popPrompt, min(620, e.window.X-16))
	texts := []string{
		fmt.Sprintf(e.word("editor.recovery.text"), w.Name, w.At.Format("2006-01-02 15:04")),
		e.word("editor.recovery.folder"),
	}
	sc := &popupScope{Lists: map[string][]popupScope{}}
	for _, t := range texts {
		for _, line := range editorTextLines(e.bodyFont(), t, width-2*popupPad) {
			sc.Lists["lines"] = append(sc.Lists["lines"], popupScope{Values: map[string]string{"line": line}})
		}
	}
	// A path keeps its end: the run's folder, the mod and the map.
	path := w.Open
	if f := e.bodyFont(); f != nil {
		path = (textfit.Spec{Measure: f.Advance, Unit: textfit.Rune, Side: textfit.Start}).Fit(path, width-2*popupPad)
	}
	sc.Lists["lines"] = append(sc.Lists["lines"], popupScope{Values: map[string]string{"line": path}})
	if w.More > 0 {
		sc.Lists["lines"] = append(sc.Lists["lines"], popupScope{Values: map[string]string{"line": fmt.Sprintf(e.word("editor.recovery.more"), w.More)}})
	}
	s, _ := recoveryDesc().build(sc, e.word)
	s.Width, s.Bounds = width, e.popupBounds()
	s.At = e.centreCorner(layoutPopup(s, e.font, e.bodyFont()).Rect.Size(), openPlace{})
	return s
}

func (e *MapEditor) recoveryOpen() error {
	path := e.prompt.left.Open
	e.dropPrompt()
	e.openChosenPath(path)
	return nil
}

func (e *MapEditor) recoveryNoMore() {
	e.prompt.left.Forget()
	e.dropPrompt()
	e.popupClosed(popPrompt)
}
