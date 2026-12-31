package ui

import (
	"image"
	"image/color"
	"strings"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
)

// The campaign documents panel (B3, MENU-DOC-009, MISSION-DOC-021,
// DLG-WRAP-009, TEXT-API-007).
//
// The panel is a full 640x480 sheet with three controls on it — a left
// arrow, a right arrow and an OK button — and one document drawn at the
// document rectangle's top-left corner. It is a SCREEN in this build rather
// than a window over the running mission, which is what makes the mission
// behind it stop: the tick is issued on the map arm alone (flow.go's own
// note on the in-game menu). The original runs at one 640x480 surface and
// its panel covers the whole of it, so a screen and a full-screen window are
// the same picture; this build's mission frame is 1024x768, which is why the
// difference had to be decided rather than inherited.

// docSheetRect is the sheet's own extent: the whole frame.
var docSheetRect = image.Rect(0, 0, frame.W, frame.H)

// docControls are the panel's three controls, in frame pixels (MENU-DOC-009).
var docControls = controlLayout{
	{id: docControlLeft, rect: image.Rect(0, 200, 56, 240)},
	{id: docControlRight, rect: image.Rect(576, 200, 636, 240)},
	{id: docControlOK, rect: image.Rect(560, 416, 604, 448)},
}

// The rows' rectangles, where the composer blits each control's art.
var (
	docLeftRect  = docControls.rect(docControlLeft)
	docRightRect = docControls.rect(docControlRight)
	docOKRect    = docControls.rect(docControlOK)
)

// docContentAt is the document rectangle's top-left corner (92, 72): where a
// picture is blitted at natural size and where the text page's first line
// starts.
var docContentAt = image.Pt(92, 72)

// docContentWidth is the document rectangle's own width, 456 px. It is the
// width a text document is wrapped to.
//
// A PICTURE IS NOT CLIPPED TO IT. The one shipped picture is 464 px wide,
// eight wider than this rectangle, and MENU-DOC-009 records that overhang as
// what the original draws rather than as a defect to correct.
const docContentWidth = 456

// docPageLines is the page step: 0x15 = 21 lines (MENU-DOC-009).
const docPageLines = 21

// linePitch is how far apart two drawn lines sit, the font's height
// (TEXT-139, R2-ENGINE-6059).
func (p *documentPanel) linePitch() int { return p.font.Height() }

// docTextColor is what a page's lines are drawn in. font4's own records carry
// a per-pixel level and no usable colour of its own (every painted
// pixel of all 224 records on the English root indexes a near-white palette
// entry, so the atlas holds a level ramp and nothing else); text.Font.Draw
// scales THIS colour by that level.
//
// THE VALUE IS SAMPLED, NOT WHITE. The original draws this page's letters as
// solid dark brown with no pale interior and no bright fringe — measured by
// counting exact pixel colours over the owner's own screenshots of the
// licensed EN original (review/docs-original/orig-en-edict-{a,b}.png,
// outside this repository): (0x42, 0x2c, 0x10) is the single most common
// non-parchment colour in both, 8292 and 8293 pixels respectively, with no
// nearby shade anywhere near that population — the parchment texture itself
// supplies dozens of close but distinct browns, and this one value recurs
// exactly. A white docTextColor scaled toward black by Shade at a glyph's
// partial levels reads as pale letters with a dark fringe; this colour scaled
// the same way reads as dark letters with a slightly darker edge, which is
// what a solid ink colour under this build's antialiasing model produces.
var docTextColor = color.RGBA{0x42, 0x2c, 0x10, 0xff}

// docParagraphIndent is how far a paragraph's own first line is shifted right
// of the margin, in frame pixels: the font4 data file's own indent dword, 14.
// The paint narrows that line's justified width by it; the wrap does not
// (TEXT-139, TEXT-179).
const docParagraphIndent = 14

type DocumentPanelArt struct {
	Sheet *image.RGBA
	Left  [3]*image.RGBA
	Right [3]*image.RGBA
	OK    [4]*image.RGBA
	// Ink is the colour the text is drawn in; the zero colour is the game's.
	Ink color.RGBA
	// SpreadFullFirstLine spreads a paragraph's first line, its last too, when
	// one space more would pass the text width (R2-ENGINE-6059).
	SpreadFullFirstLine bool
	// ArrowLightsByPage lights an arrow while any page lies that way; without
	// it the arrow asks for a document that way only (MENU-591,
	// R2-ENGINE-6354).
	ArrowLightsByPage bool
}

