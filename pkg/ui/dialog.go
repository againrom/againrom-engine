package ui

import (
	"cmp"
	"image"
	"image/color"

	"againrom/pkg/render/text"
)

// Dialog is the game's modal dialog description for the packages that compose
// pages. A value is laid out by layoutDialog and painted by paintDialog.
// Geometry comes from given rectangles (Box and the fields beside it, or a
// notice window over Panel); the frame is art or colours by value, a dialog's
// parts are data the painter reads the same way for every value. The notice
// windows, the gold editor, the game menu, the save page's frames and
// buttons, the authored notices, the help panel, town talk, the cutscene
// library and the mod screens are values of it. The map editor's windows are not: they are popupSpec trees.
type Dialog struct {
	// Title heads a notice window; Top is its first shown line.
	Title string
	Top   int

	// Box and Panel give the dialog's geometry: Box is a composed picture of
	// that size at the origin, Panel a notice window standing over that page
	// rectangle. The frame is by value.
	Box, Panel image.Rectangle
	// Frame is the window art a framed dialog draws; Frames are frames by
	// value drawn instead of it, an empty non-nil list none.
	Frame  *DialogFrame
	Frames []dialogFrame
	// Lines, Pushes and Edit are parts stated as data; Bar is a scroll bar
	// drawn over the frames argument (or BarFrames from a notice), and
	// Picker the shared list with its bar over the same frames.
	Lines  []dialogLine
	Pushes []pushButton
	Edit   *dialogEdit
	Bar    *vScrollBar
	Picker *dialogPicker

	// A notice window's words and answer shape. Runs are its rows, each a
	// run of plain and alert ink; the zero ShapeSize lays out a list window
	// with a title, list, hint and 96x24 answers; a ShapeSize a text window
	// of that size, each line centred, its answers AnswerSize, AnswerGap
	// apart and AnswerBottom above the bottom. Latch holds the answer pressed.
	Runs                          []noticeRow
	Hint                          string
	Answers                       []dialogAnswer
	ShapeSize, AnswerSize         image.Point
	TextTop, TextWidth, LinePitch int
	// FitHeight makes a ShapeSize text window's body as tall as its wrapped
	// lines need: 104 + 64 * floor((96 + LinePitch*n) / 64) less the shadow
	// band (R2-ENGINE-2804).
	FitHeight               bool
	AnswerGap, AnswerBottom int
	// TextBoxLeft and AnswerLeft, when set, start a text window's text box
	// and its first answer that far from its left edge, not centred.
	TextBoxLeft, AnswerLeft int
	Latch                   *buttonLatch
	// Heads part a list window's list into lists side by side, each under
	// its head; the rows fill the first and the others stand empty. Default
	// is the answer Enter takes. A text window draws Title at its top and
	// Edit with its rectangle relative to the window's corner.
	Heads   []string
	Default int
	// Lists are the rows of the lists after the first, by index; a list
	// without rows stands empty.
	Lists [][]noticeRow
	// Window, when set, is a list window's size centred on Panel; ListTop
	// is then the first list row's offset below its top, ListRows the rows
	// of each list, each its own frame, and ListMargin the lists' side
	// margin. A list window with AnswerSize set places its answers by
	// AnswerSize, AnswerGap and AnswerBottom.
	Window                        image.Point
	ListTop, ListRows, ListMargin int
	// HeadLift raises a list window's heads above their row; zero
	// keeps today's row. ListBarGap is the space between each list's rows and
	// its bar, shortening the rows on the bar side; zero keeps today's edge.
	// HasSelectedRow marks SelectedRow's row with the lists' dark bar, and
	// RowUnlit takes the gold from its text while the list is out of focus.
	HeadLift, ListBarGap     int
	HasSelectedRow, RowUnlit bool
	SelectedRow              int
	// TitleInk and TextInk, when set, replace a notice window's title ink
	// and its rows' or lines' ink; HeadInks the heads' inks by index.
	// TextLeft starts a text window's lines at its text box's left edge;
	// TitleTop, when set, is its title box's offset below its top.
	// TitleLeft starts the title at the text box's left edge instead of
	// centring it.
	TitleInk, TextInk color.RGBA
	HeadInks          []color.RGBA
	TextLeft          bool
	TitleTop          int
	TitleLeft         bool
	// Display turns a word into the bytes the font draws; nil is as given.
	Display func(string) string

	// An authored notice's look (the rest of the Box form), read by the one
	// layout and painter. Box is its rectangle in the design space, not in
	// window pixels: the map screen draws straight to the window, so the
	// authored 640x480 rectangle would be a quarter-size box in a corner at
	// the shipped startup scale; the composition happens at the authored
	// size and the placement scales it. The rectangles below are relative
	// to Box's origin, as the window's child rectangles are. A new value of
	// this type replaces a notice's look (Viewer.SetNoticeLayouts).
	//
	// Style picks the row of noticeStyles the notice is laid out and painted
	// by. Body and Face are what one notice shows; RenderNotice sets them.
	Style              NoticeStyle
	DialogueBackdrop   DialogueBackdrop
	DialogueArithmetic DialogueArithmetic
	ButtonState        DialogueButtonState
	// Text and Button stand in the box; SecondaryButton is the campaign
	// outcome panel's second control, empty on dialogue notices, and
	// SecondaryState its pointer state.
	Text            image.Rectangle
	Button          image.Rectangle
	SecondaryButton image.Rectangle
	SecondaryState  DialogueButtonState
	// Portrait is the speaker's pane and TextBesidePortrait the text area
	// when the pane is there: both shapes of one window in one value, as
	// the original's one routine holds both text rectangles and picks on a
	// flag. WithPortrait is that pick; an empty Portrait is a layout with
	// no pane at all. PortraitAt is the request point on the dialogue
	// surface, PortraitWindow the picture's crop.
	Portrait           image.Rectangle
	TextBesidePortrait image.Rectangle
	PortraitAt         image.Point
	PortraitWindow     image.Rectangle
	// ButtonLabel is the word on the primary button (the success panel's
	// from dialogs.bin); SecondaryButtonLabel is empty where SecondaryButton
	// is empty.
	ButtonLabel, SecondaryButtonLabel string
	SecondaryDisabled                 bool
	// Focus is the button or the answer under the keyboard focus: 1 Button, 2
	// SecondaryButton, 0 neither.
	Focus int
	// FirstLine is the first wrapped line drawn, Scrollbar the scroll bar
	// beside the text and the two hot flags its endcap states; only the help
	// panel sets them.
	FirstLine                           int
	Scrollbar                           image.Rectangle
	ScrollbarTopHot, ScrollbarBottomHot bool
	// Ink is the body text colour when its alpha is nonzero, the style's
	// ink otherwise; only the help panel sets it. Pitch is added to the
	// font's height to give the line pitch.
	Ink   color.RGBA
	Pitch int
	// Fill and Border are the colours of a frameless notice, TextColor the
	// plain style's body ink, ButtonFill, ButtonBorder and ButtonText the
	// button's colours; none is read when the frame art is present.
	Fill, Border, TextColor, ButtonFill, ButtonBorder, ButtonText color.RGBA
	// GrowText makes Text hold every line of its body (WithBody).
	GrowText bool
	// Fit, when set, gives the box the height of its body (fitPage).
	Fit pageFit
	// FrameInset is a shadow band kept inside Box beyond the style's own, and
	// CenterText centres each body line on the text rectangle's middle.
	FrameInset int
	CenterText bool
	// PortraitFill and PortraitBorder paint an empty pane, so a speaker
	// whose picture was not found and a pane never built read differently.
	PortraitFill, PortraitBorder color.RGBA
	Body                         string
	Face                         *image.RGBA
	// Replies are a dialogue page's numbered answers, wrapped, and ReplyRows
	// their rows, set together by WithReplies; ReplyLit is the lit reply,
	// from 1, 0 none.
	Replies   []string
	ReplyRows []image.Rectangle
	ReplyLit  int
	// ReplyHeld is the reply a held primary press began on, from 1, 0 none.
	ReplyHeld int
	// ReplyOff marks the rows shown greyed and not choosable.
	ReplyOff []bool
}

