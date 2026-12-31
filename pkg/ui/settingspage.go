package ui

import (
	"image"
	"strings"

	"againrom/pkg/modui"
	"againrom/pkg/render/debugtext"
	"againrom/pkg/render/frame"
	"againrom/pkg/ui/widgetkit"
)

type settingsPage struct {
	room       *roomForm
	rows       func(*App) []settingsControl
	focus      *Picker
	backdrop   bool
	scrollKeys func(*App, appInput) bool
	dialog     dialogGeometry
	titleSpan  int
	title      string
	titleHint  string
	control    func(a *App, row gameMenuRow, c *settingsControl)
	extras     func(a *App) []settingsControl
	// scroll is the bar over rows the page hides, false when it shows all.
	scroll func(a *App) (scrollOwner, bool)
	// notice is where the page's message wraps, two lines at most.
	notice image.Rectangle
	// enterOK: Enter presses OK unless a push button has the focus.
	enterOK bool
	// focusHint puts the focused control's hint in the notice.
	focusHint bool
}

// at is a menu row's control: a push button with the row's words at the row's
// place, changed by the page where the row is something else.
func (p settingsPage) at(a *App, row gameMenuRow) settingsControl {
	c := settingsControl{kind: settingsPush, rect: row.bounds, label: row.Label, literal: row.Literal, disabled: !row.Enabled}
	p.control(a, row, &c)
	c.commit = a.chooseGameMenu
	c.accept = row.Action == gameMenuPageReturn
	return c
}

type settingsForm struct {
	controls   []settingsControl
	focus      *Picker
	accept     int
	shortcut   func(rune) bool
	walkArrows bool
}

func (p settingsPage) layout(a *App) settingsForm {
	m := settingsForm{focus: p.focus, accept: -1}
	if p.rows != nil {
		m.controls = p.rows(a)
		m.walkArrows = true
		if m.focus != nil && (m.focus.Len() != len(m.controls) || a.flow.modUI.dynamic != nil && a.flow.screen == ScreenMod) {
			rows := make([]PickerRow, len(m.controls))
			for i, c := range m.controls {
				rows[i].Choosable = c.kind >= settingsCheck && !c.disabled
			}
			m.focus.SetRows(rows)
			if _, ok := m.focus.Choose(); !ok {
				m.focus.Select(a.formWindow(m).walk(-1, 1))
			}
		}
	} else {
		m.focus = a.flow.menuList
		m.shortcut = func(r rune) bool { return a.flow.chooseGameMenuAccelerator(r, a.beforeGameMenuAction) }
		for _, row := range a.flow.menuRows() {
			m.controls = append(m.controls, p.at(a, row))
		}
	}
	if p.extras != nil {
		m.controls = append(m.controls, p.extras(a)...)
	}
	for i, c := range m.controls {
		if p.enterOK && c.accept {
			m.accept = i
		}
		if c.drop != nil {
			d := c.drop
			d.Rect = c.rect
			d.Fill, d.Ink = editShade, gameMenuText
			if d.List != nil {
				if n := d.List.Selection(); n >= 0 && n < d.List.Len() {
					d.Text = d.List.Rows()[n].Text
				}
				*d = d.fitList(p.dialog.Body(), a.flow.menuFont, c.rect.Dx(), pickerVisible)
			}
		}
	}
	return m
}

type settingsKind uint8

const (
	settingsHidden settingsKind = iota
	settingsCaption
	settingsHeading
	settingsValue
	settingsPicture
	settingsText
	// settingsBar is a framed bar; labelAt moves its label from the left end.
	settingsBar
	settingsCheck
	settingsRadio
	settingsSlider
	settingsPush
	settingsList
	settingsField
	settingsTabs
	settingsDropdown
	// settingsCell is an item, a spell or a portrait, which the player reads.
	settingsCell
)

// settingsBarInset is a settingsBar label's offset from the bar's left edge.
const settingsBarInset = 10

