package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) addedRow(w *editorWorkspaceState, n int) int {
	stock := s.inspector.installFlow()
	if stock == nil || stock.campaign.holds(n) {
		return -1
	}
	return slices.IndexFunc(w.Project.Missions, func(m mod.Mission) bool {
		return m.Number == n && !m.Off && m.Map != "" && (m.Kind == mod.MissionCampaign || m.Kind == mod.MissionGuest)
	})
}

type missionPlacement struct {
	op     string
	place  addMapForm
	number string
}

func (s *mapInspectionEdits) placeMission(w *editorWorkspaceState, old int, edit missionPlacement) error {
	if err := s.campaignLocked(); err != nil {
		return err
	}
	op, f := edit.op, edit.place
	x, d := s.inspector, w.Project
	flow, err := s.draftOf(s.workspace)
	if err != nil {
		return err
	}
	c := flow.campaign
	rows, base, err := s.handoutRows(s.workspace)
	if err != nil {
		return err
	}
	at := s.addedRow(w, old)
	var row mod.Mission
	if old != 0 {
		if at < 0 {
			return wordErr("editor.graph.err.campaign", old)
		}
		row = d.Missions[at]
	} else {
		list, err := s.addMapLists(s.workspace, nil)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(list.maps, func(e mod.MapEntry) bool { return e.Path == f.path })
		if i < 0 {
			return wordErr("editor.graph.addmap.nomaps")
		}
		row = mod.MakeCampaign(w.Package.ID, mod.MissionData{Missions: d.Missions}, list.maps[i], 0, x.pageLanguage())
		if f.one {
			row.MainParty = false
			row.Party = []mod.GuestMember{{Hero: f.member == "", Character: f.member}}
		}
	}
	// Each starting hero has a line of his own through the campaign: next is
	// where old's win leads him, and detached where a mission's win leads him
	// once old is off his line. onward is where the placed mission leads him.
	players := s.linkPlayers(flow)
	next := c.heroLinks(old)
	detached := func(n int) mod.HeroLinks {
		links := c.heroLinks(n)
		for k, to := range links {
			if old != 0 && to == old {
				links[k] = next[k]
			}
		}
		return links
	}
	parents := c.linkParents(old)
	if old != 0 && op == "place" && row.Campaign() && standsAt(d.Towns, c, players, old, f) {
		return nil
	}
	heroes := f.heroes
	if heroes == 0 {
		heroes = herokind.Every
	}
	var onward mod.HeroLinks
	first := func(links mod.HeroLinks) int {
		low := 0
		for _, n := range links {
			if n > 0 && (low == 0 || n < low) {
				low = n
			}
		}
		return low
	}
	from, until := f.chapter, 0
	var target town.OfferRow
	if f.offer.Table != "" {
		var ok bool
		target, ok = keyed(rows, f.offer)
		if !ok || target.Kind != town.OfferMission || target.Topic == old {
			return wordErr("editor.graph.badtarget")
		}
		from, until = target.Chapter(), target.Topic
		for k := range onward {
			onward[k] = until
		}
	} else if op == "number" {
		from = row.After
		for _, p := range parents {
			from = max(from, p)
		}
		for _, r := range rows {
			if r.Kind == town.OfferMission && r.Topic == old {
				from = max(from, r.Chapter())
			}
		}
		until = first(next)
		for _, m := range d.Missions {
			if m.After == old && (until == 0 || until > m.Number) {
				until = m.Number
			}
		}
	} else if op == "place" && f.afterMission {
		from = f.after
		reached, err := s.linkReached(s.workspace)
		if err != nil {
			return err
		}
		if reached[from] == 0 || !s.campaignAnchor(w, from) || from == old {
			return wordErr("editor.graph.badtarget")
		}
		who := heroes & players(from)
		if who == 0 {
			return wordErr("editor.graph.err.notplayed", from)
		}
		onward = detached(from).For(who)
		until = first(onward)
		for k := range next {
			for child, steps := next[k], 0; child > 0 && s.addedRow(w, child) >= 0 && steps < len(d.Missions); steps++ {
				if child == from {
					return wordErr("editor.graph.chainfull")
				}
				child = c.heroLinks(child)[k]
			}
		}
	}
	n := 0
	if op != "remove" {
		if op == "number" && edit.number == "" {
			edit.number = " "
		}
		n, err = s.freeMissionNumber(w, c, from, until, old, row.Map, edit.number)
		if err != nil {
			return err
		}
	}
	if old != 0 && op != "number" {
		for _, p := range parents {
			i, err := s.campaignRow(w, p)
			if err != nil {
				return err
			}
			m := &d.Missions[i]
			if m.AutoGetMission, m.Links, err = s.statedLinks(p, detached(p), players(p)); err != nil {
				// old ends its heroes' line, and p leads the others on.
				return wordErr("editor.graph.err.lastofline", old, p, old)
			}
		}
	}
	var previous []town.OfferRow
	if old != 0 && op != "number" {
		for _, o := range slices.Clone(d.Towns) {
			if o.Off || o.Row.Kind != town.OfferMission || o.Row.Topic != old {
				continue
			}
			// A hand-out names one mission, whoever the hero is.
			to, one := next.For(players(old)).One(herokind.Every)
			if !one {
				return wordErr("editor.graph.err.heroesapart", old)
			}
			if to != 0 {
				if _, err := s.redirectHandout(w, rows, base, o.Key(), o.Row, to); err != nil {
					return err
				}
			} else {
				previous = append(previous, o.Row)
				if _, err := s.putHandout(w, rows, o.Key(), true, false, o.Row, "remove"); err != nil {
					return err
				}
			}
		}
		rows = slices.DeleteFunc(slices.Clone(rows), func(r town.OfferRow) bool { return r.Kind == town.OfferMission && r.Topic == old })
	}
	for i := range d.Missions {
		child := &d.Missions[i]
		if old == 0 || child.After != old {
			continue
		}
		switch {
		case op == "remove" && row.After != 0:
			child.After = row.After
		case op == "remove" && len(parents) == 1:
			child.After = parents[0]
		case n >= child.Number:
			return wordErr("editor.graph.chainfull")
		}
	}
	if old != 0 && n != old {
		if err := s.references(w).moveMission(old, n); err != nil {
			return err
		}
	}
	var placed town.OfferRow
	switch op {
	case "remove":
		d.removeMissionRow(at)
	case "place":
		row.Kind, row.After, row.Number = mod.MissionCampaign, 0, n
		if f.afterMission {
			i, err := s.campaignRow(w, from)
			if err != nil {
				return err
			}
			links := detached(from)
			for _, k := range herokind.PictureOrder {
				if heroes.Holds(k) {
					links[k] = n
				}
			}
			m := &d.Missions[i]
			if m.AutoGetMission, m.Links, err = s.statedLinks(from, links, players(from)); err != nil {
				return err
			}
		} else if f.offer.Table != "" {
			placed, err = s.redirectHandout(w, rows, base, f.offer, target, n)
			if err != nil {
				return err
			}
		} else {
			placed, err = s.handOut(w, rows, f, n, previous)
			if err != nil {
				return err
			}
		}
		if row.AutoGetMission, row.Links, err = s.statedLinks(n, onward, herokind.Every); err != nil {
			return err
		}
		if at < 0 {
			d.Missions = append(d.Missions, row)
		} else {
			d.Missions[at] = row
		}
	case "number":
		d.Missions[at].Number = n
	}
	for i, r := range previous {
		if err := s.moveOfferTalk(w, r, placed, previous[i+1:]...); err != nil {
			return err
		}
	}
	if placed.Kind == town.OfferMission && placed.Place == "" {
		if err := s.ensureTalk(w, placed); err != nil {
			return err
		}
	}
	if d.Selected >= 0 && d.Selected < len(d.Missions) {
		w.Package = modPackageSpec(d.Missions[d.Selected], w.Package)
	}
	_, err = s.missionDraft(w)
	return err
}

