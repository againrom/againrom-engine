package ui

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
)

// The notice: one box of text drawn over the map screen.
//
// THERE IS ONE MECHANISM AND NOT TWO. A mission's dialogue and a mission's
// ending are both a box of text over the map with the same three ways to
// dismiss it, and in the original the ending reuses the script's own window
// message with a sentinel value. So this file holds one layout type, one
// wrap, one composition and one input path; the kinds differ in their
// geometry, their colours and their words, all of which are values of the
// layout below.
//
// EVERYTHING HERE IS A FUNCTION OF ITS ARGUMENTS, exactly as the panel's
// composition is: nothing reads viewer state, a clock, a file or a device,
// and the picture is composed into a plain in-memory image. What is on
// screen and what a test asserts are then the same pixels.
//
// NOTHING HERE NAMES A SIMULATION TYPE. What crosses into this package is a
// string and a kind; what crosses out is a destination and a message. That is
// the same rule every other seam out of this tier keeps.

// NoticeKind is which notice surface a box is. It is an integer and not a
// pair of booleans so that the seam carries one value, and the zero value is the
// dialogue because that is the ordinary case.
type NoticeKind uint8

const (
	// NoticeDialogue is one part of a mission's event text.
	NoticeDialogue NoticeKind = 0
	// NoticeOutcome is the legacy single-button outcome surface. Campaign
	// outcomes use the explicit success and failure kinds below.
	NoticeOutcome NoticeKind = 1
	// NoticeSuccess is the campaign-success panel. Unlike a failure outcome,
	// it offers the two decoded choices Victory and Continue.
	NoticeSuccess NoticeKind = 2
	// NoticeFailure is terminal campaign loss (MISSION-DEFEAT-046).
	NoticeFailure NoticeKind = 3
)

// noticeKindRow is what a notice kind sets for its behaviour, as
// noticeStyleRow does for its paint: whether it is a dialogue page (counted
// for the backdrop, owning the pointer, drawn with replies), whether it is the
// terminal loss that holds its input gate, the actions Return, Escape and the
// second button take, and the controls the headless driver names by word.
type noticeKindRow struct {
	dialogue, terminal bool
	enter, escape      NoticeAction
	second             NoticeAction
	// controls are the headless words of the panel's buttons, by lower-case
	// word; a panel with none is not driven by word. secondGated words the
	// second button's word only while the layout leaves it enabled.
	controls    []noticeControl
	secondGated bool
	// choices marks a two-button page: Tab and the arrows move the focus,
	// Return presses the focused button and a button answers the letter after
	// the tilde in its caption; one without a tilde answers none (MENU-656).
	choices bool
}

// noticeControl is one word the headless driver names and the button it
// presses: the second button when second is set, else the first.
type noticeControl struct {
	word   string
	second bool
}

var noticeKinds = [...]noticeKindRow{
	NoticeDialogue: {dialogue: true, enter: NoticeAdvance, escape: NoticeAdvance, second: NoticeContinue},
	NoticeOutcome:  {enter: NoticeAdvance, escape: NoticeAdvance, second: NoticeContinue},
	NoticeSuccess: {enter: NoticeVictory, escape: NoticeContinue, second: NoticeContinue, choices: true,
		controls: []noticeControl{{"victory", false}, {"continue", true}}},
	NoticeFailure: {terminal: true, enter: NoticeExitMain, escape: NoticeLoadGame, second: NoticeLoadGame, secondGated: true, choices: true,
		controls: []noticeControl{{"exit to main menu", false}, {"load game", true}}},
}

// row is the kind's row; an unknown kind behaves as the outcome surface.
func (k NoticeKind) row() noticeKindRow {
	if int(k) < len(noticeKinds) {
		return noticeKinds[k]
	}
	return noticeKinds[NoticeOutcome]
}

// NoticeStyle is how a layout is painted. The zero value is the plain notice
// every fixture and the outcome surfaces use; the dialogue style is the
// original's dialogue panel.
type NoticeStyle uint8

const (
	// NoticeStylePlain paints a filled, bordered box with ragged text and a
	// filled, bordered button.
	NoticeStylePlain NoticeStyle = 0
	// NoticeStyleDialogue paints the dialogue panel: the nine-piece frame with
	// its shadow band, the portrait surface, the bevelled button and text laid
	// out by paragraph, justified and drawn with a flat shadow (`DLG-PANEL-035`,
	// `DLG-PORTRAIT-036`, `DLG-BUTTON-039`, `DLG-LINE-038`).
	NoticeStyleDialogue NoticeStyle = 1
)

// NoticeAction is the player's decision at an open notice. NoticeAdvance is
// the single-button dialogue/failure action and is also the zero-value default
// used by older headless callers. A success panel resolves that default to its
// initially focused Victory button.
type NoticeAction uint8

const (
	NoticeAdvance NoticeAction = iota
	NoticeVictory
	NoticeContinue
	NoticeExitMain
	NoticeLoadGame
	// NoticeAbandon leaves the running mission without victory for the town it
	// was entered from. A mod's in-game menu entry asks for it.
	NoticeAbandon
	// NoticeRestart reopens the running mission from its entry point.
	NoticeRestart
	// NoticeReply1 to NoticeReply4 choose the reply of that number on a
	// dialogue page that offers replies.
	NoticeReply1
	NoticeReply2
	NoticeReply3
	NoticeReply4
	// NoticeLeave leaves a multiplayer session's map for the main menu.
	NoticeLeave
	// NoticeChangeMap is the game menu's Change Map on a session's map.
	NoticeChangeMap
)

// NoticeDest is where advancing a notice sends the front-end. It is the
// integer half of the advance seam.
//
// The zero value is "stay", which is what an advance that only paged a dialogue
// answers, so a seam that decides nothing cannot accidentally navigate.
type NoticeDest int

const (
	// NoticeStay leaves the map screen exactly where it is.
	NoticeStay      NoticeDest = 0
	NoticeToMenu    NoticeDest = 1
	NoticeToMapList NoticeDest = 2
	// NoticeToMission opens a successor mission directly onto its own map
	// screen — the campaign's own advance. It is APPENDED rather than
	// inserted, for MapAdvance's own reason: no existing value's meaning moves.
	//
	// THE PAYLOAD IS AN OPENER AND NOT A NUMBER. This package cannot name a
	// mission — MapLoader is keyed by row index, not by number — so what
	// crosses beside this destination is the MapOpener the far side already
	// built for it: the same shape OpenMission and the generation screen's own
	// door already accept, rather than a second loader keyed by mission with
	// its own rules about what it opens with. A nil opener or one that fails is
	// answered on the map list, never on a torn-down map screen; this value
	// alone never says which.
	NoticeToMission NoticeDest = 3

	// NoticeToTown returns to the town — where a mission ends once the
	// campaign has reached one. It is APPENDED rather than inserted, for the
	// reason NoticeToMission was: no existing value's meaning moves.
	//
	// IT CARRIES NO PAYLOAD BEYOND THE SENTENCE. The town is a screen the
	// front-end already holds — installed once, and standing whether a
	// mission is running or not — so unlike a successor's map there is
	// nothing to open and no opener to carry. The MapOpener beside it is
	// nil on this destination and is not read.
	//
	// A completed campaign mission can return here. Failure cannot.
	NoticeToTown NoticeDest = 4
	// NoticeToLoad keeps the terminal mission behind the save selection panel.
	NoticeToLoad   NoticeDest = 5
	NoticeToEnding NoticeDest = 6
	// NoticeToMapChoice ends a multiplayer host's map on the map choice, its
	// first row selected (R2-ENGINE-5857).
	NoticeToMapChoice NoticeDest = 7
	// NoticeToSession ends a session's map on Create or Join Game over the
	// character list, the session's character row selected.
	NoticeToSession NoticeDest = 8
)