// settingsControl is one control; its kind picks how it draws, what a press
// does and which keys it takes.
//
// Its texts are in one of two forms, by kind. A heading and a value take label
// and value as raw UTF-8 and encode them when drawn, as modMeasure and
// fitModText take them; every other kind draws its texts as they are, so they
// are built with menuText or menuWord. literal is no part of this: it only
// turns off the accelerator mark.
type settingsControl struct {
	// small is a mod's small button, which counts every press of a double
	// click.
	small                        bool
	surface                      TownSurfaceControl
	progress                     *modui.Row
	tabHints                     []string
	commit                       func()
	accept, quiet, openOnRelease bool
	picture                      *image.RGBA
	value                        string
	field                        *widgetkit.TextInputState
	tabs                         tabStrip
	drop                         *dropdown

	push     *pushButton
	kind     settingsKind
	rect     image.Rectangle
	label    string
	hint     string
	hintRect image.Rectangle
	literal  bool
	// gold draws a caption in the menu gold.
	gold     bool
	on       bool
	disabled bool
	group    choiceGroup
	slider   hSlider
	list     *Picker
	box      listBox
	text     listRowText
	labelAt  image.Point
	// set takes a radio choice or a slider position and answers the
	// position the slider shows.
	set func(int) int
	// adjust moves the focused control one step left (-1) or right (+1).
	adjust func(delta int)
	// focusing: a drag released inside the window focuses the slider's row.
	focusing bool
	released func()
	// submit takes the value a press or drag of the slider ends on, wherever
	// the pointer is then.
	submit func(int)
	// picked runs after a press selects a list row.
	picked func()
	// activate replaces choosing the row when a push button activates.
	activate func(p image.Point)
	// paint draws a cell; tip is its hint, shown as an item's when item.
	paint func(dst *image.RGBA, r image.Rectangle, focused bool)
	tip   []string
	item  bool
	// row, part and band name a control of a mod page from one layout to the
	// next, and the row of the page it stands in.
	row        *modui.Row
	part, band int
	draft      *fieldDraft
	// view is the body a scrolling page cuts this control at, empty on a
	// still page; frame is the control's row as scrolled.
	view, frame image.Rectangle
	// key names a control of a mod page from one filling to the next; keep
	// ends the edit of a field that lost the focus.
	key  string
	keep func() bool
}

// area is the part of r the page shows of this control.
func (c settingsControl) area(r image.Rectangle) image.Rectangle {
	if c.view.Empty() {
		return r
	}
	return r.Intersect(c.view)
}

// settingsHold is the control a held button began on, its row plus one,
// with a slider's gesture and the position it shows.
type settingsHold struct {
	row     int
	value   int
	slider  sliderInput
	bar     scrollBarInput
	barList *Picker
	place   pointerPlace
	entry   int
}

func (c settingsControl) entryAt(p image.Point) (int, bool) {
	if c.openOnRelease {
		return c.box.visibleEntryAt(c.list, p)
	}
	return c.box.EntryAt(c.list, p)
}

func (c settingsControl) hit() image.Rectangle {
	if c.kind == settingsSlider {
		return c.slider.Rect
	}
	return c.rect
}

// settingsPage is the open settings page, when its controls are wired.
func (f *flow) settingsPage() (settingsPage, bool) {
	if f.screen == ScreenMod {
		p := f.modPage()
		return p, p.rows != nil
	}
	if s := f.menuPageRow().settings; s != nil {
		p := s(f)
		return p, !p.dialog.Empty()
	}
	return settingsPage{}, false
}

