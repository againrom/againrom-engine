package modrt

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

type cellProbe struct {
	modui.Units
	state    rules.CellState
	asked    rules.CellAsk
	players  []rules.Player
	relation rules.Relation
	near     []uint32
	nearAsk  rules.UnitsAsk
}

func (*cellProbe) Unit(id uint32) (rules.Unit, bool) { return rules.Unit{ID: id, HP: int32(id)}, true }
func (p *cellProbe) UnitsNear(ask rules.UnitsAsk) ([]uint32, error) {
	p.nearAsk = ask
	return p.near, nil
}

func (p *cellProbe) Players() ([]rules.Player, error)              { return p.players, nil }
func (p *cellProbe) Relation(int64, int64) (rules.Relation, error) { return p.relation, nil }
func (*cellProbe) PlayerName(id uint32) string                     { return fmt.Sprint("side ", id) }

func (p *cellProbe) Open() rules.UnitSource { return p }
func (*cellProbe) Close()                   {}
func (p *cellProbe) Cell(ask rules.CellAsk) (rules.CellState, error) {
	p.asked = ask
	return p.state, nil
}

func TestUnitsAndCellsInPagesAndChecks(t *testing.T) {
	run, err := Load(makeMods(t, map[string]map[string]string{"practice": {"mod.toml": practiceManifest, "main.star": `TIER = 8
def line(v):
    make()
def make():
    spawn_unit("orc", 1, 1)
def on_kill(e):
    spawn_unit("Gone", 1, 1)
    spawn_unit("orc", 1, 1, None, 9)
    spawn_unit("orc", 1, 1, tier=TIER)
    cell(1, 1, "Lost")
    cell(1, 1, e.target)
    spawn_unit(e.target.type, 1, 1, e.target.owner, e.target.tier)
    set_relation(1, 3, "friend")
    set_relation(1, 3, "ally")
    for p in get_players():
        if p.name == "Self" or get_players()[0].name == "Self":
            return
def peace(v):
    set_relation(1, 3, "ally")
ui.hud(line)
ui.entry("game", "Peace", peace)
`}}), "rom1-en", nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	issues, warnings := run.CheckPageItems(nil, func(string, string) bool { return true }, func(name rules.UnitName) error {
		if name.Name != "orc" || name.Tiered && name.Tier > 5 {
			return fmt.Errorf("no %s of tier %d", name.Name, name.Tier)
		}
		return nil
	}, nil)
	faults := strings.Join(run.PageErrors, "\n")
	for _, text := range []string{"main.star:5:5: spawn_unit: " + outsideAction, "main.star:19:5: set_relation: " + outsideAction, `main.star:13:24: unknown relation "friend"`} {
		if len(run.PageErrors) != 3 || !strings.Contains(faults, text) {
			t.Fatalf("no %q in %s", text, faults)
		}
	}
	want := []string{"main.star:7:16: spawn_unit: no Gone", "main.star:8:16: spawn_unit: no orc of tier 9", "main.star:9:16: spawn_unit: no orc of tier 8", "main.star:10:16: cell: no Lost"}
	if len(issues) != len(want) || len(warnings) != 2 || !strings.Contains(strings.Join(warnings, ""), "main.star:16") || !strings.Contains(warnings[1], "a player differs by language: use id") {
		t.Fatal(issues, warnings)
	}
	for i, text := range want {
		if !strings.Contains(issues[i], text) {
			t.Errorf("%q, want %q", issues[i], text)
		}
	}

	run, err = Load(makeMods(t, map[string]map[string]string{"practice": {"mod.toml": practiceManifest, "main.star": `def line(v):
    at = cell(3, 40000, "orc")
    if at.passable == None and at.free == None:
        return ui.value("cell", "hidden")
    if at.passable and not at.free:
        return ui.value("cell", "taken")
ui.hud(line)
`}}), "rom1-en", nil, Options{})
	if err != nil || len(run.PageErrors) != 0 || len(run.Views) != 1 {
		t.Fatal(err, run.PageErrors)
	}
	probe := &cellProbe{state: rules.CellState{Hidden: true}}
	line, view := run.Views[0], modui.View{}
	view.Units = probe
	row, err := line.Fill(view)
	if err != nil || !strings.Contains(fmt.Sprintf("%+v", row), "hidden") || row.Read == nil || row.Read.Changed(probe) {
		t.Fatal("an unseen cell", row, err)
	}
	if probe.asked != (rules.CellAsk{X: 3, Y: -1, Name: rules.UnitName{Name: "orc"}}) {
		t.Fatal("asked", probe.asked)
	}
	probe.state = rules.CellState{Passable: true}
	if !row.Read.Changed(probe) {
		t.Fatal("the line keeps an old cell")
	}
	if row, err = line.Fill(view); err != nil || !strings.Contains(fmt.Sprintf("%+v", row), "taken") {
		t.Fatal("a seen cell", row, err)
	}
	if _, err := (noUnits{}).Cell(rules.CellAsk{}); !errors.Is(err, rules.ErrNoMap) {
		t.Fatal(err)
	}

	run, err = Load(makeMods(t, map[string]map[string]string{"practice": {"mod.toml": practiceManifest, "main.star": `def line(v):
    ours = get_players()[0]
    foe = get_players()[1]
    if foe.units == None and foe.playing and not foe.human:
        return ui.value(foe.name, get_relation(ours.id, foe.id))
ui.hud(line)
`}}), "rom1-en", nil, Options{})
	if err != nil || len(run.PageErrors) != 0 || len(run.Views) != 1 {
		t.Fatal(err, run.PageErrors)
	}
	probe.players = []rules.Player{{ID: 1, Human: true, Playing: true, Units: 6}, {ID: 4, Playing: true, Units: rules.UnitsUntold}}
	probe.relation = rules.RelationHostile
	for _, change := range []func(){func() { probe.relation = rules.RelationAlly }, func() { probe.players = []rules.Player{{ID: 1, Units: 5}, probe.players[1]} }} {
		row, err := run.Views[0].Fill(view)
		if text := fmt.Sprintf("%+v", row); err != nil || !strings.Contains(text, "side 4") || !strings.Contains(text, relationWords[probe.relation]) || row.Read == nil || row.Read.Changed(probe) {
			t.Fatal("the players of a line", text, err)
		}
		if change(); !row.Read.Changed(probe) {
			t.Fatal("the line keeps old players")
		}
	}

	// A list of units is one question: a line with it is made anew when the list
	// changes. An event asks with the same words and has them checked.
	source := func(body string) map[string]map[string]string {
		return map[string]map[string]string{"practice": {"mod.toml": practiceManifest, "main.star": body}}
	}
	run, err = Load(makeMods(t, source(`def line(v):
    found = get_units(near=(3, 4), reach=5, owner=2)
    return ui.value("near", sorted([u.hp for u in found])[0] if found else len(found))
ui.hud(line)
`)), "rom1-en", nil, Options{})
	if err != nil || len(run.PageErrors) != 0 || len(run.Views) != 1 {
		t.Fatal(err, run.PageErrors)
	}
	for _, near := range [][]uint32{nil, {70, 60, 80}} {
		probe.near = near
		row, err := run.Views[0].Fill(view)
		if text := fmt.Sprintf("%+v", row); err != nil || len(near) != 0 && !strings.Contains(text, "60") || row.Read == nil || row.Read.Changed(probe) {
			t.Fatal("the units of a line", text, err)
		}
		if probe.near = []uint32{9}; !row.Read.Changed(probe) {
			t.Fatal("the line keeps old units")
		}
	}
	if want := (rules.UnitsAsk{From: rules.NearCell, X: 3, Y: 4, Reach: 5, Owned: true, Owner: 2}); probe.nearAsk != want {
		t.Fatalf("asked %+v, want %+v", probe.nearAsk, want)
	}
	for call, want := range map[string]string{
		"get_units(e.attacker)":           "",
		"get_units(near=(1, 2), reach=0)": "get_units: reach takes 1 to 255",
		"get_units(reach=3)":              "get_units: reach needs near",
		"get_units(near=e.time)":          "near is a unit or a cell (x, y)",
		"get_units(near=(1, 2), reach=e)": "reach needs a whole number",
		"get_units()[0].id + get_units()": "arithmetic needs integers",
		"get_units()[3]":                  "out of range",
	} {
		var reports []string
		run, err := Load(makeMods(t, source("def on_kill(e):\n    x = "+call+"\n")), "rom1-en", nil, Options{Report: func(s string) { reports = append(reports, s) }})
		if err != nil {
			t.Fatal(call, err)
		}
		probe.near = []uint32{5}
		run.Rules.Decision(rules.Kill).Decide(rules.Event{Units: probe, Hero: rules.Unit{ID: 7}}, false)
		if said := strings.Join(reports, " "); (said == "") != (want == "") || !strings.Contains(said, want) {
			t.Errorf("%s: %q, want %q", call, said, want)
		}
	}
	if want := (rules.UnitsAsk{}); probe.nearAsk == want {
		t.Fatal("no event asked")
	}
}

// targetRefused is a state that refuses an order for its target.
type targetRefused struct{ modui.Act }

func (targetRefused) OrderUnit(rules.Target, rules.UnitOrder) (string, error) { return "target", nil }

func TestARefusedOrderTargetNamesTheOrder(t *testing.T) {
	loaded, err := Load(makeMods(t, map[string]map[string]string{"practice": {mod.ManifestName: practiceManifest,
		EntryName: "def act(p):\n    order_unit(p.hero, 'attack', p.hero)\ndef page(v):\n    return ui.window('W', ui.button('b', 'B', on_press=act))\nui.entry('game', 'W', page)\n"}}),
		"rom1-en", nil, Options{})
	if err != nil || len(loaded.Views) != 1 {
		t.Fatal(err, loaded.PageErrors)
	}
	view := modui.View{Snapshot: modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: 1, HP: 5}}}
	page, err := loaded.Views[0].Fill(view)
	if err != nil {
		t.Fatal(err)
	}
	got, err := loaded.Views[0].Press(view, page.Children[0], -1, modui.Press{State: targetRefused{}, Word: func(s string) string {
		return "word " + s
	}})
	if said := strings.Join(got.Messages, " "); err != nil || said != "word mods.act.order_target" {
		t.Fatal(said, err)
	}
}