func (l Dialog) WithDialogueButtonState(state DialogueButtonState) Dialog {
	l.ButtonState = state
	return l
}

func (l Dialog) WithDialogueBackdrop(policy DialogueBackdrop) Dialog {
	l.DialogueBackdrop = policy
	return l
}

// WithPortrait is l resolved for one of the window's two shapes: the text
// rectangle set to the applicable one, and the pane emptied when there is not
// one.
//
// IT IS A VALUE AND NOT A MUTATION. The caller holds the layout that carries
// both shapes and gets back the one this window is; nothing about the stored
// layout changes, so two viewers showing opposite shapes cannot reach each
// other.
//
// Asking for a pane of a layout that HAS none — the outcome notice's — yields
// the layout unchanged rather than a window with an empty text rectangle. That
// is what makes "this kind of notice has no portrait" a property of its own
// value instead of a test at every reader.
func (l Dialog) WithPortrait(on bool) Dialog {
	if !on || l.Portrait.Empty() {
		l.Portrait = image.Rectangle{}
		return l
	}
	if !l.TextBesidePortrait.Empty() {
		l.Text = l.TextBesidePortrait
	}
	return l
}

// WithBody is l resolved for body s. With GrowText, each wrapped line past
// what Text holds adds one pitch to Text, to the box's height and to the top
// of every button below the text; a box that then crosses the design space's
// bottom edge moves up, and the growth stops at the design space's height.
// A body that fits, and a layout without GrowText, keep l unchanged.
func (l Dialog) WithBody(f *text.Font, s string) Dialog {
	if !l.GrowText || f == nil {
		return l
	}
	pitch := f.Height() + l.Pitch
	if pitch <= 0 {
		return l
	}
	if l.Fit != (pageFit{}) {
		return l.fitPage(f, s)
	}
	more := len(noticeBodyLines(l, f, s, 0)) - max(0, l.Text.Dy()/pitch)
	more = min(more, (frame.H-l.Box.Dy())/pitch)
	if more <= 0 {
		return l
	}
	grow, below := more*pitch, l.Text.Max.Y
	l.Text.Max.Y += grow
	if !l.Button.Empty() && l.Button.Min.Y >= below {
		l.Button = l.Button.Add(image.Pt(0, grow))
	}
	if !l.SecondaryButton.Empty() && l.SecondaryButton.Min.Y >= below {
		l.SecondaryButton = l.SecondaryButton.Add(image.Pt(0, grow))
	}
	l.Box.Max.Y += grow
	if over := l.Box.Max.Y - frame.H; over > 0 {
		l.Box = l.Box.Sub(image.Pt(0, over))
	}
	return l
}

// WithFaceWindow is l resolved for ONE SPEAKER: the window cut from that
// speaker's picture replaced by w, or left at the layout's own default when w
// has no area.
//
// IT IS WithPortrait'S OWN SHAPE for the second thing that varies per notice,
// and for the same reason: the stored layout carries what every speaker shares,
// the caller gets back the one this window is, and nothing about the stored
// value changes. Which of the two applies is decided by the RECORD — 48 of the
// 105 shipped ones state a window and the rest take the engine's default
// (`REG-NPC-089`) — so "this speaker states none" arrives here as the zero
// rectangle and needs no second field to say so.
func (l Dialog) WithFaceWindow(w image.Rectangle) Dialog {
	if w.Dx() > 0 && w.Dy() > 0 {
		l.PortraitWindow = w
	}
	return l
}

// The reply rows: a row is a push button of the reply's lines, each the
// font's height, plus replyRowPad, replyRowGap below the one above it and
// twice that below the body's last line; its words stand replyRowInset in
// from the left and wrap inside the row. The box grows by replyBoxStep, the
// height step the original's panel constructor snaps a panel to
// (DLG-PANEL-035), and stays centred.
const (
	replyRowPad   = 9
	replyRowGap   = 2
	replyRowInset = 6
	replyBoxStep  = 64
	// MaxReplies is the most replies a dialogue page offers.
	MaxReplies = 4
)

// WithReplies is l resolved for a page that offers replies. Two to MaxReplies
// replies take the button's place: one row each across the text column,
// under the body's last line, the text rectangle cut to the lines above
// them, and the box grown in whole steps until the button's bottom margin
// stands below the last row. Fewer than two replies keep l, whose button is
// the one reply. Replies holds each row's numbered words, wrapped, one line
// per line feed. The rows are ReplyRows: the painter and the hit test both
// read them.
func (l Dialog) WithReplies(f *text.Font, body string, replies []string, off []bool, lit int) Dialog {
	if f == nil || f.Height()+l.Pitch <= 0 {
		return l
	}
	pitch := f.Height() + l.Pitch
	return l.withReplyRows(f, min(len(noticeBodyLines(l, f, body, 0)), max(l.Text.Dy()/pitch, 0)), replies, off, lit)
}

// withReplyRows is WithReplies for a body that shows shown lines: the box the
// reply rows make under that many lines. The fit measure asks it for the box
// each line count would give.
func (l Dialog) withReplyRows(f *text.Font, shown int, replies []string, off []bool, lit int) Dialog {
	if len(replies) < 2 || len(replies) > MaxReplies || f == nil || l.Button.Empty() {
		return l
	}
	pitch := f.Height() + l.Pitch
	if pitch <= 0 {
		return l
	}
	l.Text.Max.Y = l.Text.Min.Y + shown*pitch
	margin := l.Box.Dy() - l.Button.Max.Y
	row := l.styleRow()
	width := l.Text.Dx() - 2*replyRowInset
	y := l.Text.Max.Y + 2*replyRowGap
	l.ReplyRows = make([]image.Rectangle, len(replies))
	l.Replies = make([]string, len(replies))
	for i, reply := range replies {
		var lines []string
		for _, ln := range dialogueLinesOf(row.rule, f, strconv.Itoa(i+1)+". "+reply, width) {
			lines = append(lines, strings.TrimRight(ln.visible(), row.trim))
		}
		if len(lines) == 0 {
			lines = []string{strconv.Itoa(i+1) + "."}
		}
		l.Replies[i] = strings.Join(lines, "\n")
		h := len(lines)*f.Height() + replyRowPad
		l.ReplyRows[i] = image.Rect(l.Text.Min.X, y, l.Text.Max.X, y+h)
		y += h + replyRowGap
	}
	if grow := l.ReplyRows[len(replies)-1].Max.Y + margin - l.Box.Dy(); grow > 0 {
		grow = (grow + replyBoxStep - 1) / replyBoxStep * replyBoxStep
		l.Box.Max.Y += grow
		l.Box = l.Box.Sub(image.Pt(0, grow/2))
	}
	l.Button = image.Rectangle{}
	l.ReplyOff = off
	l.ReplyLit = lit
	return l
}

