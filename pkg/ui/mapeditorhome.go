package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"
)

// The home row under the top bar: the switch of the editor's two modes, the
// home of the open map (the mod it is a map of, or none), the state of the
// save and one mark for each thing that is not saved.

// InspectionHome is implemented by edits whose host knows the home of the
// open map. A host without it has no mod.
type InspectionHome interface {
	// HomeMod is the shown name of the mod the open map is a map of, or, with
	// no map open, of the open mod; empty for none.
	HomeMod() string
	// UnsavedParts are the parts of the mod that hold unsaved work, the open
	// maps' own files left out.
	UnsavedParts() []UnsavedPart
	// LeavesMod reports that source is no map of a mod while one is open, so
	// opening it closes the mod.
	LeavesMod(source string) bool
}

// InspectionBecomesMission is implemented by edits whose host saves a map of
// the game into the open mod: the number of the mod's mission a save makes of
// the open map, 0 for none.
type InspectionBecomesMission interface{ BecomesMission() int }

// InspectionMapToMod is implemented by edits whose host can make the open map
// of no mod a map of one.
type InspectionMapToMod interface {
	// ModPlaces lists the mods of the mods folder, and the mod at dir first
	// when dir is given.
	ModPlaces(dir string) ([]ModPlace, error)
	AddToMod(dir string) (string, error)
	// NewModPlace is the folder MakeMod makes, empty when it cannot.
	NewModPlace() string
	MakeMod() (string, error)
}

// ModPlace is one mod the open map can be added to: Copy is the file the copy
// takes there, Own the map's first file, which stays; empty for none.
type ModPlace struct {
	Label, Path, Copy, Own string
	Maps                   int
	Changed                time.Time
}

// UnsavedPart is one part of the mod not saved yet: a page of the mod by its
// name, or a thing no page shows by its own Name.
type UnsavedPart struct{ Page, Name string }

// partName is the caption of an unsaved part: its own name, or its page's tab.
func (e *MapEditor) partName(p UnsavedPart) string {
	for _, r := range modPageWords {
		if r.name == p.Page && p.Name == "" {
			return e.word(r.tabWord)
		}
	}
	return p.Name
}

// homeMark is one mark of the row: a map or a page of the mod that is not
// saved yet, or that the last save left out.
type homeMark struct {
	name    string
	page    string              // the mod page's name; empty for a map
	doc     *InspectionDocument // the open map; nil for a part of the mod
	refused bool
}

// homeState is all the row shows.
type homeState struct {
	open     bool // a map or a mod is open
	modMode  bool // the Mod mode shows
	name     string
	mod      string
	state    string
	stateInk color.RGBA
	stateTip string // the whole state when its line may be cut
	marks    []homeMark
	toMod    bool // the open map is of no mod and can be added to one
}

// homeMod is the shown name of the open map's mod, empty for none.
func (e *MapEditor) homeMod() string {
	if h, ok := Seam[InspectionHome](e.modEdits()); ok {
		return h.HomeMod()
	}
	return ""
}

// homeMapName is the name the row calls an open map by.
func (e *MapEditor) homeMapName(d *InspectionDocument) string {
	return strings.TrimSuffix(e.mapTabCaption(d), " *")
}

// homeMarks are the marks of all unsaved work: the open maps, then the parts
// of the mod in the order of its pages.
func (e *MapEditor) homeMarks() []homeMark {
	var out []homeMark
	for _, d := range e.openDocs() {
		if e.docDirty(d) {
			out = append(out, homeMark{name: e.homeMapName(d), doc: d})
		}
	}
	if h, ok := Seam[InspectionHome](e.modEdits()); ok {
		for _, p := range h.UnsavedParts() {
			out = append(out, homeMark{name: e.partName(p), page: p.Page})
		}
	}
	if len(out) == 0 && e.unsaved() {
		out = append(out, homeMark{name: e.word("editor.marks.other")})
	}
	n := e.saveStatus
	if n.state != saveFailed || len(out) == 0 {
		return out
	}
	for i := range out {
		out[i].refused = len(n.left) == 0
	}
	for _, p := range n.left {
		at := slices.IndexFunc(out, func(m homeMark) bool {
			return p.Map == "" && m.doc == nil && m.page == p.Page && m.name == e.partName(p.UnsavedPart) ||
				p.Map != "" && m.doc != nil && sameMapSource(m.doc.Source, p.Map)
		})
		if at < 0 && (p.Map != "" || p.Page != "") {
			continue // an undo or a later save settled it
		}
		if at < 0 {
			at, out = len(out), append(out, homeMark{name: e.leftName(p), page: p.Page})
		}
		out[at].refused = true
	}
	return out
}

