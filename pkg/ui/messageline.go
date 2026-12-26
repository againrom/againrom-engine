package ui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
)

// MessageInk names the colour ramp a post chose (MISSION-MSGPOST-058). A
// ramp holds one colour per glyph level: the white ramp 17 per channel per
// level and the grey ramp 14, which text.Shade gives for the inks below.
type MessageInk uint8

const (
	MessageWhite MessageInk = iota
	MessageGrey
	// MessageRed and MessageBlue are the two sides' ramps, player colour rows 2
	// and 0 (R2-ENGINE-6145).
	MessageRed
	MessageBlue
	// messagePlayerInk plus a player's number is that player's own ramp.
	messagePlayerInk
)

// ChatKind is whom a chat line speaks to; zero is no chat line.
type ChatKind uint8

const (
	ChatPlain ChatKind = iota + 1
	ChatAllies
	ChatOne
	ChatShout
)

// The alternative message colours (R2-ENGINE-6258): the player colour rows of
// a chat line by its kind and of any other line by its ink, and the yellow of
// a plain chat line. The two sides' inks stay.
var (
	alternativeChatRows = map[ChatKind]int{ChatAllies: 4, ChatOne: 1, ChatShout: 0}
	alternativeInkRows  = map[MessageInk]int{MessageWhite: 2, MessageGrey: 7}
	alternativePlain    = color.RGBA{R: 255, G: 255, B: 64, A: 255}
)

// messageInkColor is the colour whose text.Shade ramp is ink's: level k of
// white is 17k in every channel and of grey 14k (MISSION-MSGLINE-056).
func messageInkColor(ink MessageInk) color.RGBA {
	if ink == MessageGrey {
		return color.RGBA{R: 210, G: 210, B: 210, A: 255}
	}
	return color.RGBA{R: 255, G: 255, B: 255, A: 255}
}

const (
	// messageOriginX and messageOriginY are where the oldest line's text
	// starts, in frame pixels: every line starts at the same x
	// (MISSION-MSGLINE-056).
	messageOriginX = 8
	messageOriginY = 8
	// messageLinePad is added to the font's height for the pitch between two
	// lines, and messageShadow is the offset of the shadow behind a line.
	messageLinePad = 2
	messageShadow  = 1
	// messageViewSnap is the row height the view's bottom snaps down to
	// before the capacity is taken from it (MISSION-MSGLINE-057).
	messageViewSnap = 32
	// networkMessageY is where a network game's oldest line starts, at the left
	// edge. It keeps networkMessageLines at a screen 480 high, and one more for
	// each pitch of a higher one (MISSION-MSGLINE-056, MISSION-MSGLINE-057,
	// R2-ENGINE-6467).
	networkMessageY      = 220
	networkMessageLines  = 14
	networkMessageScreen = 480
)

// messageShadowColor is the flat shadow: the shadow ramp holds 8 in every
// channel of every entry (MISSION-MSGLINE-056).
var messageShadowColor = color.RGBA{R: 8, G: 8, B: 8, A: 255}

// MessageLine is one line of the map message line: its text in the font's own
// alphabet, the ramp it draws in, and how long it lives once it is the oldest
// line standing (MISSION-MSGLINE-057).
type MessageLine struct {
	Text string
	Ink  MessageInk
	Life time.Duration
	Chat ChatKind
	// slot is the setting notice slot whose later post replaces this line,
	// zero for a line nothing replaces.
	slot int
}

// messageList is the message line's state: its lines oldest first, the time of
// the last restart or tick, the time counted against the oldest line, and the
// latest clock reading a tick delivered. serial changes whenever the lines do.
type messageList struct {
	lines   []MessageLine
	stamp   time.Time
	elapsed time.Duration
	clock   time.Time
	serial  int
	// anyRestarts: a post of any length into the empty list restarts the
	// clock (R2-ENGINE-5523), not only a post that leaves one line.
	anyRestarts bool
	// network: the lines are a network game's, smaller and more of them.
	network bool
}

// SetNetworkMessages says whether the message line is a network game's.
func (v *Viewer) SetNetworkMessages(on bool) { v.messages.network = on }

// messageFont is the font the message line wraps and draws in: font 1, or in a
// network game the small font 2 of the cards.
func (v *Viewer) messageFont() *text.Font {
	if v.messages.network {
		return v.cardFont()
	}
	return v.font
}

