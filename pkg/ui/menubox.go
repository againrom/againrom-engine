package ui

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
)

// SetSoundFault opens the notice window over the main menu that says why the
// game has no sound; nil opens none (SESS-333). Ok, Enter and Escape close it.
func (a *App) SetSoundFault(fault error) {
	if fault == nil {
		return
	}
	f := a.flow
	why := fault.Error()
	if errors.Is(fault, errNoSoundDevice) {
		why = f.word("sound.fault.none")
	}
	text := f.menuWord("sound.fault.title") + "\n\n" + f.menuText(fmt.Sprintf(f.word("sound.fault.line"), why))
	if f.menuFont == nil {
		f.sayInstall(text)
		return
	}
	f.menuBox = f.textBox(text)
	a.hasMenu = false
}

// SetCrashNotice opens the notice window over the main menu that says an
// earlier run ended by a fault and where its report is. It takes the place of
// a sound notice, which the next start says again.
func (a *App) SetCrashNotice(path string) {
	f := a.flow
	text := f.menuWord("crash.title") + "\n\n" + f.menuText(fmt.Sprintf(f.word("crash.line"), filepath.Base(path), filepath.Dir(path)))
	if f.menuFont == nil {
		f.sayInstall(text)
		return
	}
	f.menuBox = f.textBox(text)
	a.hasMenu = false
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
}
