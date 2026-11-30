package game

import (
	"fmt"
	"time"

	"againrom/pkg/ui"
)

// autosaveMissionStart captures the mission at tick zero on the frame thread
// and queues the export and the write.
func (f *FrontEnd) autosaveMissionStart(viewer *ui.Viewer, store SaveStore, original OriginalStore, q *autosaveQueue, observers ...func(string, Snapshot)) {
	if store.Dir == "" || f.live == nil || f.live.view != viewer || f.liveMission <= 0 ||
		f.live.mission == nil || f.live.mission.resumed || f.live.world.Tick() != 0 {
		return
	}
	var captured Snapshot
	err := f.captureSave(captureTimer, true, func(s Snapshot, _ string) error {
		captured = s
		return nil
	})
	if err != nil {
		viewer.PostEngineMessage("cannot autosave mission start: "+err.Error(), ui.MessageWhite, 15*time.Second)
		return
	}
	notifySaveCapture(observers, "entry", captured)
	view, captured := f.detachedExporter(captured)
	label := fmt.Sprintf("autosave start mission %d", f.liveMission)
	inline := f.runsAutosaveInline()
	q.submit(inline, false, "cannot autosave mission start: ", func() autosaveResult {
		raw, _, err := view.playerMissionSave(captured, label)
		if err == nil {
			_, err = store.WriteOriginal(original.Dir, raw)
		}
		if err != nil {
			return autosaveResult{err: err, message: "cannot autosave mission start: " + err.Error()}
		}
		return autosaveResult{}
	})
	if inline {
		for _, r := range q.take(false) {
			if r.message != "" {
				viewer.PostEngineMessage(r.message, ui.MessageWhite, 15*time.Second)
			}
		}
	}
}
