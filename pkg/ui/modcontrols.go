package ui

import (
	"cmp"
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"againrom/pkg/modui"
	"againrom/pkg/ui/widgetkit"
)

const (
	rowGap          = 4
	itemCellSize    = invCellSize
	spellCellSize   = bookCellSize
	portraitW       = 162
	portraitH       = 242
	modTextLimit    = 64
	modNumberDigits = 11
)

// fieldDraft is the text of an edit that is not committed: base is the value
// the edit started from.
type fieldDraft struct {
	state widgetkit.TextInputState
	base  string
}

func (d *fieldDraft) dirty() bool { return d.state.Text != d.base }

// draft is the edit of control id, started again when the applied value moves
// and the player typed nothing.
func (d *modPages) draft(id, value string, limit int, accept func(rune) bool) *fieldDraft {
	held := d.fields[id]
	if held == nil || held.base != value && !held.dirty() {
		held = &fieldDraft{base: value}
		held.state.Rules = widgetkit.TextInputRules{Limit: limit, Accept: accept}
		held.state.Reset(value)
		d.fields[id] = held
	}
	held.base = value
	return held
}

func numberRune(r rune) bool { return strings.ContainsRune("-0123456789", r) }

// rowNatural is the least width of a child of ui.row, and whether it keeps it.
func (a *App) rowNatural(r modui.Row) (int, bool) {
	switch r.Kind {
	case "item":
		return len(r.Cells)*(itemCellSize+rowGap) - rowGap, true
	case "spell":
		return len(r.Cells)*(spellCellSize+rowGap) - rowGap, true
	case "hero":
		return portraitW, true
	case "picture":
		return 96, false
	case "kit":
		return a.kitWidth(), false
	case "button":
		if len(r.Faces) > 0 {
			return modui.ButtonSide, true
		}
		return max(80, a.modMeasure(r.Label)+24), false
	case "check":
		return max(120, a.modMeasure(r.Label)+42), false
	case "number":
		return 160, false
	}
	return 150, false
}

// rowLines flows the children of a row into bands as wide as the page: a child
// that does not fit stands under the others.
func (a *App) rowLines(r modui.Row, width int) []modLine {
	var out []modLine
	for start := 0; start < len(r.Children); {
		used, end, flex := 0, start, 0
		for ; end < len(r.Children); end++ {
			need, fixed := a.rowNatural(r.Children[end])
			need = min(need, width)
			if end > start {
				need += rowGap
			}
			if end > start && used+need > width {
				break
			}
			used += need
			if !fixed {
				flex++
			}
		}
		spare, x := max(0, width-used), 0
		a.flow.modUI.dynamic.bands++
		band := a.flow.modUI.dynamic.bands
		var lines []modLine
		for i := start; i < end; i++ {
			w, fixed := a.rowNatural(r.Children[i])
			w = min(w, width)
			if !fixed {
				add := spare / flex
				w, spare, flex = w+add, spare-add, flex-1
			}
			for j, l := range a.viewLines(r.Children[i:i+1], w) {
				// A nested row brings a line of several columns: all move.
				for c := &l; c != nil; c = c.beside {
					c.x, c.w, c.band = c.x+x, cmp.Or(c.w, w), band
				}
				if j < len(lines) {
					end := &lines[j]
					for end.beside != nil {
						end = end.beside
					}
					end.beside = &l
				} else {
					lines = append(lines, l)
				}
			}
			x += w + rowGap
		}
		out = append(out, lines...)
		start = end
	}
	return out
}

// columns are a line and the lines of a row that stand beside it.
func (l modLine) columns() []modLine {
	out := []modLine{l}
	for next := l.beside; next != nil; next = next.beside {
		out = append(out, *next)
	}
	return out
}