// dialogLayout is a laid out Dialog: every rectangle its painter fills and
// its hit tests read.
type dialogLayout struct {
	Rect image.Rectangle
	// Body, HeadingBox, Hint and Text are the dialog's rectangles, Answers
	// its answer buttons and LinePitch a text window's line pitch.
	Body, HeadingBox, Hint, Text image.Rectangle
	Answers                      []image.Rectangle
	LinePitch                    int
	// List is a list window's list and TopClamped its first shown line
	// after clamping.
	List       listBox
	TopClamped int
	// Frames, Lines, Pushes, Edit, Bar, BarFrames and Picker are the painted
	// parts; BarLive makes the bar answer the pointer as a list window's does.
	Frames    []dialogFrame
	Lines     []dialogLine
	Pushes    []pushButton
	Edit      *dialogEdit
	Bar       *vScrollBar
	BarFrames []*image.RGBA
	BarLive   bool
	Picker    *dialogPicker
	// Wells and Bars are the empty lists beside a list window's first.
	Wells []editField
	Bars  []vScrollBar
	// HeadLift raises the heads; RowFill is the selected row's dark bar.
	HeadLift int
	RowFill  image.Rectangle
	// Portrait is a notice's pane, painted right after the frames.
	Portrait image.Rectangle
}

// dialogLine is one line a dialog draws: its runs left to right from At,
// inside Clip when that is set, a flat shadow Shadow pixels right and down
// before each run. Justify spreads the words over Width from At.X, counted
// from the design space's Origin (a justified dialogue line).
type dialogLine struct {
	Runs          []inkRun
	At            image.Point
	Clip          image.Rectangle
	Ink, AlertInk color.RGBA
	Shadow        int
	Justify       bool
	Width, Origin int
	Arithmetic    DialogueArithmetic
	// Dim dims this rectangle after the line is drawn (a disabled row).
	Dim image.Rectangle
}

