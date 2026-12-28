package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

func TestMissionCheckFollowsTheWaitingHero(t *testing.T) {
	const rows = `[[mission]]
key = "start"
number = 33
map = "maps/start.alm"
after = 30
party = [{ character = "npc22", level = 1 }]
passage = "map"
map-point = { point = [12, 23], rect = [10, 21, 5, 5] }
[[mission]]
key = "fighter"
number = 34
map = "maps/fighter.alm"
after = 33
party = [{ character = "npc22", level = 1 }]
class = "fighter"
%s
[[mission]]
key = "mage"
number = 35
map = "maps/mage.alm"
after = 33
party = [{ character = "npc22", level = 1 }]
class = "mage"
passage = "map"
map-point = { point = [22, 23], rect = [20, 21, 5, 5] }
`
	for _, passage := range []string{`passage = "map"`, `road-from = 10`, `passage = "map"
map-point = { point = [18, 23], rect = [16, 21, 5, 5] }`} {
		missing := !strings.Contains(passage, "map-point")
		for _, k := range herokind.PictureOrder {
			f := passageFront(t, fmt.Sprintf(rows, passage))
			want, label := 34, "Fighter"
			if k.Mage() {
				want, label = 35, "Mage"
			}
			brief := want == 34 && missing
			lines := f.MissionChecks()
			found, root, warnings := false, 0, 0
			for _, line := range lines {
				if line.Level == "warning" && line.Number == 34 && strings.Contains(line.Text, "map-point") && strings.Contains(line.Text, "no road") {
					warnings++
					continue
				}
				if line.Level != "route" {
					t.Fatalf("unexpected finding %v", line)
				}
				if strings.Contains(line.Text, "by number") != (line.Number == 33) {
					t.Fatalf("direct start note on wrong route: %v", line)
				}
				if line.Number == 30 && strings.Contains(line.Text, "All heroes") {
					root++
				}
				if line.Number == 33 && strings.Contains(line.Text, label) {
					found = strings.Contains(line.Text, fmt.Sprintf("mission %d", want)) && strings.Contains(line.Text, "text briefing") == brief
				}
			}
			if !found || root != 1 || warnings > 1 || (warnings == 1) != missing {
				t.Fatalf("%v passage %q: %v", k, passage, lines)
			}
			f.Town.Won(10)
			f.Town.Won(20)
			f.Town.Arrive()
			f.Town.Won(30)
			f.Carried[0].Mage, f.Carried[0].FigureDir = k.Mage(), heroParty(k)[0].FigureDir
			if n, why := f.startGuestMission(30, nil, nil, nil, nil); n != 33 {
				t.Fatalf("after 30 got %d: %s", n, why)
			}
			openMissionFlow(t, f, 33)
			screen := passageScreen(t, f, winPassage(t, f, 33))
			state := screen.worldMapNow()
			if state.passageTo() != want || state.brief != brief {
				t.Fatalf("%v passage %q: passage to %d, brief %t", k, passage, state.passageTo(), state.brief)
			}
			if brief {
				briefOf(t, screen, want)
			}
		}
	}
	f := passageFront(t, `[[mission]]
kind = "campaign"
key = "from"
number = 30
AutoGetMission = 34
[[mission]]
kind = "campaign"
key = "to"
number = 34
map = "maps/target.alm"
AutoGetMission = 35
[[mission]]
kind = "campaign"
key = "later"
number = 35
map = "maps/later.alm"
map-point = { point = [22, 23], rect = [20, 21, 5, 5] }
`)
	var problem, town, onward, last bool
	lines := f.MissionChecks()
	for _, line := range lines {
		switch line.Level {
		case "error":
			if line.Number != 30 || !strings.Contains(line.Text, "data/missions.toml:5") || !strings.Contains(line.Text, "map-point") {
				t.Fatalf("unexpected error: %v", line)
			}
			problem = true
		case "warning":
			t.Fatalf("the gate offers 34, which leads to 35: %v", line)
		case "route":
			switch line.Number {
			case 30:
				town = strings.HasSuffix(line.Text, "-> town")
			case 34:
				onward = strings.Contains(line.Text, "-> mission 35")
			case 35:
				last = true
			}
		}
	}
	if !problem || !town || !onward || !last {
		t.Fatalf("missing broken link or route through the gate: %v", lines)
	}
	f.Table.Mods.Missions = mod.MissionData{Missions: []mod.Mission{
		{Number: 33, After: 30, Class: "fighter"},
		{Number: 34, After: 33, Class: "mage", File: mod.MissionsFile, AfterLine: 12},
	}}
	f.Campaign = resolved(winRouteCampaign(), nil)
	for _, line := range f.MissionChecks() {
		if line.Number == 34 && line.Level == "error" && strings.Contains(line.Text, "data/missions.toml:12") && strings.Contains(line.Text, "class") {
			return
		}
	}
	t.Fatalf("missing incompatible guest link: %v", f.MissionChecks())
}

