package game

import (
	"fmt"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// stateActions puts in r the orders, the attacks and the casts of w's units,
// each unit by the key of his record in file.
func (r *currentMissionRows) stateActions(w *sim.World, file *sav.DocumentData, records map[uint32]archiveIndex, keys map[sim.EntityID]uint32) {
	r.Actions = missionActionsBy(w.MissionActions(recordedOrders(file, func(id sim.EntityID) archiveIndex { return records[keys[id]] })),
		func(id sim.EntityID) (sim.EntityID, bool) { return sim.EntityID(keys[id]), keys[id] != 0 })
}

// missionActionsBy is a with each unit under the name to gives him. A building
// has one number in the World saved and in the one loaded.
func missionActionsBy(a *sim.MissionActions, to func(sim.EntityID) (sim.EntityID, bool)) *sim.MissionActions {
	return a.Remapped(func(id sim.EntityID, structure bool) (sim.EntityID, error) {
		if structure {
			return id, nil
		}
		name, ok := to(id)
		if !ok {
			return 0, fmt.Errorf("unit %d has no record", id)
		}
		return name, nil
	})
}

// recordedOrders gives the order the command and the patrol ring of an actor's
// record in doc make, an empty one for an actor without a record.
func recordedOrders(doc *sav.DocumentData, at func(sim.EntityID) archiveIndex) func(sim.EntityID) sim.SavedActorOrder {
	return func(id sim.EntityID) sim.SavedActorOrder {
		o := sim.SavedActorOrder{Entity: id}
		index := at(id)
		if index == 0 {
			return o
		}
		record := &doc.Objects[index-1]
		command, err := savedActionBlock(doc, record)
		if err != nil {
			return o
		}
		var order [148]byte
		if sav.OrderOfCommand(order[:], command) {
			// An escort's range (R2-ENGINE-5460).
			order[0x70] = command[0x70]
		}
		copy(o.Raw[:], order[:])
		o.Patrol, _ = savedMotionWords(record, "U158_90")
		return o
	}
}
