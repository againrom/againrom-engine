package ui

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	"againrom/pkg/render/debugtext"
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
	text := title + "\n\n" + line
	a.hasMenu = false
	if f.menuFont == nil {
		if f.msg != "" {
			text = f.msg + "\n" + text
		}
		f.sayInstall(text)
		return
	}
	if f.menuBox == nil {
		f.menuBox = f.textBox(text)
	} else {
		f.menuBox.Runs = append(f.menuBox.Runs, f.textBox("\n"+text).Runs...)
	}
	b := f.menuBox
	if b.LinePitch > 0 {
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
	if f.menuFont == nil {
		f.noticeSeen = join(f.noticeSeen)
		return
	}
	b := f.menuBox
	b.seen = join(b.seen)
	if b.LinePitch == 0 {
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

// stepMenuBox drives the main menu's open notice and reports whether one was
// open.
func (a *App) stepMenuBox(in appInput) bool {
	b := a.flow.menuBox
	if b == nil {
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
	if b := a.flow.menuBox; b != nil {
		a.composeTextBox(dst, a.flow.menuFont, b)
	}
	if a.flow.menuFont == nil && a.flow.msg != "" {
		for i, line := range canvasNoticeLines(a.flow.msg) {
			debugtext.Draw(dst, line, canvasNoticeLeft, canvasNoticeTop+i*canvasNoticeLine)
		}
	}
}

const (
	canvasNoticeLeft = 8
	canvasNoticeTop  = 8
	canvasNoticeLine = 16
	canvasNoticeCols = 104
)

// canvasNoticeLines splits text into drawn lines: each newline starts a line,
// and a line past canvasNoticeCols runes continues on the next.
func canvasNoticeLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		r := []rune(line)
		for len(r) > canvasNoticeCols {
			out = append(out, string(r[:canvasNoticeCols]))
			r = r[canvasNoticeCols:]
		}
		out = append(out, string(r))
	}
	return out
}