// walkView moves the focus of a script window by Tab to the next control of
// the page or to Close, shuts an open list and scrolls the control into view.
func (a *App) walkView(p settingsPage, by int) bool {
	form := p.layout(a)
	for _, c := range form.controls {
		if c.drop != nil {
			c.drop.Open = false
		}
	}
	at := a.formWindow(form).walk(form.focus.Selection(), by)
	if at < 0 || at >= len(form.controls) {
		return false
	}
	form.focus.Select(at)
	c := form.controls[at]
	a.reveal(p, c, c.group.Selected)
	return true
}

// reveal scrolls the body until the row of control c is in view. A row higher
// than the body shows the control, or choice n of its radio group.
func (a *App) reveal(p settingsPage, c settingsControl, n int) {
	if p.room != nil || c.view.Empty() {
		return
	}
	m := &a.flow.modUI
	body, pitch := c.view, a.modLineHeight()
	r := c.frame
	if r.Dy() > body.Dy() {
		r = c.rect
	}
	if r.Dy() > body.Dy() && c.kind == settingsRadio {
		y := c.group.Rect.Min.Y + max(0, min(n, len(c.group.Labels)-1))*c.group.pitch()
		r = image.Rect(c.rect.Min.X, y, c.rect.Max.X, y+c.group.pitch())
		if n <= 0 {
			r.Min.Y = c.rect.Min.Y
		}
	}
	top := min(m.top, a.modMaxTop())
	lo, hi := r.Min.Y-body.Min.Y+top*pitch, r.Max.Y-body.Min.Y+top*pitch
	if hi > top*pitch+body.Dy() {
		top = (hi - body.Dy() + pitch - 1) / pitch
	}
	if lo < top*pitch {
		top = lo / pitch
	}
	m.top = max(0, min(top, a.modMaxTop()))
}

// revealActed scrolls to the focused control before a key acts on it.
func (a *App) revealActed(p settingsPage, in appInput) {
	if !(in.Enter || in.Panels || in.Left || in.Right || in.Up || in.Down || editsText(in)) {
		return
	}
	form := p.layout(a)
	at := form.focus.Selection()
	if at < 0 || at >= len(form.controls) {
		return
	}
	switch c := form.controls[at]; {
	case c.kind == settingsRadio && (in.Up || in.Left):
		a.reveal(p, c, c.group.Selected-1)
	case c.kind == settingsRadio && (in.Down || in.Right):
		a.reveal(p, c, c.group.Selected+1)
	case !in.Up && !in.Down:
		a.reveal(p, c, c.group.Selected)
	}
}

// settleModEdits keeps text or numbers typed into a field that lost the focus,
// with all into any field, and notes which control holds the focus. An open
// list is scrolled wholly into view.
func (a *App) settleModEdits(all bool) bool {
	f := a.flow
	d := f.modUI.dynamic
	p, ok := f.settingsPage()
	if !ok || d == nil || f.screen != ScreenMod {
		return true
	}
	m := p.layout(a)
	if m.focus == nil {
		return true
	}
	at := m.focus.Selection()
	for i, c := range m.controls {
		if c.keep != nil && !c.disabled && c.draft.dirty() && (all || i != at) && !c.keep() {
			f.menuPress.Clear()
			f.settingsHold = settingsHold{place: f.settingsHold.place}
			m.focus.Select(i)
			d.focused = c.key
			a.reveal(p, c, 0)
			return false
		}
		if c.drop != nil && c.drop.Open {
			a.reveal(p, c, 0)
		}
	}
	if at >= 0 && at < len(m.controls) {
		c := m.controls[at]
		d.focused = c.key
		if d.room != nil && roomField(c) && !c.disabled {
			d.roomFocus = roomFocus{kind: c.row.Kind}
			for _, prior := range m.controls[:at] {
				if roomField(prior) && prior.row.Kind == c.row.Kind {
					d.roomFocus.ordinal++
				}
			}
		}
	}
	return true
}

type roomFocus struct {
	kind    string
	ordinal int
}

func roomField(c settingsControl) bool {
	return c.row != nil && c.key != "close" && c.kind >= settingsCheck
}