// dialogFrame is one frame of a dialog by value; Body draws the frame's body
// without its shadows, which the scene under the dialog receives apart.
type dialogFrame struct {
	Spec frameSpec
	Body bool
}

// dialogPicker is a dialog's shared list: its box, the list over its rows
// and each row's text, painted by drawListBox with the pointer.
type dialogPicker struct {
	Box  listBox
	List *Picker
	Text listRowText
}

// dialogEdit is a dialog's edit field: the field's look and the line drawn in
// it, none when Line is nil.
type dialogEdit struct {
	Field editField
	Line  *dialogLine
}

// drawDialogLines draws lines in order: one pass reads every line the same
// way.
func drawDialogLines(dst *image.RGBA, f *text.Font, lines []dialogLine) {
	if f == nil {
		return
	}
	for _, ln := range lines {
		target := dst
		if !ln.Clip.Empty() {
			target = dst.SubImage(ln.Clip).(*image.RGBA)
		}
		since := markCapture()
		if ln.Justify && len(ln.Runs) > 0 {
			drawDialogueLine(target, f, dialogueLine{text: ln.Runs[0].Text, justify: true}, ln.Origin, ln.At.X, ln.At.Y, ln.Width, ln.Arithmetic, ln.Ink)
		} else {
			x := ln.At.X
			for _, run := range ln.Runs {
				ink := ln.Ink
				if run.Alert {
					ink = ln.AlertInk
				}
				if ln.Shadow > 0 {
					f.DrawFlat(target, run.Text, x+ln.Shadow, ln.At.Y+ln.Shadow, messageShadowColor)
				}
				f.Draw(target, run.Text, x, ln.At.Y, ink)
				x += f.Advance(run.Text)
			}
		}
		if !ln.Dim.Empty() {
			dimDisabledRow(dst, ln.Dim, since)
		}
	}
}

// drawDialogParts paints a given dialog's parts over its frames: the edit
// field, the wells, the list, the buttons, the scroll bar, the lines and the
// answers, each read the same way for every value.
func drawDialogParts(dst *image.RGBA, f *text.Font, frames []*image.RGBA, s Dialog, l dialogLayout, pointer image.Point, pointerOK bool) {
	if l.Edit != nil {
		var label func(image.Point)
		if line := l.Edit.Line; line != nil && f != nil {
			label = func(at image.Point) {
				ln := *line
				ln.At = at
				drawDialogLines(dst, f, []dialogLine{ln})
			}
		}
		drawEditField(dst, l.Edit.Field, label)
	}
	for _, w := range l.Wells {
		drawEditField(dst, w, nil)
	}
	if !l.RowFill.Empty() {
		darkenLevel(dst, l.RowFill, listSelectionLevel)
	}
	for _, b := range l.Bars {
		drawVScrollBar(dst, frames, b)
	}
	if p := l.Picker; p != nil {
		drawListBox(dst, f, frames, p.Box, p.List, p.Text, pointer, pointerOK)
	}
	for _, b := range l.Pushes {
		drawPushButton(dst, f, b)
	}
	if l.Bar != nil {
		art := frames
		if l.BarFrames != nil {
			art = l.BarFrames
		}
		bar := *l.Bar
		if l.BarLive {
			bar = bar.withPointer(pointer, pointerOK)
		}
		drawVScrollBar(dst, art, bar)
	}
	drawDialogLines(dst, f, l.Lines)
	for i, r := range l.Answers {
		answer := s.answer(i)
		inside := pointerOK && pointer.In(r)
		b := pushButton{Rect: r, Label: answer.Label, Hover: inside, Inside: inside, Focus: s.Focus == i+1,
			Disabled: answer.Disabled || answer.DisabledLook}
		if s.Latch != nil {
			b.Pressed = s.Latch.Pressed(i)
		}
		drawPushButton(dst, f, b)
	}
}

