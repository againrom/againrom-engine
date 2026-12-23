package game

import (
	"fmt"
	"slices"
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

// graphNodeLabel is the name a graph node goes by in a mission's link fields.
func (s *mapInspectionEdits) graphNodeLabel(node ui.CampaignGraphNode) string {
	x, w := s.inspector, s.workspace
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

// successorField is the Follows at once choice of campaign mission n, whose
// row holds auto: the campaign's own route (0), no arrow (-1) or one of the
// missions the graph shows. The Graph page and the Missions page both show
// the field this one way.
func (s *mapInspectionEdits) successorField(page ui.CampaignGraphPage, n int, auto *int) ui.InspectionField {
	x := s.inspector
	var outgoing []string
	if at := slices.IndexFunc(page.Nodes, func(v ui.CampaignGraphNode) bool { return v.Kind == ui.GraphMission && v.Number == n }); at >= 0 {
		for _, edge := range page.Routes {
			if edge.From == at {
				outgoing = append(outgoing, s.graphNodeLabel(page.Nodes[edge.To]))
			}
		}
	}
	f := ui.InspectionField{Key: "AutoGetMission", Label: x.word("editor.graph.successor")}
	inherited := x.word("editor.graph.inherit")
	cleared := x.word("editor.graph.unlink")
	current := joinGraphNames(outgoing, x.word("editor.graph.none"))
	if auto == nil {
		inherited = current + " (" + inherited + ")"
	} else if *auto == -1 {
		cleared = current + " (" + cleared + ")"
	}
	f.Choices = []ui.InspectionChoice{x.textChoice(0, inherited), x.textChoice(-1, cleared)}
	if auto != nil {
		f.Value = int64(*auto)
	}
	for _, node := range page.Nodes {
		if node.Kind == ui.GraphMission && node.Number != n && (node.AddedMark || !node.Side) {
			f.Choices = append(f.Choices, x.textChoice(int64(node.Number), s.graphNodeLabel(node)))
		}
	}
	if auto != nil && *auto > 0 && s.workspace.Project != nil && !slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == f.Value }) {
		f.Choices = append(f.Choices, x.textChoice(f.Value, s.missionLabel(s.workspace.Project, *auto)))
	}
	return f
}

func (s *mapInspectionEdits) missionLinkFields(n int, row mod.Mission) []ui.InspectionField {
	x := s.inspector
	page := s.CampaignGraph()
	var incoming []string
	in := ui.InspectionField{Key: ui.GraphIncoming, Label: x.word("editor.graph.incoming"), Value: -1}
	var parent int
	label := s.graphNodeLabel
	at := slices.IndexFunc(page.Nodes, func(v ui.CampaignGraphNode) bool { return v.Kind == ui.GraphMission && v.Number == n })
	for _, edge := range page.Routes {
		if at == edge.To {
			p := page.Nodes[edge.From]
			incoming = append(incoming, label(p))
			in.Choices = append(in.Choices, x.textChoice(int64(edge.From), label(p)))
			if p.Kind == ui.GraphMission {
				parent = p.Number
			}
		}
	}
	if len(in.Choices) == 1 {
		in.Value = in.Choices[0].Value
	} else {
		in.Choices = append([]ui.InspectionChoice{x.textChoice(-1, joinGraphNames(incoming, x.word("editor.graph.none")))}, in.Choices...)
	}
	out := []ui.InspectionField{in}
	if row.Kind != mod.MissionCampaign && row.Kind != mod.MissionReplace {
		out = append(out, s.successorField(page, n, row.AutoGetMission))
	}
	w := s.workspace
	if s.addedRow(w, n) < 0 {
		return out
	}
	p := ui.InspectionField{Key: "place", Label: x.word("editor.graph.place")}
	places, err := s.missionPlaces(n)
	if err != nil {
		return append(out, x.pageLine(ui.NoteWarning, "error", "", err.Error()))
	}
	for _, c := range places {
		p.Choices = append(p.Choices, x.textChoice(int64(c.value), c.label))
		if c.here || c.form.afterMission && c.form.after == parent && c.form.heroes == 0 {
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
	return append(out, p, ui.InspectionField{Key: "remove", Label: x.word("editor.graph.remove"), Action: true})
}

func joinGraphNames(names []string, none string) string {
	if len(names) == 0 {
		return none
	}
	return strings.Join(names, ", ")
}
