package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
)

// settleUndressed joins each unit a script undressed in the step (DIV-6908) to
// equipped, the units settleWorn derives after it. A clothing layer, whose
// unit lies in the pack already, comes off the unit's record here.
func (mw *mapWorld) settleUndressed(taken []sim.Undressed, equipped []wornBefore) []wornBefore {
	for _, u := range taken {
		member := mw.missionPartyMember(u.Unit)
		layers := member != nil && len(member.Layers) > 0
		if layers {
			member.Layers = nil
		}
		if k := slices.IndexFunc(equipped, func(b wornBefore) bool { return b.id == u.Unit }); k >= 0 {
			equipped[k].layers = equipped[k].layers || layers
			continue
		}
		equipped = append(equipped, wornBefore{id: u.Unit, worn: u.Worn, layers: layers})
	}
	return equipped
}

// rosterMember is the record of a person the map placed, false for any other
// unit.
func (mw *mapWorld) rosterMember(id sim.EntityID) (mapload.PartyMember, bool) {
	if mw.mission == nil || mw.mission.state == nil {
		return mapload.PartyMember{}, false
	}
	member, ok := mw.mission.state.Start.Roster[id]
	return member, ok
}

// redressPerson gives a person other than the inventory subject the body and
// the class of what it now wears, where it is drawn from its worn things: a
// party member and a placed person of the Hero type. A hired man and any other
// person keep the figure of their class (ANIM-106).
func (mw *mapWorld) redressPerson(id sim.EntityID) {
	if mw.mission == nil {
		return
	}
	e, _ := mw.entity(id)
	drawn := drawnTypeID(e, mw.mission.drawnHeroes)
	member, party := mw.missionPartyMember(id), true
	if member == nil {
		roster, placed := mw.rosterMember(id)
		if !placed {
			return
		}
		member, party = &roster, false
	}
	if member.Hired() || !data.FigureIsHero(drawn) {
		return
	}
	look, ok := redressedLook(mw.world, id, *member, mw.mission.list, heroInPlay)
	if !ok {
		return
	}
	if data.FigureIsHero(e.TypeID) {
		redressPartyMember(mw.world, id, member, mw.mission.list, heroInPlay)
	} else {
		member.Body, member.BodyDir = string(look.Body), look.Dir
	}
	if !party {
		mw.mission.state.Start.Roster[id] = *member
	}
	if char, ok := mw.chars[id]; ok {
		char.UnitNameIndex = int(look.Class)
		mw.chars[id] = char
	}
	if mw.units == nil {
		return
	}
	if art := rosterBodyArt(mw.units, mw.mission.src, drawn, look.Dir, look.Body, look.Class, member.Mage); art != nil {
		if mw.art == nil {
			mw.art = make(map[sim.EntityID]*terrain.UnitClass)
		}
		mw.art[id] = art
	}
}
