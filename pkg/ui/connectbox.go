package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"againrom/pkg/render/text"
	"againrom/pkg/ui/widgetkit"
)

// ConnectionWords are the multiplayer connection boxes' words: Select
// Connection's title and its one protocol row, TCP/IP Settings' title and
// prompt ('#' breaks a line), Create or Join Game's title, its list heads
// and buttons, and the boxes' Ok and Cancel.
type ConnectionWords struct {
	Select, Head, Protocol, Settings, Prompt string
	CreateOrJoin, Games, Players             string
	Join, Create, OK, Cancel                 string
}

func defaultConnectionWords() ConnectionWords {
	return ConnectionWords{Select: "Select Connection for Multiplayer Game", Head: "Select Connection", Protocol: "Internet TCP/IP Connection For DirectPlay",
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
	}{{&w.Select, d.Select}, {&w.Head, d.Head}, {&w.Protocol, d.Protocol},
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
	// connectRename is the character page's Rename box over the page.
	connectRename
	// connectLobby is Create or Join Game holding a hosted or joined
	// network game: its map under Games, its players under Players.
	connectLobby
)

// connectNameLimit is the most bytes a character's name holds (a2c A).
const connectNameLimit = 31

// The answers of Create or Join Game, left to right.
const (
	connectGamesButton = iota
	connectJoin
	connectCreate
)

// connectAddressLimit is the most bytes the TCP/IP Settings field holds.
const connectAddressLimit = 63

var (
	// The boxes' titles, prompt and rows stand in the answers' grey; the
	// selected row and the Games head in gold (owner's pictures of the
	// original).
	connectInk, connectGold = pushButtonIdleInk, tavernCardText
	// connectSettingsBox is TCP/IP Settings' window: the title, the prompt
	// at the left under it, the field under the prompt, Ok and Cancel at
	// the bottom.
	connectSettingsBox = Dialog{ShapeSize: image.Pt(576, 224), TitleTop: 28, TextTop: 54, TextWidth: 502, LinePitch: 17,
		AnswerSize: image.Pt(166, 21), AnswerGap: 84, AnswerBottom: 30,
		TitleInk: connectInk, TextInk: connectInk, TextLeft: true}
	connectFieldRect = image.Rect(37, 80, 543, 105)
	// connectSelectBox is Select Connection's window: six framed rows, Ok
	// and Cancel wide under them; the one row is the selected one.
	connectSelectBox = Dialog{Window: image.Pt(576, 288), ListTop: 82, ListRows: 6, ListMargin: 42,
		HasSelectedRow: true, SelectedRow: 0, HeadInks: []color.RGBA{connectGold},
		AnswerSize: image.Pt(166, 21), AnswerGap: 84, AnswerBottom: 30, TitleInk: connectInk, TextInk: connectGold}
	// connectGamesBox is Create or Join Game's window as the owner's
	// picture of the original has it: two lists of nine framed rows under
	// their heads, the four answers inside the corner ornaments.
	connectGamesBox = Dialog{Window: image.Pt(584, 352), ListTop: 80, ListRows: 9, ListMargin: 53,
		HeadLift: 9, ListBarGap: 3,
		AnswerSize: image.Pt(90, 22), AnswerGap: 22, AnswerBottom: 30,
		TitleInk: connectInk, HeadInks: []color.RGBA{connectGold, connectInk}}
)

// connection is the multiplayer connection boxes over the character page
// (DIV-5196): the open box, the character whose Accept opened it, and the
// TCP/IP Settings field, whose text is kept for the session.
type connection struct {
	stage     connectStage
	character string
	// creates is a page the menu's Server button opened: Create or Join Game
	// is answered with Create and never shown.
	creates bool
	run     dialogRun
	// selectRun is Select Connection's window beneath TCP/IP Settings
	// (DIV-6200): drawn without focus or hover, it takes no input.
	selectRun dialogRun
	address   string
	caret     int
	// name is the Rename box's field, listed the name it opened with and
	// renameWord its title.
	name, listed, renameWord string
	// under is the generator whose last page the boxes stand over after its
	// Accept; nil stands them over the character page.
	under *Chargen
	// game is the network game the lobby box holds, hosting whether this
	// player hosts it, and source the map the host chose.
	game    NetGame
	hosting bool
	source  string
	lobby   NetLobby
}

func (c *connection) open() bool { return c.stage != connectClosed }

// overGenerator is the generator the open box stands over, or nil.
func (c *connection) overGenerator() *Chargen {
	if !c.open() || c.under == nil || c.under.setup.PreCreate == nil {
		return nil
	}
	return c.under
}

// text is the open box's field text: the name in the Rename box, else the
// address; fielded reports whether the open box has a field.
func (c *connection) text() *string {
	if c.stage == connectRename {
		return &c.name
	}
	return &c.address
}

func (c *connection) fielded() bool { return c.stage == connectSettings || c.stage == connectRename }

// edit applies the field's keys: the address takes printable ASCII without
// spaces; the name takes each letter the install's encoder stores as one
// byte, so its bound counts the stored bytes.
func (c *connection) edit(keys TextInputKeys, encode func(rune) (byte, bool)) {
	rules := TextInputRules{ByteUnits: true, Limit: connectAddressLimit, Accept: func(r rune) bool { return r > 0x20 && r <= 0x7e }}
	if c.stage == connectRename {
		rules = TextInputRules{Limit: connectNameLimit, Accept: func(r rune) bool {
			_, ok := encode(r)
			return ok
		}}
	}
	t := c.text()
	s := widgetkit.EditText(TextInputState{Text: *t, Caret: c.caret, Anchor: c.caret}, keys, rules)
	*t, c.caret = s.Text, s.Caret
}

// field is the open box's field as drawn: the text's end that fits, the
// caret after the typed text; display turns the text into the font's bytes.
func (c *connection) field(font *text.Font, phase bool, display func(string) string) *dialogEdit {
	e := editField{Rect: connectFieldRect, TextH: listFallbackPitch - listPitchExtra, Focus: true, Phase: phase}
	value := display(*c.text())
	shown, caret := value, min(c.caret, len(value))
	if font != nil {
		e.TextH = font.Height()
		start := 0
		for start < caret && font.Advance(value[start:caret]) > e.Rect.Dx()-16 {
			start++
		}
		shown = value[start:]
		for shown != "" && font.Advance(shown) > e.Rect.Dx()-12 {
			shown = shown[:len(shown)-1]
		}
		e.Caret = font.Advance(value[start:caret])
	}
	return &dialogEdit{Field: e, Line: &dialogLine{Runs: []inkRun{{Text: shown}}, Ink: listRowInk}}
}

// connectionDialog is the box of stage in the installed words.
func (f *flow) connectionDialog(stage connectStage) Dialog {
	w := f.connectionWords()
	switch stage {
	case connectSelect:
		d := connectSelectBox
		d.Title, d.Heads, d.Runs, d.Answers = w.Select, []string{w.Head}, []noticeRow{{{Text: w.Protocol}}}, dialogAnswers(w.OK, w.Cancel)
		return d
	case connectSettings:
		// The prompt stands on one line, as the original's box shows it.
		d := connectSettingsBox
		d.Title, d.Answers = w.Settings, dialogAnswers(w.OK, w.Cancel)
		d.Runs = []noticeRow{{{Text: strings.ReplaceAll(w.Prompt, "#", " ")}}}
		return d
	case connectGames:
		d := connectGamesBox
		d.Title, d.Heads = w.CreateOrJoin, []string{w.Games, w.Players}
		// Games lists no game; Join needs a join seam and the address the
		// TCP/IP Settings field holds (DIV-5196). Join draws dark while no
		// game is listed (DIV-6200).
		noJoin := f.pages.characterFiles.Join == nil || f.loadUI.connect.address == ""
		d.Answers, d.Default = []dialogAnswer{{Label: w.Games, Disabled: true},
			{Label: w.Join, Disabled: noJoin, DisabledLook: len(d.Runs) == 0},
			{Label: w.Create}, {Label: w.Cancel}}, connectCreate
		return d
	case connectLobby:
		// The game's map stands under Games and its players under Players;
		// the host's Create starts it, alone while nobody has joined.
		c := &f.loadUI.connect
		d := connectGamesBox
		d.Title, d.Heads = w.CreateOrJoin, []string{w.Games, w.Players}
		if c.lobby.Map != "" {
			d.Runs = []noticeRow{{{Text: c.lobby.Map}}}
		}
		var players []noticeRow
		for _, name := range c.lobby.Players {
			players = append(players, noticeRow{{Text: f.menuText(name)}})
		}
		d.Lists = [][]noticeRow{players}
		d.Answers, d.Default = []dialogAnswer{{Label: w.Games, Disabled: true}, {Label: w.Join, Disabled: true},
			{Label: w.Create, Disabled: !c.hosting}, {Label: w.Cancel}}, connectCreate
		return d
	case connectRename:
		d := connectSettingsBox
		d.Title, d.Answers = f.loadUI.connect.renameWord, dialogAnswers(w.OK, w.Cancel)
		return d
	}
	return Dialog{}
}

// openRename opens the Rename box over the character page for the listed
// character entry, its field holding the name. A store that cannot rename
// opens nothing.
func (f *flow) openRename(entry SaveEntry, title string) {
	if f.pages.characterFiles.Rename == nil {
		return
	}
	c := &f.loadUI.connect
	c.character, c.name, c.listed, c.renameWord, c.under = entry.Name, entry.Label, entry.Label, title, nil
	f.showConnection(connectRename)
}

// renameCharacter is the Rename box's Ok: the store renames the file and
// the page lists again with that row selected; a refusal stands on the
// message line. The name it opened with writes nothing.
func (f *flow) renameCharacter() {
	c := &f.loadUI.connect
	var err error
	if c.name != c.listed {
		err = f.pages.characterFiles.Rename(c.character, c.name)
	}
	f.showConnection(connectClosed)
	f.loadUI.sheet = characterSheetCache{}
	character := c.character
	f.showCharacters(f.loadBack, func(s SaveEntry) bool { return s.Name == character })
	if err != nil {
		f.sayEngine(err.Error())
	}
}

// openConnection opens Select Connection over the character page for the
// character file named character. A store without a map choice opens
// nothing.
func (f *flow) openConnection(character string) {
	if c := f.pages.characterFiles; c.Maps == nil || c.Enter == nil {
		return
	}
	f.loadUI.connect.character, f.loadUI.connect.under = character, nil
	f.showConnection(connectSelect)
}

// showConnection shows the box of stage, connectClosed none.
func (f *flow) showConnection(stage connectStage) {
	c := &f.loadUI.connect
	c.stage, c.run = stage, dialogRun{Dialog: f.connectionDialog(stage)}
	c.selectRun = dialogRun{}
	if stage == connectSettings {
		// TCP/IP Settings stands over Select Connection, which stays
		// visible behind it (DIV-6200).
		c.selectRun = dialogRun{Dialog: f.connectionDialog(connectSelect)}
	}
	c.caret = utf8.RuneCountInString(*c.text())
	if stage == connectClosed {
		c.under = nil
	}
	f.loadUI.resetPointer()
}

// answerConnection takes the open box's answer: Ok goes one box on, Cancel
// one box back, and Select Connection's Cancel shows the character page.
// Create opens the character's map choice, on a page of the Server button Ok
// in TCP/IP Settings does; Games and Join do nothing.
func (f *flow) answerConnection(answer int) {
	c := &f.loadUI.connect
	switch {
	case c.stage == connectSelect && answer == 0:
		f.showConnection(connectSettings)
	case c.stage == connectSelect:
		f.showConnection(connectClosed)
	case c.stage == connectSettings && answer == 0 && c.creates:
		f.showConnection(connectClosed)
		f.chooseCharacterMap(c.character)
	case c.stage == connectSettings && answer == 0:
		f.showConnection(connectGames)
	case c.stage == connectSettings:
		f.showConnection(connectSelect)
	case c.stage == connectGames && answer == connectCreate:
		f.showConnection(connectClosed)
		f.chooseCharacterMap(c.character)
	case c.stage == connectGames && answer == connectJoin:
		f.joinGame()
	case c.stage == connectGames && answer > connectCreate:
		f.showConnection(connectSettings)
	case c.stage == connectLobby && answer == connectCreate:
		f.startGame()
	case c.stage == connectLobby && answer > connectCreate:
		f.closeGame()
		if c.creates {
			f.showConnection(connectSettings)
			return
		}
		f.showConnection(connectGames)
	case c.stage == connectRename && answer == 0:
		f.renameCharacter()
	case c.stage == connectRename:
		f.showConnection(connectClosed)
	}
}

// joinGame is Join: the game hosted at the TCP/IP Settings address, shown
// in the lobby box until the host starts it.
func (f *flow) joinGame() {
	c := &f.loadUI.connect
	g, err := f.pages.characterFiles.Join(c.character, c.address)
	if err != nil {
		f.sayEngine(err.Error())
		return
	}
	c.game, c.hosting, c.source, c.lobby = g, false, "", NetLobby{}
	f.showConnection(connectLobby)
}

// hostGame opens the lobby box over the character page for the game the
// character hosts on the chosen map.
func (f *flow) hostGame(character, source string, g NetGame) {
	c := &f.loadUI.connect
	c.character, c.under = character, nil
	c.game, c.hosting, c.source, c.lobby = g, true, source, NetLobby{}
	f.showConnection(connectLobby)
}

// startGame is the host's Create in the lobby: both players enter once the
// second has joined; alone, the host enters the map as without a network.
func (f *flow) startGame() {
	c := &f.loadUI.connect
	if c.game == nil || !c.hosting {
		return
	}
	if c.lobby.Ready {
		c.game.Start()
		f.pollGame()
		return
	}
	character, source := c.character, c.source
	f.closeGame()
	f.showConnection(connectClosed)
	f.enterCharacterMap(character, source)
}

// closeGame ends the lobby's game before its start.
func (f *flow) closeGame() {
	c := &f.loadUI.connect
	if c.game != nil {
		c.game.Close()
	}
	c.game, c.lobby = nil, NetLobby{}
}

// pollGame reads the lobby's game: a refusal closes the box with its line,
// an opened map is entered, and the box shows the map and the players.
func (f *flow) pollGame() {
	c := &f.loadUI.connect
	if c.stage != connectLobby || c.game == nil {
		return
	}
	l := c.game.Lobby()
	switch {
	case l.Refused != "":
		f.closeGame()
		f.showConnection(connectGames)
		f.sayEngine(l.Refused)
	case l.Open != nil:
		character := c.character
		c.game, c.lobby = nil, NetLobby{}
		f.showConnection(connectClosed)
		f.enterCharacterOpener(character, l.Open)
	default:
		if !slices.Equal(l.Players, c.lobby.Players) || l.Map != c.lobby.Map || l.Ready != c.lobby.Ready {
			c.lobby = l
			c.run.Dialog = f.connectionDialog(connectLobby)
		}
	}
}

// cancelConnection is Escape over a box: its Cancel, the last answer.
func (f *flow) cancelConnection() {
	f.answerConnection(len(f.loadUI.connect.run.Answers) - 1)
}

// stepConnection drives the open box: TCP/IP Settings' field takes the
// typed and editing keys, and an answer moves along the boxes.
func (a *App) stepConnection(v pageView, in appInput) {
	a.flow.pollGame()
	c := &v.ui.connect
	if !c.open() {
		return
	}
	if keys := textInputKeys(in); c.fielded() && !in.Unfocused && keys != (TextInputKeys{}) {
		c.edit(keys, a.flow.menuEncoder())
	}
	font := a.flow.menuFont
	l := c.run.layout(font, v.page.Panel)
	lines := len(c.run.Runs)
	if font != nil && l.LinePitch == 0 {
		lines = len(c.run.noticeLines(font, l, connectDisplay))
	}
	p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY)
	c.run.took = false
	answer, done := c.run.step(in, p, ok, l, lines)
	// An answer that can act requests the common control sound at its mouse
	// press (R2-ENGINE-3933); one that cannot takes no press.
	if c.run.took && c.stage != connectRename {
		a.playUISound(UISoundCommonControl)
	}
	if done {
		a.flow.answerConnection(answer)
	}
}

