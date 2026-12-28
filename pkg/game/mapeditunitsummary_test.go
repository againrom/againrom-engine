package game

import (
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

// showUnitFull leaves a unit window in its small mode for the detailed mode, as a Details click does.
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

// selectUnitFull selects index and leaves a unit window in the detailed mode.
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
	if e.Selected() != at || e.UnitWindowMode() != "" {
		t.Fatalf("single click selected %d, window %q", e.Selected(), e.UnitWindowMode())
	}
	clickCell(e, cell)
	return at
}

// clickControl clicks the centre of r at now.
func clickControl(e *ui.MapEditor, r image.Rectangle, now time.Time) {
	p := image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, now)
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, now)
}

// A unit opens its window in the small summary mode, by a double click and from
// elsewhere alike: the essentials name, class, player, group, level or
// experience, health and position, Details as its one switch and Apply. No face.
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
			if b, sw := e.PopupButtons(), e.PopupSwitch(); len(b) != 1 || b[0] != "Apply" || sw != "Details" {
				t.Errorf("%s %s: the summary's buttons are %q and switch %q, want Apply and Details", g.name, opened, b, sw)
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
// detailed mode, with its fields and edit buttons and Compact as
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
		if b, sw := e.PopupButtons(), e.PopupSwitch(); len(b) != 3 || sw != "Compact" {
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
		back, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlViewSwitch})
		if !ok {
			t.Fatalf("%s: the full window shows no Compact button", g.name)
		}
		now = now.Add(time.Second)
		clickControl(e, back, now)
		if e.Selected() != at || e.UnitWindowMode() != "summary" {
			t.Fatalf("%s: Compact left unit %d in mode %q, want unit %d summary", g.name, e.Selected(), e.UnitWindowMode(), at)
		}
		if b, sw := e.PopupButtons(), e.PopupSwitch(); len(b) != 1 || b[0] != "Apply" || sw != "Details" {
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

func pressUnitCell(e *ui.MapEditor, cell image.Point, right, ctrl, shift bool) {
	clearCells(e, cell)
	p := e.CellPoint(cell)
	now := time.Unix(2, 0)
	in := ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: !right, SecondaryDown: right, Ctrl: ctrl, Shift: shift}
	e.Pointer(in, now)
	in.PrimaryDown, in.SecondaryDown = false, false
	e.Pointer(in, now)
}

