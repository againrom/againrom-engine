package ui

import (
	"image"
	"image/color"
	"math"

	"againrom/pkg/render/text"
)

// The help panel is the Pause panel's class with the install's help text in
// place of the pause line (MENU-052): rectangle 576x384 snapped to 488x360 and
// centred, one OK button, no title, and a body in font 1 that scrolls when the
// wrapped text is taller than the body (TEXT-088). It opens on F1 over the map
// and closes like any notice (MENU-051, MENU-053).
const (
	helpBoxX, helpBoxY = 76, 60
	helpBoxW, helpBoxH = 488, 360

	// The body control's rectangle (40,56)-(448,272); its height is rebuilt
	// from the font as whole rows of height plus 4, plus 2.
	helpBodyX, helpBodyY = 40, 56
	helpBodyW, helpBodyH = 408, 216
	helpRowExtra         = 4
	helpHeightExtra      = 2

	// A scroll bar 24 wide narrows the text by 0x1a (MENU-052); it spans
	// (422,56)-(446,267), the text control's right edge less 2 (MENU-079).
	helpBarW      = 24
	helpBarNarrow = 0x1a

	// The OK button is 96x24 at (196,300), panel-local (MENU-079).
	helpButtonX, helpButtonY = 196, 300
	helpButtonW, helpButtonH = 96, 24

	// Page Down steps visible-1 lines (MENU-078).
	helpPageDownLess = 1
)

// helpInk is grey ramp entry 15, 15 steps of 14 per channel (MENU-079). The
// shadow at +1,+1 is the font ramp's 8 per channel, the dialogue shadow.
var helpInk = color.RGBA{210, 210, 210, 255}

// helpGeometry is the wrapped text and the body it is shown in.
type helpGeometry struct {
	font    *text.Font
	body    image.Rectangle // panel-relative, the text control's rectangle
	text    image.Rectangle // panel-relative, narrowed beside a scroll bar
	bar     image.Rectangle // panel-relative, empty without a scroll bar
	lines   int
	visible int
}

// helpState is one open help panel.
type helpState struct {
	body   string
	scroll int
	geo    helpGeometry

	// cur is the control's current line: -1 until the first set-position,
	// then equal to scroll (MENU-078).
	cur int
	// okFocus is true while the OK button holds focus; the text control holds
	// it on opening.
	okFocus bool

	// bar is the scroll bar's held gesture; hot its endcap states.
	bar               scrollBarInput
	topHot, bottomHot bool
}

type helpScrollArt struct{ frames []*image.RGBA }

// helpGeometryOf wraps s at the body width, adds the scroll bar and rewraps at
// the narrower width when the lines are taller than the body (TEXT-088).
func helpGeometryOf(f *text.Font, s string) helpGeometry {
	g := helpGeometry{font: f}
	if f == nil || f.Height() <= 0 {
		return g
	}
	h := f.Height()
	bodyH := textControlHeight(helpBodyH, h)
	pitch := h + noticePitch
	g.visible = bodyH / pitch
	g.body = image.Rect(helpBodyX, helpBodyY, helpBodyX+helpBodyW, helpBodyY+bodyH)
	g.text = g.body
	n := len(dialogueFlow(f, s, g.body.Dx()))
	if n*pitch > bodyH {
		g.text, g.bar = textBesideScrollBar(g.body)
		n = len(dialogueFlow(f, s, g.text.Dx()))
	}
	g.lines = n
	return g
}

func textControlHeight(height, fontHeight int) int {
	row := fontHeight + helpRowExtra
	return height/row*row + helpHeightExtra
}

func textBesideScrollBar(body image.Rectangle) (image.Rectangle, image.Rectangle) {
	body.Max.X -= helpBarNarrow
	return body, image.Rect(body.Max.X, body.Min.Y, body.Max.X+helpBarW, body.Max.Y)
}

func (g helpGeometry) maxScroll() int { return max(g.lines-g.visible, 0) }

