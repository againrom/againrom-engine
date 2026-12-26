package game

import (
	"againrom/pkg/savename"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func newestQuickSave(slots [3]ownedSlot) (raw []byte, slot int, err error) {
	chosen := -1
	for slot, value := range slots {
		if value.sequence != 0 && (chosen < 0 || value.sequence > slots[chosen].sequence) {
			chosen = slot
		}
	}
	if chosen < 0 {
		return nil, 0, words.Refuse("quick.load_none")
	}
	return slots[chosen].raw, chosen, nil
}

func (f *FrontEnd) configureQuickSave(app *ui.App, current *SaveStore, fences []string, queue *autosaveQueue, observers ...func(string, Snapshot)) {
	var fallback string
	app.SetQuickSaveControls(ui.QuickSaveControls{
		Fallback: func() string { return fallback },
		Save: func(onMap bool) error {
			queue.wait()
			if current.Dir == "" {
				return f.playerSaveError(words.Refuse("quick.save_no_dir"))
			}
			var snapshot Snapshot
			err := f.captureSave(captureCommitted, onMap, func(s Snapshot, _ string) error {
				snapshot = s
				return nil
			})
			if err != nil {
				return f.playerSaveError(err)
			}
			notifySaveCapture(observers, "f4", snapshot)
			return f.playerSaveError(quickSlots.forGame(f.savedGame()).save(f, snapshot, *current, fences))
		},
		Load: func() (ui.MapOpener, bool, error) {
			queue.wait()
			kind := quickSlots.forGame(f.savedGame())
			fallback = ""
			slots := kind.scan(current.Dir)
			raw, slot, err := newestQuickSave(slots)
			if err != nil {
				return nil, false, err
			}
			name := string(kind.slotBase(slot)) + savename.Original
			for _, other := range slots {
				if other.left {
					fallback = name
					break
				}
			}
			return f.loadSaveFile(name, func(string) ([]byte, error) { return raw, nil })
		},
	})
}
