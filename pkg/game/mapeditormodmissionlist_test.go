package game

import (
	"fmt"
	"path/filepath"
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
