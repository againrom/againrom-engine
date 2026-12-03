package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"
)

func TestGraphCarryPlacesMissionOnBoxAndArrow(t *testing.T) {
	for _, target := range []string{"box", "arrow", "ground", "self"} {
		t.Run(target, func(t *testing.T) {
			page := modesGraph()
			page.Mod = true
			page.Nodes = page.Nodes[:3]
			page.Edges = page.Edges[:2]
			page.Nodes = append(page.Nodes, CampaignGraphNode{Kind: GraphMission, Number: 21, AddedMark: true, Column: 2, Row: 1})
			e, calls := graphEditor(t, page)
			e.Layout(1920, 1080)
			e.doc.Edits.(*modesWorkspace).graphFields = append(modesCampaignFields(), InspectionField{Key: "place", Label: "Place", Choices: []InspectionChoice{{Value: 10, Label: "After 10"}}})
			graphEditAction(t, e, "graph.edit")
			s, l := graphLayout(t, e)
			from, end := center(l.CanvasBoxes.rect(3)), center(l.CanvasBoxes.rect(1))
			switch target {
			case "arrow":
				line := s.Canvas.Lines[1].Points
				end = line[0].Add(line[1]).Div(2).Add(l.Canvas.Min.Sub(l.CanvasAt))
			case "ground":
				end = l.Canvas.Min.Add(image.Pt(2, 2))
			case "self":
				end = from.Add(image.Pt(8, 0))
			}
			before := len(calls.lines)
			modesPress(e, from, true)
			modesPress(e, end, true)
			if e.carry == nil || !e.carry.moved {
				t.Fatal("mission was not carried")
			}
			_, _, mark, marked := s.dropAt(l, *e.carry, end)
			modesPress(e, end, false)
			if target == "self" || target == "ground" {
				if e.message == "" || len(calls.lines) != before {
					t.Fatalf("refusal %q, calls %v", e.message, calls.lines[before:])
				}
				return
			}
			if !marked || !end.In(mark) || len(calls.lines) != before+1 || calls.lines[before] != `Workspace campaign.21 place "10"` {
				t.Fatalf("target %v at %v, calls %v", mark, end, calls.lines[before:])
			}
		})
	}
}

func TestGraphLinkRowsFitSelectedMission(t *testing.T) {
	for _, width := range []int{1920, 1280} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			page := modesGraph()
			page.Mod = true
			e, _ := graphEditor(t, page)
			e.Layout(width, width*9/16)
			e.doc.Edits.(*modesWorkspace).graphFields = []InspectionField{
				{Key: GraphIncoming, Label: "Comes from", Value: 1, Choices: []InspectionChoice{{Value: 1, Label: "Mission 10"}}},
				{Key: "AutoGetMission", Label: "Follows at once", Choices: []InspectionChoice{{Label: "Town 30"}}},
				{Key: "place", Label: "Place", Choices: []InspectionChoice{{Label: "After mission 20"}}},
			}
			graphEditAction(t, e, "graph.edit")
			graphEditClick(t, e, 20)
			s, l := graphLayout(t, e)
			seen := map[string]bool{}
			for _, r := range l.Rows {
				row := s.Rows[r.Index]
				if row.Kind == popupChoice && row.Label == "" && row.Value == "" {
					t.Fatal("empty unlabelled drop list")
				}
				if row.Kind == popupChoice && len(row.Buttons) == 0 && r.Control.In(l.Rect) && !r.Control.Empty() {
					seen[row.Label] = true
				}
				for _, b := range row.Buttons {
					if !r.Button.Empty() && r.Button.In(l.Rect) {
						seen[b] = true
					}
				}
			}
			for _, want := range []string{"Comes from", "Follows at once", "Place", e.word("editor.graph.link"), e.word("editor.graph.unlink")} {
				if !seen[want] {
					t.Errorf("control %q outside view: %v", want, seen)
				}
			}
			if !strings.Contains(strings.Join(e.PopupLines(), " "), "Mission 10") {
				t.Fatal("missing predecessor")
			}
		})
	}
}
