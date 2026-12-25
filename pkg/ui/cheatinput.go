package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/text"
	"againrom/pkg/ui/widgetkit"
)

// cheatChatLimit is the second game's EN whole message in one-byte characters
// (R2-ENGINE-6121), taken for both languages (DIV-2546).
const cheatChatLimit = 255

// cheatChatHistoryLimit is how many sent lines the session remembers.
const cheatChatHistoryLimit = 50

const (
	chatPrompt   = "> "
	chatRowLimit = 3
)

// chatSeparators end a word of the chat line for Ctrl+Backspace and Tab.
const chatSeparators = " ,.:;"

// chatInput are the chat line's edit rules (R2-ENGINE-6051).
var chatInput = TextInputRules{AppendOnly: true, SplitLineBreaks: true, Limit: cheatChatLimit, WordBreaks: chatSeparators}

type cheatInputState struct {
	chat     func(string)
	alt      func(byte)
	unlocked func() bool
	names    func() []string
	viewer   *Viewer
	open     bool
	line     string
	// history is the session's sent lines, oldest first; pos indexes the
	// recalled line (len(history) means the draft); draft is the typed line.
	history []string
	pos     int
	draft   string
	caret   caretBlink
}

var altLetterKeys = [...]ebiten.Key{
	ebiten.KeyA, ebiten.KeyB, ebiten.KeyC, ebiten.KeyD, ebiten.KeyE, ebiten.KeyF,
	ebiten.KeyG, ebiten.KeyH, ebiten.KeyI, ebiten.KeyJ, ebiten.KeyK, ebiten.KeyL,
	ebiten.KeyM, ebiten.KeyN, ebiten.KeyO, ebiten.KeyP, ebiten.KeyQ, ebiten.KeyR,
	ebiten.KeyS, ebiten.KeyT, ebiten.KeyU, ebiten.KeyV, ebiten.KeyW, ebiten.KeyX,
	ebiten.KeyY, ebiten.KeyZ,
}

func readAltLetter(alt bool, pressed func(ebiten.Key) bool) byte {
	if alt {
		for i, key := range altLetterKeys {
			if pressed(key) {
				return byte('A' + i)
			}
		}
	}
	return 0
}

// SetCheatCommands installs mission chat and debug-command destinations.
func (a *App) SetCheatCommands(chat func(string), alt func(byte)) {
	a.cheatInput.chat, a.cheatInput.alt = chat, alt
	if chat == nil {
		a.cheatInput.open, a.cheatInput.line = false, ""
	}
}

// SetCheatPrivilege installs the cheat-privilege test; nil means locked.
func (a *App) SetCheatPrivilege(unlocked func() bool) { a.cheatInput.unlocked = unlocked }

// SetChatNames installs the human players' names Tab completes.
func (a *App) SetChatNames(names func() []string) { a.cheatInput.names = names }

// completeChatName puts the first player's name that starts with the last word
// of the line's last row in that word's place; a = or - at the front of the
// row is no part of the word (R2-ENGINE-6052, R2-ENGINE-6119).
func (a *App) completeChatName() {
	c := &a.cheatInput
	row := c.line
	if v := c.viewer; v != nil && v.font != nil {
		_, last, _ := a.chatRows(v, c.line)
		row = string([]rune(c.line)[last:])
	}
	at := strings.LastIndexAny(row, chatSeparators) + 1
	if at == 0 && (strings.HasPrefix(row, "=") || strings.HasPrefix(row, "-")) {
		at = 1
	}
	at += len(c.line) - len(row)
	if at == len(c.line) || c.names == nil {
		return
	}
	fold := func(s string) string {
		b := []byte(a.flow.menuDisplayText(s))
		for i := range b {
			b[i] = gameMenuLower(b[i], a.flow.menuSelector())
		}
		return string(b)
	}
	word := fold(c.line[at:])
	for _, name := range c.names() {
		if strings.HasPrefix(fold(name), word) {
			if line := c.line[:at] + name; utf8.RuneCountInString(line) <= cheatChatLimit {
				c.line, c.pos = line, len(c.history)
			}
			return
		}
	}
}

func (a *App) cheatsUnlocked() bool {
	return a.cheatInput.unlocked != nil && a.cheatInput.unlocked()
}

func (a *App) dispatchCheatAlt(letter byte) {
	if letter == 'S' {
		a.requestScreenshot()
		return
	}
	if letter >= 'B' && letter <= 'Y' && letter != 'S' && a.cheatInput.alt != nil {
		a.cheatInput.alt(letter)
	}
}

func (f *flow) missionCheatInput() bool {
	if f.viewer == nil {
		return false
	}
	switch f.screen {
	case ScreenMap:
		return true
	case ScreenGameMenu:
		return f.menuBack == ScreenMap
	case ScreenSave:
		return f.saveScreen != nil && f.saveScreen.request.OnMap
	case ScreenLoad:
		return f.loadBack == ScreenMap || f.loadBack == ScreenGameMenu && f.menuBack == ScreenMap
	}
	return false
}

