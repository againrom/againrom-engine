package ui

import (
	"image"
	"slices"

	"againrom/pkg/render/frame"
)

// settingsPage is one in-game menu settings page as data: its frame, the
// width its title centres over, the title, where each menu row's control
// stands, what a row has beside a push button and the controls outside the
// focus order. One picture and one step serve each page; a page with no frame
// is not wired.
type settingsPage struct {
	dialog    dialogGeometry
	titleSpan int
	title     string
	rect      func(action gameMenuAction) image.Rectangle
	control   func(a *App, row gameMenuRow, c *settingsControl)
	extras    func(a *App) []settingsControl
	// scroll is the bar over rows the page hides, false when it shows all.
	scroll func(a *App) (scrollOwner, bool)
	// notice is where the page's message wraps, two lines at most.
	notice image.Rectangle
	// enterOK: Enter presses OK unless a push button has the focus.
	enterOK bool
}

// at is a menu row's control: a push button with the row's words at the row's
// place, changed by the page where the row is something else.
func (p settingsPage) at(a *App, row gameMenuRow) settingsControl {
	c := settingsControl{kind: settingsPush, rect: p.rect(row.Action), label: row.Label, literal: row.Literal, disabled: !row.Enabled}
	p.control(a, row, &c)
	return c
}

type settingsKind uint8

const (
	settingsHidden settingsKind = iota
	settingsCaption
	settingsText
	// settingsBar is a framed bar; labelAt moves its label from the left end.
	settingsBar
	settingsCheck
	settingsRadio
	settingsSlider
	settingsPush
	settingsList
)

// settingsBarInset is a settingsBar label's offset from the bar's left edge.
const settingsBarInset = 10

// settingsControl is one control; its kind picks how it draws, what a press
// does and which keys it takes.
type settingsControl struct {
	kind    settingsKind
	rect    image.Rectangle
	label   string
	hint    string
	literal bool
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
	// picked runs after a press selects a list row.
	picked func()
	// activate replaces choosing the row when a push button activates.
	activate func(p image.Point)
}

// settingsHold is the control a held button began on, its row plus one,
// with a slider's gesture and the position it shows.
type settingsHold struct {
	row    int
	value  int
	slider sliderInput
	bar    scrollBarInput
	place  pointerPlace
}

func (c settingsControl) hit() image.Rectangle {
	if c.kind == settingsSlider {
		return c.slider.Rect
	}
	return c.rect
}

// settingsPage is the open settings page, when its controls are wired.
func (f *flow) settingsPage() (settingsPage, bool) {
	if s := f.menuPageRow().settings; s != nil {
		p := s(f)
		return p, !p.dialog.Empty()
	}
	return settingsPage{}, false
}

func (a *App) settingsPicture(p settingsPage) *image.RGBA {
	f := a.flow
	g := p.dialog
	dst := image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))
	drawDialog(dst, f.menuFont, Dialog{Box: dst.Bounds(), Frames: []dialogFrame{f.menuPlacement().frame(g.frame(f.menuArt))}})
	font := f.menuFont
	title := gameMenuLabelText(p.title)
	font.Draw(dst, title, g.Min.X+(p.titleSpan-font.Advance(title))/2, g.Min.Y+20, gameMenuText)
	pointer, pointerOK := a.pointerFrame()
	for i, row := range f.menuRows() {
		a.drawSettingsControl(dst, p.at(a, row), i, i == f.menuList.Selection(), pointer, pointerOK)
	}
	if p.extras != nil {
		for _, c := range p.extras(a) {
			a.drawSettingsControl(dst, c, -1, false, pointer, pointerOK)
		}
	}
	if p.scroll != nil {
		if owner, ok := p.scroll(a); ok {
			drawVScrollBar(dst, a.media.scroll, owner.Bar.withPointer(pointer, pointerOK))
		}
	}
	if !p.notice.Empty() {
		for i, line := range noticeFlowLines(font, f.msg, p.notice.Dx()) {
			if i == 2 {
				break
			}
			font.Draw(dst, string(line), p.notice.Min.X, p.notice.Min.Y+i*(font.Height()+1), gameMenuText)
		}
	}
	return dst
}