func (a *App) settingsPicture(p settingsPage) *image.RGBA {
	f := a.flow
	g := p.dialog
	var dst *image.RGBA
	pointer, pointerOK := a.pointerFrame()
	m := p.layout(a)
	if p.room != nil {
		dst = p.room.picture(a, m, pointer, pointerOK)
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))
		fr := f.menuPlacement().frame(g.frame(f.menuArt))
		if p.backdrop {
			f.menuPlacement().backdrop.paint(a, dst)
			fr.Body = false
			if fr.Spec.rect() != g.Rectangle {
				fr.Spec = windowFrame(g.Body(), f.menuArt)
			}
		}
		drawDialog(dst, f.menuFont, Dialog{Box: dst.Bounds(), Frames: []dialogFrame{fr}})
	}
	font := f.menuFont
	if p.title != "" && font == nil {
		debugtext.Draw(dst, p.title, g.Min.X+(p.titleSpan-len(p.title)*debugtext.CellWidth)/2, g.Min.Y+20)
	}
	if p.title != "" && font != nil {
		title := gameMenuLabelText(p.title)
		font.Draw(dst, title, g.Min.X+(p.titleSpan-font.Advance(title))/2, g.Min.Y+20, gameMenuText)
	}
	popup := -1
	// Controls of a scrolling body are drawn on a copy, and only the body is
	// taken back from it.
	var cut *image.RGBA
	var view image.Rectangle
	for i, c := range m.controls {
		if p.room != nil && cut != nil && c.view != view {
			drawPicture(dst, cut, cut.Bounds().Min, view, pictureSrc)
			cut = nil
		}
		if c.surface.Kind != TownSurfaceControlNone {
			continue
		}
		if c.drop != nil && c.drop.Open {
			popup = i
			continue
		}
		into, over := dst, pointerOK
		if !c.view.Empty() {
			if c.frame.Intersect(c.view).Empty() {
				continue
			}
			if cut == nil {
				cut, view = image.NewRGBA(dst.Bounds()), c.view
				drawPicture(cut, dst, dst.Bounds().Min, view, pictureSrc)
			}
			_, on := (controlLayout{{rect: c.view}}).under(pointer)
			into, over = cut, pointerOK && on
		}
		a.drawSettingsControl(into, c, i, m.focus != nil && i == m.focus.Selection() && !c.quiet, pointer, over)
	}
	if cut != nil {
		drawPicture(dst, cut, cut.Bounds().Min, view, pictureSrc)
	}
	if p.scroll != nil {
		if owner, ok := p.scroll(a); ok {
			drawVScrollBar(dst, a.media.scroll, owner.Bar.withPointer(pointer, pointerOK))
		}
	}
	if p.room != nil {
		p.room.overlays(a, dst, pointer, pointerOK)
		if p.focusHint && m.focus != nil {
			if i := m.focus.Selection(); i >= 0 && i < len(m.controls) && m.controls[i].surface.Kind != TownSurfaceControlNone {
				drawFrame(dst, frameSpec{Kind: frameOutline, Rect: m.controls[i].rect, Border: loadSelectedText})
			}
		}
		if font != nil {
			p.notice = townSurfaceMessageRect()
			if p.room.pack != nil {
				p.notice = p.notice.Add(image.Pt(0, -p.room.pack.Layout.Pack.Dy()))
			}
			if b := p.room.view.BookView; b != nil {
				p.notice = p.notice.Add(image.Pt(0, b.Hit.Min.Y-p.notice.Max.Y))
			}
		}
	}
	if !p.notice.Empty() {
		note := f.msg
		if at := m.focus; note == "" && p.focusHint && at != nil && at.Selection() >= 0 && at.Selection() < len(m.controls) {
			c := m.controls[at.Selection()]
			note = c.hint
			if c.kind == settingsList && c.list != nil && (c.openOnRelease || c.hint != "") {
				if n, ok := c.list.Choose(); ok {
					note = f.modListHint(c, n)
				}
			}
			if len(c.tip) > 0 {
				note = strings.Join(c.tip, "  ")
			}
			note = strings.ReplaceAll(note, "#", " ")
		}
		for i, line := range noticeFlowLines(font, note, p.notice.Dx()) {
			if i == 2 {
				break
			}
			at := p.notice.Min.Add(image.Pt(0, i*(font.Height()+1)))
			if p.room != nil {
				w, h := font.Measure(line)
				rect := image.Rect(0, 0, w, h).Add(at)
				if p.room.shadeNotice(rect, f.modUI.dynamic.page.Children) {
					drawFrame(dst, frameSpec{Kind: frameFill, Rect: rect, Fill: editShade})
				}
			}
			font.Draw(dst, line, at.X, at.Y, gameMenuText)
		}
	}
	if p.notice.Empty() {
		a.drawMenuAcknowledgement(dst)
	}
	if popup >= 0 {
		a.drawSettingsControl(dst, m.controls[popup], popup, true, pointer, pointerOK)
	}
	return dst
}