func (a *App) stepCheatChat(in appInput, now time.Time) appInput {
	c := &a.cheatInput
	v := a.flow.viewer
	if a.flow.screen != ScreenMap || v == nil || a.flow.popupOpen() && !v.HelpOpen() || v.goldModalOpen() || c.viewer != v {
		c.open, c.line = false, ""
	}
	if v != nil && v.HelpOpen() {
		return in
	}
	if !c.open {
		if c.chat == nil || in.Unfocused || !in.Enter || a.flow.screen != ScreenMap || v == nil || a.flow.popupOpen() || v.goldModalOpen() {
			return in
		}
		c.open, c.line, c.viewer = true, "", v
		c.pos, c.draft = len(c.history), ""
		c.caret.reset(now)
	} else if !in.Unfocused {
		c.caret.tick(now)
		switch {
		case in.Escape:
			c.open, c.line = false, ""
		case in.Enter:
			line := c.line
			c.open, c.line = false, ""
			if line != "" && c.chat != nil {
				c.remember(line)
				c.chat(line)
			}
		case in.Up || in.Down:
			c.recall(in.Up)
		case in.PaneMode:
			a.completeChatName()
		default:
			if !in.Viewer.Alt {
				keys := textInputKeys(in)
				keys.Typed = typedWithout(keys.Typed, v.refusedText)
				rules := chatInput
				if keys.Backspace {
					word := keys.Ctrl && c.line != ""
					c.line = widgetkit.EditText(TextInputState{Text: c.line}, TextInputKeys{Backspace: true, Ctrl: word}, rules).Text
					if !word {
						c.line = trimChatFront(c.line)
					}
					if n := len(c.history); !word && c.line == "" && n > 0 {
						c.line = trimChatFront(c.history[n-1])
						c.history = slices.Delete(c.history, n-1, n)
					}
					keys.Backspace = false
				}
				if keys.Typed != "" {
					if v.font != nil {
						rules.Fits = func(line string) bool {
							_, _, held := a.chatRows(v, line)
							return held == utf8.RuneCountInString(line)
						}
					}
					c.line = widgetkit.EditText(TextInputState{Text: c.line}, keys, rules).Text
				}
				c.pos = len(c.history)
			}
		}
	}
	return in.passing(passCheatChat)
}

// trimChatFront drops the blanks at the front of a chat line, as Backspace
// does (MENU-087).
func trimChatFront(s string) string { return strings.TrimLeft(s, " \t\r\n\v\f") }

// remember keeps a sent line, once when it repeats the newest one.
func (c *cheatInputState) remember(line string) {
	if n := len(c.history); n > 0 && c.history[n-1] == line {
		return
	}
	if len(c.history) == cheatChatHistoryLimit {
		c.history = c.history[1:]
	}
	c.history = append(c.history, line)
}

// recall moves through the history; Down past the newest restores the draft.
func (c *cheatInputState) recall(up bool) {
	if c.pos == len(c.history) {
		c.draft = c.line
	}
	switch {
	case up && c.pos > 0:
		c.pos--
	case !up && c.pos < len(c.history):
		c.pos++
	default:
		return
	}
	if c.pos == len(c.history) {
		c.line = c.draft
	} else {
		c.line = c.history[c.pos]
	}
}

func (a *App) cheatChatOpen() bool { return a.cheatInput.open }

func (a *App) cheatChatPicture() (*image.RGBA, image.Point) {
	v := a.flow.viewer
	if !a.cheatInput.open || a.flow.screen != ScreenMap || v == nil || v.popupOpen() || a.cheatInput.viewer != v || v.font == nil {
		return nil, image.Point{}
	}
	width := max(1, v.cam.ViewW-2*messageOriginX)
	rows, _, _ := a.chatRows(v, a.cheatInput.line)
	height := v.font.Height()
	if height <= 0 {
		return nil, image.Point{}
	}
	pic := image.NewRGBA(image.Rect(0, 0, width, len(rows)*height+messageShadow+8))
	at := image.Pt(4, 4)
	field := editField{Rect: pic.Bounds(), Focus: true, Phase: a.cheatInput.caret.on(), Look: &editLook{Plain: true, Fill: true, Ground: color.RGBA{R: 8, G: 8, B: 8, A: 230}, Tail: "_", At: &at}}
	drawEditField(pic, field, func(at image.Point) {
		for i, row := range rows {
			caption, x := row, at.X
			if i == 0 {
				caption = chatPrompt + row
			} else {
				x += v.font.Advance(chatPrompt)
			}
			if i == len(rows)-1 {
				caption = field.Shown(caption)
			}
			v.font.DrawFlat(pic, caption, x+messageShadow, at.Y+i*height+messageShadow, messageShadowColor)
			v.font.Draw(pic, caption, x, at.Y+i*height, messageInkColor(MessageWhite))
		}
	})
	// On the map view's left edge and bottom, above an open band (MENU-241,
	// R2-ENGINE-6050).
	return pic, image.Pt(0, max(0, v.cam.ViewH-pic.Bounds().Dy()))
}

// chatRows breaks a chat line, in the install's bytes, into the rows it shows
// (chatRule) and counts the characters before the last row and those the rows
// hold: what follows a full last row is not held.
func (a *App) chatRows(v *Viewer, line string) (rows []string, last, held int) {
	drawn := make([]byte, 0, len(line))
	for _, r := range line {
		b, ok := byte(r), r >= 32 && r < 127
		if a.flow.encodeMenuKey != nil {
			b, ok = a.flow.encodeMenuKey(r)
		}
		if !ok {
			b = '?'
		}
		drawn = append(drawn, b)
	}
	width := v.cam.ViewW - 2*messageOriginX - 8 - v.font.Advance(chatPrompt) - v.font.Advance("_")
	for _, l := range chatRule.lines(lineBox{Measure: v.font.Advance, Width: width, MaxLines: chatRowLimit}, inkRun{Text: string(drawn)}) {
		rows, last, held = append(rows, l.Text()), l.From, l.To
	}
	return rows, last, held
}

func (a *App) HeadlessChatState() (string, bool) {
	return a.cheatInput.line, a.cheatInput.open
}

func (a *App) headlessChatFrame() (*image.RGBA, error) {
	var pic *image.RGBA
	text.Record(func() { pic, _ = a.cheatChatPicture() })
	if pic == nil {
		return nil, fmt.Errorf("headless chat: no open chat with a mission font")
	}
	return pic, nil
}
