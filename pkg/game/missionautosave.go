package game

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/savename"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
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

// missionStartSlot is the file base of the restart save: every mission start
// replaces the one of its game and mods and no other save (SAV-1225,
// R2-ENGINE-271, DIV-2167).
const missionStartSlot = "game9999"

// townLeaveSlot is the file base of the second game's town-leave save, which
// every departure replaces (R2-ENGINE-5281, R2-ENGINE-271).
const townLeaveSlot = "game9998"

// writeRestartSlot writes raw as the restart save at slot, over the previous
// one of game g under mods, under the extension its state needs.
func writeRestartSlot(slot string, g base.Game, mods mod.Set, store SaveStore, original OriginalStore, raw []byte) error {
	files, _ := store.files.(namedSaveFileOps)
	label, ext := sav.LabelAt(raw), saveExtOf(raw)
	seen := make(map[string]hostfile.State)
	name := restartSlotName(store.Dir, slot, g, mods, label, seen)
	retire := string(name) + savename.For(ext == savename.Original)
	prepared, err := prepareOwnedNamedSave(store.Dir, name, []namedSavePayload{{ext, raw}}, retire, []string{original.Dir}, files,
		func(targets []namedSaveTarget) ([]namedSavePayload, error) {
			for _, target := range targets {
				if seen[filepath.Base(target.path)] != *target.was() {
					return nil, words.Refuse("save.refused.changed")
				}
			}
			return nil, nil
		}, store.profile)
	if err != nil {
		return err
	}
	_, err = prepared.Commit(true)
	return err
}

// restartSpares is the last number a restart save's own name may carry.
const restartSpares = 9

// restartSlotName is the file base of game g's restart save under mods: slot,
// or, where slot holds a file of another game, of other mods or of the player,
// a name of its own, which stays in use once it is there. An own name such a
// file holds gets a number. The name is empty, which no writer takes, when all
// are held. Mods are told apart by their names, not by their versions. A
// file under an own name is a restart save only with label, the new one's:
// earlier versions left those names to the player.
func restartSlotName(dir, slot string, g base.Game, mods mod.Set, label []byte, seen map[string]hostfile.State) validatedSaveName {
	var ids []string
	for _, m := range mods.Marked().Mods {
		ids = append(ids, m.ID)
	}
	slices.Sort(ids)
	own := slot + "-" + g.Edition().SlotWord
	if len(ids) != 0 {
		own += fmt.Sprintf("-%.6x", sha256.Sum256([]byte(strings.Join(ids, "\n"))))
	}
	free := ""
	for name := range (namefold.Suffix{Join: "-", First: 2, Last: restartSpares}).Names(own) {
		there, ours := restartSaveAt(dir, name, g, ids, label, seen)
		if ours {
			return validatedSaveName(name)
		}
		if !there && free == "" {
			free = name
		}
	}
	if there, ours := restartSaveAt(dir, slot, g, ids, label, seen); there && !ours {
		return validatedSaveName(free)
	}
	return validatedSaveName(slot)
}

// restartSaveAt reports whether dir holds a save named name, and whether each
// file of that name is a restart save the next one replaces, one whose label
// marks it as such.
func restartSaveAt(dir, name string, g base.Game, ids []string, label []byte, seen map[string]hostfile.State) (there, ours bool) {
	ours = true
	for _, ext := range savename.Extensions() {
		if !saveFileAt(dir, name, ext) {
			continue
		}
		there = true
		raw, err := ReadSaveFile(filepath.Join(dir, name+ext))
		if seen != nil && err == nil {
			seen[name+ext] = *hostfile.StateOf(raw)
		}
		ours = ours && err == nil && sameRestartLabel(sav.LabelAt(raw), label) && restorePointOf(raw, name, g, ids) == nil
	}
	return there, there && ours
}

// sameRestartLabel reports two labels of one kind of restart save, which may
// differ in the number of the mission at their end.
func sameRestartLabel(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	const digits = "0123456789"
	stem := bytes.TrimRight(b, digits)
	return len(stem) > 0 && len(stem) < len(b) && len(stem) < len(a) && bytes.Equal(bytes.TrimRight(a, digits), stem)
}

// errOtherMods is the refusal of a restore point other mods made, and
// errNamedSave that of a save the player named.
var (
	errOtherMods = errors.New("the save is of other mods")
	errNamedSave = errors.New("the player named the save")
)

// restorePointOf refuses raw, the file named name, unless it is a save of game
// g under the mods named ids. A save whose own label gives its file name is
// the player's. A damaged file can still name the other game.
func restorePointOf(raw []byte, name string, g base.Game, ids []string) error {
	if namefold.HostEqual(saveFileBase(asciiLabel(sav.LabelAt(raw), 0)), name) {
		return errNamedSave
	}
	if _, err := sav.Open(raw); err != nil {
		if errors.Is(listedSave(raw, g), errOtherGame) {
			return errOtherGame
		}
		return nil
	}
	if err := validateOriginalGame(raw, g); err != nil {
		return err
	}
	mark, _, err := savedModMark(raw)
	if err != nil {
		return err
	}
	var saw []string
	for _, m := range mark.Mods {
		saw = append(saw, m.ID)
	}
	slices.Sort(saw)
	if !slices.Equal(saw, ids) {
		return errOtherMods
	}
	return nil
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
	report := func(message string) {
		viewer.PostEngineMessage(message, ui.MessageWhite, 15*time.Second)
	}
	label := f.missionStartAutosaveLabel(f.liveMission)
	f.writeRestartPoint(missionStartSlot, label, true, prefix, report, store, original, q, observers...)
	if f.runsAutosaveInline() {
		for _, r := range q.take(false) {
			if r.message != "" {
				report(r.message)
			}
		}
	}
}

// townLeaveAutosave saves the town as it is being left, before the departure
// changes it. A failure reaches the player with the next autosave messages.
func (f *FrontEnd) townLeaveAutosave(store SaveStore, original OriginalStore, q *autosaveQueue, observers ...func(string, Snapshot)) {
	if store.Dir == "" {
		return
	}
	label := "autosave leaving town"
	if text, ok := decodeSaveLabel(f.Words.AbortToTown, f.textSelector()); ok && text != "" {
		label = text
	}
	prefix := f.Words.Engine.Text("autosave.town_leave_failed") + ": "
	report := func(message string) {
		q.submit(true, false, "", func() autosaveResult { return autosaveResult{message: message} })
	}
	f.writeRestartPoint(townLeaveSlot, label, false, prefix, report, store, original, q, observers...)
}

// writeRestartPoint queues a restart save of the running game.
func (f *FrontEnd) writeRestartPoint(slot, label string, onMap bool, prefix string, report func(string), store SaveStore, original OriginalStore, q *autosaveQueue, observers ...func(string, Snapshot)) {
	err := f.queueSave(queuedSave{mode: captureTimer, route: "entry", failure: prefix, write: func(view *FrontEnd, s Snapshot) error {
		raw, _, err := view.playerMissionSave(s, label)
		if err != nil {
			return err
		}
		return writeRestartSlot(slot, view.savedGame(), view.ModSet(), store, original, raw)
	}}, onMap, q, observers)
	if err != nil {
		report(prefix + err.Error())
	}
}
