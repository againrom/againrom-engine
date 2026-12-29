package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strings"
	"time"

	"againrom/pkg/namefold"
	"againrom/pkg/pathdialog"
	"againrom/pkg/render/text"
	"againrom/pkg/render/textfit"
	"againrom/pkg/render/textsmooth"
	"againrom/pkg/words"

	"github.com/hajimehoshi/ebiten/v2"
)

// The editor window's chrome: a top bar, a one-line status strip and the
// popups over the map. The map fills the window between the bar and the
// strip. Every popup is built by layoutPopup and drawn by drawPopup; the bar's
// two menus are drop-downs over the shared list model.

// editorPopupID names a popup of the window.
type editorPopupID uint8

const (
	popNone editorPopupID = iota
	popList
	popObject
	popPrompt
	popMenu
	popBar
	popStatus
	popArea    // a trigger area's label on the map
	popTree    // the left side panel's tree of the map
	popReport  // the bottom panel while it shows no report, or its strip
	popToolbar // the toolbar over the map
	popMapTabs // the strip of the open maps' tabs
	popHome    // the home row under the top bar
	popLegend
	popServer // the MCP server connection window
	popCount
)

// editorChrome is the chrome's state: the fonts, where each popup stands, the
// list popup's model, the open menu and a press in progress.
type editorChrome struct {
	// triggerDetails is the trigger, plus one, whose popup shows the pair
	// view instead of the wizard; 0 shows the wizard.
	triggerDetails int
	// fresh is the one-click trigger whose first Apply joins its add's
	// history entry, while its wizard session lasts and no save stands
	// between.
	fresh freshTrigger
	// formAgreed is set once the author agreed to extend the open map's
	// script; the question is asked once per opened map.
	formAgreed bool
	// dropSel is the drop zone, plus one, the drop tool has selected.
	dropSel                int
	body                   *editorFace
	cardFont               *editorFace
	book                   words.Book
	hasBook                bool
	commandWords           [8]string
	listShown              bool
	objectHidden           bool
	unitSummaryOpen        bool                    // the unit window is in its small view
	places                 [popCount]popupStanding // where each movable popup stands, its size and its policy: the placement store
	model                  *Picker
	modelKey               string
	modelSync              int
	menu                   string
	menuModel              *Picker
	drag                   editorPopupID
	dragFrom               image.Point
	cursorShape            ebiten.CursorShapeType // the pointer shape last set on the window
	dragEdge               popupEdge              // the border a resize drag holds; zero is a move
	dragCard               int                    // the card row, plus one, a drag holds by its grip; zero is none
	uiDown                 bool
	carry                  *popupCarry // the press a drop rule carries, nil for none
	buttonPress            buttonPress
	scroll                 editorScroll
	objectTop              int
	modNotesTop            int         // the first of the window's notes records shown
	modNotesMore           int         // the last top record the notes scroll to; 0 when all show
	graphAt, graphFrom     image.Point // the graph sheet's point W shows, and where a drag last held it
	canvasMoved            bool        // the graph canvas moved since the chrome was last composed
	chromeObj              chromeObject
	chromeWhole            bool // the chrome is always composed whole, never in a region
	chromeCanvasFrames     int
	chromePartFrames       int
	chromeComposes         int       // the chrome compositions drawn, for the tests that count them
	graphHeld              bool      // a drag holds the graph's sheet
	graphKept              graphKeep // the canvas built of the graph page last drawn
	graphBuilds            int       // the canvases built, for the tests that count them
	wrapKept               wrapKept  // the mod window's notes and captions, broken to their width
	barRects               barRectsKeep
	graphLink              bool
	graphAdd               bool
	pressDouble            bool // the last press was the second of a double click
	graphLegendChoice      graphLegendState
	graphMission           int
	graphPicked            bool // the fields are the host's selected town or hand-out
	objectWheel, listWheel float64
	clicks                 doubleClick
	lastRow                int
	view                   editorView
	pointer                image.Point
	pointerOK              bool
	hoverCell              image.Point
	hoverOK                bool
	chromeImage            *ebiten.Image
	passInk                *ebiten.Image // the passability fills' one white pixel
	obj                    objectEdit
	objectLoads            uint64 // how many times obj was read from the host: a host edit has it read again
	groupSel               editorGroup
	exitAsked              bool
	saveNote, saveNoteFor  string           // the status line's account of the last save, and the source it is for
	saveStatus             saveNotice       // the status line's notice of a save
	saveClock              func() time.Time // the time the written notice is stamped and read by; time.Now when nil
	saveDeferred           func() error     // the write a window frame waits on, so the writing notice is drawn first
	deferSaves             bool             // set while the window's own update runs: a save waits one frame
	saveThen               *leaveStep       // the step a Save As asked from the question runs once saved
	objectBack             []objectPlace
	unitBook               unitBookView // the spell book window over a unit window
	messagePage            uint32
	messageNew             InspectionMessageOwner // where a new message is named, while messagePage is NewMessagePage
	// messageFor is the trigger action the dialog editor was opened for,
	// nil for any other route; messageFrom is the page that action names,
	// NewMessagePage for none.
	messageFor  *InspectionMessageOwner
	messageFrom uint32
	// tip is the hover tooltip over a palette's grid cells.
	tip editorTip
}

// editorView is the Layers menu's and the grid button's switches over the
// map's annotations.
type editorView struct {
	hideDrops, hideFootprints, hideIssues, grid, hideAreas bool
	passability, hideBorder                                bool
	heights                                                bool // the height numbers at the cell corners
	playerColours                                          bool // each owned unit and structure under its player's colour
}

// SetBodyFont sets the plain font of rows, labels, values and report text.
// Titles, the top bar and headings keep the editor's first font.
func (e *MapEditor) SetBodyFont(f *text.Font) {
	e.body = e.face(f)
}

func (e *MapEditor) SetCardFont(f *text.Font) { e.cardFont = e.face(f) }

// SetWords sets the word table the editor's own words are read from.
func (e *MapEditor) SetWords(b words.Book) { e.book, e.hasBook = b, true }

func (e *MapEditor) SetCommandWords(w [8]string) { e.commandWords = w }

func (e *MapEditor) bodyFont() *editorFace {
	if e.body != nil {
		return e.body
	}
	return e.font
}

// word is the editor's word of id in the editor's language, in the font's
// encoding.
func (e *MapEditor) word(id string) string {
	return e.plainWord(id)
}

// plainWord is the editor's word of id as UTF-8 text, for text the map keeps.
func (e *MapEditor) plainWord(id string) string {
	return e.editorBook().Text(id)
}

// editorBook is the word table of the editor's language.
func (e *MapEditor) editorBook() words.Book {
	if !e.hasBook {
		return words.For("")
	}
	return e.book
}

// barRowHeight is the height of one row of the top bar and of the status
// strip.
func (e *MapEditor) barRowHeight() int {
	return max(fontHeight(e.font, 15), fontHeight(e.bodyFont(), 15)) + 10
}

// barHeight is the height of the top bar with the home row under it.
func (e *MapEditor) barHeight() int {
	return e.homeRowRect().Max.Y
}

type barRectsKey struct {
	window     image.Point
	font, body *editorFace
	book       words.Book
	hasBook    bool
	tabs       bool
	floats     bool
	hidden     bool
	tools      int
}

type barRectsKeep struct {
	key         barRectsKey
	held        bool
	top, docked image.Rectangle
}

func (e *MapEditor) barRectsNow() barRectsKey {
	return barRectsKey{window: e.window, font: e.font, body: e.bodyFont(), book: e.book, hasBook: e.hasBook,
		tabs: len(e.openMaps) >= 2, floats: e.toolbarFloats(), hidden: !e.toolbarUp(), tools: len(toolButtons)}
}

func (e *MapEditor) barRectsOf() *barRectsKeep {
	key := e.barRectsNow()
	k := &e.barRects
	if !k.held || k.key != key {
		*k = barRectsKeep{key: key, held: true}
		k.top = e.topBarLayout().Rect
		k.docked = e.dockedToolbarLayout().Rect
	}
	return k
}

// mapArea is the window rectangle the map fills: the window between the
// toolbar and the status strip, less the side panels and the bottom panel.
func (e *MapEditor) mapArea() image.Rectangle {
	return e.edgesOf().area
}

// MapRect is the window rectangle the map fills, between the toolbar, the
// panels and the status strip: a headless driver aims at cells inside it.
func (e *MapEditor) MapRect() image.Rectangle { return e.mapArea() }

// mapBottom is the map's and the side panels' bottom edge: the status
// strip's top.
func (e *MapEditor) mapBottom(top int) int {
	return max(top+1, e.window.Y-e.barRowHeight())
}

func (e *MapEditor) statusRect() image.Rectangle {
	return image.Rect(0, e.mapBottom(e.toolbarRect().Max.Y), e.window.X, e.window.Y)
}

// barEntry is one entry of the top bar.
type barEntry struct {
	key, label string
	menu       bool
	field      bool
	disabled   bool
	on         bool
	rect       image.Rectangle
}

func (e *MapEditor) topBarEntries(l popupLayout) []barEntry {
	entries := make([]barEntry, 0, len(l.Bar.Cells))
	mode := e.barWindow()
	for _, cell := range l.Bar.Cells {
		k := barKeys[cell.Index]
		entries = append(entries, barEntry{key: k.key, label: cell.Caption, menu: k.menu, rect: cell.Rect,
			on: !k.menu && k.key == mode, disabled: e.barDisabled(k)})
	}
	return entries
}

func (e *MapEditor) barDisabled(k barKey) bool {
	if k.menu {
		return false
	}
	if e.modMode() {
		return true
	}
	switch k.key {
	case "objects", "trees":
		return e.brushHost() == nil
	case "panel":
		_, ok := e.mapPanel()
		return !ok
	default:
		return e.doc == nil
	}
}

// rowWhy says why the closed row key, of a menu, the toolbar or the top bar,
// cannot act now, in one line.
func (e *MapEditor) rowWhy(key string) string {
	switch {
	case e.modMode() && !modModeKeys[key]:
		return e.word("editor.why.mapmode")
	case key == "undo":
		return e.word("editor.why.undo")
	case key == "redo":
		return e.word("editor.why.redo")
	case key == "savemod":
		return e.word("editor.home.nomod")
	case e.doc == nil:
		return e.word("editor.why.nomap")
	case e.catalog:
		return e.word("editor.why.list")
	case key == "tomod" || key == "makemod":
		if mod := e.homeMod(); mod != "" {
			return fmt.Sprintf(e.word("editor.why.inmod"), mod)
		}
	}
	return e.word("editor.why.map")
}

// barTips is the top bar with the reason of each closed entry as its tip.
func (e *MapEditor) barTips() popupLayout {
	l := e.topBarLayout()
	l.Bar.Cells = slices.Clone(l.Bar.Cells)
	for i := range l.Bar.Cells {
		cell := &l.Bar.Cells[i]
		if k := barKeys[cell.Index]; e.barDisabled(k) {
			cell.Tip = e.rowWhy(k.key)
		}
	}
	return l
}

// menuTip is the reason of the closed row under p of the open menu, and the
// row.
func (e *MapEditor) menuTip(p image.Point) (string, image.Rectangle, bool) {
	b, ok := e.openMenuEntry()
	if !ok {
		return "", image.Rectangle{}, false
	}
	d := e.menuDropdown(b, true)
	row, on := d.rowAt(e.font, p)
	items := e.menuItems(e.menu)
	if !on || row >= len(items) || !items[row].off {
		return "", image.Rectangle{}, false
	}
	top, _ := d.List.Visible()
	return e.rowWhy(items[row].key), d.listBox(e.font).Row(row - top), true
}

func (e *MapEditor) barEntries() []barEntry {
	return e.topBarEntries(e.topBarLayout())
}

// barKey is one top bar entry as data: its key, its word, whether it opens
// a menu and whether it belongs against the right edge.
type barKey struct {
	key, labelWord string
	menu, right    bool
}

// barKeys places File and the panels at the left, the three utility menus
// at the right. Every menu reads the command table.
var barKeys = barKeyRows()

func barKeyRows() []barKey {
	rows := []barKey{
		{key: "file", labelWord: "editor.bar.file", menu: true},
		{key: "panel", labelWord: "editor.bar.map"},
	}
	for _, c := range editorCategories {
		rows = append(rows, barKey{key: c.key, labelWord: c.word})
	}
	return append(rows,
		barKey{key: "objects", labelWord: "editor.bar.objects"},
		barKey{key: "trees", labelWord: "editor.bar.trees"},
		barKey{key: "tools", labelWord: "editor.bar.tools", menu: true, right: true},
		barKey{key: "view", labelWord: "editor.bar.view", menu: true, right: true},
		barKey{key: "window", labelWord: "editor.bar.window", menu: true, right: true},
	)
}

func (e *MapEditor) topBarLayout() popupLayout {
	bounds := image.Rectangle{Max: e.window}
	return barLayoutOf(e.stripSpecOf(&e.strips[stripTop], bounds, "", "", func() popupSpec {
		const inset, pad = 4, 3
		bar := popupBar{Strip: true, Height: e.barRowHeight() - 2*pad, Inset: inset, Pad: pad, GroupGap: inset, CompactText: true}
		entries := make([]popupBarEntry, len(barKeys))
		bar.Groups = make([]popupBarGroup, len(barKeys))
		for i, k := range barKeys {
			entries[i] = popupBarEntry{Index: i, Caption: e.word(k.labelWord), Menu: k.menu}
			bar.Groups[i] = popupBarGroup{Right: k.right, Entries: entries[i : i+1]}
		}
		return barSpec(bar, bounds)
	}))
}

// controlBarRect is the window rectangle of a bar entry, such as file or panel.
func (e *MapEditor) controlBarRect(key string) (image.Rectangle, bool) {
	for _, b := range e.barEntries() {
		if b.key == key {
			return b.rect, true
		}
	}
	return image.Rectangle{}, false
}

// controlMenuRowRect is the window rectangle of row n of the open menu.
func (e *MapEditor) controlMenuRowRect(n int) (image.Rectangle, bool) {
	b, ok := e.openMenuEntry()
	if !ok || n < 0 || n >= len(e.menuItems(b.key)) {
		return image.Rectangle{}, false
	}
	d := e.menuDropdown(b, true)
	if !d.Open {
		return image.Rectangle{}, false
	}
	top, count := d.List.Visible()
	if n < top || n >= top+count {
		return image.Rectangle{}, false
	}
	return d.listBox(e.font).Row(n - top), true
}

// controlListRowRect is the window rectangle of row n of the open list popup, when
// that row is shown.
func (e *MapEditor) controlListRowRect(n int) (image.Rectangle, bool) {
	s, ok := e.listSpec()
	if !ok || e.model == nil || s.List == nil {
		return image.Rectangle{}, false
	}
	top, count := e.model.Visible()
	if n < top || n >= top+count {
		return image.Rectangle{}, false
	}
	return layoutPopup(s, e.font, e.bodyFont()).List.Row(n - top), true
}

