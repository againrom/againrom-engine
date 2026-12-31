package modrt

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

type cellProbe struct {
	modui.Units
	state rules.CellState
	asked rules.CellAsk
}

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
ui.hud(line)
`}}), "rom1-en", nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	issues, warnings := run.CheckPageItems(nil, func(string, string) bool { return true }, func(name rules.UnitName) error {
		if name.Name != "orc" || name.Tiered && name.Tier > 5 {
			return fmt.Errorf("no %s of tier %d", name.Name, name.Tier)
		}
		return nil
	})
	if len(run.PageErrors) != 1 || !strings.Contains(run.PageErrors[0], "main.star:5") || !strings.Contains(run.PageErrors[0], outsideAction) {
		t.Fatal("a drawing function may make a unit", run.PageErrors)
	}
	want := []string{"main.star:7:16: spawn_unit: no Gone", "main.star:8:16: spawn_unit: no orc of tier 9", "main.star:9:16: spawn_unit: no orc of tier 8", "main.star:10:16: cell: no Lost"}
	if len(issues) != len(want) || len(warnings) != 0 {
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
}
