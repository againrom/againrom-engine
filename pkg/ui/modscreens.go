package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"againrom/pkg/modui"
	"againrom/pkg/render/debugtext"
	"againrom/pkg/render/frame"
	"againrom/pkg/render/textfit"
)

type modScreenState struct {
	dynamic    *modPages
	live       *livePage
	returnPage gameMenuPage
	screens    []ModScreen
	open       int
	back       Screen
	townPlace  string
	returnRow  int
	top        int
	focus      *Picker
	entries    []int
	list       *Picker
	lines      []modLine
	hover      int
	said       string // the line of a mod page last put on the menu
	press      windowRun

	// pending is the 1-based index of the action entry whose confirming page is
	// open, zero for none.
	pending int
}

// ScreenMod shows one screen a mod declares in data. It is declared apart from
// the const block of the shipped screens: it exists in every build, but only a
// mod gives it something to show, so the shipped screen census does not count
// it.
const ScreenMod Screen = ScreenCredits + 1

// ModScreenKind is the page layout a data-defined screen is drawn with.
type ModScreenKind int

const (
	// ModScreenInfo is a title and paragraphs.
	ModScreenInfo ModScreenKind = iota + 1
	// ModScreenList is a title and a bulleted list.
	ModScreenList
	// ModScreenTable is a title and rows of a label and a value.
	ModScreenTable
	// ModActionAbandon is an in-game menu entry that leaves the mission without
	// victory and returns to the town it was entered from.
	ModActionAbandon
	// ModActionRestart is an in-game menu entry that reloads the mission from
	// its entry point.
	ModActionRestart
)

// isAction reports that the kind is an entry that runs an action, not a page.
func (k ModScreenKind) isAction() bool { return k == ModActionAbandon || k == ModActionRestart }

// ModScreen is one screen a mod declares. The strings are final text in the
// game's language; a mod supplies no drawing code.
type ModScreen struct {
	Entry     *modui.Entry
	Mod       string
	Key       string
	Kind      ModScreenKind
	Title     string
	MenuLabel string
	// Main and Game place the entry that opens the screen in the main menu, the
	// in-game menu, or both.
	Main bool
	Game bool

	Paragraphs []string
	Items      []string
	Rows       [][2]string
}

func (a *App) SetModScreens(screens []ModScreen, views ...modui.Entry) error {
	var dynamic *modPages
	if len(views) > 0 {
		dynamic = &modPages{}
		screens = append([]ModScreen(nil), screens...)
		for i := range views {
			e := &views[i]
			if modui.IsTownPlace(e.Place) && dynamic.town == nil {
				dynamic.town = &townModButton{}
			}
			if e.Place == "hud" {
				dynamic.hud = append(dynamic.hud, modHUDLine{entry: e})
				continue
			}
			if e.Live {
				label := a.flow.word("mods.settings")
				screens = append(screens, ModScreen{Entry: e, Title: label, MenuLabel: label, Kind: ModScreenInfo})
				continue
			}
			screens = append(screens, ModScreen{Entry: e, Mod: e.Mod, Key: e.Name, Title: e.Caption, MenuLabel: e.Caption, Kind: ModScreenInfo, Main: e.Place == "main", Game: e.Place == "game"})
		}
		if len(dynamic.hud) > 0 {
			label := a.flow.word("mods.map_lines")
			screens = append(screens, ModScreen{Entry: &modui.Entry{Place: "settings", Caption: label}, Title: label, MenuLabel: label, Kind: ModScreenInfo})
		}
	}
	for _, s := range screens {
		switch s.Kind {
		case ModScreenInfo, ModScreenList, ModScreenTable:
		case ModActionAbandon, ModActionRestart:
			if s.Main || !s.Game {
				return fmt.Errorf("mod %q action %q: an action entry is in the in-game menu only", s.Mod, s.Key)
			}
		default:
			return fmt.Errorf("mod %q screen %q: unknown kind %d", s.Mod, s.Key, int(s.Kind))
		}
		if strings.TrimSpace(s.MenuLabel) == "" || strings.TrimSpace(s.Title) == "" {
			return fmt.Errorf("mod %q screen %q: no title or menu label", s.Mod, s.Key)
		}
		if !s.Main && !s.Game && s.Entry == nil {
			return fmt.Errorf("mod %q screen %q: placed in no menu", s.Mod, s.Key)
		}
	}
	registered := make([]ModScreen, 0, len(screens))
	for _, row := range screens {
		replaced := false
		if row.Mod == "" && row.Kind.isAction() {
			for _, s := range screens {
				replaced = replaced || s.Mod != "" && s.Kind == row.Kind
			}
		}
		if !replaced {
			registered = append(registered, row)
		}
	}
	f := a.flow
	if f.screen == ScreenMod {
		f.modUI.list = nil
		f.closeModScreen()
	}
	if f.viewer != nil {
		f.viewer.modOverlay = nil
	}
	f.modUI = modScreenState{screens: registered, open: -1, dynamic: dynamic}
	if dynamic != nil && dynamic.town != nil {
		if err := a.placeTownButtons(dynamic.town); err != nil {
			return err
		}
	}
	a.player.list = nil
	if f.screen == ScreenGameMenu && f.menuPageRow().modEntries {
		f.menuPress.Clear()
		f.rebuildGameMenu(gameMenuRoot, 0)
	}
	a.hasMenu = false
	return nil
}

