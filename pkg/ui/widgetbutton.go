package ui

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"againrom/pkg/render/backdrop"
	"againrom/pkg/render/latch"
	"againrom/pkg/render/text"
)

// widgetKind names a shared widget builder.
type widgetKind uint8

const (
	widgetPushButton widgetKind = iota + 1
	widgetVScrollBar
	widgetListBox
	widgetSlider
	widgetRadio
	widgetCheck
	widgetEdit
	widgetHoverBox
	widgetFrame
	widgetDropdown
	widgetTip
)

// widgetCall is one call of a shared builder: its kind, rectangle and state.
type widgetCall struct {
	kind  widgetKind
	rect  image.Rectangle
	state any
}

// widgetRecord, when set, receives every shared builder call. Only tests set
// it, to prove a screen draws through the shared builders.
var widgetRecord func(widgetCall)

func recordWidget(kind widgetKind, r image.Rectangle, state any) {
	if widgetRecord != nil {
		widgetRecord(widgetCall{kind: kind, rect: r, state: state})
	}
}

// pushButtonRamp is the painter's colour argument (MENU-115). Zero is the
// menu ramp: grey at rest, gold while the enabled button is hovered or
// focused. Nonzero is the dialogue pager's: gold at rest, brown on hover.
type pushButtonRamp uint8

const (
	pushButtonMenu pushButtonRamp = iota
	pushButtonDialogue
)

var (
	pushButtonIdleInk  = color.RGBA{210, 210, 210, 255}
	pushButtonHoverInk = color.RGBA{150, 90, 0, 255}
)

// pushButton is one push button's look: rectangle, caption and the states
// the shared painter reads (MENU-115, DLG-BUTTON-039, DIALOGUE-065).
type pushButton struct {
	Rect  image.Rectangle
	Label string
	Ramp  pushButtonRamp
	// Hover is the pointer over the button; Focus the keyboard focus.
	Hover, Focus bool
	// Pressed is the press latch; Inside the pointer within the rectangle.
	Pressed, Inside bool
	Disabled        bool
	Off             bool
	// Literal draws Label as given, with no accelerator marker.
	Literal bool
	// LabelRaise replaces the default vertical anchor when positive.
	LabelRaise int
	// LabelLeft, when positive, starts the label that far in from the left
	// edge instead of centring it.
	LabelLeft int
	Plate     color.RGBA
	Policy    DialogueBackdrop
	// Face, when set, makes the button a picture plaque.
	Face *plaqueFace
	// Style, when set, makes the button a flat box: a fill and a border, no
	// bevel and no label art. Selected picks the style's selected fill.
	Style        *pushButtonStyle
	Selected     bool
	Press        *buttonPress
	FeedbackOnly bool
	// Mark, when set, is a one-pixel line round the button.
	Mark color.RGBA
}

// pushButtonStyle is a flat push button's look: the fill at rest, the fill
// while selected, and a border of Width pixels in one colour.
type pushButtonStyle struct {
	Fill, Selected, Border color.RGBA
	Width                  int
}

// pushButtonRowList is the row-list room's button: a dark box that lightens
// when selected, edged with a two-pixel gold border. The row's text is
// printed over it by the room.
var pushButtonRowList = pushButtonStyle{
	Fill:     color.RGBA{R: 34, G: 39, B: 48, A: 255},
	Selected: color.RGBA{R: 67, G: 78, B: 96, A: 255},
	Border:   color.RGBA{R: 205, G: 191, B: 143, A: 255},
	Width:    2,
}

type plaqueState uint8

const (
	plaqueRest plaqueState = iota
	plaqueHover
	plaqueDown
	plaqueDisabled
	plaqueStates
)

// plaqueFace is a push button's picture face. A state with no picture
// shows the rest picture; with none, Bare draws the town shell box. A
// picture is copied at the button's corner, clipped to it, or over it.
type plaqueFace struct {
	Font     *text.Font
	Pictures [plaqueStates]image.Image
	Over     bool
	Bare     bool
	Captions []plaqueCaption
	// Middle draws the captions as one block in the middle of the plate.
	Middle bool
	Ink    plaqueInk
	// Sink moves every caption while the button is sunk.
	Sink image.Point
	// Focus, when set, is the line round the button that has the focus.
	Focus color.RGBA
}

// plaqueCaption is a caption line centred in Rect; Fit trims it to fit.
// Centre places the line's midpoint on the rectangle's midpoint rather than
// the band's own centre.
type plaqueCaption struct {
	Text   string
	Rect   image.Rectangle
	Fit    bool
	Centre bool
}

// plaqueInk is a plaque caption's colour by state.
type plaqueInk struct {
	Rest, Hover, Disabled color.RGBA
}

