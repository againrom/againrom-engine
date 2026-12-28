package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/textfit"
)

// saveNotice is the window's one record of its last save, of the map or the
// mod: the stage it is at and what it answered. saveState words it.
type saveNotice struct {
	state  saveStage
	detail string    // the written files' names, or why nothing was written
	at     time.Time // when the save was written
	parts  []SavedPart
	left   []LeftPart // what it did not write
	copy   string     // the recovery copy that holds it
	kept   string     // the folder that keeps another map it wrote over
	rest   int        // the marks of other unsaved work it left alone
	errs   int        // the errors it was written with
	shown  bool       // the confirmation was up its whole time
	bare   bool       // it was refused with nothing unsaved: no undo settles it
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

// LeftPart is one part a save did not write: a map by its source, or a part
// of the mod or of the map by its name, and Why.
type LeftPart struct {
	UnsavedPart
	Map, Why string
}

// InspectionLeftParts is implemented by edits whose host says what its last
// save did not write, and the folder of the recovery copy that holds it.
type InspectionLeftParts interface {
	LeftParts() (left []LeftPart, copy string)
}

// InspectionSavedParts is implemented by edits whose host says what its last
// save wrote. A host without it is taken to have written the map file alone.
type InspectionSavedParts interface {
	SavedParts() []SavedPart
}

// InspectionReplacedCopy is implemented by edits whose host keeps the other
// map a Save As wrote over, and says in which folder; empty for none.
type InspectionReplacedCopy interface {
	ReplacedCopy() string
}

func (e *MapEditor) saveNow() time.Time {
	if e.saveClock != nil {
		return e.saveClock()
	}
	return time.Now()
}

// unsaved reports work no file holds: in an open map or in the mod.
func (e *MapEditor) unsaved() bool { return e.Dirty() || e.modDirty() }

// saveRefused reports that the last save was refused or left a part out, and
// that work is unsaved still: an undo back to the saved state settles it.
func (e *MapEditor) saveRefused() bool {
	return e.saveStatus.state == saveFailed && (e.saveStatus.bare || e.unsaved())
}

// wroteShown reports that save n wrote the map shown, or with no map open the
// mod: only then its time is that of what the row names.
func (e *MapEditor) wroteShown(n saveNotice) bool {
	if n.at.IsZero() {
		return false
	}
	return e.doc == nil || slices.ContainsFunc(n.parts, func(p SavedPart) bool {
		return p.Part == "map" && sameMapSource(p.Path, e.doc.Source)
	})
}

// actRefused reports that err refused an act of host that owes no save: what it
// was to write holds no unsaved work, or the act was a change of the map's
// home. The state of the last save then stays as it was.
func actRefused(host any, err error) bool {
	if err == nil || errors.As(err, new(*RecoveredSave)) {
		return false
	}
	h, ok := Seam[InspectionLeftParts](host)
	if !ok {
		return false
	}
	left, at := h.LeftParts()
	return len(left) == 0 && at == ""
}

// saveState is the state of the open work as the status line always shows
// it: a failed save until a later one succeeds or nothing is unsaved, unsaved
// changes from the first edit, else when and where the last save wrote. It is
// empty before the first edit.
func (e *MapEditor) saveState() string {
	n := e.saveStatus
	switch {
	case n.state == saveWriting:
		return e.word("editor.save.writing")
	case e.saveRefused():
		return n.detail
	case e.changedSince(n):
		return e.word("editor.state.unsaved")
	case n.state == saveWritten:
		return fmt.Sprintf(e.word("editor.state.saved"), n.at.Format("15:04"), n.detail)
	}
	return ""
}

// changedSince reports unsaved work other than what save n left alone.
func (e *MapEditor) changedSince(n saveNotice) bool {
	return e.unsaved() && (n.state != saveWritten || n.rest == 0 || len(e.homeMarks()) > n.rest)
}

// noteSaved records what one save of host answered.
func (e *MapEditor) noteSaved(host any, source string, err error) {
	if err == nil {
		e.noteWritten(host, source)
		return
	}
	e.noteFailed(err)
	if h, ok := Seam[InspectionLeftParts](host); ok {
		e.saveStatus.left, e.saveStatus.copy = h.LeftParts()
	}
}

// noteWritten records a save that wrote: source is the path it answered, host
// the edits that saved. A part it left out makes it a failed one.
func (e *MapEditor) noteWritten(host any, source string) {
	if e.modWindowSelected() && e.modPage == modPageScripts && !e.windowDraft() {
		e.refreshModFields()
	}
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
	n := saveNotice{state: saveWritten, detail: strings.Join(names, ", "), at: e.saveNow(), parts: parts}
	if h, ok := Seam[InspectionLeftParts](host); ok {
		n.left, n.copy = h.LeftParts()
	}
	if h, ok := Seam[InspectionReplacedCopy](host); ok {
		n.kept = h.ReplacedCopy()
	}
	if len(n.left) > 0 {
		names = nil
		for _, p := range n.left {
			names = append(names, e.leftName(p))
		}
		n.state = saveFailed
		n.detail = fmt.Sprintf(e.word("editor.marks.except"), n.at.Format("15:04")) + " " + strings.Join(names, ", ")
	}
	e.saveStatus = n
	e.saveStatus.rest = len(e.homeMarks())
}

// noteFailed records a save that did not write in place, or left a part out;
// why is the host's sentence.
func (e *MapEditor) noteFailed(err error) {
	why := err.Error()
	if !errors.As(err, new(*RecoveredSave)) {
		why = fmt.Sprintf(e.word("editor.save.failed"), why)
	}
	e.saveStatus = saveNotice{state: saveFailed, detail: why, bare: !e.unsaved()}
}

// noteModSave records the mod window's own save and reports that it did.
func (e *MapEditor) noteModSave(host any, err error) bool {
	if err != nil && !errors.As(err, new(*RecoveredSave)) {
		return false
	}
	e.noteSaved(host, "", err)
	return true
}

// editorSaveKey is the save Ctrl+S with the modifiers held asks for: the map, with
// Shift to another place, with Alt the whole mod.
func editorSaveKey(in editorNativeInput) string {
	switch {
	case in.pressed(ebiten.KeyAlt):
		return "savemod"
	case in.pressed(ebiten.KeyShift):
		return "saveto"
	}
	return "saveas"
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
	if n.state != saveWritten || n.shown || e.changedSince(n) {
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
