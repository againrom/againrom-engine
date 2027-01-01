package game

import (
	"slices"

	"againrom/pkg/sim"
)

// currentMissionSteps is the last step of units that stand, by the keys of
// their records.
type currentMissionSteps struct {
	Step  sim.LastStep
	Units []uint32
}

// missionStepRows are the last steps of w's units that stand.
func missionStepRows(w *sim.World, keys map[sim.EntityID]uint32) (out []currentMissionSteps) {
	for _, e := range w.EntityView() {
		step, ok := e.LastStep()
		if key := keys[e.ID]; ok && key != 0 {
			at := slices.IndexFunc(out, func(o currentMissionSteps) bool { return o.Step == step })
			if at < 0 {
				at, out = len(out), append(out, currentMissionSteps{Step: step})
			}
			out[at].Units = append(out[at].Units, key)
		}
	}
	return out
}

// missionStepsBy are the steps of rows by the actors of a LOAD.
func missionStepsBy(rows []currentMissionSteps, units missionUnits) (out []sim.MissionStep) {
	for _, row := range rows {
		for _, key := range row.Units {
			if id, ok := units.actors[key]; ok {
				out = append(out, sim.MissionStep{Entity: id, LastStep: row.Step})
			}
		}
	}
	return out
}
