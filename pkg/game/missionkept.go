package game

import (
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// currentMissionKept is what goes on in the World and no record of a save
// holds: the counts of the Outposts, the quests of the map's Inns and the units
// inside them. A unit in it is the key of its record. Every file LOAD reads by
// its records has it, so one without it is of a build that lost these and the
// owners of the projectiles (takeCopied).
type currentMissionKept struct {
	Outposts []sim.OutpostCount `json:",omitempty"`
	// Quests whose unit has no record any more name the key 0.
	Quests []sim.InnQuest      `json:",omitempty"`
	Guests []sim.BuildingVisit `json:",omitempty"`
}

// missionUnitKeys are the keys of the records of held's units in doc, the
// engine document held is of.
func missionUnitKeys(held *currentActionData, doc *sav.DocumentData) map[sim.EntityID]uint32 {
	keys := make(map[sim.EntityID]uint32, len(held.Bindings))
	for _, b := range held.Bindings {
		if !b.Structure && !b.Missing && b.Object != 0 && int(b.Object) <= len(doc.Objects) {
			keys[b.ID], _ = savedStructureValue(&doc.Objects[b.Object-1], "Identity")
		}
	}
	return keys
}

// stateKept puts in r the owners of the projectiles and Kept, as held, the
// state of an engine document, has them.
func (r *currentMissionRows) stateKept(held *currentActionData, keys map[sim.EntityID]uint32) {
	r.Owners, r.Kept = held.ProjectileOwners, &currentMissionKept{}
	if held.Policy == nil || held.Policy.ROM2 == nil {
		return
	}
	r.Kept.Outposts = held.Policy.ROM2.Outposts
	for _, q := range held.Policy.ROM2.InnQuests {
		if q.NamesUnit() {
			q.Subject = keys[sim.EntityID(q.Subject)]
		}
		r.Kept.Quests = append(r.Kept.Quests, q)
	}
	for _, v := range held.Policy.ROM2.InnGuests {
		if key := keys[v.Entity]; key != 0 {
			v.Entity = sim.EntityID(key)
			r.Kept.Guests = append(r.Kept.Guests, v)
		}
	}
}

// takeCopied gives the rows of a file without Kept what the engine document
// copied, the file's own, states for it. One that does not read gives nothing.
func (r *currentMissionRows) takeCopied(copied []byte) {
	doc, err := sav.DecodeDocumentData(copied)
	if err != nil {
		return
	}
	if held, err := readCurrentActions(&doc); err == nil && held != nil {
		r.stateKept(held, missionUnitKeys(held, &doc))
	}
}

// by puts k in c with the units of a LOAD in the place of their keys. A quest
// whose unit is gone names a number no unit takes, each its own.
func (k *currentMissionKept) by(units missionUnits, c *sim.MissionContinuation) {
	if k == nil {
		return
	}
	c.Outposts = k.Outposts
	gone := uint32(noUnit)
	for _, q := range k.Quests {
		if q.NamesUnit() {
			if id, ok := units.unit(q.Subject); ok {
				q.Subject = uint32(id)
			} else {
				q.Subject = gone
				gone--
			}
		}
		c.InnQuests = append(c.InnQuests, q)
	}
	for _, v := range k.Guests {
		if id, ok := units.actors[uint32(v.Entity)]; ok {
			v.Entity = id
			c.InnGuests = append(c.InnGuests, v)
		}
	}
}
