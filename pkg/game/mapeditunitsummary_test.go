package game

import (
	"fmt"
	"image"
	"slices"
	"strings"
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

// showUnitFull leaves a unit window in its small mode for the mode the
// profile chose, as a Details click does.
func showUnitFull(t *testing.T, e *ui.MapEditor) {
	t.Helper()
	at := e.Selected()
	if at < 0 || at >= len(e.Document().Records) || e.Document().Records[at].Kind != ui.KindUnit {
		return
	}
	if e.UnitWindowMode() != "summary" {
		return
	}
	c := &editorClicker{t: t}
	r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlViewSwitch})
	c.click(e, r, ok, "Details")
}

// selectUnitFull selects index and leaves a unit window in the mode the
// profile chose.
func selectUnitFull(t *testing.T, e *ui.MapEditor, index int, jump bool) bool {
	t.Helper()
	ok := e.Select(index, jump)
	showUnitFull(t, e)
	return ok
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

// clickControl clicks the centre of r at now.
func clickControl(e *ui.MapEditor, r image.Rectangle, now time.Time) {
	p := image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, now)
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, now)
}

// A unit opens its window in the small summary mode, by a map click and from
// elsewhere alike: the essentials name, class, player, group, level or
// experience, health and position, Details as its one switch and no edit
// button or face.
func TestEditorUnitClickOpensTheSummaryMode(t *testing.T) {
	for _, g := range summaryGames {
		e := g.open(t)
		at := clickUnit(t, e)
		for _, opened := range []string{"clicked", "selected"} {
			if opened == "selected" {
				if !e.Select(at, false) {
					t.Fatalf("%s: selecting unit %d failed", g.name, at)
				}
			}
			if e.Selected() != at || e.UnitWindowMode() != "summary" {
				t.Fatalf("%s %s: selected %d in mode %q, want unit %d in the summary", g.name, opened, e.Selected(), e.UnitWindowMode(), at)
			}
			if b, sw := e.PopupButtons(), e.PopupSwitch(); len(b) != 0 || sw != "Details" {
				t.Errorf("%s %s: the summary's buttons are %q and switch %q, want only Details", g.name, opened, b, sw)
			}
			if _, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlViewSwitch}); !ok {
				t.Errorf("%s %s: the summary shows no Details button", g.name, opened)
			}
			if _, face := e.UnitFace(); face {
				t.Errorf("%s %s: the summary shows the face", g.name, opened)
			}
			fields := e.ObjectFields()
			shown := map[string]bool{}
			present := map[string]bool{}
			for i, f := range fields {
				present[f.Key] = true
				if _, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlField, N: i}); ok {
					shown[f.Key] = true
				}
			}
			for _, key := range []string{"name", "identity", "definition", "owner", "group", "level", "hp", "hpmax"} {
				if present[key] && !shown[key] {
					t.Errorf("%s %s: the summary hides the essential field %s", g.name, opened, key)
				}
			}
			for _, key := range []string{"mana", "facing", "flags", "person", "offer1", "carryadd", "loot", "speaker", "keys"} {
				if shown[key] {
					t.Errorf("%s %s: the summary shows field %s", g.name, opened, key)
				}
			}
			lines := strings.Join(e.PopupLines(), "\n")
			for _, label := range []string{"Name", "Experience", "Position "} {
				if !strings.Contains(lines, label) {
					t.Errorf("%s %s: the summary lacks %q in %q", g.name, opened, label, lines)
				}
			}
		}
	}
}

// Details turns the summary into the unit window on the same unit, in the
// mode the profile chose, with its fields and edit buttons and Compact as
// its way back; Escape then closes it and the map shows no window.
func TestEditorUnitSummaryDetailsOpensTheUnitWindow(t *testing.T) {
	for _, g := range summaryGames {
		e := g.open(t)
		at := clickUnit(t, e)
		now := time.Unix(2, 0)
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlViewSwitch})
		if !ok {
			t.Fatalf("%s: the summary shows no Details button", g.name)
		}
		clickControl(e, r, now)
		if e.Selected() != at || e.UnitWindowMode() != "detailed" {
			t.Fatalf("%s: Details left unit %d in mode %q, want unit %d detailed", g.name, e.Selected(), e.UnitWindowMode(), at)
		}
		if b, sw := e.PopupButtons(), e.PopupSwitch(); len(b) != 4 || sw != fmt.Sprintf("View: %s", "Detailed") || b[3] != "Compact" {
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
		back, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPopupButton, N: 3})
		if !ok {
			t.Fatalf("%s: the full window shows no Compact button", g.name)
		}
		now = now.Add(time.Second)
		clickControl(e, back, now)
		if e.Selected() != at || e.UnitWindowMode() != "summary" {
			t.Fatalf("%s: Compact left unit %d in mode %q, want unit %d summary", g.name, e.Selected(), e.UnitWindowMode(), at)
		}
		if b, sw := e.PopupButtons(), e.PopupSwitch(); len(b) != 0 || sw != "Details" {
			t.Errorf("%s: after Compact buttons %q switch %q", g.name, b, sw)
		}
		now = now.Add(time.Second)
		r, ok = e.FindControl(ui.ControlQuery{Role: ui.ControlViewSwitch})
		clickControl(e, r, now)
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
