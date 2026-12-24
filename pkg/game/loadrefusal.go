package game

import (
	"errors"

	"againrom/pkg/ui"
)

// errDamagedSave and errNewerSave are what a saveFault marks: contents that
// cannot be read, and contents only a newer build writes.
var (
	errDamagedSave = errors.New("the save is damaged")
	errNewerSave   = errors.New("the save is from a newer build")
)

// saveFault is err marked with its kind; its text is err's alone.
type saveFault struct{ kind, err error }

func (e *saveFault) Error() string   { return e.err.Error() }
func (e *saveFault) Unwrap() []error { return []error{e.kind, e.err} }

func damagedSave(err error) error { return &saveFault{errDamagedSave, err} }
func newerSave(err error) error   { return &saveFault{errNewerSave, err} }

// saveFileError is the one place that says why the save in file did not open.
// A load that opened and lists what the mods took keeps its notice.
func saveFileError(file string, err error) error {
	var notice *ui.ModLoadNotice
	if err == nil || errors.As(err, &notice) {
		return err
	}
	reason := ui.SaveFileRefused
	switch {
	case errors.Is(err, errOtherGame):
		reason = ui.SaveFileOtherGame
	case errors.Is(err, errNewerSave):
		reason = ui.SaveFileNewer
	case errors.Is(err, errDamagedSave):
		reason = ui.SaveFileDamaged
	}
	return &ui.SaveFileError{File: file, Reason: reason, Err: err}
}

// loadSaveFile opens the save in file through read. A refusal names the file
// and its reason, also one that comes only when the map opens.
func (f *FrontEnd) loadSaveFile(file string, read func(string) ([]byte, error)) (ui.MapOpener, bool, error) {
	b, err := read(file)
	if err != nil {
		return nil, false, saveFileError(file, err)
	}
	open, town, err := f.RestoreOriginal(b)
	if open == nil {
		return nil, town, saveFileError(file, err)
	}
	return func() (v *ui.Viewer, tick ui.MapTick, order ui.MapOrder, cadence ui.MapCadence, affect ui.MapAffect, advance ui.MapAdvance, attack ui.MapAttack, grab ui.MapGrab, stance ui.MapStance, march ui.MapMarch, err error) {
		v, tick, order, cadence, affect, advance, attack, grab, stance, march, err = open()
		err = saveFileError(file, err)
		return
	}, town, saveFileError(file, err)
}