// dialogAnswer is one answer of a dialog: its label, and Disabled when the
// page sets it unable to act: drawn disabled, its press refused; DisabledLook
// only draws it dark while its press still acts.
type dialogAnswer struct {
	Label        string
	Disabled     bool
	DisabledLook bool
}

// String is the answer's label.
func (a dialogAnswer) String() string { return a.Label }

// dialogAnswers are enabled answers with labels.
func dialogAnswers(labels ...string) []dialogAnswer {
	out := make([]dialogAnswer, len(labels))
	for i, label := range labels {
		out[i].Label = label
	}
	return out
}

// answerLabels are the answers' labels in order, nil for none.
func answerLabels(answers []dialogAnswer) []string {
	if len(answers) == 0 {
		return nil
	}
	out := make([]string, len(answers))
	for i, a := range answers {
		out[i] = a.Label
	}
	return out
}

// answer is answer i, the zero answer past the dialog's answers.
func (s Dialog) answer(i int) dialogAnswer {
	if i < 0 || i >= len(s.Answers) {
		return dialogAnswer{}
	}
	return s.Answers[i]
}

// drawDialog lays s out and paints it over dst with no pointer: the one
// layout and the one painter for a value whose parts are given.
func drawDialog(dst *image.RGBA, f *text.Font, s Dialog) {
	paintDialog(dst, f, nil, s, layoutDialog(s, f), image.Point{}, false)
}

// paintDialog is the one dialog painter: the frames, the portrait pane, then
// the parts.
func paintDialog(dst *image.RGBA, f *text.Font, frames []*image.RGBA, s Dialog, l dialogLayout, pointer image.Point, pointerOK bool) {
	if dst == nil {
		return
	}
	for _, fr := range l.Frames {
		if fr.Body {
			drawFrameBody(dst, fr.Spec)
		} else {
			drawFrame(dst, fr.Spec)
		}
	}
	if !l.Portrait.Empty() {
		s.styleRow().portrait(dst, s, s.Face)
	}
	drawDialogParts(dst, f, frames, s, l, pointer, pointerOK)
}

// layoutDialog is the one dialog layout. It stands the window (window), then
// runs every placement step in one order, each placing its part only where
// the value names it: the frame, the answers, the text box, the list, the
// title, the buttons and reply rows, the list's rows, heads, hint and bar,
// the text lines and the body text with its bar.
func layoutDialog(s Dialog, f *text.Font) dialogLayout {
	b := s.window(f)
	l := dialogLayout{Rect: b, Body: b, Frames: s.Frames, Lines: s.Lines, Bar: s.Bar, Picker: s.Picker, Portrait: s.Portrait,
		LinePitch: s.LinePitch, Answers: s.answerRects(b), HeadLift: s.HeadLift}
	if l.Frames == nil {
		l.Frames = []dialogFrame{s.windowFrame(b)}
	}
	if s.Edit != nil {
		e := *s.Edit
		e.Field.Rect = e.Field.Rect.Add(b.Min)
		l.Edit = &e
	}
	if s.TextWidth > 0 {
		x, bottom := b.Min.X+cmp.Or(s.TextBoxLeft, (b.Dx()-s.TextWidth)/2), b.Max.Y
		if len(l.Answers) > 0 {
			bottom = l.Answers[0].Min.Y
		}
		l.Text = image.Rect(x, b.Min.Y+s.TextTop, x+s.TextWidth, bottom)
	}
	var others []listBox
	var heads []image.Point
	if s.listed() {
		placeDialogList(&l, s, f)
		others, heads = splitNoticeLists(&l, len(s.Heads))
	}
	if top, ok := s.titleTop(); ok {
		l.HeadingBox = image.Rect(b.Min.X+8, b.Min.Y+top, b.Max.X-8, b.Min.Y+top+24)
	}
	placeDialogButtons(&l, s)
	if f == nil {
		return l
	}
	display := dialogDisplayOf(s)
	if !l.HeadingBox.Empty() {
		title := townShellTitleLine(f, display(s.Title), l.HeadingBox)
		if s.TitleLeft {
			title.At.X = b.Min.X + s.Text.Min.X
		}
		l.Lines = append(l.Lines, inkedLine(title, s.TitleInk))
	}
	if s.listed() {
		placeDialogListRows(&l, s, f, others, heads)
	}
	if !l.Text.Empty() {
		placeDialogTextLines(&l, s, f)
	}
	if !s.Text.Empty() {
		layoutNoticeBody(&l, s, f, s.styleRow())
	}
	return l
}