// controlListButtonRect is the window rectangle of button k of row n above the open
// list popup's list: the brush list's size and shape buttons.
func (e *MapEditor) controlListButtonRect(n, k int) (image.Rectangle, bool) {
	s, ok := e.listSpec()
	if !ok {
		return image.Rectangle{}, false
	}
	for _, r := range layoutPopup(s, e.font, e.bodyFont()).Rows {
		if r.Index == n && k >= 0 && k < len(r.Buttons) {
			return r.Buttons[k], true
		}
	}
	return image.Rectangle{}, false
}

// OpenWindows lists the open menu, prompt, record and list windows in that order.
func (e *MapEditor) OpenWindows() []string {
	var out []string
	if _, ok := e.openMenuEntry(); ok {
		out = append(out, "menu")
	}
	if _, ok := e.promptSpec(); ok {
		out = append(out, "prompt")
	}
	if _, _, ok := e.objectSpec(); ok {
		out = append(out, "object")
	}
	if _, ok := e.listSpec(); ok {
		out = append(out, "list")
	}
	return out
}

func (e *MapEditor) ListRowCount() int {
	if s, ok := e.listSpec(); ok && s.List != nil {
		return s.List.Len()
	}
	return 0
}

// controlFieldRect is the window rectangle of the control of field n of the object
// popup, when that row is shown.
func (e *MapEditor) controlFieldRect(n int) (image.Rectangle, bool) {
	return e.fieldControlRect(n, -1)
}

func (e *MapEditor) controlFieldChoiceRect(n, choice int) (image.Rectangle, bool) {
	return e.fieldControlRect(n, choice)
}

func (e *MapEditor) fieldControlRect(n, choice int) (image.Rectangle, bool) {
	s, _, ok := e.objectSpec()
	if !ok || n < 0 || n >= len(e.obj.fields) {
		return image.Rectangle{}, false
	}
	for _, r := range layoutPopup(s, e.font, e.bodyFont()).Rows {
		if r.Index == e.fieldRow(n) {
			if choice >= 0 {
				if s.Rows[r.Index].Kind != popupDirection || choice >= len(r.Buttons) {
					return image.Rectangle{}, false
				}
				return r.Buttons[choice], true
			}
			if r.Control.Empty() && len(r.Buttons) > 0 && e.obj.fields[n].Action {
				// An action field is a plain button: its control is that button.
				return r.Buttons[0], true
			}
			return r.Control, true
		}
	}
	if choice < 0 && e.obj.fields[n].Action {
		// A page that lists its things puts the action fields on one head
		// row, each button running its field's key.
		for _, r := range layoutPopup(s, e.font, e.bodyFont()).Rows {
			if k := slices.Index(e.obj.modKeys[r.Index], e.obj.fields[n].Key); k >= 0 && k < len(r.Buttons) {
				return r.Buttons[k], true
			}
		}
	}
	return image.Rectangle{}, false
}

func (e *MapEditor) controlObjectSectionRect(section string) (image.Rectangle, bool) {
	s, _, ok := e.objectSpec()
	i := map[string]int{"identity": 0, "equipment": 1, "inventory": 2, "stats": 3}[section]
	if !ok || len(s.Tabs) != 4 {
		return image.Rectangle{}, false
	}
	return layoutPopup(s, e.font, e.bodyFont()).Tabs[i], true
}

// controlGroupMemberRect is the window rectangle of member row n of the group
// popup, when that row is shown, laid out where objectSpec stands the popup.
func (e *MapEditor) controlGroupMemberRect(n int) (image.Rectangle, bool) {
	_, links, ok := e.groupSpec()
	if !ok || n < 0 || n >= len(e.groupSel.members) {
		return image.Rectangle{}, false
	}
	s, _, _ := e.objectSpec()
	row := slices.Index(links, -(e.groupSel.members[n] + 1))
	if row < 0 {
		return image.Rectangle{}, false
	}
	for _, r := range layoutPopup(s, e.font, e.bodyFont()).Rows {
		if r.Index == row {
			return r.Rect, true
		}
	}
	return image.Rectangle{}, false
}

// menuItem is one row of a bar menu; a row with no key is a heading. A
// disabled row does nothing.
type menuItem struct {
	key, label string
	off        bool
	act        func()
}

// markWord is a switch's caption: its CheckText mark, then id.
func markWord(on bool, id string) string {
	return CheckSpec{On: on, Style: CheckText}.Mark() + id
}

// menuItems is the rows of bar menu menu, every menu taking them from the
// toolbar's table in table order, with a heading row over a row that names
// one and a rule row over a row that asks for one: a row reads as its
// button's tip, a tool or switch row carries the mark while its button shows
// on, and a row is disabled while its action would do nothing.
func (e *MapEditor) menuItems(menu string) []menuItem {
	if menu == searchKey {
		items := e.searchItems()
		if e.canSearchTexts() {
			items = append(items, menuItem{key: searchKey, label: e.word("editor.texts.replace")})
		}
		return items
	}
	var out []menuItem
	for _, t := range e.toolStates() {
		if t.menu != menu {
			continue
		}
		if t.ruleBefore {
			out = append(out, menuItem{})
		}
		if t.headingWord != "" {
			out = append(out, menuItem{label: e.word(t.headingWord)})
		}
		label := e.toolWord(t.toolButton)
		if t.note != nil {
			if note := t.note(e); note != "" {
				label += ": " + note
			}
		}
		if t.kind != toolAction {
			label = markWord(t.shown, label)
		}
		out = append(out, menuItem{key: t.key, label: label, off: t.closed})
	}
	return out
}

// menuDropdown is the open menu as a drop-down anchored on its bar entry,
// whose list ends inside the window and is wide enough for its longest row;
// a disabled row draws in the hint ink and cannot be chosen.
func (e *MapEditor) menuDropdown(entry barEntry, open bool) dropdown {
	d := dropdown{Rect: entry.rect, Text: entry.label, Fill: editorPanel, Ink: editorPaper, Disabled: entry.disabled, Press: &e.buttonPress, Button: !entry.field, ButtonRows: true, ListOnly: entry.field}
	if entry.field {
		d.Ink = editorLight
	}
	if open && e.menu == entry.key {
		items := e.menuItems(entry.key)
		rows := make([]PickerRow, len(items))
		for i, it := range items {
			rows[i] = menuPickerRow(it)
		}
		if e.menuModel == nil {
			e.menuModel = NewPicker(rows)
		}
		e.menuModel.SetRows(rows)
		d = e.fitMenuList(d, e.menuModel, entry.field)
	}
	return d
}

// fitMenuList gives a bar menu every row it has; fitList cuts that to the
// room the window leaves, and only then does the list scroll.
func (e *MapEditor) fitMenuList(d dropdown, list *Picker, search bool) dropdown {
	limit := list.Len()
	if search {
		limit = searchRows
	}
	d.Open, d.List = list.Len() > 0, list
	return d.fitList(image.Rectangle{Max: e.window}, e.bodyFont(), 0, limit)
}

func menuPickerRow(item menuItem) PickerRow {
	row := PickerRow{Text: item.label, Choosable: item.key != "" && !item.off}
	switch {
	case item.key == "":
		row.Heading, row.Ink = true, editorGold
	case item.off:
		row.Ink = popupHintInk
	}
	return row
}

// chooseMenuRow takes row of the open menu: a search hit, or an item that is
// neither a heading nor disabled.
func (e *MapEditor) chooseMenuRow(row int) {
	if e.menu == searchKey {
		e.chooseHit(row)
		return
	}
	items := e.menuItems(e.menu)
	if row < len(items) && items[row].key != "" && !items[row].off {
		e.menuAct(items[row].key)
	}
}

// openMenuEntry is the bar entry of the open menu.
func (e *MapEditor) openMenuEntry() (barEntry, bool) {
	if e.menu == "" {
		return barEntry{}, false
	}
	if e.menu == searchKey && e.searchTyping() {
		return e.searchEntry(), true
	}
	for _, b := range e.barEntries() {
		if b.menu && b.key == e.menu {
			return b, true
		}
	}
	return barEntry{}, false
}

// toggleMenu opens menu key, or closes it when it is open.
func (e *MapEditor) toggleMenu(key string) {
	e.endFieldTyping()
	if e.menu == key {
		e.menu = ""
		return
	}
	e.menu = key
	e.menuModel = nil
}

// barAct is what a bar entry does.
func (e *MapEditor) barAct(key string) {
	if key == searchKey {
		_ = e.keySearch(key)
		return
	}
	e.endFieldTyping()
	for _, k := range barKeys {
		if k.key == key && k.menu {
			e.toggleMenu(key)
			return
		}
	}
	if e.barWindow() == key {
		e.closeBarWindow()
		return
	}
	if !e.closeBarWindow() {
		return
	}
	set, remembered := e.barSets[key]
	delete(e.barSets, key)
	switch key {
	case "objects", "trees":
		e.objectBrush(key == "trees")
	case "panel":
		e.menuAct(key)
	default:
		if c, ok := categoryByKey(key); ok {
			e.showRecords(c.filter)
		}
	}
	if remembered {
		e.restoreBarWindows(set)
	}
}

// menuAct is what a menu row does.
func (e *MapEditor) menuAct(key string) {
	e.menu = ""
	e.endFieldTyping()
	switch key {
	case "records":
		e.showRecords(0)
	case "panel":
		if _, ok := e.mapPanel(); ok {
			e.leave(leaveDrag | leavePick)
			e.openPanel()
		}
	case "catalog":
		_ = e.showCatalog()
	case "recentmaps", "recentmods":
		e.ShowRecentList(key == "recentmods")
	case "newmod":
		_ = e.askNewGame(true)
	case "openmod":
		e.askOpenMod()
	case "tomod":
		_ = e.askToMod("")
	case "makemod":
		_ = e.askMakeMod()
	case "saveto":
		if e.editable() {
			_ = e.applyWindowDraft()
			e.askPath(pathdialog.SaveFile)
		}
	case "drops":
		e.view.hideDrops = !e.view.hideDrops
	case "footprints":
		e.view.hideFootprints = !e.view.hideFootprints
	case "issues":
		e.view.hideIssues = !e.view.hideIssues
	case "grid":
		e.view.grid = !e.view.grid
	case "passview":
		e.view.passability = !e.view.passability
	case "border":
		e.view.hideBorder = !e.view.hideBorder
	case "brush.terrain", "brush.height", "brush.objects", "brush.passability", "brush.bridge":
		for mode, r := range brushModes {
			if r.menu == key && key != "" {
				e.chooseBrush(brushMode(mode))
			}
		}
	case "areas":
		e.view.hideAreas = !e.view.hideAreas
	case "toolbar":
		e.toggleToolbar()
	case textsInsideKey:
		e.switchTextsInside()
	case "select":
		if e.pick == pickArea || e.pick == pickTrapArea {
			e.leave(leavePick)
		}
		e.chooseBrush(brushOff)
	case "newtrigger":
		e.addNow(KindTrigger)
	case "copytrigger":
		e.copySelectedTrigger()
	default:
		if e.Key(key) == ebiten.Termination {
			e.exitAsked = true
		}
	}
}

// ExitAsked reports that a menu row asked to close the editor; Update then
// ends the run.
func (e *MapEditor) ExitAsked() bool { return e.exitAsked }

// showRecords opens the list popup on the records filter shows. A record
// category's filter opens its palette by every route, its bar entry, its key
// and an MCP call, and leaves the side panels and the tree's branches as
// they are, also when the Players entry selects a record or the Scenario
// entry clears one.
func (e *MapEditor) showRecords(filter int) {
	if e.doc == nil {
		return
	}
	if c, ok := categoryOf(filter); ok {
		if e.openPalette(c) {
			e.chooseFirstOf(filter)
		}
		return
	}
	e.openRecords(filter)
}

// openPalette shows category c's palette in the list popup; a category
// whose palette holds nothing closes a shown palette instead. The selection
// stays as it is. It answers openRecords.
func (e *MapEditor) openPalette(c editorCategory) bool {
	if !e.openRecords(c.filter) {
		return false
	}
	if _, ok := e.listSpec(); !ok {
		e.listShown, e.filter = false, 0
	}
	return true
}

// openRecords opens the list popup on the records filter shows; false when
// the window of another bar entry keeps a refused draft.
func (e *MapEditor) openRecords(filter int) bool {
	c, category := categoryOf(filter)
	same := category && e.barWindow() == c.key
	if !same && !e.closeBarWindow() {
		return false
	}
	e.rememberListCancel("records")
	if !same {
		e.leave(leaveDrag | leavePick | leaveReport | leaveCatalog | leaveBrush)
	}
	e.message = ""
	e.filter, e.listShown = filter, true
	if category {
		e.barOwner = c.key
		delete(e.barSets, c.key)
	}
	return true
}

// chooseFirstOf is the selection the list of filter opens with. The Scenario
// entry clears the selected record, a trigger's included, and opens none: a
// trigger opens only from its own row. A pasted group stays selected, so Del
// still deletes it while the Scenario list shows.
func (e *MapEditor) chooseFirstOf(filter int) {
	if opened := recordWindows[filter].opened; opened != nil {
		opened(e)
	}
}

func (e *MapEditor) playersOpened() {
	if rows := e.recordsOf(editorPlayersFilter); len(rows) > 0 && !e.selectedIn(rows) {
		e.selectUnfollowed(rows[0])
	}
}

func (e *MapEditor) selectedIn(rows []int) bool {
	for _, r := range rows {
		if r == e.selected {
			return true
		}
	}
	return false
}

// listWindow is one kind of list window as data: the word of its title, what
// closing it leaves, its rows with the state's selected row (-1 when the
// model owns its selection), and the choice of row n, open on a second press.
// body adds what stands beside the list and buttons the button row's own;
// natural is a window as wide as what it holds. spec, when set, is the whole
// window of a kind with no list. A nil function is the common way.
type listWindow struct {
	word    string
	leave   exits
	rows    func(e *MapEditor) ([]PickerRow, int)
	choose  func(e *MapEditor, n int, open bool)
	body    func(e *MapEditor, s *popupSpec, m *Picker)
	buttons func(e *MapEditor, add buttonAdder)
	natural bool
	// dock, when set, stands the list in the restored bottom panel.
	dock *listDock
	spec func(e *MapEditor) popupSpec
	// title stands for word, bar is the window's bar entry and empty the
	// notes of a palette that holds nothing.
	title, bar func(e *MapEditor) string
	empty      func(e *MapEditor) []string
	// listed: the list shows now. start is a new list's row, step the wheel's.
	listed func(e *MapEditor) bool
	start  func(rows []PickerRow) int
	step   func(e *MapEditor, rows int)
	// fit sets the shown list rows and foot ends a window of natural width.
	fit, foot func(e *MapEditor, s *popupSpec)
	// grid is what the window places (placeGridOf), top its first shown row.
	grid func(e *MapEditor) (RecordKind, string, Palette, bool)
	top  func(e *MapEditor) *int
	// Of a records list: the choice it opens with, the arrow keys' move, the
	// help and the kind of record its own rows edit.
	opened func(e *MapEditor)
	arrows func(e *MapEditor, delta int)
	helps  helpScreen
	edits  RecordKind
}

