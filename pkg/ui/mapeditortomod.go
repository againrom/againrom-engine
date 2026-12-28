package ui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/pathdialog"
	"againrom/pkg/render/textfit"
	"againrom/pkg/ui/widgetkit"
	"againrom/pkg/words"
)

// The ways the open map changes its home: into a mod of the list, into a new
// mod made of it, or out of the mod when a map of no mod opens; and the
// window of a save that left a part out.

// toModPrompt is what the "Add the map to a mod" window holds: the mods and
// the list with the chosen one.
type toModPrompt struct {
	places []ModPlace
	list   *Picker
}

// toModHost is the host that can make the open map a map of a mod, for a map
// of none.
func (e *MapEditor) toModHost() (InspectionMapToMod, bool) {
	if !e.editable() || e.homeMod() != "" {
		return nil, false
	}
	return Seam[InspectionMapToMod](e.doc.Edits)
}

// askToMod opens the window that adds the open map to a mod; dir is the
// folder chosen outside the mods folder, empty for none.
func (e *MapEditor) askToMod(dir string) error {
	h, ok := e.toModHost()
	if !ok {
		return nil
	}
	if err := e.applyWindowDraft(); err != nil {
		return err
	}
	places, err := h.ModPlaces(dir)
	if err != nil {
		e.message = err.Error()
		return err
	}
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptToMod, toMod: &toModPrompt{places: places}})
	return nil
}

var toModDesc = embeddedPopupDesc("addtomod")

// chosen is the mod the window's list stands on.
func (p *toModPrompt) chosen() (ModPlace, bool) {
	n := 0
	if p.list != nil {
		n = p.list.Selection()
	}
	if n < 0 || n >= len(p.places) {
		return ModPlace{}, false
	}
	return p.places[n], true
}

func (e *MapEditor) toModSpec() popupSpec {
	p, f := e.prompt.toMod, e.bodyFont()
	sc := &popupScope{Values: map[string]string{}, Lists: map[string][]popupScope{}}
	for _, m := range p.places {
		at := ""
		if !m.Changed.IsZero() {
			at = m.Changed.Format("2006-01-02 15:04")
		}
		sc.Lists["mods"] = append(sc.Lists["mods"], popupScope{Values: map[string]string{"mod": e.hostUTF8(m.Label), "maps": strconv.Itoa(m.Maps), "at": at}})
	}
	d := toModDesc()
	width := e.popupWide(popPrompt, min(d.Width, e.window.X-16))
	path := func(word, path string) string {
		if f == nil {
			return path
		}
		room := e.noteTextWidth(width-2*popupPad) - f.Advance(fmt.Sprintf(e.word(word), ""))
		return (textfit.Spec{Measure: f.Advance, Unit: textfit.Rune, Side: textfit.Start}).Fit(path, room)
	}
	m, ok := p.chosen()
	if ok {
		sc.flag("chosen")
		sc.Values["copy"] = path("editor.addmod.note", m.Copy)
	} else {
		sc.flag("none")
	}
	if m.Own != "" {
		sc.flag("own")
		sc.Values["own"] = path("editor.addmod.keep", m.Own)
	}
	s, _ := d.build(sc, e.word)
	s.Width = width
	if p.list == nil {
		p.list = s.List
	}
	s.List = p.list
	return e.centredPrompt(s)
}

// centredPrompt is a described prompt window in the middle of the editor.
func (e *MapEditor) centredPrompt(s popupSpec) popupSpec {
	s.Bounds = e.popupBounds()
	s.At = e.centreCorner(layoutPopup(s, e.font, e.bodyFont()).Rect.Size(), openPlace{})
	return s
}

func (e *MapEditor) toModGo() error {
	m, ok := e.prompt.toMod.chosen()
	if !ok {
		return nil
	}
	e.dropPrompt()
	return e.moveToMod(func(h InspectionMapToMod) (string, error) { return h.AddToMod(m.Path) })
}

// toModOther asks for the folder of a mod the list does not hold.
func (e *MapEditor) toModOther() {
	e.dropPrompt()
	e.askPathQuestion(pathQuestion{
		Question: pathdialog.Question{Kind: pathdialog.ChooseFolder, Title: e.plainWord("editor.addmod.title")},
		start:    e.mapsStart,
		chosen:   func(path string) { _ = e.askToMod(path) },
		fallback: func(error) { e.openPrompt(editorPrompt{kind: promptModFolder}) },
	})
}

// moveToMod runs a save that makes the open map a map of a mod; the map is
// then the one open map of that mod.
func (e *MapEditor) moveToMod(move func(InspectionMapToMod) (string, error)) error {
	h, ok := e.toModHost()
	if !ok {
		return nil
	}
	return e.saveWith(func() (string, error) {
		source, err := move(h)
		if err == nil {
			e.catalogMods.held = false
			e.nameOpenMaps(nil)
		} else if e.mcp.call == nil {
			err = fmt.Errorf(e.plainWord("editor.addmod.refused"), strings.TrimRight(err.Error(), "."))
		}
		return source, err
	})
}