func (r roomFocus) fallback(controls []settingsControl) string {
	first := ""
	for _, c := range controls {
		if !roomField(c) {
			continue
		}
		if first == "" && !c.disabled {
			first = c.key
		}
		if c.row.Kind == r.kind {
			if r.ordinal == 0 && !c.disabled {
				return c.key
			}
			r.ordinal--
		}
	}
	return cmp.Or(first, "close")
}

// Keep the same skill position when a new member has different skills.
func (a *App) restoreModFocus() {
	f := a.flow
	d := f.modUI.dynamic
	p, ok := f.settingsPage()
	if !ok || d == nil || f.screen != ScreenMod || d.focused == "" && d.room == nil {
		return
	}
	m := p.layout(a)
	if m.focus == nil {
		return
	}
	if at := m.focus.Selection(); at >= 0 && at < len(m.controls) && m.controls[at].key == d.focused && (d.room == nil || !m.controls[at].disabled) {
		return
	}
	f.menuPress.Clear()
	f.settingsHold = settingsHold{place: f.settingsHold.place}
	number, fallback := "", "close"
	if d.room != nil {
		fallback = d.roomFocus.fallback(m.controls)
	} else if i := strings.LastIndexByte(d.focused, '/'); i >= 0 && strings.HasPrefix(d.focused, "number/") {
		number = d.focused[:i] + "/2"
	}
	for _, key := range []string{d.focused, number, fallback} {
		for i, c := range m.controls {
			if key != "" && c.key == key && c.kind >= settingsCheck && !c.disabled {
				m.focus.Select(i)
				d.focused = key
				return
			}
		}
	}
}

// viewScroll reports that the focused or hovered control takes the key or the
// wheel before the page body does.
func (a *App) viewScroll(p settingsPage, in appInput) bool {
	m := &a.flow.modUI
	if m.lines == nil || !(in.Up || in.Down || in.PageUp || in.PageDown || in.Home || in.End || wheeled(in)) {
		return false
	}
	form := p.layout(a)
	for _, c := range form.controls {
		if c.drop != nil && c.drop.Open {
			return true
		}
	}
	i := m.focus.Selection()
	if wheeled(in) {
		hit, ok := a.formWindow(form).at(a.windowToNativeFrame(in.CursorX, in.CursorY))
		return ok && form.controls[hit].kind == settingsList
	}
	if i < 0 || i >= len(form.controls) {
		return false
	}
	switch form.controls[i].kind {
	case settingsList:
		return true
	case settingsRadio, settingsDropdown:
		return in.Up || in.Down
	case settingsField:
		return in.Home || in.End
	}
	return false
}

// bandStep is the next control of the same row, left or right of control at.
func bandStep(controls []settingsControl, at, by int) (int, bool) {
	for i := at + by; i >= 0 && i < len(controls) && controls[i].band == controls[at].band; i += by {
		if controls[i].kind >= settingsCheck && !controls[i].disabled {
			return i, true
		}
	}
	return 0, false
}

// cancelModEdit closes an open list, or gives the focused edit its value back.
func (a *App) cancelModEdit() bool {
	f := a.flow
	if f.screen != ScreenMod {
		return false
	}
	p, ok := f.settingsPage()
	if !ok {
		return false
	}
	m := p.layout(a)
	for _, c := range m.controls {
		if c.drop != nil && c.drop.Open {
			c.drop.Open = false
			return true
		}
	}
	if at := m.focus.Selection(); at >= 0 && at < len(m.controls) {
		if d := m.controls[at].draft; d != nil && d.dirty() {
			d.state.Reset(d.base)
			f.clearMessage()
			return true
		}
	}
	return f.closeRoomOverlay()
}

// holdUnderModPage steps the map for a tick the page takes whole.
func (a *App) holdUnderModPage(in appInput, now time.Time) {
	switch a.flow.modUI.back {
	case ScreenMap:
		a.holdModMap(in, now)
	case ScreenGameMenu:
		a.holdMapUnderMenu(in, now)
	}
}

