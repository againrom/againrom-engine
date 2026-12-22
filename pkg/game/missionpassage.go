package game

import (
	"maps"
	"slices"
	"strings"

	"againrom/pkg/mod"
)

// passageKind is what a win shows before the mission it opens (DIV-6037):
// nothing, the road, or the mission's world-map text.
type passageKind int

const (
	passageNone passageKind = iota
	passageMap
	passageBrief
)

// passage is the win of won leading into to: the walker and its origins.
type passage struct {
	won, to int
	// origins are the road origins, the primary first; empty for none.
	origins []partyPlace
	walker  string
	kind    passageKind
	// crossOnly is a map passage with no road: the walking party has no
	// point to leave from, so the map plays the destination Cross at the
	// mission's point and moves no party.
	crossOnly bool
	// scroll shows the mission's briefing scroll over the world map before
	// the passage plays; the row's briefing-screen chooses it.
	scroll bool
}

// missionWalker is the party that plays mission n.
func missionWalker(missions mod.MissionData, n int) string {
	if row := newMissionIdentity(n, nil, missions).row(); row != nil {
		return row.Walker()
	}
	return mod.PartyMain
}

// passageOrigin is the origins the mission successor's party walks from after
// the win of n: the primary first, then every other. A row's road-from
// forces one origin; otherwise the origins are the places the walker's party
// stands, answered by walkerOrigins.
func passageOrigin(missions mod.MissionData, c Campaign, won func(int) bool, n, successor int, point func(partyPlace) bool, locations characterLocations) []partyPlace {
	if n == 0 {
		// A new game has no won mission and no mission 0 point to leave from.
		return nil
	}
	if row := newMissionIdentity(successor, nil, missions).row(); row != nil && row.RoadFrom > 0 {
		return []partyPlace{{kind: placeMission, id: row.RoadFrom}}
	}
	return walkerOrigins(missions, c, won, n, successor, missionWalker(missions, successor), point, locations)
}

// walkerOrigins are the places the party of walker stands after the win of n
// into successor, the walker taken as data. The main party stands where the
// existing line of wins puts it: at n when n is on that line or guest-links
// to successor and has a point, else at the nearest mission on that line
// whose win opened the way to n with a point, else at n. A companion party
// walks from the won mission through its guest link; every other companion
// party walks from the distinct places of its members that have a point,
// ordered by kind then id.
func walkerOrigins(missions mod.MissionData, c Campaign, won func(int) bool, n, successor int, walker string, point func(partyPlace) bool, locations characterLocations) []partyPlace {
	if walker == mod.PartyMain {
		same := func(x int) bool { return missionWalker(missions, x) == walker }
		if (same(n) || guestLink(missions, n, successor)) && point(partyPlace{placeMission, n}) {
			return []partyPlace{{kind: placeMission, id: n}}
		}
		for x, steps := n, 0; steps <= len(missions.Missions)+len(c.Auto); steps++ {
			prev, ok := openedBy(missions, c, won, x)
			if !ok {
				break
			}
			if same(prev) && point(partyPlace{placeMission, prev}) {
				return []partyPlace{{kind: placeMission, id: prev}}
			}
			x = prev
		}
		return []partyPlace{{kind: placeMission, id: n}}
	}
	if guestLink(missions, n, successor) {
		return []partyPlace{{kind: placeMission, id: n}}
	}
	var origins []partyPlace
	for _, key := range strings.Split(walker, ",") {
		at, ok := locations.of(walkerMember(key))
		if ok && point(at) {
			origins = append(origins, at)
		}
	}
	return sortPlaces(origins)
}

// guestLink reports that successor is guest link n's next link.
func guestLink(missions mod.MissionData, n, successor int) bool {
	m := newMissionIdentity(successor, nil, missions).own
	return m != nil && newMissionIdentity(n, nil, missions).own != nil && m.After == n
}

// openedBy is the mission whose win opened x with no town between: a guest
// row's after, else the lowest won mission whose automatic link is x.
func openedBy(missions mod.MissionData, c Campaign, won func(int) bool, x int) (int, bool) {
	if m := newMissionIdentity(x, nil, missions).own; m != nil {
		return m.After, true
	}
	for _, k := range slices.Sorted(maps.Keys(c.Auto)) {
		if c.Auto[k] == x && won(k) {
			return k, true
		}
	}
	return 0, false
}

// missionPassage is the passage the town's session takes from won mission n
// into successor.
func (t *townScreen) missionPassage(n, successor int) passage {
	b := worldMapEntryBuilder{assets: t.art.worldMap(), in: t.in}
	point := func(p partyPlace) bool { return b.placePoint(p).Enabled }
	var locations characterLocations
	if t.sess != nil && t.sess.Town != nil {
		locations = t.sess.Town.locations
	}
	return passageOf(tableMissions(t.in.Table), t.sess.heroCampaign(t.in.Campaign.Value()), t.sess.Town.Done, n, successor, point, locations)
}

// passageOf is the one decision of the passage from won mission n into
// successor, the missions won answering won. A row's passage chooses;
// without one the road shows from its origins when the mission has a point;
// a party with no origin to leave from gets the destination Cross alone at a
// mission that has one; else a mod's row shows its text and an installed
// mission opens as before. A campaign row n's own automatic link reaches
// starts as the installed mission does: the road, else at once (DIV-6037).
// The main party with no won point on the line stands where it stands
// (DIV-5738).
func passageOf(missions mod.MissionData, c Campaign, won func(int) bool, n, successor int, point func(partyPlace) bool, locations characterLocations) passage {
	p := passage{won: n, to: successor, walker: missionWalker(missions, successor)}
	p.origins = passageOrigin(missions, c, won, n, successor, point, locations)
	primary := partyPlace{}
	if len(p.origins) > 0 {
		primary = p.origins[0]
	}
	walks := p.walker == mod.PartyMain || len(p.origins) > 0 && point(primary)
	road := walks && (p.walker == mod.PartyMain && primary == (partyPlace{placeMission, n}) || len(p.origins) > 0 && point(primary)) && point(partyPlace{placeMission, successor})
	row := newMissionIdentity(successor, nil, missions).row()
	declared := ""
	if row != nil {
		declared = row.Passage
		p.scroll = row.BriefingScreen == mod.BriefingScroll && declared != mod.PassageBrief
	}
	next, linked := c.AutoAdvance(n)
	installed := row == nil || linked && next == successor && row.Campaign()
	target := point(partyPlace{placeMission, successor})
	switch {
	case declared == mod.PassageNone:
	case declared == mod.PassageBrief:
		p.kind = passageBrief
	case n == 0:
		// A new game shows nothing by default. Its party has no point to leave
		// from: a map passage plays the destination Cross at the mission's
		// point.
		if declared == mod.PassageMap && target {
			p.kind, p.crossOnly = passageMap, true
		}
	case road:
		p.kind = passageMap
	case row != nil && !walks && target:
		p.kind, p.crossOnly = passageMap, true
	case installed && declared == "":
	case row != nil:
		p.kind = passageBrief
	}
	return p
}
