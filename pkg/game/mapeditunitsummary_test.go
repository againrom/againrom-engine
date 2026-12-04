package game

import (
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// summaryGame is a synthetic map of one game open in the editor and whether
// its first unit has a face the unit window draws.
type summaryGame struct {
	name string
	open func(t *testing.T) *ui.MapEditor
	face bool
}

// summaryGames are a first-game and a second-game synthetic map. The first
// game's unit is a person with a figure; the second game's fixture gives its
// units none.
var summaryGames = []summaryGame{
	{name: "first", face: true, open: func(t *testing.T) *ui.MapEditor {
		s, _ := viewsMap(t)
		doc, err := s.project(s.model)
		if err != nil {
			t.Fatal(err)
		}
		return summaryEditor(t, doc, "views.alm")
	}},
	{name: "second", open: func(t *testing.T) *ui.MapEditor {
		_, host := secondHostWithRows(t)
		doc, err := host.project(host.model)
		if err != nil {
			t.Fatal(err)
		}
		return summaryEditor(t, doc, "second.alm")
	}},
}

// summaryEditor opens doc at 1920x1080 in English, the profile's view the
// detailed one, no record selected.
func summaryEditor(t *testing.T, doc *ui.InspectionDocument, name string) *ui.MapEditor {
	t.Helper()
	e := ui.NewMapEditor(nil, nil, func(string) (*ui.InspectionDocument, error) { return doc, nil })
	e.SetCardFont(viewsCardFont())
	e.SetWords(words.For(""))
	e.Layout(1920, 1080)
	e.SetPanelProfile([]byte(`{"right":{"minimized":true,"view":"technical","width":520}}`), nil, nil)
	if err := e.Open(name); err != nil {
		t.Fatal(err)
	}
	e.Document().Viewer.SetFlat(true)
	return e
}

// clickUnit clicks the map on the editor's first unit and returns its record.
func clickUnit(t *testing.T, e *ui.MapEditor) int {
	t.Helper()
	at := slices.IndexFunc(e.Document().Records, func(r ui.InspectionRecord) bool { return r.Kind == ui.KindUnit })
	if at < 0 {
		t.Fatal("no unit record")
	}
	cell := e.Document().Records[at].Cell
	e.ShowCell(cell)
	clickCell(e, cell)
	return at
}

// A map click on a placed unit opens the unit window in its summary mode:
// the face the detailed window draws, the window's title and Details as its
// one button; no field, card line or edit button. Opening the unit from
// elsewhere opens the window the profile chose.
func TestEditorUnitClickOpensTheSummaryMode(t *testing.T) {
	for _, g := range summaryGames {
		e := g.open(t)
		at := clickUnit(t, e)
		if e.Selected() != at || e.UnitWindowMode() != "summary" {
			t.Fatalf("%s: the click selected %d in mode %q, want unit %d in the summary", g.name, e.Selected(), e.UnitWindowMode(), at)
		}
		if b, sw := e.PopupButtons(), e.PopupSwitch(); len(b) != 0 || sw != "Details" {
			t.Errorf("%s: the summary's buttons are %q and switch %q, want only Details", g.name, b, sw)
		}
		if _, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlViewSwitch}); !ok {
			t.Errorf("%s: the summary shows no Details button", g.name)
		}
		for i, f := range e.ObjectFields() {
			if _, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: i}); ok {
				t.Errorf("%s: the summary shows field %s", g.name, f.Key)
			}
		}
		for _, line := range e.PopupLines() {
			if line != "" {
				t.Errorf("%s: the summary states %q", g.name, line)
			}
		}
		face, shown := e.UnitFace()
		window, _ := e.PopupRect()
		if shown != g.face || shown && (face.Empty() || !face.In(window)) {
			t.Errorf("%s: the summary's face %v shown %v in window %v, want shown %v", g.name, face, shown, window, g.face)
		}
		e.Select(at, false)
		if _, detailed := e.UnitFace(); e.UnitWindowMode() != "detailed" || detailed != g.face {
			t.Errorf("%s: opened from elsewhere the window is in mode %q, face %v", g.name, e.UnitWindowMode(), detailed)
		}
	}
}

// Details turns the summary into the unit window on the same unit, in the
// mode the profile chose, with its fields and edit buttons; Escape then
// closes it and the map shows no window.
func TestEditorUnitSummaryDetailsOpensTheUnitWindow(t *testing.T) {
	for _, g := range summaryGames {
		e := g.open(t)
		at := clickUnit(t, e)
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlViewSwitch})
		if !ok {
			t.Fatalf("%s: the summary shows no Details button", g.name)
		}
		p := image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, time.Unix(2, 0))
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, time.Unix(2, 0))
		if e.Selected() != at || e.UnitWindowMode() != "detailed" {
			t.Fatalf("%s: Details left unit %d in mode %q, want unit %d detailed", g.name, e.Selected(), e.UnitWindowMode(), at)
		}
		if b, sw := e.PopupButtons(), e.PopupSwitch(); len(b) != 3 || sw != fmt.Sprintf("View: %s", "Detailed") {
			t.Errorf("%s: the unit window's buttons are %q and switch %q", g.name, b, sw)
		}
		fields := 0
		for i := range e.ObjectFields() {
			if _, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: i}); ok {
				fields++
			}
		}
		if fields == 0 {
			t.Errorf("%s: the unit window shows no field", g.name)
		}
		_ = e.Key("escape")
		if mode := e.UnitWindowMode(); mode != "" || e.Selected() != at {
			t.Errorf("%s: after Escape the window shows mode %q, selection %d", g.name, mode, e.Selected())
		}
	}
}

// On the Units tab a map press places a unit and opens no window, in both
// games.
func TestEditorUnitPlacementPressOpensNoWindow(t *testing.T) {
	for _, g := range summaryGames {
		e := g.open(t)
		units := func() int {
			n := 0
			for _, r := range e.Document().Records {
				if r.Kind == ui.KindUnit {
					n++
				}
			}
			return n
		}
		before := units()
		for _, q := range []ui.ControlQuery{{Role: ui.ControlBar, Key: "units"}, {Role: ui.ControlPlaceGridCell, N: 0}} {
			r, ok := e.FindControl(q)
			if !ok {
				t.Fatalf("%s: control %+v is not shown", g.name, q)
			}
			p := image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
			e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, time.Unix(3, 0))
			e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, time.Unix(3, 0))
		}
		cell := image.Pt(11, 11)
		e.ShowCell(cell)
		clickCell(e, cell)
		if units() != before+1 {
			t.Fatalf("%s: the press left %d units, want %d", g.name, units(), before+1)
		}
		if mode, b := e.UnitWindowMode(), e.PopupButtons(); mode != "" || len(b) != 0 {
			t.Errorf("%s: placing opened a window in mode %q with buttons %q", g.name, mode, b)
		}
	}
}