func (a *App) drawSettingsControl(dst *image.RGBA, c settingsControl, row int, focused bool, pointer image.Point, pointerOK bool) {
	f := a.flow
	font := f.menuFont
	r := c.rect
	since := markCapture()
	switch c.kind {
	case settingsPicture:
		if c.picture != nil && !c.picture.Bounds().Empty() {
			editorBlit(dst, c.picture, fitRect(c.picture.Bounds().Size(), r), false)
		}
	case settingsTabs:
		tabs := c.tabs.layout(r, menuFit(font))
		part, n := popupMiss, 0
		if pointerOK && !c.disabled {
			part, n = tabs.hit(pointer)
		}
		c.tabs.draw(dst, font, tabs, nil, part, n)
	case settingsDropdown:
		d := *c.drop
		d.Focus, d.Disabled = focused, c.disabled
		drawDropdown(dst, font, a.media.scroll, d, nil, pointer, pointerOK)
	case settingsField:
		if font != nil {
			e, label := a.settingsEdit(c, focused)
			drawEditField(dst, e, func(at image.Point) {
				font.Draw(dst.SubImage(r.Inset(2)).(*image.RGBA), label, at.X, at.Y, gameMenuText)
			})
			if c.disabled {
				dimDisabledRow(dst, r, since)
			}
		}
	case settingsCell:
		c.paint(dst, r, focused)
	case settingsHeading, settingsValue:
		at := r.Min
		if c.kind == settingsHeading {
			at = a.modCentredAt(c.label, r)
		}
		put := func(s string, x int) {
			if s == "" {
				return
			}
			if font == nil {
				debugtext.Draw(dst, s, x, at.Y)
				return
			}
			font.Draw(dst, f.menuDisplayText(s), x, at.Y, gameMenuText)
		}
		put(c.label, at.X)
		put(c.value, c.labelAt.X)
		if c.progress != nil {
			drawModProgress(dst, r.Add(image.Pt(0, r.Dy())), *c.progress)
		}
	case settingsCaption:
		ink := gameMenuText
		if c.gold {
			ink = loadSelectedText
		}
		font.Draw(dst.SubImage(r).(*image.RGBA), gameMenuLabelText(c.label), r.Min.X, r.Min.Y, ink)
	case settingsText:
		font.Draw(dst, c.label, r.Min.X+r.Dx()/2-font.Advance(c.label)/2, r.Min.Y+(r.Dy()-font.Height())/2, gameMenuText)
	case settingsBar:
		drawPushButton(dst, font, pushButton{Rect: r})
		font.Draw(dst.SubImage(r).(*image.RGBA), c.label, r.Min.X+settingsBarInset+c.labelAt.X, r.Min.Y+(r.Dy()-font.Height())/2, gameMenuText)
	case settingsCheck:
		g := choiceGroup{Kind: choiceCheck, Rect: r, Labels: []string{c.label}, Focus: focused, Disabled: c.disabled,
			Off: f.gameOptions.Checks[0], On: f.gameOptions.Checks[1]}
		if c.on {
			g.Mask = 1
		}
		drawChoiceGroup(dst, font, g)
	case settingsRadio:
		font.Draw(dst.SubImage(r).(*image.RGBA), gameMenuLabelText(c.label), r.Min.X+2, r.Min.Y+2, gameMenuText)
		if c.disabled {
			dimDisabledRow(dst, image.Rect(r.Min.X, r.Min.Y, r.Max.X, c.group.Rect.Min.Y), since)
		}
		g := c.group
		g.Focus, g.Disabled = focused, c.disabled
		drawChoiceGroup(dst, font, g)
	case settingsSlider:
		if c.label != "" {
			tone := gameMenuText
			if focused {
				tone = loadSelectedText
			}
			font.Draw(dst.SubImage(r).(*image.RGBA), gameMenuLabelText(c.label), r.Min.X, r.Min.Y, tone)
		}
		s := a.settingsSlider(c, row)
		drawHSlider(dst, a.media.scroll, s)
		if c.disabled {
			dimDisabledRow(dst, image.Rect(r.Min.X, r.Min.Y, r.Max.X, s.Rect.Min.Y), since)
		}
	case settingsPush:
		inside := pointerOK && pointer.In(r)
		b := pushButton{Rect: r, Label: c.label, Literal: c.literal}
		if c.push != nil {
			b = *c.push
		}
		b.Hover, b.Inside, b.Focus = inside, inside, focused
		b.Pressed, b.Disabled = row >= 0 && f.menuPress.Pressed(row), c.disabled
		a.drawSettingsPush(dst, b)
	case settingsList:
		if c.label != "" && font != nil {
			font.Draw(dst, gameMenuLabelText(c.label), c.labelAt.X, c.labelAt.Y, loadSelectedText)
		}
		drawListBox(dst, font, a.media.scroll, c.box, c.list, c.text, pointer, pointerOK)
		if c.disabled {
			dimDisabledRow(dst, r, since)
		}
	}
}

