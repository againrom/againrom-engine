package game

import (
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
			if current.Dir == "" {
				return f.playerSaveError(words.Refuse("quick.save_no_dir"))
			}
			store, kind := *current, quickSlots.forGame(f.savedGame())
			return f.queueSave(queuedSave{mode: captureCommitted, route: "f4", quick: true, write: func(view *FrontEnd, s Snapshot) error {
				return kind.save(view, s, store, fences)
			}}, onMap, queue, observers)
		},
		Ended: func() []error {
			var out []error
			for _, r := range queue.takeQuick() {
				out = append(out, f.playerSaveError(r.err))
			}
			return out
		},
		Load: func() (ui.MapOpener, bool, error) {
			queue.wait()
			f.Options.settle()
			kind := quickSlots.forGame(f.savedGame())
			fallback = ""
			slots := kind.scan(current.Dir)
			raw, slot, err := newestQuickSave(slots)
			if err != nil {
				return nil, false, err
			}
			name := string(kind.slotBase(slot)) + slots[slot].ext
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
