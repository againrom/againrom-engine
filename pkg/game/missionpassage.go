package game

import (
	"maps"
	"slices"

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

// passage is the win of won leading into to: the walker and its origin.
type passage struct {
	won, from, to int
	walker        string
	kind          passageKind
	// crossOnly is a map passage with no road: the walking party has no
	// point to leave from, so the map plays the destination Cross at the
	// mission's point and moves no party.
	crossOnly bool
}

// missionWalker is the party that plays mission n.
func missionWalker(missions mod.MissionData, n int) string {
	if row := newMissionIdentity(n, nil, missions).row(); row != nil {
		return row.Walker()
	}
	return mod.PartyMain
}

// passageOrigin is the mission successor's party walks from after the win
// of n: the last mission with a point that party won on the line of wins
// that opened successor, n first; a point another party won is not its own.
// A mission without a point does not move the party. Without one on the
// line, a companion party walks from the last mission with a point it won
// anywhere in the campaign, the highest mission number first, since the
// session keeps wins in an unordered set (Town.Done). Without one the main
// party stands where it stands, which answers n; a companion with no won
// point anywhere answers n, false.
func passageOrigin(missions mod.MissionData, c Campaign, won func(int) bool, n, successor int, point func(int) bool) (int, bool) {
	walker := missionWalker(missions, successor)
	same := func(x int) bool {
		w := missionWalker(missions, x)
		return w == walker
	}
	if (same(n) || guestLink(missions, n, successor)) && point(n) {
		return n, true
	}
	for x, steps := n, 0; steps <= len(missions.Missions)+len(c.Auto); steps++ {
		prev, ok := openedBy(missions, c, won, x)
		if !ok {
			break
		}
		if same(prev) && point(prev) {
			return prev, true
		}
		x = prev
	}
	if walker != mod.PartyMain {
		last, found := 0, false
		for _, m := range missions.Missions {
			if m.Number != successor && won(m.Number) && point(m.Number) &&
				missionWalker(missions, m.Number) == walker && (!found || m.Number > last) {
				last, found = m.Number, true
			}
		}
		if found {
			return last, true
		}
	}
	return n, walker == mod.PartyMain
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
	point := func(x int) bool { return b.missionPoint(x).Enabled }
	return passageOf(tableMissions(t.in.Table), t.sess.heroCampaign(t.in.Campaign.Value()), t.sess.Town.Done, n, successor, point)
}

// passageOf is the one decision of the passage from won mission n into
// successor, the missions won answering won. A row's passage chooses;
// without one the road shows when both ends have a point; a party with no
// point to leave from gets the destination Cross alone at a mission that has
// one; else a mod's row shows its text and an installed mission opens as
// before. A campaign row n's own automatic link reaches starts as the
// installed mission does: the road, else at once (DIV-6037). The main party
// with no won point on the line stands where it stands (DIV-5738).
func passageOf(missions mod.MissionData, c Campaign, won func(int) bool, n, successor int, point func(int) bool) passage {
	p := passage{won: n, to: successor, walker: missionWalker(missions, successor)}
	from, walks := passageOrigin(missions, c, won, n, successor, point)
	p.from = from
	road := walks && (from == n && p.walker == mod.PartyMain || point(from)) && point(successor)
	row := newMissionIdentity(successor, nil, missions).row()
	declared := ""
	if row != nil {
		declared = row.Passage
	}
	next, linked := c.AutoAdvance(n)
	installed := row == nil || linked && next == successor && row.Campaign()
	switch {
	case declared == mod.PassageNone:
	case declared == mod.PassageBrief:
		p.kind = passageBrief
	case road:
		p.kind = passageMap
	case row != nil && !walks && point(successor):
		p.kind, p.crossOnly = passageMap, true
	case installed && declared == "":
	case row != nil:
		p.kind = passageBrief
	}
	return p
}
