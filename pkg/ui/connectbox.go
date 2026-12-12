package ui

import (
	"image"
	"strings"

	"againrom/pkg/render/text"
	"againrom/pkg/ui/widgetkit"
)

// ConnectionWords are the multiplayer connection boxes' words: Select
// Connection's title and its one protocol row, TCP/IP Settings' title and
// prompt ('#' breaks a line), Create or Join Game's title, its list heads
// and buttons, and the boxes' Ok and Cancel.
type ConnectionWords struct {
	Select, Protocol, Settings, Prompt string
	CreateOrJoin, Games, Players       string
	Join, Create, OK, Cancel           string
}

func defaultConnectionWords() ConnectionWords {
	return ConnectionWords{Select: "Select Connection for Multiplayer Game", Protocol: "Internet TCP/IP Connection For DirectPlay",
		Settings: "TCP/IP Settings", Prompt: "Enter the computer name or IP address, or leave it blank.",
		CreateOrJoin: "Create or Join Game", Games: "Games", Players: "Players", Join: "Join", Create: "Create", OK: "Ok", Cancel: "Cancel"}
}

// SetConnectionWords installs the connection boxes' words; an empty field
// keeps its default.
func (a *App) SetConnectionWords(w ConnectionWords) { a.flow.pages.connectionWords = w }

// connectionWords are the installed words, defaulting empty fields.
func (f *flow) connectionWords() ConnectionWords {
	w, d := f.pages.connectionWords, defaultConnectionWords()
	for _, p := range []struct {
		got *string
		def string
	}{{&w.Select, d.Select}, {&w.Protocol, d.Protocol},
		{&w.Settings, d.Settings}, {&w.Prompt, d.Prompt}, {&w.CreateOrJoin, d.CreateOrJoin}, {&w.Games, d.Games},
		{&w.Players, d.Players}, {&w.Join, d.Join}, {&w.Create, d.Create}, {&w.OK, d.OK}, {&w.Cancel, d.Cancel}} {
		if *p.got == "" {
			*p.got = p.def
		}
	}
	return w
}

// connectStage is the open connection box.
type connectStage uint8

const (
	connectClosed connectStage = iota
	connectSelect
	connectSettings
	connectGames
)

// The answers of Create or Join Game, left to right.
const (
	connectGamesButton = iota
	connectJoin
	connectCreate
)

// connectAddressLimit is the most bytes the TCP/IP Settings field holds.
const connectAddressLimit = 63

var (
	// connectSettingsBox is TCP/IP Settings' window: the prompt centred under
	// the title, the field under it, Ok and Cancel at the bottom.
	connectSettingsBox = Dialog{ShapeSize: image.Pt(320, 232), TextTop: 44, TextWidth: 280, LinePitch: 17,
		AnswerSize: image.Pt(96, 24), AnswerGap: 16, AnswerBottom: 20}
	connectFieldRect = image.Rect(40, 124, 280, 148)
)

// connection is the multiplayer connection boxes over the character page
// (DIV-5196): the open box, the character whose Accept opened it, and the
// TCP/IP Settings field, whose text is kept for the session.
type connection struct {
	stage     connectStage
	character string
	run       dialogRun
	address   string
	caret     int
}

func (c *connection) open() bool { return c.stage != connectClosed }

// edit applies the field's keys: printable ASCII without spaces.
func (c *connection) edit(keys TextInputKeys) {
	s := widgetkit.EditText(TextInputState{Text: c.address, Caret: c.caret, Anchor: c.caret}, keys,
		TextInputRules{ByteUnits: true, Limit: connectAddressLimit, Accept: func(r rune) bool { return r > 0x20 && r <= 0x7e }})
	c.address, c.caret = s.Text, s.Caret
}

// field is the TCP/IP Settings field as drawn: the address's end that fits,
// the caret after the typed text.
func (c *connection) field(font *text.Font, phase bool) *dialogEdit {
	e := editField{Rect: connectFieldRect, TextH: listFallbackPitch - listPitchExtra, Focus: true, Phase: phase}
	shown, caret := c.address, min(c.caret, len(c.address))
	if font != nil {
		e.TextH = font.Height()
		start := 0
		for start < caret && font.Advance(c.address[start:caret]) > e.Rect.Dx()-16 {
			start++
		}
		shown = c.address[start:]
		for shown != "" && font.Advance(shown) > e.Rect.Dx()-12 {
			shown = shown[:len(shown)-1]
		}
		e.Caret = font.Advance(c.address[start:caret])
	}
	return &dialogEdit{Field: e, Line: &dialogLine{Runs: []inkRun{{Text: shown}}, Ink: listRowInk}}
}