// window is the dialog's window: a box is a window whose panel is the box at
// the design origin, as large as the box; a window of ShapeSize, or Window,
// stands centred on Panel; a list window of neither is Panel less
// noticeWindowInset. FitHeight gives a ShapeSize text window the body height
// its wrapped lines need under font f.
func (s Dialog) window(f *text.Font) image.Rectangle {
	panel, size := s.Panel, cmp.Or(s.ShapeSize, s.Window)
	if s.FitHeight && size.X > 0 {
		n := 1
		if f != nil {
			n = 0
			display := dialogDisplayOf(s)
			for _, row := range s.Runs {
				n += len(noticeRowLines(f, row, s.TextWidth, 0, display))
			}
			n = max(n, 1)
		}
		size.Y = dialogSnapBaseH + (96+s.LinePitch*n)/dialogSnapTileH*dialogSnapTileH - dialogShadowBand
	}
	if panel.Empty() {
		panel, size = image.Rectangle{Max: s.Box.Size()}, s.Box.Size()
	}
	if size == (image.Point{}) {
		return panel.Inset(noticeWindowInset)
	}
	at := panel.Min.Add(panel.Size().Sub(size).Div(2))
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

// listed reports a list window: a window over Panel with no ShapeSize.
func (s Dialog) listed() bool { return !s.Panel.Empty() && s.ShapeSize == (image.Point{}) }

// answerRects places the answers in window b: AnswerSize, AnswerGap apart
// and AnswerBottom above its bottom, or noticeOK-sized, a window margin apart
// and 12 above it when AnswerSize is unset. A list window keeps its first
// answer's place with no answers, as its list and hint end above it.
func (s Dialog) answerRects(b image.Rectangle) []image.Rectangle {
	n := len(s.Answers)
	if s.listed() {
		n = max(n, 1)
	}
	if n == 0 {
		return nil
	}
	if s.AnswerSize == (image.Point{}) {
		return noticeAnswers(b, image.Pt(noticeOKWidth, noticeOKHeight), noticeWindowMargin, 12, n)
	}
	if s.AnswerLeft != 0 {
		// The row's box: noticeAnswers centres the row in it.
		b.Min.X += s.AnswerLeft
		b.Max.X = b.Min.X + n*s.AnswerSize.X + (n-1)*s.AnswerGap
	}
	return noticeAnswers(b, s.AnswerSize, s.AnswerGap, s.AnswerBottom, n)
}

// titleTop is the title box's offset below the window's top, when the value
// has a title or is a list window: TitleTop when set, else 52 above ListTop
// when that is set (the title's line 40 pixels above the first list row),
// else 10.
func (s Dialog) titleTop() (int, bool) {
	if s.Title == "" && !s.listed() {
		return 0, false
	}
	switch {
	case s.TitleTop != 0:
		return s.TitleTop, true
	case s.ListTop != 0:
		return s.ListTop - 52, true
	}
	return 10, true
}

// windowFrame is the frame of a dialog with no given frames over window b:
// b less the style's shadow band; the art's body with the backdrop's pixel
// format when the style's shadows fall on the scene; the value's Fill and
// Border when the art is not whole and they are set; the bare window
// otherwise.
func (s Dialog) windowFrame(b image.Rectangle) dialogFrame {
	inset := s.shadowBand()
	body := image.Rect(b.Min.X, b.Min.Y, b.Max.X-inset, b.Max.Y-inset)
	if !s.Frame.valid() && (s.Fill != color.RGBA{} || s.Border != color.RGBA{}) {
		return dialogFrame{Spec: panelFrame(body, s.Fill, s.Border)}
	}
	spec := windowFrame(body, s.Frame)
	if !s.Frame.valid() || !s.shadowsOnScene() {
		return dialogFrame{Spec: spec}
	}
	spec.Policy = s.DialogueBackdrop
	spec.Policy.FrameClipped = false
	return dialogFrame{Spec: spec, Body: true}
}

// placeDialogList places a list window's list and hint between its title
// and its first answer: ListTop (40 unless set) below the window's top,
// ListMargin (a window margin unless set) in from its sides, ListRows rows
// when set (with heads, one more and a row higher, the heads' row), else as
// many as fit above the hint.
func placeDialogList(l *dialogLayout, s Dialog, f *text.Font) {
	b, answer := l.Rect, l.Answers[0]
	m := cmp.Or(s.ListMargin, noticeWindowMargin)
	top, rows := b.Min.Y+cmp.Or(s.ListTop, 40), s.ListRows
	pitch := newListBox(image.Rect(0, 0, 1, 0), 1, f).Pitch
	switch {
	case rows > 0 && len(s.Heads) > 0:
		top, rows = top-pitch, rows+1
	case rows == 0:
		hintHeight := noticeHintLines * (listFallbackPitch - listPitchExtra + 1)
		if f != nil && f.Height() > 0 {
			hintHeight = noticeHintLines * (f.Height() + 1)
		}
		rows = max((answer.Min.Y-8-hintHeight-8-listBottomExtra-top)/pitch, 1)
	}
	l.List = newListBox(image.Rect(b.Min.X+m, top, b.Max.X-m-widgetSpriteSize-s.ListBarGap, top), rows, f)
	l.List.BarGap = s.ListBarGap
	l.Hint = image.Rect(b.Min.X+m, l.List.Rect.Max.Y+8, b.Max.X-m, answer.Min.Y-4)
}

// noticeStyleRow is what a notice style sets for the layout and the painter,
// as frameRow is for a frame kind: the line rule and what its visible lines
// trim, the justified paragraphs, indent and flat shadow of a body line, the
// button ramp, the band kept inside the box for the frame's shadows, the
// default body ink, whether the second button is drawn, whether a disabled
// first button refuses a press, and the portrait pane's procedure.
type noticeStyleRow struct {
	rule       lineRule
	trim       string
	paragraphs bool
	indent     int
	textShadow int
	ramp       pushButtonRamp
	inset      int
	ink        color.RGBA
	secondary  bool
	refuseOff  bool
	portrait   func(*image.RGBA, Dialog, *image.RGBA)
}

var noticeStyles = [...]noticeStyleRow{
	NoticeStylePlain: {rule: noticeRule, secondary: true, portrait: drawPlainPortrait},
	NoticeStyleDialogue: {rule: dialogueRule, trim: " \t", paragraphs: true, indent: dialogueIndent, textShadow: dialogueTextShadow,
		ramp: pushButtonDialogue, inset: noticeShadow, ink: dialogueInk, refuseOff: true, portrait: drawDialoguePortrait},
}

// shadowBand is the band kept inside the box for the frame's shadows: the
// style's and the value's own.
func (s Dialog) shadowBand() int { return s.styleRow().inset + s.FrameInset }

// shadowsOnScene reports a notice whose frame's shadows fall on the scene
// under its box: one that keeps a band for them (DLG-PANEL-035,
// R2-ENGINE-1302). A notice without a band casts none inside its box.
func (s Dialog) shadowsOnScene() bool { return s.shadowBand() > 0 }

// sceneShadowFrame is the frame whose shadows a notice at at casts on the
// scene, in scene coordinates.
func (s Dialog) sceneShadowFrame(at image.Point, policy DialogueBackdrop) frameSpec {
	band := s.shadowBand()
	return s.Frame.dialogueFrame(image.Rectangle{Max: s.Box.Size().Sub(image.Pt(band, band))}.Add(at), policy)
}

// styleRow is the value's row of noticeStyles; an unknown style is plain.
func (s Dialog) styleRow() noticeStyleRow {
	if int(s.Style) < len(noticeStyles) {
		return noticeStyles[s.Style]
	}
	return noticeStyles[NoticeStylePlain]
}

// placeDialogButtons places the box's buttons as pushes in the style's ramp:
// Button, SecondaryButton when the style draws it, then the reply rows, then
// the given pushes.
func placeDialogButtons(l *dialogLayout, s Dialog) {
	row, state := s.styleRow(), s.ButtonState
	if !s.Button.Empty() {
		l.Pushes = append(l.Pushes, pushButton{Rect: s.Button, Label: s.ButtonLabel, Ramp: row.ramp, Hover: state.Hover,
			Pressed: state.Pressed, Inside: state.Inside, Disabled: state.Disabled, Focus: s.Focus == 1, Policy: s.DialogueBackdrop})
	}
	if second := s.SecondaryState; row.secondary && !s.SecondaryButton.Empty() {
		l.Pushes = append(l.Pushes, pushButton{Rect: s.SecondaryButton, Label: s.SecondaryButtonLabel, Ramp: row.ramp, Hover: second.Hover,
			Pressed: second.Pressed, Inside: second.Inside, Disabled: s.SecondaryDisabled, Focus: s.Focus == 2, Policy: s.DialogueBackdrop})
	}
	for i, r := range s.ReplyRows {
		label := ""
		if i < len(s.Replies) {
			label = s.Replies[i]
		}
		off := i < len(s.ReplyOff) && s.ReplyOff[i]
		lit := s.ReplyLit == i+1 && !off
		l.Pushes = append(l.Pushes, pushButton{Rect: r, Label: label, Literal: true, LabelLeft: replyRowInset, Ramp: row.ramp,
			Hover: lit, Pressed: s.ReplyHeld == i+1 && !off, Inside: lit, Disabled: off, Policy: s.DialogueBackdrop})
	}
	l.Pushes = append(l.Pushes, s.Pushes...)
}

// layoutNoticeBody lays out the body text and the scroll bar beside it: the
// lines of Body by the style's rule, from FirstLine, as many as Text holds.
func layoutNoticeBody(l *dialogLayout, s Dialog, f *text.Font, row noticeStyleRow) {
	pitch := f.Height() + s.Pitch
	if pitch <= 0 {
		return
	}
	lines := dialogueLinesOf(row.rule, f, s.Body, s.Text.Dx())
	total, visible := len(lines), max(s.Text.Dy()/pitch, 0)
	first := min(max(s.FirstLine, 0), max(total-visible, 0))
	lines = lines[first:]
	if visible < len(lines) {
		lines = lines[:visible]
	}
	if !s.Scrollbar.Empty() {
		bar := lineBar(s.Scrollbar, first, total, visible)
		bar.TopHot, bar.BottomHot = s.ScrollbarTopHot, s.ScrollbarBottomHot
		l.Bar = &bar
		if s.Frame != nil {
			l.BarFrames = s.Frame.helpScroll
		}
	}
	ink := s.TextColor
	if row.ink.A != 0 {
		ink = row.ink
		if s.Ink.A != 0 {
			ink = s.Ink
		}
	}
	for i, ln := range lines {
		x, width := s.Text.Min.X, s.Text.Dx()
		if ln.indent {
			x, width = x+row.indent, width-row.indent
		}
		if s.CenterText {
			x += (width - f.Advance(ln.visible())) / 2
		}
		l.Lines = append(l.Lines, dialogLine{Runs: []inkRun{{Text: ln.visible()}}, At: image.Pt(x, s.Text.Min.Y+i*pitch), Ink: ink,
			Shadow: row.textShadow, Justify: row.paragraphs && ln.justify, Width: width, Origin: s.Box.Min.X, Arithmetic: s.DialogueArithmetic})
	}
}

// placeDialogListRows fills a list window: the heads, the empty lists'
// wells and bars (or a frame per row when ListRows is set), the rows of
// Runs from Top and of Lists, the hint, the list's well and its live bar.
func placeDialogListRows(l *dialogLayout, s Dialog, f *text.Font, others []listBox, heads []image.Point) {
	display := dialogDisplayOf(s)
	lines := noticeWindowLines(s, f, *l)
	top := min(max(s.Top, 0), noticeMaxTop(len(lines), l.List.Rows))
	l.TopClamped = top
	for i, at := range heads {
		head := dialogLine{Runs: []inkRun{{Text: display(s.Heads[i])}}, At: at, Ink: townShellText}
		if i < len(s.HeadInks) {
			head = inkedLine(head, s.HeadInks[i])
		}
		l.Lines = append(l.Lines, head)
	}
	for _, o := range others {
		l.Wells = append(l.Wells, listWell(o))
		l.Bars = append(l.Bars, lineBar(o.Bar(), 0, 0, 0))
	}
	if s.ListRows > 0 {
		// Each row is its own frame in place of the lists' wells.
		l.Wells = l.Wells[:0]
		for _, box := range append([]listBox{l.List}, others...) {
			for i := range box.Rows {
				r := box.Row(i)
				l.Wells = append(l.Wells, editField{Rect: image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y-1)})
			}
		}
		if s.HasSelectedRow && s.SelectedRow >= 0 && s.SelectedRow < l.List.Rows {
			r := l.List.Row(s.SelectedRow)
			// The frame's top line and right edge stay lit.
			l.RowFill = image.Rect(r.Min.X, r.Min.Y+1, r.Max.X-1, r.Max.Y-1)
		}
	}
	for i := 0; i < l.List.Rows && top+i < len(lines); i++ {
		ln := lines[top+i]
		r, ink := l.List.Row(i), cmp.Or(s.TextInk, listRowInk)
		if s.HasSelectedRow && s.RowUnlit && i == s.SelectedRow {
			ink = listUnlitInk
		}
		l.Lines = append(l.Lines, dialogLine{Runs: ln.runs, At: image.Pt(r.Min.X+listTextX+ln.indent, r.Min.Y+listTextY),
			Clip: r.Inset(1), Ink: ink, AlertInk: noticeAlertInk})
	}
	for i, box := range others {
		if i >= len(s.Lists) {
			break
		}
		for j, row := range s.Lists[i] {
			if j >= box.Rows {
				break
			}
			r := box.Row(j)
			l.Lines = append(l.Lines, dialogLine{Runs: row, At: image.Pt(r.Min.X+listTextX, r.Min.Y+listTextY),
				Clip: r.Inset(1), Ink: cmp.Or(s.TextInk, listRowInk), AlertInk: noticeAlertInk})
		}
	}
	for i, line := range noticeFlowLines(f, display(s.Hint), l.Hint.Dx()) {
		if i >= noticeHintLines {
			break
		}
		l.Lines = append(l.Lines, dialogLine{Runs: []inkRun{{Text: line}}, At: image.Pt(l.Hint.Min.X, l.Hint.Min.Y+i*(f.Height()+1)), Ink: townShellText})
	}
	if s.ListRows == 0 {
		l.Edit = &dialogEdit{Field: listWell(l.List)}
	}
	bar := lineBar(l.List.Bar(), top, len(lines), l.List.Rows)
	l.Bar, l.BarLive = &bar, true
}

