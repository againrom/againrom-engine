package game

import (
	"slices"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
)

// A mod that gave on_cast no answer keeps its line when the game refuses the
// answer of the mod asked after it; the refused mod's line is not shown.
func TestCastWordsOfAModThatPassedSurviveARefusedAnswer(t *testing.T) {
	var refused int
	front := duelFront(t, 1000, 1, 1)
	front.SetRandomLaunch(42, true, false)
	p := make([]int32, mod.SpellColumns)
	p[1], p[2], p[4], p[6], p[8], p[16], p[17] = 1, 1, 1, 12, 1, 4, 8
	front.Table.Spells = dbCollection{{}, {name: "Dart", params: p}}
	rules := unitScripts(t, modrt.Options{Report: func(string) { refused++ }}, `def on_cast(e):
    ui.float_text(e.hero, "refused")
    return (1, 999999)
`, `def on_cast(e):
    ui.float_text(e.hero, "passed")
`)
	if err := front.SetMods(rules, mod.Set{}, false); err != nil {
		t.Fatal(err)
	}
	f := startCastExample(t, front, "Tutor", 1)
	w, id := f.live.world, f.live.mission.ids[0]
	enemy := poolEntity(t, w, 91).ID
	var said []string
	cmds := []sim.Command{sim.Cast(id, enemy, 1)}
	for i := range 600 {
		if i == 100 {
			cmds = []sim.Command{sim.Attack(id, enemy)}
		}
		for _, line := range sim.StepReported(w, cmds).Texts {
			said = append(said, line.Text.Words)
		}
		cmds = nil
		if refused != 0 && len(said) != 0 {
			break
		}
	}
	if refused == 0 || !slices.Contains(said, "passed") || slices.Contains(said, "refused") {
		t.Fatalf("refusals %d, lines %q", refused, said)
	}
}