// The dialogue notice's geometry, in the design space at 640x480.
//
// THE PANEL IS DRAWN 488x232 AT (76,124), NOT AT THE 580x240 RECTANGLE ITS
// CONSTRUCTOR IS GIVEN: the constructor keeps only that rectangle's size, snaps
// it to the frame's tile grid and centres it on the screen (`DLG-PANEL-035`).
// The box is the drawn size. The frame body is its top-left 480x224 and the 8 px
// to the right and below are the shadow band.
//
// The child rectangles are panel-relative and are the constructor's own
// literals (`DLG-RECT-037`). THERE ARE TWO TEXT RECTANGLES AND NOT ONE: the
// text control is `128,36` WITH the portrait and `48,36` WITHOUT it, 300 and 380
// wide. Both are 135 tall, not the constructor's 136: the control recomputes its
// height from the 15 px font as seven 19 px rows plus 2, and at the 17 px pitch
// that shows seven lines. On both preserved roots every event file mentions a
// speaker, so the original always takes the portrait branch. The portrait child
// is `30,54-118,168` and the button `200,172-280,198`, the same in both shapes.
//
// They are written as origin-and-extent rather than as four edges because that
// is the form the composition uses, and the arithmetic is done once, here,
// rather than at the call sites.
const (
	noticeBoxX, noticeBoxY = 76, 124
	noticeBoxW, noticeBoxH = 488, 232

	// noticeShadow is the width of the shadow band right of and below the body.
	noticeShadow = 8

	noticeTextX, noticeTextY = 48, 36
	noticeTextW, noticeTextH = 380, 135

	noticeFaceTextX, noticeFaceTextY = 128, 36
	noticeFaceTextW, noticeFaceTextH = 300, 135

	noticePortraitX, noticePortraitY = 30, 54
	noticePortraitW, noticePortraitH = 88, 114

	noticeButtonX, noticeButtonY = 200, 172
	noticeButtonW, noticeButtonH = 80, 26

	// noticePitch is the claim's own default: the font's height plus two.
	noticePitch = 2
)

// The engine canvas crop maps to DIALOGUE-064's source request; the pane shows
// picture rows 8..99, or 96 rows from the record's own first one (ANIM-438).
const (
	noticeFaceAtX, noticeFaceAtY = 8, 7
	noticeFaceW, noticeFaceH     = 72, 96

	noticeFaceDefX, noticeFaceDefY = 36, 8
	noticeFaceDefH                 = 92
)

// NoticeFaceWindow is the window to cut from a speaker's picture when that
// speaker's own record STATES one: 72x96 with its top-left corner at (x, y) in
// the picture's own top-down pixels (`REG-NPC-089`, `REG-NPC-091`).
//
// IT IS EXPORTED BECAUSE THE TWO HALVES LIVE IN TWO TIERS. The origin is a
// registry value and reaches this package through ui.Dialogue; the 72x96 is an
// engine constant about this window and belongs beside the pane it is cut for,
// not beside the registry reader. A caller holding a record that states no
// origin hands over the zero rectangle instead, and the layout's own default
// stands.
//
// NOTHING HERE BOUNDS x OR y. `REG-NPC-089` gives the shipped domain as
// 0 <= X1 <= 88 and 0 <= Y1 <= 144 — the range that keeps the window inside a
// 160x240 picture — and a value outside it simply cuts a window that is partly
// or wholly off the picture, which draws as the pane's own ground. That is the
// same reading every other unresolvable address in this tier already gets.
func NoticeFaceWindow(x, y int) image.Rectangle {
	return image.Rect(x, y, x+noticeFaceW, y+noticeFaceH)
}

// SpeakerPortrait is the face a dialogue pane shows for a speaker: window cut
// from face, or the pane's own default window when window has no area, centred
// on a transparent square the pane's height on a side, so a list row or a
// field can draw it scaled down without stretching it. nil for a nil face.
func SpeakerPortrait(face *image.RGBA, window image.Rectangle) *image.RGBA {
	if face == nil {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, noticeFaceH, noticeFaceH))
	l := AuthoredDialogueLayout().WithFaceWindow(window)
	at, cut := noticeWindowAt(image.Pt((noticeFaceH-noticeFaceW)/2, 0), l.PortraitWindow, out.Bounds())
	drawPicture(out, face, at, cut, pictureOverBytes)
	return out
}

// AuthoredDialogueLayout is the dialogue notice this project ships: the
// original's dialogue panel, in the dialogue style.
//
// THE GEOMETRY AND THE PAINT ARE THE CLAIMS' where the style draws them
// (`DLG-PANEL-035`, `DLG-RECT-037`, `DLG-BUTTON-039`, `DLG-LINE-038`). The
// colours below are the plain style's and this project's own: the dialogue style
// reads none of them, but the save dialog is drawn from this value and keeps
// them, and a layout with no frame art falls back to the fill and border.
//
// It is handed out as a fresh value rather than held in a package variable, for
// the panel layout's own reason: a variable is writable from anywhere, and "two
// viewers show the same notice" would then be true by mutation rather than by
// design.
func AuthoredDialogueLayout() Dialog {
	d := authoredNotice(dialogueNoticeInks)
	d.Style = NoticeStyleDialogue
	d.Box = image.Rect(noticeBoxX, noticeBoxY, noticeBoxX+noticeBoxW, noticeBoxY+noticeBoxH)
	d.Text = image.Rect(noticeTextX, noticeTextY, noticeTextX+noticeTextW, noticeTextY+noticeTextH)
	d.Button = image.Rect(noticeButtonX, noticeButtonY, noticeButtonX+noticeButtonW, noticeButtonY+noticeButtonH)
	d.Portrait = image.Rect(noticePortraitX, noticePortraitY, noticePortraitX+noticePortraitW, noticePortraitY+noticePortraitH)
	d.TextBesidePortrait = image.Rect(noticeFaceTextX, noticeFaceTextY, noticeFaceTextX+noticeFaceTextW, noticeFaceTextY+noticeFaceTextH)
	d.PortraitAt = image.Pt(noticeFaceAtX, noticeFaceAtY)
	d.PortraitWindow = image.Rect(noticeFaceDefX, noticeFaceDefY, noticeFaceDefX+noticeFaceW, noticeFaceDefY+noticeFaceDefH)
	d.PortraitFill, d.PortraitBorder = color.RGBA{A: 0xff}, dialogueNoticeInks.edge
	return d
}

// noticeInks are a plain notice's colours; the box and its button share two.
type noticeInks struct{ box, button, edge, text color.RGBA }

var (
	dialogueNoticeInks = noticeInks{color.RGBA{0x10, 0x12, 0x18, 0xf2}, color.RGBA{0x1c, 0x1f, 0x28, 0xff}, color.RGBA{0x8a, 0x74, 0x46, 0xff}, color.RGBA{0xf2, 0xe6, 0xc4, 0xff}}
	outcomeNoticeInks  = noticeInks{color.RGBA{0x18, 0x10, 0x12, 0xf2}, color.RGBA{0x28, 0x1c, 0x1f, 0xff}, color.RGBA{0xc8, 0x9a, 0x3a, 0xff}, color.RGBA{0xff, 0xf0, 0xcc, 0xff}}
)

// authoredNotice is the one builder of the notices this project ships: the
// authored button, line pitch and inks; the caller sets the geometry.
func authoredNotice(inks noticeInks) Dialog {
	return Dialog{
		ButtonLabel: AuthoredNoticeButton, Pitch: noticePitch,
		Fill: inks.box, Border: inks.edge, TextColor: inks.text,
		ButtonFill: inks.button, ButtonBorder: inks.edge, ButtonText: inks.text,
	}
}

