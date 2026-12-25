package ui

import (
	"image"

	"againrom/pkg/render/text"
)

type TipPanelArt struct {
	Frame         *DialogFrame
	GemOff, GemOn image.Image
}

type TipControlKind uint8

const (
	TipControlNone TipControlKind = iota
	TipControlClose
	TipControlToggle
)

type TipPanelView struct {
	Rect     image.Rectangle
	Revision uint64
	Text     string
	ToggleOn bool
	// Open shows the panel with no text.
	Open                     bool
	CloseLabel, ToggleLabel  string
	Art                      *TipPanelArt
	Font                     *text.Font
	Pointer                  image.Point
	PointerOK                bool
	CloseHover, ClosePressed bool
	// TextInset (left, top, right, bottom) places the text inside Rect; zero
	// is the list child's own inset (MENU-137).
	TextInset [4]int
	// SpaceToggles is the room rule of the same name (TipRooms).
	SpaceToggles bool
	// TextPasses is the row rule of the same name (TipRow).
	TextPasses bool
	// Owner is the tip table row the popup was built from.
	Owner TipOwner
	// Positioned lines replace the text and controls. A pointer keeps views comparable.
	list *[]dialogLine
}

// textRect is where the view's text draws and its fit is tested.
func (v TipPanelView) textRect() image.Rectangle {
	if v.TextInset == [4]int{} {
		return TipPanelTextRect(v.Rect)
	}
	in := v.TextInset
	return image.Rect(v.Rect.Min.X+in[0], v.Rect.Min.Y+in[1], v.Rect.Max.X-in[2], v.Rect.Max.Y-in[3])
}

// controls reports whether the panel's Close and toggle controls stand: a
// view built from text has them, a view built from positioned lines has none.
func (v TipPanelView) controls() bool { return v.list == nil }

// content is the panel's one content builder: the positioned lines it draws,
// each clipped to body for a view built from lines, or its text wrapped to
// the text rectangle.
func (v TipPanelView) content(body image.Rectangle) []dialogLine {
	if v.controls() {
		r := v.textRect()
		return tipTextDialogLines(v.Font, tipTextLines(v.Font, v.Text, r.Dx()), r)
	}
	lines := make([]dialogLine, 0, len(*v.list))
	for _, ln := range *v.list {
		clip := body
		if !ln.Clip.Empty() {
			if clip = ln.Clip.Intersect(body); clip.Empty() {
				continue
			}
		}
		ln.Clip, ln.Dim = clip, ln.Dim.Intersect(body)
		lines = append(lines, ln)
	}
	return lines
}

func (v TipPanelView) Showing() bool {
	return v.Font != nil && !v.Rect.Empty() && (v.list != nil || v.Art != nil && (v.Open || v.Text != ""))
}

func (v TipPanelView) Covers(p image.Point) bool { return v.Showing() && p.In(v.Rect) }

const (
	tipPanelInset      = 20
	tipPanelButtonRowH = 18
	tipPanelGemSize    = 16
	tipPanelChromeH    = 61
)

// TipPanelTextRect is where the text is drawn and its fit is tested: the
// list child itself (MENU-137).
func TipPanelTextRect(r image.Rectangle) image.Rectangle { return TipPanelListRect(r) }

// tipPanelLayout is a panel's two controls, placed from its rectangle r.
func tipPanelLayout(r image.Rectangle) controlLayout {
	return controlLayout{
		{id: int(TipControlClose), rect: image.Rect(r.Max.X-120, r.Max.Y-40, r.Max.X-40, r.Max.Y-22)},
		{id: int(TipControlToggle), rect: image.Rect(r.Min.X+40, r.Max.Y-40, r.Max.X-124, r.Max.Y-24)},
	}
}

func TipPanelCloseRect(r image.Rectangle) image.Rectangle {
	return tipPanelLayout(r).rect(int(TipControlClose))
}

func TipPanelToggleRect(r image.Rectangle) image.Rectangle {
	return tipPanelLayout(r).rect(int(TipControlToggle))
}

func TipPanelControlAt(v TipPanelView, p image.Point) (TipControlKind, bool) {
	if !v.controls() || !v.Covers(p) {
		return TipControlNone, false
	}
	l := tipPanelLayout(v.Rect)
	if l.holds(int(TipControlClose), p) {
		return TipControlClose, true
	}
	if l.holds(int(TipControlToggle), p) {
		return TipControlToggle, true
	}
	return TipControlNone, true
}

// TipPanelListRect is the popup's list child, (0x14,0x18)-(W-0x1c,H-0x24)
// of the panel (MENU-137).
func TipPanelListRect(r image.Rectangle) image.Rectangle {
	return image.Rectangle{Min: image.Pt(r.Min.X+20, r.Min.Y+24), Max: image.Pt(r.Max.X-28, r.Max.Y-36)}
}