// placeDialogTextLines sets the rows of Runs in the text box, one every
// LinePitch pixels while a line fits, each centred or, with TextLeft, at
// the box's left edge.
func placeDialogTextLines(l *dialogLayout, s Dialog, f *text.Font) {
	for i, ln := range noticeWindowLines(s, f, *l) {
		y := l.Text.Min.Y + i*l.LinePitch
		if y+f.Height() > l.Text.Max.Y {
			break
		}
		width := 0
		for _, run := range ln.runs {
			width += f.Advance(run.Text)
		}
		x := (l.Text.Min.X+l.Text.Max.X)/2 - width/2
		if s.TextLeft {
			x = l.Text.Min.X
		}
		l.Lines = append(l.Lines, dialogLine{Runs: ln.runs, At: image.Pt(x, y), Ink: cmp.Or(s.TextInk, townShellText), AlertInk: noticeAlertInk})
	}
}

// splitNoticeLists parts a list window's list into n lists side by side, a
// window margin apart and one row lower so each head stands in that row:
// l.List becomes the first, the others are returned with every head's point.
func splitNoticeLists(l *dialogLayout, n int) (others []listBox, heads []image.Point) {
	if n < 1 {
		return nil, nil
	}
	full := l.List
	left := full.Rect.Min.X
	width := (full.Bar().Max.X - left - (n-1)*noticeWindowMargin) / n
	for i := range n {
		x := left + i*(width+noticeWindowMargin)
		heads = append(heads, image.Pt(x, full.Rect.Min.Y+listTextY-l.HeadLift))
		box := listAtPitch(image.Rect(x, full.Rect.Min.Y+full.Pitch, x+width-widgetSpriteSize-l.List.BarGap, full.Rect.Max.Y), max(full.Rows-1, 1), full.Pitch)
		box.BarGap = full.BarGap
		if i == 0 {
			l.List = box
		} else {
			others = append(others, box)
		}
	}
	return others, heads
}