// The outcome notice's box, in the design space. EVERY NUMBER HERE IS OURS: the
// spec contracts the dialogue window's geometry and explicitly leaves the
// outcome's box size and placement to this project. It is centred horizontally
// in the design space and sits above the middle, so it does not land on the
// dialogue box it replaces.
const (
	outcomeBoxW, outcomeBoxH = 360, 110
	outcomeBoxX              = (frame.W - outcomeBoxW) / 2
	outcomeBoxY              = 150

	outcomeTextX, outcomeTextY = 24, 24
	outcomeTextW, outcomeTextH = outcomeBoxW - 2*outcomeTextX, 34

	outcomeButtonW, outcomeButtonH = 80, 26
	outcomeButtonX                 = (outcomeBoxW - outcomeButtonW) / 2
	outcomeButtonY                 = outcomeBoxH - outcomeButtonH - 16
)

// AuthoredOutcomeLayout is the outcome notice this project ships.
func AuthoredOutcomeLayout() Dialog {
	d := authoredNotice(outcomeNoticeInks)
	d.Box = image.Rect(outcomeBoxX, outcomeBoxY, outcomeBoxX+outcomeBoxW, outcomeBoxY+outcomeBoxH)
	d.Text = image.Rect(outcomeTextX, outcomeTextY, outcomeTextX+outcomeTextW, outcomeTextY+outcomeTextH)
	d.Button = image.Rect(outcomeButtonX, outcomeButtonY, outcomeButtonX+outcomeButtonW, outcomeButtonY+outcomeButtonH)
	d.GrowText = true
	return d
}

// AuthoredSuccessLayout is the success page: built 384x180 and snapped to
// 296x168, centred, with an 8 pixel shadow band (MENU-509). The page-relative
// text and buttons are the second game's on the same page (R2-ENGINE-1300);
// the paint remains authored.
func AuthoredSuccessLayout() Dialog {
	l := AuthoredOutcomeLayout()
	l.Box = newDialogGeometry(384, 180).Rectangle
	l.FrameInset = dialogShadowBand
	l.Text = image.Rect(40, 32, 232, 80)
	l.Button = image.Rect(40, 84, 248, 108)
	l.SecondaryButton = image.Rect(40, 108, 248, 132)
	l.ButtonLabel = AuthoredWords().MenuVictory
	l.SecondaryButtonLabel = AuthoredWords().OutcomeContinue
	return l
}

// AuthoredFailureLayout is the failure page: built 576x180 and snapped to
// 488x168, centred (MENU-509), its buttons at an eighth of the width from each
// side, 96 and 72 above the bottom (R2-ENGINE-1301). Labels and dispatch are
// MISSION-DEFEAT-046's; the text box and paint remain authored.
func AuthoredFailureLayout() Dialog {
	l := AuthoredSuccessLayout()
	l.Box = newDialogGeometry(576, 180).Rectangle
	w, h := l.Box.Dx(), l.Box.Dy()
	l.Text = image.Rect(40, 32, w-40, h-100)
	l.Button = image.Rect(w/8, h-96, 7*w/8, h-72)
	l.SecondaryButton = image.Rect(w/8, h-72, 7*w/8, h-48)
	l.ButtonLabel = AuthoredWords().MenuExitMain
	l.SecondaryButtonLabel = AuthoredWords().MenuLoad
	l.SecondaryDisabled = true
	return l
}

// AuthoredNoticeBackdrop is the alpha wash for menus, outcomes and custom notices.
func AuthoredNoticeBackdrop() color.RGBA {
	return color.RGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x30}
}

// SetNoticeBackdrop replaces the dim drawn over the map behind a notice.
func (v *Viewer) SetNoticeBackdrop(c color.RGBA) { v.noticeBackdrop = c; v.noticeBackdropCustom = true }

// noticeBackdrop is the rectangle to darken this frame and the colour to
// darken it with, or false for a frame that draws no dim at all.
//
// It decides EVERYTHING and the draw decides nothing, which is the shape the
// panel, the readout and the notice's own presentation already keep: the
// whole of what the dim's contract requires is then assertable with no
// window anywhere near it.
//
// THE GATE IS THE POPUP PREDICATE, which is the notice's own open test, font
// and all. A viewer that cannot draw a popup must not darken the map either
// — the player would be left looking at a dimmed map with no box on it and
// no way to un-dim it — and reading the predicate rather than the notice
// directly is what makes a popup added later dim the screen by raising one
// answer, with no second condition here to find and extend.
//
// A fully transparent backdrop draws nothing rather than drawing nothing
// visibly: the frame is then byte-identical to the frame before the dim existed,
// instead of merely looking like it.
//
// The dim covers the whole mission frame, the right column and the bottom
// band included; popupDim builds the rectangle.
func (v *Viewer) noticeBackdropOf() (image.Rectangle, color.RGBA, bool) {
	p, ok := v.popupDimPlanOf()
	return p.rect, p.colour, ok
}

// popupDimPlanOf is the popup dim plan of this frame, or false for no dim.
func (v *Viewer) popupDimPlanOf() (popupDimPlan, bool) {
	c := v.noticeBackdrop
	if v.menuBackdropUp() {
		c = v.menuBackdrop
	}
	// The documents sheet leaves the backdrop unchanged here. MENU-272 gives
	// it a gate of its own on simulation and drawing, no rule of dimming.
	if !v.NoticeOpen() && !v.menuUp {
		return popupDimPlan{}, false
	}
	return popupDim(image.Rect(0, 0, v.frameW, v.frameH), c)
}

// menuBackdropUp reports the menu profile's whole-frame backdrop: the menu is
// up and its profile names a visible colour.
func (v *Viewer) menuBackdropUp() bool { return v.menuUp && v.menuBackdrop.A != 0 }

// noticeFlowLines is s broken to width, in the font's own advance.
//
// THE RULE, and it has three parts that must be read together:
//
//   - a line is broken at the LAST BREAK BYTE THAT FITS;
//   - a single word wider than the whole width is broken WITHIN the word, at the
//     last byte that fits, because there is no other way to show it at all;
//   - the break byte itself is dropped, so no line begins with one.
//
// IT MEASURES WITH THE FONT'S ADVANCE and never with a character count. The
// atlas is proportional — every record carries its own pen advance — so a count
// would wrap short on a line of narrow letters and overflow on one of wide ones,
// and it would do it differently on either language's atlas.
//
// It is not clamped here. How many of these lines are DRAWN is the area's
// business and is decided by NoticeLayoutOf, so the count this returns is the
// count the text produced and a caller can see how much did not fit.
//
// A nil font, a font with no records, and a non-positive width all yield no
// lines: there is no advance to measure with and no width to measure against.
func noticeFlowLines(f *text.Font, s string, width int) []string {
	return noticeRule.plain(lineBox{Measure: inkedAdvanceOf(f), Width: width}, s)
}