// settingsSlider is a slider as drawn: a held drag shows its own position.
func (a *App) settingsSlider(c settingsControl, row int) hSlider {
	s := c.slider
	if h := a.flow.settingsHold; h.row == row+1 && h.slider.active() {
		s.Pos = h.value
	}
	p, ok := a.pointerFrame()
	s = s.withPointer(p, ok)
	s.Disabled = c.disabled
	return s
}

// stepSettingsPage is a settings page's input: a key takes the tick;
// otherwise the pointer drives the control under it by its kind.
func (a *App) stepSettingsPage(p settingsPage, in appInput) bool {
	f := a.flow
	m := p.layout(a)
	if m.focus == nil {
		return false
	}
	if in.Unfocused {
		f.menuPress.Clear()
		f.settingsHold = settingsHold{}
		return false
	}
	if p.scrollKeys != nil && p.scrollKeys(a, in) || a.settingsKey(m, in) {
		if in.PrimaryReleased || p.rows != nil && (f.settingsHold.row != 0 || f.menuPress.Holds()) {
			// A key in the release's tick takes the tick and drops the latch.
			f.menuPress.Clear()
			f.settingsHold = settingsHold{place: f.settingsHold.place}
		}
		return f.takeMenuExit()
	}
	a.settingsPointer(p, m, in)
	return f.takeMenuExit()
}