// plaqueCommandInk is the command plaques' ink; the hover brightening is
// owner-requested.
var plaqueCommandInk = plaqueInk{
	Rest:     color.RGBA{200, 184, 144, 255},
	Hover:    color.RGBA{255, 255, 224, 255},
	Disabled: townShellDisabled,
}

// plaqueSink moves a held command's captions one pixel down (TOWN-392).
var plaqueSink = image.Pt(0, 1)

// plaquePair is a face from an off and an on picture.
func plaquePair(pair [2]image.Image) [plaqueStates]image.Image {
	return [plaqueStates]image.Image{plaqueRest: pair[0], plaqueDown: pair[1]}
}

// ink is the label colour the ramp selects for the button's state.
func (b pushButton) ink() color.RGBA {
	if f := b.Face; f != nil {
		switch {
		case b.Disabled:
			return f.Ink.Disabled
		case b.Hover:
			return f.Ink.Hover
		}
		return f.Ink.Rest
	}
	if b.Ramp == pushButtonDialogue {
		if b.Hover {
			return pushButtonHoverInk
		}
		return dialogueButtonInk
	}
	if !b.Disabled && (b.Hover || b.Focus) {
		return dialogueButtonInk
	}
	return pushButtonIdleInk
}

// sunk reports the pressed look: the latch held with the pointer inside.
func (b pushButton) sunk() bool { return b.Pressed && b.Inside }

// keyLineWidth is the length of the line under key letter s: the glyph's own
// advance without the letter spacing, and one pixel more (TEXT-079).
func keyLineWidth(f *text.Font, s string) int { return f.Advance(s) - f.Spacing + 1 }

// A bevel can have a plate under it. Pressing swaps the edges and deepens
// the shadow. A lone ~ marks the next character (TEXT-079).
func drawPushButton(dst *image.RGBA, f *text.Font, b pushButton) {
	if b.Press != nil {
		b.Press.apply(&b, f)
	}
	recordWidget(widgetPushButton, b.Rect, b)
	if b.FeedbackOnly && !b.sunk() {
		return
	}
	if b.Mark != (color.RGBA{}) {
		defer drawFrame(dst, frameSpec{Kind: frameOutline, Rect: b.Rect, Border: b.Mark})
	}
	// The bevel dims itself; a picture face without an off picture is dimmed here.
	if b.Off && dst != nil && b.Face != nil && b.Face.Pictures[plaqueDisabled] == nil {
		defer dimDisabledRow(dst, b.Rect, markCapture())
	}
	if b.Style != nil {
		if dst == nil {
			return
		}
		s, r := b.Style, b.Rect
		fill := s.Fill
		if b.Selected {
			fill = s.Selected
		}
		flat := panelFrame(r, fill, s.Border)
		flat.Width = s.Width
		drawFrame(dst, flat)
		return
	}
	if b.Face != nil {
		drawPlaque(dst, f, b)
		return
	}
	r := b.Rect
	if dst == nil || r.Dx() < 4 || r.Dy() < 4 {
		return
	}
	if b.Plate.A != 0 {
		drawFrame(dst, frameSpec{Kind: frameFill, Rect: r, Fill: b.Plate})
	}
	layout := b.Policy.Layout
	quantize := func(c color.RGBA) color.RGBA {
		return dialoguePackedColor(dialoguePackedWord(c, layout), layout)
	}
	left, top, right, bottom := r.Min.X, r.Min.Y, r.Max.X-1, r.Max.Y-1
	shadow := dialogueButtonShadow
	light, dark := quantize(dialogueBevelLight), quantize(dialogueBevelDark)
	if b.sunk() {
		light, dark = dark, light
		shadow = 4
	}
	var calls []text.DrawCall
	// A literal label may hold several lines, joined by line feeds, stacked
	// about the row's middle; a label of one line stands where it always has.
	var labels []string
	if b.Label != "" && f != nil {
		labels = []string{b.Label}
		if b.Literal {
			labels = strings.Split(b.Label, "\n")
		}
	}
	for li, label := range labels {
		if !b.Literal {
			label = gameMenuLabelText(label)
		}
		x := left + (right-left)/2 + 1 - f.Advance(label)/2
		if b.LabelLeft > 0 {
			x = left + b.LabelLeft
		}
		raise := dialogueLabelRaise
		if b.LabelRaise > 0 {
			raise = b.LabelRaise
		}
		y := top + (bottom-top)/2 - raise + (2*li-len(labels)+1)*f.Height()/2
		ink := b.ink()
		flat := quantize(messageShadowColor)
		lw, lh := f.Measure(label)
		before := saveRect(dst, image.Rect(x, y, x+lw+shadow, y+lh+shadow))
		drawn := text.Record(func() { f.DrawFlat(dst, label, x+shadow, y+shadow, flat); f.Draw(dst, label, x, y, ink) })
		first := len(calls)
		calls = append(calls, drawn...)
		before.restore()
		// The shades hold for the calls of one colour that follow each other.
		var shades [256]color.RGBA
		var known [256]bool
		for i := first; i < len(calls); i++ {
			c := &calls[i]
			if c.Glyph == nil || c.Glyph.Width <= 0 {
				continue
			}
			c.Under = make([]color.RGBA, len(c.Glyph.Pixels))
			c.RasterColors = make([]color.RGBA, len(c.Glyph.Pixels))
			if i > first && (c.Color != calls[i-1].Color || c.Flat != calls[i-1].Flat) {
				known = [256]bool{}
			}
			for n, p := range c.Glyph.Pixels {
				at := image.Pt(c.X+n%c.Glyph.Width, c.Y+n/c.Glyph.Width)
				if !known[p.Level] {
					shades[p.Level], known[p.Level] = c.CellColor(p.Level), true
					if !c.Flat {
						shades[p.Level] = quantize(shades[p.Level])
					}
				}
				shade := shades[p.Level]
				c.RasterColors[n] = shade
				if p.Painted && at.In(dst.Bounds()) {
					c.Under[n] = dst.RGBAAt(at.X, at.Y)
					dst.SetRGBA(at.X, at.Y, shade)
				}
			}
		}
		if col := gameMenuAcceleratorColumn(b.Label); !b.Literal && col >= 0 && col < len(label) {
			ux, uw := x+f.Advance(label[:col]), keyLineWidth(f, label[col:col+1])
			uy := y + f.Height()
			for _, pass := range []struct {
				d int
				c color.RGBA
			}{{shadow, flat}, {0, quantize(ink)}} {
				for px := ux; px < ux+uw; px++ {
					if p := image.Pt(px+pass.d, uy+pass.d); p.In(dst.Bounds()) {
						dst.SetRGBA(p.X, p.Y, pass.c)
					}
				}
			}
		}
	}
	hline := func(y, x0, x1 int, c color.RGBA) {
		for x := x0; x <= x1; x++ {
			if image.Pt(x, y).In(dst.Bounds()) {
				dst.SetRGBA(x, y, c)
			}
		}
	}
	vline := func(x, y0, y1 int, c color.RGBA) {
		for y := y0; y <= y1; y++ {
			if image.Pt(x, y).In(dst.Bounds()) {
				dst.SetRGBA(x, y, c)
			}
		}
	}
	vline(right, top+2, bottom-2, dark)
	vline(right-1, top+1, bottom-1, dark)
	hline(bottom, left+2, right-2, dark)
	hline(bottom-1, left+1, right-1, dark)
	hline(bottom-2, right-2, right-2, dark)
	hline(top, left+2, right-2, light)
	vline(left, top+2, bottom-2, light)
	hline(top+1, left+1, left+1, light)
	if b.Disabled {
		if lookup, err := backdrop.New(layout, b.Policy.Mode); err == nil {
			lookup.Apply(dst, r, dst.Bounds(), 1)
			remapCaptured(calls, r, lookup, 1)
		}
	}
	text.Append(calls, 0, 0)
}