// OpenHelp opens the help panel over the map and reports whether it opened.
// An empty text, a viewer with no font and a viewer already showing a notice
// open nothing.
func (v *Viewer) OpenHelp(body string) bool {
	if body == "" || v.font == nil || v.NoticeOpen() {
		return false
	}
	v.SetNotice(body, NoticeDialogue)
	v.help = &helpState{body: body, cur: -1, geo: helpGeometryOf(v.font, body)}
	return true
}

// HelpOpen reports whether the help panel is the open notice.
func (v *Viewer) HelpOpen() bool {
	return v.help != nil && v.noticeKind.row().dialogue && v.NoticeOpen()
}

// HelpPanel is the layout the open help panel is drawn with and its body, for a
// witness that composes the panel itself because the map screen draws straight
// onto the display.
func (v *Viewer) HelpPanel() (Dialog, string, bool) {
	if !v.HelpOpen() {
		return Dialog{}, "", false
	}
	return v.noticeLayout(), v.help.body, true
}

// HelpScroll is the index of the first visible line and the largest index.
func (v *Viewer) HelpScroll() (first, last int) {
	if !v.HelpOpen() {
		return 0, 0
	}
	return v.help.scroll, v.help.geo.maxScroll()
}

// HelpLines is the number of wrapped lines and how many the body shows.
func (v *Viewer) HelpLines() (lines, visible int) {
	if !v.HelpOpen() {
		return 0, 0
	}
	return v.help.geo.lines, v.help.geo.visible
}

func (v *Viewer) helpGeo() helpGeometry {
	if v.help.geo.font != v.font {
		v.help.geo = helpGeometryOf(v.font, v.help.body)
	}
	return v.help.geo
}

func (v *Viewer) setHelpScrollArt(frames []*image.RGBA) {
	v.helpScroll = frames
	if v.help != nil {
		v.noticeHUD.pic = nil
	}
}

// helpApply resolves the dialogue layout for the help panel.
func (v *Viewer) helpApply(l Dialog) Dialog {
	g := v.helpGeo()
	l.Box = image.Rect(helpBoxX, helpBoxY, helpBoxX+helpBoxW, helpBoxY+helpBoxH)
	l.Text, l.Scrollbar = g.text, g.bar
	l.Portrait, l.TextBesidePortrait = image.Rectangle{}, image.Rectangle{}
	l.Button = image.Rect(helpButtonX, helpButtonY, helpButtonX+helpButtonW, helpButtonY+helpButtonH)
	l.Ink = helpInk
	return v.applyTextScroll(l)
}

func (v *Viewer) applyTextScroll(l Dialog) Dialog {
	l.ScrollbarTopHot, l.ScrollbarBottomHot = v.help.topHot, v.help.bottomHot
	l.FirstLine = min(v.help.scroll, v.help.geo.maxScroll())
	if len(v.helpScroll) > 0 {
		art := DialogFrame{}
		if l.Frame != nil {
			art = *l.Frame
		}
		art.helpScroll = v.helpScroll
		l.Frame = &art
	}
	return l
}

// helpSetPos is the control's set-position routine: it clamps to 0..lines
// minus visible and stores the result as both the top line and the current
// line (MENU-078).
func (v *Viewer) helpSetPos(p int) {
	if v.help == nil {
		return
	}
	p = min(max(p, 0), v.helpGeo().maxScroll())
	v.help.cur = p
	if p == v.help.scroll {
		return
	}
	v.help.scroll = p
	v.noticeSerial++
	v.noticeHUD.pic = nil
}

// helpScrollBy moves the first visible line by n, clamped to the body's range.
// The mouse routes use it.
func (v *Viewer) helpScrollBy(n int) {
	if v.help == nil || n == 0 {
		return
	}
	v.helpSetPos(v.help.scroll + n)
}