func (a *App) settingsKey(m settingsForm, in appInput) bool {
	at := m.focus.Selection()
	if at < 0 || at >= len(m.controls) {
		return false
	}
	c := m.controls[at]
	if c.kind == settingsField && !c.disabled && (editsText(in) || in.SelectText) {
		keys := textInputKeys(in)
		keys.Shift = in.Viewer.Shift || in.ShiftHeld
		*c.field = widgetkit.EditText(*c.field, keys, c.field.Rules)
		return true
	}
	if c.drop != nil && c.drop.List != nil && !c.disabled {
		d := c.drop
		switch {
		case in.Enter || in.Panels:
			d.Open = !d.Open
			if !d.Open && c.set != nil && d.List.Len() > 0 {
				c.set(d.List.Selection())
			}
			return true
		case in.Left || in.Right || in.Up || in.Down:
			by := 1
			if in.Left || in.Up {
				by = -1
			}
			if dropdownStep(d.List, by) && !d.Open && c.set != nil {
				c.set(d.List.Selection())
			}
			return true
		case windowWalk(in) != 0:
			d.Open = false
		}
	}
	if c.kind == settingsTabs && !c.disabled && (in.Left || in.Right) {
		n := c.tabs.Active + 1
		if in.Left {
			n -= 2
		}
		if n >= 0 && n < len(c.tabs.Captions) {
			c.set(n)
		}
		return true
	}
	if (in.Left || in.Right) && c.adjust != nil {
		delta := -1
		if in.Right {
			delta = 1
		}
		c.adjust(delta)
		return true
	}
	if by := windowWalk(in); by != 0 {
		m.focus.Select(a.formWindow(m).walk(at, by))
		return true
	}
	if (in.Left || in.Right) && c.band != 0 {
		by := 1
		if in.Left {
			by = -1
		}
		if i, ok := bandStep(m.controls, at, by); ok {
			m.focus.Select(i)
		}
		return true
	}
	if c.kind == settingsList && c.list != nil && (in.Up || in.Down || in.PageUp || in.PageDown || in.Home || in.End) {
		switch {
		case listKey(c.list, in.Up, in.Down, in.PageUp, in.PageDown):
		case in.Home:
			c.list.Select(0)
		case in.End:
			c.list.Select(c.list.Len() - 1)
		}
		if c.picked != nil && m.walkArrows {
			c.picked()
		}
		return true
	}
	if (in.Up || in.Down) && c.kind == settingsRadio {
		// Focused arrows move the group's own selection, stop at its ends
		// and keep the focus (MENU-501).
		n := c.group.Selected + 1
		if in.Up {
			n -= 2
		}
		if n >= 0 && n < len(c.group.Labels) {
			c.set(n)
		}
		return true
	}
	if key := pickerList.KeyStep(in.Up, in.Down); key != 0 {
		if m.walkArrows {
			m.focus.Select(a.formWindow(m).walk(at, key))
		} else {
			m.focus.Move(key)
		}
		return true
	}
	if in.Enter || in.Panels && c.kind == settingsCheck {
		// Focused Space toggles a checkbox (MENU-124).
		if in.Enter && m.accept >= 0 && c.kind != settingsPush {
			m.focus.Select(m.accept)
			c = m.controls[m.accept]
		}
		if c.commit != nil && !c.disabled {
			c.commit()
		}
		a.syncViewerLayout()
		return true
	}
	if in.Typed == "" || m.shortcut == nil {
		return false
	}
	for _, r := range in.Typed {
		if m.shortcut(r) {
			a.syncViewerLayout()
			break
		}
	}
	return true
}