// drawPlaque draws the state's picture (disabled if it has one, sunk,
// hovered, else rest), then captions; disabled captions never sink.
func drawPlaque(dst *image.RGBA, f *text.Font, b pushButton) {
	if dst == nil {
		return
	}
	face, r := b.Face, b.Rect
	if face.Font != nil {
		f = face.Font
	}
	down := b.sunk() && !b.Disabled
	state := plaqueRest
	switch {
	case b.Disabled && face.Pictures[plaqueDisabled] != nil:
		state = plaqueDisabled
	case b.sunk():
		state = plaqueDown
	case b.Hover:
		state = plaqueHover
	}
	pic := face.Pictures[state]
	if pic == nil {
		pic = face.Pictures[plaqueRest]
	}
	switch {
	case pic != nil:
		op := draw.Src
		if face.Over {
			op = draw.Over
		}
		draw.Draw(dst, r, pic, pic.Bounds().Min, op)
	case face.Bare:
		drawTownShellBox(dst, r, false)
	}
	if b.Focus && face.Focus != (color.RGBA{}) {
		drawFrame(dst, frameSpec{Kind: frameOutline, Rect: r, Border: face.Focus})
	}
	if f == nil {
		return
	}
	ink := b.ink()
	var offset image.Point
	if down {
		offset = face.Sink
	}
	var middle func() int
	if face.Middle {
		middle = middleLines(f, r, face.Captions)
	}
	for _, c := range face.Captions {
		s := c.Text
		if s == "" {
			continue
		}
		for c.Fit {
			w, _ := f.Measure(s)
			if w <= c.Rect.Dx()-6 || len(s) <= 1 {
				break
			}
			s = s[:len(s)-1]
		}
		w, h := f.Measure(s)
		at := c.Rect.Min.Add(offset)
		x, y := at.X+(c.Rect.Dx()-w)/2, at.Y+(c.Rect.Dy()-h)/2
		if c.Centre {
			x, y = at.X+c.Rect.Dx()/2-w/2, at.Y+c.Rect.Dy()/2-h/2
		}
		if middle != nil {
			y = middle() + offset.Y
		}
		f.Draw(dst, s, x, y, ink)
	}
}