// connectDisplay draws the words as given: the install's are the font's
// bytes, the engine's are encoded when they are installed.
func connectDisplay(s string) string { return s }

// composeConnection draws the open box over the page. TCP/IP Settings is
// composed over Select Connection, which stands beneath it without focus
// or hover and with its first row selected (DIV-6200).
func (a *App) composeConnection(dst *image.RGBA, font *text.Font, v pageView, pointer image.Point, pointerOK bool) {
	c := &v.ui.connect
	if c.stage == connectSettings {
		c.selectRun.compose(dst, font, v.page.Panel, a.flow.menuArt, a.media.scroll, connectDisplay, image.Point{}, false)
	}
	if c.fielded() {
		c.run.Edit = c.field(font, a.blink.on(), a.flow.menuDisplayText)
	}
	c.run.compose(dst, font, v.page.Panel, a.flow.menuArt, a.media.scroll, connectDisplay, pointer, pointerOK)
}

// HeadlessConnection is the open connection box as a scenario reads it: its
// title, list heads, rows and answers, and the TCP/IP Settings field's text.
type HeadlessConnection struct {
	Title                string
	Heads, Rows, Answers []string
	Field                string
	// Players are the second list's rows; Disabled the answers no press takes.
	Players  []string
	Disabled []bool
}