// settingsPointer: a checkbox toggles and a radio row selects on the press
// (MENU-123, MENU-124); a push button latches and activates on a release
// inside it; a list selects on the press and while the pointer moves over it
// with the button down (MENU-120). A pointer moved over an enabled control
// gives it the focus (MENU-124, R2-ENGINE-5966).
func (a *App) settingsPointer(p settingsPage, m settingsForm, in appInput) {
	f := a.flow
	h := &f.settingsHold
	pt, inFrame := a.windowToNativeFrame(in.CursorX, in.CursorY)
	for _, c := range m.controls {
		if d := c.drop; d != nil && d.Open {
			owner := listOwner(d.listBox(f.menuFont), d.List)
			if h.bar.drive(&owner, pt, inFrame, in) != barNone || h.bar.active() {
				return
			}
			if wheeled(in) {
				d.List.Move(settingsPageList.WheelStep(in))
			}
			if in.PrimaryPressed {
				if !inFrame {
					d.Open = false
					return
				}
				d.press(f.menuFont, pt, dropdownActs{
					Choose: func(n int) {
						d.Open = false
						d.List.Select(n)
						if c.set != nil {
							c.set(n)
						}
					},
					Toggle: func() { d.Open = false }, Off: func() { d.Open = false },
				})
			}
			return
		}
	}
	if p.scroll != nil && h.barList == nil && !f.menuPress.Holds() {
		if owner, ok := p.scroll(a); ok && (h.bar.drive(&owner, pt, inFrame, in) != barNone || h.bar.active()) {
			return
		}
	}
	controls := m.controls
	window := a.formWindow(m)
	covered := false
	if p.room != nil {
		p.room.route(&window, controls, pt)
		covered = p.room.covers(pt) || p.room.view.BookView != nil && p.room.view.BookView.covers(pt)
	}
	moved := h.place.moved(in, pt)
	// A field keeps the focus until a press or Tab: a nudge of the pointer
	// neither loses letters nor ends a half typed number.
	at := m.focus.Selection()
	typing := at >= 0 && at < len(controls) && controls[at].draft != nil
	if moved && !typing && inFrame && !in.PrimaryPressed && !in.PrimaryReleased && !in.Viewer.PrimaryDown {
		if i, ok := window.at(pt, inFrame); ok {
			m.focus.Select(i)
		}
	}
	for i, c := range controls {
		if c.kind != settingsList || c.list == nil || covered && !h.bar.active() {
			continue
		}
		if inFrame && pt.In(c.area(c.rect)) && wheeled(in) {
			c.list.Move(settingsPageList.WheelStep(in))
			if c.picked != nil && m.walkArrows {
				c.picked()
			}
		}
		if h.barList != nil && h.barList != c.list || !h.bar.active() && !pt.In(c.area(c.rect)) {
			continue
		}
		owner := listOwner(c.box, c.list)
		if c.picked != nil && m.walkArrows {
			owner.Landed = func(int) { c.picked() }
		}
		request := h.bar.drive(&owner, pt, inFrame, in)
		if h.bar.active() {
			h.barList = c.list
		} else {
			h.barList = nil
		}
		if request != barNone {
			m.focus.Select(i)
			return
		}
		if h.bar.active() {
			return
		}
	}
	if h.barList != nil {
		h.bar.reset()
		h.barList = nil
	}
	held := h.row - 1
	if moved && !in.PrimaryPressed && in.Viewer.PrimaryDown && inFrame && !f.menuPress.Holds() {
		if held >= 0 && held < len(controls) && controls[held].kind != settingsRadio {
			if c := controls[held]; c.kind == settingsList && !c.openOnRelease && !covered {
				if n, ok := c.entryAt(pt); ok {
					c.list.Select(n)
					if c.picked != nil && m.walkArrows {
						c.picked()
					}
				}
			}
		} else if i, ok := window.at(pt, inFrame); ok && controls[i].kind == settingsRadio {
			// A button moved over a group selects its row, wherever the
			// press was (MENU-123, MENU-534).
			m.focus.Select(i)
			a.settingsRadioAt(controls[i], pt)
		}
	}
	if in.PrimaryPressed && !f.menuPress.Holds() {
		*h = settingsHold{bar: h.bar, place: h.place}
		if i, ok := window.at(pt, inFrame); ok {
			if typing && i != at && controls[at].draft.dirty() && !a.settleModEdits(true) {
				return
			}
			switch c := controls[i]; c.kind {
			case settingsTabs:
				m.focus.Select(i)
				if part, n := c.tabs.layout(c.rect, menuFit(f.menuFont)).hit(pt); part == popupTab {
					f.menuPress.press(window, in, i, true)
					h.entry = n
				}
			case settingsDropdown:
				m.focus.Select(i)
				window.ask(i)
				c.drop.Open = true
			case settingsField:
				m.focus.Select(i)
				a.placeSettingsCaret(c, pt)
			case settingsCell:
				m.focus.Select(i)
			case settingsCheck:
				m.focus.Select(i)
				window.ask(i)
				if c.commit != nil {
					c.commit()
				}
				a.syncViewerLayout()
				return
			case settingsRadio:
				m.focus.Select(i)
				h.row = i + 1
				a.settingsRadioAt(c, pt)
			case settingsSlider:
				h.row = i + 1
			case settingsPush:
				m.focus.Select(i)
				f.menuPress.press(window, in, i, true)
			case settingsList:
				if n, ok := c.entryAt(pt); ok {
					if c.openOnRelease {
						f.menuPress.press(window, in, i, true)
						h.entry = n
					} else {
						h.row = i + 1
					}
					c.list.Select(n)
					m.focus.Select(i)
					if c.picked != nil {
						c.picked()
						if in.PrimaryDouble && m.walkArrows && c.commit != nil {
							c.commit()
							return
						}
					}
				}
			}
		}
	}
	if held := h.row - 1; held >= 0 && held < len(controls) && controls[held].kind == settingsSlider {
		c := controls[held]
		was, dragged := h.slider.active(), h.slider.drag
		if pos, set := h.slider.step(a.settingsSlider(c, held), pt, inFrame, in); set {
			h.value = c.set(pos)
			if c.submit != nil && !h.slider.active() {
				c.submit(h.value)
			}
		}
		if was && !h.slider.active() {
			h.row = 0
			if c.submit != nil {
				c.submit(h.value)
			}
			if c.focusing && inFrame {
				m.focus.Select(held)
				if c.released != nil && dragged {
					c.released()
				}
			}
		}
	}
	if !in.PrimaryReleased {
		return
	}
	h.row = 0
	i, ok := window.at(pt, inFrame)
	live := false
	if inFrame && ok {
		c := controls[i]
		switch {
		case c.kind == settingsPush:
			live = true
		case c.openOnRelease:
			n, hit := c.entryAt(pt)
			live = hit && n == h.entry && n == c.list.Selection()
		case c.kind == settingsTabs:
			part, n := c.tabs.layout(c.rect, menuFit(f.menuFont)).hit(pt)
			live = part == popupTab && n == h.entry
		}
	}
	at, activated := f.menuPress.Release(i, live)
	if !activated {
		return
	}
	m.focus.Select(at)
	if c := controls[at]; c.kind == settingsTabs {
		c.set(h.entry)
		return
	}
	if c := controls[at]; c.activate != nil {
		c.activate(pt)
		return
	}
	if c := controls[at]; c.commit != nil {
		c.commit()
	}
	a.syncViewerLayout()
}

