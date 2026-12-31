package game

import (
	"time"

	"againrom/pkg/ui"
	"againrom/pkg/words"
)

const timedAutosaveKey = "TimedAutosave"

var autosaveMinutesOption = optionInt{"TimedAutosaveMinutes", 1, ui.MaxAutosaveMinutes}

func (s OptionsStore) timedAutosave() (ui.TimedAutosaveSettings, error) {
	v := ui.TimedAutosaveSettings{Enabled: true, Minutes: 5}
	m, err := s.readAll()
	if err != nil {
		v.Enabled = false
		return v, err
	}
	if on, ok := (optionInt{timedAutosaveKey, 0, 1}).read(m); ok {
		v.Enabled = on != 0
	}
	if n, ok := autosaveMinutesOption.read(m); ok {
		v.Minutes = n
	}
	return v, nil
}

func (s OptionsStore) setTimedAutosave(v ui.TimedAutosaveSettings) error {
	return s.setInts(switchAt(timedAutosaveKey, v.Enabled), autosaveMinutesOption.at(v.Minutes))
}

func (f *FrontEnd) configureTimedAutosave(app *ui.App, current *SaveStore, fences []string, clock func() time.Time, q *autosaveQueue, observers ...func(string, Snapshot)) {
	if clock == nil {
		clock = time.Now
	}
	settings, readErr := f.Options.timedAutosave()
	var deadline time.Time
	reset := func() { deadline = clock().Add(time.Duration(settings.Minutes) * time.Minute) }
	// finished applies the outcome of every timed save that completed since the
	// last frame: a success restarts the interval, a failure is reported and
	// the one-minute retry set when the save began stands.
	finished := func() error {
		var failure error
		for _, r := range q.take(true) {
			if r.err != nil {
				failure = r.err
			} else {
				reset()
			}
		}
		return f.playerSaveError(failure)
	}
	app.SetTimedAutosaveControls(ui.TimedAutosaveControls{
		Read: func() ui.TimedAutosaveSettings { return settings },
		Write: func(v ui.TimedAutosaveSettings) error {
			if err := f.Options.setTimedAutosave(v); err != nil {
				return err
			}
			settings = v
			readErr = nil
			reset()
			return nil
		},
		Reset: reset,
		Notices: func() []string {
			var out []string
			for _, r := range q.take(false) {
				if r.message != "" {
					out = append(out, r.message)
				}
			}
			return out
		},
		Poll: func(viewer *ui.Viewer, onMap, ready bool) error {
			if err := finished(); err != nil {
				return err
			}
			if ready && readErr != nil {
				readErr = nil
				return words.Refuse("autosave.options_unreadable")
			}
			now := clock()
			if !settings.Enabled || now.Before(deadline) || !ready || current.Dir == "" {
				return nil
			}
			if onMap && !f.showsViewer(viewer) {
				return nil
			}
			if q.busy() {
				return nil
			}
			deadline = now.Add(time.Minute)
			store, kind := *current, timedSlots.forGame(f.savedGame())
			err := f.queueSave(queuedSave{mode: captureTimer, route: "timed", timed: true, write: func(view *FrontEnd, s Snapshot) error {
				return kind.save(view, s, store, fences)
			}}, onMap, q, observers)
			if err != nil {
				return err
			}
			return finished()
		},
	})
}