// modScreenIndexes lists the screens placed in a menu, in registration order.
func (f *flow) modScreenIndexes(game bool) []int {
	var out []int
	for i, s := range f.modUI.screens {
		if game && s.Game || !game && s.Main {
			out = append(out, i)
		}
	}
	return out
}

// The index past the last screen opens the list. Mission actions stay on
// their native pages and never become choices in the list.
func (f *flow) modEntries(game bool, base []gameMenuRow) []int {
	entries := f.modScreenIndexes(game)
	if len(entries) == 0 {
		return nil
	}
	visible := entries[:0]
	for _, i := range entries {
		kind := f.modUI.screens[i].Kind
		if !kind.isAction() || kind == ModActionRestart && f.menuSurface != gameMenuTown && f.menuContext.LeaveToTown {
			visible = append(visible, i)
		}
	}
	room := 3 // the free corner beside the brooch
	if game {
		margin := gameMenuRowTop + gameMenuBottomMargin
		if f.menuSurface == gameMenuMission && gameMenuHasRow(base, gameMenuKeys) {
			margin = 2 * gameMenuRowTop
		}
		room = (frame.H-dialogShadowBand-margin)/gameMenuRowPitch - len(base)
	}
	if f.modUI.dynamic != nil {
		count := 0
		for _, i := range visible {
			if s := f.modUI.screens[i]; s.Entry != nil {
				count++
				if f.menuFont != nil && f.menuFont.Advance(f.menuText(s.MenuLabel)) > modEntryW-16 {
					room = 0
				}
			}
		}
		if count > 1 {
			room = 0
		}
	}
	if len(visible) <= room {
		return visible
	}
	out := []int{len(f.modUI.screens)}
	for _, i := range visible {
		if f.modUI.screens[i].Kind.isAction() {
			out = append(out, i)
		}
	}
	return out
}

func (f *flow) modEntryLabel(i int) string {
	if i == len(f.modUI.screens) {
		return f.word("menu.mods")
	}
	return f.modUI.screens[i].MenuLabel
}

func (f *flow) openModScreen(i int, back Screen, row int) {
	m := &f.modUI
	if i < 0 || i > len(m.screens) {
		return
	}
	f.openModGroup(i, back, row, "")
}

func (f *flow) openModGroup(i int, back Screen, row int, place string, selection ...[]int) {
	m := &f.modUI
	if m.dynamic != nil {
		m.dynamic.suspended = nil
	}
	m.back, m.returnRow, m.returnPage = back, row, f.menuPage
	m.townPlace = ""
	if back == ScreenTown || back == ScreenGameMenu && f.menuBack == ScreenTown && m.dynamic != nil {
		m.townPlace = f.currentTownPlace()
	}
	m.list, m.entries = nil, nil
	if i == len(m.screens) {
		var rows []PickerRow
		var indices []int
		if len(selection) > 0 {
			indices = selection[0]
		} else if place != "" {
			indices = f.placeEntries(place)
		} else {
			indices = f.modScreenIndexes(back == ScreenGameMenu)
		}
		for _, n := range indices {
			s := m.screens[n]
			if s.Kind.isAction() {
				continue
			}
			m.entries = append(m.entries, n)
			rows = append(rows, PickerRow{Text: f.menuText(s.Mod + "  " + s.MenuLabel), Choosable: true})
		}
		m.list = NewPicker(rows)
	}
	f.showModPage(i)
}

