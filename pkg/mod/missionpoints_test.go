package mod

import (
	"slices"
	"strings"
	"testing"
)

// The last mod in load order gives a mission's world-map point, by a table or
// by the row that stands, without load-after. Each point it takes over is
// listed, no row appears for a table, and a file of tables alone changes no
// state of the game.
func TestTheLastModInLoadOrderMovesAMission(t *testing.T) {
	files := map[string]string{
		"rows": "[[mission]]\nkind = \"campaign\"\nkey = \"far\"\nnumber = 30\nmap-point = { point = [100, 100], rect = [90, 90, 20, 20] }\n" +
			"[[mission-point]]\nnumber = 20\nmap-point = { point = [300, 210], rect = [290, 200, 20, 20] }\n",
		"points": "[[mission-point]]\nnumber = 20\nmap-point = { point = [50, 60], rect = [40, 50, 20, 20] }\n" +
			"[[mission-point]]\nnumber = 30\nmap-point = { point = [70, 80], rect = [60, 70, 20, 20] }\n",
	}
	want := map[string]map[int][]int{"rows": {20: {300, 210}, 30: {100, 100}}, "points": {20: {50, 60}, 30: {70, 80}}}
	for _, order := range [][]string{{"rows", "points"}, {"points", "rows"}} {
		var d Data
		for _, id := range order {
			r := DataReader{Mod: id, Lang: "en", Text: missionText}
			if err := readMissions(r, &d, MissionsFile, []byte(files[id])); err != nil {
				t.Fatal(err)
			}
		}
		for _, k := range DataKinds() {
			if k.Name == "missions" && (k.ChangesState(d, "points") || !k.ChangesState(d, "rows")) {
				t.Errorf("the tables alone change the state: %v; the rows do: %v", k.ChangesState(d, "points"), k.ChangesState(d, "rows"))
			}
		}
		merged, overrides, err := MergeMissions(d.Missions)
		if err != nil || len(merged.Missions) != 1 || len(overrides) != 2 {
			t.Fatalf("%v: %d missions, overrides %v: %v", order, len(merged.Missions), overrides, err)
		}
		for _, o := range overrides {
			if o.Field != "map-point" || o.Earlier != order[0] || o.Later.Mod != order[1] || !strings.Contains(o.String(), "map-point") {
				t.Errorf("%v: override %+v", order, o)
			}
		}
		for n, at := range want[order[1]] {
			if got, by, ok := merged.PointOf(n); !ok || by != order[1] || !slices.Equal(got.Point, at) {
				t.Errorf("%v: mission %d stands at %v by %q, want %v", order, n, got.Point, by, at)
			}
		}
	}
}
