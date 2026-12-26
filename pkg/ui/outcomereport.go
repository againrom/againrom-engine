package ui

import (
	"image"
	"image/color"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
)

// OutcomeGeometry is one outcome page's rectangles in the 640x480 design
// space (Box) and page-relative (the rest). An empty rectangle keeps the
// authored one; FrameInset and CenterText are the Dialog fields of those names.
type OutcomeGeometry struct {
	Box, Text, Button, Secondary image.Rectangle
	FrameInset                   int
	CenterText                   bool
	// TitleTop heads the page with the failure title at that Dialog.TitleTop;
	// Fit is the page's height by its body.
	TitleTop int
	// TitleLeft starts the title at the text box's left edge.
	TitleLeft bool
	// Ink draws the page's title and text when its alpha is nonzero.
	Ink color.RGBA
	Fit pageFit
}

// pageFit is a page whose height follows its body: the text ends under its
// last line, the box Tail below that snaps to whole frame tiles and is centred,
// and Below more pixels are added under it. The zero value fits nothing.
type pageFit struct{ Tail, Below int }

// fitPage is l with the height its fit gives body s: Text holds the wrapped
// lines and both buttons keep their distance from the page's bottom. The page
// stops at the last frame tile the design space holds (R2-ENGINE-5438).
func (l Dialog) fitPage(f *text.Font, s string) Dialog {
	lines := len(noticeBodyLines(l, f, s, 0))
	height := textControlHeight(l.Text.Dy(), f.Height())
	if lines*f.Height() > height {
		l.Text.Max.Y = l.Text.Min.Y + height
		l.Text, l.Scrollbar = textBesideScrollBar(l.Text)
	} else {
		l.Text.Max.Y = l.Text.Min.Y + lines*(f.Height()+l.Pitch)
	}
	_, h := snapDialogSize(0, min(l.Text.Max.Y+l.Fit.Tail, frame.H-l.Fit.Below))
	top := min((frame.H-h)/2, frame.H-h-l.Fit.Below)
	h += l.Fit.Below
	l.Text.Max.Y = min(l.Text.Max.Y, h-l.Fit.Below-l.Fit.Tail+dialogSnapTileH-1)
	down := image.Pt(0, h-l.Box.Dy())
	l.Button, l.SecondaryButton = l.Button.Add(down), l.SecondaryButton.Add(down)
	l.Box = image.Rect(l.Box.Min.X, top, l.Box.Max.X, top+h)
	return l
}

// OutcomeReport is a game's victory and failure page geometry; the zero value
// keeps the authored pages.
type OutcomeReport struct {
	Success, Failure OutcomeGeometry
}

// onto is l with g's rectangles, or base's where g has none.
func (g OutcomeGeometry) onto(l, base Dialog) Dialog {
	pick := func(r, b image.Rectangle) image.Rectangle {
		if r.Empty() {
			return b
		}
		return r
	}
	l.Box = pick(g.Box, base.Box)
	l.Text = pick(g.Text, base.Text)
	l.Button = pick(g.Button, base.Button)
	l.SecondaryButton = pick(g.Secondary, base.SecondaryButton)
	l.FrameInset, l.CenterText = g.FrameInset, g.CenterText
	if g.Box.Empty() {
		l.FrameInset = base.FrameInset
	}
	l.TitleTop, l.TitleLeft, l.Fit = g.TitleTop, g.TitleLeft, g.Fit
	if g.Ink.A != 0 {
		l.TextColor = g.Ink
	}
	return l
}

// SecondGameOutcomeReport is the second game's pages: the victory popup built
// 384x180 and snapped to whole frame tiles, centred on the frame, with its
// text and two buttons; the failure page snapped from 576x280 with its title
// row at 48, its text from 68 and the height its body gives it.
func SecondGameOutcomeReport() OutcomeReport {
	pop := newDialogGeometry(384, 180).Rectangle
	fail := newDialogGeometry(576, 280)
	w, h := fail.W(), fail.Dy()
	return OutcomeReport{
		Success: OutcomeGeometry{
			Box:        pop,
			Text:       image.Rect(40, 32, 232, 80),
			Button:     image.Rect(40, 84, 248, 108),
			Secondary:  image.Rect(40, 108, 248, 132),
			FrameInset: dialogShadowBand,
			CenterText: true,
			Ink:        messageInkColor(MessageGrey),
		},
		Failure: OutcomeGeometry{
			Box:        fail.Rectangle,
			TitleTop:   44,
			TitleLeft:  true,
			Ink:        messageInkColor(MessageGrey),
			Text:       image.Rect(40, 68, w-40, h-76),
			Button:     image.Rect(w/8, h-96, 7*w/8, h-72),
			Secondary:  image.Rect(w/8, h-72, 7*w/8, h-48),
			FrameInset: dialogShadowBand,
			Fit:        pageFit{Tail: 144, Below: dialogSnapTileH},
		},
	}
}
