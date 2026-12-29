package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"
)

// dialogueListEdits hosts one dialogue of many plain lines.
type dialogueListEdits struct {
	*speakerPortraitEdits
	lines int
}

func (d *dialogueListEdits) DialogueNames() []string { return []string{"talk"} }

func (d *dialogueListEdits) ReadDialogue(string) (DialogueData, error) {
	var data DialogueData
	for i := 1; i <= d.lines; i++ {
		n := DialogueNodeData{ID: i, Name: fmt.Sprintf("n%d", i), Text: map[string]string{"en": fmt.Sprintf("line %d", i), "ru": fmt.Sprintf("line %d", i)}}
		if i < d.lines {
			n.Next = i + 1
		}
		data.Nodes = append(data.Nodes, n)
	}
	return data, nil
}

func (d *dialogueListEdits) WriteDialogue(string, DialogueData) (*InspectionDocument, error) {
	return nil, errNoEditHost
}

func (d *dialogueListEdits) WriteDialogueFor(InspectionMessageOwner, string, DialogueData) (*InspectionDocument, error) {
	return nil, errNoEditHost
}

func (d *dialogueListEdits) RemoveDialogue(string) (*InspectionDocument, error) {
	return nil, errNoEditHost
}

func (d *dialogueListEdits) DialogueUsers(string) []DialogueUser         { return nil }
func (d *dialogueListEdits) DialogueIssues(DialogueData) []DialogueIssue { return nil }
func (d *dialogueListEdits) FreeMark(DialogueData) int                   { return -1 }
func (d *dialogueListEdits) DialogueVoices() []string                    { return nil }
func (d *dialogueListEdits) ImportVoice(string) (string, *InspectionDocument, error) {
	return "", nil, errNoEditHost
}

// rowEdgePoints are the points a press on row r must reach it at: its four
// corners, the middle of each edge and its middle, the last pixel of an edge
// included.
func rowEdgePoints(r image.Rectangle) []image.Point {
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	return []image.Point{
		image.Pt(r.Min.X, r.Min.Y), image.Pt(cx, r.Min.Y), image.Pt(r.Max.X-1, r.Min.Y),
		image.Pt(r.Min.X, cy), image.Pt(cx, cy), image.Pt(r.Max.X-1, cy),
		image.Pt(r.Min.X, r.Max.Y-1), image.Pt(cx, r.Max.Y-1), image.Pt(r.Max.X-1, r.Max.Y-1),
	}
}

// A press anywhere on a drawn line row of the Dialog window's list, grip
// included, shows that line, at every scroll position; a press outside the
// rows shows no other line.
//
// The line a row shows is read from the live order, not from the map the
// press itself reads: its place in the list names it, and DialogueListRow is
// asked for the rectangle it is drawn in. Every drawn row is pressed at its
// middle and at its grip side; the first and the last drawn row are pressed
// at all nine points, which decides where a row begins and ends and what lies
// between two.
func TestDialogueListRowTakesAPressAnywhereOnIt(t *testing.T) {
	e, _ := speakerPortraitEditor(t, "en")
	e.doc.Edits = &dialogueListEdits{speakerPortraitEdits: e.doc.Edits.(*speakerPortraitEdits), lines: 40}
	if err := e.openDialogue("talk", false, nil); err != nil {
		t.Fatal(err)
	}
	live := e.liveNumbers()
	if len(live) != 40 {
		t.Fatalf("the window lists %d lines, want 40", len(live))
	}
	tried := 0
	seen := map[int]bool{}
	for _, top := range []int{0, 7, 20, 100} {
		e.objectTop = top
		e.objectSpec()
		first := e.objectTop
		if seen[first] {
			continue
		}
		seen[first] = true
		// The places in the live order the list draws at this scroll
		// position, and the only source of the line a press must show.
		var drawn []int
		for rank := 1; rank <= len(live); rank++ {
			e.objectTop = first
			if _, ok := e.DialogueListRow(rank); ok {
				drawn = append(drawn, rank)
			}
		}
		if len(drawn) < 2 {
			t.Fatalf("top %d: the list draws %d rows", first, len(drawn))
		}
		for i, rank := range drawn {
			e.objectTop = first
			r, ok := e.DialogueListRow(rank)
			if !ok {
				t.Fatalf("top %d: row %d of the live order is gone", first, rank)
			}
			grip := image.Pt(r.Min.X+cardGrip/2, (r.Min.Y+r.Max.Y)/2)
			points := []image.Point{center(r), grip}
			if i == 0 || i == len(drawn)-1 {
				points = rowEdgePoints(r)
			}
			want := live[rank-1]
			for _, p := range points {
				// Another line is on show first, so only the press can show
				// this row's line.
				other := live[rank%len(live)]
				e.obj.sel, e.objectTop = other, first
				s, _, _ := e.objectSpec()
				if part, _ := layoutPopup(s, e.font, e.bodyFont()).hit(p); part == popupRowHelp || part == popupRowButton {
					continue
				}
				e.obj.sel, e.objectTop = other, first
				feedClick(t, e, p)
				tried++
				if !slices.Equal(e.liveNumbers(), live) {
					t.Fatalf("top %d: a press at %v on the row of line %d moved a card", first, p, want)
				}
				if e.obj.sel != want {
					t.Fatalf("top %d: a press at %v on the row of line %d shows line %d", first, p, want, e.obj.sel)
				}
			}
		}
	}
	if tried < 60 {
		t.Fatalf("only %d presses tried", tried)
	}
	e.obj.sel, e.objectTop = live[3], 0
	s, _, _ := e.objectSpec()
	l := layoutPopup(s, e.font, e.bodyFont())
	feedClick(t, e, l.Title.Min.Add(image.Pt(2, 2)))
	if e.obj.sel != live[3] {
		t.Fatalf("a press outside the rows shows line %d", e.obj.sel)
	}
}

// A pick keeps the list where it is scrolled, so the next press lands on the
// row drawn under it.
func TestDialogueListKeepsItsScrollAfterAPick(t *testing.T) {
	e, _ := speakerPortraitEditor(t, "en")
	e.doc.Edits = &dialogueListEdits{speakerPortraitEdits: e.doc.Edits.(*speakerPortraitEdits), lines: 40}
	if err := e.openDialogue("talk", false, nil); err != nil {
		t.Fatal(err)
	}
	live := e.liveNumbers()
	for _, top := range []int{7, 20} {
		e.objectTop = top
		e.objectSpec()
		first := e.objectTop
		if first == 0 {
			t.Fatalf("the list cannot scroll to %d", top)
		}
		for _, pair := range [][2]int{{first + 1, first + 3}, {first + 2, first + 1}} {
			e.objectTop = first
			a, okA := e.DialogueListRow(pair[0] + 1)
			b, okB := e.DialogueListRow(pair[1] + 1)
			if !okA || !okB {
				t.Fatalf("top %d: rows %v are not drawn", first, pair)
			}
			feedClick(t, e, a.Min.Add(a.Size().Div(2)))
			if e.obj.sel != live[pair[0]] || e.objectTop != first {
				t.Fatalf("top %d: a pick showed line %d at scroll %d, want line %d at %d", first, e.obj.sel, e.objectTop, live[pair[0]], first)
			}
			b, _ = e.DialogueListRow(pair[1] + 1)
			feedClick(t, e, b.Min.Add(b.Size().Div(2)))
			if e.obj.sel != live[pair[1]] || e.objectTop != first {
				t.Fatalf("top %d: the next press showed line %d at scroll %d, want line %d at %d", first, e.obj.sel, e.objectTop, live[pair[1]], first)
			}
		}
	}
}
