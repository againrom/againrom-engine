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
