package modrt

import (
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

// A text comes by its key from the strings files, in every call that takes a
// text, with whole numbers in the places the text names.
func TestTextByKeyTakesNumbers(t *testing.T) {
	const script = `KEY = "gold"
def act(p):
    ui.message(tr("gold", n=p.view.gold))
    refuse(tr("only"))
def page(v):
    return ui.window(tr("title"), ui.button("go", tr("title"), on_press=act), ui.value(tr("Row {n}", "Ряд {n}", n=-2), tr(KEY, n=7)))
ui.entry("panel", tr("title"), page)
def on_kill(e):
    ui.float_text(e.target, tr("gold", n=e.target.hp))
`
	load := func(base, script string, strs map[string]string, report func(string)) (Result, error) {
		t.Helper()
		files := map[string]string{mod.ManifestName: practiceManifest, EntryName: script}
		for lang, text := range strs {
			files[mod.StringsFile(lang)] = text
		}
		return Load(makeMods(t, map[string]map[string]string{"practice": files}), base, nil, Options{Report: report})
	}
	texts := map[string]string{"en": "title = 'Market'\ngold = '{n} gold'\nonly = 'English alone'\n", "ru": "title = 'Рынок'\ngold = 'Золота: {n}'\n"}
	for base, want := range map[string][]string{
		"rom1-en": {"Market", "Row -2", "7 gold", "25 gold", "English alone"},
		"rom1-ru": {"Рынок", "Ряд -2", "Золота: 7", "Золота: 25", "English alone"},
	} {
		var faults []string
		r, err := load(base, script, texts, func(s string) { faults = append(faults, s) })
		if err != nil || len(r.PageErrors)+len(r.Warnings) != 0 {
			t.Fatal(base, err, r.PageErrors, r.Warnings)
		}
		view := modui.View{Snapshot: modui.Snapshot{Gold: 25}}
		row, err := r.Views[0].Fill(view)
		if err != nil {
			t.Fatal(base, err)
		}
		value := row.Children[1]
		if r.Views[0].Caption != want[0] || row.Label != want[0] || row.Children[0].Label != want[0] || value.Label != want[1] || len(value.Labels) != 1 || value.Labels[0] != want[2] {
			t.Fatal(base, r.Views[0].Caption, row)
		}
		answer, err := r.Views[0].Press(view, row.Children[0], -1, modui.Press{State: struct{ rules.Act }{}, Word: func(s string) string { return s }})
		if err != nil || strings.Join(answer.Messages, "|") != want[3]+"|"+want[4] {
			t.Fatal(base, answer.Messages, err)
		}
		var lines []rules.UnitText
		r.Rules.Decision(rules.Kill).Decide(rules.Event{Enemy: rules.Unit{ID: 2, HP: 4}, Texts: &lines}, false)
		if len(faults) != 0 || len(lines) != 1 {
			t.Fatal(base, faults, lines)
		}
	}
	for _, c := range []struct{ call, fault, note string }{
		{`tr("missing")`, `no text has the key "missing"`, ""},
		{`tr("gold")`, "", `"{n} gold" needs n=`},
		{`tr("gold", n=1, m=2)`, "", `"Золота: {n}" has no {m}`},
		{`tr("gold", n="1")`, "tr: argument n must be a number, here a text", ""},
		{`tr("a", "b", "c")`, "tr: too many arguments: at most 2, here 3", ""},
		{`tr("a {n}", "б")`, "", ""},
		{`tr("a {n}", "б", n=1)`, "", `"б" has no {n}`},
	} {
		r, err := load("rom1-en", "def page(v): return ui.window("+c.call+")\nui.entry('panel','W',page)\n", texts, nil)
		if err != nil || (c.fault != "") != (len(r.PageErrors) == 1) || (c.note != "") != (len(r.Warnings) != 0) ||
			!strings.Contains(strings.Join(r.PageErrors, "\n"), c.fault) || !strings.Contains(strings.Join(r.Warnings, "\n"), c.note) {
			t.Error(c.call, err, r.PageErrors, r.Warnings)
		}
	}
	// A number the script computes is judged when it is given, a key when it is read.
	for body, want := range map[string]string{
		`tr("gold", n=e.settings)`:                      "tr: n must be a whole number",
		`tr("gold" if e.target.hp == 4 else "missing")`: "",
		`tr("gold" if e.target.hp != 4 else "missing")`: `no text has the key "missing"`,
	} {
		var faults []string
		r, err := load("rom1-en", "def on_kill(e):\n    ui.float_text(e.target, "+body+")\n", texts, func(s string) { faults = append(faults, s) })
		if err != nil {
			t.Fatal(body, err)
		}
		r.Rules.Decision(rules.Kill).Decide(rules.Event{Enemy: rules.Unit{ID: 2, HP: 4}}, false)
		if said := strings.Join(faults, "\n"); (want == "") != (said == "") || !strings.Contains(said, want) {
			t.Error(body, said)
		}
	}
}
