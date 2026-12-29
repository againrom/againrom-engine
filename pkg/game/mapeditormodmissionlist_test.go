package game

import (
	"fmt"
	"image"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/ui"
)

// sevenMissionMod is a mod of map files named as seven campaign missions, a
// missions file none, in the editor over a campaign that holds all seven.
func sevenMissionMod(t *testing.T, entry string) (*testPlayFixture, *ui.MapEditor, string) {
	t.Helper()
	f, e := graphFixtureIn(t, entry, nil, nil)
	numbers := []int{10, 20, 30, 31, 40, 41, 71}
	var nodes []synth.RegNode
	files := map[string]bool{"10.alm": true, "20.alm": true, "30.alm": true, "31.almx": true, "40.almx": true, "41.almx": true, "71.alm": true}
	for _, n := range numbers {
		nodes = append(nodes, synth.RegNode{Name: fmt.Sprintf("Mission%d", n), Kind: kindDir, Children: []synth.RegNode{{Name: "Payment", Kind: kindInt, Int: 100}}})
		address, _ := MissionMap(n)
		b := synth.ALM(synth.ALMOptions{Width: 8, Height: 8, Name: fmt.Sprintf("map %d", n)})
		f.x.archives.Containers.Overlay(address, func() ([]byte, error) { return b, nil })
	}
	reg := synth.Reg(kindRoot, nodes)
	f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return reg, nil })
	maps := map[string][]byte{}
	for name := range files {
		maps[name] = synth.ALM(synth.ALMOptions{Width: 8, Height: 8, Name: name})
	}
	dir := fileFormMod(t, maps)
	for _, n := range numbers {
		for _, lang := range []string{"en", "ru"} {
			writeFileAll(t, filepath.Join(dir, fmt.Sprintf("%d.text", n), lang, "title.txt"), []byte("Title"))
		}
	}
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	openFirstModMap(t, e)
	return f, e, dir
}

// The list of a mod that replaces seven missions by file name holds all
// seven maps, each with its mission's number and its file, in the
// campaign's order, and a map shown gives the settings of its mission.
func TestModListHoldsEveryMapWithItsMission(t *testing.T) {
	for _, entry := range []string{"english", "russian"} {
		t.Run(entry, func(t *testing.T) {
			f, e, _ := sevenMissionMod(t, entry)
			if f.x.mod == nil || f.x.mod.refusal != "" {
				t.Fatalf("the mod is not open: %+v", f.x.mod)
			}
			s := e.Document().Edits.(*mapInspectionEdits)
			var got []string
			for _, thing := range s.ModContents()[ui.ModMissionsPage] {
				got = append(got, thing.Label)
				s.ShowModThing(ui.ModMissionsPage, thing.Key)
				if row, rel := s.pageMap(s.project0()); row < 0 || s.project0().Missions[row].RowID() != thing.Key || !strings.Contains(thing.Label, "("+rel+")") {
					t.Fatalf("%+v shows mission row %d of map %q", thing, row, rel)
				}
			}
			want := "10 (10.alm)|20 (20.alm)|30 (30.alm)|31 (31.almx)|40 (40.almx)|41 (41.almx)|71 (71.alm)"
			if strings.Join(got, "|") != want {
				t.Fatalf("the list holds %q, want %q", got, want)
			}
		})
	}
}

// A change of one mission's setting stars that mission's map alone, a change
// of a second mission and of a map's cells add their own, and a save leaves
// no star. So does a value set back or undone, though a change above has
// moved the mission's lines.
func TestModListStarsOnlyTheChangedMaps(t *testing.T) {
	f, e := graphFixtureIn(t, "english", nil, nil)
	f.x.table = speakerTable(t)
	f.x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return testPlayRegistry(), nil })
	maps := map[string][]byte{}
	for _, name := range []string{"10.alm", "20.alm", "30.alm", "31.almx"} {
		maps[name] = synth.ALM(synth.ALMOptions{Width: 8, Height: 8, Name: name})
		n, _ := strconv.Atoi(name[:2])
		address, _ := MissionMap(n)
		f.x.archives.Containers.Overlay(address, func() ([]byte, error) { return maps[name], nil })
	}
	if err := workspaceField(e, "package", 0, fileFormMod(t, maps)); err != nil {
		t.Fatal(err)
	}
	openFirstModMap(t, e)
	edits := func() *mapInspectionEdits { return e.Document().Edits.(*mapInspectionEdits) }
	starred := func(want string) {
		t.Helper()
		var got []string
		for _, thing := range edits().ModContents()[ui.ModMissionsPage] {
			if thing.Changed {
				got = append(got, thing.Label[:2])
			}
		}
		if strings.Join(got, " ") != want {
			t.Fatalf("the starred maps are %q, want %q", got, want)
		}
	}
	set := func(place int, key, value string) {
		t.Helper()
		s := edits()
		s.ShowModThing(ui.ModMissionsPage, s.ModContents()[ui.ModMissionsPage][place].Key)
		if _, err := s.SetWorkspaceField("package", key, value); err != nil {
			t.Fatal(err)
		}
	}
	undo := func() {
		t.Helper()
		if err := e.Key("undo"); err != nil {
			t.Fatal(err)
		}
	}
	starred("")
	set(1, "landing", "0")
	starred("20")
	set(2, "landing", "0")
	starred("20 30")
	if _, err := edits().Paint(ui.BrushStroke{Plane: ui.BrushPlaneHeight, Value: 9, Cells: []image.Point{{X: 2, Y: 2}}}); err != nil {
		t.Fatal(err)
	}
	starred("10 20 30")
	if _, err := edits().SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	starred("")
	// The colour of mission 20 adds a line above mission 30's.
	set(1, "route_color", "2")
	set(2, "route_color", "3")
	starred("20 30")
	set(2, "route_color", "0")
	starred("20")
	set(1, "route_color", "0")
	starred("")
	if parts := edits().UnsavedParts(); len(parts) != 0 {
		t.Fatalf("unsaved without a change: %+v", parts)
	}
	set(2, "route_color", "3")
	undo()
	starred("")
	if _, err := edits().SetWorkspaceField("campaign.20", "AutoGetMission", "-1"); err != nil {
		t.Fatal(err)
	}
	starred("20")
	undo()
	starred("")
}