// helpKeys answers Up, Down, Page Up and Page Down. They act only while the
// text control holds focus; Up from the OK button moves focus to the text and
// scrolls nothing (MENU-078). The first Up does nothing and the first Down only
// resyncs the current line (-1) to the top.
func (v *Viewer) helpKeys(up, down, pageUp, pageDown bool) {
	h := v.help
	if h == nil {
		return
	}
	if h.okFocus {
		v.helpTab(up)
		return
	}
	v.helpStep(up, down, pageUp, pageDown)
}

// helpStep moves the text control's line cursor or window by one key's step.
func (v *Viewer) helpStep(up, down, pageUp, pageDown bool) {
	h := v.help
	g := v.helpGeo()
	switch {
	case pageUp:
		if h.cur == h.scroll {
			v.helpSetPos(h.scroll - helpText.PageUp(g.visible))
		} else {
			v.helpSetPos(h.scroll)
		}
	case pageDown:
		v.helpSetPos(h.scroll + helpText.PageDown(g.visible))
	case up:
		if h.cur > 0 {
			v.helpSetPos(h.cur + helpText.KeyStep(true, false))
		}
	case down:
		v.helpSetPos(h.cur + helpText.KeyStep(false, true))
	}
}

// helpTab moves focus between the two tab stops, the text control and the OK
// button (MENU-078).
func (v *Viewer) helpTab(tab bool) {
	if tab && v.help != nil {
		v.help.okFocus = !v.help.okFocus
		v.noticeHUD.pic = nil
	}
}

// helpBarParts is the up endcap, down endcap, track and thumb of the bar.
func helpBarParts(bar image.Rectangle, first, total, visible int) (up, down, track, thumb image.Rectangle) {
	b := lineBar(bar, first, total, visible)
	up, down = b.top(), b.bottom()
	return up, down, image.Rect(bar.Min.X, up.Max.Y, bar.Max.X, down.Min.Y), b.Thumb()
}

// helpOwner is the text control's owner value: its bar's requests run the
// same routines as its keys, and a set position its set-position routine
// (MENU-078).
func (v *Viewer) helpOwner(bar vScrollBar) scrollOwner {
	return scrollOwner{Bar: bar, Set: v.helpSetPos, Keys: v.helpStep}
}

// helpPanelPoint maps a window position to the open help panel's own pixels.
func (v *Viewer) helpPanelPoint(x, y int) (image.Point, bool) {
	_, at, scale, ok := v.noticePresent()
	if !ok {
		return image.Point{}, false
	}
	fx, fy := v.windowToFrame(x, y)
	return image.Pt(int(math.Floor(float64(fx-at.X)/scale)), int(math.Floor(float64(fy-at.Y)/scale))), true
}

// helpPointer drives the open help panel's scroll bar and wheel for one tick
// through the shared bar input. It reports whether the tick's press landed
// on the bar or on the text beside it.
func (v *Viewer) helpPointer(in appInput) bool {
	h := v.help
	if h == nil || !v.NoticeOpen() {
		return false
	}
	g := v.helpGeo()
	if step := helpText.WheelStep(in); step != 0 {
		v.helpScrollBy(step)
	}
	l := v.noticeLayout()
	p, ok := v.helpPanelPoint(in.CursorX, in.CursorY)
	bar := lineBar(l.Scrollbar, h.scroll, g.lines, g.visible)
	if hot := bar.withPointer(p, ok && !l.Scrollbar.Empty()); hot.TopHot != h.topHot || hot.BottomHot != h.bottomHot {
		h.topHot, h.bottomHot = hot.TopHot, hot.BottomHot
		v.noticeSerial++
		v.noticeHUD.pic = nil
	}
	if l.Scrollbar.Empty() {
		h.bar.reset()
		return false
	}
	owner := v.helpOwner(bar)
	h.bar.drive(&owner, p, ok, in)
	up, down, onText := h.bar.holdText(l.Text, p, ok, in)
	if up || down {
		v.helpStep(up, down, false, false)
	}
	return in.PrimaryPressed && (h.bar.active() || onText)
}

var (
	helpBarTrackInk = color.RGBA{7, 12, 9, 255}
	helpBarKnobInk  = color.RGBA{24, 41, 36, 255}
)