// messageRoom is how many lines the message line keeps.
func (v *Viewer) messageRoom() int {
	f := v.messageFont()
	if v.messages.network {
		return networkMessageLines + max(0, v.frameH-networkMessageScreen)/(f.Height()+messageLinePad)
	}
	return messageCapacity(f, v.viewportSize().Y)
}

// messageOrigin is where the oldest line starts.
func (v *Viewer) messageOrigin() image.Point {
	if v.messages.network {
		return image.Pt(0, networkMessageY)
	}
	return image.Pt(messageOriginX, messageOriginY)
}

// SetMessageRestart says whether a post of any length into the empty message
// line restarts its clock.
func (v *Viewer) SetMessageRestart(any bool) { v.messages.anyRestarts = any }

// post appends pieces, each a line like the given one. When the list then
// holds one line, the clock restarts at the latest reading. While the list
// holds more than capacity it drops its oldest line and leaves the time
// counted unchanged (MISSION-MSGLINE-057). A non-zero slot first removes the
// lines that slot posted before; when that removes the oldest line, the time
// counted against it restarts with the new oldest.
func (m *messageList) post(pieces []string, like MessageLine, capacity int) {
	if len(pieces) == 0 {
		return
	}
	if slot := like.slot; slot != 0 {
		oldest := len(m.lines) > 0 && m.lines[0].slot == slot
		m.lines = slices.DeleteFunc(m.lines, func(l MessageLine) bool { return l.slot == slot })
		if oldest {
			m.stamp, m.elapsed = m.clock, 0
		}
	}
	empty := len(m.lines) == 0
	for _, p := range pieces {
		like.Text = p
		m.lines = append(m.lines, like)
	}
	if len(m.lines) == 1 || empty && m.anyRestarts {
		m.stamp, m.elapsed = m.clock, 0
	}
	m.trim(capacity)
	m.serial++
}

func (m *messageList) trim(capacity int) {
	if over := len(m.lines) - max(capacity, 0); over > 0 {
		m.lines = slices.Delete(m.lines, 0, over)
	}
}

// clear empties the line's text, ink and life entries and leaves the clock and
// elapsed time as they were (MENU-061).
func (m *messageList) clear() {
	m.lines = nil
	m.serial++
}

// toggleMessageColours switches the lines of a viewer without option seam.
func (v *Viewer) toggleMessageColours() {
	g := v.graphics
	g.PlayerColourLines = !g.PlayerColourLines
	v.SetGraphicsOptions(g)
}

// postMessageColourNotice posts the line of the colours now standing.
func (v *Viewer) postMessageColourNotice() {
	if s := v.words.MessageColours[noticeState(v.graphics.PlayerColourLines)]; s != "" {
		v.PostMessage(s, MessageGrey, settingNoticeLife)
	}
}

// lineShade is the colour l draws in: its ink's, or the alternative one, a
// player colour as lit as a player's own line.
func (v *Viewer) lineShade(l MessageLine) (color.RGBA, bool) {
	if !v.graphics.PlayerColourLines || v.minimapOriginal.paint == nil {
		return v.inkShade(l.Ink)
	}
	if l.Chat == ChatPlain {
		return alternativePlain, true
	}
	row, ok := alternativeChatRows[l.Chat]
	if !ok {
		if row, ok = alternativeInkRows[l.Ink]; !ok {
			return v.inkShade(l.Ink)
		}
	}
	return v.lit(v.minimapOriginal.paint.OwnerShades[row]), true
}

// ClearMessages empties the map message line.
func (v *Viewer) ClearMessages() { v.messages.clear() }

// tick counts the time since the last restart or tick against the oldest
// line. When that exceeds its life, the time counted restarts and the line
// goes: one line per tick, so lifetimes follow one another. A tick with no
// line standing changes no time.
func (m *messageList) tick(now time.Time) {
	m.clock = now
	if len(m.lines) == 0 {
		return
	}
	if m.stamp.IsZero() {
		m.stamp = now
	}
	if d := now.Sub(m.stamp); d > 0 {
		m.elapsed += d
	}
	m.stamp = now
	if m.elapsed > m.lines[0].Life {
		m.elapsed = 0
		m.lines = slices.Delete(m.lines, 0, 1)
		m.serial++
	}
}