// homeNow is what the row shows now.
func (e *MapEditor) homeNow() homeState {
	h := homeState{open: e.doc != nil, modMode: e.modMode(), mod: e.homeMod()}
	h.open = h.open || h.mod != ""
	switch {
	case h.modMode && e.doc != nil && h.mod != "":
		h.name = fmt.Sprintf(e.word("editor.home.mod"), h.mod, e.homeMapName(e.doc))
	case e.doc != nil && h.mod != "":
		h.name = fmt.Sprintf(e.word("editor.home.inmod"), e.homeMapName(e.doc), h.mod)
	case e.doc != nil:
		h.name = fmt.Sprintf(e.word("editor.home.none"), e.homeMapName(e.doc))
	case h.mod != "":
		h.name = fmt.Sprintf(e.word("editor.home.modalone"), h.mod)
	default:
		h.name = e.word("editor.home.nothing")
		return h
	}
	if e.doc != nil && h.mod != "" {
		if b, ok := Seam[InspectionBecomesMission](e.doc.Edits); ok && b.BecomesMission() != 0 {
			h.name = fmt.Sprintf(e.word("editor.home.becomes"), e.homeMapName(e.doc), b.BecomesMission(), h.mod)
		}
	}
	h.marks = e.homeMarks()
	n := e.saveStatus
	at, wrote, refused := n.at.Format("15:04"), e.wroteShown(n), e.saveRefused()
	switch {
	case n.state == saveWriting:
		h.state, h.stateInk, h.marks = e.word("editor.save.writing"), editorGold, nil
	case refused && wrote:
		h.state, h.stateInk = fmt.Sprintf(e.word("editor.marks.except"), at), editorWarning
	case refused:
		h.state, h.stateInk = e.word("editor.marks.unsaved"), editorWarning
	case n.kept != "" && !e.changedSince(n):
		h.state, h.stateInk = fmt.Sprintf(e.word("editor.state.saved.replaced"), at, n.kept), editorPaper
		h.stateTip = h.state
	case wrote && len(h.marks) > 0 && !e.changedSince(n):
		h.state, h.stateInk = fmt.Sprintf(e.word("editor.marks.except"), at), editorPaper
	case len(h.marks) > 0:
		h.state, h.stateInk = e.word("editor.marks.unsaved"), editorPaper
	case wrote:
		h.state, h.stateInk = fmt.Sprintf(e.word("editor.state.saved.short"), at), editorPaper
	default:
		h.state, h.stateInk = e.word("editor.marks.none"), popupHintInk
	}
	_, h.toMod = e.toModHost()
	return h
}

// The entries of the home row; a mark's entry is homeMarkEntry and its place.
const (
	homeMapMode = iota
	homeModMode
	homeLine
	homeSaveLine
	homeMore    // the count of the marks with no room
	homeAddMod  // adds the open map to a mod
	homeMakeMod // makes a mod of it
	homeMarkEntry
)

const (
	homeInset     = 4
	homeGroupGap  = 3 * homeInset
	homeEntryGap  = 2
	homeLineLeast = 80 // the least width of the home line beside marks
)

// homeRowRect is the row under the top bar; it always stands.
func (e *MapEditor) homeRowRect() image.Rectangle {
	top := e.barRectsOf().top.Max.Y
	return image.Rect(0, top, e.window.X, top+e.barRowHeight())
}