func (s *mapInspectionEdits) redirectHandout(w *editorWorkspaceState, rows, base []town.OfferRow, key town.OfferKey, before town.OfferRow, n int) (town.OfferRow, error) {
	after := before
	after.Topic, after.MissionKey = n, ""
	_, held := keyed(base, key)
	_, err := s.putHandout(w, rows, key, true, held, after, "mission")
	if err == nil {
		err = s.moveOfferTalk(w, before, after)
	}
	if err == nil && after.Place == "" {
		err = s.ensureTalk(w, after)
	}
	return after, err
}

type missionPlaceChoice struct {
	form  addMapForm
	value int
	label string
	// here says the mission stands there now, on some heroes' line.
	here bool
}

func (s *mapInspectionEdits) missionPlaces(n int) ([]missionPlaceChoice, error) {
	w := s.workspace
	l, err := s.addMapLists(w, nil)
	if err != nil {
		return nil, err
	}
	flow, err := s.draftOf(w)
	if err != nil {
		return nil, err
	}
	players := s.linkPlayers(flow)
	var choices []missionPlaceChoice
	for _, a := range l.anchors {
		if a == n {
			continue
		}
		label := s.inspector.word("editor.graph.addmap.after") + " " + s.missionLabel(w.Project, a)
		choices = append(choices, missionPlaceChoice{form: addMapForm{afterMission: true, after: a}, value: a, label: label})
		// A mission whose heroes go different ways has a place on each line.
		links, all := flow.campaign.heroLinks(a), players(a)
		if _, one := links.One(all); one {
			continue
		}
		var lines []int
		for _, k := range herokind.PictureOrder {
			if to := links[k]; all.Holds(k) && !slices.Contains(lines, to) {
				lines = append(lines, to)
			}
		}
		for _, to := range lines {
			var line herokind.Set
			for _, k := range herokind.PictureOrder {
				if all.Holds(k) && links[k] == to {
					line |= herokind.SetOf(k)
				}
			}
			choices = append(choices, missionPlaceChoice{form: addMapForm{afterMission: true, after: a, heroes: line}, value: -len(choices) - 1,
				label: label + ": " + ui.HeroNames(ui.HeroesOf(line), s.inspector.word), here: to == n})
		}
	}
	for _, chapter := range l.towns {
		givers, err := s.addMapGivers(w, chapter)
		if err != nil {
			return nil, err
		}
		for _, g := range givers {
			choices = append(choices, missionPlaceChoice{form: addMapForm{chapter: chapter, table: g.table, npc: g.npc},
				value: -len(choices) - 1, label: fmt.Sprintf(s.inspector.word("editor.graph.town"), chapter) + " / " + g.label})
		}
	}
	return choices, nil
}