// inkedLine is ln in ink, or as it is when ink is unset.
func inkedLine(ln dialogLine, ink color.RGBA) dialogLine {
	if ink.A != 0 {
		ln.Ink = ink
	}
	return ln
}

// townShellTitleLine is a line standing where drawTownShellText stands it.
func townShellTitleLine(f *text.Font, s string, r image.Rectangle) dialogLine {
	shown, at, ok := townShellTextLayout(f, s, r)
	if !ok {
		return dialogLine{}
	}
	return dialogLine{Runs: []inkRun{{Text: shown}}, At: at, Ink: loadSelectedText}
}

// dialogDisplayOf is the description's Display, or the identity.
func dialogDisplayOf(s Dialog) func(string) string {
	if s.Display != nil {
		return s.Display
	}
	return func(t string) string { return t }
}

// noticeWindowLines wraps every run row of a window to the list's text width,
// or a text window's width with no indent.
func noticeWindowLines(s Dialog, f *text.Font, l dialogLayout) []noticeLine {
	width, indent := l.List.Rect.Dx()-2*listTextX, noticeWrapIndent
	if l.LinePitch > 0 {
		width, indent = l.Text.Dx(), 0
	}
	display := dialogDisplayOf(s)
	var out []noticeLine
	for _, row := range s.Runs {
		out = append(out, noticeRowLines(f, row, width, indent, display)...)
	}
	return out
}