type buttonAdder func(key, label string, off bool, act func())

// listWindows are the list windows by listKind; "" is none. recordWindows are
// the records list's by the category's filter; one without rows shows none.
var (
	listWindows   map[string]listWindow
	recordWindows map[int]listWindow
)

func init() {
	palette := listWindow{word: "editor.list.records", leave: leaveRecords, rows: (*MapEditor).recordListRows,
		choose: func(e *MapEditor, n int, _ bool) { e.recordChoose(n) }, body: placeBody("editor.place.help"), grid: (*MapEditor).recordGrid}
	records := palette
	records.natural = true
	structures, sacks, players, groups, spells, scenario := palette, palette, palette, records, records, records
	structures.empty = func(e *MapEditor) []string { return e.nothingPlaced(e.word("editor.palette.nostructures")) }
	sacks.body, groups.spec = placeBody("editor.bar.sacks.help"), (*MapEditor).groupsSpec
	players.body, players.opened, players.arrows = (*MapEditor).playersBody, (*MapEditor).playersOpened, (*MapEditor).stepPlayer
	players.helps, players.edits = screenPlayers, KindPlayer
	spells.body, spells.buttons = placeBody("editor.cast.palette.help"), (*MapEditor).cellSpellButtons
	spells.choose, spells.arrows = (*MapEditor).cellSpellChoose, (*MapEditor).stepPlayer
	scenario.body, scenario.buttons = (*MapEditor).scenarioBody, (*MapEditor).scenarioButtons
	scenario.rows = func(e *MapEditor) ([]PickerRow, int) { rows, _, sel := e.scenarioRows(); return rows, sel }
	scenario.choose, scenario.arrows = func(e *MapEditor, n int, _ bool) { e.scenarioChoose(n) }, (*MapEditor).stepPlayer
	scenario.opened = func(e *MapEditor) { e.selected = -1 }
	recordWindows = map[int]listWindow{1: palette, 2: structures, 3: sacks, editorPlayersFilter: players,
		editorGroupsFilter: groups, editorCellSpellsFilter: spells, editorScriptsFilter: scenario}
	for _, c := range editorCategories {
		w := recordWindows[c.filter]
		w.word, w.bar = c.word, func(*MapEditor) string { return c.key }
		if !c.listRecords && c.members != membersScripts {
			w.rows = nil
		}
		recordWindows[c.filter] = w
	}
	listWindows = map[string]listWindow{
		"": {leave: leaveRecords, bar: (*MapEditor).ownerBar},
		"catalog": {word: "editor.picker.title", leave: leaveCatalog, natural: true, rows: func(e *MapEditor) ([]PickerRow, int) {
			rows, _ := e.catalogRows()
			return rows, -1
		}, start: func(rows []PickerRow) int {
			if len(rows) > 1 && !rows[0].Choosable {
				return 1
			}
			return 0
		}, step: (*MapEditor).catalogStep, choose: (*MapEditor).catalogChoose, body: func(e *MapEditor, s *popupSpec, _ *Picker) {
			if e.doc == nil {
				s.TitleHelp = e.word("editor.picker.hint")
			}
		}, buttons: func(e *MapEditor, add buttonAdder) {
			add("open", e.word("editor.button.open"), false, e.catalogOpen)
			add("file", e.word("editor.button.file"), false, e.askOpenAny)
		}},
		"report": {word: "editor.side.report", leave: leaveReport, natural: true, dock: &reportDock, rows: (*MapEditor).reportListRows,
			choose: func(e *MapEditor, n int, _ bool) { e.selectFinding(n) },
			body:   (*MapEditor).reportBody, buttons: (*MapEditor).reportButtons, foot: (*MapEditor).reportFoot,
			title: (*MapEditor).reportTitle, bar: (*MapEditor).reportBar},
		"brush": {leave: leaveBrush, rows: (*MapEditor).brushListRows,
			choose: func(e *MapEditor, n int, _ bool) { e.brushRowClick(n) },
			body:   (*MapEditor).brushBody, buttons: (*MapEditor).brushButtons, fit: (*MapEditor).brushListFit,
			title:  func(e *MapEditor) string { return e.word(e.brushWindowOf().titleWord) },
			listed: func(e *MapEditor) bool { return e.brushWindowOf().list },
			bar:    func(e *MapEditor) string { return e.brushWindowOf().bar }, empty: (*MapEditor).brushEmpty, grid: (*MapEditor).brushGridKind,
			top: func(e *MapEditor) *int { return &e.place.brushTop }},
		"variables": {word: "editor.variables.title", leave: leaveRecords, rows: (*MapEditor).variableListRows,
			choose: func(e *MapEditor, n int, _ bool) { e.variablesChoose(n) },
			body:   (*MapEditor).variableTableSpec, buttons: (*MapEditor).variableButtons},
		"records": records,
		"recent":  {leave: leaveCatalog, spec: (*MapEditor).recentSpec, listed: func(*MapEditor) bool { return false }},
		"panel": {leave: leavePanel, spec: (*MapEditor).panelSpec, listed: func(*MapEditor) bool { return false },
			bar: func(*MapEditor) string { return "panel" }},
	}
}

func (e *MapEditor) shownList() listWindow { return e.listRow(e.listKind()) }

func (e *MapEditor) listRow(kind string) listWindow {
	if w, ok := recordWindows[e.filter]; ok && kind == "records" {
		return w
	}
	return listWindows[kind]
}

// rowEdited reports that the bar's window edits kind in its own rows.
func (e *MapEditor) rowEdited(kind RecordKind) bool {
	c, ok := categoryByKey(e.barWindow())
	return ok && recordWindows[c.filter].edits == kind
}

// closeList closes what the list popup shows.
func (e *MapEditor) closeList() {
	if e.selectedInRow() {
		e.objectHidden = true
	}
	if kind := e.listKind(); kind != "" {
		e.leave(listWindows[kind].leave)
	}
	e.releaseBarWindow()
}

// listKind is what the list popup shows: the recent list, the map picker, the report or
// script panel, the brush palette, the variables table, a records list,
// or nothing.
func (e *MapEditor) listKind() string {
	if e.modMode() {
		if e.report.open && !e.report.corner {
			return "report"
		}
		return ""
	}
	switch {
	case e.catalog && e.recentShown:
		return "recent"
	case e.catalog:
		return "catalog"
	case e.report.open && !e.report.corner:
		return "report"
	case e.brushActive() || e.prompt.kind == promptPlace && e.prompt.add != nil && e.prompt.add.brush && e.shownBrush().list == brushListObjects:
		return "brush"
	case e.listShown && e.doc != nil && e.filter == editorVariablesFilter:
		return "variables"
	case e.listShown && e.doc != nil:
		return "records"
	case e.panel && e.doc != nil:
		return "panel"
	}
	return ""
}

// catalogBlocks are the Map window's map blocks of a game in order: the heading
// word of each and the test that puts a row of the editor's map list under it.
// The one block builder adds them.
var catalogBlocks = []struct {
	word  string
	match func(EditorMap) bool
}{
	{word: "editor.picker.new", match: func(m EditorMap) bool { return ParseMapSource(m.Key).Kind == SourceNew }},
	{word: "editor.picker.single", match: func(m EditorMap) bool {
		return ParseMapSource(m.Key).Kind != SourceNew && !m.Multiplayer
	}},
	{word: "editor.picker.multi", match: func(m EditorMap) bool {
		return ParseMapSource(m.Key).Kind != SourceNew && m.Multiplayer
	}},
}

// catalogModBase tags a row of the Map window that opens a mod: a row whose
// maps value is catalogModBase less the mod's place opens that mod. A heading
// is -1 and a map of the open mod is -(n+2), both above the tag.
const catalogModBase = -1 << 16

// catalogModTarget is the maps value of the row that opens mod n.
func catalogModTarget(n int) int { return catalogModBase - n }

// catalogModOf reports the mod a maps value opens.
func catalogModOf(target int) (int, bool) {
	if target > catalogModBase {
		return 0, false
	}
	return catalogModBase - target, true
}

// catalogFolderBase tags the row that asks for the folder of listed game n: its
// maps value is catalogFolderBase less n, above every mod's.
const catalogFolderBase = -1 << 15

// catalogRows are the map picker's rows: the open mod's maps first, then for
// each game under their headings the new-map sizes, the single-player maps and
// the multiplayer maps, then under one heading the mods the editor can open.
// The second result maps a row to its map, counted over the games, -1 for a
// heading, below -1 for a map of the mod, catalogFolderBase or below for a
// game's folder and catalogModBase or below for a mod.
func (e *MapEditor) catalogRows() ([]PickerRow, []int) {
	var rows []PickerRow
	var maps []int
	// With a mod open its maps lead: row n of the mod's list is -(n+1).
	if list, ok := e.modMapList(); ok {
		rows, maps = append(rows, PickerRow{Text: e.word("editor.mod.maps")}), append(maps, -1)
		for n := range list.Choices {
			// A map of several roles gives each role after the first its own line.
			for k, part := range choiceLines(list, n) {
				if k == 0 {
					rows, maps = append(rows, PickerRow{Text: "  " + part, Choosable: true}), append(maps, -(n+2))
				} else {
					rows, maps = append(rows, PickerRow{Text: "      " + part}), append(maps, -1)
				}
			}
		}
	}
	label := func(m EditorMap) string {
		if s := ParseMapSource(m.Key); s.Kind == SourceNew { // under its heading a new map is its size: "32 x 32"
			return strings.Replace(s.Path, "x", " x ", 1)
		}
		return m.Label
	}
	shown := map[string]bool{}
	for _, m := range e.maps {
		shown[label(m)] = true
	}
	before := 0
	for n, g := range e.listedGames() {
		of, own := "", g.Game == e.gameNow()
		if g.Game != "" {
			of = e.gameHost.GameName(g.Game)
		}
		for _, b := range catalogBlocks {
			first := true
			for i, m := range g.Maps {
				if !b.match(m) {
					continue
				}
				if first {
					head := e.word(b.word)
					if of != "" {
						head = of + ": " + head
					}
					rows, maps = append(rows, PickerRow{Text: head}), append(maps, -1)
					first = false
				}
				text := label(m)
				if !own && shown[text] { // the game shown has a row of this text
					text += " (" + of + ")"
				}
				rows, maps = append(rows, PickerRow{Text: "  " + text, Choosable: true}), append(maps, before+i)
			}
		}
		before += len(g.Maps)
		if g.Missing {
			rows = append(rows, PickerRow{Text: of + ": " + e.word("editor.picker.nofolder")}, PickerRow{Text: "  " + e.word("editor.game.folder.choose"), Choosable: true})
			maps = append(maps, -1, catalogFolderBase-n)
		} else if g.Why != "" {
			rows, maps = append(rows, PickerRow{Text: of + ": " + g.Why}), append(maps, -1)
		}
	}
	// The mods the editor can open: each opens through the mod window's
	// open command, as a row of its start screen opens its mod.
	mods := e.openMods()
	if len(mods) > 0 {
		rows, maps = append(rows, PickerRow{Text: e.word("editor.picker.mods")}), append(maps, -1)
		for n, m := range mods {
			rows, maps = append(rows, PickerRow{Text: "  " + m.Label, Choosable: true}), append(maps, catalogModTarget(n))
		}
	}
	// Rows whose text two choosable rows share get their folder, and where
	// they still share it, their place among the shared rows.
	shared := map[string]int{}
	for _, r := range rows {
		if r.Choosable {
			shared[strings.TrimSpace(r.Text)]++
		}
	}
	seen := map[string]bool{}
	suffix := namefold.Suffix{Join: " [", End: "]", First: 2}
	for i := range rows {
		r := &rows[i]
		if !r.Choosable {
			continue
		}
		key := strings.TrimSpace(r.Text)
		if shared[key] < 2 {
			continue
		}
		switch target := maps[i]; {
		case target >= 0:
			m, _ := e.listedMap(target)
			if folder := mapSourceFolder(m.Key); folder != "" {
				r.Text += " (" + folder + ")"
			}
		default:
			if n, ok := catalogModOf(target); ok && n < len(mods) {
				if base := pathLast(mods[n].Path); base != "" {
					r.Text += " (" + base + ")"
				}
			}
		}
		key = strings.TrimSpace(r.Text)
		label := suffix.Free(key, func(s string) bool { return shared[s] == 1 || seen[s] })
		seen[label] = true
		if label != key {
			r.Text = "  " + label
		}
	}
	return rows, maps
}