// messageCapacity is how many lines the list keeps for a view viewH pixels
// high once its bottom is snapped down to whole rows: half the lines that
// fit at the font's pitch (MISSION-MSGLINE-057).
func messageCapacity(f *text.Font, viewH int) int {
	return ((viewH &^ (messageViewSnap - 1)) / (f.Height() + messageLinePad)) / 2
}

// messageTextLines splits s into the lines that fit width: a line breaks at a
// space, and holds text narrower than width. A word at least as wide as width
// stands alone on its line. A nil font or no width leaves s whole.
func messageTextLines(f *text.Font, s string, width int) []string {
	return messageRule.plain(lineBox{Measure: advanceOf(f), Width: width}, s)
}

// PostEngineMessage is PostMessage for engine text (UTF-8: engine words, Go
// errors): it crosses the flow's menuText once on the way in. PostMessage takes
// install bytes and leaves them as they are.
func (v *Viewer) PostEngineMessage(s string, ink MessageInk, life time.Duration) {
	v.PostMessage(v.EngineBytes(s), ink, life)
}

// EngineBytes is engine text in the bytes a posted line holds.
func (v *Viewer) EngineBytes(s string) string {
	if v.engineText != nil {
		return v.engineText(s)
	}
	return s
}

// SetEngineNotice opens a notice of kind holding the engine's word s,
// turned into the font's bytes as PostEngineMessage turns it.
func (v *Viewer) SetEngineNotice(s string, kind NoticeKind) {
	v.SetNotice(v.EngineBytes(s), kind)
}

// PostMessage puts text on the map message line in ink for life. The text
// wraps against the view's width and every piece takes the post's ink and life.
// A carriage return becomes a space (MISSION-MSGLINE-056).
func (v *Viewer) PostMessage(s string, ink MessageInk, life time.Duration) {
	v.postMessageSlot(s, ink, life, 0, false)
}

// PlayerInk is the ramp of player owner's colour, white for a number no ink
// holds.
func PlayerInk(owner uint32) MessageInk {
	if owner > uint32(255-messagePlayerInk) {
		return MessageWhite
	}
	return messagePlayerInk + MessageInk(owner)
}

// inkShade is the player colour ink draws in; the white and the grey ramp, and
// an ink whose colour the viewer does not hold, have none.
func (v *Viewer) inkShade(ink MessageInk) (color.RGBA, bool) {
	switch {
	case ink < MessageRed:
		return color.RGBA{}, false
	case ink >= messagePlayerInk:
		return v.minimapOwnerColour(uint32(ink - messagePlayerInk))
	case v.minimapOriginal.paint == nil:
		return color.RGBA{}, false
	}
	return v.lit(v.minimapOriginal.paint.OwnerShades[2*(MessageBlue-ink)]), true
}

// drawInked draws s with its flat shadow one pixel down and right, in the
// player colour shade gives for ink or else in ink's own ramp.
func drawInked(dst *image.RGBA, f *text.Font, s string, x, y int, ink MessageInk, shade func(MessageInk) (color.RGBA, bool)) {
	f.DrawFlat(dst, s, x+messageShadow, y+messageShadow, messageShadowColor)
	if shade != nil {
		if c, ok := shade(ink); ok {
			f.DrawRamp(dst, s, x, y, numeralRamp(c))
			return
		}
	}
	f.Draw(dst, s, x, y, messageInkColor(ink))
}

// PostPlayerMessage is PostMessage in the colour ramp of player owner
// (MISSION-MSGPOST-058), of a chat line of kind; an owner without a colour
// takes white.
func (v *Viewer) PostPlayerMessage(s string, owner uint32, kind ChatKind, life time.Duration) {
	ink := MessageWhite
	if _, ok := v.minimapOwnerColour(owner); ok {
		ink = PlayerInk(owner)
	}
	v.postLine(s, MessageLine{Ink: ink, Life: life, Chat: kind}, false)
}

// postMessageSlot is PostMessage whose lines a later post of the same
// non-zero slot replaces. With unlessNewest it drops a one-piece post equal to
// the newest line standing. It reports whether it posted.
func (v *Viewer) postMessageSlot(s string, ink MessageInk, life time.Duration, slot int, unlessNewest bool) bool {
	return v.postLine(s, MessageLine{Ink: ink, Life: life, slot: slot}, unlessNewest)
}