// ink is the colour a's text is drawn in.
func (a *DocumentPanelArt) ink() color.RGBA {
	if a == nil || a.Ink.A == 0 {
		return docTextColor
	}
	return a.Ink
}

// DocumentPanelRects are where the panel draws its bitmaps: the sheet, then
// the left arrow, the right arrow and OK.
func DocumentPanelRects() [4]image.Rectangle {
	return [4]image.Rectangle{docSheetRect, docLeftRect, docRightRect, docOKRect}
}

// DocumentPage is one element of the campaign document collection, already
// resolved to what it draws: a picture at natural size, or a body of text.
//
// THE TEXT ARRIVES UNWRAPPED. Wrapping needs the font, and the font is this
// tier's; the tier that loads the element reads the file whole and hands over
// its bytes, exactly as the original reads the node's whole length and then
// puts it through the wrap (MISSION-DOC-021).
type DocumentPage struct {
	Picture *image.RGBA
	// Over lays the picture over the sheet, so its clear pixels show it.
	Over bool
	Text string
	// Entry is the register entry the page shows; 0 on the stock register.
	Entry int32
}

// DocumentSource is the presentation seam for the campaign document
// collection: what the panel shows when it opens.
//
// IT IS ASKED AT EVERY OPEN and holds nothing. The collection grows as the
// campaign advances, so a panel built once at install time would show the
// collection as it stood when the front end was constructed.
type DocumentSource interface {
	Documents() []DocumentPage
}

// RegisterSource is a DocumentSource that also serves the mods' document
// registers. The panel is the same panel: register 0 is the stock register
// Documents answers, any other a mod register RegisterDocuments answers, drawn
// with the art RegisterArt answers.
// RegisterClosed is told on the panel's close of a mod register the entries
// whose pages the player reached.
type RegisterSource interface {
	DocumentSource
	RegisterDocuments(register int32) []DocumentPage
	RegisterArt(register int32) *DocumentPanelArt
	RegisterClosed(register int32, seen []int32)
}

// registerPages is the pages of register on src.
func registerPages(src DocumentSource, register int32) []DocumentPage {
	if register == 0 {
		return src.Documents()
	}
	if r, ok := src.(RegisterSource); ok {
		return r.RegisterDocuments(register)
	}
	return nil
}

// registerArt is the art the panel of register on src draws: stock for the
// stock register.
func registerArt(src DocumentSource, stock *DocumentPanelArt, register int32) *DocumentPanelArt {
	if r, ok := src.(RegisterSource); ok && register != 0 {
		return r.RegisterArt(register)
	}
	return stock
}

// documentPanel is the panel's own state: which element is current, which line
// of it the page starts at, and which control the pointer is over or pressing.
//
// THE TWO POSITION FIELDS ARE THE ORIGINAL'S TWO. `doc` stands for the
// collection index the original's own current-element pointer names, and
// `line` for its `+0x38`, the first line of the page. Paging is one control
// over both, in that order — see step.
type documentPanel struct {
	art   *DocumentPanelArt
	font  *text.Font
	pages []DocumentPage

	// lines is each text page's wrapped lines, computed once when the panel
	// is built. A picture element carries no lines, so its own entry is
	// empty and every page step over it returns false — which is what makes
	// an arrow on a picture move to the next document.
	lines [][]docLine
	// seen marks each page the player reached: an entry counts as read once
	// any part of it was on the panel.
	seen []bool

	doc  int
	line int
	// kept is each element's offset while another one is shown (MENU-346).
	kept []int

	// hover is the control under the pointer, or docNoControl; press holds
	// while the button pressed on this panel is down, wherever it went down.
	hover int
	press windowRun
}