func TestMissionCheckAtModMissions(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "english")
	_, must := editorMCP(t, e)
	must("set", map[string]any{"at": "mod/missions/maps~1detour.alm", "kind": "guest", "after": 20})
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	check := func(at string, verbose bool) map[string]any {
		t.Helper()
		result := must("check", map[string]any{"at": at, "verbose": verbose})
		var out map[string]any
		if len(result.Content) == 0 || json.Unmarshal([]byte(result.Content[0].Text), &out) != nil {
			t.Fatalf("check %s: %v", at, result)
		}
		return out
	}
	short := check("mod/missions", false)
	all := check("mod/missions", true)
	one := check("mod/missions/detour", true)
	if short["lines"] != nil || short["errors"] != float64(0) || short["warnings"] != float64(0) || short["routes"] != float64(3) || len(all["lines"].([]any)) != 3 {
		t.Fatalf("summary %v, full report %v", short, all)
	}
	lines := one["lines"].([]any)
	if len(lines) != 1 || !strings.Contains(lines[0].(map[string]any)["text"].(string), "town before mission 30") {
		t.Fatalf("guest exit %v", one)
	}
	if !bytes.Equal(before, workspaceBytes(s.workspace)) || steps != len(s.undoWorkspace) {
		t.Fatal("check edited the project")
	}
}

// A mission offered only under a companion or a global condition is walked
// and warned about, not called unreachable; one unconditional offer opens it.
func TestMissionCheckNamesConditionalOffers(t *testing.T) {
	companion := town.OfferCondition{Companion: "npc22", In: town.CompanionMet}
	global := town.OfferCondition{Global: town.OfferGlobal{Mod: "m", ID: 7, Cmp: 4, Value: 9}}
	globals := mod.GlobalData{Globals: []mod.Global{{RowHead: mod.RowHead{Mod: "m"}, ID: 7, Name: "glory"}}}
	row := func(topic int, when ...town.OfferCondition) town.OfferRow {
		r := town.ChapterOffer(1, 30, 22, topic)
		r.When = when
		return r
	}
	src := func(n int) string {
		return fmt.Sprintf(`[[mission]]
kind = "campaign"
key = "gate"
number = %d
`, n)
	}
	for _, tc := range []struct {
		name    string
		src     string
		mission int
		rows    []town.OfferRow
		file    string
		want    bool
	}{
		{"conditional offers", src(30), 30, []town.OfferRow{row(30, companion), row(30, global)}, "data/missions.toml:1", true},
		{"unconditional offer", src(30), 30, []town.OfferRow{row(30, companion), row(30, global), town.ChapterOffer(1, 30, 24, 30)}, "data/missions.toml:1", false},
		{"conditional side mission", src(30), 31, []town.OfferRow{row(31, companion), row(31, global)}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := passageFront(t, tc.src)
			c := f.Campaign.Value()
			c.Towns = &townBook{catalog: &town.Catalog{OfferTable: town.TavernTable, Offers: tc.rows}, globals: globals}
			f.Campaign = resolved(c, nil)
			found, unreachable := false, false
			for _, line := range f.MissionChecks() {
				if line.Number != tc.mission || line.Level != "warning" {
					continue
				}
				if strings.Contains(line.Text, "No starting hero reaches") {
					unreachable = true
				}
				position := !strings.Contains(line.Text, "data/missions.toml")
				if tc.file != "" {
					position = strings.Contains(line.Text, tc.file)
				}
				if strings.Contains(line.Text, "npc22") && strings.Contains(line.Text, "has been met") &&
					strings.Contains(line.Text, "global m 7 (glory)") && strings.Contains(line.Text, "is at least 9") && position {
					found = true
				}
			}
			if unreachable {
				t.Fatalf("mission %d is called unreachable: %v", tc.mission, f.MissionChecks())
			}
			if found != tc.want {
				t.Fatalf("conditional warning %t, want %t: %v", found, tc.want, f.MissionChecks())
			}
		})
	}
}
