package game

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// The settings of a map of the mod answer when the game plays it: after a
// mission, instead of one, or not at all, each as one step of Undo and none
// opening the map; a second mission stands on the same map, and the button
// opens the map. A map named by a mission's number keeps replacing it.
func TestAMapsSettingsAnswerWhenItIsPlayed(t *testing.T) {
	const named, first = "maps/30.alm", "[[mission]]\nkey = \"first\"\nnumber = 25\nmap = \"maps/first.alm\"\nafter = 20\n"
	_, e, s, _ := graphEditFixtureRows(t, "", first)
	file := "maps/detour.alm"
	field := func(key string) (ui.InspectionField, bool) {
		t.Helper()
		fields := s.WorkspaceFields("package")
		i := slices.IndexFunc(fields, func(f ui.InspectionField) bool { return f.Key == key })
		if i < 0 {
			return ui.InspectionField{}, false
		}
		return fields[i], true
	}
	set := func(key, value string) {
		t.Helper()
		_, err := s.SetWorkspaceField("package", key, value)
		var ask *ui.WorkspaceConfirmation
		if errors.As(err, &ask) {
			_, err = s.SetWorkspaceField("package", ask.Action, "confirmed")
		}
		if err != nil {
			t.Fatalf("%s %q: %v", key, value, err)
		}
	}
	rows := func() []int { return missionRowsOfMap(s.project0().Missions, file) }
	answers := func(want int64, held int) {
		t.Helper()
		if play, ok := field(ui.ModMapPlayKey); !ok || play.Value != want || len(play.Choices) != 3 || len(rows()) != held {
			t.Fatalf("the page answers %+v with %d missions on the map, want %d and %d", play, len(rows()), want, held)
		}
	}
	shown := func() ui.ModThing {
		t.Helper()
		things := s.ModContents()[ui.ModMissionsPage]
		i := slices.IndexFunc(things, func(t ui.ModThing) bool { return t.Shown })
		if i < 0 {
			t.Fatalf("no map of the list is shown: %+v", things)
		}
		return things[i]
	}

	s.ShowModThing(ui.ModMissionsPage, file)
	if got := shown(); got.Key != file || got.Label != "detour.alm, no mission" {
		t.Fatalf("the list shows %+v", got)
	}
	answers(ui.ModMapNotPlayed, 0)
	set(ui.ModMapPlayKey, "1")
	answers(1, 1)
	if m := s.project0().Missions[rows()[0]]; m.Kind != mod.MissionGuest || m.After == 0 {
		t.Fatalf("the map is played by %+v", m)
	}
	steps := len(s.undoWorkspace)
	set(ui.ModMapPlayKey, "2")
	answers(2, 1)
	if m := s.project0().Missions[rows()[0]]; m.Kind != mod.MissionReplace || !slices.Contains([]int{10, 20, 30}, m.Number) {
		t.Fatalf("the map stands in for %+v", m)
	}
	if got := len(s.undoWorkspace); got != steps+1 {
		t.Fatalf("one answer took %d steps", got-steps)
	}
	set(ui.ModMapPlayKey, "1")
	answers(1, 1)
	if m := s.project0().Missions[rows()[0]]; m.Kind != mod.MissionGuest || m.After == 0 || m.After == m.Number || m.Number == 10 || m.Number == 20 || m.Number == 30 {
		t.Fatalf("the replacing map is played after a mission by %+v", m)
	}
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	answers(2, 1)
	if err := e.Key("undo"); err != nil {
		t.Fatal(err)
	}
	answers(1, 1)

	set(mapAnotherKey, "")
	answers(1, 2)
	list, ok := field(ui.ModMapMissionsKey)
	if !ok || len(list.Choices) != 2 || int(list.Value) != rows()[1]+1 {
		t.Fatalf("the missions of the map are %+v", list)
	}
	set(ui.ModMapMissionsKey, strconv.Itoa(rows()[0]+1))
	if now, _ := field(ui.ModMapMissionsKey); int(now.Value) != rows()[0]+1 {
		t.Fatalf("the chosen mission is %+v", now)
	}
	set(ui.ModMapPlayKey, "0")
	answers(1, 1) // the other mission still plays the map
	set(ui.ModMapPlayKey, "0")
	answers(ui.ModMapNotPlayed, 0)

	if s.ownMap() != "maps/first.alm" || shown().Key != file {
		t.Fatal("showing a map's settings opened it")
	}
	if !e.FocusModField(ui.ModMapOpenKey) {
		t.Fatal("the page has no button that opens the map")
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	if got := e.Document().Edits.(*mapInspectionEdits).ownMap(); got != file {
		t.Fatalf("the button opened %q", got)
	}

	// The open map keeps a mission of its own when one of two goes, the page
	// keeps to a mission whose key changes, and a mission switched off is shown.
	s = e.Document().Edits.(*mapInspectionEdits)
	refuses := func(key, value string) {
		t.Helper()
		if _, err := s.SetWorkspaceField("package", key, value); err == nil {
			t.Fatalf("%s %q was taken", key, value)
		}
	}
	s.ShowModThing(ui.ModMissionsPage, file)
	refuses("gold", "5") // no mission plays the shown map
	set(ui.ModMapPlayKey, "1")
	set(mapAnotherKey, "")
	set("key", "second")
	if now, _ := field("key"); now.TextValue != "second" {
		t.Fatalf("the page went on to %+v", now)
	}
	set(ui.ModMapMissionsKey, strconv.Itoa(rows()[0]+1))
	set(ui.ModMapPlayKey, "0")
	answers(1, 1)
	if m := s.project0().chosen(); m == nil || m.Key != "second" {
		t.Fatalf("the open map is played by %+v", m)
	}
	d := s.project0()
	d.Missions = append(d.Missions, mod.Mission{Mod: "ambush", File: mod.MissionsFile, Kind: mod.MissionGuest, Number: 30, Off: true})
	s.workspaceImage = workspaceBytes(s.workspace)
	s.ShowModThing(ui.ModMissionsPage, "off:30")
	if got := shown(); got.Key != "off:30" {
		t.Fatalf("the list shows %+v", got)
	}
	set("remove", "confirmed")
	if slices.ContainsFunc(s.project0().Missions, func(m mod.Mission) bool { return m.Off }) {
		t.Fatal("the mission switched off stays")
	}

	// A map whose file's name is a mission's number.
	var dir string
	_, e, s, dir = graphEditFixtureRows(t, "", first)
	raw, err := os.ReadFile(filepath.Join(dir, "maps", "first.alm"))
	if err != nil {
		t.Fatal(err)
	}
	dir = writeEditorMod(t, t.TempDir(), first)
	for _, name := range []string{"maps/first.alm", named} {
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(name)), raw)
	}
	x := s.inspector
	x.archives.Containers.Overlay("scenario/30.alm", func() ([]byte, error) { return raw, nil })
	x.missionHeld = nil
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(filepath.Join(dir, "maps", "first.alm")); err != nil {
		t.Fatal(err)
	}
	s, file = e.Document().Edits.(*mapInspectionEdits), named
	s.ShowModThing(ui.ModMissionsPage, named)
	steps = len(s.undoWorkspace)
	set(mapAnotherKey, "")
	held := rows()
	if len(held) != 2 || len(s.undoWorkspace) != steps+1 {
		t.Fatalf("one more mission left %+v", s.project0().Missions)
	}
	if m := s.project0().Missions[held[0]]; m.ByFileName() || m.Kind != mod.MissionReplace || m.Number != 30 {
		t.Fatalf("mission 30 is replaced by %+v", m)
	}
	set(ui.ModMapPlayKey, "0") // the other mission holds the map's place
	answers(2, 1)
	refuses(ui.ModMapPlayKey, "0")
	refuses(ui.ModMapPlayKey, "confirmed")
	set("remove", "confirmed")
	answers(2, 0)
	if by, _ := field("playsay"); !strings.Contains(by.TextValue, x.word("editor.mod.play.byname")) {
		t.Fatalf("the page says %+v", by)
	}
	if got := shown(); !strings.HasPrefix(got.Label, "30") {
		t.Fatalf("the list shows %+v", got)
	}
	refuses(ui.ModMapPlayKey, "0")
	set(ui.ModMapPlayKey, "1")
	answers(1, 1)
}