// askMakeMod asks before a mod is made of the open map; the question names
// the new folder.
func (e *MapEditor) askMakeMod() error {
	h, ok := e.toModHost()
	if !ok {
		return nil
	}
	if h.NewModPlace() == "" {
		e.message = e.word("editor.mod.err.nomodsfolder")
		return errors.New(e.message)
	}
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptMakeMod})
	return nil
}

// toModMake is the window's other way: a mod made of the map.
func (e *MapEditor) toModMake() {
	e.dropPrompt()
	_ = e.askMakeMod()
}

func (e *MapEditor) makeModSpec() popupSpec {
	dir := ""
	if h, ok := e.toModHost(); ok {
		dir = h.NewModPlace()
	}
	return e.questionSpec(question{title: e.word("editor.makemod.title"), state: true,
		notes:   []string{fmt.Sprintf(e.word("editor.makemod.folder"), dir), e.word("editor.makemod.text")},
		buttons: []string{e.word("editor.makemod.go"), e.word("editor.button.cancel")}})
}

func (e *MapEditor) makeModGo() error {
	e.dropPrompt()
	return e.moveToMod(func(h InspectionMapToMod) (string, error) { return h.MakeMod() })
}

// leaveHome writes all unsaved work of the open mod before source, a map of
// no mod, opens and closes it. Work that does not go in its place lies in the
// recovery copy last, the state of that save, names; with no copy either, the
// mod stays open and the answer is the refusal.
func (e *MapEditor) leaveHome(source string) (left bool, last saveNotice, err error) {
	edits := e.modEdits()
	h, ok := Seam[InspectionHome](edits)
	if !ok || !h.LeavesMod(source) {
		return false, last, nil
	}
	save, ok := Seam[InspectionModSave](edits)
	if !ok || !e.unsaved() {
		return true, last, nil
	}
	at, err := save.SaveIntoMod()
	e.noteSaved(edits, at, err)
	if n := e.saveStatus; n.state == saveFailed && n.copy == "" && !recoveredCopy(err) {
		if err == nil {
			err = errors.New(n.detail)
		}
		e.keptError(err)
		return false, last, err
	}
	return true, e.saveStatus, nil
}

// showClosedMod tells, over the map that opened, what the save of the mod it
// closed left out: in the window of an incomplete save, or in a running tool's
// answer.
func (e *MapEditor) showClosedMod(mod string, last saveNotice) {
	if last.state != saveFailed {
		return
	}
	if e.mcp.call == nil {
		e.openSaveResult(last)
		return
	}
	e.mcp.closed = map[string]any{"mod": mod, "left": e.leftReport(last), "recovery": last.copy}
	e.message = fmt.Sprintf(e.word("editor.home.closed"), mod, last.copy)
}

// recoveredCopy reports a refused save whose work lies in a recovery copy.
func recoveredCopy(err error) bool {
	var r *RecoveredSave
	return errors.As(err, &r) && r.Copy != ""
}

// closeMaps closes every open map: the window holds the open mod alone, or
// nothing.
func (e *MapEditor) closeMaps() {
	if !e.modWindowSelected() {
		e.leave(leaveObject)
	}
	e.leave(leaveDrag | leavePick | leaveReport | leavePrompt | leavePanel | leaveBrush)
	e.leave(leaveCatalog | leaveRecords)
	e.openMaps, e.shownMap, e.leaveQueue, e.doc = nil, 0, nil, nil
	e.cancelRestore, e.listRestore = nil, nil
	e.saveStatus = saveNotice{}
	e.message, e.selected = "", -1
	e.clearSelection()
}

// keepOneHome closes the maps that are no maps of the open mod after a
// command of the mod window opened or closed a mod; was is the mod they
// belonged to before it.
func (e *MapEditor) keepOneHome(was string) {
	if e.doc == nil {
		return
	}
	h, ok := Seam[InspectionHome](e.doc.Edits)
	if ok && h.HomeMod() == "" && (was != "" || e.currentModStatus().Open) {
		e.closeMaps()
	}
}

// saveMod writes the whole mod, whichever map or page is shown.
func (e *MapEditor) saveMod() error { return e.saveModWithout(nil) }

// saveModWithout is saveMod but for the open maps of left.
func (e *MapEditor) saveModWithout(left []InspectionEdits) error {
	host, ok := Seam[InspectionModSave](e.modEdits())
	if !ok || host.ModTarget() == "" {
		e.message = e.word("editor.home.nomod")
		return words.Refuse("editor.home.nomod")
	}
	if e.doc != nil {
		if h, ok := Seam[InspectionModSaveWithout](e.modEdits()); ok && len(left) > 0 {
			return e.saveWith(func() (string, error) { return h.SaveIntoModWithout(left) })
		}
		return e.saveWith(host.SaveIntoMod)
	}
	at, err := host.SaveIntoMod()
	if actRefused(host, err) {
		e.keptError(err)
		return err
	}
	e.noteSaved(host, at, err)
	if err != nil {
		e.keptError(err)
	} else if e.mcp.call != nil {
		e.mcp.saved = at
	}
	e.showSaveResult()
	return err
}