// documentWindow is the panel's three controls. An arrow or Ok acts on the
// release over it, wherever on the panel the press was, and on both presses of
// a double click (R2-ENGINE-6354). Enter is Ok (MENU-434, R2-ENGINE-5744). No
// control sounds (MENU-594, R2-ENGINE-6444).
func documentWindow() windowSpec {
	s := windowSpec{First: docControlOK, Enter: docControlOK, Release: releaseAfterPress}
	for _, r := range docControls {
		s.Controls = append(s.Controls, controlSpec{ID: r.id, Rect: r.rect, PointerOnly: true})
	}
	return s
}

// pressed is the control drawn pressed: the one under the pointer while the
// button is down (R2-ENGINE-6354), or docNoControl.
func (p *documentPanel) pressed() int {
	if p.press.held() {
		return p.hover
	}
	return docNoControl
}

// The three controls, and the absence of one.
const (
	docNoControl = iota
	docControlLeft
	docControlRight
	docControlOK
)

// newDocumentPanel builds the panel over a collection, wrapping every text
// element to the document rectangle's own width under font.
//
// A NIL FONT WRAPS NOTHING and every text element then pages as a single
// empty page, which is what a front end with no font atlas would draw anyway.
func newDocumentPanel(art *DocumentPanelArt, font *text.Font, pages []DocumentPage) *documentPanel {
	p := &documentPanel{art: art, font: font, pages: pages, hover: docNoControl}
	p.seen, p.kept = make([]bool, len(pages)), make([]int, len(pages))
	if len(pages) > 0 {
		p.seen[0] = true
	}
	p.lines = make([][]docLine, len(pages))
	for i, page := range pages {
		if page.Text == "" || font == nil {
			continue
		}
		// The wrap is the original's rule; the paint indents and
		// justifies.
		p.lines[i] = documentLines(font, page.Text, docContentWidth)
		for j := range p.lines[i] {
			l := &p.lines[i][j]
			if art != nil && art.SpreadFullFirstLine && l.indent && font.Advance(l.text+" ") > docContentWidth {
				l.justify = true
			}
		}
	}
	return p
}

// docLine is one wrapped, drawable line of a text page: the words it holds,
// whether it opens a paragraph (drawn docParagraphIndent right of the margin),
// and whether it is stretched to fill the full width or left at its natural,
// ragged one.
//
// A paragraph's last line is left ragged, but for the case of
// DocumentPanelArt.SpreadFullFirstLine.
type docLine struct {
	words   []string
	text    string
	indent  bool
	justify bool
}

// documentLines splits s into docLines: each CRLF-separated piece is broken
// independently by the document row of the line breaker, which draws no blank
// line between two pieces. Every line, a paragraph's first included, fits the one width
// (TEXT-179); the lines that end their paragraph are left ragged and every
// other line is justified.
func documentLines(font *text.Font, s string, width int) []docLine {
	var out []docLine
	box := lineBox{Measure: boxOf(font), Width: width}
	for _, l := range documentRule.lines(box, inkRun{Text: s}) {
		out = append(out, docLine{words: spaceWords(l.Text()), text: l.Text(), indent: l.First, justify: !l.Last && l.Text() != ""})
	}
	return out
}

// drawDocumentLine draws one docLine at (x, y). A justified line of several
// words shares what the words leave of width equally between its gaps, each
// place cut to a whole pixel; the gap can be narrower than a space (TEXT-139,
// DLG-LINE-038, R2-ENGINE-6059). The caller takes the indent off width.
func drawDocumentLine(dst *image.RGBA, font *text.Font, l docLine, x, y, width int, c color.RGBA) {
	if font == nil {
		return
	}
	if !l.justify || len(l.words) < 2 {
		font.Draw(dst, l.text, x, y, c)
		return
	}
	gaps := len(l.words) - 1
	room := max(0, width-font.Advance(strings.Join(l.words, " "))+gaps*font.Advance(" "))
	for i, w := range l.words {
		font.Draw(dst, w, x+i*room/gaps, y, c)
		x += font.Advance(w)
	}
}

// lineCount is how many lines the current element holds — the bound the page
// step is taken against (`+0x18` in the original).
func (p *documentPanel) lineCount() int {
	if p == nil || p.doc < 0 || p.doc >= len(p.lines) {
		return 0
	}
	return len(p.lines[p.doc])
}

// pageCount is how many whole pages the current element's own lines fill. A
// picture element has none.
func (p *documentPanel) pageCount() int {
	n := p.lineCount()
	if n == 0 {
		return 0
	}
	return (n + docPageLines - 1) / docPageLines
}