func (v *Viewer) postLine(s string, like MessageLine, unlessNewest bool) bool {
	pieces := messageTextLines(v.messageFont(), strings.ReplaceAll(s, "\r", " "), v.viewportSize().X)
	if n := len(v.messages.lines); unlessNewest && len(pieces) == 1 && n > 0 && v.messages.lines[n-1].Text == pieces[0] {
		return false
	}
	v.messages.post(pieces, like, v.messageRoom())
	return len(pieces) > 0
}

// PostMessageUnlessNewest is PostMessage that drops a one-piece post equal to
// the newest line standing (MISSION-MSGLINE-057). It reports whether it posted.
func (v *Viewer) PostMessageUnlessNewest(s string, ink MessageInk, life time.Duration) bool {
	return v.postMessageSlot(s, ink, life, 0, true)
}

// MessageLines is the lines the message line holds now, oldest first.
func (v *Viewer) MessageLines() []MessageLine {
	lines := slices.Clone(v.messages.lines)
	if v.playerPaused {
		label := v.playerPauseLabel
		if label == "" {
			label = "PAUSED"
		}
		lines = append([]MessageLine{{Text: label, Ink: MessageWhite}}, lines...)
	}
	return lines
}

// PlayerPaused reports the player's own pause, not a menu's stop.
func (v *Viewer) PlayerPaused() bool { return v.playerPaused }

func (v *Viewer) setPlayerPaused(paused bool) {
	if v.playerPaused != paused {
		v.playerPaused = paused
		v.messages.serial++
	}
}

// stepMessages delivers one clock reading to the message line. A held mission
// (a holding window or the player's pause) sends no tick (ANIM-280, SESSION-125): the
// reading only dates later posts, and the first tick after it counts the whole
// span (MISSION-MSGLINE-057).
func (v *Viewer) stepMessages(now time.Time) {
	if v.windowHolds() || v.playerPaused {
		v.messages.clock = now
		return
	}
	v.messages.tick(now)
}

// composeMessages draws lines top to bottom one pitch apart, each as a flat
// shadow one pixel down and right of its text in the line's ink. It is nil for
// no font, no lines or lines that measure to no width. The text starts at the
// picture's left edge.
func composeMessages(lines []MessageLine, f *text.Font, shade func(MessageLine) (color.RGBA, bool)) *image.RGBA {
	if f == nil || f.Height() <= 0 || len(lines) == 0 {
		return nil
	}
	width := 0
	for _, ln := range lines {
		w, _ := f.Measure(ln.Text)
		width = max(width, w, f.Advance(ln.Text))
	}
	if width <= 0 {
		return nil
	}
	pitch := f.Height() + messageLinePad
	img := image.NewRGBA(image.Rect(0, 0, width+messageShadow, (len(lines)-1)*pitch+f.Height()+messageShadow))
	for i, ln := range lines {
		drawInked(img, f, ln.Text, 0, i*pitch, ln.Ink, func(MessageInk) (color.RGBA, bool) { return shade(ln) })
	}
	return img
}

// messagePresent is the picture to draw this frame and where its top-left
// corner goes in frame pixels, or false for a frame that draws no message
// line: no font or no lines. The picture is composed again only when the
// lines have changed.
func (v *Viewer) messagePresent() (*image.RGBA, image.Point, bool) {
	f := v.messageFont()
	if f == nil || len(v.messages.lines) == 0 && !v.playerPaused {
		return nil, image.Point{}, false
	}
	pic := v.messageHUD.present(messageKey{v.messages.serial, v.textSmoothingEnabled, f}, func() (pic, blit *image.RGBA, calls []text.DrawCall) {
		return glyphPicture(v.textSmoothingEnabled, func() *image.RGBA {
			return composeMessages(v.MessageLines(), f, v.lineShade)
		})
	})
	return pic, v.messageOrigin(), pic != nil
}

// messageKey is what the message line's picture is composed from: the change
// count of the lines, whether the overlay draws their glyphs, and the font.
type messageKey struct {
	serial int
	smooth bool
	font   *text.Font
}

// MessageDraw is one drawn line of the message line: its text, its ink and the
// frame pixel its first glyph's cell starts at.
type MessageDraw struct {
	Text string
	Ink  MessageInk
	Pen  image.Point
}

