package game

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// characterLocation is one party member's world-map place: the member's key
// (mapload.PartyMember.ID) and where the member stands.
type characterLocation struct {
	key string
	at  partyPlace
}

// characterLocations are the party members' world-map places, kept sorted by
// member key. The zero place is none: the member has not reached one.
type characterLocations []characterLocation

// of answers key's place and whether the member has one.
func (l characterLocations) of(key string) (partyPlace, bool) {
	i, found := slices.BinarySearchFunc(l, key, func(e characterLocation, k string) int {
		return cmp.Compare(e.key, k)
	})
	if !found {
		return partyPlace{}, false
	}
	return l[i].at, true
}

// set writes key's place, replacing any place the member held. It is the
// one entry write; place is the one writer of locations.
func (l *characterLocations) set(key string, at partyPlace) {
	i, found := slices.BinarySearchFunc(*l, key, func(e characterLocation, k string) int {
		return cmp.Compare(e.key, k)
	})
	if found {
		(*l)[i].at = at
		return
	}
	*l = slices.Insert(*l, i, characterLocation{key: key, at: at})
}

// place writes at as the place of each of members, replacing any place a
// member held; no members writes nothing.
func (l *characterLocations) place(members []string, at partyPlace) {
	for _, key := range members {
		l.set(key, at)
	}
}

// inTown is l after a LOAD: who stood in town from, the party's, stands with
// the party in town to, and who stood in another town the campaign does not
// hold stands in town other. A from of 0 is no town.
func (l characterLocations) inTown(held func(id int) bool, from, to, other int) characterLocations {
	out := slices.Clone(l)
	for i := range out {
		switch at := &out[i].at; {
		case at.kind != placeTown:
		case at.id == from:
			at.id = to
		case !held(at.id):
			at.id = other
		}
	}
	return out
}

// holdsTown reports a town of the campaign's chapters.
func (t *Town) holdsTown(id int) bool {
	return slices.ContainsFunc(t.camp.Towns.chapterTowns(), func(e town.Entry) bool { return e.ID == id })
}

// walkerMember is the party member ID one walker key names: the hero's own,
// an install companion's npc record, or a mod character's key.
func walkerMember(key string) string {
	if key == mod.PartyHero {
		return key
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(key, "npc")); err == nil && mod.InstallCharacterKey(int32(n)) == key {
		return guestMemberID(mod.Character{NPC: int32(n)})
	}
	return guestMemberID(mod.Character{Key: key})
}

// sortPlaces orders places by kind, then by id, and drops duplicates.
func sortPlaces(places []partyPlace) []partyPlace {
	slices.SortFunc(places, func(a, b partyPlace) int {
		if a.kind != b.kind {
			return cmp.Compare(a.kind, b.kind)
		}
		return cmp.Compare(a.id, b.id)
	})
	return slices.Compact(places)
}

// deriveLocations are the places the won missions give the party members
// that played them: each won mission of a companion party with a world-map
// point (pointed), in ascending mission number, sets its walker's members at
// the mission's place; a won mission without a point moves no one.
func deriveLocations(missions mod.MissionData, won, pointed func(int) bool) characterLocations {
	var numbers []int
	for _, m := range missions.Missions {
		if m.Number > 0 && !m.Off && !slices.Contains(numbers, m.Number) {
			numbers = append(numbers, m.Number)
		}
	}
	slices.Sort(numbers)
	return playedLocations(missions, slices.DeleteFunc(numbers, func(n int) bool { return !won(n) }), pointed)
}

// playedLocations are the places the missions wins, won in that order, give
// the party members that played them (deriveLocations).
func playedLocations(missions mod.MissionData, wins []int, pointed func(int) bool) characterLocations {
	var out characterLocations
	for _, n := range wins {
		if !pointed(n) {
			continue
		}
		walker := missionWalker(missions, n)
		if walker == mod.PartyMain {
			continue
		}
		var members []string
		for _, key := range strings.Split(walker, ",") {
			members = append(members, walkerMember(key))
		}
		out.place(members, partyPlace{kind: placeMission, id: n})
	}
	return out
}

// carryCharacterLocations sets each member of the party that played mission
// n to that mission's place when the mission has a world-map point; a win
// without one leaves every place as it was.
func carryCharacterLocations(c carrierTown) error {
	if c.t == nil || c.pointed == nil || !c.pointed(c.n) {
		return nil
	}
	var members []string
	for _, p := range c.party {
		if p.ID != "" {
			members = append(members, p.ID)
		}
	}
	c.t.locations.place(members, partyPlace{kind: placeMission, id: c.n})
	return nil
}

// restoreCharacterLocations puts a Snapshot's character locations on the town.
func restoreCharacterLocations(c carrierTown) error {
	c.t.locations = slices.Clone(c.s.locations)
	return nil
}

// modMarkLocation is one party member's place in the mod mark.
type modMarkLocation struct {
	Key  string `json:"key"`
	Kind int    `json:"kind"`
	ID   int    `json:"id"`
}

// markLocations is the character locations in the mod mark's form, an empty
// list for none.
func markLocations(l characterLocations) []modMarkLocation {
	out := make([]modMarkLocation, len(l))
	for i, e := range l {
		out[i] = modMarkLocation{Key: e.key, Kind: e.at.kind, ID: e.at.id}
	}
	return out
}

// markedLocations reads a mod mark's character locations, nil for a mark
// without the list: each key non-empty and strictly ascending, each kind a
// mission or a town, each id positive. Their count is the writer's own.
func markedLocations(list []modMarkLocation) (characterLocations, error) {
	if list == nil {
		return nil, nil
	}
	out := characterLocations{}
	for i, l := range list {
		if l.Key == "" || i > 0 && list[i-1].Key >= l.Key {
			return nil, fmt.Errorf("the mod mark's character location %q is empty or out of order", l.Key)
		}
		if l.Kind != placeMission && l.Kind != placeTown {
			return nil, fmt.Errorf("the mod mark's character location %q has kind %d, not a mission or a town", l.Key, l.Kind)
		}
		if l.ID <= 0 {
			return nil, fmt.Errorf("the mod mark's character location %q has id %d, not a positive id", l.Key, l.ID)
		}
		out = append(out, characterLocation{key: l.Key, at: partyPlace{kind: l.Kind, id: l.ID}})
	}
	return out, nil
}