func (s *mapInspectionEdits) changePlace(n int, key, value string) (*ui.InspectionDocument, error) {
	edit := missionPlacement{op: key}
	if key == "place" && strings.HasPrefix(value, "row ") {
		_, k, isRow, err := parsePick(value)
		if err != nil || !isRow {
			return nil, wordErr("editor.graph.badtarget")
		}
		edit.place.offer = k
	} else if key == "place" {
		heroes, value, err := cutHeroes(value)
		if err != nil {
			return nil, err
		}
		v, err := strconv.Atoi(value)
		if err != nil {
			return nil, err
		}
		if v == 0 && heroes == herokind.Every {
			// The field's choice 0 is the place the mission has.
			return nil, nil
		}
		l, err := s.missionPlaces(n)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(l, func(p missionPlaceChoice) bool { return p.value == v })
		if i < 0 {
			return nil, wordErr("editor.graph.badtarget")
		}
		edit.place = l[i].form
		if heroes != herokind.Every {
			if !edit.place.afterMission {
				return nil, wordErr("editor.refusal.heroes_take_mission_place")
			}
			edit.place.heroes = heroes
		}
	} else if key == "number" {
		edit.number = value
	}
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		return s.placeMission(w, n, edit)
	})
}

func (d *editorModDocument) removeMissionRow(at int) {
	if d.Selected == at {
		d.Selected, d.Loose = -1, d.Missions[at].Map
	} else if d.Selected > at {
		d.Selected--
	}
	d.Missions = slices.Delete(d.Missions, at, at+1)
}
