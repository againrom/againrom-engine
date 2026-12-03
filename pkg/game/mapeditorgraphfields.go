package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) graphOffers() []ui.InspectionField {
	x := s.inspector
	if s.campaignLocked() != nil {
		return nil
	}
	var out []ui.InspectionField
	d := x.mod.description().WithMissions(s.workspace.Project.Missions)
	_, _, _ = d.ListedWithOffers(x.missionAnswer(), func(m mod.Mission, _ string) {
		out = append(out, ui.InspectionField{Key: ui.GraphOfferPrefix + m.Map,
			Label: fmt.Sprintf(x.word("editor.graph.fileoffer"), m.Map), Action: true})
	})
	return out
}

func (s *mapInspectionEdits) missionLinkFields(n int, row mod.Mission) []ui.InspectionField {
	x, w := s.inspector, s.workspace
	page := s.CampaignGraph()
	var incoming, outgoing []string
	in := ui.InspectionField{Key: ui.GraphIncoming, Label: x.word("editor.graph.incoming"), Value: -1}
	var parent int
	label := func(node ui.CampaignGraphNode) string {
		switch node.Kind {
		case ui.GraphMission:
			return s.missionLabel(w.Project, node.Number)
		case ui.GraphTown:
			return fmt.Sprintf(x.word("editor.graph.town"), node.Number)
		case ui.GraphHandout:
			switch node.Place {
			case ui.GraphShop:
				return x.word("editor.graph.shop")
			case ui.GraphSchool:
				return x.word("editor.graph.school")
			}
			return fmt.Sprintf(x.word("editor.graph.inn"), node.Number)
		}
		return x.word("editor.graph.start")
	}
	at := slices.IndexFunc(page.Nodes, func(v ui.CampaignGraphNode) bool { return v.Kind == ui.GraphMission && v.Number == n })
	for _, edge := range page.Routes {
		switch at {
		case edge.To:
			p := page.Nodes[edge.From]
			incoming = append(incoming, label(p))
			in.Choices = append(in.Choices, x.textChoice(int64(edge.From), label(p)))
			if p.Kind == ui.GraphMission {
				parent = p.Number
			}
		case edge.From:
			outgoing = append(outgoing, label(page.Nodes[edge.To]))
		}
	}
	if len(in.Choices) == 1 {
		in.Value = in.Choices[0].Value
	} else {
		in.Choices = append([]ui.InspectionChoice{x.textChoice(-1, joinGraphNames(incoming, x.word("editor.graph.none")))}, in.Choices...)
	}
	out := []ui.InspectionField{in}
	f := ui.InspectionField{Key: "AutoGetMission", Label: x.word("editor.graph.successor")}
	inherited := x.word("editor.graph.inherit")
	cleared := x.word("editor.graph.unlink")
	current := joinGraphNames(outgoing, x.word("editor.graph.none"))
	if row.AutoGetMission == nil {
		inherited = current + " (" + inherited + ")"
	} else if *row.AutoGetMission == -1 {
		cleared = current + " (" + cleared + ")"
	}
	f.Choices = []ui.InspectionChoice{x.textChoice(0, inherited), x.textChoice(-1, cleared)}
	if row.AutoGetMission != nil {
		f.Value = int64(*row.AutoGetMission)
	}
	for _, node := range page.Nodes {
		if node.Kind == ui.GraphMission && node.Number != n && (node.AddedMark || !node.Side) {
			f.Choices = append(f.Choices, x.textChoice(int64(node.Number), label(node)))
		}
	}
	out = append(out, f)
	if s.addedRow(w, n) < 0 {
		return out
	}
	p := ui.InspectionField{Key: "place", Label: x.word("editor.graph.place")}
	places, err := s.missionPlaces(n)
	if err != nil {
		return append(out, x.pageLine("error", "", err.Error()))
	}
	for _, c := range places {
		p.Choices = append(p.Choices, x.textChoice(int64(c.value), c.label))
		if c.form.afterMission && c.form.after == parent {
			p.Value = int64(c.value)
		}
		if parent == 0 && !c.form.afterMission && slices.ContainsFunc(w.Project.Towns, func(o mod.OfferRecord) bool {
			return !o.Off && o.Row.Kind == town.OfferMission && o.Row.Topic == n && o.Row.Chapter() == c.form.chapter && o.Table == c.form.table && o.Row.NPC == c.form.npc
		}) {
			p.Value = int64(c.value)
		}
	}
	if p.Value == 0 {
		p.Choices = append([]ui.InspectionChoice{x.textChoice(0, joinGraphNames(incoming, x.word("editor.graph.none")))}, p.Choices...)
	}
	return append(out, p, workspaceText("number", x.word("editor.mod.number"), strconv.Itoa(n)),
		ui.InspectionField{Key: "remove", Label: x.word("editor.graph.remove"), Action: true})
}

func joinGraphNames(names []string, none string) string {
	if len(names) == 0 {
		return none
	}
	return strings.Join(names, ", ")
}
