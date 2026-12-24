package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"againrom/pkg/render/textfit"
)

// saveNotice is the window's one record of its last save, of the map or the
// mod: the stage it is at and what it answered. saveState words it.
type saveNotice struct {
	state  saveStage
	detail string    // the written files' names, or why nothing was written
	at     time.Time // when the save was written
	parts  []SavedPart
	errs   int  // the errors it was written with
	shown  bool // the confirmation was up its whole time
}

// saveConfirmShown is how long the confirmation of a save stays over the map.
const saveConfirmShown = 4 * time.Second

type saveStage uint8

const (
	saveIdle saveStage = iota
	saveWriting
	saveWritten
	saveFailed
)

// SavedPart is one part a save wrote and read back: Part is "map", "texts" or
// "mod", Name how the window calls it in short, Path where it lies.
type SavedPart struct{ Part, Name, Path string }

// InspectionSavedParts is implemented by edits whose host says what its last
// save wrote. A host without it is taken to have written the map file alone.
type InspectionSavedParts interface {
	SavedParts() []SavedPart
}

func (e *MapEditor) saveNow() time.Time {
	if e.saveClock != nil {
		return e.saveClock()
	}
	return time.Now()
}

// unsaved reports work no file holds: in an open map or in the mod.
func (e *MapEditor) unsaved() bool { return e.Dirty() || e.modDirty() }

// saveState is the state of the open work as the top bar and the status line
// always show it: a failed save until a later one succeeds, unsaved changes
// from the first edit, else when and where the last save wrote. Short is the
// state alone, for a bar with no room; both are empty before the first edit.
func (e *MapEditor) saveState() (short, whole string, ink color.RGBA) {
	n := e.saveStatus
	switch {
	case n.state == saveWriting:
		short = e.word("editor.save.writing")
		return short, short, editorGold
	case n.state == saveFailed:
		return e.word("editor.state.failed"), n.detail, editorWarning
	case e.unsaved():
		short = e.word("editor.state.unsaved")
		return short, short, editorWarning
	case n.state == saveWritten:
		at := n.at.Format("15:04")
		return fmt.Sprintf(e.word("editor.state.saved.short"), at), fmt.Sprintf(e.word("editor.state.saved"), at, n.detail), editorPaper
	}
	return "", "", editorPaper
}

// noteWritten records a save that wrote: source is the path it answered, host
// the edits that saved.
func (e *MapEditor) noteWritten(host any, source string) {
	var parts []SavedPart
	if h, ok := Seam[InspectionSavedParts](host); ok {
		parts = h.SavedParts()
	}
	if len(parts) == 0 {
		parts = []SavedPart{{Part: "map", Name: filepath.Base(filepath.FromSlash(source)), Path: source}}
	}
	var names []string
	for _, p := range parts {
		switch p.Part {
		case "map":
			names = append(names, p.Name)
		case "mod":
			names = append(names, fmt.Sprintf(e.word("editor.state.mod"), p.Name))
		}
	}
	e.saveStatus = saveNotice{state: saveWritten, detail: strings.Join(names, ", "), at: e.saveNow(), parts: parts}
}

// noteFailed records a save that did not write in place, or left a part out;
// why is the host's sentence.
func (e *MapEditor) noteFailed(err error) {
	why := err.Error()
	if !errors.As(err, new(*RecoveredSave)) {
		why = fmt.Sprintf(e.word("editor.save.failed"), why)
	}
	e.saveStatus = saveNotice{state: saveFailed, detail: why}
}

// noteModSave records the mod window's own save.
func (e *MapEditor) noteModSave(host any, err error) {
	if err != nil {
		if errors.As(err, new(*RecoveredSave)) {
			e.noteFailed(err)
		}
		return
	}
	e.noteWritten(host, "")
}

// saveStateRect is the room of the save's state in the top bar: between the
// last button at its left and the first at its right. No window covers it.
func (e *MapEditor) saveStateRect(bar popupLayout) image.Rectangle {
	left, right := bar.Rect.Min.X, bar.Rect.Max.X
	top, bottom := bar.Rect.Min.Y, bar.Rect.Max.Y
	for _, c := range bar.Bar.Cells {
		if barKeys[c.Index].right {
			right = min(right, c.Rect.Min.X)
		} else {
			left = max(left, c.Rect.Max.X)
		}
		top, bottom = c.Rect.Min.Y, c.Rect.Max.Y
	}
	return image.Rect(left+popupPad, top, right-popupPad, bottom)
}

// saveStateLine is the state as the top bar shows it in width pixels: whole,
// or the state alone when the whole does not fit.
func (e *MapEditor) saveStateLine(width int) (string, color.RGBA) {
	short, whole, ink := e.saveState()
	if f := e.bodyFont(); f != nil && f.Advance(whole) > width {
		if e.saveStatus.state == saveFailed || f.Advance(short) > width {
			return editorClip(f, short, width), ink
		}
		return short, ink
	}
	return whole, ink
}

// drawSaveState writes line right-aligned in r of the top bar.
func (e *MapEditor) drawSaveState(pic *image.RGBA, r image.Rectangle, line string, ink color.RGBA) {
	f := e.bodyFont()
	if f == nil {
		return
	}
	at := r.Min.Y + (r.Dy()-f.Height())/2
	f.Draw(pic.SubImage(r).(*image.RGBA), line, r.Max.X-f.Advance(line), at, ink)
}

var saveConfirmDesc = embeddedPopupDesc("saveconfirm")

func (e *MapEditor) saveConfirmShows() bool {
	_, ok := e.saveConfirmSpec()
	return ok
}

// saveConfirmSpec is the confirmation over the map after a save: each part
// with its file, and the count of errors it was written with. It takes no
// press and goes by itself, or at the next edit.
func (e *MapEditor) saveConfirmSpec() (s popupSpec, ok bool) {
	n := e.saveStatus
	if n.state != saveWritten || n.shown || e.unsaved() {
		return s, false
	}
	if cadence(saveConfirmShown).due(n.at, e.saveNow()) {
		e.saveStatus.shown = true
		return s, false
	}
	f := e.bodyFont()
	limit := e.window.X * 2 / 3
	sc := &popupScope{Values: map[string]string{"at": n.at.Format("15:04"), "errors": strconv.Itoa(n.errs)}, Lists: map[string][]popupScope{}}
	for _, p := range n.parts {
		format := e.word("editor.saved." + p.Part)
		where := p.Path
		if f != nil {
			where = (textfit.Spec{Measure: f.Advance, Unit: textfit.Rune, Side: textfit.Start}).Fit(where, limit-f.Advance(format))
		}
		sc.Lists["parts"] = append(sc.Lists["parts"], popupScope{Values: map[string]string{"part": fmt.Sprintf(format, where)}})
	}
	if n.errs > 0 {
		sc.flag("witherrors")
	}
	s, _ = saveConfirmDesc().build(sc, e.word)
	width := 0
	if f != nil {
		for _, r := range s.Rows {
			width = max(width, f.Advance(r.Label))
		}
	}
	s.Bare, s.Bounds, s.Width = true, e.popupBounds(), width+4*popupPad+2*popupTextInset
	s.At = e.centreCorner(layoutPopup(s, e.font, f).Rect.Size(), openPlace{Top: 4})
	return s, true
}