// NoticeLayoutOf is the notice's picture as a list of lines, ALREADY CLAMPED
// to what its text area holds.
//
// The clamp is `min(height/pitch, line count)`, written here once. The
// original's text control has no scrollbar and moves its top line on PageUp,
// PageDown, Up and Down while it holds focus (DLG-WRAP-009); this box does not
// scroll (DIV-5477), so the lines past the area are not drawn.
func NoticeLayoutOf(l Dialog, f *text.Font, s string) []string {
	pitch := f.Height() + l.Pitch
	if pitch <= 0 {
		return nil
	}
	n := l.Text.Dy() / pitch
	if n <= 0 {
		return nil
	}
	return noticeBodyLines(l, f, s, n)
}

// noticeBodyLines is the lines l breaks s into, at most maxLines when that is set, at its text width, before any clamp:
// the dialogue style's paragraph wrap, or the plain wrap of NoticeLines. Every
// consumer that counts lines (the draw, the clamp, the pager) goes through it, so
// they cannot disagree about where a line ends.
func noticeBodyLines(l Dialog, f *text.Font, s string, maxLines int) []string {
	row := l.styleRow()
	lines := dialogueLinesOf(row.rule, f, s, l.Text.Dx())
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	if len(lines) == 0 {
		return nil
	}
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = strings.TrimRight(ln.visible(), row.trim)
	}
	return out
}

// RenderNotice composes a notice and returns it as a plain image, or nil when
// there is nothing to compose: no font, a font holding no record, or a box with
// no area.
//
// It is the exported face of the seam, exactly as RenderPanel is: given a
// layout, a font, a string and a picture it is a function of its arguments, with
// no viewer, window or graphics context anywhere near it.
//
// THE LAYOUT ARRIVES ALREADY RESOLVED. Which of the window's two shapes this is
// was settled by WithPortrait before the call, so nothing here tests for a
// speaker, a kind or a file: a pane is drawn when the layout has one, and that
// is the whole of the branch.
//
// face is the picture to stand in the pane, or nil for a pane with nothing in
// it. A face handed to a layout with no pane is drawn nowhere, because there is
// nowhere to draw it.
//
// NOTHING PAINTED LEAVES THE BOX, and no rectangle arithmetic of ours enforces
// that: the destination IS the box, so the font's own bounds test is what drops
// a line a layout placed outside it, and the pane's own draw is clipped by the
// destination it is drawn into.
func RenderNotice(l Dialog, f *text.Font, s string, face *image.RGBA) *image.RGBA {
	if f == nil || f.Height() <= 0 {
		return nil
	}
	box := l.Box.Size()
	if box.X <= 0 || box.Y <= 0 {
		return nil
	}
	img := image.NewRGBA(image.Rectangle{Max: box})
	l.Body, l.Face = s, face
	drawDialog(img, f, l)
	return img
}

// drawPlainPortrait is the plain style's pane: the pane and its picture, then
// the frame art's border over them.
func drawPlainPortrait(dst *image.RGBA, l Dialog, face *image.RGBA) {
	drawNoticePortrait(dst, l, face)
	l.Frame.DrawPortrait(dst, l.Portrait)
}

// drawNoticePortrait paints the speaker's pane inside the composed box: the
// pane's own frame first, then whatever picture was supplied, centred in it.
//
// THE FRAME IS PAINTED WHETHER OR NOT THERE IS A PICTURE, which is the whole of
// the difference between "this speaker's face could not be found" and "this
// window has no pane". Both would otherwise be a window with words and a button
// and nothing where the face goes, and only one of them is correct.
//
// THE PICTURE IS CLIPPED, never scaled. A face larger than the pane is cropped
// to it rather than resampled: this seam has no resampling rule of its own, and
// inventing one here would put the quality of a picture into the composition.
// Every pixel of the pane's frame outside the picture stays painted, so an
// undersized face reads as a face in a pane.
//
// IT IS ONE BLIT OF ONE WINDOW, and 0141 first drew it as a centred crop of the
// whole picture. The pane is 88x114 and every picture a speaker resolves to is
// 160x240 (`SPR256-PICT-043`), so something has to be cut, and the cut is the
// engine's own: a fixed 72x96 window taken at the speaker's `PortraitX1`/`Y1`
// and blitted to a fixed point inside the pane (`REG-NPC-089`, `REG-NPC-091`,
// and this file's own constants for what the point is measured from). The window
// arrives already resolved, exactly as the text rectangle does — WithFaceWindow
// settles which speaker's it is before the call, so nothing here reads a record.
//
// A WINDOW OFF THE PICTURE IS CUT, NOT REFUSED. The source is intersected with
// the picture's own bounds and whatever survives is drawn where it would have
// landed, so a partly-off window draws its overlapping part in place and a
// wholly-off one draws nothing — the pane's own ground, which is what every
// unresolvable address in this tier already reads as.
//
// IT COMPOSITES OVER THE PANE'S GROUND AND DOES NOT COPY IT: a composed figure
// is mostly transparent canvas. Under the window the ground is the frame's
// PortraitBack cut at the same window, as the original draws it;
// the black PortraitFill shows only where no backdrop reaches.
func drawNoticePortrait(dst *image.RGBA, l Dialog, face *image.RGBA) {
	p := l.Portrait
	fill := p
	if l.Frame != nil && l.Frame.Portrait != nil {
		fill = image.Rectangle{Min: p.Min.Add(l.PortraitAt), Max: p.Min.Add(l.PortraitAt).Add(image.Pt(noticeFaceW, noticeFaceH))}.Intersect(p)
	}
	for y := fill.Min.Y; y < fill.Max.Y; y++ {
		for x := fill.Min.X; x < fill.Max.X; x++ {
			c := l.PortraitFill
			if l.Frame == nil && (x == p.Min.X || y == p.Min.Y || x == p.Max.X-1 || y == p.Max.Y-1) {
				c = l.PortraitBorder
			}
			dst.SetRGBA(x, y, c)
		}
	}
	at, cut := noticeWindowAt(p.Min.Add(l.PortraitAt), l.PortraitWindow, p)
	if l.Frame != nil {
		drawPicture(dst, l.Frame.PortraitBack, at, cut, pictureOverBytes)
	}
	drawPicture(dst, face, at, cut, pictureOverBytes)
}

// noticeWindowAt places win of a picture with win's top-left corner at
// origin: the picture's corner goes to at and only cut is kept. win is stated
// in the picture's own top-down pixels and is cut, not refused, where it leaves
// the picture: what survives is drawn where it would have landed.
func noticeWindowAt(origin image.Point, win, clip image.Rectangle) (at image.Point, cut image.Rectangle) {
	return origin.Sub(win.Min), image.Rectangle{Min: origin, Max: origin.Add(win.Size())}.Intersect(clip)
}

// noticeKey is everything the presented picture is a function of: the words, the
// kind, and which font composed them. The DESIGN-SPACE geometry is fixed by the
// layout, so — unlike the panel's key — the window's area is NOT in here: a
// resize moves and rescales the picture at the draw and does not recompose it.
type noticeKey struct {
	text     string
	kind     NoticeKind
	serial   int
	portrait bool
	face     int
	button   DialogueButtonState
	second   DialogueButtonState
	policy   DialogueBackdrop
	lit      int
	held     int
}

