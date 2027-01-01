package modrt

import (
	"strings"
	"testing"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

func TestCallArguments(t *testing.T) {
	for name := range callRules {
		if _, ok := callShapes[name]; !ok {
			t.Error("no shape for", name)
		}
	}
	// Every call a script is offered, so that a new one without a shape is red.
	var offered []string
	for _, name := range pageCalls {
		if name != "tr" {
			offered = append(offered, "ui."+name)
		}
	}
	for name, v := range eventEnv {
		if _, call := v.(*starlark.Builtin); call && !strings.HasPrefix(name, "@") {
			offered = append(offered, name)
		}
	}
	for _, name := range offered {
		if _, ok := callShapes[name]; !ok {
			t.Error("no shape for the offered call", name)
		}
	}
	for name := range callShapes {
		if _, ok := callRules[name]; !ok {
			t.Error("shape for no call", name)
		}
	}
	builtin := func(name string) starlark.Callable {
		t.Helper()
		var v starlark.Value
		if base, ok := strings.CutPrefix(name, "ui."); ok {
			ui, ok := eventEnv["ui"].(starlark.HasAttrs)
			if !ok {
				t.Fatal("ui is no record")
			}
			var err error
			v, err = ui.Attr(base)
			if err != nil || v == nil {
				t.Fatalf("no built-in %s: %v", name, err)
			}
		} else {
			v = eventEnv[name]
		}
		fn, ok := v.(starlark.Callable)
		if !ok {
			t.Fatalf("%s is no callable", name)
		}
		return fn
	}
	// call runs the real built-in from a script with n positional arguments. A
	// panic means that the count was let through to the work of the call.
	call := func(name string, n int) (err error, panicked bool) {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		place := inDrawing
		for p := callPlace(0); p < callPlaces; p++ {
			if callRules[name].at[p].kind == works {
				place = p
				break
			}
		}
		thread := &starlark.Thread{Name: "shape"}
		thread.SetLocal("place", place)
		thread.SetLocal("budget", &scriptBudget{steps: 1 << 20, remaining: 1 << 20})
		thread.SetLocal("view", &pageContext{lang: "en"})
		idle := modui.Press{State: struct{ rules.Act }{}}
		thread.SetLocal("action", &action{Press: idle, event: true, lang: "en"})
		thread.SetLocal("experience", &experienceCall{})
		thread.SetLocal("eventTexts", &eventTexts{})
		thread.SetLocal("pages", &scriptLimits{depth: 1})
		ints := name == "range" || name == "cell" || name == "get_relation" || name == "set_relation" || name == "spawn_unit"
		words := make([]string, n)
		for i := range words {
			words[i] = "'x'"
			// spawn_unit takes its name first, the other parameters are numbers.
			if ints && (name != "spawn_unit" || i > 0) {
				words[i] = "1"
			}
		}
		src := "f(" + strings.Join(words, ",") + ")\n"
		env := starlark.StringDict{"f": builtin(name)}
		_, err = starlark.ExecFileOptions(&syntax.FileOptions{}, thread, "shape.star", src, env)
		return err, panicked
	}
	refusedCount := func(err error) bool {
		if err == nil {
			return false
		}
		for _, part := range []string{
			"want at most", "arguments, want", "missing argument", "wrong arguments", "needs positional arguments",
			"needs one argument", "needs a key, a value and an answer", "needs a unit and the word",
			"expected a unit and text", "expected a tab page", badPress, "current_action: " + needsAward,
		} {
			if strings.Contains(err.Error(), part) {
				return true
			}
		}
		return false
	}
	for name, shape := range callShapes {
		params, unlimited := shape.parts()
		least := 0
		for _, p := range params {
			if !p.optional {
				least++
			}
		}
		refused := func(n int) {
			if err, panicked := call(name, n); panicked || !refusedCount(err) {
				t.Errorf("%s takes %d positional arguments: error %v, panic %v", name, n, err, panicked)
			}
		}
		taken := func(n int) {
			// current_action answers every wrong argument in the same words.
			if err, panicked := call(name, n); !panicked && name != "current_action" && refusedCount(err) {
				t.Errorf("%s refuses %d positional arguments: %v", name, n, err)
			}
		}
		if !unlimited {
			taken(len(params))
			refused(len(params) + 1)
		}
		taken(least)
		if least > 0 {
			refused(least - 1)
		}
	}

	load := func(files map[string]string) Result {
		t.Helper()
		data := map[string]string{mod.ManifestName: practiceManifest}
		for name, text := range files {
			data[name] = text
		}
		r, err := Load(makeMods(t, map[string]map[string]string{"practice": data}), "rom1-en", nil, Options{})
		if err != nil {
			t.Fatal(files, err)
		}
		return r
	}
	for _, c := range []struct {
		source, fault string
	}{
		{"def helper(a):\n    return a\ndef caller():\n    return helper(1, 2)\n", "helper: too many arguments: at most 1, here 2"},
		{"def helper(a, b):\n    return a\ndef caller():\n    return helper(b=1)\n", "helper: too few arguments: none for a"},
		{"def helper(a, b=1):\n    return a\ndef caller():\n    return helper(1) + helper(1, b=2)\n", ""},
		{"def caller():\n    return pay()\n", "pay: too few arguments: none for sum"},
		{"def caller():\n    return chance()\n", "chance: too few arguments: none for percent"},
		{"def caller():\n    return ui.text('a', 'b')\n", "ui.text: too many arguments: at most 1, here 2"},
		{"load('lib.star', 'helper')\ndef caller():\n    return helper()\n", "helper: too few arguments: none for a"},
		{"def caller():\n    pay = 5\n    return pay(1, 2)\n", ""},
		{"def caller(pay):\n    return pay(1, 2)\n", ""},
		{"def caller():\n    ui.float_text(None)\n", ""},
		{"def c(u):\n    ui.float_text(u, tr(\"a\", \"b\"), 1, \"c\", color=1)\n    ui.value(\"a\", tr(\"b\", \"c\"))\n    ui.value(\"a\", True)\n    spawn_unit(\"orc\", 1, 1, None, None)\n", ""},
		{"def c(u, x):\n    ui.float_text(u, x, x.word, helper(x), len(x))\n    ui.value(x, x)\ndef helper(a):\n    return a\n", ""},
		{"def c(u, sorted):\n    ui.value(\"a\", sorted(u))\n", ""},
		{"def c(u):\n    ui.float_text(u, \"a\", [u])\n", "ui.float_text: argument 3 must be a text or a number, here a list"},
		{"def c(u):\n    ui.float_text(u, True)\n", "argument 2 must be a text or a number, here True or False"},
		{"def c():\n    ui.float_text(5, \"a\")\n", "argument 1 must be a unit, here a number"},
		{"def c(u):\n    ui.float_text(u, \"a\", color=\"red\")\n", "argument color must be a number, here a text"},
		{"def c():\n    return ui.value(\"a\", [1, 2])\n", "ui.value: argument 2 must be a number or a text, here a list"},
		{"def c():\n    return ui.value(\"a\", ui.text(\"b\"))\n", "here a row of a window"},
		{"def c():\n    return ui.value(\"a\", get_players())\n", "here a list"},
		{"def c():\n    return ui.text(5)\n", "ui.text: argument 1 must be a text, here a number"},
		{"def c():\n    spawn_unit(name=\"orc\", x=\"1\", y=1)\n", "spawn_unit: argument x must be a number, here a text"},
		{"def c(u):\n    get_units(near=u, reach=3, owner=None)\n    get_units((1, 2))\n    get_units()\n", ""},
		{"def c(u):\n    remove_unit()\n", "remove_unit: too few arguments: none for unit"},
		{"def c():\n    remove_unit(5)\n", "remove_unit: argument 1 must be a unit, here a number"},
		{"def c(u):\n    deal_damage(u, 5)\n    deal_damage(u, 5, None, \"fire\")\n    deal_damage(u, amount=5, source=u, kind=None)\n", ""},
		{"def c(u):\n    cast_spell(u, \"Heal\", u)\n    cast_spell((1, 2), spell=\"Fire_Ball\", target=(3, 4), power=None)\n", ""},
		{"def c(u):\n    cast_spell(u, \"Heal\")\n", "cast_spell: too few arguments: none for target"},
		{"def c(u):\n    cast_spell(u, u, \"Heal\")\n", "cast_spell: argument 3 must be a unit or a cell (x, y), here a text"},
		{"def c(u):\n    order_unit(u, \"guard\")\n    order_unit(u, \"move\", (1, 2))\n    order_unit(u, order=\"attack\", target=u)\n    order_unit(u, \"none\")\n", ""},
		{"def c(u):\n    order_unit(u)\n", "order_unit: too few arguments: none for order"},
		{"def c(u):\n    order_unit(u, \"move\", u, 1)\n", "order_unit: too many arguments: at most 3, here 4"},
		{"def c(u):\n    order_unit(u, 5, u)\n", "order_unit: argument 2 must be a name in quotes, here a number"},
		{"def c(u):\n    order_unit(u, \"move\", \"x\")\n", "order_unit: argument 3 must be a unit or a cell (x, y), here a text"},
		{"def c(u):\n    deal_damage(u)\n", "deal_damage: too few arguments: none for amount"},
		{"def c(u):\n    deal_damage(u, \"5\")\n", "deal_damage: argument 2 must be a number, here a text"},
		{"def c(u):\n    deal_damage(u, 5, \"fire\")\n", "deal_damage: argument 3 must be a unit, here a text"},
		{"def c():\n    get_units(\"orc\", 3)\n", "get_units: argument 1 must be a unit or a cell (x, y), here a text"},
		{"def c():\n    spawn_unit(tr(\"a\", \"b\"), 1, 1)\n", "argument 1 must be a name in quotes, here a tr text"},
		{"def c():\n    pay(\"5\")\n", "pay: argument 1 must be a number, here a text"},
	} {
		// A mod needs an event or a window to load.
		r := load(map[string]string{EntryName: c.source + "def on_training(e):\n    return None\n", "lib.star": "def helper(a):\n    return a\n"})
		if c.fault == "" {
			if len(r.PageErrors) != 0 {
				t.Errorf("%q: %q", c.source, r.PageErrors)
			}
		} else if len(r.PageErrors) != 1 || !strings.Contains(r.PageErrors[0], c.fault) {
			t.Errorf("%q: %q, want %q", c.source, r.PageErrors, c.fault)
		}
	}
}

// A refusal of the language says what to write instead, and what it names works.
func TestRefusalsSayWhatToWrite(t *testing.T) {
	const pair = "def two():\n    return (1, 2)\n"
	for _, c := range []struct{ body, want string }{
		{"a, b = two()", "write p = f(), then a = p[0] and b = p[1]"},
		{"(a, b) = two()", "write p = f(), then a = p[0] and b = p[1]"},
		{"p = [1]\n    p[0] = 2", "build a new one with a comprehension"},
		{"p = two()\n    if p[0] + p[1] != 3: fail('pair')", ""},
		{"a = [1]\n    b = [2, 3]\n    c = [a[i] if i < len(a) else b[i - len(a)] for i in range(len(a) + len(b))]\n    if len(c) != 3 or c[2] != 3: fail('joined')", ""},
		{"c = [1] + [2]", "to join lists a and b write [a[i] if i < len(a)"},
		{"c = 'a' + 'b'", "texts are not joined: put the number in the text with tr("},
		{"c = 1 + None", "arithmetic needs integers"},
	} {
		var reports []string
		script := pair + "def on_training(e):\n    " + c.body + "\n    return None\n"
		r, err := Load(makeMods(t, map[string]map[string]string{"practice": {mod.ManifestName: practiceManifest, EntryName: script}}), "rom1-en", nil, Options{Report: func(s string) { reports = append(reports, s) }})
		if err == nil {
			r.Rules.Decision(rules.Training).Decide(rules.Event{Hero: rules.Unit{MaxHP: 1}, Enemy: rules.Unit{MaxHP: 1}}, false)
		}
		said := strings.Join(reports, "\n")
		if err != nil {
			said = err.Error()
		}
		if c.want == "" && said != "" || !strings.Contains(said, c.want) {
			t.Errorf("%q: %q, want %q", c.body, said, c.want)
		}
	}
}