// settingsWindow is a settings page's controls in the order Tab walks them: a
// caption and a hidden row take no focus. A slider has no click (MENU-149,
// R2-ENGINE-5963). A group clicks when its row changes.
func (a *App) settingsWindow(p settingsPage) windowSpec {
	return a.formWindow(p.layout(a))
}

func (a *App) formWindow(m settingsForm) windowSpec {
	s := windowSpec{Sound: a.controlClick}
	for i, c := range m.controls {
		row := controlSpec{ID: i, Double: c.small, Disabled: c.kind < settingsCheck || c.disabled, Field: c.kind == settingsList && !c.openOnRelease || c.kind == settingsField}
		if !row.Disabled {
			row.Rect = c.area(c.hit())
		}
		s.Controls = append(s.Controls, row)
	}
	return s
}

// settingsRadioAt selects the radio row under p, if it changes.
func (a *App) settingsRadioAt(c settingsControl, p image.Point) {
	n, ok := c.group.RowAt(p)
	if !ok || n == c.group.Selected {
		return
	}
	a.controlClick(n)
	c.set(n)
}

func (a *App) settingsEdit(c settingsControl, focused bool) (editField, string) {
	font := a.flow.menuFont
	state := c.field
	label := a.flow.menuDisplayText(state.Text)
	start, end := state.Selection()
	width := func(n int) int { return font.Advance(label[:min(max(n, 0), len(label))]) }
	caret := width(state.Caret)
	e := editField{Rect: c.rect, TextH: font.Height(), Phase: true, Focus: focused}
	origin := e.TextOrigin()
	shift := max(0, caret+2-(c.rect.Dx()-2*editTextX))
	origin.X -= shift
	e.Look = &editLook{At: &origin}
	e.Caret, e.SelFrom, e.SelTo = caret-shift, width(start)-shift, width(end)-shift
	return e, label
}

func (a *App) placeSettingsCaret(c settingsControl, pt image.Point) {
	font := a.flow.menuFont
	if font == nil {
		return
	}
	e, label := a.settingsEdit(c, true)
	x := pt.X - e.TextOrigin().X
	n := 0
	for n < len(label) && font.Advance(label[:n+1]) <= x {
		n++
	}
	c.field.MoveTo(n, false)
}