// Dialogue is one part of a mission's event text as the map screen shows it:
// the words, which of the window's two shapes this file gets, whether this
// part names a speaker, and that speaker's picture.
//
// SPEAKS AND FACE ARE TWO FIELDS AND NOT ONE NULLABLE PICTURE, because the
// window has two different behaviours that would otherwise arrive identically.
// A part naming NOBODY leaves the standing face alone — that is the original's
// behaviour and not an omission. A part naming SOMEBODY whose picture could not
// be found empties the pane, because leaving the previous face up would put one
// speaker's face on another speaker's words. Both are a nil picture; only
// Speaks tells them apart.
//
// PORTRAIT IS THE FILE'S ANSWER AND NOT THIS PART'S. It is carried on every push
// of the same window rather than once at the open, so the seam has one shape
// instead of an open-then-page pair, and a caller cannot page a window into a
// shape it was not opened in.
//
// Face is borrowed, not copied: the composition reads it during the call it is
// rebuilt on. A caller that mutates a picture it has handed over must say so by
// handing it over again.
//
// FaceWindow is the rectangle to cut from Face, in that picture's own top-down
// pixels — the speaker's `PortraitX1`/`PortraitY1` window (`REG-NPC-089`),
// built by NoticeFaceWindow. The ZERO rectangle is what a speaker whose record
// states no window hands over, and it leaves the layout's own default standing;
// it is written with the face and never separately, so a window can never be
// presented over a picture it was not read for.
//
// Replies are the page's answers in order. Two or more stand as rows in place
// of the button; one or none leaves the button, which is the one-reply case.
type Dialogue struct {
	Text       string
	Portrait   bool
	Speaks     bool
	Face       *image.RGBA
	FaceWindow image.Rectangle
	Replies    []string
	// RepliesOff is parallel to Replies: a true entry is a reply shown greyed
	// and not choosable.
	RepliesOff []bool
}

// SetDialogue explicitly shows a dialogue; repeating it compounds the backdrop.
//
// IT IS ONE STATEMENT and that is the point of the type. The words, the shape
// and the face are written together or not at all, so a picture cannot be
// presented under a shape it was not composed for and no ordering rule exists
// between two setters for a caller to get wrong.
//
// It writes the face ONLY when the part names a speaker. That single condition
// is the whole of "a part without a speaker leaves the previous face standing",
// and it is here — at the one place the state is written — rather than at the
// driver, so every caller gets it.
func (v *Viewer) SetDialogue(d Dialogue) {
	if !v.noticeOpen || !v.noticeKind.row().dialogue {
		v.dialogueBackdrop.shows = 0
	}
	v.dialogueBackdrop.shows++
	v.noticeKind, v.noticeOpen = NoticeDialogue, true
	v.PageDialogue(d)
}

// PageDialogue updates an existing page without invoking show again.
func (v *Viewer) PageDialogue(d Dialogue) {
	if !v.noticeOpen || !v.noticeKind.row().dialogue {
		v.SetDialogue(d)
		return
	}
	v.notice, v.noticeKind, v.noticeOpen = d.Text, NoticeDialogue, true
	v.help, v.ownNotice = nil, false
	v.noticeSerial++
	v.noticeButtonState, v.noticeSecondState = DialogueButtonState{}, DialogueButtonState{}
	v.noticePortrait = d.Portrait
	if d.Speaks {
		v.noticeFace, v.noticeFaceWindow = d.Face, d.FaceWindow
		v.noticeFaceSerial++
	}
	v.noticeReplies, v.noticeReplyOff, v.noticeReplyLit, v.noticeReplyHeld = d.Replies, d.RepliesOff, 0, 0
	v.noticeHUD.pic = nil
}

// ShownDialogue is the open dialogue's page, for a page that shows it above
// itself; false without one to draw.
func (v *Viewer) ShownDialogue() (Dialogue, bool) {
	if v == nil || !v.NoticeOpen() || !v.noticeKind.row().dialogue {
		return Dialogue{}, false
	}
	return Dialogue{Text: v.notice, Portrait: v.noticePortrait, Speaks: v.noticeFace != nil, Face: v.noticeFace,
		FaceWindow: v.noticeFaceWindow, Replies: v.noticeReplies, RepliesOff: v.noticeReplyOff}, true
}

// SetDialogueReplyLit lights reply i (from 1) of the open page, the one the
// pointer is over or the keys moved to; 0 lights none.
func (v *Viewer) SetDialogueReplyLit(i int) {
	if v.noticeReplyLit != i {
		v.noticeReplyLit = i
		v.noticeHUD.pic = nil
	}
}

// SetDialogueReplyHeld shows reply i (from 1) pressed: the row a primary press
// began on while the pointer is still over it; 0 shows none pressed.
func (v *Viewer) SetDialogueReplyHeld(i int) {
	if v.noticeReplyHeld != i {
		v.noticeReplyHeld = i
		v.noticeHUD.pic = nil
	}
}

// NoticeReplyCount is how many reply rows the open dialogue page shows: 0
// when it shows its one button.
func (v *Viewer) NoticeReplyCount() int {
	if v == nil || !v.NoticeOpen() || !v.noticeKind.row().dialogue || v.help != nil {
		return 0
	}
	return len(v.noticeLayout().ReplyRows)
}

// NoticeReplyOff reports that reply i (from 1) of the open page is shown
// greyed and cannot be chosen.
func (v *Viewer) NoticeReplyOff(i int) bool {
	return i >= 1 && i <= len(v.noticeReplyOff) && v.noticeReplyOff[i-1]
}

// noticeReplyAt is the reply (from 1) under window point (x, y), asked of
// the same hit test that finds the notice's buttons; 0 when the point is on
// none.
func (v *Viewer) noticeReplyAt(x, y int) int {
	if id, ok := v.noticeButtonIDAt(x, y); ok && id >= noticeReplyButton {
		return id - noticeReplyButton + 1
	}
	return 0
}

// NoticeSpeaker is the shape the open notice was pushed with and the picture
// standing in its pane.
//
// It is NoticeState's counterpart for the half this tier is told about the
// speaker, and it exists for the same reason: the tier that pushes needs to see
// that its value arrived without opening a window.
func (v *Viewer) NoticeSpeaker() (portrait bool, face *image.RGBA) {
	return v.noticePortrait, v.noticeFace
}

// NoticeFaceWindow is the window cut from the face the open notice was pushed
// with, or the zero rectangle when the speaker's record states none. It is
// written with the face and covered by the same serial, so a witness hands the
// layout the crop the draw uses.
func (v *Viewer) NoticeFaceWindow() image.Rectangle {
	return v.noticeFaceWindow
}

// SetNotice opens a notice over the map screen: the words to show and which
// surface they use.
//
// THE VIEWER HOLDS ONLY WHAT IT DRAWS. Which part of an event text this is,
// whether a second announcement was dropped and whether the mission is over are
// the DRIVER'S state and none of it is here — so "a second announcement while
// one is open is discarded" is one test in one place rather than a rule the two
// tiers must agree about.
//
// It writes NOTHING ELSE — no camera, no selection, no clock — and it
// replaces rather than merges, which is what makes an outcome notice
// replacing an open dialogue one statement rather than a teardown and a
// build. IT SETTLES THE SPEAKER TOO, to nothing. This is the plain push —
// the outcome notice's, and any caller with no speaker to state — so it
// opens a window with NO pane and NO face standing. Leaving either as the
// last window left it is how one mission's speaker ends up beside another's
// words, and it would make "a window's shape is decided when it opens" false
// for exactly the paths that do not mention it.
func (v *Viewer) SetNotice(s string, kind NoticeKind) {
	if kind.row().dialogue {
		if !v.noticeOpen || !v.noticeKind.row().dialogue {
			v.dialogueBackdrop.shows = 0
		}
		v.dialogueBackdrop.shows++
	} else {
		v.dialogueBackdrop.shows = 0
	}
	v.notice, v.noticeKind, v.noticeOpen = s, kind, true
	v.noticeFocus = 0
	v.help, v.ownNotice, v.noticeAtOnce = nil, false, false
	v.noticeSerial++
	v.noticeButtonState, v.noticeSecondState = DialogueButtonState{}, DialogueButtonState{}
	v.noticePortrait, v.noticeFace = false, nil
	v.noticeFaceWindow = image.Rectangle{}
	v.noticeFaceSerial++
	v.noticeReplies, v.noticeReplyOff, v.noticeReplyLit, v.noticeReplyHeld = nil, nil, 0, 0
	v.noticeHUD.pic = nil
	if kind.row().terminal {
		v.noticeTerminal = true
		v.refreshFailureLoad()
		v.refreshOutcomeScroll()
	}
}