func (f *flow) showModPage(i int) {
	m := &f.modUI
	if m.dynamic != nil && m.dynamic.room != nil {
		m.dynamic.view, m.dynamic.page = modui.View{}, modui.Row{}
		m.dynamic.room, m.dynamic.form = nil, nil
	}
	m.open, m.top, m.lines, m.live = i, 0, nil, nil
	m.hover, m.press = 0, windowRun{}
	m.focus = NewPicker(nil)
	f.menuPress.Clear()
	f.settingsHold = settingsHold{}
	f.clearMessage()
	f.setScreen(ScreenMod)
	if m.dynamic != nil {
		f.startView(i)
	}
}

func (f *flow) closeModScreen() {
	m := &f.modUI
	if m.list != nil && m.open < len(m.screens) {
		f.showModPage(len(m.screens))
		return
	}
	if m.dynamic != nil {
		// A closed page asks no units again: their map can be over.
		m.dynamic.view.Units, m.dynamic.page.Read = nil, nil
		if m.dynamic.room != nil {
			m.dynamic.view, m.dynamic.page = modui.View{}, modui.Row{}
			m.dynamic.room, m.dynamic.form = nil, nil
		}
	}
	m.live = nil
	back := m.back
	m.townPlace = ""
	f.menuPress.Clear()
	f.settingsHold = settingsHold{}
	m.open, m.top, m.lines, m.focus, m.list, m.entries = -1, 0, nil, nil, nil, nil
	m.hover, m.press = 0, windowRun{}
	f.clearMessage()
	if back == ScreenGameMenu {
		f.setScreen(ScreenGameMenu)
		f.rebuildGameMenu(m.returnPage, m.returnRow)
		f.setMenuUp(true)
		return
	}
	f.setScreen(back)
}

func (f *flow) modDialog() dialogGeometry {
	g := newDialogGeometry(gameOptionsDialog.W(), 424)
	// A page without a mod ID centres the body alone.
	if m := &f.modUI; m.open < 0 || m.open < len(m.screens) && m.screens[m.open].Mod == "" {
		g.Rectangle = g.Add(image.Pt(dialogShadowBand/2, dialogShadowBand/2))
	}
	return g
}

func (g dialogGeometry) readingArea() image.Rectangle {
	body := g.Body()
	return g.Rect(44, 84, body.Dx()-56, body.Dy()-100)
}

func (g dialogGeometry) closeButton() image.Rectangle {
	mid, y := g.Body().Dx()/2, g.Body().Dy()-82
	return g.Rect(mid-60, y, mid+60, y+30)
}

func (f *flow) modListBox() listBox {
	body := f.modDialog().readingArea()
	pitch := max(24, listRowPitch(f.menuFont))
	return listAtPitch(body, max(1, (body.Dy()-listBottomExtra)/pitch), pitch)
}

const (
	modIndent         = 14
	modEntryW         = 200
	modEntryH         = 28
	modEntryPitch     = 32
	modEntryMargin    = 10
	modFallbackLineH  = debugtext.LineHeight
	modTableLabelFrac = 5 // label column is 5/12 of the body, the value column the rest
)

// modLine is one drawn line of a screen body: text at the left, and for a table
// row the value at the start of the right column.
type modLine struct {
	control *modui.Row
	span    int
	// x and w are a column of a row inside the reading area, w zero the whole
	// width; beside is the next column's line on the same line.
	x, w, band  int
	beside      *modLine
	left, right string
	hint        string
	indent      bool
}

// modMeasure returns the pixel width of s in the font the page is drawn with.
func (a *App) modMeasure(s string) int {
	if f := a.flow.menuFont; f != nil {
		w, _ := f.Measure(a.flow.menuDisplayText(s))
		return w
	}
	return len([]rune(s)) * debugtext.CellWidth
}