// pageStep moves the page by dir whole pages and reports whether it moved.
//
// IT IS THE ORIGINAL'S OWN BOUND: a step of 21 lines on the page's first line,
// refused when it would leave the element's own line count. Refusing rather
// than clamping is what makes the last page a partial one and what makes the
// return value mean "this element is exhausted in this direction".
func (p *documentPanel) pageStep(dir int) bool {
	if p == nil {
		return false
	}
	next := p.line + dir*docPageLines
	if next < 0 || next >= p.lineCount() {
		return false
	}
	p.line = next
	return true
}

// step is one arrow press: pages first, and changes document only when the
// page step returns zero (MENU-DOC-009).
//
// THE ORDER IS THE WHOLE BEHAVIOUR. One arrow pair walks pages first and
// documents second; a build that paged documents directly is a different
// screen. A picture element has no lines at all, so its page step always
// refuses and an arrow over it always moves to the next document.
//
// AN ELEMENT OPENS AT THE PAGE LAST SHOWN since the panel was built: the step
// into it writes no offset of its own (MENU-346).
//
// The collection's two ends refuse rather than wrap: an arrow at the first
// element's first page and one at the last element's last page both do
// nothing, which is what a bounded step already does inside an element.
func (p *documentPanel) step(dir int) {
	if p == nil || len(p.pages) == 0 {
		return
	}
	if p.pageStep(dir) {
		return
	}
	next := p.doc + dir
	if next < 0 || next >= len(p.pages) {
		return
	}
	p.kept[p.doc] = p.line
	p.doc, p.line = next, p.kept[next]
	p.seen[next] = true
}

// HeadlessRegisterClose opens the panel of register on src, closes it at
// once and answers the entries the close reports as seen: the first page's.
func HeadlessRegisterClose(src DocumentSource, register int32) []int32 {
	pages := registerPages(src, register)
	if len(pages) == 0 {
		return nil
	}
	return newDocumentPanel(nil, nil, pages).closeRegister(src, register)
}

func (p *documentPanel) closeRegister(src DocumentSource, register int32) []int32 {
	if p == nil || register == 0 {
		return nil
	}
	seen := p.seenEntries()
	if r, ok := src.(RegisterSource); ok {
		r.RegisterClosed(register, seen)
	}
	return seen
}

// seenEntries is the entries of the pages the player reached, in page order.
func (p *documentPanel) seenEntries() []int32 {
	var out []int32
	for i, s := range p.seen {
		if s && p.pages[i].Entry != 0 {
			out = append(out, p.pages[i].Entry)
		}
	}
	return out
}

// page is the lines the current element's current page draws, at most
// docPageLines of them: the original's own `+0x38` to `+0x38 + 0x15`, cut at
// the element's own line count so the last page is a partial one.
func (p *documentPanel) page() []docLine {
	lines := p.lines[p.doc]
	if p.line >= len(lines) {
		return nil
	}
	end := p.line + docPageLines
	if end > len(lines) {
		end = len(lines)
	}
	return lines[p.line:end]
}

// picture is the current element's own bitmap, or nil for a text element.
func (p *documentPanel) picture() *image.RGBA {
	if p == nil || p.doc < 0 || p.doc >= len(p.pages) {
		return nil
	}
	return p.pages[p.doc].Picture
}

// docControlRect is one control's own rectangle, the single table
// documentControlAt and the composer both read. A control with no rectangle is
// the empty one, which no pixel is in.
func docControlRect(control int) image.Rectangle { return docControls.rect(control) }

// documentControlAt reports which control stands under frame pixel (x, y), and
// whether any does. The three rectangles do not overlap, so the order of the
// tests is not observable.
func documentControlAt(x, y int) (int, bool) {
	p := image.Pt(x, y)
	for _, r := range docControls {
		if docControls.holds(r.id, p) {
			return r.id, true
		}
	}
	return docNoControl, false
}

