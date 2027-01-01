package game

import (
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// currentMissionNumbers are units with one number after another from First, by
// the keys of their records. The original has no such number, and the LOAD of
// its records counts the units it finds: after one who is gone, a member of the
// party or a unit made in play, each would get the number of the one before.
type currentMissionNumbers struct {
	First sim.EntityID
	Units []uint32
}

// missionNumbers are the numbers of the units of keys that have a record.
func missionNumbers(keys map[sim.EntityID]uint32, records map[uint32]archiveIndex) (out []currentMissionNumbers) {
	for _, id := range slices.Sorted(maps.Keys(keys)) {
		if keys[id] == 0 || records[keys[id]] == 0 {
			continue
		}
		if n := len(out); n == 0 || out[n-1].First+sim.EntityID(len(out[n-1].Units)) != id {
			out = append(out, currentMissionNumbers{First: id})
		}
		last := &out[len(out)-1]
		last.Units = append(last.Units, keys[id])
	}
	return out
}

// restoreMissionNumbers gives the units of a file with rows the numbers they
// had, at the place where the LOAD of the engine document does.
func (l originalLoad) restoreMissionNumbers() error {
	if l.src.mission == nil || len(l.src.mission.Numbers) == 0 || l.src.populationDocument().bodyRecords() == nil {
		return nil
	}
	if err := l.takeMissionNumbers(l.src.mission); err != nil {
		return l.src.leaves.misfit(err)
	}
	return nil
}

func (l originalLoad) takeMissionNumbers(rows *currentMissionRows) error {
	made := map[uint32]sim.EntityID{}
	for _, d := range l.ms.World.OriginalDeadActors() {
		made[d.Source.Identity] = d.ID
	}
	for _, b := range l.registry.actors {
		made[b.Source.Identity] = b.ID
	}
	delete(made, 0)
	ids, reserved := map[sim.EntityID]sim.EntityID{}, map[sim.EntityID]bool{}
	next, moved := rows.EntityIDFloor, false
	take := func(id sim.EntityID) error {
		if reserved[id] {
			return fmt.Errorf("two units have the number %d", id)
		}
		reserved[id], next = true, max(next, uint64(id)+1)
		return nil
	}
	for _, row := range rows.Numbers {
		for i, key := range row.Units {
			id := row.First + sim.EntityID(i)
			old, ok := made[key]
			if !ok {
				continue
			}
			if _, twice := ids[old]; twice {
				return fmt.Errorf("two numbers are of the unit with the key %#x", key)
			}
			if err := take(id); err != nil {
				return err
			}
			ids[old], moved = id, moved || old != id
		}
	}
	for id, given := range l.src.goneMembers {
		if !reserved[id] {
			ids[given], moved = id, true
			if err := take(id); err != nil {
				return err
			}
		}
	}
	if !moved {
		return nil
	}
	for _, m := range rows.Apart {
		if id := m.Member.Entity; !reserved[id] {
			if err := take(id); err != nil {
				return err
			}
		}
	}
	if err := l.ms.renumberActors(ids, reserved, next, nil, nil); err != nil {
		return err
	}
	if err := decodeWorldCarriersFrom(numbersRecord, carrierDecode{w: l.ms.World, ms: l.ms, ids: ids}); err != nil {
		return err
	}
	start := map[sim.EntityID]mapload.PartyMember{}
	for id, p := range l.src.startRoster {
		if now, stands := ids[id]; stands {
			start[now] = p
		}
	}
	l.src.startRoster = start
	l.registry.actors = l.ms.actorRegistry.actors
	return nil
}