// modLineHeight is the pitch of a body line.
func (a *App) modLineHeight() int {
	if f := a.flow.menuFont; f != nil {
		return f.Height() + 3
	}
	return modFallbackLineH
}

// modTextLines breaks s at spaces into lines no wider than width pixels. A word
// wider than the line is cut where it no longer fits.
func (a *App) modTextLines(s string, width int) []string {
	// Only a word that has to be cut is rebuilt from runes, which turns each
	// byte that is not UTF-8 into U+FFFD; a word that fits keeps its bytes.
	words := lineWords(s)
	for i, w := range words {
		if a.modMeasure(w) > width {
			words[i] = scrubUTF8(w)
		}
	}
	return modScreenRule.plain(lineBox{Measure: a.modMeasure, Width: width}, strings.Join(words, " "))
}

// modLines lays the open screen's body out as lines.
func (a *App) modLines(s ModScreen) []modLine {
	width := a.flow.modDialog().readingArea().Dx()
	if s.Entry != nil {
		a.flow.modUI.dynamic.bands = 0
		return a.viewLines(a.flow.modUI.dynamic.page.Children, width)
	}
	return a.modLinesIn(s, width)
}

func (a *App) modLinesIn(s ModScreen, width int) []modLine {
	var lines []modLine
	switch s.Kind {
	case ModScreenInfo:
		for i, p := range s.Paragraphs {
			if i > 0 {
				lines = append(lines, modLine{})
			}
			for _, l := range a.modTextLines(p, width) {
				lines = append(lines, modLine{left: l})
			}
		}
	case ModScreenList:
		for _, item := range s.Items {
			for i, l := range a.modTextLines(item, width-modIndent) {
				if i == 0 {
					lines = append(lines, modLine{left: "-", right: l})
					continue
				}
				lines = append(lines, modLine{right: l})
			}
		}
	case ModScreenTable:
		labelW := width * modTableLabelFrac / 12
		valueW := width - labelW - modIndent
		for _, row := range s.Rows {
			l, v := a.modTextLines(row[0], labelW), a.modTextLines(row[1], valueW)
			for i := 0; i < len(l) || i < len(v); i++ {
				var ml modLine
				if i < len(l) {
					ml.left = l[i]
				}
				if i < len(v) {
					ml.right = v[i]
				}
				ml.indent = true
				lines = append(lines, ml)
			}
		}
	}
	return lines
}

// modVisibleLines is how many body lines the page shows at once.
func (a *App) modVisibleLines() int {
	n := a.flow.modDialog().readingArea().Dy() / a.modLineHeight()
	if n < 1 {
		return 1
	}
	return n
}

// modMaxTop is the largest scroll offset of the open screen.
func (a *App) modMaxTop() int {
	if a.flow.modUI.open < 0 || a.flow.modUI.open >= len(a.flow.modUI.screens) {
		return 0
	}
	over := len(a.pageLines()) - a.modVisibleLines()
	if over < 0 {
		return 0
	}
	return over
}

// modBackCaption is the install's own OK word, in the install's code page, the
// caption the load window gives its way out.
func (a *App) modBackCaption() string {
	w := a.flow.loadUI.words
	if w.OK == "" {
		w = defaultLoadWindowWords()
	}
	return w.OK
}

// modCentredAt is the top left of s centred in r.
func (a *App) modCentredAt(s string, r image.Rectangle) image.Point {
	h := debugtext.LineHeight
	if f := a.flow.menuFont; f != nil {
		h = f.Height()
	}
	return image.Pt(r.Min.X+(r.Dx()-a.modMeasure(s))/2, r.Min.Y+(r.Dy()-h)/2)
}

func (a *App) pageLines() []modLine {
	m := &a.flow.modUI
	if m.lines == nil {
		m.lines = a.modLines(m.screens[m.open])
	}
	return m.lines
}

