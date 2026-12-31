package game

import (
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// loadedInnPlacements reads the list the entry placed: the authored one less
// refused placements and withdrawn companions.
func loadedInnPlacements(ms *Mission, t *mapload.Table, entities []sim.Entity) sim.InnMap {
	if ms == nil || ms.Map == nil {
		return mapload.InnPlacements(nil, t)
	}
	entry := *ms.authoredMap()
	mapload.WithdrawBorderPlacements(&entry, t)
	mapload.WithdrawUnits(&entry, func(u alm.Unit) bool {
		npc, ok := mapload.RegistryNPC(u, t)
		return ok && slices.ContainsFunc(ms.Party, func(p mapload.PartyMember) bool { return p.PlacedUnit != 0 && p.CompanionID() == npc })
	})
	return moveInnPlacements(mapload.InnPlacements(&entry, t), entry.Units, entities, len(entry.Units) == len(ms.Map.Units))
}

// moveInnPlacements gives places to entities. While the ids still match the
// places, inns stays as it is, also for a unit that is gone; whole says that the
// LOAD took nothing out of the map's list, so that needs no numbered unit left.
// Else a number one placement and one entity hold moves; no match is no role and
// level byte 1.
func moveInnPlacements(inns sim.InnMap, units []alm.Unit, entities []sim.Entity, whole bool) sim.InnMap {
	byNumber := placementByNumber(units)
	held, holder := map[uint16]int{}, map[uint16]sim.EntityID{}
	number := map[sim.EntityID]uint16{}
	places := true
	for _, e := range entities {
		held[e.MapUnitID]++
		holder[e.MapUnitID] = e.ID
		number[e.ID] = e.MapUnitID
		places = places && (int(e.ID) >= len(units) || units[e.ID].UnitID == e.MapUnitID)
	}
	found := 0
	for i, u := range units {
		if at, ok := byNumber[u.UnitID]; ok && at == i && held[u.UnitID] > 0 {
			n, ok := number[sim.EntityID(i)]
			places = places && ok && n == u.UnitID
			found++
		}
	}
	if places && (found > 0 || whole) {
		return inns
	}
	entity := func(place int) (sim.EntityID, bool) {
		n := units[place].UnitID
		at, ok := byNumber[n]
		return holder[n], ok && at >= 0 && held[n] == 1
	}
	move := func(from []sim.EntityID) []sim.EntityID {
		var out []sim.EntityID
		for _, place := range from {
			if id, ok := entity(int(place)); ok {
				out = append(out, id)
			}
		}
		return out
	}
	inns.Escorts, inns.Targets, inns.Intercepts = move(inns.Escorts), move(inns.Targets), move(inns.Intercepts)
	if inns.Levels == nil {
		return inns
	}
	levels := []uint8{}
	for place, level := range inns.Levels {
		id, ok := entity(place)
		if !ok {
			continue
		}
		for len(levels) <= int(id) {
			levels = append(levels, 1)
		}
		levels[id] = level
	}
	inns.Levels = levels
	return inns
}
