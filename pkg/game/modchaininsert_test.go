package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mod"
)

// routeInserted puts missions 11 and 12 between missions 10 and 20 with the
// campaign rows' own route key: 10's row leads to 11, 11 to 12, 12 to 20.
const routeInserted = `[[mission]]
kind = "replace"
key = "m10"
number = 10
map = "maps/10.alm"
AutoGetMission = 11
[[mission]]
kind = "campaign"
key = "m11"
number = 11
map = "maps/11.alm"
AutoGetMission = 12
passage = "brief"
[[mission]]
kind = "campaign"
key = "m12"
number = 12
map = "maps/12.alm"
AutoGetMission = 20
passage = "map"
`

// A mod's campaign rows insert two missions into the chain after mission 10:
// the win of 10 walks 10, 11, 12, 20, and the campaign without the mod walks
// 10, 20 again. The inserted missions declare no chapter, so no reward or
// roster of their own: the town stays the preceding main mission's. With no
// point on the world map each link opens at once, as the installed 20 does,
// unless its row's passage names another start.
func TestModCampaignRowsInsertMissionsIntoTheChain(t *testing.T) {
	stock := routeCampaign(t, routeSections())
	unset := strings.NewReplacer("passage = \"brief\"\n", "", "passage = \"map\"\n", "").Replace(routeInserted)
	for _, c := range []struct {
		src    string
		want   []int
		starts []passageKind
	}{
		{routeInserted, []int{10, 11, 12, 20}, []passageKind{passageBrief, passageBrief, passageNone}},
		{unset, []int{10, 11, 12, 20}, []passageKind{passageNone, passageNone, passageNone}},
		{"", []int{10, 20}, []passageKind{passageNone}},
	} {
		camp, d := routeMod(t, stock, c.src)
		path, stands, _, ok := camp.winRoute(10, 10)
		if !ok || !slices.Equal(path, c.want) || stands != 20 {
			t.Fatalf("mod %t: the win of 10 walks %v standing on %d (ok %t), want %v on 20", c.src != "", path, stands, ok, c.want)
		}
		none := func(int) bool { return false }
		noPoint := func(partyPlace) bool { return false }
		for i, want := range c.starts {
			if p := passageOf(d, camp, none, path[i], path[i+1], noPoint, nil); p.kind != want {
				t.Fatalf("mod %t: the win of %d starts %d as %d, want %d", c.src != "", path[i], path[i+1], p.kind, want)
			}
		}
		for _, n := range []int{11, 12} {
			if _, own := camp.Chapters[n]; own || camp.TownAfter[n] {
				t.Fatalf("inserted mission %d holds a chapter %t or opens a town %t", n, own, camp.TownAfter[n])
			}
		}
	}
}

// The editor's mission tools insert a map into the campaign chain after
// mission 10, which leads to 20, and a second map after the first: a guest
// after 10 stays refused, set of a mission's kind kind campaign places a mission map and
// move of a mission place a draft map, and the saved rows route 10, 11, 12, 20.
func TestEditorToolsInsertMissionsIntoTheChain(t *testing.T) {
	f, e, _, dir := graphEditFixture(t, "")
	tool, must := editorMCP(t, e)
	if msg := toolError(t, tool("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 10, "number": 11})); !strings.Contains(msg, "not by a town") {
		t.Fatalf("a guest after mission 10 is refused with %q", msg)
	}
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "campaign", "after": 10, "number": 11})
	host := filepath.Join(t.TempDir(), "second.alm")
	if err := os.WriteFile(host, synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: "second"}), 0o644); err != nil {
		t.Fatal(err)
	}
	added, _ := commandReport(t, must("add", map[string]any{"at": "mod/missions", "path": host, "kind": "draft"}))["map"].(string)
	must("move", map[string]any{"at": atMission(added), "place": "11"})
	lines := readGraphLines(t, modMissionsRead(t, must))
	for _, edge := range []string{"mission 10 > mission 11 (mod)", "mission 11 > mission 12 (mod)"} {
		if !slices.Contains(lines, edge) {
			t.Fatalf("the graph read shows no %q:\n%s", edge, strings.Join(lines, "\n"))
		}
	}
	_ = e.Key("escape")
	saveMod(t, e)
	d := reopened(t, f, dir)
	for _, want := range []struct {
		rel          string
		number, next int
	}{{"maps/detour.alm", 11, 12}, {added, 12, 20}} {
		row, ok := rowOf(d, want.rel)
		if !ok || row.Kind != mod.MissionCampaign || row.Number != want.number || row.AutoGetMission == nil || *row.AutoGetMission != want.next {
			t.Fatalf("the saved row of %s: %+v", want.rel, row)
		}
	}
	r, err := reg.Parse(testPlayRegistry())
	if err != nil {
		t.Fatal(err)
	}
	c, err := ReadCampaign(r).withModMissions(d)
	if err != nil {
		t.Fatal(err)
	}
	if path, _, _, ok := c.winRoute(10, 10); !ok || !slices.Equal(path, []int{10, 11, 12, 20}) {
		t.Fatalf("the saved mod walks the win of 10 as %v (ok %t)", path, ok)
	}
}