func (f *flow) modPage() settingsPage {
	m := &f.modUI
	g := f.modDialog()
	p := settingsPage{dialog: g, focus: m.focus, backdrop: true}
	body := g.readingArea()
	close := settingsControl{kind: settingsPush, rect: g.closeButton(), literal: true, label: f.menuWord("menu.mod_close"), commit: f.closeModScreen, key: "close"}
	if m.live != nil {
		p.title, p.titleSpan = f.menuWord("menu.mods"), g.Body().Dx()
		p.rows = func(a *App) []settingsControl { return a.liveRows(m.live, g, close) }
		return p
	}
	if m.open == len(m.screens) && m.list != nil {
		p.title, p.titleSpan = f.menuWord("menu.mods"), g.Body().Dx()
		box := f.modListBox()
		if m.list.visibleRows() != box.Rows {
			m.list.SetWindow(box.Rows)
		}
		entry := settingsControl{kind: settingsList, rect: box.Rect, box: box, list: m.list, openOnRelease: true}
		entry.text = func(i, width int) string {
			s := m.screens[m.entries[i]]
			name := f.menuText(s.MenuLabel)
			if f.menuFont != nil {
				name = menuFit(f.menuFont).Fit(name, width*2/3)
			}
			return rowEnds(f.menuFont, f.menuText(s.Mod), name, width)
		}
		p.focusHint = m.dynamic != nil && m.dynamic.keyFocus
		if p.focusHint && f.menuFont != nil {
			p.notice = g.Rect(32, g.Body().Dy()-50, g.Body().Dx()-32, g.Body().Dy()-18)
		}
		entry.commit = func() {
			if n, ok := m.list.Choose(); ok {
				f.showModPage(m.entries[n])
			}
		}
		p.rows = func(*App) []settingsControl { return []settingsControl{entry, close} }
		return p
	}
	if m.open < 0 || m.open >= len(m.screens) {
		return p
	}
	s := m.screens[m.open]
	if f.inModRoom() {
		return f.roomForm()
	}
	if s.Entry != nil && f.menuFont != nil {
		p.notice = g.Rect(32, g.Body().Dy()-50, g.Body().Dx()-32, g.Body().Dy()-18)
	}
	if s.Mod != "" {
		p.title, p.titleSpan = f.menuWord("menu.mods")+"   "+f.menuText(s.Mod), g.Body().Dx()
		if f.menuFont != nil {
			full := p.title
			p.title = menuFit(f.menuFont).Fit(full, p.titleSpan-48)
			if p.title != full {
				p.titleHint = full
			}
		}
	}
	p.rows = func(a *App) []settingsControl {
		if s.Mod == "" {
			close.label, close.quiet = a.modBackCaption(), true
		}
		if s.Entry != nil {
			close.commit = func() {
				if a.settleModEdits(true) {
					f.closeModScreen()
				}
			}
		}
		title := g.Rect(48, 40, g.Body().Dx()-48, 72)
		rows := []settingsControl{{kind: settingsHeading, rect: title, label: a.fitModText(s.Title, title.Dx()), hint: f.menuText(s.Title)}}
		lines := a.pageLines()
		top := min(m.top, a.modMaxTop())
		// A script window keeps every row in the layout, so focus and edits
		// hold while the body scrolls; its controls are cut at the body's edge.
		first, last := top, min(top+a.modVisibleLines(), len(lines))
		if s.Entry != nil {
			first, last = 0, len(lines)
		}
		rows = a.appendViewLines(rows, lines, body, first, last, top, a.modVisibleLines())
		return append(rows, close)
	}
	p.scroll = func(a *App) (scrollOwner, bool) {
		limit := a.modMaxTop()
		r := image.Rect(body.Max.X+8, body.Min.Y, body.Max.X+8+widgetSpriteSize, body.Max.Y)
		return scrollOwner{Bar: lineBar(r, m.top, limit, 0), Spec: modScreenList, Visible: a.modVisibleLines(), Set: func(n int) { m.top = n }}, limit > 0
	}
	p.focusHint = m.dynamic != nil && m.dynamic.keyFocus
	p.scrollKeys = func(a *App, in appInput) bool {
		if s.Entry != nil {
			if by := windowWalk(in); by != 0 && a.walkView(p, by) {
				return true
			}
			a.revealActed(p, in)
			if a.viewScroll(p, in) {
				return false
			}
			if (f.menuPress.Holds() || f.settingsHold.slider.active()) && wheeled(in) {
				return true
			}
		}
		m.top = textTop(modScreenList, in, m.top, a.modVisibleLines(), a.modMaxTop())
		return in.Up || in.Down || in.Home || in.End || in.PageUp || in.PageDown
	}
	return p
}