func TipPanelEventAt(v TipPanelView, p image.Point, down bool) (TipControlKind, bool) {
	if !v.controls() || !v.Covers(p) {
		return TipControlNone, false
	}
	l := tipPanelLayout(v.Rect)
	// Close is the painted button on top of the list child: its top rows lie
	// inside the list's rectangle and still take the click.
	if l.holds(int(TipControlClose), p) {
		return TipControlClose, true
	}
	if !down && !v.TextPasses && p.In(v.textRect()) {
		return TipControlNone, true
	}
	if l.holds(int(TipControlToggle), p) {
		return TipControlToggle, down
	}
	return TipControlNone, false
}

func TipPanelFits(v TipPanelView) bool {
	return !v.Showing() || tipTextFitsRect(v.Font, v.Text, v.textRect())
}

func tipPanelTextFits(font *text.Font, s string, r image.Rectangle) bool {
	return tipTextFitsRect(font, s, TipPanelTextRect(r))
}

// tipTextFitsRect reports whether s wrapped to text's width draws whole in
// text.
func tipTextFitsRect(font *text.Font, s string, text image.Rectangle) bool {
	if text.Dx() <= 0 {
		return false
	}
	return tipLinesFitRect(font, tipTextLines(font, s, text.Dx()), text)
}

func tipLinesFitRect(font *text.Font, lines []dialogueLine, text image.Rectangle) bool {
	if font == nil || font.Height()+2 <= 0 {
		return false
	}
	if len(lines) == 0 {
		return true
	}
	return text.Min.Y+(len(lines)-1)*(font.Height()+2)+font.Height()+1 <= text.Max.Y
}

func TipPanelFitHeight(font *text.Font, s string, width int) int {
	if font == nil || s == "" {
		return 104
	}
	if width <= 48 {
		return 456
	}
	lines := tipTextLines(font, s, width-48)
	h := tipPanelChromeH + font.Height()
	if len(lines) > 0 {
		h += (len(lines) - 1) * (font.Height() + 2)
	}
	return min(456, max(104, tipFrameHeight(h)))
}

// The two corners and shadow take 72 pixels. Each tile row adds 32.
func tipFrameHeight(h int) int {
	return 72 + ((max(0, h-72)+31)/32)*32
}

func TipPanelShrinkRect(bounds image.Rectangle, font *text.Font, s string) image.Rectangle {
	if font == nil || s == "" {
		return bounds
	}
	h := TipPanelFitHeight(font, s, bounds.Dx())
	return image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Min.Y+h)
}

func ComposeTipPanel(dst *image.RGBA, v TipPanelView) {
	if dst == nil || !v.Showing() {
		return
	}
	frame := frameSpec{Kind: frameTip, Rect: v.Rect}
	if v.Art != nil {
		frame.Art = v.Art.Frame
	}
	if !v.controls() && !frame.Art.valid() {
		look := AuthoredDialogueLayout()
		frame = panelFrame(frame.body(), look.Fill, look.Border)
	}
	drawFrame(dst, frame)
	drawDialogLines(dst, v.Font, v.content(frame.body()))
	if !v.controls() {
		return
	}
	closeLabel := v.CloseLabel
	if closeLabel == "" {
		closeLabel = AuthoredTipClose
	}
	raise := 0
	if len(v.Font.Glyphs) != 0 {
		raise = v.Font.Glyphs[0].Width / 2
	}
	drawPushButton(dst, v.Font, pushButton{Rect: TipPanelCloseRect(v.Rect), Label: closeLabel, Literal: true, LabelRaise: raise, Ramp: pushButtonDialogue, Hover: v.CloseHover, Inside: v.CloseHover, Pressed: v.ClosePressed})
	toggleLabel := v.ToggleLabel
	if toggleLabel == "" {
		toggleLabel = AuthoredTipShowNext
	}
	r := TipPanelToggleRect(v.Rect)
	pic := v.Art.GemOff
	if v.ToggleOn {
		pic = v.Art.GemOn
	}
	drawChoiceGroup(dst, nil, choiceGroup{Kind: choiceTipCheck, Rect: r, Labels: []string{toggleLabel}, Off: pic, On: pic})
	ink := dialogueButtonInk
	if v.PointerOK && v.Pointer.In(r) {
		ink = pushButtonHoverInk
	}
	clip := image.Rect(r.Min.X+22, r.Min.Y, r.Max.X, r.Max.Y).Intersect(dst.Bounds())
	v.Font.Draw(dst.SubImage(clip).(*image.RGBA), toggleLabel, r.Min.X+22, r.Min.Y+3, ink)
}

// tileBlitOver repeats the srcRect window of src inside target, source-over.
func tileBlitOver(dst *image.RGBA, target image.Rectangle, src image.Image, srcRect image.Rectangle) {
	sw, sh := srcRect.Dx(), srcRect.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}
	for y := target.Min.Y; y < target.Max.Y; y += sh {
		for x := target.Min.X; x < target.Max.X; x += sw {
			tile := image.Rect(x, y, x+sw, y+sh).Intersect(target)
			if tile.Empty() {
				continue
			}
			drawPicture(dst, src, tile.Min.Sub(srcRect.Min).Add(src.Bounds().Min), tile, pictureOver)
		}
	}
}