// viewControls are the controls of the row on one line of the page.
func (a *App) viewControls(l modLine, rect image.Rectangle, at int) []settingsControl {
	f := a.flow
	d := f.modUI.dynamic
	r := *l.control
	var out []settingsControl
	hint := f.menuText(r.Hint)
	name := func(text string, area image.Rectangle) settingsControl {
		full := hint
		if a.modMeasure(text) > area.Dx() {
			full = captionHint(f.menuText(text), hint)
		}
		return settingsControl{kind: settingsValue, rect: area, label: a.fitModText(text, area.Dx()), hint: full}
	}
	top := image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+20)
	low := func(x, w int) image.Rectangle {
		return image.Rect(rect.Min.X+x, rect.Min.Y+22, rect.Min.X+x+w, rect.Min.Y+48)
	}
	switch r.Kind {
	case "kit":
		out = a.kitControls(r.Value, rect)
		if len(out) > 0 {
			out[0].hint = hint
		}
	case "item", "spell":
		size := itemCellSize
		if r.Kind == "spell" {
			size = spellCellSize
		}
		for i, cell := range r.Cells {
			box := image.Rect(0, 0, size, size).Add(image.Pt(rect.Min.X+i*(size+rowGap), rect.Min.Y))
			c := settingsControl{kind: settingsCell, rect: box, part: i, tip: cell.Info, item: r.Kind == "item"}
			if r.Hint != "" {
				c.tip, c.item = []string{hint}, false
			}
			c.paint = a.cellPainter(r.Kind, cell)
			c.key = fmt.Sprintf("%s/%s/%d/%d", r.Kind, cell.Name, cell.Slot, cell.ID)
			out = append(out, c)
		}
	case "hero":
		box := image.Rect(0, 0, portraitW, min(portraitH, f.modDialog().readingArea().Dy())).Add(rect.Min)
		c := settingsControl{kind: settingsCell, rect: box, hint: hint}
		c.paint = func(dst *image.RGBA, box image.Rectangle, focused bool) {
			border := invCellBorder
			if focused {
				border = spellbookSelected
			}
			drawInventoryCell(dst, box, r.Picture, border)
		}
		out = append(out, c)
	case "field":
		draft := d.draft(r.ID, d.view.Texts[r.ID], modTextLimit, strconv.IsPrint)
		c := settingsControl{kind: settingsField, rect: low(0, rect.Dx()), part: 1, draft: draft, field: &draft.state, hint: hint}
		c.keep = func() bool {
			draft.base = draft.state.Text
			d.view.Texts[r.ID] = draft.state.Text
			d.changed = true
			return true
		}
		out = append(out, name(r.Label, top), c)
	case "number":
		o := f.pageOption(r)
		text := o.Label
		if o.Pending {
			text = "... " + text
		}
		draft := d.draft(r.ID, strconv.Itoa(o.Value), modNumberDigits, numberRune)
		typed := func() (int, bool) {
			n, err := strconv.Atoi(strings.TrimSpace(draft.state.Text))
			return n, err == nil && n >= o.Min && n <= o.Max
		}
		step := func(x, by int, sign string) settingsControl {
			from := o.Value
			if n, ok := typed(); ok {
				from = n
			}
			next := min(o.Max, max(o.Min, from+by))
			return settingsControl{kind: settingsPush, rect: low(x, 28), label: sign, literal: true, hint: hint,
				disabled: o.Set == nil || next == o.Value, commit: func() { f.clearMessage(); delete(d.fields, r.ID); o.Set(next) }}
		}
		field := settingsControl{kind: settingsField, rect: low(32, 92), part: 2, draft: draft, field: &draft.state, hint: hint, disabled: o.Set == nil}
		field.keep = func() bool {
			n, ok := typed()
			if !ok || o.Set == nil {
				f.sayEngine(fmt.Sprintf(f.word("mods.number"), o.Min, o.Max))
				return false
			}
			f.clearMessage()
			draft.state.Reset(strconv.Itoa(n))
			draft.base = draft.state.Text
			o.Set(n)
			return true
		}
		minus, plus := step(0, -1, "-"), step(128, 1, "+")
		minus.part, plus.part = 1, 3
		out = append(out, name(text, top), minus, field, plus)
	case "select":
		o := f.pageOption(r)
		text := o.Label
		if o.Pending {
			text = "... " + text
		}
		title, box := top, low(0, rect.Dx())
		if rect.Dx() >= 300 {
			title.Max = image.Pt(rect.Min.X+rect.Dx()/2-4, rect.Min.Y+26)
			box = image.Rect(rect.Min.X+rect.Dx()/2, rect.Min.Y, rect.Max.X, rect.Min.Y+26)
		}
		c := settingsControl{kind: settingsDropdown, rect: box, hint: hint, literal: true}
		c, d.drops[r.ID] = a.choiceDrop(o, r.Labels, c, d.drops[r.ID])
		c.hint = name(text, title).hint
		if n := c.drop.List.Selection(); n >= 0 && n < len(r.Labels) && a.modMeasure(r.Labels[n]) > box.Dx()-36 {
			c.hint = captionHint(f.menuText(r.Labels[n]), c.hint)
		}
		out = append(out, name(text, title), c)
	case "radio":
		o := f.pageOption(r)
		text := o.Label
		if o.Pending {
			text = "... " + text
		}
		c := settingsControl{kind: settingsRadio, rect: rect, disabled: o.Set == nil, hint: hint}
		c.label = f.menuText(a.fitModText(text, rect.Dx()-4))
		c.rect.Max.Y = rect.Min.Y + 22 + 24*len(r.Labels)
		g := choiceGroup{Kind: choiceRadio, Rect: image.Rect(rect.Min.X, rect.Min.Y+22, rect.Max.X, c.rect.Max.Y),
			Selected: o.Value, Off: f.gameOptions.Radios[0], On: f.gameOptions.Radios[1]}
		for _, s := range r.Labels {
			g.Labels = append(g.Labels, f.menuText(a.fitModText(s, rect.Dx()-32)))
			if a.modMeasure(s) > rect.Dx()-32 {
				c.hint = captionHint(f.menuText(strings.Join(r.Labels, " / ")), hint)
			}
		}
		if a.modMeasure(text) > rect.Dx()-4 {
			c.hint = captionHint(f.menuText(text), c.hint)
		}
		c.group = g
		c.set = func(n int) int {
			if o.Set != nil {
				o.Set(n)
			}
			return n
		}
		out = append(out, c)
	default:
		out = append(out, a.viewControl(r, rect, at))
	}
	for i := range out {
		c := &out[i]
		c.row, c.band, c.frame = l.control, l.band, rect
		if c.key == "" && c.kind >= settingsCheck {
			id := r.ID
			if r.Kind == "hud" || r.Kind == "kit" {
				// A line of the Map lines page and a set's row have no id but
				// their number.
				id = strconv.Itoa(r.Value)
			}
			c.key = fmt.Sprintf("%s/%s/%d", r.Kind, id, c.part)
		}
		// A press on a button first keeps what was typed beside it.
		if keep := c.keep; keep != nil {
			c.commit = func() { keep() }
		} else if commit := c.commit; commit != nil {
			c.commit = func() {
				if a.settleModEdits(true) {
					commit()
				}
			}
		}
	}
	return out
}