func (a *App) composeModScreen() (*image.RGBA, error) {
	p, ok := a.flow.settingsPage()
	if !ok {
		return nil, fmt.Errorf("no mod screen is open")
	}
	return a.settingsPicture(p), nil
}

func (a *App) drawSettingsPush(pix *image.RGBA, b pushButton) {
	font := a.flow.menuFont
	if font == nil && (b.Face == nil || b.Face.Font == nil) {
		label := b.Label
		b.Label = ""
		drawPushButton(pix, nil, b)
		at := a.modCentredAt(label, b.Rect)
		debugtext.Draw(pix, label, at.X, at.Y)
		return
	}
	drawPushButton(pix, font, b)
}

// modMenuEntryRects are the rectangles of the main menu's mod entries, stacked
// up from the bottom left corner of the frame.
func modMenuEntryRects(n int) []image.Rectangle {
	out := make([]image.Rectangle, n)
	for i := range out {
		y := frame.H - modEntryMargin - (n-i)*modEntryPitch + (modEntryPitch - modEntryH)
		out[i] = image.Rect(modEntryMargin, y, modEntryMargin+modEntryW, y+modEntryH)
	}
	return out
}

// drawModMenuEntries paints the main menu's mod entries onto a composed frame.
func (a *App) drawModMenuEntries(pix *image.RGBA) {
	f := a.flow
	idx := f.modEntries(false, nil)
	for k, r := range modMenuEntryRects(len(idx)) {
		over := f.modUI.hover == k+1
		label := a.fitModText(f.modEntryLabel(idx[k]), r.Dx()-12)
		if f.menuFont != nil {
			label = f.menuText(label)
		}
		a.drawSettingsPush(pix, pushButton{Rect: r, Label: label, Literal: true, Hover: over, Inside: over,
			Focus: f.modUI.press.taken && f.modUI.press.focus == k+1, Pressed: f.modUI.press.Pressed(k + 1)})
	}
}

// fitModText clips s to width pixels.
func (a *App) fitModText(s string, width int) string {
	return textfit.Spec{Measure: a.modMeasure, Unit: textfit.Rune, Side: textfit.End}.Fit(s, width)
}

// stepModMenu drives the main menu's mod entries. It reports whether the entries
// took the pointer event.
func (a *App) stepModMenu(in appInput) bool {
	f := a.flow
	idx := f.modEntries(false, nil)
	if len(idx) == 0 {
		return false
	}
	window := windowSpec{Sound: a.controlClick}
	for k, r := range modMenuEntryRects(len(idx)) {
		window.Controls = append(window.Controls, controlSpec{ID: k + 1, Rect: r})
	}
	if by := windowWalk(in); by != 0 {
		f.modUI.press.Clear()
		f.modUI.press.take(window.walk(f.modUI.press.focus, by))
		a.hasMenu = false
		return true
	}
	if in.Enter && f.modUI.press.taken {
		f.openModScreen(idx[f.modUI.press.focus-1], ScreenMenu, 0)
		return true
	}
	hit, _ := window.at(a.windowToNativeFrame(in.CursorX, in.CursorY))
	if hit != f.modUI.hover {
		f.modUI.hover = hit
		a.hasMenu = false
	}
	switch {
	case in.buttonPress() && hit != 0:
		f.modUI.press.press(window, in, hit, true)
		a.hasMenu = false
		a.sel.Move(0)
		return true
	case in.PrimaryReleased && f.modUI.press.Holds():
		_, activated := f.modUI.press.Release(hit, hit != 0)
		a.hasMenu = false
		if activated {
			f.openModScreen(idx[hit-1], ScreenMenu, 0)
		}
		return true
	}
	return false
}