func (v *Viewer) refreshOutcomeScroll() {
	if !v.noticeOpen || !v.noticeKind.row().terminal {
		return
	}
	l := v.noticeLayouts[v.noticeKind].WithBody(v.font, v.notice)
	if l.Scrollbar.Empty() || v.font == nil {
		v.help = nil
		return
	}
	g := helpGeometry{font: v.font, text: l.Text, bar: l.Scrollbar,
		lines: len(noticeBodyLines(l, v.font, v.notice, 0)), visible: l.Text.Dy() / (v.font.Height() + l.Pitch)}
	if v.help == nil || v.help.geo != g {
		v.help = &helpState{body: v.notice, cur: -1, geo: g}
	}
}

// The flow supplies the store query; availability is sampled when this panel
// opens, not every paint or pointer event.
func (v *Viewer) setFailureLoadCheck(check func() bool) {
	v.failureLoadCheck = check
	if v.noticeOpen && v.noticeKind.row().terminal {
		v.refreshFailureLoad()
	}
}

func (v *Viewer) refreshFailureLoad() {
	v.noticeLayouts[NoticeFailure].SecondaryDisabled = v.failureLoadCheck == nil || !v.failureLoadCheck()
	v.noticeHUD.pic = nil
}

// ClearNotice closes whatever notice is open. Closing one that is not open is
// nothing at all, which is what lets the driver close unconditionally.
func (v *Viewer) ClearNotice() {
	v.dialogueBackdrop.shows = 0
	v.notice, v.noticeOpen = "", false
	v.minimapHeld = false
	v.help = nil
	v.noticeButtonState, v.noticeSecondState = DialogueButtonState{}, DialogueButtonState{}
	v.noticeTerminal = false
	v.noticePortrait, v.noticeFace = false, nil
	v.noticeFaceWindow = image.Rectangle{}
	v.noticeFaceSerial++
	v.noticeReplies, v.noticeReplyOff, v.noticeReplyLit, v.noticeReplyHeld = nil, nil, 0, 0
	v.noticeHUD.pic = nil
}

// AnswerNoticeAtOnce has the map screen take the open success panel's Victory
// itself, before the panel is drawn: the win that ends the campaign has none.
func (v *Viewer) AnswerNoticeAtOnce() { v.noticeAtOnce = true }

// NoticeOpen reports whether a notice is TAKING INPUT on the map screen.
//
// Ordinary notices require a font. Terminal failure retains its input gate
// through replacement disclosure pages, even with no font. Return/Escape
// advances those pages back to failure, then exits.
func (v *Viewer) NoticeOpen() bool {
	return v.noticeOpen && (v.font != nil || v.noticeTerminal)
}

// NoticeState is the words and the kind last pushed, and whether one is open at
// all. It mirrors ReadoutState's shape and reason: the tier that pushes needs to
// see that its value arrived without opening a window.
//
// It reports the RAW open flag rather than NoticeOpen's, so a test can tell "no
// notice was pushed" from "one was pushed to a viewer that cannot draw it".
func (v *Viewer) NoticeState() (string, NoticeKind, bool) {
	return v.notice, v.noticeKind, v.noticeOpen
}

// SetNoticeLayouts replaces the dialogue and failure layouts.
func (v *Viewer) SetNoticeLayouts(dialogue, outcome Dialog) {
	v.noticeLayouts[NoticeDialogue] = dialogue
	v.noticeLayouts[NoticeOutcome] = outcome
	v.noticeSerial++
	v.noticeHUD.pic = nil
}

func (v *Viewer) SetDialogFrame(art *DialogFrame) {
	if v.dialogFrame != art {
		v.noticeHUD.pic = nil
	}
	for i := range v.noticeLayouts {
		v.noticeLayouts[i].Frame = art
	}
	v.dialogFrame = art
}

// noticeLayout is the layout the open notice is drawn with: the stored value
// for its kind, resolved for BOTH things that vary per notice — which of the
// window's two shapes it is, and which window is cut from this speaker's
// picture.
//
// THE OUTCOME NOTICE IS RESOLVED THE SAME WAY and is unaffected by it: its
// layout has no pane at all, so WithPortrait empties the rectangle and the pane
// is never drawn, whatever window the last speaker left behind. Its window is
// then resolved for its body (WithBody), so paint and hit tests agree.
func (v *Viewer) noticeLayout() Dialog {
	index := int(v.noticeKind)
	if index < 0 || index >= len(v.noticeLayouts) {
		index = 0
	}
	l := v.noticeLayouts[index].WithPortrait(v.noticePortrait).WithFaceWindow(v.noticeFaceWindow)
	if v.noticeKind.row().dialogue {
		state := v.noticeButtonState
		state.Disabled = state.Disabled || l.ButtonState.Disabled
		l = l.WithDialogueButtonState(state).WithDialogueBackdrop(v.dialogueBackdrop.policy)
		if v.help != nil {
			l = v.helpApply(l)
			if v.help.okFocus {
				l.Focus = 1
			}
		} else {
			l = l.WithReplies(v.font, v.notice, v.noticeReplies, v.noticeReplyOff, v.noticeReplyLit)
			l.ReplyHeld = v.noticeReplyHeld
		}
	} else {
		state := v.noticeButtonState
		state.Disabled = l.ButtonState.Disabled
		l.ButtonState, l.SecondaryState = state, v.noticeSecondState
		if v.noticeKind.row().choices {
			l.Focus = v.noticeFocus + 1
		}
		if l.TitleTop != 0 {
			l.Title = v.Words().OutcomeText(v.noticeKind.row().terminal)
			if l.TitleInk.A == 0 {
				l.TitleInk = l.TextColor
			}
		}
		l = l.WithBody(v.font, v.notice)
		if v.help != nil {
			l = v.applyTextScroll(l)
		}
	}
	return l
}

// setNoticeButtonStates writes an outcome panel's two button states.
func (v *Viewer) setNoticeButtonStates(primary, second DialogueButtonState) {
	if v.noticeButtonState != primary || v.noticeSecondState != second {
		v.noticeButtonState, v.noticeSecondState = primary, second
		v.noticeHUD.pic = nil
	}
}

func (v *Viewer) SetDialogueButtonState(state DialogueButtonState) {
	if v.noticeButtonState != state {
		v.noticeButtonState = state
		v.noticeHUD.pic = nil
	}
}

