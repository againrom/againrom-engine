package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Keep the current source graph when an imported World becomes a town. The
// active-mission SAV writer already performs this projection; abandoning it
// here made the later town SAVE incorrectly use the new-campaign constructor.
func (s *CampaignSession) retainMissionCity(in townInstall, mission int, world *sim.World) error {
	source, err := snapshotSavedDocument(s.live.mission.state)
	if err != nil {
		return err
	}
	city := Snapshot{Party: s.Carried, Difficulty: s.Difficulty}
	provenance, err := s.missionCityProvenance(in, city, Snapshot{SavedDocument: source}, world)
	if err != nil {
		return err
	}
	characters, err := provenance.SourceParty()
	if err != nil {
		return err
	}
	// The baseline must be reproducible from the retained document alone, as
	// on a cold original-city LOAD. Live carried values remain separate.
	read := recordRulesFor(tableEdition(in.table), townRecord)
	baseline, report := restorePartyCharacters(append([]sav.Character(nil), characters...), nil, nil, in.bodies, in.table, partyRecords{modifiedStats: read.modifiedStats})
	if report.Err != nil || report.Fallback {
		return fmt.Errorf("cannot bind returned source roster: %v", report.Err)
	}
	persistent := characters[:0]
	for _, c := range characters {
		if persistentOriginalCharacter(c, in.table) {
			persistent = append(persistent, c)
		}
	}
	persistent, _, _ = leadFirst(persistent)
	mapload.NameParty(baseline)
	clearRestoredMissionPosition(baseline)
	state := bindOriginalCity(provenance, persistent, baseline, nil, in.table)
	if state.unavailable != nil {
		return state.unavailable
	}
	packs, worn := captureCityGraphs(s.live.mission.party, world, s.live.mission.ids)
	// A character whose party member is missing, repeated or fails its
	// return check is set aside; every other member keeps its retained
	// record, and a member the document never held has none.
	for i := range state.bindings {
		binding := &state.bindings[i]
		var member *mapload.PartyMember
		repeated := false
		for j := range s.Carried {
			if s.Carried[j].ID == binding.partyID {
				repeated = member != nil
				member = &s.Carried[j]
			}
		}
		if member == nil || repeated {
			binding.setAside = true
			continue
		}
		if member.Carry == nil {
			// The graph just constructed this town grant. Bind its complete
			// source basis before the next mission's strict entry join.
			if exact, err := binding.replayedMember(*member, in.campaign); err != nil || !exact {
				binding.setAside = true
				continue
			}
			*member = mapload.CloneParty([]mapload.PartyMember{binding.baseline})[0]
			continue
		}
		returned := &SnapshotCityReturn{Version: 1, Identity: binding.character.Identity,
			Mission: mission, Member: mapload.CloneParty([]mapload.PartyMember{*member})[0]}
		if member.Carry.LiveLoad != nil {
			if graph := packs[member.ID]; graph != nil {
				returned.Version, returned.Holdings = 2, graph
				if equipped := worn[member.ID]; equipped != nil {
					returned.Version, returned.Worn = 3, equipped
				}
			}
		}
		if binding.checkReturn(returned) != nil {
			binding.setAside = true
			continue
		}
		binding.returned = returned
	}
	if !slices.ContainsFunc(state.bindings, func(b originalCityBinding) bool { return !b.setAside }) {
		return fmt.Errorf("no returned member binds to its source character")
	}
	state.captureSession(s)
	// Offered is a transient arrival advisory. A cold city import has none;
	// citySaveAdvisory independently admits the current settled-town value.
	state.baselineOffered = 0
	s.originalCity = state
	return nil
}
