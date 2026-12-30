package game

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// secondCreature adds to the mod at dir a creature like its first, written by
// hand: key second, name Second, no origin.
func secondCreature(t *testing.T, dir string) (first string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(mod.CreaturesFile))
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	held, err := mod.ParseCreatures("ambush", mod.CreaturesFile, raw)
	if err != nil {
		t.Fatal(err)
	}
	r := held.Creatures[0]
	out := string(raw) + "\n"
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "origin") {
			continue
		}
		line = strings.Replace(line, `key = "`+r.Key+`"`, `key = "second"`, 1)
		out += strings.Replace(line, `name = "`+r.Name+`"`, `name = "Second"`, 1) + "\n"
	}
	if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	return r.Key
}

// A map of no mod is led to the window that adds it to one. On a mod's map
// the mod's creatures stand in the palette's first group, headed by the mod.
// The button leads to the armed one of two on the Creatures page; a figure
// typed there is the mod's and marked. The switch back finds the creature
// armed after a rename, and a click on the map places that very one; the
// other game's creature it came from is offered again.
func TestAModsCreatureStandsFirstAndOpensOnItsPage(t *testing.T) {
	dir, _, _ := otherCreatureMod(t)
	first := secondCreature(t, dir)
	e := installedInspector(t).Editor()
	e.Layout(1280, 800)
	if err := e.Open(newMapSource(32, 32)); err != nil {
		t.Fatal(err)
	}
	if _ = e.Key("package"); e.PromptTitle() != e.Document().Edits.(*mapInspectionEdits).inspector.word("editor.addmod.title") {
		t.Fatalf("W on a map of no mod shows %q", e.PromptTitle())
	}
	_ = e.Key("escape")
	_, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/package", "fields": map[string]any{"folder-open": dir}})
	openFirstModMap(t, e)
	edits := func() *mapInspectionEdits { return e.Document().Edits.(*mapInspectionEdits) }
	if !edits().InMod() {
		t.Fatal("the mod's map is not open")
	}
	home := func(mode string) {
		t.Helper()
		state := commandReport(t, must("state", map[string]any{}))
		if got := state["home"].(map[string]any)["mode"]; got != mode {
			t.Fatalf("the mode is %v, want %s", got, mode)
		}
	}
	press := func(q ui.ControlQuery, what string) {
		t.Helper()
		r, ok := e.FindControl(q)
		pressRect(t, e, r, ok, what)
		e.Layout(1280, 800)
	}
	must("open", map[string]any{"at": "map"})
	home("map")
	zoom := e.Document().Viewer.Camera().Zoom
	if e.Fit(); e.Document().Viewer.Camera().Zoom != zoom {
		t.Fatalf("a map opened from the Mod mode stands at zoom %g, the window fits %g", zoom, e.Document().Viewer.Camera().Zoom)
	}
	press(ui.ControlQuery{Role: ui.ControlBar, Key: "units"}, "Units")
	cells := func() (all []ui.InspectionChoice, own map[int64]ui.OwnPlace) {
		step := edits().NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindUnit}, "identity")
		return slices.DeleteFunc(step.Choices, func(c ui.InspectionChoice) bool { return slices.Contains(step.Shut, c.Value) }), edits().ModOwn("identity")
	}
	toMod := ui.ControlQuery{Role: ui.ControlListButtonKey, Key: "openinmod"}
	open := func(name, key string) {
		t.Helper()
		all, own := cells()
		n := slices.IndexFunc(all, func(c ui.InspectionChoice) bool { _, ok := own[c.Value]; return ok && c.Label == name })
		if n < 0 || len(own) != 2 {
			t.Fatalf("the mod's choices are %v", own)
		}
		cell, _ := e.FindControl(ui.ControlQuery{Role: ui.ControlPlaceGridCell, N: n})
		for i, c := range all {
			if _, mine := own[c.Value]; mine {
				continue
			}
			if r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPlaceGridCell, N: i}); ok && r.Min.Y <= cell.Min.Y {
				t.Fatalf("cell %d at %v stands before the mod's at %v", i, r, cell)
			}
		}
		press(ui.ControlQuery{Role: ui.ControlPlaceGridCell, N: n}, name)
		press(toMod, "Open in the mod")
		home("mod")
		if page := commandReport(t, must("state", map[string]any{}))["mod_page"]; page != "creatures" {
			t.Fatalf("the button leads to page %v", page)
		}
		line := fmt.Sprintf(edits().inspector.word("editor.structures.key.is"), key)
		if !strings.Contains(strings.Join(e.PopupLines(), "\n"), line) {
			t.Fatalf("the page of %s lacks %q:\n%s", name, line, strings.Join(e.PopupLines(), "\n"))
		}
	}
	open("Second", "second")
	must("open", map[string]any{"at": "map"})
	open(otherCreatureName, first)
	held := func(names ...string) []mod.Creature {
		t.Helper()
		rows, err := mod.ParseCreatures("ambush", mod.CreaturesFile, edits().workspace.Project.Files[mod.CreaturesFile])
		var got []string
		for _, r := range rows.Creatures {
			got = append(got, r.Name)
		}
		if err != nil || !slices.Equal(got, names) {
			t.Fatalf("the mod holds %q, want %q (%v)", got, names, err)
		}
		return rows.Creatures
	}
	set := func(key, value string) {
		t.Helper()
		must("set", map[string]any{"at": "mod/" + ui.ModCreaturesScope, "fields": map[string]any{"creature.0." + key: value}})
	}
	set("kind", "forest")
	set("health", "777")
	set("name", "Grey")
	if r := held("Grey", "Second")[0]; r.Stats[4] != 777 || r.Kind != "forest" {
		t.Fatalf("health %d, kind %q", r.Stats[4], r.Kind)
	}
	// The last step is the mod's: the Mod mode takes it back.
	if _ = e.Key("undo"); held(otherCreatureName, "Second") == nil {
		t.Fatal("no creatures")
	}
	set("name", "Grey")
	if things := edits().ModContents()["creatures"]; len(things) != 2 || !things[0].Changed || things[1].Changed {
		t.Fatalf("the list shows %+v", things)
	}
	must("open", map[string]any{"at": "map"})
	home("map")
	e.Layout(1280, 800)
	if _, ok := e.FindControl(toMod); !ok {
		t.Fatal("the creature is no longer armed")
	}
	if all, own := cells(); !slices.ContainsFunc(all, func(c ui.InspectionChoice) bool {
		_, mine := own[c.Value]
		return !mine && c.Label == otherCreatureName
	}) {
		t.Fatal("the palette no longer offers the other game's creature")
	}
	units := func() (out [][3]int) {
		m, err := edits().model.Map()
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range m.Units {
			out = append(out, [3]int{int(u.ClassID), int(u.ClassSubID), int(u.DefID)})
		}
		return out
	}
	was, now := units(), time.Unix(10, 0)
	for y := 150; y < 700 && len(units()) == len(was); y += 40 {
		for x := 100; x < 1200 && len(units()) == len(was); x += 60 {
			if pop, ok := e.PopupRect(); ok && image.Pt(x, y).In(pop) {
				continue
			}
			for _, down := range []bool{false, true, false} {
				now = now.Add(time.Second)
				e.Pointer(ui.Input{CursorX: x, CursorY: y, PrimaryDown: down}, now)
			}
		}
	}
	placed := units()
	if len(placed) != len(was)+1 {
		t.Fatalf("the clicks placed %d units", len(placed)-len(was))
	}
	held("Grey", "Second")
	// The creature otherCreatureMod placed is the same row under its old name.
	if placed[len(placed)-1] != was[len(was)-1] {
		t.Fatalf("the click placed %v, the mod's creature is %v", placed[len(placed)-1], was[len(was)-1])
	}
	// That step is the map's: the Mod mode leaves it alone.
	must("open", map[string]any{"at": "mod"})
	if _ = e.Key("undo"); len(units()) != len(placed) {
		t.Fatal("an undo in the Mod mode changed the unseen map")
	}
}
