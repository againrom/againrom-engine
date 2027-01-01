package modrt

import (
	"slices"
	"strings"
	"testing"

	"go.starlark.net/starlark"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

func TestScriptCheckNamesCallsSettingsAndMemory(t *testing.T) {
	var registered []string
	for _, name := range pageCalls {
		registered = append(registered, "ui."+name)
	}
	for name, v := range eventEnv {
		if _, call := v.(*starlark.Builtin); call && !strings.HasPrefix(name, "@") {
			registered = append(registered, name)
		}
	}
	for _, name := range registered {
		for place := range callPlaces {
			if r := callRules[name].at[place]; r.kind == undecided || (r.why == "") != (r.kind == works || r.kind == answered || r.kind == byGuide) {
				t.Error("no ruling for", name, "in place", place, r)
			}
		}
	}
	for name := range callRules {
		if !slices.Contains(registered, name) {
			t.Error("a ruling for no call", name)
		}
	}
	load := func(files map[string]string, opt Options) Result {
		t.Helper()
		data := map[string]string{
			mod.ManifestName: practiceManifest,
			mod.StateName:    "[n]\nscope='mission'\ntype='int'\ndefault=0\nmin=0\nmax=5\n[rank]\nscope='hero'\ntype='int'\ndefault=0\nmin=0\nmax=5\n",
			mod.SettingsName: "[show]\nscope='mod'\ntype='bool'\ndefault=true\n[share]\nscope='mod'\ntype='int'\ndefault=1\nmin=0\nmax=9\n" +
				"[mode]\nscope='mod'\ntype='choice'\nchoices=['low','high']\ndefault='low'\n[rule]\nscope='mod'\neditable=false\ntype='int'\ndefault=0\nmin=0\nmax=3\n" +
				"[fixed]\ntype='int'\ndefault=0\nmin=0\nmax=3\n",
		}
		for name, text := range files {
			data[name] = text
		}
		r, err := Load(makeMods(t, map[string]map[string]string{"practice": data}), "rom1-en", nil, opt)
		if err != nil {
			t.Fatal(files, err)
		}
		return r
	}
	event := func(name string) func(string) string {
		return func(line string) string { return "def " + name + "(e):\n    " + line + "\n" }
	}
	fill := func(line string) string {
		return "def page(v):\n    " + line + "\n    return ui.window('W')\nui.entry('panel','W',page)\n"
	}
	press := func(place string) func(string) string {
		return func(line string) string {
			return "def act(p):\n    " + line + "\ndef page(v): return ui.window('W',ui.button('go','Go',on_press=act))\nui.entry('" + place + "','W',page)\n"
		}
	}
	line := func(line string) string { return "def row(v):\n    " + line + "\nui.hud(row)\n" }
	kill, panel, town, options := event("on_kill"), press("panel"), press("town"), press("settings")
	harm, between := event("on_before_damage"), event("on_between_missions")
	for _, c := range []struct {
		in                   func(string) string
		line, fault, warning string
	}{
		{kill, "change('share', 1, None)", "", "tells what happened: return nothing. Remove change(...)"},
		{event("on_clear_path"), "return change('share', 1, True)", "", yesNoAnswer},
		{event("on_training"), "return change('share', 1, None)", "", ""},
		{kill, "enchant_item(e.attacker, e.attacker.worn[0], 'body', 1)", "", ""},
		{kill, "give_experience(e.attacker, 5, skill='fire')", "", ""},
		{fill, "ui.float_text(v.hero, 'x')", "", "ui.text"},
		{fill, "ui.entry('panel','X',page)", "", "ui.entry: " + lateEntry},
		{fill, "change('share', 1, None)", "", "ui.set from a button handler"},
		{panel, "ui.float_text(p.hero, 'x')", "", ""},
		{town, "ui.float_text(p.hero, 'x')", "", "ui.message"},
		{panel, "ui.hud(act)", "", "ui.hud: " + lateEntry},
		{town, "change('share', 1, None)", "", "Here use ui.set"},
		{town, "current_action(p)", awardInWindow, ""},
		{town, "return ui.window('X')", "", "ui.window: " + invalidAnswer},
		{panel, "pay(1)", "", ""},
		{panel, "refuse('x')", "", ""},
		{panel, "set_setting('share', 1)", "", ""},
		{panel, "enchant_item(p.hero, p.hero.worn[0], 'body', 1)", "", ""},
		{options, "pay(1)", "", ""},
		{options, "change('share', 1, None)", "", "Here use ui.set"},
		{panel, "spawn_unit('orc', 1, 1)", "", ""},
		{town, "spawn_unit('orc', 1, 1)", "", "spawn_unit: " + unitInEvent},
		{panel, "remove_unit(p.hero)", "", ""},
		{kill, "remove_unit(e.target)", "", ""},
		{kill, "remove_unit(e.party[0])", "", "remove_unit: a hero of the party is always refused"},
		{town, "remove_unit(p.hero)", "", "remove_unit: " + unitOutEvent},
		{options, "remove_unit(p.hero)", "", "remove_unit: " + unitOutEvent},
		{fill, "remove_unit(v.hero)", "remove_unit: " + outsideAction, ""},
		{harm, "remove_unit(e.target)", "remove_unit: " + harmOnly, ""},
		{between, "remove_unit(e.next)", "remove_unit: " + unitOutEvent, ""},
		{panel, "deal_damage(p.hero, 1)", "", ""},
		{kill, "deal_damage(e.target, 5, source=e.attacker, kind='fire')", "", ""},
		{kill, "deal_damage(e.target, 0)", "deal_damage: amount takes 1 to 32767", ""},
		{kill, "deal_damage(e.target, 5, kind='frost')", `unknown kind "frost"`, ""},
		{town, "deal_damage(p.hero, 1)", "", "deal_damage: " + unitHurtIn},
		{options, "deal_damage(p.hero, 1)", "", "deal_damage: " + unitHurtIn},
		{fill, "deal_damage(v.hero, 1)", "deal_damage: " + outsideAction, ""},
		{harm, "deal_damage(e.target, 1)", "deal_damage: " + harmOnly, ""},
		{between, "deal_damage(e.next, 1)", "deal_damage: " + unitHurtIn, ""},
		{panel, "cast_spell(p.hero, 'Fire_Ball', (1, 1))", "", ""},
		{kill, "cast_spell((1, 1), 'Fire_Arrow', e.target, power=255)", "", ""},
		{kill, "cast_spell(e.attacker, 'Fire_Ball', e.target, 0)", "cast_spell: power takes 1 to 255", ""},
		{kill, "cast_spell(e.attacker, 'Frost', e.target)", `unknown spell "Frost"`, ""},
		{kill, "cast_spell(e.attacker, 'Teleport', (1, 1))", "without a mage at his book", ""},
		{kill, "cast_spell(e.attacker, 'Fire_Arrow', (1, 1))", "Fire_Arrow needs a unit as its target", ""},
		{town, "cast_spell(p.hero, 'Heal', p.hero)", "", "cast_spell: " + spellCastIn},
		{options, "cast_spell(p.hero, 'Heal', p.hero)", "", "cast_spell: " + spellCastIn},
		{fill, "cast_spell(v.hero, 'Heal', v.hero)", "cast_spell: " + outsideAction, ""},
		{harm, "cast_spell(e.target, 'Heal', e.target)", "cast_spell: " + harmOnly, ""},
		{between, "cast_spell(e.next, 'Heal', e.next)", "cast_spell: " + spellCastIn, ""},
		{panel, "order_unit(p.hero, 'guard')", "", ""},
		{kill, "order_unit(e.attacker, 'guard')", "", ""},
		{kill, "order_unit(e.attacker, 'move', (1, 1))", "", ""},
		{kill, "order_unit(e.attacker, 'attack')", "order_unit: attack needs a unit as its target", ""},
		{kill, "order_unit(e.attacker, 'guard', e.target)", "order_unit: guard takes no target", ""},
		{kill, "order_unit(e.attacker, 'attack', (1, 1))", "order_unit: attack needs a unit as its target", ""},
		{kill, "order_unit(e.attacker, 'unknown')", `order_unit: unknown order "unknown"; the orders are`, ""},
		{kill, "word = 'unknown'\n    order_unit(e.attacker, word)", "", ""},
		{town, "order_unit(p.hero, 'guard')", "", "order_unit: " + orderInEvent},
		{options, "order_unit(p.hero, 'guard')", "", "order_unit: " + orderInEvent},
		{fill, "order_unit(v.hero, 'guard')", "order_unit: " + outsideAction, ""},
		{harm, "order_unit(e.target, 'guard')", "order_unit: " + harmOnly, ""},
		{between, "order_unit(e.next, 'guard')", "order_unit: " + orderInEvent, ""},
		{panel, "cell(1, 1)", "", ""},
		{town, "cell(1, 1)", "", "cell: " + cellInTown},
		{kill, "set_relation(3, 1, get_relation(1, get_players()[0].id))", "", ""},
		{panel, "set_relation(3, 1, 'ally')", "", ""},
		{options, "set_relation(3, 1, 'ally')", "", "set_relation: " + sidesInEvent},
		{fill, "set_relation(3, 1, 'ally')", "set_relation: " + outsideAction, ""},
		{panel, "get_relation(1, 3)", "", ""},
		{kill, "chance(50)", "", ""},
		{event("on_experience"), "chance(50)", "", ""},
		{event("on_training"), "return 5 if chance(50) else 0", "", ""},
		{event("on_clear_path"), "return chance(50)", "", ""},
		{harm, "return e.damage // 2 if chance(50) else 'miss'", "", ""},
		{harm, "set_state('n', 1)", "", ""},
		{harm, "modify_state('n', 1)", "", ""},
		{harm, "ui.float_text(e.target, 'x')", "", ""},
		{harm, "pay(1)", "pay: " + harmOnly, ""},
		{harm, "modify_hp(e.target, 1)", "modify_hp: " + harmOnly, ""},
		{harm, "give_experience(e.attacker, 1)", "give_experience: " + harmOnly, ""},
		{harm, "refuse('No')", "refuse: " + harmOnly, ""},
		{harm, "spawn_unit('orc', 1, 1)", "spawn_unit: " + harmOnly, ""},
		{harm, "set_relation(3, 1, 'ally')", "set_relation: " + harmOnly, ""},
		{harm, "set_setting('share', 1)", "set_setting: " + harmOnly, ""},
		{between, "pay(1)", "", ""},
		{between, "enchant_item(e.party[0], e.party[0].worn[0], 'body', 1)", "", ""},
		{between, "set_state('rank', 1, hero=e.party[0])", "", ""},
		{between, "x = e.state.n + (e.next or 0)", "", ""},
		{between, "set_state('n', 1)", memoryOver, ""},
		{between, "modify_state('n', 1)", memoryOver, ""},
		{between, "chance(50)", "", ""},
		{between, "x = has_room(e.party[0], 'axe')", "", ""},
		{between, "print(tr('men', 'люди'), e.mission)", "", ""},
		{between, "ui.float_text(e.party[0], 'x')", "ui.float_text: " + noScreen, ""},
		{between, "cell(1, 1)", "cell: " + mapOver, ""},
		{between, "get_units()", "get_units: " + mapOver, ""},
		{between, "take_item(e.party[0], 'axe', 2)", "", ""},
		{between, "spawn_unit('orc', 1, 1)", "spawn_unit: " + unitInEvent, ""},
		{between, "ui.message('x')", "ui.message: " + noScreen, ""},
		{between, "set_hire(3, open=False)", "", ""},
		{between, "x = get_hires()[0].count + modify_hire(14, -1)", "", ""},
		{between, "set_hire(3, level=2)", "", ""},
		{between, "set_hire(3, level=12)", "set_hire: level is 12. Write a whole number from 1 to 9", ""},
		{between, "n = 0\n    for u in e.party:\n        if n > 0:\n            give_item(u, 'axe', n)\n        n = n + 1", "", ""},
		{between, "n = 0\n    if n > 0:\n        give_item(e.party[0], 'axe', n)\n        set_hire(3, level=n)", "", ""},
		{kill, "x = get_hires()", "get_hires: " + hiresBetween, ""},
		{town, "remove_hire(3)", "remove_hire: " + hiresBetween, ""},
		{panel, "chance(50)", "", ""},
		{fill, "chance(50)", "chance: " + outsideAction, ""},
		{line, "chance(50)", "chance: " + outsideAction, ""},
		{town, "chance(50)", "", ""},
		{options, "chance(50)", "", "chance: " + chanceNowhere},
		{fill, "get_players()", "", ""},
		{kill, "for u in get_units(near=e.target, reach=3): modify_hp(u, -1)", "", ""},
		{fill, "get_units(near=(3, 4), reach=5)", "", ""},
		{panel, "get_units(near=p.hero)", "", ""},
		{town, "get_units()", "", "get_units: " + cellInTown},
		{options, "get_units()", "", "get_units: " + cellInTown},
		{harm, "get_units()", "get_units: " + nearInHarm, ""},
		{fill, "get_units(near=(1, 1), reach=256)", "get_units: reach takes 1 to 255", ""},
		{kill, "take_item(e.attacker, 'axe', 1000)", "", ""},
		{kill, "give_item(e.attacker, 'axe', 0)", "give_item: count takes 1 to 1000", ""},
		{panel, "take_item(p.hero, 'axe', count=1001)", "take_item: count takes 1 to 1000", ""},
		{fill, "take_item(v.hero, 'axe')", "take_item: " + outsideAction, ""},
		{harm, "take_item(e.target, 'axe')", "take_item: " + harmOnly, ""},
		{town, "get_relation(1, 3)", "", "get_relation: " + cellInTown},
		{town, "get_players()", "", "get_players: " + cellInTown},
		{fill, "ui.slider('typo')", "", `ui.slider: "typo" is no setting with a scope`},
		{fill, "ui.number('fixed')", "", `"fixed" is no setting with a scope`},
		{fill, "ui.slider('rule')", "", `only rules change "rule"`},
		{fill, "ui.check('share')", "", "Use ui.slider or ui.number"},
		{fill, "ui.select('mode', ['One'])", "", "a list of 2 labels"},
		{fill, "ui.radio('mode', ['One', 'Two'])", "", ""},
		{fill, "ui.check('show')", "", ""},
		{fill, "ui.slider(v.place)", "", ""},
		{panel, "ui.set('typo', 1)", "", `"typo" is no setting`},
		{panel, "ui.set('share', 10)", "", `"share" takes 0 to 9`},
		{panel, "ui.set('mode', 'high')", "", ""},
		{event("on_training"), "return change('typo', 1, None)", "", `change: "typo" is no setting`},
		{kill, "x = e.state.rank", `state "rank" has scope "hero"`, ""},
		{kill, "x = e.attacker.state.n", "read it as e.state.n", ""},
		{kill, "x = e.state.n + e.attacker.state.rank", "", ""},
		{kill, "x = [u.state.n for u in e.party]", "", ""},
		{fill, "x = v.state.rank", `has scope "hero"`, ""},
		{fill, "h = v.hero; x = h.state.n", "read it as v.state.n", ""},
		{panel, "x = p.view.state.rank", `has scope "hero"`, ""},
		{panel, "x = p.view.hero.state.n", "read it as p.state.n", ""},
		{panel, "x = p.state.n + p.hero.state.rank", "", ""},
	} {
		r := load(map[string]string{EntryName: c.in(c.line)}, Options{})
		for _, half := range []struct {
			lines []string
			want  string
		}{{r.PageErrors, c.fault}, {r.Warnings, c.warning}} {
			if half.want == "" && len(half.lines) == 0 {
				continue
			}
			if half.want == "" || len(half.lines) != 1 || !strings.HasPrefix(half.lines[0], "practice/main.star:2:") || !strings.Contains(half.lines[0], half.want) {
				t.Errorf("%s: %q, want %q", c.line, half.lines, half.want)
			}
		}
	}
	top := map[string]string{mod.ManifestName: practiceManifest, EntryName: "x = chance(50)\ndef on_kill(e): pass\n"}
	if _, err := Load(makeMods(t, map[string]map[string]string{"practice": top}), "rom1-en", nil, Options{}); err == nil || !strings.Contains(err.Error(), "chance: "+outsideAction) {
		t.Fatal("a chance at load", err)
	}
	// A name of the script's own is no call of the game, and a helper's parameter is nobody's event.
	own := load(map[string]string{EntryName: "def change(a): pass\ndef show(e): return e.state.rank\ndef on_kill(e):\n    change(1)\n    show(e.attacker)\n"}, Options{})
	if len(own.PageErrors)+len(own.Warnings) != 0 {
		t.Fatal(own.PageErrors, own.Warnings)
	}
	// A global of the maps is a name of e.state, and a name no file declares is none.
	for name, fault := range map[string]string{"coins": "", "coin": `unknown state "coin"`} {
		r := load(map[string]string{mod.GlobalsFile: "[[global]]\nid = 1\nname = \"coins\"\ninitial = 3\n",
			EntryName: "def on_kill(e):\n    modify_state('" + name + "', e.state.coins + e.state.n)\n"}, Options{})
		if fields := r.Rules.LiveFields(); fields[len(fields)-1].Global != 1 || fields[len(fields)-1].Default != 3 {
			t.Fatal("the global is not the last field", fields)
		}
		if len(r.PageErrors) > 1 || (fault == "") != (len(r.PageErrors) == 0) || fault != "" && !strings.Contains(r.PageErrors[0], fault) {
			t.Fatal(name, r.PageErrors)
		}
	}
	const other = "def on_kill(e): ui.float_text(e.target, 'x')\n"
	const base = "def on_training(e): pass\n"
	for _, c := range []struct {
		source    string
		providers int
		warned    bool
	}{
		{"load('events.star', 'on_kill')\n" + base, 1, true},
		{"load('events.star', _on_kill='on_kill')\non_kill = _on_kill\n" + base, 2, false},
		{"load('events.star', 'on_kill')\ndef on_mission_won(e): on_kill(e)\n", 1, false},
	} {
		r := load(map[string]string{EntryName: c.source, "events.star": other}, Options{})
		if len(r.Providers) != c.providers || len(r.PageErrors) != 0 || c.warned != (len(r.Warnings) == 1) ||
			c.warned && !strings.Contains(r.Warnings[0], "practice/main.star:1:") || c.warned && !strings.Contains(r.Warnings[0], `: on_kill came by load and never runs. Write load("events.star", _on_kill="on_kill")`) {
			t.Fatal(c.source, r.Providers, r.PageErrors, r.Warnings)
		}
	}
	// The game says what the check says, and a skill word pays in an event.
	var reports []string
	var slots []int32
	report := Options{Report: func(s string) { reports = append(reports, s) }}
	paid := load(map[string]string{EntryName: kill("give_experience(e.attacker, 5, skill='fire')\n    give_experience(e.attacker, 5, skill=None)")}, report)
	paid.Rules.Decision(rules.Kill).Decide(rules.Event{Hero: rules.Unit{ID: 1}, Give: func(_ rules.Recipient, _ int64, slot int32) []rules.Gain {
		slots = append(slots, slot)
		return nil
	}}, false)
	if len(reports) != 0 || !slices.Equal(slots, []int32{1, 0}) {
		t.Fatal(slots, reports)
	}
	// Harm goes from mod to mod: 5, 10, 10, 9, 9, and 60, 120, 120, a miss, which
	// the last mod is not asked about. The bad answer to both is one report.
	var chain []mod.Entry
	for i, body := range []string{"return e.damage * 2", "return 'half'", "return e.damage - 1 if e.damage < 99 else 'miss'", "return 1 // 0 if e.damage < 1 else None"} {
		id := string(rune('a' + i))
		chain = append(chain, makeMods(t, map[string]map[string]string{id: {
			mod.ManifestName: "id='" + id + "'\ntitle='Chain'\nversion='1'\napi=2\n",
			EntryName:        "def on_before_damage(e): " + body + "\n"}})...)
	}
	reports = nil
	chained, err := Load(chain, "rom1-en", nil, report)
	if err != nil {
		t.Fatal(err)
	}
	dealt := chained.Rules.Decision(rules.BeforeDamage)
	for harm, want := range map[int64]int64{5: rules.HarmAnswer(9), 60: rules.Missed} {
		if got := dealt.Decide(rules.Event{Damage: harm}, false); got != want {
			t.Fatal("harm", harm, "became", got, "want", want)
		}
	}
	if len(reports) != 1 || !strings.Contains(reports[0], `return the harm as a whole number, "miss" or None`) {
		t.Fatal(reports)
	}
	reports = nil
	typo := load(map[string]string{EntryName: event("on_training")("return change('typo', 1, None)")}, report)
	var change rules.Change
	typo.Rules.Decision(rules.Training).Decide(rules.Event{Change: &change, Read: func(int32) int32 { return 0 }}, false)
	if change.Set || len(reports) != 1 || !strings.Contains(reports[0], `"typo" is no setting with a scope`) {
		t.Fatal(change, reports)
	}
	for line, want := range map[string]string{
		"return change('share', 1, None)": "Here use ui.set", "ui.hud(act)": lateEntry,
		"current_action(p)": awardInWindow, "ui.set('share', 10)": `"share" takes 0 to 9`,
	} {
		view := load(map[string]string{EntryName: panel(line)}, Options{}).Views
		i := slices.IndexFunc(view, func(e modui.Entry) bool { return e.Press != nil })
		row, err := view[i].Fill(modui.View{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = view[i].Press(modui.View{}, row.Children[0], -1, modui.Press{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal(line, err)
		}
	}
	// Only a call that works on a map sends an order, and Game Options send none.
	for _, c := range []struct {
		in         func(string) string
		line, says string
	}{
		{panel, "pay(1)", ""}, {panel, "refuse('No')", "No"}, {panel, "enchant_item(None, None, 'body', 1)", ""},
		{panel, "spawn_unit('orc', 1, 1)", ""}, {panel, "set_relation(3, 1, 'ally')", ""}, {panel, "ui.float_text(p.hero, 'x')", ""},
		{func(line string) string { return "say = ui.float_text\n" + panel(line) }, "say(p.hero, 'x')", ""},
		{panel, "say = ui.float_text\n    say(p.hero, 'x')", ""},
		{options, "spawn_unit('orc', 1, 1)", "mods.act.map"}, {panel, "remove_unit(p.hero)", ""}, {options, "remove_unit(p.hero)", "mods.act.map"},
		{panel, "cast_spell(p.hero, 'Heal', p.hero)", ""}, {options, "cast_spell(p.hero, 'Heal', p.hero)", "mods.act.map"},
		{panel, "order_unit(p.hero, 'guard')", ""}, {options, "order_unit(p.hero, 'guard')", "mods.act.map"},
		{panel, "deal_damage(p.hero, 1)", ""}, {options, "deal_damage(p.hero, 1)", "mods.act.map"}, {options, "set_relation(3, 1, 'ally')", "mods.act.map"},
		{town, "get_units()", "mods.act.map"}, {options, "get_units()", "mods.act.map"},
		{panel, "chance(50)", ""}, {town, "chance(50)", "elsewhere"}, {options, "chance(50)", "mods.act.chance"},
		{options, "pay(1)", "elsewhere"}, {options, "refuse('No')", "elsewhere"},
	} {
		view := load(map[string]string{EntryName: c.in(c.line)}, Options{}).Views
		i := slices.IndexFunc(view, func(e modui.Entry) bool { return e.Press != nil })
		shown := modui.View{Snapshot: modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: 1}}}
		row, err := view[i].Fill(shown)
		if err != nil {
			t.Fatal(err)
		}
		var order modui.PressOrder
		answer, err := view[i].Press(shown, row.Children[0], -1, modui.Press{Order: &order, Unavailable: "elsewhere", Word: func(s string) string { return s }})
		if said := strings.Join(answer.Messages, " "); err != nil || said != c.says || (order.Func == "act") != (c.says == "") {
			t.Fatal(c.line, err, said, order)
		}
	}
}
