package game

import (
	"fmt"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// saveCaptureMode is what a SAVE capture may do to the live game.
type saveCaptureMode uint8

const (
	// captureTentative captures for a file that may not be written: the
	// save dialog before the player has confirmed an overwrite.
	captureTentative saveCaptureMode = iota + 1
	// captureCommitted captures for a file the player SAVEs: the menu SAVE,
	// the quicksave and the save dialog once its file is written.
	captureCommitted
	// captureTimer captures for a file no player asked for: the autosaves,
	// the mod route's stash and the witnesses.
	captureTimer
	captureNewGameGuest
	// captureQueued is added to the mode of a capture whose file the save
	// queue builds: its job completes the snapshot with withDocument.
	captureQueued saveCaptureMode = 1 << 7
)

// saveCaptureTransform is one mode's row. pruneGroups removes from the live
// lists the Groups the original's SAVE removes (SAV-1251); restore puts them
// back once the build returns.
type saveCaptureTransform struct {
	pruneGroups bool
	restore     bool
	newSession  bool
}

// saveCaptureTransforms is the one table of which mode applies which
// transform. A timer must not change hashed state, so it prunes nothing; a
// tentative capture builds from the pruned lists and leaves the live game as
// it was. A map run by turns restores them in every mode: a player's SAVE must
// leave its live World as it was, or the machines part.
var saveCaptureTransforms = map[saveCaptureMode]saveCaptureTransform{
	captureTentative:    {pruneGroups: true, restore: true},
	captureCommitted:    {pruneGroups: true},
	captureTimer:        {},
	captureNewGameGuest: {newSession: true},
}

// captureSave is the one SAVE capture: every route that captures the running
// game calls it with its mode. It applies the mode's transforms, captures,
// and calls build with the snapshot and its label while they hold. A nil
// build applies the transforms and captures nothing: the save dialog
// commits the transforms of the file it has written.
func (f *FrontEnd) captureSave(mode saveCaptureMode, onMap bool, build func(Snapshot, string) error) error {
	row, ok := saveCaptureTransforms[mode&^captureQueued]
	if !ok {
		return fmt.Errorf("save capture mode %d", mode)
	}
	if row.pruneGroups {
		undo := pruneGroupsForSave(f, onMap)
		if row.restore || onMap && f.live.byTurns() {
			defer undo()
		}
	}
	if build == nil {
		return nil
	}
	s, label, err := captureSource(f, row.newSession).snapshotFor(onMap, mode&captureQueued != 0)
	if err != nil {
		return err
	}
	return build(s, label)
}

func captureSource(f *FrontEnd, newSession bool) *FrontEnd {
	if !newSession {
		return f
	}
	draft := *f
	draft.Presentation = Presentation{}
	return &draft
}

// unprojectedDocument is what a queued save projects its document from: the
// document and the table the mission keeps from its start or LOAD, which play
// reads and never writes, and what the World's byte form leaves out.
type unprojectedDocument struct {
	state  *SnapshotSAVDocument
	table  *mapload.Table
	inputs sim.SaveInputs
}

// withDocument is s with its retained document projected, as an ordinary
// capture has it. It projects from a World of its own, decoded from s, and
// reads nothing the running game writes.
func (s Snapshot) withDocument() (Snapshot, error) {
	u := s.unprojected
	if u == nil {
		return s, nil
	}
	s.unprojected = nil
	w, err := u.inputs.Decode(s.World)
	if saveLeaves("the loaded document", err) {
		return s, nil
	}
	decodeWorldCarriers(s, w)
	s.SavedDocument = savedDocumentOf(&Mission{World: w, savedDocument: u.state, Start: mapload.Start{ConstructionTable: u.table}})
	return s, nil
}

// pruneGroupsForSave removes the Groups the original's SAVE removes from the
// live lists a LOAD set, the mission World's or the town's, and returns the
// function that restores them.
func pruneGroupsForSave(f *FrontEnd, onMap bool) func() {
	if onMap && f.live != nil && f.live.world != nil && f.liveMission != 0 {
		_, undo := f.live.world.PruneGroupsForSaveUndo()
		return undo
	}
	if !onMap && f.Town != nil {
		before := f.Town.cityGroups
		f.Town.pruneCityGroupsForSave(f.Carried)
		return func() { f.Town.cityGroups = before }
	}
	return func() {}
}
