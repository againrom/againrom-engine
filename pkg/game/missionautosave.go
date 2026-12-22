package game

import (
	"fmt"
	"time"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// missionStartAutosaveLabel is the label a mission-start autosave writes:
// the game's row label when it decodes, else the authored label.
func (f *FrontEnd) missionStartAutosaveLabel(mission int) string {
	if text := filesOf(f.savedGame()).missionAutosaveLabel(f.Words, mission); text != "" {
		if label, ok := decodeSaveLabel(text, f.textSelector()); ok {
			return label
		}
	}
	return fmt.Sprintf("autosave start mission %d", mission)
}

// missionStartSlot is the file base of the one restart save: every mission
// start of either game replaces it and no other save (SAV-1225,
// R2-ENGINE-271).
const missionStartSlot = "game9999"

// writeMissionStartSlot writes raw as the mission-start save, over the
// previous one, under the extension its state needs.
func writeMissionStartSlot(store SaveStore, original OriginalStore, raw []byte) error {
	files, _ := store.files.(namedSaveFileOps)
	prepared, err := prepareNamedSave(store.Dir, validatedSaveName(missionStartSlot),
		[]namedSavePayload{{saveExtOf(raw), raw}}, []string{original.Dir}, files, store.profile)
	if err != nil {
		return err
	}
	_, err = prepared.Commit(true)
	return err
}

// missionStartTick is the tick a mission is entered at: the first game's
// mission start runs one session step itself, so it is entered at 1.
func missionStartTick(w *sim.World) uint64 {
	if _, hasClock := w.SessionClock(); hasClock {
		return 1
	}
	return 0
}

// autosaveMissionStart captures the mission as entered, before its first
// frame, on the frame thread and queues the export and the write.
func (f *FrontEnd) autosaveMissionStart(viewer *ui.Viewer, store SaveStore, original OriginalStore, q *autosaveQueue, observers ...func(string, Snapshot)) {
	if store.Dir == "" || f.live == nil || f.live.view != viewer || f.liveMission <= 0 ||
		f.live.mission == nil || f.live.mission.resumed || f.live.world.Tick() != missionStartTick(f.live.world) {
		return
	}
	prefix := f.Words.Engine.Text("autosave.mission_start_failed") + ": "
	var captured Snapshot
	err := f.captureSave(captureTimer, true, func(s Snapshot, _ string) error {
		captured = s
		return nil
	})
	if err != nil {
		viewer.PostEngineMessage(prefix+f.playerSaveError(err).Error(), ui.MessageWhite, 15*time.Second)
		return
	}
	notifySaveCapture(observers, "entry", captured)
	view, captured := f.detachedExporter(captured)
	label := f.missionStartAutosaveLabel(f.liveMission)
	inline := f.runsAutosaveInline()
	q.submit(inline, false, prefix, func() autosaveResult {
		raw, _, err := view.playerMissionSave(captured, label)
		if err == nil {
			err = writeMissionStartSlot(store, original, raw)
		}
		if err != nil {
			return autosaveResult{err: err, message: prefix + view.playerSaveError(err).Error()}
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