// connectionDialog is the box of stage in the installed words.
func (f *flow) connectionDialog(stage connectStage) Dialog {
	w := f.connectionWords()
	switch stage {
	case connectSelect:
		return Dialog{Title: w.Select, Runs: []noticeRow{{{Text: w.Protocol}}}, Answers: []string{w.OK, w.Cancel}}
	case connectSettings:
		d := connectSettingsBox
		d.Title, d.Answers = w.Settings, []string{w.OK, w.Cancel}
		for _, line := range strings.Split(w.Prompt, "#") {
			d.Runs = append(d.Runs, noticeRow{{Text: line}})
		}
		return d
	case connectGames:
		return Dialog{Title: w.CreateOrJoin, Heads: []string{w.Games, w.Players},
			Answers: []string{w.Games, w.Join, w.Create, w.Cancel}, Default: connectCreate}
	}
	return Dialog{}
}

// openConnection opens Select Connection over the character page for the
// character file named character. A store without a map choice opens
// nothing.
func (f *flow) openConnection(character string) {
	if c := f.pages.characterFiles; c.Maps == nil || c.Enter == nil {
		return
	}
	f.loadUI.connect.character = character
	f.showConnection(connectSelect)
}

// showConnection shows the box of stage, connectClosed none.
func (f *flow) showConnection(stage connectStage) {
	c := &f.loadUI.connect
	c.stage, c.run = stage, dialogRun{Dialog: f.connectionDialog(stage)}
	c.caret = len(c.address)
	f.loadUI.resetPointer()
}

// answerConnection takes the open box's answer: Ok goes one box on, Cancel
// one box back, and Select Connection's Cancel shows the character page.
// Create opens the character's map choice; Games and Join do nothing.
func (f *flow) answerConnection(answer int) {
	c := &f.loadUI.connect
	switch {
	case c.stage == connectSelect && answer == 0:
		f.showConnection(connectSettings)
	case c.stage == connectSelect:
		f.showConnection(connectClosed)
	case c.stage == connectSettings && answer == 0:
		f.showConnection(connectGames)
	case c.stage == connectSettings:
		f.showConnection(connectSelect)
	case c.stage == connectGames && answer == connectCreate:
		f.showConnection(connectClosed)
		f.chooseCharacterMap(c.character)
	case c.stage == connectGames && answer > connectCreate:
		f.showConnection(connectSettings)
	}
}

// cancelConnection is Escape over a box: its Cancel, the last answer.
func (f *flow) cancelConnection() {
	f.answerConnection(len(f.loadUI.connect.run.Answers) - 1)
}

// stepConnection drives the open box: TCP/IP Settings' field takes the
// typed and editing keys, and an answer moves along the boxes.
func (a *App) stepConnection(v pageView, in appInput) {
	c := &v.ui.connect
	if keys := textInputKeys(in); c.stage == connectSettings && !in.Unfocused && keys != (TextInputKeys{}) {
		c.edit(keys)
	}
	font := a.flow.menuFont
	l := c.run.layout(font, v.page.Panel)
	lines := len(c.run.Runs)
	if font != nil && l.LinePitch == 0 {
		lines = len(c.run.noticeLines(font, l, connectDisplay))
	}
	p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY)
	if answer, done := c.run.step(in, p, ok, l, lines); done {
		a.flow.answerConnection(answer)
	}
}

// connectDisplay draws the words as given: the install's are the font's
// bytes, the engine's are encoded when they are installed.
func connectDisplay(s string) string { return s }

// composeConnection draws the open box over the page.
func (a *App) composeConnection(dst *image.RGBA, font *text.Font, v pageView, pointer image.Point, pointerOK bool) {
	c := &v.ui.connect
	if c.stage == connectSettings {
		c.run.Edit = c.field(font, a.blink.on())
	}
	c.run.compose(dst, font, v.page.Panel, a.flow.menuArt, a.media.scroll, connectDisplay, pointer, pointerOK)
}

// HeadlessConnection is the open connection box as a scenario reads it: its
// title, list heads, rows and answers, and the TCP/IP Settings field's text.
type HeadlessConnection struct {
	Title                string
	Heads, Rows, Answers []string
	Field                string
}

// HeadlessConnection reports the character page's open connection box.
func (a *App) HeadlessConnection() (HeadlessConnection, bool) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenLoad || !a.flow.loadUI.connect.open() {
		return HeadlessConnection{}, false
	}
	c := &a.flow.loadUI.connect
	out := HeadlessConnection{Title: c.run.Title, Heads: c.run.Heads, Answers: c.run.Answers, Field: c.address}
	for _, row := range c.run.Runs {
		var b strings.Builder
		for _, r := range row {
			b.WriteString(r.Text)
		}
		out.Rows = append(out.Rows, b.String())
	}
	return out, true
}