// MessageLog is the message line as this frame draws it: the composed picture,
// its top-left corner in frame pixels and each line with its pen, or false for
// a frame that draws none.
func (v *Viewer) MessageLog() (*image.RGBA, image.Point, []MessageDraw, bool) {
	pic, at, ok := v.messagePresent()
	if !ok {
		return nil, image.Point{}, nil, false
	}
	pitch := v.messageFont().Height() + messageLinePad
	out := make([]MessageDraw, len(v.messages.lines))
	for i, ln := range v.messages.lines {
		out[i] = MessageDraw{Text: ln.Text, Ink: ln.Ink, Pen: at.Add(image.Pt(0, i*pitch))}
	}
	return pic, at, out, true
}

// questPanel is the map's QUESTS card, a tip popup of the map view drawn in
// the card font (the smaller font the original draws it in): its title over
// one text per open quest. No text draws no card.
type questPanel struct {
	title string
	lines []string
	// done marks the quests finished with the reward not taken: their box shows a tick.
	done []bool
	// failed marks the quests lost: their box shows a cross and the line is red.
	failed []bool
	// none is the one line of the plaque a panel with no quest shows.
	none string
}

// questCardKey is what the QUESTS card is composed from.
type questCardKey struct {
	serial     int
	flip       bool
	font, card *text.Font
	art        *TipPanelArt
	smooth     bool
}

// keyCard is one card the QUESTS key hides and shows on the map: its corner in
// frame pixels, whether it holds anything, its picture and its texts, which
// the headless list gives under place.
type keyCard struct {
	place string
	at    image.Point
	holds func(v *Viewer) bool
	// plaque reports a line the key shows where no card holds anything.
	plaque  func(v *Viewer) bool
	picture func(v *Viewer, key questCardKey) *image.RGBA
	texts   func(v *Viewer) []string
}

// keyCards are the cards; the first that holds something stands on the map.
var keyCards = []keyCard{
	{place: "score", at: scorePanel.Min,
		holds:  func(v *Viewer) bool { return v.score.Title != "" },
		plaque: func(*Viewer) bool { return false },
		picture: func(v *Viewer, key questCardKey) *image.RGBA {
			return v.score.card(key.card, key.art, v.inkShade)
		},
		texts: func(v *Viewer) []string { return v.score.texts() }},
	{place: "quest", at: image.Pt(messageOriginX, questPanelTop),
		holds:  func(v *Viewer) bool { return len(v.quests.lines) != 0 },
		plaque: func(v *Viewer) bool { return v.quests.none != "" },
		picture: func(v *Viewer, key questCardKey) *image.RGBA {
			return v.quests.card(key.card, key.art, v.questMark, v.questTick, v.questCross)
		},
		texts: func(v *Viewer) []string { return v.quests.texts() }},
}

// shownKeyCard is the card this frame draws, if any. A card that holds
// something shows until the key hides it, a plaque only once the key asks.
func (v *Viewer) shownKeyCard() (keyCard, bool) {
	for _, c := range keyCards {
		if c.holds(v) {
			return c, !v.questsFlip
		}
	}
	for _, c := range keyCards {
		if c.plaque(v) {
			return c, v.questsFlip
		}
	}
	return keyCard{}, false
}

// questCardPresent is the QUESTS key's card and its top-left corner in frame
// pixels, or false while none shows or the viewer has no font. It is one popup
// kind with the mission tip, composed by the tip panel's builder and painted
// among the map view's children over the message lines (R2-ENGINE-4179,
// MENU-241).
func (v *Viewer) questCardPresent() (*image.RGBA, image.Point, bool) {
	c, shown := v.shownKeyCard()
	if v.font == nil || !shown {
		return nil, image.Point{}, false
	}
	key := questCardKey{v.questSerial, v.questsFlip, v.font, v.cardFont(), v.mtip.dress.Art, v.textSmoothingEnabled}
	pic := v.questCard.present(key, func() (pic, blit *image.RGBA, calls []text.DrawCall) {
		return glyphPicture(key.smooth, func() *image.RGBA { return c.picture(v, key) })
	})
	return pic, c.at, pic != nil
}