// modEntryPoint is a window pixel inside main menu mod entry k (from zero), for
// a caller driving the menu with the pointer.
func (a *App) modEntryPoint(k int) (int, int, error) {
	rects := modMenuEntryRects(len(a.flow.modEntries(false, nil)))
	if k < 0 || k >= len(rects) {
		return 0, 0, fmt.Errorf("main menu has no mod entry %d", k)
	}
	r := rects[k]
	x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Max).Div(2))
	if !ok {
		return 0, 0, fmt.Errorf("mod entry %d has no window pixel at this placement", k)
	}
	return x, y, nil
}

// HeadlessModEntryPoint addresses visible buttons. The list has one opener.
func (a *App) HeadlessModEntryPoint(k int) (int, int, error) {
	if a == nil || a.flow == nil {
		return 0, 0, fmt.Errorf("headless mod entry point: nil application")
	}
	if a.flow.screen != ScreenMenu {
		return 0, 0, fmt.Errorf("headless mod entry point: screen is %s, not the main menu", a.flow.screen)
	}
	return a.modEntryPoint(k)
}

// HeadlessModBackPoint is a window pixel inside the open mod screen's back
// control.
func (a *App) HeadlessModBackPoint() (int, int, error) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenMod {
		return 0, 0, fmt.Errorf("headless mod back point: no mod screen is open")
	}
	r := a.flow.modDialog().closeButton()
	if a.flow.inModRoom() {
		p := a.flow.roomForm()
		if p.room.commands[3].ID != "" {
			return 0, 0, fmt.Errorf("room has four commands")
		}
		r = p.room.view.Page.Buttons[3]
	}
	x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Max).Div(2))
	if !ok {
		return 0, 0, fmt.Errorf("the back control has no window pixel at this placement")
	}
	return x, y, nil
}

func init() {
	screenHandlers[ScreenMod] = ScreenHandler{
		Name:     "mod",
		Activate: (*App).headlessActivateMod,
		List: func(f *flow) *Picker {
			if f.modUI.open == len(f.modUI.screens) {
				return f.modUI.list
			}
			return nil
		},
		Escape:   (*flow).closeModScreen,
		Music:    keepsMusic,
		OverMenu: func(f *flow) bool { return f.modUI.back == ScreenGameMenu || f.modUI.back == ScreenMap },
		Panel: func(f *flow) (image.Rectangle, bool) {
			if f.inModRoom() {
				return image.Rect(0, 0, frame.W, frame.H), true
			}
			return f.modDialog().Rectangle, true
		},
		Tip: (*App).settingsTooltip,
		Step: func(a *App, in *appInput, now time.Time) bool {
			if a.flow.modUI.back == ScreenTown {
				a.holdMapUnderCover(*in, now)
				if a.flow.screen != ScreenMod {
					return false
				}
				if a.flow.townModBlocked() {
					a.flow.suspendModPage()
					return false
				}
			}
			if a.flow.modUI.townPlace != "" && a.flow.currentTownPlace() != a.flow.modUI.townPlace {
				a.flow.modUI.list = nil
				a.flow.closeModScreen()
				return false
			}
			if a.flow.modUI.back == ScreenGameMenu {
				a.holdMapUnderMenu(*in, now)
				if a.flow.screen != ScreenMod {
					return false
				}
			}
			if a.flow.modUI.back == ScreenMap {
				a.holdModMap(*in, now)
				if a.flow.screen != ScreenMod {
					return false
				}
				if a.flow.viewer != nil && a.flow.viewer.NoticeOpen() {
					if a.flow.modUI.dynamic != nil {
						a.flow.suspendModPage()
					} else {
						a.flow.modUI.list = nil
						a.flow.closeModScreen()
					}
					return false
				}
			}
			if a.flow.inModRoom() && !a.flow.modUI.dynamic.room.Pick(0) {
				a.flow.modUI.list = nil
				a.flow.closeModScreen()
				return false
			}
			if d := a.flow.modUI.dynamic; d != nil {
				if at := image.Pt(in.CursorX, in.CursorY); at != d.cursor || in.PrimaryPressed {
					d.cursor, d.keyFocus = at, false
				}
				if windowWalk(*in) != 0 || in.Up || in.Down || in.Left || in.Right {
					d.keyFocus = true
				}
			}
			if a.flow.modUI.dynamic != nil && in.SecondaryPressed {
				a.suppressSecondaryRelease = true
				if !a.cancelModEdit() {
					a.flow.closeModScreen()
				}
				return false
			}
			if p, ok := a.flow.settingsPage(); ok {
				a.stepSettingsPage(p, *in)
				a.finishModStep()
				if a.flow.screen == ScreenMap && (in.Viewer.PrimaryDown || in.PrimaryPressed) {
					a.suppressPrimaryRelease = true
				}
			}
			return false
		},
		Compose: func(a *App) (*image.RGBA, error) { return a.composeModScreen() },
		Draw: func(a *App) {
			a.hasMenu = false
			pix, _ := a.composeScreen()
			a.writeCanvas(pix)
		},
	}
}