// homeWidth is the width of a caption of the row.
func (e *MapEditor) homeWidth(caption string) int {
	w := 2 * barLinePad
	if f := e.bodyFont(); f != nil {
		w += f.Advance(caption)
	}
	return w
}

// homeClip cuts a caption of the row to width, its padding included.
func (e *MapEditor) homeClip(caption string, width int) string {
	return editorClip(e.bodyFont(), caption, max(0, width-2*barLinePad))
}

func (m homeMark) caption() string {
	if m.refused {
		return "! " + m.name
	}
	return "* " + m.name
}

// homeBar is the row as a bar in width pixels. The switch and the save state
// always show. The home line gives way to the marks down to a third of the
// room, its whole text in its tip; the marks that still have no room become
// one count at the end, its tip naming each. The buttons of a map of no mod
// stand while the line and a mark keep their least room; the File menu always
// has them.
func (e *MapEditor) homeBar(h homeState, width int) popupBar {
	const pad = 3
	bar := popupBar{Strip: true, Height: e.barRowHeight() - 2*pad, Inset: homeInset, Pad: pad, GroupGap: homeGroupGap, Gap: homeEntryGap, MaxRows: 1}
	switchTo := func(i int, caption, tip string, on bool) popupBarEntry {
		if !h.open {
			tip = e.word("editor.why.nothing")
		}
		return popupBarEntry{Index: i, Caption: caption, Tip: tip, Body: true, On: on && h.open, Disabled: !h.open}
	}
	modes := popupBarGroup{Entries: []popupBarEntry{
		switchTo(homeMapMode, e.word("editor.mode.map"), e.word("editor.mode.map.tip"), !h.modMode),
		switchTo(homeModMode, e.word("editor.mode.mod"), e.word("editor.mode.mod.tip"), h.modMode)}}
	free := width - 2*homeInset - homeGroupGap
	for _, b := range modes.Entries {
		free -= e.homeWidth(b.Caption) + homeEntryGap
	}
	free += homeEntryGap
	state := popupBarGroup{Right: true}
	if h.state != "" {
		free -= homeGroupGap
		text := e.homeClip(h.state, max(0, free-homeLineLeast))
		state.Entries = []popupBarEntry{{Index: homeSaveLine, Caption: text, Line: true, Ink: h.stateInk, Tip: h.stateTip}}
		free -= e.homeWidth(text)
	}
	// The buttons of a map of no mod keep their places beside the marks.
	var buttons []popupBarEntry
	if h.toMod {
		for _, b := range []popupBarEntry{{Index: homeAddMod, Caption: e.word("editor.home.add"), Body: true},
			{Index: homeMakeMod, Caption: e.word("editor.home.make"), Body: true}} {
			if w := e.homeWidth(b.Caption) + homeEntryGap; free-w >= 2*homeLineLeast {
				free -= w
				buttons = append(buttons, b)
			}
		}
	}
	marks := 0
	for _, m := range h.marks {
		marks += e.homeWidth(m.caption()) + homeEntryGap
	}
	line := popupBarEntry{Index: homeLine, Caption: h.name, Line: true, Ink: editorGold}
	if room := max(free-marks, min(max(free/3, homeLineLeast), free)); e.homeWidth(h.name) > room {
		line.Caption, line.Tip = e.homeClip(h.name, room), h.name
	}
	free -= e.homeWidth(line.Caption)
	shown := len(h.marks)
	if marks > free {
		shown = 0
		left := free - e.homeWidth(fmt.Sprintf(e.word("editor.marks.more"), len(h.marks))) - homeEntryGap
		for _, m := range h.marks {
			if left -= e.homeWidth(m.caption()) + homeEntryGap; left < 0 {
				break
			}
			shown++
		}
	}
	for i, m := range h.marks[:shown] {
		b := popupBarEntry{Index: homeMarkEntry + i, Caption: m.caption(), Body: true}
		if m.refused {
			b.Ink = editorWarning
		}
		state.Entries = append(state.Entries, b)
	}
	if rest := h.marks[shown:]; len(rest) > 0 {
		var names []string
		for _, m := range rest {
			names = append(names, m.name)
		}
		b := popupBarEntry{Index: homeMore, Caption: fmt.Sprintf(e.word("editor.marks.more"), len(rest)), Line: true, Ink: h.stateInk, Tip: strings.Join(names, ", ")}
		state.Entries = append(state.Entries, b)
	}
	home := popupBarGroup{Entries: append([]popupBarEntry{line}, buttons...)}
	bar.Groups = []popupBarGroup{modes, home}
	if len(state.Entries) > 0 {
		bar.Groups = append(bar.Groups, state)
	}
	return bar
}

