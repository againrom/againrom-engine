package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// stateMotions puts in r the movements of w's units that their records in file
// give otherwise.
func (r *currentMissionRows) stateMotions(w *sim.World, file *sav.DocumentData, records map[uint32]archiveIndex, keys map[sim.EntityID]uint32) {
	units := make(map[uint32]sim.EntityID, len(keys))
	for id, key := range keys {
		units[key] = id
	}
	resolve := func(key uint32) (sim.EntityID, bool) { id, ok := units[key]; return id, ok && key != 0 }
	var walks []sim.RecordedWalk
	for _, e := range w.EntityView() {
		if at := records[keys[e.ID]]; at != 0 {
			walk, _ := recordedWalkOf(file, &file.Objects[at-1], e.ID, resolve)
			walk.Own = true
			walks = append(walks, walk)
		}
	}
	r.Motions = missionMotionsBy(w.MissionMotions(walks), func(id sim.EntityID) (sim.EntityID, bool) {
		return sim.EntityID(keys[id]), keys[id] != 0
	})
}

// missionMotionsBy is rows with each unit under the name to gives him. The row
// of a unit without one is left out, and a pursuit of him.
func missionMotionsBy(rows []sim.MissionMotion, to func(sim.EntityID) (sim.EntityID, bool)) (out []sim.MissionMotion) {
	for _, m := range rows {
		var ok bool
		if m.Actor.Entity, ok = to(m.Actor.Entity); !ok {
			continue
		}
		if m.Actor.Pursuit != nil {
			p := *m.Actor.Pursuit
			p.Victim, ok = to(p.Victim)
			if m.Actor.Pursuit = &p; !ok {
				m.Actor.Pursuit = nil
			}
		}
		out = append(out, m)
	}
	return out
}