// QuestCard is the QUESTS card as this frame draws it and its top-left corner
// in frame pixels, or false for a frame that draws none.
func (v *Viewer) QuestCard() (*image.RGBA, image.Point, bool) {
	return v.questCardPresent()
}

// The QUESTS panel in frame pixels: its width, the text's inset from the
// frame's edge and the row the frame starts at in the view, measured on the
// original's multiplayer map.
const (
	questPanelW     = 352
	questPanelInset = 16
	questMarkX      = 28
	questMarkSize   = 24
	questMarkRise   = 2 // above the quest's first line (R2-ENGINE-5839)
	questTextX      = 54
	questTextW      = 266
	questPanelTop   = 21
	// The first quest stands questRowsTop below the frame top and the next
	// questRowStep further, and as much closes the card (R2-ENGINE-7037).
	questRowsTop = 40
	questRowStep = 32
)

// SetQuests sets the QUESTS panel to title over lines, one per open quest;
// no lines take the panel away.
func (v *Viewer) SetQuests(title string, lines []string) {
	if v.quests.title == title && slices.Equal(v.quests.lines, lines) {
		return
	}
	v.quests = questPanel{title: title, lines: slices.Clone(lines)}
	v.questSerial++
}

// SetQuestsDone marks which quests are finished with their reward not taken;
// the card draws a tick in their box.
func (v *Viewer) SetQuestsDone(done []bool) {
	if slices.Equal(v.quests.done, done) {
		return
	}
	v.quests.done = slices.Clone(done)
	v.questSerial++
}

// SetQuestsFailed marks which quests are lost; the card draws a cross in their
// box and their line in red.
func (v *Viewer) SetQuestsFailed(failed []bool) {
	if slices.Equal(v.quests.failed, failed) {
		return
	}
	v.quests.failed = slices.Clone(failed)
	v.questSerial++
}

// SetQuestsNone sets the line of the plaque a QUESTS card with no quest shows.
func (v *Viewer) SetQuestsNone(s string) {
	if v.quests.none != s {
		v.quests.none = s
		v.questSerial++
	}
}

// SetQuestCardMode says whether the map has the QUESTS card; it decides what
// the W key does (the mission key table, rows asking for a card).
func (v *Viewer) SetQuestCardMode(on bool) { v.questCardMode = on }

// ToggleQuests shows the QUESTS key's card, or hides it while it shows.
func (v *Viewer) ToggleQuests() { v.questsFlip = !v.questsFlip }

// questsShown reports whether the QUESTS key's card draws this frame.
func (v *Viewer) questsShown() bool {
	_, shown := v.shownKeyCard()
	return shown
}

// Quests is the QUESTS panel's title and texts; no texts while none shows.
func (v *Viewer) Quests() (string, []string) { return v.quests.title, slices.Clone(v.quests.lines) }

// texts are the card's title and its quests, or the plaque's line.
func (q questPanel) texts() []string {
	if len(q.lines) == 0 {
		return []string{q.title, q.none}
	}
	return append([]string{q.title}, q.lines...)
}

// questLines are texts wrapped to width and each line spread over it, the last included, from
// at, one line every pitch, as a quest's line draws on the QUESTS panel and
// on a session Inn's card board; y is below the last line.
func questLines(f *text.Font, texts []string, at image.Point, width, pitch int, ink color.RGBA) (lines []dialogLine, y int) {
	y = at.Y
	for _, s := range texts {
		for _, ln := range noticeRowLines(f, noticeRow{{Text: s}}, width, 0, func(s string) string { return s }) {
			var b strings.Builder
			for _, r := range ln.runs {
				b.WriteString(r.Text)
			}
			lines = append(lines, dialogLine{Runs: []inkRun{{Text: b.String()}}, At: image.Pt(at.X, y), Ink: ink, Justify: true, Width: width})
			y += pitch
		}
	}
	return lines, y
}

// DrawQuestText draws a quest's line on dst from at as the QUESTS panel
// draws its lines: wrapped to width, each line spread over it, pitch apart.
func DrawQuestText(dst *image.RGBA, f *text.Font, s string, at image.Point, width, pitch int, ink color.RGBA) {
	if f == nil || f.Height() <= 0 || pitch <= 0 {
		return
	}
	lines, _ := questLines(f, []string{s}, at, width, pitch, ink)
	drawDialogLines(dst, f, lines)
}

