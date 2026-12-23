package game

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// heroLinks is the mission the win of n leads each starting hero to with no
// town between: the campaign's successor, or n's list read for each.
func (c Campaign) heroLinks(n int) mod.HeroLinks {
	var out mod.HeroLinks
	for _, k := range herokind.PictureOrder {
		out[k] = c.Auto[n]
		if next, ok := mod.LinkFor(c.Links[n], k); ok {
			out[k] = next
		}
	}
	return out
}

// linkParents are the missions whose win leads some hero to mission n, by
// number; none for no mission.
func (c Campaign) linkParents(n int) []int {
	var out []int
	for _, p := range slices.Concat(slices.Collect(maps.Keys(c.Auto)), slices.Collect(maps.Keys(c.Links))) {
		if links := c.heroLinks(p); n != 0 && slices.Contains(links[:], n) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// standsAt reports whether campaign mission n already has place f and no
// other: f.after leads those of its players f names, and no one else, to n,
// or n's one hand-out is f's.
func standsAt(towns []mod.OfferRecord, c Campaign, players func(int) herokind.Set, n int, f addMapForm) bool {
	led := map[int]herokind.Set{}
	for _, p := range c.linkParents(n) {
		links, all := c.heroLinks(p), players(p)
		for _, k := range herokind.PictureOrder {
			if all.Holds(k) && links[k] == n {
				led[p] |= herokind.SetOf(k)
			}
		}
	}
	var given []mod.OfferRecord
	for _, o := range towns {
		if !o.Off && o.Row.Kind == town.OfferMission && o.Row.Topic == n {
			given = append(given, o)
		}
	}
	if f.afterMission {
		who := players(f.after)
		if f.heroes != 0 {
			who &= f.heroes
		}
		return who != 0 && len(given) == 0 && len(led) == 1 && led[f.after] == who
	}
	if len(led) != 0 || len(given) != 1 {
		return false
	}
	o := given[0]
	if f.offer.Table != "" {
		return o.Key() == f.offer
	}
	return o.Row.Chapter() == f.chapter && o.Table == f.table && o.Row.NPC == f.npc
}

// linkReached are the starting heroes the links from roots lead to each
// mission; a mission no link reaches is not in it.
func (c Campaign) linkReached(roots []int) map[int]herokind.Set {
	out := map[int]herokind.Set{}
	for _, k := range herokind.PictureOrder {
		auto := c.forHero(k).Auto
		for n := range mod.LinkReached(roots, auto, len(auto)) {
			out[n] |= herokind.SetOf(k)
		}
	}
	return out
}

// linkPlayers answers the starting heroes who play a mission of flow: those
// the links lead to it from the install's missions and from the missions a
// town hands out, and every hero for a mission none of them reaches.
func (s *mapInspectionEdits) linkPlayers(flow *campaignFlow) func(int) herokind.Set {
	c := s.inspector.installFlow().campaign
	reached := flow.campaign.linkReached(slices.Concat(c.Main, c.Side, c.Offered, flow.missions.HandedOut))
	return func(n int) herokind.Set {
		if set := reached[n]; set != 0 {
			return set
		}
		return herokind.Every
	}
}

// statedLinks is what the row of mission n states for its win to lead each of
// its players as next does: nothing for the install's own route, one number
// for every hero, -1 for none, else the list. The file has no list that
// leaves a hero without a mission, so that is refused.
func (s *mapInspectionEdits) statedLinks(n int, next mod.HeroLinks, players herokind.Set) (*int, []mod.AutoLink, error) {
	next = next.For(players)
	if to, one := next.One(herokind.Every); one {
		if to == s.inspector.installFlow().campaign.Auto[n] {
			return nil, nil, nil
		}
		if to == 0 {
			to = -1
		}
		return &to, nil, nil
	}
	if slices.Contains(next[:], 0) {
		return nil, nil, wordErr("editor.graph.err.heroless", n)
	}
	return nil, next.Variants(), nil
}

// linkHeroes is what the row of mission n of draft w states once its win
// leads heroes to the mission value names, as the successor field takes it
// (empty is the install's link), and the others where it led them. -1 takes
// the heroes' arrow away: they take the one mission the others are led to.
func (s *mapInspectionEdits) linkHeroes(w *editorWorkspaceState, n int, heroes herokind.Set, value string) (*int, []mod.AutoLink, error) {
	flow, err := s.draftOf(w)
	if err != nil {
		return nil, nil, err
	}
	next, players := flow.campaign.heroLinks(n), s.linkPlayers(flow)(n)
	if heroes&players == 0 {
		return nil, nil, wordErr("editor.graph.err.notplayed", n)
	}
	to := s.inspector.installFlow().campaign.Auto[n]
	if value = strings.TrimSpace(value); value != "" {
		if to, err = strconv.Atoi(value); err != nil || to == 0 || to < -1 {
			return nil, nil, wordErr("editor.graph.err.successor")
		}
	}
	if to == -1 {
		to = 0
		if rest := players &^ heroes; rest != 0 {
			one := false
			if to, one = next.One(rest); !one {
				return nil, nil, wordErr("editor.graph.err.heroless", n)
			}
		}
	}
	for _, k := range herokind.PictureOrder {
		if heroes.Holds(k) {
			next[k] = to
		}
	}
	return s.statedLinks(n, next, players)
}

// cutHeroes splits a value of the graph's successor and place fields into the
// heroes it holds for and the rest (ui.LinkValue); every hero without them.
func cutHeroes(value string) (herokind.Set, string, error) {
	number, rest, ok := strings.Cut(value, "|")
	if !ok {
		return herokind.Every, value, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil || n <= 0 || n > int(ui.EveryHero) {
		return 0, "", wordErr("editor.graph.addmap.err.pick", wordRef("editor.graph.addmap.heroes"))
	}
	return ui.HeroAudience(n).Set(), rest, nil
}