// arrowFrame is the bitmap an arrow draws: the plain one at its end of the
// documents.
func (p *documentPanel) arrowFrame(control int) int {
	dir, end := -1, 0
	if control == docControlRight {
		dir, end = 1, len(p.pages)-1
	}
	if next := p.line + dir*docPageLines; p.doc == end &&
		!(p.art.ArrowLightsByPage && next >= 0 && next < p.lineCount()) {
		return 0
	}
	return docArrowFrame(control, p.hover, p.pressed())
}

// docArrowFrame is which of an arrow's three bitmaps a control in this state
// draws: 0 on leave, 1 on hover, 2 on press (MENU-DOC-009).
func docArrowFrame(control, hover, press int) int {
	switch {
	case press == control:
		return 2
	case hover == control && press == docNoControl:
		return 1
	}
	return 0
}

// docOKFrame is which of OK's four bitmaps this state draws: 0 `Ok_off` on
// leave, 2 `Ok_l_off` on hover, 3 `Ok_l_on` on press. Element 1, `Ok_on`, is
// loaded and drawn by no state (MENU-178).
func docOKFrame(hover, press int) int {
	switch {
	case press == docControlOK:
		return 3
	case hover == docControlOK && press == docNoControl:
		return 2
	}
	return 0
}

// composeDocumentsPanel paints the whole panel into a fresh 640x480 frame.
//
// THE DRAW ORDER IS THE ORIGINAL'S (MENU-DOC-009): sheet, left arrow, right
// arrow, OK, then the current document at the panel origin. It matters where
// the picture overhangs its own rectangle — the document is drawn last, so
// it lies over the sheet rather than under it.
//
// A NIL PANEL OR NIL ART still returns a frame rather than nothing: a front
// end whose archive did not carry the sheet draws a black screen it can leave
// with OK, not a crash.
func composeDocumentsPanel(p *documentPanel) *image.RGBA {
	dst := image.NewRGBA(docSheetRect)
	if p == nil {
		return dst
	}
	if p.art != nil {
		drawPicture(dst, p.art.Sheet, docSheetRect.Min, docSheetRect, pictureSrc)
		drawPicture(dst, p.art.Left[p.arrowFrame(docControlLeft)], docLeftRect.Min, docSheetRect, pictureSrc)

		drawPicture(dst, p.art.Right[p.arrowFrame(docControlRight)], docRightRect.Min, docSheetRect, pictureSrc)

		drawPicture(dst, p.art.OK[docOKFrame(p.hover, p.pressed())], docOKRect.Min, docSheetRect, pictureSrc)
	}
	if len(p.pages) == 0 {
		return dst
	}
	if pic := p.picture(); pic != nil {
		blend := pictureSrc
		if p.pages[p.doc].Over {
			blend = pictureOver
		}
		drawPicture(dst, pic, docContentAt, docSheetRect, blend)
		return dst
	}
	if p.font == nil {
		return dst
	}
	pitch := p.linePitch()
	for i, line := range p.page() {
		x, width := docContentAt.X, docContentWidth
		if line.indent {
			x += docParagraphIndent
			width -= docParagraphIndent
		}
		drawDocumentLine(dst, p.font, line, x, docContentAt.Y+i*pitch, width, p.art.ink())
	}
	return dst
}

// HeadlessDocuments is what the campaign documents panel is showing: which
// element of the collection, which page of that element, and how many of
// each there are.
//
// IT IS A READ AND NOTHING ELSE. It exists because a control cannot report that
// the sheet under it was painted with the wrong element: a scenario asserting
// only that the panel is open cannot tell an arrow that pages from one that
// does nothing (AGENTS.md coverage rule 7).
type HeadlessDocuments struct {
	Element  int  `json:"element"`
	Elements int  `json:"elements"`
	Page     int  `json:"page"`
	Pages    int  `json:"pages"`
	Picture  bool `json:"picture"`
}

// HeadlessDocumentState is the open panel's own position, or false when no
// panel is open.
func (a *App) HeadlessDocumentState() (HeadlessDocuments, bool) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenDocuments || a.flow.docPanel == nil {
		return HeadlessDocuments{}, false
	}
	p := a.flow.docPanel
	out := HeadlessDocuments{
		Element:  p.doc,
		Elements: len(p.pages),
		Page:     p.line / docPageLines,
		Pages:    p.pageCount(),
		Picture:  p.picture() != nil,
	}
	return out, true
}