func (e *MapEditor) keySaveMod(string) error {
	return e.saveFromDraft(e.saveMod)
}

var saveResultDesc = embeddedPopupDesc("saveresult")

// leftName is how the window names a part a save left out.
func (e *MapEditor) leftName(p LeftPart) string {
	if p.Map != "" {
		for _, d := range e.openDocs() {
			if sameMapSource(d.Source, p.Map) {
				return e.homeMapName(d)
			}
		}
		return e.leaveName(p.Map)
	}
	return e.partName(p.UnsavedPart)
}

// showSaveResult opens the window of the last save when it left a part out
// that is unsaved still. A driver reads the parts from its state and gets no
// window.
func (e *MapEditor) showSaveResult() {
	if e.saveRefused() && e.mcp.call == nil {
		e.openSaveResult(e.saveStatus)
	}
}

func (e *MapEditor) openSaveResult(n saveNotice) {
	if len(n.left) == 0 {
		return
	}
	e.message, e.messageKept = "", ""
	e.leave(leaveDrag | leavePick)
	e.openPrompt(editorPrompt{kind: promptSaveResult, saved: &n})
}

func (e *MapEditor) saveResultSpec() popupSpec {
	n := e.prompt.saved
	sc := &popupScope{Values: map[string]string{"at": n.at.Format("15:04"), "copy": n.copy}, Lists: map[string][]popupScope{}}
	line := func(list, text string) {
		sc.Lists[list] = append(sc.Lists[list], popupScope{Values: map[string]string{"line": text}})
	}
	for _, p := range n.parts {
		line("written", fmt.Sprintf(e.word("editor.saved."+p.Part), p.Path))
	}
	// Parts one cause left out stand in one line.
	for i, p := range n.left {
		if i > 0 && n.left[i-1].Why == p.Why {
			continue
		}
		var names []string
		for _, q := range n.left[i:] {
			if q.Why != p.Why {
				break
			}
			names = append(names, e.leftName(q))
		}
		line("left", strings.Join(names, ", ")+": "+e.hostUTF8(p.Why))
	}
	if len(n.parts) > 0 {
		sc.flag("some")
	}
	if n.copy != "" {
		sc.flag("copied")
	} else {
		sc.flag("nocopy")
	}
	if _, ok := e.leftPage(); !ok {
		sc.flag("nopage")
	}
	d := saveResultDesc()
	s, _ := d.build(sc, e.word)
	if len(n.parts) == 0 {
		s.Title = e.word("editor.saveresult.nothing")
	}
	s.Width = e.popupWide(popPrompt, min(d.Width, e.window.X-16))
	return e.centredPrompt(s)
}

// leftPage is the first shown page of the mod the window's save left out.
func (e *MapEditor) leftPage() (int, bool) {
	for _, p := range e.prompt.saved.left {
		if page, ok := e.modPageOf(p.Page); ok {
			return page, true
		}
	}
	return 0, false
}

func (e *MapEditor) saveResultOpen() error {
	page, ok := e.leftPage()
	e.dropPrompt()
	if !ok {
		return nil
	}
	if err := e.openModWindow(); err != nil {
		return err
	}
	e.showModPage(page)
	return nil
}

func (e *MapEditor) saveResultCopyPath() {
	if err := widgetkit.TextClipboard.Write(e.prompt.saved.copy); err != nil {
		e.message = err.Error()
	}
}

// commandAddOpenMapToMod copies the open map into mod; without one it lists the
// mods and the path the copy would take in each.
func (e *MapEditor) commandAddOpenMapToMod(mod string) (editorChange, error) {
	h, ok := e.toModHost()
	if !ok {
		return editorChange{}, words.Refuse("editor.refusal.open_map_home")
	}
	list, err := h.ModPlaces("")
	if err != nil {
		return editorChange{}, err
	}
	if mod == "" {
		rows := []map[string]any{}
		for _, p := range list {
			rows = append(rows, map[string]any{"mod": p.Label, "path": p.Path, "maps": p.Maps, "copy": p.Copy})
		}
		return editorChange{detail: map[string]any{"mods": rows, "new_mod": h.NewModPlace()}}, nil
	}
	if i := slices.IndexFunc(list, func(p ModPlace) bool { return p.Label == mod }); i >= 0 {
		mod = list[i].Path
	}
	return e.commandMoveToMod(func(h InspectionMapToMod) (string, error) { return h.AddToMod(mod) })
}

func (e *MapEditor) commandMakeMod() (editorChange, error) {
	if _, ok := e.toModHost(); !ok {
		return editorChange{}, words.Refuse("editor.refusal.open_map_home")
	}
	return e.commandMoveToMod(func(h InspectionMapToMod) (string, error) { return h.MakeMod() })
}

func (e *MapEditor) commandMoveToMod(move func(InspectionMapToMod) (string, error)) (editorChange, error) {
	if err := e.moveToMod(move); err != nil {
		return editorChange{}, err
	}
	return editorChange{doc: e.doc, detail: map[string]any{"path": e.doc.Source, "home": e.homeReport()}}, nil
}
