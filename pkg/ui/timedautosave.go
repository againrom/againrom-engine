package ui

import (
	"fmt"
	"time"
)

type TimedAutosaveSettings struct {
	Enabled bool
	Minutes int
}

const MaxAutosaveMinutes = int((1<<63 - 1) / int64(time.Minute))

type TimedAutosaveControls struct {
	Read  func() TimedAutosaveSettings
	Write func(TimedAutosaveSettings) error
	Reset func()
	Poll  func(viewer *Viewer, onMap, ready bool) error
	// Notices returns the failures of automatic saves that finished since the
	// last call, as full messages. It runs on the frame thread.
	Notices func() []string
}

// SetBackgroundFlush installs the function FlushBackground calls.
func (a *App) SetBackgroundFlush(flush func()) {
	if a != nil {
		a.backgroundFlush = flush
	}
}

// FlushBackground blocks until work the front end started off the frame thread
// has finished. Exit calls it so an automatic save in flight reaches the disk.
func (a *App) FlushBackground() {
	if a != nil && a.backgroundFlush != nil {
		a.backgroundFlush()
	}
}

func (a *App) SetTimedAutosaveControls(c TimedAutosaveControls) {
	if a != nil && a.flow != nil {
		a.flow.gameOptions.Autosave = c
		a.flow.resetTimedAutosave()
	}
}

func (f *flow) resetTimedAutosave() {
	if reset := f.gameOptions.Autosave.Reset; reset != nil {
		reset()
	}
}

// pollTimedAutosave tells what ended off the frame and starts a timed save that
// is due. failed holds an exit, so the player sees the failure.
func (a *App) pollTimedAutosave(exit, unfocused bool) (failed bool) {
	f := a.flow
	failed = f.tellOptionWrites()
	failed = f.tellQuickSaves() || failed
	if notices := f.gameOptions.Autosave.Notices; notices != nil {
		for _, message := range notices() {
			a.postAutosaveMessage(message)
			failed = true
		}
	}
	if f.gameOptions.Autosave.Poll == nil {
		return failed
	}
	ready := !exit && !unfocused && a.cutscene == nil && !a.cutsceneDrain && f.savePoint(saveAutosave).open()
	err := f.requestSave(saveRowTimed, func() (string, error) {
		return "", f.gameOptions.Autosave.Poll(f.viewer, f.savePlace(saveAutosave) == ScreenMap, ready)
	})
	return failed || err != nil
}

func (a *App) postAutosaveMessage(message string) {
	f := a.flow
	// Autosave notices and failures are engine text (UTF-8).
	f.postLine(f.menuText(message))
}

func (f *flow) timedAutosaveLabels(d *gameOptionsDraft) (string, string) {
	toggle := f.menuWord("autosave.toggle")
	interval := f.menuWord("autosave.interval")
	return toggle, fmt.Sprintf(interval, d.autosave.Minutes)
}