// middleLines answers the top of each line, centred on the figures.
func middleLines(f *text.Font, r image.Rectangle, captions []plaqueCaption) func() int {
	w, h := f.Measure("0")
	first, last := h, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if f.PaintedAt("0", 0, 0, image.Pt(x, y)) {
				first, last = min(first, y), y+1
				break
			}
		}
	}
	if first >= last {
		first, last = 0, h
	}
	n := 0
	for _, c := range captions {
		if c.Text != "" {
			n++
		}
	}
	size := last - first
	pitch := size + max(4, size/2)
	next := r.Min.Y + (r.Dy()-size-(n-1)*pitch)/2 - first - pitch
	return func() int {
		next += pitch
		return next
	}
}

// buttonLatch is the one press latch (MENU-116, DIALOGUE-045): every push
// button latches on the press and activates on a release inside.
type buttonLatch = latch.Latch

// buttonPress captures the topmost painted button before its press acts.
// A button that closes keeps its face until release; activation still belongs
// to the editor's existing press route.
type buttonPress struct {
	latch           buttonLatch
	pointer         image.Point
	button          pushButton
	font            *text.Font
	back            *image.RGBA
	capturing, seen bool
}

func (p *buttonPress) cover(r image.Rectangle) {
	if p != nil && p.capturing && p.pointer.In(r) {
		p.button, p.font = pushButton{}, nil
	}
}

func (p *buttonPress) apply(b *pushButton, f *text.Font) {
	if p.capturing && p.pointer.In(b.Rect) {
		p.button, p.font = pushButton{}, nil
		if !b.Disabled {
			p.button, p.font = *b, f
			p.button.Press = nil
		}
	}
	if p.latch.Pressed(1) && b.Rect == p.button.Rect && b.Label == p.button.Label {
		b.Inside = b.sunk() || p.pointer.In(b.Rect)
		b.Pressed, p.seen = true, true
	}
}

func (p *buttonPress) begin(pic *image.RGBA) {
	p.capturing = false
	p.latch.Press(1, !p.button.Rect.Empty())
	if p.latch.Holds() {
		p.back = image.NewRGBA(p.button.Rect)
		draw.Draw(p.back, p.back.Bounds(), pic, p.back.Bounds().Min, draw.Src)
	}
}

func (p *buttonPress) finish(pic *image.RGBA) {
	if p.latch.Holds() && !p.seen && p.pointer.In(p.button.Rect) {
		draw.Draw(pic, p.back.Bounds(), p.back, p.back.Bounds().Min, draw.Src)
		b := p.button
		b.Pressed, b.Inside = true, true
		drawPushButton(pic, p.font, b)
	}
	p.seen = false
}

// pointerFrame is the pointer's last frame position, the hover source every
// widget painter reads.
func (a *App) pointerFrame() (image.Point, bool) {
	if a == nil {
		return image.Point{}, false
	}
	return a.windowToNativeFrame(a.pointer.X, a.pointer.Y)
}

// hovered reports whether the pointer is over r.
func (a *App) hovered(r image.Rectangle) bool {
	p, ok := a.pointerFrame()
	return ok && p.In(r)
}

// rectSave holds the pixels of a rectangle of a picture, to put them back.
type rectSave struct {
	dst  *image.RGBA
	rect image.Rectangle
	pix  []uint8
}

// saveRect keeps the part of dst inside r.
func saveRect(dst *image.RGBA, r image.Rectangle) rectSave {
	r = r.Intersect(dst.Bounds())
	s := rectSave{dst: dst, rect: r}
	if r.Empty() {
		return s
	}
	row := r.Dx() * 4
	s.pix = make([]uint8, row*r.Dy())
	for y := 0; y < r.Dy(); y++ {
		at := dst.PixOffset(r.Min.X, r.Min.Y+y)
		copy(s.pix[y*row:(y+1)*row], dst.Pix[at:at+row])
	}
	return s
}

// restore puts the kept pixels back.
func (s rectSave) restore() {
	row := s.rect.Dx() * 4
	for y := 0; y < s.rect.Dy(); y++ {
		at := s.dst.PixOffset(s.rect.Min.X, s.rect.Min.Y+y)
		copy(s.dst.Pix[at:at+row], s.pix[y*row:(y+1)*row])
	}
}