// mapSourceFolder is the folder that tells a map row's shared text apart:
// scenario for an archive map, the folder of a path that has one, else none.
func mapSourceFolder(key string) string {
	src := ParseMapSource(key)
	switch src.Kind {
	case SourceScenario:
		return "scenario"
	case SourceLoose, SourceHost:
		if i := strings.LastIndexAny(src.Path, `/\`); i > 0 {
			return src.Path[:i]
		}
	}
	return ""
}

// pathLast is the last element of a path written with either separator.
func pathLast(p string) string {
	p = strings.TrimRight(p, `/\`)
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func (e *MapEditor) reportListRows() (rows []PickerRow, sel int) {
	for n, f := range e.report.rows {
		label := reportLabel(f)
		if len(e.report.goals) > 0 {
			label = e.goalText(e.report.goals[n])
		}
		rows = append(rows, PickerRow{Text: label, Choosable: true})
	}
	return rows, e.report.sel
}

func (e *MapEditor) brushListRows() (rows []PickerRow, sel int) {
	var terrains []BrushTerrain
	if e.shownBrush().list == brushListTerrain {
		terrains = e.brushTerrains()
	}
	for n, s := range e.brushRows() {
		row := PickerRow{Text: s, Choosable: true}
		if n < len(terrains) {
			row.Icon = terrains[n].Swatch
		}
		rows = append(rows, row)
	}
	return rows, e.brush.sel[e.brush.mode]
}

func (e *MapEditor) variableListRows() (rows []PickerRow, sel int) {
	for _, r := range e.variableTableRows() {
		rows = append(rows, PickerRow{Text: strings.Join(r.cells[:], "\t"), Choosable: true})
	}
	return rows, -1
}

func (e *MapEditor) recordListRows() (rows []PickerRow, sel int) {
	sel = -1
	for n, id := range e.rows() {
		text := e.recordSummary(id)
		if v, ok := e.scriptViewOf(id); ok && v.trigger != nil {
			text = fmt.Sprintf(e.word("editor.trigger.title"), v.index+1) + "  " + v.trigger.Name
		}
		rows = append(rows, PickerRow{Text: text, Choosable: true})
		if id == e.selected {
			sel = n
		}
	}
	return rows, sel
}

// recordSummary is a record's list row: kind and index, name, player and
// cell; a placed unit's name, which holds its cell, and player.
func (e *MapEditor) recordSummary(id int) string {
	r := e.doc.Records[id]
	s := fmt.Sprintf("%s #%d  %s", r.Kind, r.Index, r.Label)
	if r.Name != "" {
		s = r.Name
	}
	if r.Player > 0 {
		s += fmt.Sprintf("  P%d", r.Player)
	}
	if r.Spatial && r.Name == "" {
		s += fmt.Sprintf("  %d,%d", r.Cell.X, r.Cell.Y)
	}
	if r.Warning != "" {
		s = "! " + s
	}
	return s
}

func (e *MapEditor) listTitle(kind string) string {
	w := e.listRow(kind)
	if w.title != nil {
		return w.title(e)
	}
	return e.word(w.word)
}

func (e *MapEditor) reportTitle() string {
	if e.windowedResult() {
		return e.word("editor.side.report")
	}
	return e.report.note
}

// syncList brings the list model to the shown content: a new content gets a
// new model, a changed selection in the state moves the model's.
func (e *MapEditor) syncList(kind string, window int) *Picker {
	w := e.listRow(kind)
	rows, sel := w.rows(e)
	key := fmt.Sprintf("%s/%d/%t", kind, e.filter, e.doc == nil)
	if e.model == nil || key != e.modelKey {
		e.model, e.modelKey, e.modelSync = NewPicker(rows), key, -2
		if w.start != nil {
			e.model.Select(w.start(rows))
		}
	} else {
		e.model.SetRows(rows)
	}
	e.model.SetRowLimit(max(window, pickerVisible)).SetWindow(window)
	if sel != e.modelSync {
		e.modelSync = sel
		if sel >= 0 {
			e.model.Select(sel)
		}
	}
	return e.model
}

// listWindow is how many rows the list popup shows at this window size.
func (e *MapEditor) listWindow() int {
	if e.listDocked() && e.panels.dockRows > 0 {
		return e.panels.dockRows
	}
	if p := e.places[popList]; p.size != (image.Point{}) && p.fit > 0 {
		return p.fit
	}
	pitch := fontHeight(e.bodyFont(), 15) + listPitchExtra
	avail := e.mapArea().Dy() - 4*(fontHeight(e.bodyFont(), 15)+popupRowExtra) - 40 - e.heightModeGridHeight() - e.brushPlaceGridHeight() - e.terrainVariantGridHeight()
	return max(3, min(18, avail/pitch))
}

// visibleRows is the list popup's window in rows.
func (e *MapEditor) visibleRows() int { return e.listWindow() }

// popupBounds is where a floating window may stand: the window below the
// toolbar.
func (e *MapEditor) popupBounds() image.Rectangle {
	return image.Rect(0, e.toolbarRect().Max.Y, e.window.X, e.window.Y)
}

// popupRoom is the height a tall window sizes itself to: popupBounds above
// the status strip, so the person and mod windows at their places leave the
// status line in view at every window size.
func (e *MapEditor) popupRoom() image.Rectangle {
	b := e.popupBounds()
	b.Max.Y = max(b.Min.Y+1, e.mapArea().Max.Y)
	return b
}

func (e *MapEditor) listSpecBase() (popupSpec, bool) {
	kind := e.listKind()
	if kind == "" {
		return popupSpec{}, false
	}
	w := e.shownList()
	if w.spec != nil {
		return w.spec(e), true
	}
	// A record category's window is its palette: the tree lists the
	// category's records, so the popup keeps only what is not that list.
	// The Scenario palette lists its records too, as the tree does, under
	// New trigger.
	palette := e.paletteShown()
	var m *Picker
	if w.rows != nil && (w.listed == nil || w.listed(e)) {
		m = e.syncList(kind, e.listWindow())
	}
	natural := w.natural && !e.listDocked()
	s := popupSpec{Title: e.listTitle(kind), At: e.keptCorner(popList), Bounds: e.popupBounds(), Room: e.mapArea(), List: m, ListRows: e.listWindow(), NoteInk: editorPaper}
	if !natural {
		s.Width = e.popupWide(popList, 400)
	}
	if natural && m != nil && e.places[popList].size == (image.Point{}) {
		s.ListRows = min(s.ListRows, max(1, m.Len()))
		m.SetWindow(s.ListRows)
	}
	if m != nil {
		s.ListText, s.Acts.List = (listBox{HeadingFace: e.font}).captions(e.bodyFont(), m), e.listRowPress
	}
	for _, b := range e.listButtons() {
		s.button(b.label, b.off, b.act)
	}
	if w.body != nil {
		w.body(e, &s, m)
	}
	for _, note := range e.emptyPaletteNote() {
		e.addNote(&s, NoteInfo, e.noteHead(NoteInfo), note, 0)
	}
	if palette && (m == nil || m.Len() == 0) && len(s.Rows) == 0 && len(s.Notes) == 0 && len(s.Buttons) == 0 && s.Grid == nil {
		return popupSpec{}, false
	}
	return s, true
}

// reportBody keeps a column for the arms list's Open buttons.
func (e *MapEditor) reportBody(s *popupSpec, m *Picker) {
	switch {
	case len(e.report.goals) > 0:
		s.ListAside = 84
		s.Acts.First = func(c popupPress) bool { return e.goalPress(c.at) }
		s.TitleHelp = e.word("editor.arms.hint")
	case e.listDocked():
		e.addFindingNotes(s)
		if e.report.hint != "" {
			e.addNote(s, NoteHint, e.word("editor.notes.report"), e.report.hint, 0)
		}
	default:
		s.TitleHelp = e.report.hint
		if m.Len() > 0 && s.TitleHelp == "" {
			s.TitleHelp = e.word("editor.report.copyhint")
		}
		if e.report.outcome != "" {
			errs, warnings := CountFindings(e.report.rows)
			e.addNote(s, NoteInfo, e.word("editor.notes.report"), e.report.outcome, 0)
			e.addNote(s, NoteInfo, e.word("editor.notes.report"), fmt.Sprintf(e.word("editor.panel.reportvalue"), errs, warnings), 0)
		}
	}
}

// brushBody is what every brush window shows, brushWindowOf each as data.
func (e *MapEditor) brushBody(s *popupSpec, m *Picker) {
	w := e.brushWindowOf()
	s.Rows = e.brushPopupRows()
	for _, k := range w.helpWords {
		s.TitleHelp = strings.TrimSpace(s.TitleHelp + " " + e.word(k))
	}
	if pic, ok := e.brushPicture(); ok && m != nil {
		s.ListAside, s.ListPicture = brushPreviewW+popupPad, pic
	}
	if m != nil {
		// All the list's rows, never fewer than a sized window keeps.
		s.ListRows = min(s.ListRows, max(popupMinRows, m.Len()))
		m.SetWindow(s.ListRows)
	}
	note := ""
	if g, ok := e.forestGridSpec(); ok {
		s.Grid = g
		e.addNote(s, NoteInfo, e.noteHead(NoteInfo), fmt.Sprintf(e.word("editor.brush.forest.count"), len(e.forestTicked())), 0)
	} else if g, ok := e.heightModeGridSpec(); ok {
		s.Grid = g
	} else if g, ok := e.terrainVariantGridSpec(); ok {
		s.Grid = g
	} else if g, placing, ok := e.placeGridSpec(); ok {
		s.Grid, note = g, placing
		s.TitleHelp = strings.TrimSpace(s.TitleHelp + " " + e.word("editor.place.help"))
		if row, ok := e.placeOwnerRow(); ok {
			s.Rows = append(s.Rows, row)
		}
	}
	e.brushFit(s)
	if note != "" {
		e.addNote(s, NoteInfo, e.noteHead(NoteInfo), note, 0)
	}
}

// scenarioBody is the Scenario palette's help and the map's script notice.
func (e *MapEditor) scenarioBody(s *popupSpec, _ *Picker) {
	s.TitleHelp = e.word("editor.scripts.hint")
	if len(e.rows()) == 0 && e.doc.ScriptNotice != "" {
		e.addNote(s, NoteInfo, e.noteHead(NoteInfo), e.doc.ScriptNotice, 0)
	}
}

func (e *MapEditor) playersBody(s *popupSpec, _ *Picker) {
	if g, rows, ok := e.relationGridSpec(); ok {
		s.Grid, s.Rows, s.TitleHelp = g, rows, e.word("editor.players.help")
		e.relationFit(s)
	}
}

// placeBody is a palette's grid of what it places, with the rows and the
// switches that set the copies, under the help word.
func placeBody(help string) func(*MapEditor, *popupSpec, *Picker) {
	return func(e *MapEditor, s *popupSpec, _ *Picker) {
		g, note, ok := e.placeGridSpec()
		if !ok {
			return
		}
		s.Grid, s.TitleHelp = g, e.word(help)
		if row, ok := e.placeOwnerRow(); ok {
			s.Rows = append(s.Rows, row)
		}
		s.Rows = append(append(s.Rows, e.sackRows()...), e.castRows()...)
		if note != "" {
			e.addNote(s, NoteInfo, e.noteHead(NoteInfo), note, 0)
		}
		e.placeSwitch(s)
		e.placeRuinedSwitch(s)
	}
}

// brushListFit: a sized brush window shows no more rows than the list has;
// one nobody sized or dragged those that keep it above the map's bottom edge,
// since its rows and grid are more than listWindow allows for.
func (e *MapEditor) brushListFit(s *popupSpec) {
	m, p := s.List, e.places[popList]
	if p.size != (image.Point{}) {
		s.ListRows = min(s.ListRows, max(popupMinRows, m.Len()))
		m.SetRowLimit(max(s.ListRows, pickerVisible))
	} else if !p.slack {
		for s.ListRows > 3 && layoutPopup(*s, e.font, e.bodyFont()).Rect.Max.Y > s.Room.Max.Y {
			s.ListRows--
		}
	}
	m.SetWindow(s.ListRows)
}

func (e *MapEditor) reportFoot(s *popupSpec) {
	if len(e.report.goals) == 0 {
		e.addFindingNotes(s)
	}
}

func (e *MapEditor) listViewport(s popupSpec) popupSpec {
	w, m := e.shownList(), s.List
	if w.spec != nil {
		return s
	}
	s.At = e.keptCorner(popList)
	if s.Grid != nil && s.Grid.TopAt != nil && *s.Grid.TopAt != s.Grid.Top {
		g := *s.Grid
		g.Top = *g.TopAt
		s.Grid = &g
	}
	if m != nil && (e.places[popList].size != (image.Point{}) || e.listDocked()) {
		s.ListRows = e.listWindow()
		m.SetRowLimit(max(s.ListRows, pickerVisible)).SetWindow(s.ListRows)
	}
	counter := m != nil && m.Len() > 0
	if counter {
		s.Notes = append(s.Notes, "")
	}
	if m != nil && w.fit != nil {
		w.fit(e, &s)
	}
	if counter {
		top, n := m.Visible()
		s.Notes[len(s.Notes)-1] = fmt.Sprintf(e.word("editor.list.counter"), top+1, top+n, m.Len())
	}
	if w.natural && !e.listDocked() {
		e.fitListPopupWidth(popList, &s)
		if w.foot != nil {
			w.foot(e, &s)
		}
	}
	s.wrapNotes(advanceOf(e.bodyFont()))
	return s
}

func (e *MapEditor) fitListPopupWidth(id editorPopupID, s *popupSpec) {
	body := e.bodyFont()
	s.Width = min(s.Bounds.Dx(), e.popupWide(id, naturalWidth(s, e.font, body, 0)))
	s.wrapNotes(advanceOf(body))
}

// addFindingNotes puts the selected finding's text into s's notes as a
// warning in the check report's block.
func (e *MapEditor) addFindingNotes(s *popupSpec) {
	if lines := e.findingNotes(e.noteTextWidth(e.noteWidth(s.Width) + 8)); len(lines) > 0 {
		e.insertNoteLines(s, len(s.Notes), NoteWarning, e.word("editor.notes.report"), lines)
	}
}

// findingNotes is the selected finding's text, wrapped to width and cut at
// five lines; a key list row is its own text and gives none.
func (e *MapEditor) findingNotes(width int) []string {
	f, ok := e.selectedFinding()
	if !ok || f.Rule == keyListRule || f.Text == "" {
		return nil
	}
	lines := editorTextLines(e.bodyFont(), f.Text, width)
	if len(lines) > 5 {
		lines = append(lines[:4], e.continuedLine(lines[4], width))
	}
	return lines
}

// continuedLine is line with the mark that more text follows, fitted to
// width.
func (e *MapEditor) continuedLine(line string, width int) string {
	if font := e.bodyFont(); font != nil {
		return editorFit(font).Continued(line, width)
	}
	return line + textfit.Mark
}

// noteWidth is the width the list popup's note lines wrap at: the popup's,
// or while the list stands in the bottom panel the panel's width.
func (e *MapEditor) noteWidth(popupWidth int) int {
	if e.listDocked() {
		popupWidth = e.sidePanelRect(panelBottom).Dx()
	}
	return reportNoteWidth(popupWidth)
}

func reportNoteWidth(width int) int {
	return width - 2*popupPad - 8
}

// listButtons are the buttons of the shown list window, each with its act.
func (e *MapEditor) listButtons() []menuItem {
	var out []menuItem
	add := func(key, label string, off bool, act func()) {
		out = append(out, menuItem{key: key, label: label, off: off, act: act})
	}
	if w := e.shownList(); w.buttons != nil {
		w.buttons(e, add)
	}
	if _, ok := e.armedOwn(); ok {
		add("openinmod", e.word("editor.place.openinmod"), false, e.openInMod)
	}
	if row, ok := e.listAdd(); ok {
		add("add", e.word("editor.button.add"), false, func() { e.addNow(row.Kind) })
	}
	return out
}

func (e *MapEditor) brushButtons(add buttonAdder) {
	if e.forestOn() && len(e.forestKinds()) > 0 {
		add("forestclear", e.word("editor.brush.forest.clear"), len(e.forestTicked()) == 0, e.forestClear)
	}
}

func (e *MapEditor) reportButtons(add buttonAdder) {
	if _, ok := e.variableLabels(); ok && slices.ContainsFunc(e.report.rows, func(f InspectionFinding) bool { return f.Rule == RuleVariableCell }) {
		add("movevariables", e.word("editor.variables.move"), false, e.moveVariables)
	}
	if at := slices.IndexFunc(e.report.rows, func(f InspectionFinding) bool { return f.Rule == RulePlayerSight }); at >= 0 && e.editable() {
		add("giveowner", e.word("editor.owner.give"), false, func() { e.ownerAsk(e.report.rows[at].Records) })
	}
}

func (e *MapEditor) variableButtons(add buttonAdder) {
	if _, ok := e.variableLabels(); ok && e.doc.Script != nil {
		add("newvariable", e.word("editor.param.newvariable"), false, func() { e.askVariable(variablePrompt{fresh: true, into: -1}, e.freshVariable(-1), "") })
	}
}

func (e *MapEditor) cellSpellButtons(add buttonAdder) {
	add("traparea", e.word("editor.cast.area"), false, func() { _ = e.Key("traparea") })
	if e.selected >= 0 && e.selected < len(e.doc.Records) && e.doc.Records[e.selected].SetSize > 0 {
		add("delete", e.word("editor.cast.removeset"), false, func() { _ = e.Key("delete") })
	}
}

func (e *MapEditor) scenarioButtons(add buttonAdder) {
	if _, ok := e.script(); ok {
		add("drop", markWord(e.pick == pickDrop, e.word("editor.tools.dropzones")), false, func() { e.scriptKey("drop") })
	}
	add("newtrigger", e.word("editor.tool.newtrigger"), !e.addNowOpen(KindTrigger), e.newTrigger)
}

// placeRuinedSwitch is the Structures palette's one switch on popup s: the
// Ruined mark at the left end of its button row, set while copies are placed
// ruined.
func (e *MapEditor) placeRuinedSwitch(s *popupSpec) {
	if kind, _, ok := e.placeGridKind(); ok && kind == KindStructure {
		s.SwitchButton = markWord(e.place.ruined, e.word("editor.place.ruined"))
		s.Acts.Switch = func() { e.place.ruined = !e.place.ruined }
	}
}

// controlListButtonKeyRect is the window rectangle of the records list's button
// key ("drop", "add"): a headless driver presses it.
func (e *MapEditor) controlListButtonKeyRect(key string) (image.Rectangle, bool) {
	s, ok := e.listSpec()
	if !ok {
		return image.Rectangle{}, false
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	if key == "ruined" && s.SwitchButton != "" {
		return l.SwitchButton, true
	}
	for n, b := range e.listButtons() {
		if b.key == key && n < len(l.Buttons) {
			return l.Buttons[n], true
		}
	}
	return image.Rectangle{}, false
}

// listAdd is the kind the shown records list's Add button adds at once: a
// player on the Players list. Every other record is placed from its
// palette.
func (e *MapEditor) listAdd() (addKindRow, bool) {
	if _, ok := e.addHost(); !ok || e.listKind() != "records" {
		return addKindRow{}, false
	}
	if row, ok := e.addKindFor(e.filter); ok && row.OneClick {
		return row, true
	}
	return addKindRow{}, false
}

// listChoose acts on list row n: open a map, pick a finding or a brush row,
// or select a record and open its popup.
func (e *MapEditor) listChoose(n int, open bool) {
	if w := e.shownList(); w.choose != nil {
		w.choose(e, n, open)
	}
}

func (e *MapEditor) catalogChoose(n int, open bool) {
	_, maps := e.catalogRows()
	if n < 0 || n >= len(maps) || maps[n] == -1 {
		return
	}
	e.model.Select(n)
	if mod, ok := catalogModOf(maps[n]); ok {
		// A row of the Mods block opens its mod at once, through the
		// mod window's open command, as the Open action of the mod
		// window's start screen opens a mod.
		e.openModRow(mod)
		return
	}
	if !open {
		return
	}
	if maps[n] <= catalogFolderBase {
		if g := e.listedGames(); catalogFolderBase-maps[n] < len(g) {
			_ = e.askNeed(leaveStep{list: true}, GameNeed{Game: g[catalogFolderBase-maps[n]].Game, Missing: true})
		}
		return
	}
	if maps[n] < 0 {
		// A map of the open mod opens as a tab, through W's list route.
		if err := e.OpenModMap(-maps[n] - 1); err != nil {
			e.message = err.Error()
		} else if e.catalog && e.doc != nil {
			e.leave(leaveCatalog)
		}
	} else if m, ok := e.listedMap(maps[n]); ok && ParseMapSource(m.Key).Kind == SourceNew {
		e.askNewMode(m.Key)
	} else if ok {
		_ = e.Open(m.Key)
	}
}

func (e *MapEditor) recordChoose(n int) {
	if rows := e.rows(); n >= 0 && n < len(rows) {
		e.chooseListed(rows[n])
	}
}

func (e *MapEditor) cellSpellChoose(n int, _ bool) {
	rows := e.rows()
	e.recordChoose(n)
	if n >= 0 && n < len(rows) && e.doc.Records[rows[n]].Kind == KindEnchantment {
		e.castFromRecord(e.doc.Records[rows[n]])
	}
}

// scenarioChoose is a press on Scenario palette row n: a record row chooses
// its record as its tree row does.
func (e *MapEditor) scenarioChoose(n int) {
	rows, kinds, _ := e.scenarioRows()
	switch {
	case n < 0 || n >= len(rows) || !rows[n].Choosable:
	case kinds[n].member:
		e.model.Select(n)
		e.memberChoose(kinds[n])
	}
}

// chooseListed is the choice of record id on a list row, the records list's
// or the tree's: it selects the record and brings it into view, centring
// the map on a unit, structure or other placed record and on a trigger's
// area.
func (e *MapEditor) chooseListed(id int) {
	e.Select(id, true)
}

// catalogStep moves the picker's highlighted map, skipping headings.
func (e *MapEditor) catalogStep(delta int) {
	if e.model == nil || e.listKind() != "catalog" || delta == 0 {
		return
	}
	rows := e.model.Rows()
	step := 1
	if delta < 0 {
		step = -1
	}
	start := clampIndex(e.model.Selection()+delta, len(rows))
	for i := start; i >= 0 && i < len(rows); i += step {
		if rows[i].Choosable {
			e.model.Select(i)
			return
		}
	}
	for i := start; i >= 0 && i < len(rows); i -= step {
		if rows[i].Choosable {
			e.model.Select(i)
			return
		}
	}
}

// catalogOpen opens the picker's highlighted map.
func (e *MapEditor) catalogOpen() {
	if e.model != nil && e.listKind() == "catalog" {
		e.listChoose(e.model.Selection(), true)
	}
}

// objectSpecBase is the selected record's popup as data, and the reference
// each link row opens, with the button that armed the map pick drawn armed.
func (e *MapEditor) objectSpecBase() (popupSpec, []int, bool) {
	s, links, ok := e.objectSpecRows()
	if ok {
		e.markArmedPick(&s)
	}
	return s, links, ok
}

// markArmedPick marks the button of the field whose map pick is armed, so the
// popup row painter draws it pressed in: the message card, the node popup and
// the trigger wizard share it.
func (e *MapEditor) markArmedPick(s *popupSpec) {
	if (e.pick != pickParamUnit && e.pick != pickParamArea) || e.pickFieldTarget() == targetNone {
		return
	}
	row := e.fieldRow(e.obj.pickField)
	if row < 0 || row >= len(s.Rows) {
		return
	}
	for k, act := range e.obj.rowActs[row] {
		if act == actPickParam || act == actPickArea {
			s.Rows[row].Armed = make([]bool, max(k+1, len(s.Rows[row].Buttons)))
			s.Rows[row].Armed[k] = true
		}
	}
}

// recordTitle is the title of record r's own window: a structure the
// scripts name by its number shows the name they give it, a unit its name,
// any other record its kind and number.
func (e *MapEditor) recordTitle(r InspectionRecord) string {
	switch {
	case r.Kind == KindStructure && r.ScriptID > 0:
		return fmt.Sprintf(e.word("editor.param.structurechoice"), r.ScriptID, r.Label)
	case r.Kind == KindPlayer:
		return e.playerTitle(r)
	case r.Name != "":
		return r.Name
	}
	return fmt.Sprintf("%s #%d", r.Kind, r.Index)
}

func (e *MapEditor) objectSpecRows() (popupSpec, []int, bool) {
	e.obj.viewOffer = false
	if rows := e.windowRules().rows; rows != nil && !e.prompt.open() && (!e.catalog || e.modOverCatalog()) {
		return rows(e)
	}
	if e.messagePage != 0 && (!e.objectBlocked() || !e.catalog && !e.objectHidden && e.speakerPicking()) {
		return e.messageSpec()
	}
	if v, ok := e.scriptVariableRow(e.selected); ok && !e.objectBlocked() {
		s, links, ok := e.variableSpec(v)
		e.objectBackButton(&s)
		e.objectActs(&s, links, nil, nil, nil)
		return s, links, ok
	}
	record := func(s *popupSpec, links []int) {
		e.objectActs(s, links, e.objectFieldPress, e.objectRowButton, e.objectButton)
	}
	if s, links, ok := e.groupSpec(); ok {
		e.objectBackButton(&s)
		record(&s, links)
		return s, links, true
	}
	if s, ok := e.selectionSpec(); ok {
		return s, nil, true
	}
	// A record's cell pick moves its popup aside for the map click.
	if e.doc == nil || e.objectBlocked() || e.selected < 0 || e.selected >= len(e.doc.Records) {
		return popupSpec{}, nil, false
	}
	if f, ok := e.unitBookShown(); ok {
		s, links := e.unitBookSpec(f)
		record(&s, links)
		s.Acts.Parts[popupCanvasBox] = func(c popupPress) {
			if f, ok := e.unitBookShown(); ok {
				e.unitBookPress(f, c.n)
			}
		}
		return s, links, true
	}
	if v, ok := e.scriptPopup(); ok {
		s, links := e.scriptSpec(v)
		e.objectBackButton(&s)
		e.objectActs(&s, links, e.objectFieldPress, func(c popupPress) { e.scriptRowButton(c.n, c.button) }, e.scriptButton)
		return s, links, true
	}
	r := e.doc.Records[e.selected]
	e.loadObject()
	if e.rowEdited(r.Kind) {
		return popupSpec{}, nil, false
	}
	if e.obj.move != nil {
		r.Cell = *e.obj.move
	}
	wide := e.popupWide(popObject, 420)
	s := popupSpec{Title: e.recordTitle(r), At: e.keptCorner(popObject), Width: wide, Bounds: e.popupBounds(), NoteInk: editorWarning}
	var links []int
	add := func(row popupRow, link int) {
		s.Rows, links = append(s.Rows, row), append(links, link)
	}
	// The record's picture is the window's first row, three rows high in
	// the label column, in either view; the person window shows its figure.
	if r.Preview != nil && !e.nativeUnitWindow() {
		add(popupRow{Kind: popupText, Portrait: e.framePicture(r.Preview), Lines: 3}, 0)
	}
	// The person window moves its unit by a drag on the map; it shows no
	// cell row.
	if r.Spatial && !e.nativeUnitWindow() {
		add(popupRow{Kind: popupText, Label: e.word("editor.object.cell"), Value: fmt.Sprintf("%d,%d  %dx%d", r.Cell.X, r.Cell.Y, r.Size.X, r.Size.Y)}, 0)
	}
	e.objectFieldRows(&s, &links)
	if e.nativeUnitWindow() {
		// The person window lists the triggers that use the unit under its
		// fields on every section, in a mode that shows the edits; a unit no
		// trigger uses shows no list.
		if e.hasUsedBy() && !e.obj.usesShown && !e.unitModeShown().small {
			if rows := e.usedByRows(); len(rows) > 0 {
				e.usedBySection(&s, &links, rows)
			}
		}
		e.objectBackButton(&s)
		e.viewSwitchButton(&s)
		// Each mode stands every row high, scrolled only where the room is
		// lower.
		room := e.popupRoom().Dy() - 16
		l := layoutPopup(s, e.font, e.bodyFont())
		height := figureHeight(s, l, e.unitFigureSize())
		fit := func(height int) {
			s.MaxRows = popupRowCount(specWindow(s))
			naturalSize(&s, image.Pt(s.Width, min(height, room)))
			s.MaxRows = layoutPopup(s, e.font, e.bodyFont()).RowsFit
		}
		// A room lower than the held card's column down to the card's end
		// stands the card in the band under the rows, which scrolls with
		// them.
		chrome := l.Rect.Dy() - l.RowsViewport.Dy()
		if !e.obj.band && cardPastRoom(s.Rows, l.Pitch, room-chrome) {
			e.obj.band = true
			defer func() { e.obj.band = false }()
			return e.objectSpecRows()
		}
		if height != l.Rect.Dy() || height > room || e.obj.band {
			fit(height)
		}
		e.clampObjectTop(&s, popupRowCount(specWindow(s)))
		record(&s, links)
		return s, links, true
	}
	if e.hasUsedBy() && !e.obj.usesShown {
		e.usedBySection(&s, &links, e.usedByRows())
	}
	// The plain view keeps the record's data lines in a block that opens
	// and closes, closed at first.
	closed := false
	if data := (plainBlock{id: "data", fold: true}); e.obj.rowBlock != nil {
		e.obj.rowBlock[len(s.Rows)] = data.id
		add(blockRow(e.word("editor.object.data"), e.blockOpen(data)), 0)
		closed = !e.blockOpen(data)
	} else {
		add(popupRow{Kind: popupHeading, Label: e.word("editor.object.data")}, 0)
	}
	width := wide - 2*popupPad - 4
	var lines []InspectionLine
	if r.Warning != "" && len(r.Lines) == 0 {
		lines = append(lines, InspectionLine{Text: "! " + r.Warning, Role: "warning"})
	}
	lines = append(lines, InspectionLine{Text: r.Label})
	for _, d := range r.Details {
		lines = append(lines, InspectionLine{Text: d})
	}
	lines = append(lines, r.Lines...)
	if closed {
		lines = nil
	}
	for _, l := range lines {
		if l.Role == "heading" {
			add(popupRow{Kind: popupHeading, Label: l.Text}, 0)
			continue
		}
		kind := popupText
		if l.Reference > 0 {
			kind = popupLink
			l.Text = "> " + l.Text
		}
		for _, part := range editorTextLines(e.bodyFont(), l.Text, width) {
			add(popupRow{Kind: kind, Label: part, Ink: inspectionRoleColor(l.Role)}, l.Reference)
		}
	}
	e.objectBackButton(&s)
	e.viewSwitchButton(&s)
	if aside := cardAside(specWindow(s)); aside > 0 {
		s.Width += aside + popupPad
	}
	e.pageObjectRows(&s, len(s.Buttons) > 0 || e.objectHasFields())
	record(&s, links)
	return s, links, true
}

// pageObjectRows pages the object window's body s: at most the rows of one
// line the window holds, buttons counting their row, and the
// rows the layout pass fits from the kept first row, so a label over its
// field, a face or a taller text shows fewer rows and the window keeps
// inside the editor.
func (e *MapEditor) pageObjectRows(s *popupSpec, buttons bool) {
	s.MaxRows = e.objectRowsShown(buttons)
	// The first clamp, at the most rows the bounds could hold, finds the
	// rows that fit; it does not keep the page it clamped.
	top := e.objectTop
	e.clampObjectTop(s, len(s.Rows))
	s.MaxRows = e.rowsFit(*s)
	e.objectTop = top
	e.clampObjectTop(s, len(s.Rows))
}

// clampObjectTop keeps the last page of the object window full.
func (e *MapEditor) clampObjectTop(s *popupSpec, count int) {
	shown := *s
	shown.MaxRows = e.sizedRows(s.MaxRows)
	most := 0
	if shown.MaxRows > 0 {
		most = count - shown.MaxRows
	}
	if shown.MaxRows > 0 && count > shown.MaxRows {
		most = e.columnsLastTop(shown, most, count)
	}
	e.objectTop = max(0, min(e.objectTop, most))
	s.Top = e.objectTop
}

// columnsLastTop is the first top from most on at which every column of s
// shows its last row or has scrolled past it, and a scrolling card band
// shows whole: rows that take more than one line each need a top past count
// less the rows shown.
func (e *MapEditor) columnsLastTop(s popupSpec, most, count int) int {
	last := map[int]int{}
	for i, row := range s.Rows {
		if !row.placed() {
			column, _ := popupRowPosition(specWindow(s), i)
			last[column] = i
		}
	}
	for top := max(0, most); top < count; top++ {
		s.Top = top
		l := layoutPopup(s, e.font, e.bodyFont())
		shown := map[int]bool{}
		for _, rr := range l.Rows {
			shown[rr.Index] = true
		}
		// A scrolling card band shows whole at the last top.
		every := bandLines(specWindow(s)) == 0 || max(l.Card.Max.Y, l.CardRest.Max.Y) <= l.RowsViewport.Max.Y
		for _, i := range last {
			_, line := popupRowPosition(specWindow(s), i)
			every = every && (shown[i] || line < top)
		}
		if every {
			return top
		}
	}
	return max(0, most)
}

// ScrollDetails moves the object popup's rows down by steps wheel notches.
func (e *MapEditor) ScrollDetails(steps int) {
	e.objectTop = max(0, e.objectTop+3*steps)
}

// objectRowsShown is how many rows the object popup shows at this size.
func (e *MapEditor) objectRowsShown(buttons bool) int {
	pitch := fontHeight(e.bodyFont(), 15) + popupRowExtra
	avail := e.popupBounds().Dy() - (fontHeight(e.font, 15) + popupRowExtra) - 3*popupPad - 2*pitch
	if buttons {
		avail -= pitch + 4 + popupPad
	}
	return max(3, avail/pitch)
}

// promptSpec is the prompt and the message as one popup.
func (e *MapEditor) promptSpecBase() (popupSpec, bool) {
	if !e.prompt.open() && e.message == "" {
		return popupSpec{}, false
	}
	if e.prompt.kind == promptPlace && e.message == "" {
		return popupSpec{}, false
	}
	if a, ok := promptTable[e.prompt.kind]; ok && a.spec != nil {
		s := a.spec(e)
		if a := e.prompt.area; a != nil && !a.box.Empty() && e.doc != nil {
			// The question about a box drawn on the map leaves the box in view.
			s.At = e.clearCorner(s, e.cellsOnScreen(a.box))
		}
		return s, true
	}
	w := e.popupWide(popPrompt, min(560, e.window.X-16))
	text := w - 2*popupPad - 60
	if body := e.bodyFont(); body != nil {
		// The message's lines stand beside the tag of a warning.
		text = min(text, w-4*popupPad-body.Advance(e.noteTag(NoteWarning))-8)
	}
	// A placing asks nothing: only its message shows. The message shows
	// whole: in a prompt as its notes, alone as the window's rows, which
	// page when the window is taller than its room.
	asking := e.prompt.open() && e.prompt.kind != promptPlace
	sc := &popupScope{Lists: map[string][]popupScope{}}
	if asking {
		sc.flag("asking")
	}
	if e.message != "" {
		for _, line := range editorTextLines(e.bodyFont(), e.message, text) {
			sc.Lists["lines"] = append(sc.Lists["lines"], popupScope{Values: map[string]string{"line": line}})
		}
		if e.message == e.messageKept {
			sc.flag("kept")
		}
	}
	s, _ := messageDesc().build(sc, e.word)
	s.Width, s.Bounds = w, e.popupBounds()
	if asking {
		s.Title, s.TitleHelp = e.promptTitle(), e.promptHelp()
		e.promptRows(&s, text)
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	if s.List != nil && s.List == e.prompt.preview && l.ListRows > 0 && s.List.visibleRows() != l.ListRows {
		s.List.SetWindow(l.ListRows)
	}
	if asking && e.message != "" && len(s.Notes) > 0 && len(l.Notes) == 0 {
		// The notes do not page, so a message too long for the room would
		// fold whole into the title's (?) help and take the kept line with
		// it. The body keeps the first five lines, a continued sixth and the
		// kept line; the help keeps the whole text.
		lines := editorTextLines(e.bodyFont(), e.message, text)
		if len(lines) > 6 {
			more := lines[5] + textfit.Mark
			if f := e.bodyFont(); f != nil {
				more = editorFit(f).Continued(lines[5], text)
			}
			s.Notes = append(slices.Clone(lines[:5]), more)
			if e.message == e.messageKept {
				s.Notes = append(s.Notes, e.word("editor.message.kept"))
			}
			s.TitleHelp = strings.TrimSpace(s.TitleHelp + " " + strings.Join(lines, " "))
			l = layoutPopup(s, e.font, e.bodyFont())
		}
	}
	s.At = e.centreCorner(l.Rect.Size(), openPlace{})
	return s, true
}

// movableSpec is the popup id as drawn: the list, the object or the prompt
// popup, or a floating side panel's or the toolbar's window (a docked panel
// does not move).
func (e *MapEditor) movableSpec(id editorPopupID) (popupSpec, bool) {
	switch id {
	case popList:
		return e.listSpec()
	case popObject:
		s, _, ok := e.objectSpec()
		return s, ok
	case popPrompt:
		return e.promptSpec()
	case popServer:
		return e.serverSpec()
	case popTree:
		return e.treeSpec()
	case popToolbar:
		return e.toolbarSpec()
	}
	return popupSpec{}, false
}

func (e *MapEditor) controlTitleRect() (image.Rectangle, bool) {
	l, ok := e.frontPopupLayout()
	return l.Title, ok
}

// titlePress starts the editor's one popup drag when p lies on the title bar
// of popup id; an open drop-down over the bar takes the press instead.
func (e *MapEditor) titlePress(id editorPopupID, p image.Point) bool {
	if e.overOpenList(id, p) {
		return false
	}
	s, ok := e.movableSpec(id)
	if !ok || s.Docked {
		return false
	}
	if part, _ := layoutPopup(s, e.font, e.bodyFont()).hit(p); part != popupTitle {
		return false
	}
	e.drag, e.dragFrom, e.dragEdge = id, p, 0
	return true
}

// ChromeImage composes the window's chrome over a transparent window-size
// picture: the bar, the status strip, the list and object popups, the prompt
// and, last, an open drop-down. While a map drag has moved, the windows that
// float over the map are drawn faded (chromeFaded).
func (e *MapEditor) ChromeImage() *image.RGBA { return e.chromePlain(true) }

// chromePlain is ChromeImage, without labels less the labels on the map.
func (e *MapEditor) chromePlain(labels bool) *image.RGBA {
	layers, _ := e.chromeLayers(e.dragFades(), labels)
	pic, _ := e.chromeDraw(layers)
	if layer := e.chromeFaded(); layer != nil {
		draw.Draw(pic, pic.Bounds(), layer, image.Point{}, draw.Over)
	}
	return pic
}

// chromeCompose draws the chrome in its order. With fade set the windows
// that float over the map are left out: the docked panels, the bar and the
// strip are drawn as they are, and chromeFaded draws the floating windows.
func (e *MapEditor) chromeCompose(fade bool) *image.RGBA {
	layers, _ := e.chromeLayers(fade, true)
	pic, _ := e.chromeDraw(layers)
	return pic
}

// chromeDraw draws the chrome's prepared layers over a transparent
// window-size picture, and answers what each drew. A picture drawn without
// capture notes no window, so the notes of the settled chrome stay.
func (e *MapEditor) chromeDraw(layers []chromeLayer) (*image.RGBA, []chromePart) {
	e.chromeObj = chromeObject{}
	if text.Capturing() {
		e.chromeWindows = e.chromeWindows[:0]
	}
	e.tip.windows = e.tip.windows[:0]
	pic := e.chromeBlank()
	e.chromeComposes++
	return pic, e.drawParts(pic, layers)
}

func (e *MapEditor) drawTopBar(pic *image.RGBA) {
	l := e.topBarLayout()
	for i, b := range e.topBarEntries(l) {
		l.Bar.Cells[i].On, l.Bar.Cells[i].Disabled = b.on, b.disabled
	}
	e.drawBar(pic, l)
}

func (e *MapEditor) drawBar(pic *image.RGBA, l popupLayout) {
	drawPopup(pic, e.font, e.bodyFont(), nil, popupSpec{}, l, editorPopupInk, e.pointer, e.pointerOK, &e.buttonPress)
}

// drawFloating draws the windows that float over the map in stacking order.
func (e *MapEditor) drawFloating(pic *image.RGBA) {
	p := chromeParts{e: e, object: -1}
	e.floatingLayers(&p)
	for _, l := range p.layers {
		if l.draw != nil {
			l.draw(pic)
		}
	}
}

// ChromeWindow is one panel, floating window or open drop-down list the
// chrome drew: its window rectangle, and Text, the count of the frame's
// captured text calls drawn before it. A glyph whose TextFates index is below
// Text lies under the window.
type ChromeWindow struct {
	Rect image.Rectangle
	Text int
}

// ChromeWindows are the panels, floating windows and open drop-down lists the
// last drawn frame's chrome drew, in draw order. They are noted only while the
// chrome's text is captured; drawing never calls this.
func (e *MapEditor) ChromeWindows() []ChromeWindow {
	out := slices.Clone(e.chromeWindows)
	for i := range out {
		// The labels on the map are captured first and lie under every window.
		if calls := e.chromeSettled.calls; out[i].Text <= len(calls) {
			out[i].Text = text.Glyphs(calls[:out[i].Text])
		}
		out[i].Text += e.labelArts.glyphs
	}
	return out
}

// drawWindow draws popup s as one window of the chrome.
func (e *MapEditor) drawWindow(pic *image.RGBA, s popupSpec) {
	l := layoutPopup(s, e.font, e.bodyFont())
	e.drawPlacedWindow(pic, s, l)
}

func (e *MapEditor) drawPlacedWindow(pic *image.RGBA, s popupSpec, l popupLayout) {
	e.noteWindow(l.Rect)
	e.tip.windows = append(e.tip.windows, tipWindow{s, l})
	drawPopup(pic, e.font, e.bodyFont(), nil, s, l, editorPopupInk, e.pointer, e.pointerOK, &e.buttonPress)
}

// noteDropdown notes the open list of drop-down d, laid out in f, as the
// frame drawDropdown draws around it.
func (e *MapEditor) noteDropdown(d dropdown, f *editorFace) {
	if d.Open && d.List != nil {
		e.noteWindow(d.listFrame(f))
	}
}

func (e *MapEditor) noteWindow(r image.Rectangle) {
	if text.Capturing() {
		e.chromeWindows = append(e.chromeWindows, ChromeWindow{r, text.CapturedLen()})
	}
}

// drawListWindow draws the list popup s with the links that belong to it.
func (e *MapEditor) drawListWindow(pic *image.RGBA, s popupSpec) {
	e.drawWindow(pic, s)
	e.drawGoalLinks(pic, s)
}

// objectFigureShown reports that the object window s draws a person's figure
// in the unit window's place for it; any other record's picture is the
// window's picture row.
func (e *MapEditor) objectFigureShown(s popupSpec) bool {
	if e.windowRules().scope != nil || e.selected < 0 || e.selected >= len(e.doc.Records) {
		return false // group popup, mod window
	}
	r := e.doc.Records[e.selected]
	return r.Kind == KindUnit && unitDoll(e.unitSubject(s))
}

// drawObjectFigure draws a person's figure in the unit window's place for
// it; any other record's picture is the window's picture row.
func (e *MapEditor) drawObjectFigure(pic *image.RGBA, s popupSpec) {
	if !e.objectFigureShown(s) {
		return
	}
	var doll *image.RGBA
	if pictures := e.obj.unit.picture; pictures != nil {
		doll = pictures.Doll
	}
	drawFigure(pic, s, layoutPopup(s, e.font, e.bodyFont()), doll, e.unitFigureSize(), e.bodyFont(), e.word("editor.unit.look.missing"))
}

// figureAside is the width of the column beside a person's card that holds
// a figure of size figure: the card's width or the figure's, the wider.
func figureAside(figure image.Point) int { return max(compactPanelW, figure.X) }

// figureRoom is the room of a person's figure of size figure in window s
// laid out as l: the right of the room the layout leaves beside or under the
// card, or the row that holds the figure, none while it is scrolled away.
func figureRoom(s popupSpec, l popupLayout, figure image.Point) image.Rectangle {
	rest := l.CardRest
	if slices.ContainsFunc(s.Rows, func(r popupRow) bool { return r.Hold == holdFigure }) {
		rest = image.Rectangle{}
		for _, rr := range l.Rows {
			if s.Rows[rr.Index].Hold == holdFigure {
				rest = rr.Rect.Intersect(l.RowsViewport)
			}
		}
		rest.Max.X = min(rest.Max.X, rest.Min.X+figureAside(figure))
	}
	return image.Rect(max(rest.Min.X, rest.Max.X-figureAside(figure)), rest.Min.Y, rest.Max.X, rest.Max.Y)
}

// figureHeight is the height of window s laid out as l once the column
// beside or under its card holds a figure of size figure whole.
func figureHeight(s popupSpec, l popupLayout, figure image.Point) int {
	if s.Card == nil {
		return l.Rect.Dy()
	}
	return l.Rect.Dy() + max(0, figure.Y-l.CardRest.Dy())
}

// drawFigure is the person window's figure: doll at the game's size figure
// at the right of its room in window s laid out as l, or missing written
// there without a doll. The window was sized to hold it.
func drawFigure(pic *image.RGBA, s popupSpec, l popupLayout, doll *image.RGBA, figure image.Point, body *editorFace, missing string) {
	whole := figureRoom(s, l, figure)
	box := whole.Intersect(pic.Bounds())
	if bandLines(specWindow(s)) > 0 {
		box = box.Intersect(l.RowsViewport) // the band scrolls with the rows
	}
	if box.Empty() {
		return
	}
	if doll == nil || doll.Bounds().Empty() {
		if body != nil {
			body.Draw(pic.SubImage(box).(*image.RGBA), missing, box.Min.X, box.Min.Y, editorGold)
		}
		return
	}
	at := image.Rect(whole.Max.X-figure.X, whole.Min.Y, whole.Max.X, whole.Min.Y+figure.Y)
	drawEditorPicture(pic, editorPicture{Pic: doll, Box: at, Clip: box, Fit: pictureFill})
}

// fitRect scales size into box, never up, anchored at its top right.
func fitRect(size image.Point, box image.Rectangle) screenRect {
	scale := min(1, min(float64(box.Dx())/float64(size.X), float64(box.Dy())/float64(size.Y)))
	w, h := float64(size.X)*scale, float64(size.Y)*scale
	return screenRect{X: float64(box.Max.X) - w, Y: float64(box.Min.Y), W: w, H: h}
}

func (e *MapEditor) statusText() string {
	return statusSummary(e.statusParts(e.wholeSelectionNote()))
}

func (e *MapEditor) wholeSelectionNote() string {
	return e.selectionNote(e.selection.refusals[:min(selectionShownRefusals, len(e.selection.refusals))])
}

func statusSummary(parts []string) string {
	return strings.Join(parts, "   |   ")
}

func statusStripSpec(r image.Rectangle, summary string, help []string) popupSpec {
	return popupSpec{StripHeight: r.Dy(), Width: r.Dx(), Bounds: r,
		Rows: []popupRow{{Label: summary, Help: strings.Join(help, "\n")}}}
}

func (e *MapEditor) statusSpec() popupSpec {
	r, text, help := e.statusRect(), e.statusText(), e.helpLines()
	return e.stripSpecOf(&e.strips[stripStatus], r, text, strings.Join(help, "\n"), func() popupSpec {
		return statusStripSpec(r, text, help)
	})
}

func statusRowText(f *editorFace, full string, r image.Rectangle) string {
	return (textfit.Spec{Measure: editorMeasure(f), Unit: textfit.Rune}).Fit(full, r.Dx()-popupTextInset)
}

func (e *MapEditor) StatusFit() (line string, width, whole, limit int) {
	s := e.statusSpec()
	f := e.bodyFont()
	l := layoutPopup(s, e.font, f)
	limit = l.Rows[0].Label.Dx() - popupTextInset
	full := s.Rows[0].Label
	line = statusRowText(f, full, l.Rows[0].Label)
	if f == nil {
		return line, 0, 0, limit
	}
	return line, f.Advance(line), f.Advance(full), limit
}

func (e *MapEditor) statusParts(note string) []string {
	var parts []string
	if line := e.saveState(); line != "" {
		parts = append(parts, line)
	}
	if e.mcp.last != "" {
		parts = append(parts, e.mcp.last)
	}
	if e.mcp.connection != "" {
		parts = append(parts, e.mcp.connection)
	}
	if e.hoverOK {
		parts = append(parts, fmt.Sprintf("%d,%d", e.hoverCell.X, e.hoverCell.Y))
		if h := e.hoverRecord(); h != "" {
			parts = append(parts, h)
		}
		if h, ok := e.hoverHeight(); ok {
			parts = append(parts, h)
		}
		if p, ok := e.hoverPassability(); ok {
			parts = append(parts, p)
		}
	}
	if e.doc != nil {
		mark := ""
		if e.Dirty() {
			mark = "* "
		}
		parts = append(parts, mark+e.doc.Source)
		if _, note := e.referenceWarnings(); note != "" {
			parts = append(parts, strings.ReplaceAll(note, "\n", " "))
		} else if e.saveNote != "" && e.saveNoteFor == e.doc.Source {
			parts = append(parts, e.saveNote)
		}
		if e.doc.AgainromOnly {
			parts = append(parts, e.word("editor.againrom.map"))
		}
	}
	if e.pick == pickScriptCell {
		parts = append(parts, e.word("editor.trigger.pickcell"))
	}
	switch {
	case e.pick == pickDrop:
		parts = append(parts, e.dropToolStatus())
	case e.pick == pickParamUnit || e.pick == pickParamArea:
		parts = append(parts, e.paramPickStatus()...)
	case e.pick == pickArea && e.obj.wiz != nil && e.obj.wiz.draw >= 0 && e.obj.wiz.square:
		parts = append(parts, e.word("editor.wizard.drawsquare"))
	case e.pick == pickArea && e.obj.wiz != nil && e.obj.wiz.draw >= 0:
		parts = append(parts, e.word("editor.wizard.drawbox"))
	case e.pick == pickArea:
		parts = append(parts, e.word("editor.area.draw"))
	case e.pick == pickTrapArea:
		parts = append(parts, e.word("editor.cast.areahint"))
	case e.pick == pickPaste:
		parts = append(parts, e.word("editor.selection.armed"))
	}
	if e.brushActive() {
		for _, tool := range toolButtons {
			if tool.key == e.currentTool() {
				parts = append(parts, e.word(tool.word))
				break
			}
		}
	}
	parts = append(parts, e.selectionStatus(note)...)
	return parts
}

// drawChrome uploads the chrome over screen and reports the text calls the
// smoothed overlay draws.
func (e *MapEditor) drawChrome(screen *ebiten.Image) []text.DrawCall {
	pic, blit, calls, kept, step := e.chromePicture()
	e.drawLabelArt(screen, pic, step.gen)
	log := &pixelLog{}
	log.reset(screen.Bounds())
	log.over(pic, image.Point{})
	log.end()
	e.textLayers = append(e.textLayers, textLayer{calls: calls, bounds: screen.Bounds(), log: log})
	labels := e.labelArts.glyphs
	e.textCaptured, e.textKept = text.Glyphs(calls)+labels, len(kept)+labels
	ensureLayerImage(&e.chromeImage, pic.Bounds().Size())
	switch {
	case e.chromeUploadedTo == e.chromeImage && step.gen != 0 && step.gen == e.chromeUploadedGen:
	case e.chromeUploadedTo == e.chromeImage && step.gen != 0 && step.from == e.chromeUploadedGen && !step.dirty.Empty():
		uploadRect(e.chromeImage, blit, step.dirty, &e.chromeScratch)
	default:
		e.chromeImage.WritePixels(blit.Pix)
	}
	e.chromeUploadedTo, e.chromeUploadedGen = e.chromeImage, step.gen
	e.chromeStep = step
	screen.DrawImage(e.chromeImage, &ebiten.DrawImageOptions{})
	return kept
}

// chromeStep names the settled text a chromePicture holds (gen, 0 for none)
// and the generation it differs from only inside dirty (from).
type chromeStep struct {
	gen, from uint64
	dirty     image.Rectangle
}

// chromePicture is the chrome as composed, the picture uploaded after the
// smoothed text's cells are settled, every captured text call and the calls
// the overlay draws. A composition that differs only in a region is settled
// there alone. The chrome is composed again only when the digest of what its
// parts draw changed: a frame with the same digest shows the settled chrome,
// and a frame whose object canvas picture alone changed redraws the canvas
// view alone.
func (e *MapEditor) chromePicture() (pic, blit *image.RGBA, calls, kept []text.DrawCall, step chromeStep) {
	defer e.holdWindows(true)()
	fade := e.dragFades()
	if !e.textSmoothingEnabled {
		pic = e.chromePlain(false)
		return pic, pic, nil, nil, chromeStep{}
	}
	c := &e.chromeSettled
	layers, object := e.chromeLayers(fade, false)
	state := e.chromeStateKey(fade)
	if e.canvasMoved {
		e.canvasMoved = false
		if pic, blit, calls, kept, step, ok := e.chromeCanvas(layers, object); ok {
			return pic, blit, calls, kept, step
		}
	}
	if changed, picture, ok := e.chromeChanged(layers, state); ok && !fade && !e.chromeWhole {
		if len(changed) == 0 {
			// Nothing the chrome draws changed: the settled chrome is the
			// picture this frame shows.
			e.chromeObj.gen = c.gen
			return c.pic, c.blit, c.calls, c.kept, chromeStep{gen: c.gen}
		}
		if picture && len(changed) == 1 && changed[0] == object {
			if pic, blit, calls, kept, step, ok := e.chromeCanvasPicture(layers, object); ok {
				return pic, blit, calls, kept, step
			}
		}
		if step, ok := e.chromeRedraw(layers, changed); ok {
			return c.pic, c.blit, c.calls, c.kept, step
		}
		if c.pic != nil {
			if step, ok := e.chromeRegion(layers, changed, object); ok {
				return c.pic, c.blit, c.calls, c.kept, step
			}
		}
	}
	var parts []chromePart
	calls = text.RecordStream(func() { pic, parts = e.chromeDraw(layers) })
	if fade {
		e.dropSettled()
	} else if c.pic != nil && c.pic.Rect == pic.Rect {
		region := diffRect(c.pic, pic)
		grown, hashes, ok := textsmooth.Grow(c.settled, calls, region)
		if ok && grown.Empty() {
			// The composition is the one already settled: its settled upload and
			// kept text are the answer, and this picture is free for the next frame.
			e.chromeRelease(pic)
			e.chromeObj.gen = c.gen
			e.chromeParted = chromeParted{gen: c.gen, state: state, parts: parts}
			return c.pic, c.blit, c.calls, c.kept, chromeStep{gen: c.gen}
		}
		if ok {
			settled, within := textsmooth.Resettle(c.settled, calls, hashes, pic, grown)
			copyRect(c.blit, pic, grown)
			textsmooth.Erase(c.blit, within)
			from := c.gen
			e.chromeRelease(c.pic)
			e.chromePartFrames++
			*c = chromeSettled{pic: pic, blit: c.blit, calls: calls, kept: text.MarkErased(settled.Kept()), settled: settled, gen: e.chromeGen + 1}
			e.chromeGen++
			e.chromeObj.gen = c.gen
			e.chromeParted = chromeParted{gen: c.gen, state: state, parts: parts}
			return c.pic, c.blit, calls, c.kept, chromeStep{gen: c.gen, from: from, dirty: grown}
		}
	}
	blit = e.chromeCopy(pic)
	settled, keptCalls := textsmooth.Judge(pic, calls)
	settled.Hashes = textsmooth.Hashes(calls)
	textsmooth.Erase(blit, keptCalls)
	kept = keptCalls
	composed := len(e.chromeWindows)
	if layer := e.chromeFaded(); layer != nil {
		// The faded windows lie over every call the chrome captured.
		for i := composed; i < len(e.chromeWindows); i++ {
			e.chromeWindows[i].Text = len(calls)
		}
		// The faded windows keep their text as plain pixels, so it fades
		// with them.
		draw.Draw(pic, pic.Bounds(), layer, image.Point{}, draw.Over)
		draw.Draw(blit, blit.Bounds(), layer, image.Point{}, draw.Over)
	}
	kept = text.MarkErased(kept)
	if !fade {
		e.dropSettled()
		e.chromeGen++
		*c = chromeSettled{pic: pic, blit: blit, calls: calls, kept: kept, settled: settled, gen: e.chromeGen}
		e.chromeObj.gen = c.gen
		e.chromeParted = chromeParted{gen: c.gen, state: state, parts: parts}
		return pic, blit, calls, kept, chromeStep{gen: c.gen}
	}
	return pic, blit, calls, kept, chromeStep{}
}

// chromeStateKey is the digest of the state every part reads: the fonts, the
// book and the press. The pointer is in it only while a press, a drag or a
// carried row follows it; a part under a free pointer is drawn again when a
// question it asked of the pointer has another answer.
func (e *MapEditor) chromeStateKey(fade bool) uint64 {
	var d chromeDigest
	state := chromeState{
		window: e.window, font: e.font, body: e.bodyFont(), card: e.cardFont,
		book: e.book, hasBook: e.hasBook, hostTextSets: e.hostTextSets,
		drag: e.drag, dragFrom: e.dragFrom, dragEdge: e.dragEdge, dragCard: e.dragCard,
		carry: e.carry, down: e.down, uiDown: e.uiDown, fade: fade,
	}
	held := e.buttonPress.capturing || e.buttonPress.latch.Holds()
	if held {
		state.held = e.buttonPress
	}
	if held || fade || e.down || e.uiDown || e.drag != popNone || e.carry != nil {
		state.pointer, state.pointerOK = e.pointer, e.pointerOK
	}
	return d.sum(state)
}

// chromeState is the editor state every chrome part reads beside the data of
// its own layer.
type chromeState struct {
	window       image.Point
	font, body   *editorFace
	card         *editorFace
	book         words.Book
	hasBook      bool
	hostTextSets int
	pointer      image.Point
	pointerOK    bool
	drag         editorPopupID
	dragFrom     image.Point
	dragEdge     popupEdge
	dragCard     int
	carry        *popupCarry
	held         buttonPress
	down, uiDown bool
	fade         bool
}

// chromeSettled is the last composition chromePicture settled: the picture
// and the text calls it was composed from, the upload and the kept text it
// settled to, and what each call settled to.
// A composition that equals it is not settled again, and one that differs in
// a region is settled there only.
type chromeSettled struct {
	pic, blit *image.RGBA
	calls     []text.DrawCall
	kept      []text.DrawCall
	settled   textsmooth.Settled
	gen       uint64
}

// dropSettled forgets the settled composition, keeping its pictures.
func (e *MapEditor) dropSettled() {
	c := &e.chromeSettled
	e.chromeRelease(c.pic)
	e.chromeRelease(c.blit)
	*c = chromeSettled{}
}

// chromePoolMax is how many pictures of the chrome's size are kept to
// compose on and settle into.
const chromePoolMax = 4

// chromeRelease keeps picture p for a later frame.
func (e *MapEditor) chromeRelease(p *image.RGBA) {
	if p != nil && len(e.chromePool) < chromePoolMax {
		e.chromePool = append(e.chromePool, p)
	}
}

// chromeTake is a kept picture of rectangle r with whatever it held, or a
// new one.
func (e *MapEditor) chromeTake(r image.Rectangle) *image.RGBA {
	for len(e.chromePool) > 0 {
		p := e.chromePool[len(e.chromePool)-1]
		e.chromePool = e.chromePool[:len(e.chromePool)-1]
		if p.Rect == r {
			return p
		}
	}
	return image.NewRGBA(r)
}

func (e *MapEditor) chromeCopy(pic *image.RGBA) *image.RGBA {
	blit := e.chromeTake(pic.Rect)
	copy(blit.Pix, pic.Pix)
	return blit
}

// chromeBlank is a transparent window-size picture to compose the chrome on.
func (e *MapEditor) chromeBlank() *image.RGBA {
	p := e.chromeTake(image.Rect(0, 0, e.window.X, e.window.Y))
	clear(p.Pix)
	return p
}

// diffRect is the smallest rectangle outside which a and b, pictures of one
// size, hold the same pixels; empty when they are equal.
func diffRect(a, b *image.RGBA) image.Rectangle {
	r := image.Rectangle{}
	w := 4 * a.Rect.Dx()
	for y := 0; y < a.Rect.Dy(); y++ {
		ra, rb := a.Pix[y*a.Stride:y*a.Stride+w], b.Pix[y*b.Stride:y*b.Stride+w]
		if bytes.Equal(ra, rb) {
			continue
		}
		lo := 0
		for ra[lo] == rb[lo] {
			lo++
		}
		hi := w - 1
		for ra[hi] == rb[hi] {
			hi--
		}
		row := image.Rect(a.Rect.Min.X+lo/4, a.Rect.Min.Y+y, a.Rect.Min.X+hi/4+1, a.Rect.Min.Y+y+1)
		if r.Empty() {
			r = row
		} else {
			r = r.Union(row)
		}
	}
	return r
}

// copyRect copies rectangle r of src over the same rectangle of dst.
func copyRect(dst, src *image.RGBA, r image.Rectangle) {
	r = r.Intersect(dst.Rect).Intersect(src.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(dst.Pix[dst.PixOffset(r.Min.X, y):dst.PixOffset(r.Max.X, y)], src.Pix[src.PixOffset(r.Min.X, y):src.PixOffset(r.Max.X, y)])
	}
}

// chromeHit is the foremost chrome part under p. Within a hover sample (chromePointer)
// it is built once: the popup specs under it cannot change before the sample
// ends.
func (e *MapEditor) chromeHit(p image.Point) editorPopupID {
	if e.hitKeep.on && e.hitKeep.held && e.hitKeep.at == p {
		return e.hitKeep.id
	}
	id := e.chromeHitBuilt(p)
	if e.hitKeep.on {
		e.hitKeep.at, e.hitKeep.id, e.hitKeep.held = p, id, true
	}
	return id
}

func (e *MapEditor) chromeHitBuilt(p image.Point) editorPopupID {
	defer e.holdWindows(true)()
	if b, ok := e.openMenuEntry(); ok && e.menuDropdown(b, true).Covers(e.font, p) {
		return popMenu
	}
	if s, ok := e.promptSpec(); ok && p.In(layoutPopup(s, e.font, e.bodyFont()).Rect) {
		return popPrompt
	}
	for _, id := range rowListWindows {
		if e.overOpenList(id, p) {
			return id
		}
	}
	object, _, objectOK := e.objectSpec()
	list, listOK := e.listSpec()
	stack := e.popupStack()
	for _, id := range slices.Backward(stack[:]) {
		switch id {
		case popList:
			if listOK && !e.listDocked() && p.In(layoutPopup(list, e.font, e.bodyFont()).Rect) {
				return popList
			}
		case popObject:
			if objectOK && p.In(layoutPopup(object, e.font, e.bodyFont()).Rect) {
				return popObject
			}
		}
	}
	// The MCP server connection window is drawn under the stack, so it takes
	// only the press no window of the stack covers.
	if s, ok := e.serverSpec(); ok && p.In(layoutPopup(s, e.font, e.bodyFont()).Rect) {
		return popServer
	}
	if s, ok := e.toolbarSpec(); ok && p.In(layoutPopup(s, e.font, e.bodyFont()).Rect) {
		return popToolbar
	}
	if e.panelFloats(panelLeft) {
		if s, ok := e.treeSpec(); ok && p.In(layoutPopup(s, e.font, e.bodyFont()).Rect) {
			return popTree
		}
	}
	if e.searchRowShown() && p.In(e.searchLayout().Rect) {
		return popMenu
	}
	if p.In(e.sidePanelRect(panelLeft)) {
		return popTree
	}
	if p.In(e.sidePanelRect(panelBottom)) {
		if listOK && e.listDocked() {
			return popList
		}
		return popReport
	}
	if s, ok := e.legendSpec(); ok && p.In(layoutPopup(s, e.font, e.bodyFont()).Rect) {
		return popLegend
	}
	if _, ok := e.areaLabelAt(p); ok && e.pick == pickNone && !e.blocksCanvas() {
		return popArea
	}
	if p.In(e.barRectsOf().top) {
		return popBar
	}
	if p.In(e.homeRowRect()) {
		return popHome
	}
	if p.In(e.mapTabsRect()) {
		return popMapTabs
	}
	if p.In(e.toolbarRect()) {
		return popToolbar
	}
	if p.In(e.statusRect()) {
		return popStatus
	}
	return popNone
}

// chromePointer routes a pointer sample to the chrome and reports whether
// the chrome took it. A gesture that started on the map stays with the map;
// one that started on the chrome stays with the chrome.
func (e *MapEditor) chromePointer(in Input, now time.Time) bool {
	p := image.Pt(in.CursorX, in.CursorY)
	e.pointer, e.pointerOK = p, true
	e.buttonPress.pointer = p
	if !in.PrimaryDown {
		e.buttonPress.latch.Clear()
	}
	e.hitKeep = chromeHitKeep{on: !in.PrimaryDown && !in.SecondaryDown && !wheeled(in) && e.drag == popNone && !e.uiDown && !e.down}
	defer func() { e.hitKeep = chromeHitKeep{} }()
	defer e.holdWindows(e.hitKeep.on)()
	e.observeTip(p, now, in.PrimaryDown)
	pressed := in.PrimaryDown && !e.down
	if pressed && e.tree.typing && !p.In(e.treeSearchBox()) {
		e.tree.typing = false
	}
	target := popNone
	if pressed {
		e.placeOwnerPressOff(p)
		if e.drag == popNone && !e.uiDown {
			target = e.chromeHit(p)
			e.searchPressOff(target)
			if e.menu == "" && !e.prompt.modal() && e.message == "" {
				e.raisePopup(target)
			}
		}
	}
	if e.drag == popNone && e.inputPointer(in) {
		return true
	}
	if e.scrollPointer(in, p, pressed) {
		return true
	}
	if e.drag != popNone {
		if in.PrimaryDown {
			d := p.Sub(e.dragFrom)
			e.dragFrom = p
			switch {
			case e.dragCard != 0:
				if wheeled(in) {
					e.chromeWheel(popObject, in)
				}
			case e.dragEdge != 0:
				e.resizePopup(d)
			case e.pullPanel(d):
			default:
				e.dragPopup(d)
			}
		} else {
			if e.dragCard != 0 {
				e.dropCard()
			}
			if _, ok := e.panelOf(e.drag); (ok || e.keptWindow(e.drag) != "") && e.dragEdge != 0 || e.dragsFloatingPanel() {
				e.savePanels()
			}
			if e.panels.pull.on {
				e.clicks.release()
			}
			e.panels.pull = pullState{}
			e.drag, e.dragEdge, e.dragCard = popNone, 0, 0
			e.uiDown = false
		}
		e.down = in.PrimaryDown
		return true
	}
	if e.uiDown {
		e.graphDrag(p, in.PrimaryDown)
		e.cropDrag(p, in.PrimaryDown)
		e.carryMove(p, in.PrimaryDown)
		if !in.PrimaryDown {
			e.uiDown = false
			e.clicks.release()
		}
		e.down = in.PrimaryDown
		return true
	}
	if e.down {
		return false
	}
	if !pressed {
		target = e.chromeHit(p)
	}
	modal := e.prompt.modal() || e.message != ""
	barWindow := false
	if target == popBar && e.barWindow() != "" {
		for _, b := range e.barEntries() {
			if !b.menu && !b.disabled && p.In(b.rect) {
				barWindow = true
				break
			}
		}
	}
	if target == popNone && !modal {
		return false
	}
	if wheeled(in) {
		e.chromeWheel(target, in)
	}
	if pressed {
		if !modal || target == popPrompt || target == popMenu || barWindow {
			e.buttonPress = buttonPress{pointer: p, capturing: true}
			pic := e.ChromeImage()
			e.buttonPress.begin(pic)
		}
		e.down, e.uiDown = true, true
		double := e.clicks.press(p, now)
		e.pressDouble = double
		if e.menu != "" && target != popMenu {
			e.menu = ""
			if target != popBar && target != popToolbar {
				return true
			}
		}
		if modal && target != popPrompt && target != popMenu && !barWindow {
			return true
		}
		e.chromePress(target, p, double)
	}
	return true
}

// chromeWheel scrolls the popup under the pointer.
func (e *MapEditor) chromeWheel(target editorPopupID, wheel wheelSource) {
	if target == popObject && e.scrollWorldMapCard(worldMapList.WheelStep(wheel)) {
		return
	}
	switch target {
	case popLegend, popList, popObject, popMenu, popTree, popPrompt, popServer:
		e.scrollWheel(target, wheel)
	}
}

// chromePress is a press on a chrome part.
func (e *MapEditor) chromePress(target editorPopupID, p image.Point, double bool) {
	if e.resizePress(target, p) || e.panelTitlePress(target, p) || e.titlePress(target, p) || e.openListPress(target, p) {
		return
	}
	e.windowPress(target, p, double)
}

// pressWindows are the windows and strips a press acts on, each with its
// acts and its layout.
var pressWindows map[editorPopupID]func(*MapEditor) (popupSpec, popupLayout)

func init() {
	type row = func(*MapEditor) (popupSpec, popupLayout)
	window := func(spec func(*MapEditor) popupSpec) row {
		return func(e *MapEditor) (popupSpec, popupLayout) {
			s := spec(e)
			return s, layoutPopup(s, e.font, e.bodyFont())
		}
	}
	panel := func(id editorPopupID) row {
		return window(func(e *MapEditor) popupSpec { return e.panelSpecOf(id) })
	}
	strip := func(layout func(*MapEditor) popupLayout, acts func(*MapEditor) popupActs) row {
		return func(e *MapEditor) (s popupSpec, l popupLayout) {
			s.Acts = acts(e)
			return s, layout(e)
		}
	}
	whole := func(press func(*MapEditor, image.Point)) row {
		return strip(func(*MapEditor) popupLayout { return popupLayout{} }, func(e *MapEditor) popupActs {
			return popupActs{First: func(c popupPress) bool { press(e, c.at); return true }}
		})
	}
	pressWindows = map[editorPopupID]row{
		popTree: panel(popTree), popReport: panel(popReport), popList: panel(popList),
		popServer:  window(func(e *MapEditor) popupSpec { s, _ := e.serverSpec(); return s }),
		popObject:  window(func(e *MapEditor) popupSpec { s, _, _ := e.objectSpec(); return s }),
		popPrompt:  window((*MapEditor).promptWindow),
		popToolbar: strip((*MapEditor).toolbarLayout, (*MapEditor).toolbarActs),
		popMapTabs: strip((*MapEditor).mapTabsLayout, (*MapEditor).mapTabsActs),
		popHome:    strip((*MapEditor).homeRowLayout, (*MapEditor).homeRowActs),
		popBar: strip((*MapEditor).topBarLayout, func(e *MapEditor) popupActs {
			return popupActs{Parts: popupParts{popupBarCellPart: func(c popupPress) {
				if k := barKeys[c.n]; !e.barDisabled(k) {
					e.barAct(k.key)
				}
			}}}
		}),
		popMenu: whole(func(e *MapEditor, p image.Point) {
			b, _ := e.openMenuEntry()
			e.menuDropdown(b, true).press(e.font, p, dropdownActs{Choose: e.chooseMenuRow, Toggle: func() {
				if e.menu != searchKey {
					e.menu = ""
				}
			}})
		}),
		popArea: whole(func(e *MapEditor, p image.Point) {
			if t, ok := e.areaLabelAt(p); ok {
				e.selectTrigger(t, false)
			}
		}),
	}
}

// windowPress is a press at p on window id: each part does what it says.
func (e *MapEditor) windowPress(id editorPopupID, p image.Point, double bool) {
	w := pressWindows[id]
	if w == nil {
		return
	}
	s, l := w(e)
	c := popupPress{s: s, l: l, at: p, double: double}
	c.part, c.n = l.hit(p)
	if c.part == popupRowButton {
		_, c.button, _ = l.rowButtonAt(p)
	}
	act := s.Acts.Parts[c.part]
	if s.Acts.First != nil && s.Acts.First(c) {
		return
	} else if act != nil {
		act(c)
		return
	}
	at := func(act func(int), n int) {
		if act != nil {
			act(n)
		}
	}
	var run func()
	switch c.part {
	case popupClose:
		run = s.Acts.Close
	case popupSwitchButton:
		run = s.Acts.Switch
	case popupRowControl, popupRowLine:
		run = s.Rows[c.n].Press
	case popupTab:
		at(s.Acts.Tab, c.n)
	case popupRowButton:
		at(s.Rows[c.n].Button, c.button)
	case popupGridPart:
		at(s.Grid.Act, c.n)
	case popupListRow:
		if top, count := s.List.Visible(); c.n < count && s.Acts.List != nil {
			s.Acts.List(top+c.n, double)
		}
	case popupButton:
		if !s.press(c.n) {
			at(s.Acts.Button, c.n)
		}
	}
	if run != nil {
		run()
	}
}

// listRowPress chooses list row n, and opens it on a second press there.
func (e *MapEditor) listRowPress(n int, double bool) {
	double = double && n == e.lastRow
	e.lastRow = n
	e.listChoose(n, double)
}

// hoverRecord is the hover line of the first record on the hovered cell that
// carries one.
func (e *MapEditor) hoverRecord() string {
	if e.doc == nil {
		return ""
	}
	for _, r := range e.doc.Records {
		if r.Spatial && r.Hover != "" && r.Cell == e.hoverCell {
			return r.Hover
		}
	}
	return ""
}

// hoverAt records the cell under the frame position p for the status strip.
func (e *MapEditor) hoverAt(p image.Point) {
	e.hoverOK = false
	if e.doc == nil || p.X < 0 || p.Y < 0 || p.X >= e.doc.Viewer.cam.ViewW || p.Y >= e.doc.Viewer.cam.ViewH {
		return
	}
	if x, y, ok := e.doc.Viewer.groundCellAt(float64(p.X), float64(p.Y)); ok && x >= 0 && y >= 0 && x < e.doc.Width && y < e.doc.Height {
		e.hoverCell, e.hoverOK = image.Pt(x, y), true
	}
}

// gridLines are the grid button's grid over the map as editor lines.
func (e *MapEditor) gridLines() []editorLine {
	if !e.view.grid {
		return nil
	}
	v := e.doc.Viewer
	was := v.showGrid
	v.showGrid = true
	segs := v.gridScreenSegments()
	v.showGrid = was
	out := make([]editorLine, 0, len(segs))
	for _, s := range segs {
		out = append(out, editorLine{float32(s.X0), float32(s.Y0), float32(s.X1), float32(s.Y1), editorGridInk})
	}
	return out
}

// chromeHitKeep holds the chrome hit of one point for the length of a hover
// sample, a pointer sample with no button, wheel or drag, which changes no
// popup.
type chromeHitKeep struct {
	on, held bool
	at       image.Point
	id       editorPopupID
}