// runModAction takes the confirmed in-game menu action of mod entry i: the
// mission is left for its town, or reopened from its entry point. The map
// screen's advance seam decides; it answers NoticeStay when the mission cannot
// be left, and the menu stays as it was. A mission left this way is not a
// completed one, so no completion movie is requested.
func (f *flow) runModAction(i int) {
	if i < 0 || i >= len(f.modUI.screens) || f.screen != ScreenGameMenu || f.menuBack != ScreenMap || f.advance == nil {
		return
	}
	action := NoticeAbandon
	if f.modUI.screens[i].Kind == ModActionRestart {
		action = NoticeRestart
	}
	dest, msg, open := f.advance(action)
	if dest != NoticeToTown && dest != NoticeToMission {
		f.rebuildGameMenu(gameMenuRoot, 0)
		f.sayEngine(msg)
		return
	}
	f.modUI.pending = 0
	f.dropMenuPage()
	f.setMenuUp(false)
	f.setScreen(ScreenMap)
	f.menuPage = gameMenuRoot
	f.menuList = nil
	f.menuContext = GameMenuContext{}
	f.clearMessage()
	f.goNoticeDest(dest, msg, open)
}

func (a *App) appendViewLines(rows []settingsControl, lines []modLine, body image.Rectangle, first, last, top, visible int) []settingsControl {
	f, pitch := a.flow, a.modLineHeight()
	for i := first; i < last; i++ {
		line, y := lines[i], body.Min.Y+(i-top)*pitch
		for _, l := range line.columns() {
			if l.span < 0 {
				continue
			}
			left, right := body.Min.X, body.Max.X
			if l.w > 0 {
				left, right = body.Min.X+l.x, body.Min.X+l.x+l.w
			}
			if l.control != nil {
				for _, c := range a.viewControls(l, image.Rect(left, y, right, y+l.span*pitch), len(rows)) {
					c.view = body
					rows = append(rows, c)
				}
				continue
			}
			if i < top || i >= top+visible {
				rows = append(rows, settingsControl{kind: settingsHidden})
				continue
			}
			x := left + modIndent
			if l.indent {
				x += (right - left) * modTableLabelFrac / 12
			}
			// The body of the page is drawn apart from the first control on:
			// a line left out of it would be painted over.
			r := image.Rect(left, y, right, y+pitch)
			rows = append(rows, settingsControl{kind: settingsValue, rect: r, view: body, frame: r,
				label: l.left, value: l.right, labelAt: image.Pt(x, y), hint: f.menuText(l.hint), band: l.band})
		}
	}
	return rows
}

func (f *flow) modListHint(c settingsControl, n int) string {
	row := c.list.Rows()[n]
	width := c.box.rowTextBox(c.box.Row(0), row).Dx()
	full, hint := row.Text, c.hint
	if c.openOnRelease {
		s := f.modUI.screens[f.modUI.entries[n]]
		hint = ""
		if e := s.Entry; e != nil {
			hint = f.menuText(e.Hint)
		}
		name := f.menuText(s.MenuLabel)
		if hint != "" && (f.menuFont == nil || menuFit(f.menuFont).Fit(name, width*2/3) == name) {
			return hint
		}
	} else if hint != "" && c.text != nil && c.text(n, width) == full {
		return hint
	}
	return captionHint(strings.ReplaceAll(full, "\t", "  "), hint)
}

func (a *App) finishModStep() {
	if a.flow.screen == ScreenMod && a.flow.modUI.dynamic != nil {
		a.settleModEdits(false)
		a.stepView()
		a.restoreModFocus()
	}
}
