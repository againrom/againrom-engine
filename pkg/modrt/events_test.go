package modrt

import (
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

const practiceManifest = "id='practice'\ntitle='Practice'\nversion='1'\napi=2\n"

func TestTrainingDigestIncludesExecutedFiles(t *testing.T) {
	mark := func(entry, helper string) string {
		mods := makeMods(t, map[string]map[string]string{"practice": {
			mod.ManifestName: practiceManifest + "entry='README.md'\n",
			mod.ReadmeName:   "load('lib.star', 'share')\ndef on_training(e): return " + entry + "\n",
			"lib.star":       "share = " + helper + "\n",
		}})
		r, err := Load(mods, "rom1-en", nil, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return r.Set.Marked().Digest()
	}
	first := mark("share", "100")
	if first == mark("0", "100") || first == mark("share", "0") {
		t.Fatal("entry or import missing from network mark")
	}
}

func TestMaterialSaveKeepsTrainingEntry(t *testing.T) {
	rest := func(entry string) string {
		mods := makeMods(t, map[string]map[string]string{"practice": {
			mod.ManifestName:      practiceManifest + "entry='" + entry + "'\n",
			mod.FactorsFile:       "[[factor]]\nkey='ore'\nname='metal'\nbase='Iron'\nprice=2\n",
			mod.StringsFile("en"): "metal='Ore'\n",
			"a.star":              "def on_training(e): return 0\n",
			"b.star":              "def on_training(e): return 100\n",
		}})
		r, err := Load(mods, "rom1-en", nil, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return r.Set.Marked().Record().Mods[0].Rest
	}
	a, b := rest("a.star"), rest("b.star")
	if a == "" || b == "" || a == mod.NoRest || b == mod.NoRest || a == b {
		t.Fatal("entry change looks like a material edit")
	}
}

func TestTrainingRejectsCapturesBeforeFreeze(t *testing.T) {
	for _, file := range []string{EntryName, "lib.star"} {
		files := map[string]string{
			mod.ManifestName: practiceManifest,
			EntryName:        "load('lib.star', 'loop')\ndef on_training(e): return 0\n",
		}
		files[file] = "def make():\n    def inner(): return inner\n    return inner\nloop = make()\n"
		_, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
		if err == nil || !strings.Contains(err.Error(), file+":2:") || !strings.Contains(err.Error(), "top level") {
			t.Fatalf("%s: %v", file, err)
		}
	}
}

func TestTrainingAdmissionLimitsAndPrecedence(t *testing.T) {
	practice, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"practice"})
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		res, err := Load(practice, base, []mod.SettingFlag{flag(t, "practice.taken=17")}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		d := res.Rules.Decision(rules.Training)
		if d.Decide(rules.Event{Miss: true}, false) != 50 || d.Decide(rules.Event{}, false) != 17 {
			t.Fatal("starter values", base)
		}
		if len(res.Views) != 1 || res.Views[0].Place != "town" {
			t.Fatal("practice needs one town entry", base)
		}
		page, err := res.Views[0].Fill(modui.View{})
		if err != nil || len(page.Children) != 2 || page.Children[0].Labels[0] != "50" || page.Children[1].Labels[0] != "17" {
			t.Fatal("practice window", page, err)
		}
	}
	files := func(script string) map[string]string {
		return map[string]string{
			mod.ManifestName: practiceManifest, EntryName: script,
			"lib.star": "BASE = 25\ndef share(n):\n    return min(100, n * BASE)\n",
		}
	}
	const code = "load('lib.star', 'share')\ndef on_training(e):\n    if e.miss:\n        return share(e.amount)\n"
	load := func(script string, opt Options) (Result, error) {
		return Load(makeMods(t, map[string]map[string]string{"practice": files(script)}), "rom2-ru", nil, opt)
	}
	for script, line := range map[string]string{
		"\n\non_training = 1": "main.star:3:",
		"def on_training(e):\n    h = e.hero\n    return h.miss": "main.star:3:",
		"def make():\n    f = lambda: f\n    return f":           "main.star:2:",
	} {
		if _, err := load(script, Options{}); err == nil || !strings.Contains(err.Error(), line) {
			t.Fatalf("want %s for %s: %v", line, script, err)
		}
	}
	for _, bad := range []string{"def on_training(): pass", "def on_train(e): pass", "def on_training(e): return e.settings.taken", "def on_training(e): return e.missed", "def on_training(e): return e.hp", "def on_training(e): return e.enemy.miss", "def on_training(e): return 1.0", "def on_training(e): return 100/2", "load('absent.star','f')\n" + code} {
		if _, err := load(bad, Options{}); err == nil || !strings.Contains(err.Error(), "main.star:") {
			t.Fatalf("accepted or no line for %s: %v", bad, err)
		}
	}
	for _, tc := range []struct{ body, reason string }{
		{"for i in range(1000):\n        pass", "too many steps"},
		{"fail('broken')", "broken"},
		{"return 101", "expected 0..100"},
		{"return 9223372036854775807 + 1", "overflow"},
		{"return len(sorted(range(2048)))", "too many steps"},
	} {
		var reports []string
		res, err := load(code+"    "+tc.body+"\n", Options{Report: func(s string) { reports = append(reports, s) }})
		if err != nil {
			t.Fatal(err)
		}
		d := res.Rules.Decision(rules.Training)
		var calls rules.Calls
		for range 2 {
			if got := calls.Ask(rules.Training, d, rules.Event{}); got != 0 {
				t.Fatalf("failure paid %d", got)
			}
		}
		if len(reports) != 1 || !strings.Contains(reports[0], "practice/main.star:") || !strings.Contains(reports[0], tc.reason) {
			t.Fatalf("%s: %q", tc.body, reports)
		}
		miss := rules.Event{Miss: true, Amount: 2}
		for range 30 {
			if calls.Ask(rules.Training, d, miss) != 50 {
				t.Fatal("a later call did not run")
			}
		}
		if calls.Ask(rules.Training, d, miss) != 0 || len(reports) != 2 {
			t.Fatal("call limit")
		}
	}
	var reports []string
	broken, err := load("def on_training(e):\n    if e.miss:\n        fail('first')\n    fail('second')\n", Options{Report: func(s string) { reports = append(reports, s) }})
	if err != nil {
		t.Fatal(err)
	}
	for _, miss := range []bool{true, false, true} {
		broken.Rules.Decision(rules.Training).Decide(rules.Event{Miss: miss}, false)
	}
	if len(reports) != 2 || !strings.Contains(reports[0], "main.star:3: first") || !strings.Contains(reports[1], "main.star:4: second") {
		t.Fatalf("wrong error locations: %q", reports)
	}
	a, err := load(code, Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := load(strings.Replace(code, "share(e.amount)", "None", 1), Options{})
	if err != nil || a.Rules.IsDefault() || a.Rules.Equal(b.Rules) || b.Set.Marked().Digest() == a.Set.Marked().Digest() {
		t.Fatal("event content missing from digest", err)
	}
	if a.Rules.Decision(rules.Training).Decide(rules.Event{}, false) != 0 || b.Rules.Decision(rules.Training).Decide(rules.Event{Miss: true}, false) != 0 {
		t.Fatal("fall-through or None paid")
	}
	snapshots, err := load("def on_training(e):\n    xs = {k: k for k in [3, 1, 2]}\n    return sorted(xs)[1] + e.hero.mana + e.enemy.max_hp - e.hero.hp + e.hero.id + e.enemy.id\n", Options{})
	if err != nil {
		t.Fatal(err)
	}
	input := rules.Event{Hero: rules.Unit{ID: 1, HP: 7, Mana: 12}, Enemy: rules.Unit{ID: 2, MaxHP: 20}}
	if got := snapshots.Rules.Decision(rules.Training).Decide(input, false); got != 30 {
		t.Fatalf("unit snapshot: %d", got)
	}
	for _, answer := range []string{"None", "101", "change('last', 1, None)"} {
		data := files("def on_training(e): return change('last', min(e.settings.last + e.amount, 12), " + answer + ")\n")
		data[mod.SettingsName] = "[last]\nscope='mod'\neditable=false\ntype='int'\ndefault=0\nmin=0\nmax=12\n"
		r, err := Load(makeMods(t, map[string]map[string]string{"practice": data}), "rom2-ru", nil, Options{})
		if err != nil {
			t.Fatal(err)
		}
		var change rules.Change
		event := rules.Event{Amount: 7, Change: &change, Read: func(int32) int32 { return 0 }}
		r.Rules.Decision(rules.Training).Decide(event, false)
		if change.Set != (answer == "None") || change.Set && change.Value != 7 {
			t.Fatalf("answer %s staged %+v", answer, change)
		}
	}
	for _, after := range []string{"", "load-after=['practice']\n"} {
		other := files("def on_training(e): pass\n")
		other[mod.ManifestName] = strings.Replace(practiceManifest, "practice", "other", 1) + after
		mods := makeMods(t, map[string]map[string]string{"practice": files(code), "other": other})
		res, err := Load(mods, "rom1-en", nil, Options{})
		if after == "" {
			if err == nil || !strings.Contains(err.Error(), "load-after") {
				t.Fatalf("unordered: %v", err)
			}
			continue
		}
		if err != nil || len(res.Overrides) != 1 || len(res.Set.Marked().Mods) != 2 || len(res.Providers) != 1 || !strings.Contains(res.Providers[0], "other/main.star") {
			t.Fatal(res.Providers, err)
		}
		d := res.Rules.Decision(rules.Training)
		if d.Decide(rules.Event{Miss: true, Amount: 2}, false) != 0 {
			t.Fatal("pass delegated to shadowed rule")
		}
	}
}