// cellPainter draws an item as a worn cell and a spell as the book draws it.
func (a *App) cellPainter(kind string, cell modui.Cell) func(*image.RGBA, image.Rectangle, bool) {
	f := a.flow
	return func(dst *image.RGBA, box image.Rectangle, focused bool) {
		if kind == "spell" {
			e := SpellEntry{ID: uint32(cell.ID), Name: f.menuText(cell.Name), Icon: cell.Icon}
			fontBookLook(f.menuFont).spell(dst, box, e, focused)
			return
		}
		drawWornCells(dst, []WornCell{{Icon: cell.Icon, Box: box}})
		if cell.Purse || cell.Count > 1 {
			drawInventoryPackCount(dst, box, box.Max.Y, cell.Count, cell.Purse, cell.Balance, f.menuFont)
		}
		if focused {
			drawFrame(dst, frameSpec{Kind: frameOutline, Rect: box, Border: spellbookSelected})
		}
	}
}

// choiceDrop fills a drop-down control of the choices of a live setting; held
// keeps its open list from one layout to the next.
func (a *App) choiceDrop(o LiveOption, labels []string, c settingsControl, held *dropdown) (settingsControl, *dropdown) {
	f := a.flow
	if held == nil || held.List.Len() != len(labels) {
		items := make([]PickerRow, len(labels))
		for i := range items {
			items[i].Choosable = true
		}
		held = &dropdown{List: NewPicker(items)}
	}
	for i, s := range labels {
		held.List.Rows()[i].Text = f.menuText(a.fitModText(s, c.rect.Dx()-36))
	}
	c.disabled = o.Set == nil
	if c.disabled {
		held.Open = false
	}
	if !held.Open {
		held.List.Select(o.Value)
	}
	c.drop = held
	c.set = func(n int) int {
		if o.Set != nil {
			o.Set(n)
		}
		return n
	}
	return c, held
}

