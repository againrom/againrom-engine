package game

import (
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// partyPoint is a point of a map's run at which its World takes words off the
// party that plays it.
type partyPoint uint8

const (
	// partyBuilt is the World built, or a LOAD's party put in place of its own.
	partyBuilt partyPoint = iota
	// partySeated is the World seated, before the driver.
	partySeated
	// partyOpened is the driver opened.
	partyOpened
	// partyJoined is a hero joined to a campaign mission's party.
	partyJoined
	// partySessionJoined is a member joined to a session's party.
	partySessionJoined
	// partyEntered is a running map taken over by the player who enters it and
	// by its host. It takes every word, so one a start gives cannot be left out.
	partyEntered
)

// partyWords are the words a tick reads off the party and no byte form holds,
// each with the points before an entry that set it.
var partyWords = []struct {
	at  []partyPoint
	set func(w *sim.World, party []mapload.PartyMember, ids []sim.EntityID, visits bool)
}{
	{[]partyPoint{partySeated, partySessionJoined}, func(w *sim.World, _ []mapload.PartyMember, ids []sim.EntityID, visits bool) {
		w.SetBuildingVisits(visits, ids)
	}},
	{[]partyPoint{partyOpened, partyJoined, partySessionJoined}, func(w *sim.World, party []mapload.PartyMember, ids []sim.EntityID, _ bool) {
		w.SetMainHeroes(mapload.MainHeroIDs(party, ids), mapload.StartingHeroIDs(party, ids)...)
	}},
	{[]partyPoint{partyOpened}, func(w *sim.World, party []mapload.PartyMember, ids []sim.EntityID, _ bool) {
		w.SetStartingHero(heroClassSubject(party, ids, w))
	}},
	// Seated too: a LOAD by the records makes the World anew after it is built.
	{[]partyPoint{partyBuilt, partySeated}, func(w *sim.World, party []mapload.PartyMember, ids []sim.EntityID, _ bool) {
		w.SetSackDocuments(questDocuments(party, ids))
	}},
}

// setPartyWords gives w the words of point at off party, whose entities are
// ids. visits says whether its units visit the map's buildings, a session's.
func setPartyWords(at partyPoint, w *sim.World, party []mapload.PartyMember, ids []sim.EntityID, visits bool) {
	for _, word := range partyWords {
		if at == partyEntered || slices.Contains(word.at, at) {
			word.set(w, party, ids, visits)
		}
	}
}

// captureNativeHistories keeps on each member who carries state what his
// actor is made with, at a map's start and at an entry into a running one.
func captureNativeHistories(w *sim.World, party []mapload.PartyMember, ids []sim.EntityID) {
	for i, id := range ids {
		if i >= len(party) || party[i].Carry == nil {
			continue
		}
		if e, ok := w.Entity(id); ok {
			party[i].Carry.NativeHistory = mapload.CaptureNativeCarryHistory(e)
		}
	}
}
