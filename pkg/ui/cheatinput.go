package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/text"
	"againrom/pkg/ui/widgetkit"
)

const cheatChatLimit = 256

// cheatChatHistoryLimit is how many sent lines the session remembers.
const cheatChatHistoryLimit = 50

type cheatInputState struct {
	chat     func(string)
	alt      func(byte)
	unlocked func() bool
	viewer   *Viewer
	open     bool
	line     string
	// history is the session's sent lines, oldest first; pos indexes the
	// recalled line (len(history) means the draft); draft is the typed line.
	history []string
	pos     int
	draft   string
	image   *ebiten.Image
	overlay textOverlay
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

func (a *App) stepCheatChat(in appInput) appInput {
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
	} else if !in.Unfocused {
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
		default:
			if !in.Viewer.Alt {
				keys := textInputKeys(in)
				rules := TextInputRules{AppendOnly: true, SplitLineBreaks: true, ByteLimit: cheatChatLimit}
				if keys.Backspace {
					c.line = widgetkit.EditText(TextInputState{Text: c.line}, TextInputKeys{Backspace: true}, rules).Text
					if n := len(c.history); c.line == "" && n > 0 {
						c.line = c.history[n-1]
						c.history = slices.Delete(c.history, n-1, n)
					}
					keys.Backspace = false
				}
				if keys.Typed != "" {
					c.line = widgetkit.EditText(TextInputState{Text: c.line}, keys, rules).Text
				}
				c.pos = len(c.history)
			}
		}
	}
	return in.passing(passCheatChat)
}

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

func (a *App) cheatChatPicture() (*image.RGBA, image.Point) {
	v := a.flow.viewer
	if !a.cheatInput.open || a.flow.screen != ScreenMap || v == nil || v.popupOpen() || a.cheatInput.viewer != v || v.font == nil {
		return nil, image.Point{}
	}
	line := make([]byte, 0, len(a.cheatInput.line))
	for _, r := range a.cheatInput.line {
		b, ok := byte(r), r >= 32 && r < 127
		if a.flow.encodeMenuKey != nil {
			b, ok = a.flow.encodeMenuKey(r)
		}
		if !ok {
			b = '?'
		}
		line = append(line, b)
	}
	width := max(1, v.cam.ViewW-2*messageOriginX)
	for len(line) > 0 && v.font.Advance("> "+string(line)+"_")+8 > width {
		line = line[1:]
	}
	if v.font.Height() <= 0 {
		return nil, image.Point{}
	}
	pic := image.NewRGBA(image.Rect(0, 0, width, v.font.Height()+messageShadow+8))
	draw.Draw(pic, pic.Bounds(), &image.Uniform{C: color.RGBA{R: 8, G: 8, B: 8, A: 230}}, image.Point{}, draw.Src)
	caption := "> " + string(line) + "_"
	v.font.DrawFlat(pic, caption, 4+messageShadow, 4+messageShadow, messageShadowColor)
	v.font.Draw(pic, caption, 4, 4, messageInkColor(MessageWhite))
	return pic, image.Pt(messageOriginX, max(messageOriginY, v.cam.ViewH-pic.Bounds().Dy()-messageOriginY))
}

func (a *App) drawCheatChat(screen *ebiten.Image) {
	v := a.flow.viewer
	if v == nil || !v.place.Valid() {
		return
	}
	var at image.Point
	pic, blit, calls := glyphPicture(true, func() *image.RGBA {
		pic, point := a.cheatChatPicture()
		at = point
		return pic
	})
	if pic == nil {
		return
	}
	c := &a.cheatInput
	if !v.textSmoothingEnabled {
		blit, calls = pic, nil
	}
	ensureLayerImage(&c.image, pic.Bounds().Size()).WritePixels(blit.Pix)
	ox, oy := v.place.Origin()
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(v.place.Scale(), v.place.Scale())
	op.GeoM.Translate(ox+float64(at.X)*v.place.Scale(), oy+float64(at.Y)*v.place.Scale())
	screen.DrawImage(c.image, &op)
	if len(calls) > 0 {
		c.overlay.draw(screen, calls, v.place.Scale(), ox+float64(at.X)*v.place.Scale(), oy+float64(at.Y)*v.place.Scale())
	}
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
