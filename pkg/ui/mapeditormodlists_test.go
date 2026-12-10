package ui

import (
	"fmt"
	"image"
	"testing"
	"time"
)

// growHost is a mod host whose Items page holds an add action and n things;
// the action adds one.
type growHost struct {
	everyPageHost
	n *int
}

func (h growHost) WorkspaceFields(scope string) []InspectionField {
	if scope != ModItemsScope {
		return h.everyPageHost.WorkspaceFields(scope)
	}
	out := []InspectionField{{Key: "add", Label: "Add a thing", Meaning: "Adds a thing.", Action: true}}
	for i := range *h.n {
		group := fmt.Sprintf("Thing %d", i+1)
		out = append(out,
			InspectionField{Key: fmt.Sprintf("t%d.name", i), Label: "Name", Text: true, TextValue: group, Group: group},
			InspectionField{Key: fmt.Sprintf("t%d.remove", i), Label: "Remove", Action: true, Group: group})
	}
	return out
}

func (h growHost) SetWorkspaceField(scope, key, value string) (*InspectionDocument, error) {
	if scope == ModItemsScope && key == "add" {
		*h.n++
	}
	doc, err := h.everyPageHost.SetWorkspaceField(scope, key, value)
	if doc != nil {
		doc.Edits = h
	}
	return doc, err
}

// A press on a page's add button makes the new thing the chosen one, scrolls
// the list to its row and focuses its first field; the add button and the
// list's heading stay in place while the list scrolls, and the action stands
// as a plain labelled button.
func TestModAddMakesTheNewThingChosenAndShown(t *testing.T) {
	e, _ := answersEditor(t, "en")
	n := 40
	e.doc.Edits = growHost{everyPageHost{e.doc.Edits.(everyPageHost).modesWorkspace}, &n}
	_ = e.Key("package")
	turnTo(t, e, modPageItems)
	s, _, _ := e.modSpec()
	l := layoutPopup(s, e.font, e.bodyFont())
	adder := -1
	for i, r := range s.Rows {
		if r.Column == 0 && r.Label == "" && len(r.Buttons) == 1 && r.Buttons[0] == "Add a thing" {
			adder = i
		}
	}
	if adder < 0 || l.RowBar.Empty() {
		t.Fatalf("no plain add button row (%d) or no list scroll bar (%v)", adder, l.RowBar)
	}
	for _, rr := range l.Rows {
		if rr.Index == adder && len(rr.Buttons) == 1 {
			modesClick(e, center(rr.Buttons[0]))
		}
	}
	if n != 41 {
		t.Fatalf("the add button did not run: %d things", n)
	}
	if got := e.modChosen[modPageItems]; got != 40 {
		t.Fatalf("the chosen thing is %d, want the new last one 40", got)
	}
	s, _, _ = e.modSpec()
	l = layoutPopup(s, e.font, e.bodyFont())
	shown, stays := false, false
	for _, rr := range l.Rows {
		row := s.Rows[rr.Index]
		if row.Column == 0 && row.Label == "Thing 41" && row.Focus && rr.Rect.In(l.RowsViewport) {
			shown = true
		}
		if rr.Index == adder && rr.Rect.In(l.RowsViewport) {
			stays = true
		}
	}
	if !shown || !stays {
		t.Fatalf("the new row is chosen and in view: %v; the add button stays: %v", shown, stays)
	}
	if f := e.obj.focus; f < 0 || f >= len(e.obj.fields) || e.obj.fields[f].Key != "t40.name" {
		t.Fatalf("focus %d is not the new thing's name field", f)
	}
	// The wheel over the list moves the list alone: the add button stays.
	over := image.Pt(l.RowsViewport.Min.X+40, l.RowsViewport.Max.Y-30)
	e.Pointer(Input{CursorX: over.X, CursorY: over.Y, WheelY: 3}, time.Unix(2, 0))
	s, _, _ = e.modSpec()
	l = layoutPopup(s, e.font, e.bodyFont())
	stays = false
	for _, rr := range l.Rows {
		if rr.Index == adder && rr.Rect.In(l.RowsViewport) {
			stays = true
		}
	}
	if !stays || e.objectTop == 0 {
		t.Fatalf("after the wheel the add button stays %v, list top %d", stays, e.objectTop)
	}
}
