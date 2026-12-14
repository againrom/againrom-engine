package game

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func (s OptionsStore) timedAutosave() (ui.TimedAutosaveSettings, error) {
	v := ui.TimedAutosaveSettings{Enabled: true, Minutes: 5}
	m, err := s.readAll()
	if err != nil {
		return v, err
	}
	if m["TimedAutosave"] == "0" {
		v.Enabled = false
	}
	if n, err := strconv.Atoi(m["TimedAutosaveMinutes"]); err == nil && n > 0 && n <= ui.MaxAutosaveMinutes {
		v.Minutes = n
	}
	return v, nil
}

func (s OptionsStore) setTimedAutosave(v ui.TimedAutosaveSettings) error {
	if v.Minutes < 1 || v.Minutes > ui.MaxAutosaveMinutes {
		return fmt.Errorf("autosave minutes outside valid duration")
	}
	return s.update(func(m map[string]string) error {
		m["TimedAutosave"] = "0"
		if v.Enabled {
			m["TimedAutosave"] = "1"
		}
		m["TimedAutosaveMinutes"] = strconv.Itoa(v.Minutes)
		return nil
	})
}

func timedSavePosition(kind ownedSlotKind, dir string) (int, uint64, error) {
	var newest uint64
	next := 0
	var writable [3]bool
	for slot, found := range kind.scan(dir) {
		if found.free || found.sequence != 0 {
			writable[slot] = true
		}
		if found.sequence > newest {
			newest, next = found.sequence, (slot+1)%3
		}
	}
	if newest == math.MaxUint64 {
		return 0, 0, words.Refuse("autosave.timed_sequence_exhausted")
	}
	for offset := range 3 {
		slot := (next + offset) % 3
		if writable[slot] {
			return slot, newest + 1, nil
		}
	}
	return 0, 0, words.Refuse("autosave.timed_slots_protected")
}

func (f *FrontEnd) configureTimedAutosave(app *ui.App, current *SaveStore, fences []string, clock func() time.Time, q *autosaveQueue, observers ...func(string, Snapshot)) {
	if clock == nil {
		clock = time.Now
	}
	settings, _ := f.Options.timedAutosave()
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
			var snapshot Snapshot
			err := f.captureSave(captureTimer, onMap, func(s Snapshot, _ string) error {
				snapshot = s
				return nil
			})
			if err != nil {
				return f.playerSaveError(err)
			}
			notifySaveCapture(observers, "timed", snapshot)
			store := *current
			kind := timedSlots.forGame(f.savedGame())
			view, snapshot := f.detachedExporter(snapshot)
			q.submit(f.runsAutosaveInline(), true, "", func() autosaveResult {
				slot, sequence, err := timedSavePosition(kind, store.Dir)
				if err != nil {
					return autosaveResult{timed: true, err: err}
				}
				raw, _, err := view.playerMissionSave(snapshot, fmt.Sprintf("timed autosave %d", slot+1))
				if err == nil {
					err = kind.write(store, fences, slot, sequence, raw, nil)
				}
				return autosaveResult{timed: true, err: err}
			})
			return finished()
		},
	})
}