func TestUnitTurnAndRightClick(t *testing.T) {
	t.Run("map selection", func(t *testing.T) {
		_, e := openAuthoring(t)
		e.SetCardFont(viewsCardFont())
		e.SetWords(words.For(""))
		e.Layout(1920, 1080)
		a, b := image.Pt(3, 4), image.Pt(7, 8)
		e.ShowCell(a)
		check := func(index int, cell image.Point, mode string) {
			t.Helper()
			at := recordIndex(t, e, "Unit", index)
			if e.Selected() != at || e.Document().Records[at].Cell != cell || e.UnitWindowMode() != mode {
				t.Fatalf("selected %d, cell %v, window %q, want %d at %v in %q: %s", e.Selected(), e.Document().Records[at].Cell, e.UnitWindowMode(), at, cell, mode, e.Message())
			}
		}

		pressUnitCell(e, a, false, false, true)
		check(0, a, "")
		pressUnitCell(e, b, false, false, true)
		if len(e.SelectedRecords()) != 2 {
			t.Fatalf("Shift selection %v", e.SelectedRecords())
		}
		pressUnitCell(e, b, false, false, true)
		check(0, a, "")
		dragCell(e, b.Sub(image.Pt(2, 2)), b.Add(image.Pt(2, 2)))
		check(1, b, "")

		to := image.Pt(10, 10)
		dragCell(e, a, to)
		check(0, to, "")
		pressUnitCell(e, to, true, false, false)
		check(0, to, "summary")
		pressUnitCell(e, to, false, false, false)
		check(0, to, "summary")
		showUnitFull(t, e)
		checkGroup := func(cell image.Point, want int64) {
			t.Helper()
			check(0, cell, "detailed")
			if f, ok := fieldOfKey(e.Document().Edits.Fields(ui.KindUnit, 0), "group"); !ok || f.Value != want {
				t.Fatalf("group %d, want %d: %s", f.Value, want, e.Message())
			}
		}
		c := &editorClicker{t: t}
		draftField(t, e, c, "group", 17)
		pressUnitCell(e, to, false, false, false)
		checkGroup(to, 17)
		draftField(t, e, c, "group", 18)
		back := image.Pt(12, 10)
		dragCell(e, to, back)
		checkGroup(back, 18)
		pressUnitCell(e, b, false, false, false)
		check(1, b, "")
	})

	for _, lang := range []string{"english", "russian"} {
		t.Run("occupied field "+lang, func(t *testing.T) {
			x, host := secondHostWithRows(t)
			x.archives.Base.Profile.Language = lang
			doc, err := host.SetField(ui.KindUnit, 0, "field20", 256)
			if err != nil {
				t.Fatal(err)
			}
			e := summaryEditor(t, doc, "second.alm")
			e.SetWords(words.For(x.pageLanguage()))
			cell := recordByKind(t, doc, ui.KindUnit, 0).Cell
			e.ShowCell(cell)
			pressUnitCell(e, cell, false, true, false)
			if !strings.Contains(e.Message(), x.word("editor.unit.facing.conflict")) {
				t.Fatalf("turn refusal %q", e.Message())
			}
		})
	}

	for _, game := range summaryGames {
		t.Run(game.name, func(t *testing.T) {
			e := game.open(t)
			at := slices.IndexFunc(e.Document().Records, func(r ui.InspectionRecord) bool { return r.Kind == ui.KindUnit })
			if at < 0 {
				t.Fatal("missing unit")
			}
			r := e.Document().Records[at]
			e.ShowCell(r.Cell)
			check := func(want int64) {
				t.Helper()
				f, ok := fieldOfKey(e.Document().Edits.Fields(r.Kind, r.Index), "facing")
				if !ok || f.Value != want || e.UnitWindowMode() != "" {
					t.Fatalf("facing %d, want %d, window %q, %s", f.Value, want, e.UnitWindowMode(), e.Message())
				}
			}
			check(0)
			pressUnitCell(e, r.Cell, true, true, false)
			check(8)
			pressUnitCell(e, r.Cell, false, true, false)
			check(1)
			if err := e.Key("undo"); err != nil {
				t.Fatal(err)
			}
			check(8)
			pressUnitCell(e, r.Cell, true, false, false)
			if e.Selected() != at || e.UnitWindowMode() != "summary" {
				t.Fatalf("right click selected %d, window %q", e.Selected(), e.UnitWindowMode())
			}
			typeField(t, e, &editorClicker{t: t}, "group", 17)
			if f, ok := fieldOfKey(e.Document().Edits.Fields(r.Kind, r.Index), "group"); !ok || f.Value != 17 {
				t.Fatal("Apply in the summary did not write the group")
			}
		})
	}
}

func TestUnitSelectionTurnsInOneUndo(t *testing.T) {
	_, e := openAuthoring(t)
	a, b := image.Pt(3, 4), image.Pt(7, 8)
	e.ShowCell(a)
	pressUnitCell(e, a, false, true, false)
	clickCell(e, a)
	pressUnitCell(e, b, false, false, true)
	if len(e.SelectedRecords()) != 2 {
		t.Fatalf("selection %v", e.SelectedRecords())
	}
	check := func(x, y uint8) {
		t.Helper()
		units := authoredUnits(t, e)
		if units[0].Tail.Facing != x || units[1].Tail.Facing != y {
			t.Fatalf("facings %d %d, want %d %d, %s", units[0].Tail.Facing, units[1].Tail.Facing, x, y, e.Message())
		}
	}
	check(1, 0)
	pressUnitCell(e, b, false, true, false)
	check(2, 1)
	if len(e.SelectedRecords()) != 2 {
		t.Fatalf("lost selection %v", e.SelectedRecords())
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	check(1, 0)
}