// HeadlessConnectionAnswer takes answer i of the open connection box as a
// click on it does; a disabled answer takes nothing.
func (a *App) HeadlessConnectionAnswer(i int) error {
	if _, open := a.HeadlessConnection(); !open {
		return fmt.Errorf("no connection box is open")
	}
	c := &a.flow.loadUI.connect
	if i < 0 || i >= len(c.run.Answers) || c.run.Answers[i].Disabled {
		return fmt.Errorf("answer %d of %v takes no press", i, answerLabels(c.run.Answers))
	}
	a.flow.answerConnection(i)
	return nil
}

// HeadlessConnection reports the character page's open connection box.
func (a *App) HeadlessConnection() (HeadlessConnection, bool) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenLoad || !a.flow.loadUI.connect.open() {
		return HeadlessConnection{}, false
	}
	c := &a.flow.loadUI.connect
	out := HeadlessConnection{Title: c.run.Title, Heads: c.run.Heads, Answers: answerLabels(c.run.Answers), Field: *c.text()}
	rowText := func(row noticeRow) string {
		var b strings.Builder
		for _, r := range row {
			b.WriteString(r.Text)
		}
		return b.String()
	}
	for _, row := range c.run.Runs {
		out.Rows = append(out.Rows, rowText(row))
	}
	if len(c.run.Lists) > 0 {
		for _, row := range c.run.Lists[0] {
			out.Players = append(out.Players, rowText(row))
		}
	}
	for _, ans := range c.run.Answers {
		out.Disabled = append(out.Disabled, ans.Disabled)
	}
	return out, true
}
