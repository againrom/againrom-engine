package modrt

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"go.starlark.net/starlark"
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
	for _, call := range []string{"set_state('x', 1)", "modify_state('x', 1)", "set_setting('x', 1)"} {
		res, err := Load(makeMods(t, map[string]map[string]string{"practice": files("def page(v):\n    " + call + "\nui.entry('panel','Page',page)\n")}), "rom1-en", nil, Options{})
		if err != nil || len(res.PageErrors) != 1 || !strings.Contains(res.PageErrors[0], outsideAction) {
			t.Fatal(call, err, res.PageErrors)
		}
		if _, err := res.Views[0].Fill(modui.View{}); err == nil || !strings.Contains(err.Error(), outsideAction) {
			t.Fatal(call, err)
		}
	}
	checkWrite := func(script string) (Result, error) {
		data := files(script)
		data[mod.StateName] = "[n]\nscope='mission'\ntype='int'\ndefault=0\nmin=0\nmax=5\n[ready]\nscope='hero'\ntype='bool'\ndefault=false\n"
		data[mod.SettingsName] = "[n]\nscope='mod'\ntype='choice'\nchoices=['low','high']\ndefault='low'\n"
		data["lib.star"] = "def write():\n    modify_state('n', 1)\n"
		return Load(makeMods(t, map[string]map[string]string{"practice": data}), "rom1-en", nil, Options{})
	}
	for _, tc := range []struct{ call, reason string }{
		{"set_state('missing', 0)", "unknown state"},
		{"modify_state('missing', 1)", "unknown state"},
		{"set_setting('missing', 1)", "unknown live setting"},
		{"set_state('ready', True)", "needs hero="},
		{"modify_state('n', 1, hero=e.hero)", "takes no hero"},
		{"set_state('n', -1)", "invalid value"},
		{"set_state(name='n', value=5+1)", "invalid value"},
		{"modify_state('n', 6)", "invalid amount"},
		{"set_setting('n', 'medium')", "invalid value"},
	} {
		res, err := checkWrite("def on_training(e):\n    " + tc.call + "\n")
		if err != nil || len(res.PageErrors) != 1 || !strings.Contains(res.PageErrors[0], "practice/main.star:2:") || !strings.Contains(res.PageErrors[0], tc.reason) {
			t.Fatal(tc.call, err, res.PageErrors)
		}
	}
	if _, err := checkWrite("def on_training(e):\n    return e.state.miss\n"); err == nil || !strings.Contains(err.Error(), "practice") || !strings.Contains(err.Error(), "main.star:2:") {
		t.Fatal("undeclared state", err)
	}
	if _, err := checkWrite("def page(v):\n    s = v.state\n    return s.gold\nui.entry('panel','X',page)\n"); err == nil || !strings.Contains(err.Error(), "main.star:3:") {
		t.Fatal("undeclared state on view", err)
	}
	const helper = "load('lib.star', 'write')\n"
	const town = "def press(p): write()\ndef page(v): return ui.window('X',ui.button('go','Go',on_press=press))\nui.entry('town','X',page)\n"
	for _, tc := range []struct{ script, reason string }{
		{town, "mission state"},
		{"def on_press(p): write()\ndef room(v): return ui.room(commands=[ui.button('go','Go')])\nui.entry('town','X',room)\n", "mission state"},
		{"def page(v): write()\nui.entry('panel','X',page)\n", outsideAction},
	} {
		res, err := checkWrite(helper + tc.script)
		if err != nil || len(res.PageErrors) != 1 || !strings.Contains(res.PageErrors[0], "practice/lib.star:2:") || !strings.Contains(res.PageErrors[0], tc.reason) {
			t.Fatal(tc.reason, err, res.PageErrors)
		}
	}
	if res, err := checkWrite(helper + town + "def on_training(e): write()\n"); err != nil || len(res.PageErrors) != 0 {
		t.Fatal("shared helper", err, res.PageErrors)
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
	const draw = "ui.float_text(e.hero, 'ok')\n    "
	for _, body := range []string{
		"return 1", "return change('last', 1, None)", "give_experience(1,1)", "give_experience([e.hero],1)", "give_experience(e,1)",
		"give_experience(e.hero,-1)", "give_experience(e.party,2147483648)", "give_experience(None,True)",
		"give_experience(e.hero,1,skill=0)", "give_experience(e.hero,1,skill=6)", "give_experience(e.hero,1,skill='sword')",
		"ui.float_text(0, 'x')", "ui.float_text(e, 'x')", "ui.float_text([e.hero], 'x')",
		"ui.float_text(e.hero, True)", "ui.float_text(e.hero, '')", "ui.float_text(e.hero, 'two\\nlines')",
		"ui.float_text(e.hero, '12345678901234567890123456789012', 3)",
		"ui.float_text(e.hero, 'x', color=16777216)", "ui.float_text(e.hero, 'x', side=-5)",
		"ui.float_text(e.hero, 'x', speed=0)", "ui.float_text(e.hero, 'x', speed=7)",
		"fail('broken')", "for i in range(1000):\n        pass",
	} {
		var faults []string
		r, err := load("def on_experience(e):\n    "+draw+body+"\n", Options{Report: func(s string) { faults = append(faults, s) }})
		if err != nil {
			t.Fatal(body, err)
		}
		given := 0
		var lines []rules.UnitText
		d := r.Rules.Decision(rules.Experience)
		d.Decide(rules.Event{Hero: rules.Unit{MaxHP: 1}, Give: func(rules.Recipient, int64, int32) []rules.Gain { given++; return nil }, Texts: &lines}, false)
		if d.Calls != 64 || given != 0 || len(faults) != 1 || len(lines) != 0 {
			t.Fatal(body, given, faults, lines)
		}
	}
	const lastSetting = "[last]\nscope='mod'\neditable=false\ntype='int'\ndefault=0\nmin=0\nmax=12\n"
	for _, answer := range []string{"0", "change('last', 1, None)", "True"} {
		var faults []string
		data := files("def on_kill(e):\n    ui.float_text(e.target, 'ok')\n    return " + answer + "\n")
		data[mod.SettingsName] = lastSetting
		r, err := Load(makeMods(t, map[string]map[string]string{"practice": data}), "rom2-ru", nil, Options{Report: func(s string) { faults = append(faults, s) }})
		if err != nil {
			t.Fatal(err)
		}
		var lines []rules.UnitText
		var change rules.Change
		d := r.Rules.Decision(rules.Kill)
		for range 2 {
			d.Decide(rules.Event{Hero: rules.Unit{MaxHP: 1}, Texts: &lines, Change: &change, Read: func(int32) int32 { return 0 }}, false)
		}
		if d.Calls != 240 || len(lines) != 0 || change.Set || len(faults) != 1 || !strings.Contains(faults[0], "tells what happened: return nothing") {
			t.Fatal(answer, lines, change, faults)
		}
	}
	for _, tc := range []struct {
		body            string
		ordinary, given int
	}{
		{"pass", 0, 0},
		{"current_action(e)", 1, 0},
		{"gains = current_action(e)\n    if len(gains) != 2 or gains[0].amount != 2 or gains[1].amount != 3: fail('wrong payments')", 1, 0},
		{"current_action(e)\n    current_action(e)", 1, 0},
		{"current_action(e)\n    fail('after')", 1, 0},
		{"give_experience(e.hero, 1)\n    fail('after')", 0, 1},
		{"give_experience(None, 1)\n    fail('before')", 1, 0},
		{"for i in range(1000):\n        pass", 1, 0},
		{"give_experience(e.hero, 1)\n    for i in range(1000):\n        pass", 0, 1},
		{"current_action(e.hero)", 1, 0},
	} {
		lower := files("def on_experience(e):\n    ui.float_text(e.hero, 'inner')\n    give_experience(e.hero, 2)\n    current_action(e)\n")
		upper := files("def on_experience(e):\n    " + tc.body + "\n")
		upper[mod.ManifestName] = strings.Replace(practiceManifest, "practice", "upper", 1) + "load-after=['practice']\n"
		var faults []string
		r, err := Load(makeMods(t, map[string]map[string]string{"practice": lower, "upper": upper}), "rom1-en", nil, Options{Report: func(s string) { faults = append(faults, s) }})
		if err != nil {
			t.Fatal(err)
		}
		var lines []rules.UnitText
		ordinary, given := 0, 0
		e := rules.Event{Texts: &lines, Current: func() []rules.Gain { ordinary++; return []rules.Gain{{Amount: 3}} }, Give: func(_ rules.Recipient, n int64, _ int32) []rules.Gain {
			given += int(n)
			return []rules.Gain{{Amount: n}}
		}}
		r.Rules.Decision(rules.Experience).Decide(e, false)
		ok := tc.body == "pass" || tc.body == "current_action(e)" || strings.HasPrefix(tc.body, "gains =")
		if ordinary != tc.ordinary || given != tc.given+2*tc.ordinary || len(lines) != tc.ordinary || ok != (len(faults) == 0) {
			t.Fatal(tc.body, ordinary, given, lines, faults)
		}
	}
	{
		data := map[string]map[string]string{}
		for _, id := range []string{"left", "right"} {
			f := files("def on_kill(e):\n    give_experience(e.attacker, e.settings.points)\n    ui.float_text(e.attacker, 'ok')\n    if e.settings.points == 1: fail('after')\n")
			f[mod.ManifestName] = strings.Replace(practiceManifest, "practice", id, 1)
			points := "1"
			if id == "right" {
				points = "2"
			}
			f[mod.SettingsName] = "[points]\ntype='int'\ndefault=" + points + "\nmin=0\nmax=3\n"
			data[id] = f
		}
		var faults []string
		r, err := Load(makeMods(t, data), "rom1-en", nil, Options{Report: func(s string) { faults = append(faults, s) }})
		if err != nil {
			t.Fatal(err)
		}
		calls := ""
		var lines []rules.UnitText
		d := r.Rules.Decision(rules.Kill)
		e := rules.Event{Texts: &lines, Give: func(_ rules.Recipient, n int64, _ int32) []rules.Gain {
			if n == 1 {
				calls += "left,"
			} else if n == 2 {
				calls += "right,"
			}
			return []rules.Gain{{Amount: n}}
		}}
		d.Decide(e, false)
		if r.Rules.IsDefault() || r.Rules.Decision(rules.Kill).Digest == "" || d.Mod != r.Ordered[0].Manifest.ID+","+r.Ordered[1].Manifest.ID {
			t.Fatal("fact providers", d.Mod)
		}
		if calls != r.Ordered[0].Manifest.ID+","+r.Ordered[1].Manifest.ID+"," || len(faults) != 1 || len(lines) != 1 {
			t.Fatal(calls, faults, lines)
		}
	}
	{
		r, err := load("def on_kill(e):\n    for i in range(17):\n        ui.float_text(e.target, i)\n    give_experience(e.target, 3, skill=5)\n", Options{Report: func(s string) { t.Error(s) }})
		if err != nil {
			t.Fatal(err)
		}
		var lines []rules.UnitText
		paid := false
		r.Rules.Decision(rules.Kill).Decide(rules.Event{Texts: &lines, Give: func(to rules.Recipient, n int64, slot int32) []rules.Gain {
			paid = to.ID == 0 && n == 3 && slot == 5
			return nil
		}}, false)
		if len(lines) != 16 || !paid {
			t.Fatal("text limit", lines, paid)
		}
	}
	for _, credit := range []string{"killer", "party"} {
		mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"killxp"})
		if err != nil {
			t.Fatal(err)
		}
		var steps uint64
		r, err := Load(mods, "rom2-ru", []mod.SettingFlag{flag(t, "killxp.credit="+credit)}, Options{Report: func(s string) { t.Error(s) }, Trace: func(s string) {
			if _, tail, ok := strings.Cut(s, " -> steps "); ok {
				if _, err := fmt.Sscan(tail, &steps); err != nil {
					t.Fatal(err)
				}
			}
		}})
		if err != nil {
			t.Fatal(err)
		}
		kill := r.Rules.Decision(rules.Kill).Decide
		for _, absent := range []bool{true, false} {
			var lines []rules.UnitText
			asked := false
			kill(rules.Event{Texts: &lines, Party: nil, NoHero: absent, Hero: rules.Unit{ID: 1}, Value: 16,
				Give: func(rules.Recipient, int64, int32) []rules.Gain {
					asked = true
					return nil
				}}, false)
			if asked != (!absent && credit == "killer") || len(lines) != 0 {
				t.Fatal(credit, absent, asked, lines)
			}
		}
		if credit != "party" {
			continue
		}
		steps = 0
		party := make([]rules.Unit, 16)
		var lines []rules.UnitText
		kill(rules.Event{Texts: &lines, Party: party, Value: 16, Give: func(to rules.Recipient, n int64, slot int32) []rules.Gain {
			if !to.Party || n != 16 || slot != 0 {
				t.Fatal(to, n, slot)
			}
			out := make([]rules.Gain, len(party))
			for i := range out {
				out[i] = rules.Gain{Unit: party[i], Amount: 1}
			}
			return out
		}}, false)
		if steps == 0 || steps > 1024 || len(lines) != 16 {
			t.Fatal(steps, lines)
		}
		t.Logf("killxp for %d recipients used %d steps", len(party), steps)
	}
	hands, err := load(`def on_weapon(e):
    if e.phase == "attack" and not e.current.allowed and e.first.reach < e.distance:
        if e.second.ready and e.second.allowed and e.second.reach >= e.distance:
            return 2
`, Options{Report: func(s string) { t.Error(s) }})
	if err != nil {
		t.Fatal(err)
	}
	choice := rules.Event{WeaponPhase: "attack", Distance: 3, Sets: [2]rules.HandSet{{Reach: 1}, {Reach: 5, Ready: true, Allowed: true}}}
	weapon := hands.Rules.Decision(rules.Weapon)
	if weapon.Decide(choice, false) != 2 {
		t.Fatal("attack choice")
	}
	choice.WeaponPhase = "idle"
	if weapon.Decide(choice, false) != 0 {
		t.Fatal("idle choice")
	}
	if _, err := load("def on_weapon(e): return e.second.can_hit\n", Options{}); err == nil {
		t.Fatal("unknown set field")
	}
	// Every new field is there without a value, whatever the event leaves out.
	bare, err := load(`def on_kill(e):
    t = e.target
    if e.time != 2 or e.state != None or t.state != None: fail("time and state")
    if t.kind != None or t.type != None or t.tier + t.owner + t.hired + t.summoned + t.flying + t.x + t.y != 0: fail("unit")
    if t.max_mana + t.defence + t.armor + t.speed + t.sight + t.mage + t.experience + e.mission != 0: fail("numbers")
    if len(t.effects) + len(t.stats) + len(t.skills) + len(t.worn) + len(t.pack) + count_item(t, "x") != 0: fail("lists")
def on_cast(e):
    s = e.spells[0]
    if s.word != "Fire_Arrow" or s.range != 6 or s.targets[0].id != 4: fail("spell")
    return s.name
`, Options{Report: func(s string) { reports = append(reports, s) }})
	if err != nil {
		t.Fatal(err)
	}
	reports = nil
	bare.Rules.Decision(rules.Kill).Decide(rules.Event{Tick: 47, Hero: rules.Unit{ID: 1}}, false)
	bare.Rules.Decision(rules.Casting).Decide(rules.Event{Spells: []rules.CastSpell{{ID: 1, Word: "Fire_Arrow", Range: 6, Targets: []rules.Unit{{ID: 4}}}}}, false)
	if len(reports) != 1 || !strings.Contains(reports[0], "use word") {
		t.Fatal(reports)
	}
	reports = nil
	for _, script := range []string{"def on_kill(e): return e.target.time", "def on_kill(e): return e.state.absent", "def on_walk_cast(e): return e.enemy"} {
		if _, err := load(script, Options{}); err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Fatal(script, err)
		}
	}
	const inWindow = ": a window does this, not an event. Show a line above a unit with ui.float_text."
	for call, want := range map[string]string{
		"pay(0)": "", "ui.float_text(None, 'x')": "",
		"ui.message('no')": "ui.message" + inWindow, "ui.close()": "ui.close" + inWindow, "ui.window('W')": "ui.window" + inWindow,
		"ui.hud(helper)": "ui.hud: " + lateEntry, "current_action(e)": needsAward,
	} {
		for script, line := range map[string]string{
			"def helper(e): pass\ndef on_kill(e):\n    " + call + "\n":                            "main.star:3:",
			"def on_kill(e): helper(e)\ndef on_mission_won(e): helper(e)\ndef helper(e): " + call: "main.star:3:",
		} {
			var faults []string
			old, err := load(script+"\n", Options{Report: func(s string) { faults = append(faults, s) }})
			if err != nil {
				t.Fatal(err)
			}
			old.Rules.Decision(rules.Kill).Decide(rules.Event{}, false)
			if want == "" && len(faults)+len(old.PageErrors) == 0 {
				continue
			}
			if want == "" || len(faults) != 1 || !strings.Contains(faults[0], want) || len(old.PageErrors) != 1 ||
				!strings.Contains(old.PageErrors[0], line) || !strings.Contains(old.PageErrors[0], want) {
				t.Fatal(script, faults, old.PageErrors)
			}
		}
	}
	shared, err := load(`def on_experience(e): award(e)
def on_training(e): award(e)
def award(e): current_action(e)
def say(p): ui.message("hi")
def page(v): return ui.window("W", ui.button("go", "Go", on_press=say))
ui.entry("town", "W", page)
`, Options{})
	if err != nil || len(shared.PageErrors) != 1 || !strings.Contains(shared.PageErrors[0], "main.star:3:") || !strings.Contains(shared.PageErrors[0], needsAward) {
		t.Fatal(err, shared.PageErrors)
	}
	const pairHint = "write a pair of values. In on_cast, return (spell_id, target_id) or an attack's pick unchanged. In on_walk_cast, return (spell_id, target_id) without lead"
	if _, err := load("def on_walk_cast(e): return (6, 9, 1)\n", Options{}); err == nil || !strings.Contains(err.Error(), pairHint) {
		t.Fatal("three values in source", err)
	}
	pick := starlark.Tuple{starlark.MakeInt(6), starlark.MakeInt(9), starlark.MakeInt(1)}
	if answer, err := walkCastPair(pick); answer != 0 || err == nil || err.Error() != "on_walk_cast helps friends: return (spell_id, target_id) without lead" {
		t.Fatal("attack pick while walking", answer, err)
	}
	var traces []string
	choices, err := load(`def on_experience(e): pass
def on_attack_started(e): pass
def on_attack_finished(e): pass
def on_damage(e): pass
def on_spell_hit(e): pass
def on_item_used(e): pass
def on_gear_changed(e): pass
def on_before_damage(e):
    if e.mission == 1: return e.damage + e.rolled
    if e.mission == 2: return "miss"
    if e.mission == 3: return -1
def on_kill(e): pass
def on_mission_started(e): pass
def on_mission_won(e): pass
def on_second(e): pass
def on_between_missions(e): pass
def on_training(e):
    if e.mission: return e.mission - 1
def on_weapon(e): return 2
def on_cast(e):
    if e.settings == None or e.heal_cost != 5: fail("cast fields")
    if e.mission == 2: return (0, 9)
    pair = (e.spells[0].id, e.hero.id)
    if e.walking == 1 and len(e.attacks) == 0: return pair
    if e.walking == 0: return e.attacks[0].pick
    fail("walking")
def on_walk_cast(e):
    return on_cast(e)
def on_clear_path(e):
    if e.attacker.id != 3 or e.target.id != 9 or e.fallen.id != 5 or e.ally != 1: fail("clear path fields")
    if e.mission: return e.mission == 1
`, Options{Trace: func(s string) { traces = append(traces, s) }, Report: func(s string) { reports = append(reports, s) }})
	if err != nil {
		t.Fatal(err)
	}
	var changes strings.Builder
	for _, spec := range events {
		if spec.traceEvent == nil || (spec.traceAnswer == nil) != (spec.answer == nil) {
			t.Fatal("missing trace for", spec.name)
		}
		fmt.Fprintf(&changes, "def %s(e): return change('last', 1, None)\n", spec.name)
	}
	covered := map[rules.EventKind]bool{}
	for _, tc := range []struct {
		kind    rules.EventKind
		mission int32
		want    string
	}{
		{rules.Experience, 0, "on_experience kill hero 3 enemy 9 skill 4 amount 7 worth 8 value 6 -> steps 2 current_action false (skill at its limit)"},
		{rules.AttackStarted, 0, "on_attack_started attacker 3 target 9 skill 4 value 6 -> steps 2"},
		{rules.AttackFinished, 0, "on_attack_finished attacker 3 target 9 skill 4 value 6 hit 1 damage 5 felled 0 hit_worth 11 -> steps 2"},
		{rules.Damage, 0, "on_damage attacker 3 target 9 skill 4 damage 5 cause kill spell Haste felled 0 -> steps 2"},
		{rules.SpellHit, 0, "on_spell_hit attacker 3 target 9 skill 4 spell Haste damage 5 healed 12 effect None -> steps 2"},
		{rules.BeforeDamage, 0, "on_before_damage attacker 3 target 9 damage 5 rolled 8 cause kill spell Haste -> pass"},
		{rules.BeforeDamage, 1, "on_before_damage attacker 3 target 9 damage 5 rolled 8 cause kill spell Haste -> 13"},
		{rules.BeforeDamage, 2, "on_before_damage attacker 3 target 9 damage 5 rolled 8 cause kill spell Haste -> miss"},
		{rules.BeforeDamage, 3, "on_before_damage attacker 3 target 9 damage 5 rolled 8 cause kill spell Haste -> 0"},
		{rules.Kill, 0, "on_kill attacker None target 9 skill 4 value 6 -> steps 2"},
		{rules.ItemUsed, 0, "on_item_used unit 3 item Potion healed 12 -> steps 2"},
		{rules.GearChanged, 0, "on_gear_changed unit 3 put_on [Sword] taken_off [Shield] -> steps 2"},
		{rules.MissionStarted, 0, "on_mission_started party [3 4] -> steps 2"},
		{rules.MissionWon, 0, "on_mission_won party [3 4] -> steps 2"},
		{rules.MissionSecond, 0, "on_second party [3 4] -> steps 2"},
		{rules.BetweenMissions, 20, "on_between_missions mission 20 next 0 party [3 4] -> steps 2"},
		{rules.Training, 0, "on_training hero 3 enemy 9 miss 1 amount 7 -> pass, XP 0"},
		{rules.Training, 1, "on_training hero 3 enemy 9 miss 1 amount 7 -> 0%, XP 0"},
		{rules.Training, 51, "on_training hero 3 enemy 9 miss 1 amount 7 -> 50%, XP 12"},
		{rules.Weapon, 0, "on_weapon hero 3 enemy 9 distance 2 -> set 2"},
		{rules.Casting, 0, "on_cast hero 3 -> spell 6 target 9 lead"},
		{rules.WalkCasting, 0, "on_walk_cast hero 3 -> spell 6 target 3"},
		{rules.ClearingPath, 0, "on_clear_path attacker 3 target 9 fallen 5 ally true -> pass"},
		{rules.ClearingPath, 1, "on_clear_path attacker 3 target 9 fallen 5 ally true -> True"},
		{rules.ClearingPath, 2, "on_clear_path attacker 3 target 9 fallen 5 ally true -> False"},
	} {
		covered[tc.kind] = true
		traces = nil
		event := rules.Event{Tick: 10, Mission: tc.mission, Hero: rules.Unit{ID: 3}, Enemy: rules.Unit{ID: 9},
			NoHero: tc.kind == rules.Kill || tc.kind == rules.ClearingPath, SkillAtLimit: tc.kind == rules.Experience, Cause: "kill",
			Fallen: rules.Unit{ID: 5}, Ally: true, Party: []rules.Unit{{ID: 3}, {ID: 4}},
			Skill: 4, Spell: "Haste", Healed: 12, Item: "Potion", PutOn: []string{"Sword"}, TakenOff: []string{"Shield"},
			Amount: 7, Worth: 8, Value: 6, Hit: true, Damage: 5, Rolled: 8, HitWorth: 11, Miss: true, Distance: 2,
			HealCost: 5, Spells: []rules.CastSpell{{ID: 6}}, Attacks: func() ([]rules.CastAttack, bool) {
				if tc.kind != rules.Casting {
					t.Fatal("unexpected attack forecast", tc.kind)
				}
				return []rules.CastAttack{{Spell: 6, Target: 9, Lead: true}}, true
			}}
		d := choices.Rules.Decision(tc.kind)
		if answer := d.Decide(event, false); answer != 0 && tc.kind != rules.BeforeDamage {
			d.Trace(event, answer, 12)
		}
		if len(traces) != 1 || traces[0] != "tick 10 practice "+tc.want || len(reports) != 0 {
			t.Fatal(tc.want, traces, reports)
		}
	}
	settingsMod := files(changes.String())
	settingsMod[mod.SettingsName] = lastSetting
	settingsRules, err := Load(makeMods(t, map[string]map[string]string{"practice": settingsMod}), "rom2-ru", nil,
		Options{Report: func(s string) { reports = append(reports, s) }})
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range events {
		if !covered[spec.kind] {
			t.Fatal("missing trace case for", spec.name)
		}
		reports = nil
		var change rules.Change
		settingsRules.Rules.Decision(spec.kind).Decide(rules.Event{Change: &change, Read: func(int32) int32 { return 0 }}, false)
		switch spec.kind {
		case rules.Training, rules.Casting, rules.WalkCasting, rules.Weapon:
			if !change.Set || change.Value != 1 || len(reports) != 0 {
				t.Fatal(spec.name, change, reports)
			}
		case rules.BeforeDamage:
			if change.Set || len(reports) != 1 || !strings.Contains(reports[0], harmOnly) {
				t.Fatal(spec.name, change, reports)
			}
		case rules.ClearingPath:
			if change.Set || len(reports) != 1 || !strings.Contains(reports[0], "return True, False or None without change(...)") {
				t.Fatal(spec.name, change, reports)
			}
		default:
			if change.Set || len(reports) != 1 || !strings.Contains(reports[0], "return nothing") {
				t.Fatal(spec.name, change, reports)
			}
		}
	}
	for _, kind := range []rules.EventKind{rules.WalkCasting, rules.Casting} {
		reports = nil
		d := choices.Rules.Decision(kind)
		if d.Decide(rules.Event{Mission: 2, HealCost: 5}, false) != 0 || len(reports) != 1 || !strings.Contains(reports[0], "expected (spell_id, target_id) or an attack's pick") {
			t.Fatal(kind, reports)
		}
	}
	reports = nil
	const outside = "only in an event of a mission"
	for _, script := range []string{"ui.float_text(0, 'x')\n", "def init(game, settings): ui.float_text(0, 'x')\n"} {
		if _, err := load(script, Options{}); err == nil || !strings.Contains(err.Error(), outside) {
			t.Fatal(script, err)
		}
	}
	for _, register := range []string{"ui.entry('panel','Test',page)", "ui.hud(page)"} {
		r, err := load("def page(v): return ui.float_text(0, 'x')\n"+register+"\n", Options{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Views[0].Fill(modui.View{}); err == nil || !strings.Contains(err.Error(), outside) {
			t.Fatal(register, err)
		}
	}
	rising, err := load(`def show(unit, n):
    return ui.float_text(unit, "+", n, " XP")
def on_experience(e):
    if e.enemy != None: fail("book enemy")
    return show(e.hero, 1)
def on_kill(e):
    if e.attacker != None or e.party != None or e.settings != None: fail("expected None")
    ui.float_text(e.attacker, "absent")
    show(e.target, 27)
    show(e.target, 18)
    ui.float_text(e.target, "!", color=0, side=0, speed=6)
def on_attack_started(e):
    show(e.attacker, e.skill)
def on_attack_finished(e):
    show(e.target, e.hit_worth)
def on_cast(e):
    return show(e.spells[0].targets[0], 5)
def on_walk_cast(e):
    return show(e.spells[0].targets[0], 6)
def on_training(e):
    return show(e.enemy, 3)
def on_weapon(e):
    return show(e.hero, 4)
`, Options{Report: func(s string) { t.Error(s) }})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []rules.EventKind{rules.Experience, rules.Kill, rules.AttackStarted, rules.AttackFinished, rules.Casting, rules.WalkCasting, rules.Training, rules.Weapon} {
		var lines []rules.UnitText
		unit := rules.Unit{MaxHP: 1}
		event := rules.Event{Hero: unit, Texts: &lines, Amount: 27, Spells: []rules.CastSpell{{Targets: []rules.Unit{unit}}}}
		if kind == rules.Experience {
			event.NoEnemy = true
		}
		if kind == rules.Kill {
			event.NoHero = true
		}
		if kind == rules.Training {
			event.Enemy = unit
		}
		rising.Rules.Decision(kind).Decide(event, false)
		if len(lines) == 0 || lines[0].Target != 0 || !lines[0].Text.AutoSide || lines[0].Text.RGB != 0xffffff || lines[0].Text.Rise != 3 {
			t.Fatal(kind, lines)
		}
		if kind == rules.Kill && (len(lines) != 3 || lines[0].Text.Words != "+27 XP" || lines[1].Text.Words != "+18 XP" || lines[2].Text.AutoSide || lines[2].Text.Rise != 6 || lines[2].Text.RGB != 0) {
			t.Fatal(lines)
		}
	}
	// A text of tr is drawn in the player's language, and both languages bound it.
	for base, want := range map[string]string{"rom1-en": "Kept 2", "rom2-ru": "Есть 2"} {
		var refused []string
		said, err := Load(makeMods(t, map[string]map[string]string{"practice": files(`def on_kill(e):
    ui.float_text(e.target, tr("Kept", "Есть"), " ", 2)
def on_training(e):
    ui.float_text(e.hero, tr("x", "123456789012345678901234567890123"))
def page(v):
    return ui.window("W", ui.value("L", tr("Kept", "Есть")))
ui.entry("panel", "Card", page)
def line(v):
    return tr("Kept", "Есть") if v.gold == 0 else "Gold"
ui.hud(line)
`)}), base, nil, Options{Report: func(s string) { refused = append(refused, s) }})
		if err != nil {
			t.Fatal(err)
		}
		var lines []rules.UnitText
		event := rules.Event{Hero: rules.Unit{MaxHP: 1}, Enemy: rules.Unit{MaxHP: 1}, Texts: &lines}
		said.Rules.Decision(rules.Kill).Decide(event, false)
		said.Rules.Decision(rules.Training).Decide(event, false)
		if len(lines) != 1 || lines[0].Text.Words != want || len(refused) != 1 || !strings.Contains(refused[0], "1..32 printable characters, in the words for ru") {
			t.Fatal(base, lines, refused)
		}
		for _, view := range said.Views {
			row, err := view.Fill(modui.View{})
			if view.Place == "hud" {
				if err != nil || row.Kind != "text" || row.Label+" 2" != want {
					t.Fatal(base, row, err)
				}
				if row, err = view.Fill(modui.View{Snapshot: modui.Snapshot{Gold: 1}}); err != nil || row.Label != "Gold" {
					t.Fatal(base, row, err)
				}
			} else if err != nil || len(row.Children) != 1 || len(row.Children[0].Labels) != 1 || row.Children[0].Labels[0]+" 2" != want {
				t.Fatal(base, row, err)
			}
		}
	}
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
		data[mod.SettingsName] = lastSetting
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
	for _, answer := range []string{"True", "False", "None", "1", "fail('stop')"} {
		r, err := load("def on_clear_path(e): return "+answer+"\n", Options{})
		if err != nil {
			t.Fatal(err)
		}
		d := r.Rules.Decision(rules.ClearingPath)
		if d.Calls != 8 || (d.Decide(rules.Event{}, false) == 1) != (answer == "True") {
			t.Fatal(answer)
		}
	}
	// None passes a question back to the mod before, and a real answer ends it.
	for _, after := range []string{"", "load-after=['practice']\n"} {
		other := files("def on_training(e): pass\ndef on_walk_cast(e): pass\ndef on_clear_path(e): pass\n")
		other[mod.ManifestName] = strings.Replace(practiceManifest, "practice", "other", 1) + after
		mods := makeMods(t, map[string]map[string]string{"practice": files(code + "\ndef on_walk_cast(e): return (6, 1)\ndef on_clear_path(e): return True\n"), "other": other})
		res, err := Load(mods, "rom1-en", nil, Options{})
		if err != nil || len(res.Set.Marked().Mods) != 2 || len(res.Providers) != 6 {
			t.Fatal(res.Providers, err)
		}
		d := res.Rules.Decision(rules.Training)
		if d.Mod != res.Ordered[0].Manifest.ID+","+res.Ordered[1].Manifest.ID || after != "" && d.Mod != "practice,other" {
			t.Fatal("the order of the question", d.Mod)
		}
		if d.Decide(rules.Event{Miss: true, Amount: 2}, false) != 50 || res.Rules.Decision(rules.WalkCasting).Decide(rules.Event{}, false) != rules.CastAnswer(6, 1) || res.Rules.Decision(rules.ClearingPath).Decide(rules.Event{}, false) != 1 {
			t.Fatal("None did not pass the question back")
		}
		// The later mod that answers wins, over the one it names in load-after too.
		if after != "" {
			other[EntryName] = "def on_training(e): return 7\ndef on_walk_cast(e): return (7, 1)\ndef on_clear_path(e): return False\n"
			mods = makeMods(t, map[string]map[string]string{"practice": files(code + "\ndef on_walk_cast(e): return (6, 1)\ndef on_clear_path(e): return True\n"), "other": other})
			if res, err = Load(mods, "rom1-en", nil, Options{}); err != nil {
				t.Fatal(err)
			}
			if res.Rules.Decision(rules.Training).Decide(rules.Event{Miss: true, Amount: 2}, false) != 7 || res.Rules.Decision(rules.WalkCasting).Decide(rules.Event{}, false) != rules.CastAnswer(7, 1) || res.Rules.Decision(rules.ClearingPath).Decide(rules.Event{}, false) != 0 {
				t.Fatal("the mod that replaces another did not win")
			}
		}
	}
	chain := func(opt Options, bodies ...string) rules.Rules {
		t.Helper()
		var mods []mod.Entry
		for i, body := range bodies {
			id := string(rune('a' + i))
			mods = append(mods, makeMods(t, map[string]map[string]string{id: {
				mod.ManifestName: "id='" + id + "'\ntitle='Chain'\nversion='1'\napi=2\n",
				mod.SettingsName: "[last]\nscope='mod'\ntype='int'\ndefault=0\nmin=0\nmax=9\n",
				EntryName:        body}})...)
		}
		r, err := Load(mods, "rom1-en", nil, opt)
		if err != nil {
			t.Fatal(err)
		}
		return r.Rules
	}
	for _, tc := range []struct {
		answers []string
		want    int64
		by      int
		faults  int
	}{
		{[]string{"7", "0", "None"}, 0, 2, 0},
		{[]string{"7", "101", "fail('broken')"}, 7, 1, 2},
		{[]string{"fail('never asked')", "5"}, 5, 2, 0},
		{[]string{"None", "None"}, 0, 0, 0},
	} {
		var bodies, faults, traces []string
		for _, answer := range tc.answers {
			bodies = append(bodies, "def on_training(e): return "+answer+"\n")
		}
		d := chain(Options{Report: func(s string) { faults = append(faults, s) }, Trace: func(s string) { traces = append(traces, s) }}, bodies...).Decision(rules.Training)
		by := 0
		event := rules.Event{Amount: 2, By: &by}
		if got := d.Decide(event, false); got != tc.want || by != tc.by || len(faults) != tc.faults {
			t.Fatal(tc.answers, got, by, faults)
		}
		if by == 0 {
			continue
		}
		traces = nil
		d.Trace(event, tc.want, 1)
		d.Reject(event, "refused")
		mine := string(rune('a' + by - 1))
		if len(traces) != 2 || !strings.Contains(traces[0], " "+mine+" on_training") || !strings.Contains(traces[1], " "+mine+" on_training") || len(faults) != tc.faults+1 || !strings.HasPrefix(faults[tc.faults], mine+"/") {
			t.Fatal("the mod that answered", mine, traces, faults)
		}
	}
	// The changes of the mods that passed stand beside the one that answered.
	for _, last := range []string{"30", "None"} {
		var change rules.Change
		asked := chain(Options{}, "def on_training(e): return change('last', 1, "+last+")\n", "def on_training(e): return change('last', 2, None)\n", "def on_training(e): return change('last', 3, None)\n").Decision(rules.Training)
		n := asked.Decide(rules.Event{Change: &change, Read: func(int32) int32 { return 0 }}, false)
		var kept []int32
		for c := &change; c != nil; c = c.Next {
			if c.Set {
				kept = append(kept, c.Field, c.Value)
			}
		}
		if (n == 30) != (last == "30") || !slices.Equal(kept, []int32{0, 1, 1, 2, 2, 3}) {
			t.Fatal("the changes of the mods that passed", n, kept)
		}
	}
}

type wordProbe struct{ *pageProbe }

func (w wordProbe) Open() rules.UnitSource          { return w }
func (wordProbe) ItemWord(ref rules.ItemRef) string { return ref.Word }

func TestItemUsedAndGearChangedFields(t *testing.T) {
	var reports []string
	load := func(script string) Result {
		t.Helper()
		r, err := Load(makeMods(t, map[string]map[string]string{"practice": {
			mod.ManifestName: practiceManifest,
			EntryName:        script,
		}}), "rom1-en", nil, Options{Report: func(s string) { reports = append(reports, s) }})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	units := wordProbe{&pageProbe{pack: 1, size: 1}}
	reports = nil
	run := load(`def on_item_used(e):
    if e.unit.id != 3 or e.healed != 20 or e.mission != 4: fail("numbers")
    if e.item.word != "rock" or e.item.kind != "weapon": fail("item")
def on_gear_changed(e):
    if e.unit.id != 3: fail("gear id")
    if len(e.put_on) != 2: fail("put_on length")
    if e.put_on[1].word != "Shield": fail("put_on word")
    if e.put_on[1].kind != "weapon": fail("put_on kind")
    if len(e.taken_off) != 1 or e.taken_off[0].word != "Ring": fail("taken_off")
    for thing in e.put_on:
        if thing.word != "Sword" and thing.word != "Shield": fail("thing word")
        if thing.kind != "weapon": fail("thing kind")
`)
	run.Rules.Decision(rules.ItemUsed).Decide(rules.Event{Units: units, Hero: rules.Unit{ID: 3}, NoEnemy: true, Item: "rock", Healed: 20, Mission: 4}, false)
	run.Rules.Decision(rules.GearChanged).Decide(rules.Event{Units: units, Hero: rules.Unit{ID: 3}, NoEnemy: true,
		PutOn: []string{"Sword", "Shield"}, TakenOff: []string{"Ring"}}, false)
	if len(reports) != 0 {
		t.Fatal(reports)
	}
	reports = nil
	empty := load(`def on_item_used(e):
    if e.item != None: fail("empty item")
`)
	empty.Rules.Decision(rules.ItemUsed).Decide(rules.Event{Units: units, Hero: rules.Unit{ID: 3}, NoEnemy: true}, false)
	if len(reports) != 0 {
		t.Fatal(reports)
	}
	if _, err := Load(makeMods(t, map[string]map[string]string{"practice": {
		mod.ManifestName: practiceManifest,
		EntryName: `def on_gear_changed(e):
    for thing in e.put_on:
        return thing.nosuch
`,
	}}), "rom1-en", nil, Options{}); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatal("unknown attribute of a thing", err)
	}
}
