package game

import (
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// keepDigits gives each carried member the numbered groups the mission left
// his unit in: a won mission's clean-up leaves the digit (SAV-1975). party and
// ids are the map's party, roster the actors who joined it there.
func keepDigits(carried, party []mapload.PartyMember, ids []sim.EntityID, roster map[sim.EntityID]mapload.PartyMember, groups [ui.SelectionGroups][]uint32) {
	digits := map[string]uint16{}
	for n, group := range groups {
		for _, unit := range group {
			id := sim.EntityID(unit)
			if i := slices.Index(ids, id); i >= 0 && i < len(party) {
				digits[party[i].ID] |= 1 << n
			} else if p, ok := roster[id]; ok {
				digits[p.ID] |= 1 << n
			}
		}
	}
	for i := range carried {
		carried[i].Digits = digits[carried[i].ID]
	}
}

// digitGroups is the numbered groups of a party whose units are ids.
func digitGroups(party []mapload.PartyMember, ids []sim.EntityID) (groups [ui.SelectionGroups][]uint32) {
	for i, p := range party[:min(len(party), len(ids))] {
		for n := range groups {
			if p.Digits&(1<<n) != 0 {
				groups[n] = append(groups[n], uint32(ids[i]))
			}
		}
	}
	return groups
}

// loadDigits gives the members the groups the loaded town file's store lists
// their ids in; the town LOAD stores the digits (SAV-1975, R2-SESSION-577). A
// member's id is the one the file binds him to, or the one of his record in
// chars, the file's party in the members' order, where the file binds nobody
// (R2-ENGINE-6149). A store that does not read gives none. The town keeps the
// same ids for its next mission.
func (s *CampaignSession) loadDigits(chars []sav.Character, words bool, dialect sim.ScriptDialect) {
	city := s.originalCity.snapshot()
	leaves, _ := townApplicationOptions(city)
	source, kept := sav.DocumentStateData{RootKind: 17, ValueRecords: leaves}, townRuntimeIDs(s.Carried, city).kept
	if len(kept) == 0 && len(chars) == len(s.Carried) {
		for i, c := range chars {
			if c.RuntimeID != 0 {
				kept[s.Carried[i].ID] = c.RuntimeID
			}
		}
	}
	if s.Town != nil {
		s.Town.partyIDs = map[string]uint32{}
	}
	var groups [sav.ObjectGroups][]uint32
	for n := range groups {
		groups[n], _, _ = originalObjectIDs(source, sav.ObjectGroupPath(n), words)
	}
	if !dialect.KeepsEveryGroup() {
		keepLastGroup(&groups)
	}
	for i := range s.Carried {
		s.Carried[i].Digits = 0
		id, bound := kept[s.Carried[i].ID]
		// The hired men are built anew after the LOAD; an id over a word is
		// none the original gives, and the next SAVE repairs it (SAV-1371).
		if bound && id <= 0xFFFF && s.Town != nil && !s.Carried[i].Hired() {
			s.Town.partyIDs[s.Carried[i].ID] = id
		}
		for n, ids := range groups {
			if bound && slices.Contains(ids, id) {
				s.Carried[i].Digits |= 1 << n
			}
		}
	}
}

// numberedUnit is a unit of a town file and the groups it is in.
type numberedUnit struct {
	id     uint32
	digits uint16
}

// cityNumberedUnits is the party's units under the ids the town file gives
// them. The file's actors stand in party order.
func cityNumberedUnits(city sav.CityData, party []mapload.PartyMember) (units []numberedUnit) {
	n := 0
	for _, o := range city.Objects {
		if o.Unit == nil || (o.Class != "Human" && o.Class != "Unit") || n >= len(party) {
			continue
		}
		if id, ok := cityTokenRuntimeID(cityObjectToken(o)); ok {
			units = append(units, numberedUnit{id, party[n].Digits})
		}
		n++
	}
	return units
}

// writeTownGroups writes the numbered groups of units into the town file,
// first in the order the loaded file has them.
func writeTownGroups(data *sav.CityData, loaded []sav.CityStateRecordData, units []numberedUnit, words bool) {
	source := sav.DocumentStateData{RootKind: 17, ValueRecords: loaded}
	state := sav.DocumentStateData{RootKind: data.State.RootKind, DirectoryRecords: data.State.DirectoryRecords, ValueRecords: data.State.ValueRecords}
	for n := range sav.ObjectGroups {
		var group []uint32
		for _, u := range units {
			if u.digits&(1<<n) != 0 {
				group = append(group, u.id)
			}
		}
		if ids, held, err := originalObjectIDs(source, sav.ObjectGroupPath(n), words); err == nil && held {
			ids = slices.DeleteFunc(ids, func(id uint32) bool { return !slices.Contains(group, id) })
			group = append(ids, slices.DeleteFunc(group, func(id uint32) bool { return slices.Contains(ids, id) })...)
		}
		sav.SetObjectGroup(&state, n, group)
	}
	data.State.ValueRecords = state.ValueRecords
}