// suspendedPage is a page a dialogue or an outcome took off the map.
type suspendedPage struct {
	viewer *Viewer
	state  modScreenState
	pages  modPages
}

func (f *flow) suspendModPage() {
	d := f.modUI.dynamic
	s := &suspendedPage{viewer: f.viewer, state: f.modUI, pages: *d}
	f.modUI.list = nil
	f.closeModScreen()
	d.suspended = s
}

// resumeModPage gives a suspended page back when its mission still shows and
// nothing stands over the map. A hero the page can no longer read closes it.
func (f *flow) resumeModPage() bool {
	d := f.modUI.dynamic
	s := d.suspended
	if s == nil {
		return false
	}
	if s.state.back == ScreenTown {
		if f.screen != ScreenTown {
			d.suspended = nil
			return false
		}
		if f.townModBlocked() {
			return false
		}
		if f.currentTownPlace() != s.state.townPlace {
			d.suspended = nil
			return false
		}
	} else if s.viewer == f.viewer && f.popupOpen() {
		return false
	}
	d.suspended = nil
	if s.viewer != f.viewer {
		return false
	}
	f.modUI = s.state
	d.room, d.pack, d.book, d.bookLast = s.pages.room, s.pages.pack, s.pages.book, s.pages.bookLast
	d.view, d.page, d.lists, d.fields, d.drops = s.pages.view, s.pages.page, s.pages.lists, s.pages.fields, s.pages.drops
	for _, drop := range d.drops {
		drop.Open = false
	}
	d.changed = true
	f.modUI.press = windowRun{}
	f.menuPress.Clear()
	f.settingsHold = settingsHold{}
	f.clearMessage()
	f.setScreen(ScreenMod)
	f.refreshView()
	return f.screen == ScreenMod
}

// modTip is the whole caption of the map button under the cursor, when the
// button shows less.
func (a *App) modTip(v *Viewer, p image.Point) tooltipTarget {
	w := a.modButtons(v)
	id, ok := w.at(p, true)
	if !ok {
		return tooltipTarget{}
	}
	button, _ := w.control(id)
	place := mapPlaces[id-1]
	if place.small {
		return a.cornerTip(a.flow.modUI.dynamic.overlay.corner(id))
	}
	i := a.flow.groupIndex(a.flow.placeEntries(place.name))
	return a.entryTip(i, button.Rect)
}