// homeRowLayout is the row laid out through the bar element.
func (e *MapEditor) homeRowLayout() popupLayout {
	bounds, h := e.homeRowRect(), e.homeNow()
	var key strings.Builder
	fmt.Fprint(&key, h.open, h.modMode, h.toMod, h.name, "\x00", h.state, h.stateInk)
	for _, m := range h.marks {
		fmt.Fprint(&key, "\x00", m.name, m.refused)
	}
	return barLayoutOf(e.stripSpecOf(&e.strips[stripHome], bounds, key.String(), "", func() popupSpec {
		return barSpec(e.homeBar(h, bounds.Dx()), bounds)
	}))
}

func (e *MapEditor) homeRowActs() popupActs {
	return popupActs{Parts: popupParts{popupBarCellPart: func(c popupPress) { e.homeAct(c.n) }}}
}

// homeAct is a press on the row's entry n: the switch shows its mode, a mark
// shows the thing it names, a refused one and the state of a failed save the
// window that says why.
func (e *MapEditor) homeAct(n int) {
	if n == homeMapMode || n == homeModMode {
		if e.homeNow().open {
			_ = e.showMode(n == homeModMode)
		}
		return
	}
	marks := e.homeMarks()
	switch n {
	case homeAddMod:
		_ = e.askToMod("")
	case homeMakeMod:
		_ = e.askMakeMod()
	case homeSaveLine:
		e.showSaveResult()
	}
	if n < homeMarkEntry || n-homeMarkEntry >= len(marks) {
		return
	}
	m := marks[n-homeMarkEntry]
	if m.refused && len(e.saveStatus.left) > 0 {
		e.showSaveResult()
		return
	}
	if m.doc != nil {
		e.showMap(max(0, slices.Index(e.openDocs(), m.doc)))
		return
	}
	if e.openModWindow() != nil {
		return
	}
	if page, ok := e.modPageOf(m.page); ok {
		e.showModPage(page)
	}
}

// modPageOf is the place of the shown mod page named name.
func (e *MapEditor) modPageOf(name string) (int, bool) {
	for _, page := range e.modPages() {
		if name != "" && pageRule(page).name == name {
			return page, true
		}
	}
	return 0, false
}

// leftReport is the parts save n left out as a driver reads them.
func (e *MapEditor) leftReport(n saveNotice) []map[string]string {
	left := []map[string]string{}
	for _, p := range n.left {
		left = append(left, map[string]string{"name": e.leftName(p), "why": e.mcpDisplay(p.Why)})
	}
	return left
}

// homeReport is the row as a driver reads it.
func (e *MapEditor) homeReport() map[string]any {
	h := e.homeNow()
	out := map[string]any{"text": h.name, "mod": h.mod, "state": h.state, "mode": e.modeName()}
	unsaved := []string{}
	for _, m := range h.marks {
		unsaved = append(unsaved, m.name)
	}
	out["unsaved"] = unsaved
	if e.saveRefused() {
		out["left"], out["recovery"] = e.leftReport(e.saveStatus), e.saveStatus.copy
	}
	if e.doc != nil {
		out["map"] = e.homeMapName(e.doc)
	}
	if kept := e.saveStatus.kept; kept != "" {
		out["replaced"] = kept
	}
	return out
}
