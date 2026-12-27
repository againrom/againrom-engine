package ui

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	"againrom/pkg/render/debugtext"
	"againrom/pkg/render/menu"
)

// SetSoundFault opens the notice window over the main menu that says why the
// game has no sound; nil opens none (SESS-333). Ok, Enter and Escape close it.
func (a *App) SetSoundFault(fault error) {
	if fault == nil {
		return
	}
	why := fault.Error()
	if errors.Is(fault, errNoSoundDevice) {
		a.soundLossTold = true
		why = a.flow.noticeWord("sound.fault.none")
	}
	a.addMenuNotice("sound.fault.title", "sound.fault.line", why)
}

func (f *flow) noticeWord(id string) string {
	if f.menuFont == nil {
		return AuthoredWords().Engine.Text(id)
	}
	return f.word(id)
}

func (a *App) addMenuNotice(title, line string, args ...any) {
	f := a.flow
	title, line = f.noticeWord(title), fmt.Sprintf(f.noticeWord(line), args...)
	if f.menuFont != nil {
		title, line = f.menuText(title), f.menuText(line)
	}
	a.hasMenu = false
	f.addNoticeText(title, line)
}

// addNoticeText takes bytes already in the menu font.
func (f *flow) addNoticeText(title, line string) {
	text := title + "\n\n" + line
	if f.menuFont == nil {
		if f.msg != "" {
			text = f.msg + "\n" + text
			f.clearMessage()
		}
		text = canvasNoticeLines(text)
	}
	if f.menuBox == nil {
		f.menuBox = f.textBox(text)
	} else {
		f.menuBox.Runs = append(f.menuBox.Runs, f.textBox("\n"+text).Runs...)
	}
	b := f.menuBox
	if f.menuFont != nil && b.LinePitch > 0 {
		l := b.layout(f.menuFont, townBoxPanel)
		if len(b.noticeLines(f.menuFont, l, connectDisplay)) > len(l.Lines) {
			b.Dialog = Dialog{Runs: b.Runs, Answers: b.Answers}
		}
	}
}

// tellSoundLoss says once that the sound device did not open, over the main
// menu or on the map, whichever the player has before him first. A device
// lost after it opened says nothing.
func (a *App) tellSoundLoss(now time.Time) {
	f := a.flow
	lost, opened := soundOutput.Load().lost(now)
	if a.soundLossTold || !lost || opened {
		return
	}
	switch {
	case f.screen == ScreenMenu && f.menuBox == nil:
		a.SetSoundFault(errNoSoundDevice)
	case f.screen == ScreenMap && !f.popupOpen():
		line := f.menuText(fmt.Sprintf(f.word("sound.fault.line"), f.word("sound.fault.none")))
		a.soundLossTold = f.showTextNotice(line)
	}
}

// SetCrashNotice adds the location of the previous crash report to the menu.
func (a *App) SetCrashNotice(path string, seen func()) {
	a.addMenuNotice("crash.title", "crash.line", filepath.Base(path), filepath.Dir(path))
	a.menuNoticeSeen(seen)
}

func (a *App) menuNoticeSeen(seen func()) {
	if seen == nil {
		return
	}
	f := a.flow
	join := func(previous func()) func() {
		if previous == nil {
			return seen
		}
		return func() {
			previous()
			seen()
		}
	}
	b := f.menuBox
	b.seen = join(b.seen)
	if f.menuFont == nil {
		b.seenTop = noticeMaxTop(len(b.Runs), canvasNoticeRows)
	} else if b.LinePitch == 0 {
		l := b.layout(f.menuFont, townBoxPanel)
		b.seenTop = noticeMaxTop(len(b.noticeLines(f.menuFont, l, connectDisplay)), l.List.Rows)
	}
}

// SetSavesNotice says over the main menu which folder holds the saves now. It
// is said once, so it joins a notice that is open already.
func (a *App) SetSavesNotice(dir string, names []string, seen func()) {
	if len(names) != 0 {
		a.addMenuNotice("save.other.title", "save.other.line", dir, strings.Join(names, "\n"))
		a.menuNoticeSeen(seen)
		return
	}
	a.addMenuNotice("save.moved.title", "save.moved.line", dir)
}

// stepMenuBox drives the menu notice. Only a box with a font blocks the
// main menu.
func (a *App) stepMenuBox(in appInput) bool {
	b := a.flow.menuBox
	if b == nil {
		return false
	}
	if a.flow.menuFont == nil {
		if in.Unfocused {
			return false
		}
		if in.Enter || in.PrimaryPressed || in.Load {
			a.closeMenuBox()
			return false
		}
		top := textTop(noticeList, in, b.top, canvasNoticeRows, noticeMaxTop(len(b.Runs), canvasNoticeRows))
		if top != b.top {
			b.top, a.hasMenu = top, false
		}
		return false
	}
	a.hasMenu = false
	a.sel.Move(0)
	if a.stepTextBox(b, in) {
		a.closeMenuBox()
	}
	return true
}

// closeMenuBox closes the notice that stands over the main menu now and
// reports whether one did.
func (a *App) closeMenuBox() bool {
	if a.flow.screen != ScreenMenu || a.flow.menuBox == nil {
		return false
	}
	a.flow.menuBox, a.hasMenu = nil, false
	return true
}

// composeMenuBox draws the open notice over the composed menu.
func (a *App) composeMenuBox(dst *image.RGBA) {
	f := a.flow
	b := f.menuBox
	if b == nil && f.menuFont == nil && f.msg != "" {
		b = f.textBox(canvasNoticeLines(f.msg))
	}
	if b == nil {
		return
	}
	if f.menuFont != nil {
		a.composeTextBox(dst, f.menuFont, b)
		return
	}
	for i, row := range b.Runs[b.top:min(b.top+canvasNoticeRows, len(b.Runs))] {
		debugtext.Draw(dst, row[0].Text, canvasNoticeLeft, canvasNoticeTop+i*canvasNoticeLine)
	}
}

const (
	canvasNoticeLeft = 8
	canvasNoticeTop  = 8
	canvasNoticeLine = debugtext.LineHeight
	canvasNoticeRows = (menu.FrameH - canvasNoticeTop) / canvasNoticeLine
	canvasNoticeCols = 104
)

// canvasNoticeLines splits text into drawn lines: each newline starts a line,
// and a line past canvasNoticeCols runes continues on the next.
func canvasNoticeLines(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		r := []rune(line)
		for len(r) > canvasNoticeCols {
			out = append(out, string(r[:canvasNoticeCols]))
			r = r[canvasNoticeCols:]
		}
		out = append(out, string(r))
	}
	return strings.Join(out, "\n")
}