func (a *App) drawSettingsControl(dst *image.RGBA, c settingsControl, row int, focused bool, pointer image.Point, pointerOK bool) {
	f := a.flow
	font := f.menuFont
	r := c.rect
	since := markCapture()
	switch c.kind {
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
		drawPushButton(dst, font, pushButton{Rect: r, Label: c.label, Literal: c.literal, Hover: inside, Inside: inside, Focus: focused,
			Pressed: row >= 0 && f.menuPress.Pressed(row), Disabled: c.disabled})
	case settingsList:
		font.Draw(dst, gameMenuLabelText(c.label), c.labelAt.X, c.labelAt.Y, loadSelectedText)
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
	if f.menuList == nil {
		return false
	}
	if in.Unfocused {
		f.settingsHold = settingsHold{}
		return false
	}
	if a.settingsKey(p, in) {
		if in.PrimaryReleased {
			// A key in the release's tick takes the tick and drops the latch.
			f.menuPress.Clear()
			f.settingsHold.row = 0
		}
		return f.takeMenuExit()
	}
	a.settingsPointer(p, in)
	return f.takeMenuExit()
}

func (a *App) settingsKey(p settingsPage, in appInput) bool {
	f := a.flow
	rows := f.menuRows()
	at := f.menuList.Selection()
	if at < 0 || at >= len(rows) {
		return false
	}
	c := p.at(a, rows[at])
	if (in.Left || in.Right) && c.adjust != nil {
		delta := -1
		if in.Right {
			delta = 1
		}
		c.adjust(delta)
		return true
	}
	if by := windowWalk(in); by != 0 {
		f.menuList.Select(a.settingsWindow(p).walk(at, by))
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
		f.menuList.Move(key)
		return true
	}
	if in.Enter || in.Panels && c.kind == settingsCheck {
		// Focused Space toggles a checkbox (MENU-124).
		if ok := slices.IndexFunc(rows, func(r gameMenuRow) bool { return r.Action == gameMenuPageReturn }); in.Enter && p.enterOK && c.kind != settingsPush && ok >= 0 {
			f.menuList.Select(ok)
		}
		a.chooseGameMenu()
		a.syncViewerLayout()
		return true
	}
	if in.Typed == "" {
		return false
	}
	for _, r := range in.Typed {
		if f.chooseGameMenuAccelerator(r, a.beforeGameMenuAction) {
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
func (a *App) settingsPointer(p settingsPage, in appInput) {
	f := a.flow
	h := &f.settingsHold
	pt, inFrame := a.windowToNativeFrame(in.CursorX, in.CursorY)
	if p.scroll != nil && !f.menuPress.Holds() {
		if owner, ok := p.scroll(a); ok && (h.bar.drive(&owner, pt, inFrame, in) != barNone || h.bar.active()) {
			return
		}
	}
	rows := f.menuRows()
	controls := make([]settingsControl, len(rows))
	for i, row := range rows {
		controls[i] = p.at(a, row)
	}
	moved := h.place.moved(in, pt)
	if moved && inFrame && !in.PrimaryPressed && !in.PrimaryReleased && !in.Viewer.PrimaryDown {
		if i, ok := settingsControlAt(controls, pt); ok {
			f.menuList.Select(i)
		}
	}
	for i, c := range controls {
		if c.kind != settingsList || c.list == nil {
			continue
		}
		if inFrame && pt.In(c.rect) && wheeled(in) {
			c.list.Move(settingsPageList.WheelStep(in))
		}
		owner := listOwner(c.box, c.list)
		if h.bar.drive(&owner, pt, inFrame, in) != barNone {
			f.menuList.Select(i)
			return
		}
		if h.bar.active() {
			return
		}
	}
	held := h.row - 1
	if moved && !in.PrimaryPressed && in.Viewer.PrimaryDown && inFrame && !f.menuPress.Holds() {
		if held >= 0 && held < len(controls) && controls[held].kind != settingsRadio {
			if c := controls[held]; c.kind == settingsList {
				if n, ok := c.box.EntryAt(c.list, pt); ok {
					c.list.Select(n)
				}
			}
		} else if i, ok := settingsControlAt(controls, pt); ok && controls[i].kind == settingsRadio {
			// A button moved over a group selects its row, wherever the
			// press was (MENU-123, MENU-534).
			f.menuList.Select(i)
			a.settingsRadioAt(controls[i], pt)
		}
	}
	if in.PrimaryPressed && !f.menuPress.Holds() {
		*h = settingsHold{bar: h.bar, place: h.place}
		window := a.settingsWindow(p)
		if i, ok := settingsControlAt(controls, pt); ok && inFrame {
			switch c := controls[i]; c.kind {
			case settingsCheck:
				f.menuList.Select(i)
				window.ask(i)
				a.chooseGameMenu()
				a.syncViewerLayout()
				return
			case settingsRadio:
				f.menuList.Select(i)
				h.row = i + 1
				a.settingsRadioAt(c, pt)
			case settingsSlider:
				h.row = i + 1
				if f.pages.menu.SliderClicks {
					window.ask(i)
				}
			case settingsPush:
				f.menuList.Select(i)
				f.menuPress.press(window, in, i, true)
			case settingsList:
				if n, ok := c.box.EntryAt(c.list, pt); ok {
					h.row = i + 1
					c.list.Select(n)
					f.menuList.Select(i)
					if c.picked != nil {
						c.picked()
					}
				}
			}
		}
	}
	if held := h.row - 1; held >= 0 && held < len(controls) && controls[held].kind == settingsSlider {
		c := controls[held]
		was, sounds := h.slider.active(), h.slider.drag || f.pages.menu.SliderClicks
		if pos, set := h.slider.step(a.settingsSlider(c, held), pt, inFrame, in); set {
			h.value = c.set(pos)
		}
		if was && !h.slider.active() {
			h.row = 0
			if c.focusing && inFrame {
				f.menuList.Select(held)
				if c.released != nil && sounds {
					c.released()
				}
			}
		}
	}
	if !in.PrimaryReleased {
		return
	}
	h.row = 0
	i, ok := settingsControlAt(controls, pt)
	at, activated := f.menuPress.Release(i, inFrame && ok && controls[i].kind == settingsPush)
	if !activated {
		return
	}
	f.menuList.Select(at)
	if c := controls[at]; c.activate != nil {
		c.activate(pt)
		return
	}
	a.chooseGameMenu()
	a.syncViewerLayout()
}

// settingsWindow is a settings page's controls in the order Tab walks them: a
// caption and a hidden row take no focus. A slider clicks at its press where
// GameMenuProfile.SliderClicks says so. A group clicks when its row changes.
func (a *App) settingsWindow(p settingsPage) windowSpec {
	s := windowSpec{Sound: a.controlClick}
	for i, row := range a.flow.menuRows() {
		c := p.at(a, row)
		s.Controls = append(s.Controls, controlSpec{ID: i, Field: c.kind == settingsList, Disabled: c.kind < settingsCheck || c.disabled})
	}
	return s
}

// settingsControlAt is the first enabled control a press at p reaches.
func settingsControlAt(controls []settingsControl, p image.Point) (int, bool) {
	rows := make(controlLayout, 0, len(controls))
	for i, c := range controls {
		if c.kind >= settingsCheck {
			rows = append(rows, controlRow{id: i, rect: c.hit(), Disabled: c.disabled})
		}
	}
	if r, ok := rows.hit(p); ok {
		return r.id, true
	}
	return -1, false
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