// Keep native notice pixels inside the mission canvas. Draw scales that canvas
// to the window; enlarging the notice here would resample it twice.
func (v *Viewer) noticePlace() frame.Placement {
	area := v.noticeArea()
	return frame.FitDown(frame.W, frame.H, area.X, area.Y)
}

// HeadlessNoticePicture is the open notice's composed picture, the one the
// map frame draws, for a witness that cannot read the live canvas.
func (v *Viewer) HeadlessNoticePicture() (*image.RGBA, bool) {
	pic, _, _, ok := v.noticePresent()
	return pic, ok && pic != nil
}

// noticePresent is the picture to draw this frame, where its top-left corner
// goes in window pixels, and the scale it is drawn at — or false for a frame
// that draws no notice at all.
//
// THE FONT TEST STANDS WITH THE OPEN TEST, for the unit panel's own reason:
// a viewer holding no font draws no notice and fails at nothing (AC-22).
//
// The rebuild rule is the key comparison and nothing else, exactly as the
// panel's is — and because the geometry is authored in the design space, a
// window resize rescales the same picture instead of recomposing it.
func (v *Viewer) noticePresent() (*image.RGBA, image.Point, float64, bool) {
	if !v.noticeOpen || v.font == nil {
		return nil, image.Point{}, 0, false
	}
	place := v.noticePlace()
	if !place.Valid() {
		return nil, image.Point{}, 0, false
	}
	l := v.noticeLayout()
	key := noticeKey{text: v.notice, kind: v.noticeKind, serial: v.noticeSerial,
		portrait: v.noticePortrait, face: v.noticeFaceSerial, button: l.ButtonState, second: l.SecondaryState, policy: l.DialogueBackdrop,
		lit: v.noticeReplyLit, held: v.noticeReplyHeld}
	pic := v.noticeHUD.refresh(key, recorded(func() *image.RGBA { return RenderNotice(l, v.font, v.notice, v.noticeFace) }))
	if pic == nil {
		return nil, image.Point{}, 0, false
	}
	ox, oy := place.Origin()
	s := place.Scale()
	at := image.Pt(int(ox+float64(l.Box.Min.X)*s), int(oy+float64(l.Box.Min.Y)*s))
	if s == 1 {
		text.Append(v.noticeHUD.glyphs, 0, 0)
	}
	return pic, at, s, true
}

// noticeButtonAt reports whether the window position (x, y) is on the open
// notice's button.
//
// IT ASKS THE SAME PLACEMENT THE DRAW ASKS, and it asks it in the DESIGN space
// rather than the window's: the position is mapped back through the letterbox
// and tested against the authored rectangle, so the hit region is the button
// that was painted whatever the window size is. Comparing scaled window pixels
// instead would be a second rounding of the same numbers, free to disagree with
// the first by a pixel at every scale.
//
// A viewer with no notice open, and one with no font, answer false — the button
// is not on screen to be clicked.
func (v *Viewer) noticeButtonAt(x, y int) bool {
	_, ok := v.noticeActionAt(x, y)
	return ok
}

// noticeDefaultAction is Return's action: the focused button's on a two-button
// page, which opens with its first button focused, and the kind's own on every
// other notice.
func (v *Viewer) noticeDefaultAction() NoticeAction {
	if v == nil {
		return NoticeAdvance
	}
	if row := v.noticeKind.row(); row.choices && v.noticeFocus == 1 {
		return row.second
	}
	return v.noticeKind.row().enter
}

// noticeWindow is an outcome page's two buttons. The keys walk them on a page
// that offers a choice (R2-ENGINE-1305).
func (v *Viewer) noticeWindow() windowSpec {
	l, choices := v.noticeLayout(), v.noticeKind.row().choices
	return windowSpec{First: noticePrimaryButton, Enter: noticePrimaryButton, Arrows: true, Controls: []controlSpec{
		{ID: noticePrimaryButton},
		{ID: noticeSecondButton, Disabled: l.SecondaryDisabled, PointerOnly: !choices},
	}}
}

// setNoticeFocus gives button n of a two-button page the focus.
func (v *Viewer) setNoticeFocus(n int) {
	if v.noticeKind.row().choices && v.noticeFocus != n {
		v.noticeFocus = n
		v.noticeHUD.pic = nil
	}
}

// noticeLetterAction is the action of the enabled button that answers the
// typed byte c of a two-button page, selector being the install's language.
func (v *Viewer) noticeLetterAction(c byte, selector int) (NoticeAction, bool) {
	row := v.noticeKind.row()
	if !row.choices {
		return NoticeAdvance, false
	}
	l := v.noticeLayout()
	c = gameMenuLower(c, selector)
	if k := gameMenuAccelerator(l.ButtonLabel, 0, selector); k != 0 && k == c {
		return row.enter, true
	}
	if k := gameMenuAccelerator(l.SecondaryButtonLabel, 0, selector); k != 0 && k == c && !l.SecondaryDisabled {
		return row.second, true
	}
	return NoticeAdvance, false
}

// noticeEscapeAction is Escape's direct route, past the buttons: Continue on
// the success page, the Load page on the failure page (R2-ENGINE-1305).
func (v *Viewer) noticeEscapeAction() NoticeAction {
	if v == nil {
		return NoticeAdvance
	}
	return v.noticeKind.row().escape
}

func (v *Viewer) noticeDialogueInside(x, y int) bool {
	if !v.NoticeOpen() || !v.noticeKind.row().dialogue {
		return false
	}
	_, at, scale, ok := v.noticePresent()
	if !ok {
		return false
	}
	fx, fy := v.windowToFrame(x, y)
	p := image.Pt(int(math.Floor(float64(fx-at.X)/scale)), int(math.Floor(float64(fy-at.Y)/scale)))
	return p.In(v.noticeLayout().Button)
}

// noticeActionAt resolves a click against the exact control that was painted.
func (v *Viewer) noticeActionAt(x, y int) (NoticeAction, bool) {
	switch id, _ := v.noticeButtonIDAt(x, y); id {
	case noticePrimaryButton:
		return v.noticeKind.row().enter, true
	case noticeSecondButton:
		return v.noticeKind.row().second, true
	}
	return NoticeAdvance, false
}

// The open notice's two buttons, as press-latch ids.
const (
	noticePrimaryButton = iota + 1
	noticeSecondButton
	// noticeReplyButton is the first reply row's id; row i has id
	// noticeReplyButton+i-1.
	noticeReplyButton
)

// noticeButtonIDAt is the enabled notice button under a window point.
func (v *Viewer) noticeButtonIDAt(x, y int) (int, bool) {
	if !v.NoticeOpen() {
		return 0, false
	}
	_, at, scale, ok := v.noticePresent()
	if !ok {
		return 0, false
	}
	fx, fy := v.windowToFrame(x, y)
	p := image.Pt(int(math.Floor(float64(fx-at.X)/scale)), int(math.Floor(float64(fy-at.Y)/scale)))
	l := v.noticeLayout()
	if p.In(l.Button) && !(l.styleRow().refuseOff && l.ButtonState.Disabled) {
		return noticePrimaryButton, true
	}
	if !l.SecondaryDisabled && !l.SecondaryButton.Empty() && p.In(l.SecondaryButton) {
		return noticeSecondButton, true
	}
	for i, r := range l.ReplyRows {
		if p.In(r) {
			return noticeReplyButton + i, true
		}
	}
	return 0, false
}