// card composes the QUESTS card through the tip panel's builder, its frame's
// top-left corner at the picture's origin; nil for no font or no quest.
func (q questPanel) card(f *text.Font, art *TipPanelArt, mark, tick, cross image.Image) *image.RGBA {
	if f == nil || f.Height() <= 0 {
		return nil
	}
	if len(q.lines) == 0 {
		if q.none == "" {
			return nil
		}
		box := image.Rect(0, 0, questPanelW+frameRows[frameTip].shadow, tipFrameHeight(f.Height()+2*questPanelInset))
		out := image.NewRGBA(box)
		line := dialogLine{Runs: []inkRun{{Text: q.none}}, At: image.Pt((questPanelW-f.Advance(q.none))/2, (box.Dy()-frameRows[frameTip].shadow-f.Height())/2), Ink: messageInkColor(MessageGrey), Shadow: messageShadow}
		ComposeTipPanel(out, TipPanelView{Rect: box, Art: art, Font: f, list: &[]dialogLine{line}})
		return out
	}
	shadow := frameRows[frameTip].shadow
	ink := messageInkColor(MessageGrey)
	pitch := f.Height() + messageLinePad
	title := dialogLine{Runs: []inkRun{{Text: q.title}}, At: image.Pt((questPanelW-f.Advance(q.title))/2, questPanelInset),
		Ink: ink, Shadow: messageShadow}
	lines := []dialogLine{title}
	y := questRowsTop
	marks := make([]int, len(q.lines))
	for i, s := range q.lines {
		rowInk := ink
		if tickMask(q.done, i) != 0 {
			rowInk = messageInkColor(MessageWhite)
		}
		if tickMask(q.failed, i) != 0 {
			rowInk = questFailedInk
		}
		rows, end := questLines(f, []string{s}, image.Pt(questTextX, y), questTextW, pitch, rowInk)
		lines = append(lines, rows...)
		marks[i] = y - questMarkRise
		// A text longer than the step holds keeps all its lines (DIV-6226).
		y = max(end, y+questRowStep)
	}
	box := image.Rect(0, 0, questPanelW+shadow, tipFrameHeight(y+questRowStep))
	out := image.NewRGBA(box)
	ComposeTipPanel(out, TipPanelView{Rect: box, Art: art, Font: f, list: &lines})
	for i, my := range marks {
		at := image.Pt(questMarkX-1, my)
		on, mask := tick, tickMask(q.done, i)
		if tickMask(q.failed, i) != 0 {
			on, mask = cross, 1
		}
		drawChoiceGroup(out, nil, choiceGroup{Kind: choiceCheck, Rect: image.Rectangle{Min: at, Max: at.Add(image.Pt(questMarkSize, questMarkSize))},
			Labels: []string{""}, Off: mark, On: on, Mask: mask})
	}
	return out
}

// questFailedInk is the line of a lost quest, as the original's card shows it.
var questFailedInk = color.RGBA{R: 255, G: 64, B: 64, A: 255}

// tickMask is the checkbox mask of quest i: its box ticked when it is done.
func tickMask(done []bool, i int) uint32 {
	if i < len(done) && done[i] {
		return 1
	}
	return 0
}

func (v *Viewer) SetQuestFeed(feed func()) {
	v.questFeed = feed
	v.RefreshQuests()
}

func (v *Viewer) RefreshQuests() {
	if v.questFeed != nil {
		v.questFeed()
	}
}

// SetQuestTargets sets the ids of the units the open quests name; each is
// marked in the view by the selection mark's own placement.
func (v *Viewer) SetQuestTargets(ids []uint32) { v.questTargets = slices.Clone(ids) }

// QuestTargets are the ids of the units the open quests name, as the view
// last marked them.
func (v *Viewer) QuestTargets() []uint32 { return slices.Clone(v.questTargets) }

// questTargetScreenRects places the mark of every living, visible unit a quest
// names.
func (v *Viewer) questTargetScreenRects() []screenRect {
	var seen []MapEntity
	for _, e := range v.entities {
		if e.Life != LifeDead && slices.Contains(v.questTargets, e.ID) && v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y) {
			seen = append(seen, e)
		}
	}
	return v.entityGlyphRects(seen, terrain.SelectionMarkerRects)
}
