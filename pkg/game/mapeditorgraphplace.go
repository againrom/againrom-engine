package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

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
			return fmt.Errorf(x.word("editor.graph.err.campaign"), old)
		}
		row = d.Missions[at]
	} else {
		list, err := s.addMapLists(s.workspace, nil)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(list.maps, func(e mod.MapEntry) bool { return e.Path == f.path })
		if i < 0 {
			return errors.New(x.word("editor.graph.addmap.nomaps"))
		}
		row = mod.MakeCampaign(w.Package.ID, mod.MissionData{Missions: d.Missions}, list.maps[i], 0, x.pageLanguage())
		if f.one {
			row.MainParty = false
			row.Party = []mod.GuestMember{{Hero: f.member == "", Character: f.member}}
		}
	}
	var parents []int
	for n, to := range c.Auto {
		if old != 0 && to == old {
			parents = append(parents, n)
		}
	}
	slices.Sort(parents)
	next := c.Auto[old]
	from, until := f.chapter, 0
	var target town.OfferRow
	if f.offer.Table != "" {
		var ok bool
		target, ok = keyed(rows, f.offer)
		if !ok || target.Kind != town.OfferMission || target.Topic == old {
			return errors.New(x.word("editor.graph.badtarget"))
		}
		from, until = target.Chapter(), target.Topic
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
		until = next
		for _, m := range d.Missions {
			if m.After == old && (until == 0 || until > m.Number) {
				until = m.Number
			}
		}
	} else if op == "place" && f.afterMission {
		from, until = f.after, c.Auto[f.after]
		reached, err := s.linkReached(s.workspace)
		if err != nil {
			return err
		}
		if !reached[from] || !s.campaignAnchor(w, from) || from == old {
			return errors.New(x.word("editor.graph.badtarget"))
		}
		if old != 0 {
			if until == old {
				until = next
			}
			for child, steps := next, 0; child > 0 && s.addedRow(w, child) >= 0 && steps < len(d.Missions); steps++ {
				if child == from {
					return errors.New(x.word("editor.graph.chainfull"))
				}
				child = c.Auto[child]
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
			link := next
			if link == x.installFlow().campaign.Auto[p] {
				d.Missions[i].AutoGetMission = nil
			} else {
				if link == 0 {
					link = -1
				}
				d.Missions[i].AutoGetMission = &link
			}
		}
	}
	var previous []town.OfferRow
	if old != 0 && op != "number" {
		for _, o := range slices.Clone(d.Towns) {
			if o.Off || o.Row.Kind != town.OfferMission || o.Row.Topic != old {
				continue
			}
			if next != 0 {
				if _, err := s.redirectHandout(w, rows, base, o.Key(), o.Row, next); err != nil {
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
			return errors.New(x.word("editor.graph.chainfull"))
		}
	}
	if old != 0 && n != old {
		if err := s.missionReferences(w, old, n); err != nil {
			return err
		}
	}
	var placed town.OfferRow
	switch op {
	case "remove":
		d.removeMissionRow(at)
	case "place":
		row.Kind, row.After, row.Number, row.AutoGetMission = mod.MissionCampaign, 0, n, nil
		if f.afterMission {
			i, err := s.campaignRow(w, from)
			if err != nil {
				return err
			}
			d.Missions[i].AutoGetMission = &n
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
		if until != 0 {
			row.AutoGetMission = &until
		}
		if at < 0 {
			d.Missions = append(d.Missions, row)
		} else {
			d.Missions[at] = row
		}
	case "number":
		d.Missions[at].Number = n
	}
	for _, r := range previous {
		if err := s.moveOfferTalk(w, r, placed); err != nil {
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
	after.Topic = n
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
}

func (s *mapInspectionEdits) missionPlaces(n int) ([]missionPlaceChoice, error) {
	w := s.workspace
	l, err := s.addMapLists(w, nil)
	if err != nil {
		return nil, err
	}
	var choices []missionPlaceChoice
	for _, a := range l.anchors {
		if a != n {
			choices = append(choices, missionPlaceChoice{addMapForm{afterMission: true, after: a}, a,
				s.inspector.word("editor.graph.addmap.after") + " " + s.missionLabel(w.Project, a)})
		}
	}
	for _, chapter := range l.towns {
		givers, err := s.addMapGivers(w, chapter)
		if err != nil {
			return nil, err
		}
		for _, g := range givers {
			choices = append(choices, missionPlaceChoice{addMapForm{chapter: chapter, table: g.table, npc: g.npc},
				-len(choices) - 1, fmt.Sprintf(s.inspector.word("editor.graph.town"), chapter) + " / " + g.label})
		}
	}
	return choices, nil
}

func (s *mapInspectionEdits) changePlace(n int, key, value string) (*ui.InspectionDocument, error) {
	edit := missionPlacement{op: key}
	if key == "place" && strings.HasPrefix(value, "row ") {
		_, k, isRow, err := parsePick(value)
		if err != nil || !isRow {
			return nil, errors.New(s.inspector.word("editor.graph.badtarget"))
		}
		edit.place.offer = k
	} else if key == "place" {
		v, err := strconv.Atoi(value)
		if err != nil {
			return nil, err
		}
		l, err := s.missionPlaces(n)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(l, func(p missionPlaceChoice) bool { return p.value == v })
		if i < 0 {
			return nil, errors.New(s.inspector.word("editor.graph.badtarget"))
		}
		edit.place = l[i].form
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
