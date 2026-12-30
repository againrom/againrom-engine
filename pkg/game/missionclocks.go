package game

import (
	"againrom/pkg/random"
	"againrom/pkg/sim"
)

// stateClocks puts in r the random stream of w, the clocks that have not begun
// and the runtime ids no object carries.
func (r *currentMissionRows) stateClocks(w *sim.World, keys map[sim.EntityID]uint32) {
	state := w.RandomState()
	r.Random = &state
	for _, e := range w.EntityView() {
		if key := keys[e.ID]; key != 0 && !e.ActionClock.Known {
			r.Unclocked = append(r.Unclocked, key)
		}
	}
	r.RuntimeOrphans = w.RuntimeOrphans()
}

// restoreClocks gives w the random stream and the runtime ids r states. The
// stream is one of saved, the session the file recorded, and is carried into
// the current mode, as every LOAD's; without that session it stays as LOAD
// made it.
func (r *currentMissionRows) restoreClocks(w *sim.World, saved *random.Session, current random.Session) {
	if r.Random != nil && saved != nil {
		w.SetRandom(saved.Mode, *r.Random)
		loadedWorldRandom(w, current)
	}
	if len(r.RuntimeOrphans) != 0 {
		restoreRuntimeOrphans(w, r.RuntimeOrphans)
	}
}
