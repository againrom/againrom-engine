package game

import (
	"iter"
	"slices"

	"againrom/pkg/mapload"
)

type heroPlace uint8

const (
	withPlayer heroPlace = iota
	inWaiting
	fromChain
	forHire
)

// Party travels with the player. Waiting is the town party while guests play.
// Won lies over the town records. Fallen keys stay out. Hire and state supply the offers.
type campaignHeroes struct {
	party, waiting []mapload.PartyMember
	records, won   *guestMission
	fallen         []string
	hire           *hireProfile
	state          hireState
}

type heroVisit struct {
	member func() *mapload.PartyMember // nil result when the hire cannot be made
	link   *guestMission
	where  heroPlace
	key    string
	index  int
	main   bool
}

// Keep links without a member for the running mission and campaign return.
func (s campaignHeroes) links() (list []*guestMission, latest map[string]*guestMission) {
	latest = make(map[string]*guestMission)
	for i, head := range []*guestMission{s.won, s.records} {
		for g := head; g != nil; g = g.previous {
			if g.member != nil {
				key := registryKey(*g.member)
				if key != "" && latest[key] == nil {
					latest[key] = g
				} else if i == 1 && s.won != nil && key != "" {
					continue
				}
				if slices.Contains(s.fallen, key) {
					continue
				}
			}
			list = append(list, g)
		}
	}
	return list, latest
}

func (s campaignHeroes) chain() *guestMission {
	links, _ := s.links()
	var out *guestMission
	for _, g := range slices.Backward(links) {
		c := *g
		c.previous, out = out, &c
	}
	return out
}

// Walk each source in order, party, waiting slots, earlier chains newest first,
// then hire rows. The last waiting town names the hero before any substitution.
func (first campaignHeroes) walk(rest ...campaignHeroes) iter.Seq[heroVisit] {
	return func(yield func(heroVisit) bool) {
		sources := append([]campaignHeroes{first}, rest...)
		home := first.party
		for _, s := range sources {
			if s.waiting != nil {
				home = s.waiting
			}
		}
		main := mapload.StartingHero(home)
		mainKey := registryKey(main)
		seen := make(map[string]bool)
		visit := func(h heroVisit) bool {
			if h.key != "" && seen[h.key] {
				return true
			}
			seen[h.key] = true
			return yield(h)
		}
		for _, s := range sources {
			chain, latest := s.links()
			for where, group := range [][]mapload.PartyMember{s.party, s.waiting} {
				for i := range group {
					m := &group[i]
					key := registryKey(*m)
					h := heroVisit{where: heroPlace(where), index: i, key: key, main: key != "" && key == mainKey}
					if mainKey == "" && len(home) > 0 && &group[0] == &home[0] {
						h.main = m.StartingHero || !main.StartingHero && i == 0
					}
					if h.where == inWaiting {
						if !m.StartingHero && slices.Contains(s.fallen, key) {
							continue
						}
						if h.link = latest[key]; h.link != nil {
							joined := *h.link.member
							joined.ID, joined.StartingHero, joined.PlayerCharacter = m.ID, m.StartingHero, m.PlayerCharacter
							m = &joined
						}
					}
					h.member = func() *mapload.PartyMember { return m }
					if !visit(h) {
						return
					}
				}
			}
			for _, g := range chain {
				if g.member == nil {
					continue
				}
				member := func() *mapload.PartyMember {
					m := *g.member
					m.StartingHero = false
					return &m
				}
				if !visit(heroVisit{member: member, link: g, where: fromChain, key: registryKey(*g.member)}) {
					return
				}
			}
			if s.hire == nil {
				continue
			}
			for _, row := range s.hire.walk(s.state) {
				makeMember := func() *mapload.PartyMember {
					m, ok := hireMembers(s.hire, s.state, row.identity, 1)
					if !ok {
						return nil
					}
					return &m[0]
				}
				if !visit(heroVisit{member: makeMember, where: forHire, key: row.key()}) {
					return
				}
			}
		}
	}
}

func (s campaignHeroes) left(key string) bool {
	_, latest := campaignHeroes{won: s.won}.links()
	return latest[key] != nil || slices.Contains(s.fallen, key)
}

func (s campaignHeroes) lookup(key string) (mapload.PartyMember, bool) {
	if key == "" {
		return mapload.PartyMember{}, false
	}
	for h := range s.walk() {
		if h.key != key {
			continue
		}
		if m := h.member(); m != nil {
			return mapload.CloneParty([]mapload.PartyMember{*m})[0], true
		}
		break
	}
	return mapload.PartyMember{}, false
}

func (s campaignHeroes) holds(key string) bool {
	_, ok := s.lookup(key)
	return ok
}

func (s campaignHeroes) parties() (members, records []mapload.PartyMember) {
	for h := range s.walk() {
		if h.where == fromChain {
			records = append(records, *h.member())
		} else if h.where == inWaiting {
			members = append(members, *h.member())
		}
	}
	return mapload.CloneParty(members), mapload.CloneParty(records)
}
