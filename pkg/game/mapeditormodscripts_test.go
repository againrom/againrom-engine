package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func TestModScriptDraftChecksAndPreviewsWithoutAMap(t *testing.T) {
	x, e := noMapEditor(t)
	dir := filepath.Join(t.TempDir(), "ambush")
	manifest := strings.Replace(editorModManifest, "entry = \"main.star\"\n", "", 1)
	writeFileAll(t, filepath.Join(dir, mod.ManifestName), []byte(manifest))
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	tool, must := editorMCP(t, e)
	h := modHarness{x: x, e: e, dir: dir, tool: tool, must: must}
	const scope = ui.ModScriptsScope
	const key = "main.star.source"
	at := map[string]any{"at": "mod/scripts"}
	must("open", at)
	h.set(t, scope, "new", "")
	if got, ok := h.value(t, scope, key); !ok || got != scriptExample {
		t.Fatalf("example %q", got)
	}
	check := func() map[string]any { return commandReport(t, must("check", at)) }
	if report := check(); report["error"] != nil || report["lines"] == nil {
		t.Fatal(report)
	}
	preview := func() map[string]any {
		r := h.set(t, scope, "preview", "")
		value, ok := r["scripts"].(map[string]any)
		if !ok {
			t.Fatalf("missing preview: %v", r)
		}
		return value
	}
	if p := preview(); p["window"] != "hunt" || p["error"] != nil {
		t.Fatal(p)
	}
	table := x.table
	x.table = forgeTable()
	h.set(t, scope, key, strings.Replace(scriptExample, "v.kills", `find_item("Iron Dagger").price`, 1))
	if p := preview(); p["window"] != "hunt" || p["error"] != nil {
		t.Fatal(p)
	}
	x.table = table
	const hero = `def points(v):
    return ui.window("Health", ui.value("HP", v.hero.hp),ui.button("ok","OK",on_press=ui.close))

ui.entry("hero", "Health", points, hero="any")
`
	h.set(t, scope, key, hero)
	if p := preview(); p["window"] != "points" || p["error"] != nil {
		t.Fatal(p)
	}
	h.set(t, scope, key, strings.Replace(hero, "on_press=ui.close", "on_press=None", 1))
	for _, report := range []map[string]any{check(), preview()} {
		if msg, _ := report["error"].(string); !strings.Contains(msg, "main.star:2") || !strings.Contains(msg, "on_press") {
			t.Fatal(report)
		}
	}
	h.set(t, scope, key, strings.Replace(hero, "v.hero.hp", "v.hero.missing", 1))
	if msg, _ := preview()["error"].(string); !strings.Contains(msg, "main.star:2") {
		t.Fatalf("fill failure: %s", msg)
	}
	if _, err := os.Stat(filepath.Join(dir, mod.EntryName)); !os.IsNotExist(err) || e.Document() != nil {
		t.Fatalf("preview wrote the draft or opened a map: %v", err)
	}
	h.set(t, scope, key, `def show():
    ui.message("no")
def room(v):
    show()
    return ui.room()
ui.entry("town","W",room)
`)
	if msg, _ := check()["error"].(string); !strings.Contains(msg, "main.star:2") || !strings.Contains(msg, "Drawing and loading change nothing.") {
		t.Fatal(msg)
	}
	h.set(t, scope, key, hero+"def points(v):\n    return ui.window('Second')\n")
	if msg, _ := check()["error"].(string); !strings.Contains(msg, "main.star:5") || !strings.Contains(msg, "main.star:1") || !strings.Contains(msg, "points") {
		t.Fatal(msg)
	}
	h.set(t, scope, key, "# draft\ndef (\n")
	if msg, _ := check()["error"].(string); !strings.Contains(msg, "main.star:2:") {
		t.Fatalf("check: %s", msg)
	}
	must("save", map[string]any{"at": "mod"})
	b, err := os.ReadFile(filepath.Join(dir, mod.EntryName))
	if err != nil || string(b) != "# draft\ndef (\n" || mod.Load(dir).Manifest.API != 2 {
		t.Fatalf("saved draft %q: %v", b, err)
	}
	h.set(t, scope, key, hero)
	if p := preview(); p["window"] != "points" || p["error"] != nil {
		t.Fatal(p)
	}
	h.set(t, scope, "new", "")
	if got, _ := h.value(t, scope, "hunt.star.source"); got != scriptExample {
		t.Fatal(got)
	}
	h.set(t, scope, "hunt.star.source", "label = \"Health\"\n")
	h.set(t, scope, key, "load(\"hunt.star\", \"label\")\n"+strings.Replace(hero, "\"HP\"", "label", 1))
	if p := preview(); p["window"] != "points" || p["error"] != nil {
		t.Fatal(p)
	}
	h.set(t, scope, "hunt.star.source", "def (\n")
	if msg, _ := check()["error"].(string); !strings.Contains(msg, "hunt.star:1:") {
		t.Fatal(msg)
	}
}

func TestModScriptUndoAndCheckKeepTheMap(t *testing.T) {
	h := modFieldsMod(t, pagesInstall)
	const scope = ui.ModScriptsScope
	before := string(modelBytes(h.e)())
	h.set(t, scope, "new", "")
	h.must("save", map[string]any{"at": "mod"})
	h.set(t, scope, "main.star.source", "def (\n")
	report := commandReport(t, h.must("check", map[string]any{"at": "mod/scripts"}))
	if msg, _ := report["error"].(string); !strings.Contains(msg, "main.star:1:") {
		t.Fatal(report)
	}
	h.must("undo", map[string]any{})
	if text, _ := h.value(t, scope, "main.star.source"); text != scriptExample {
		t.Fatalf("undo: %q", text)
	}
	h.must("undo", map[string]any{})
	if _, ok := h.value(t, scope, "main.star.source"); ok || h.edits().workspace.Package.Manifest.API != 1 {
		t.Fatal("undo kept the example or the manifest edit")
	}
	if _, windows, err := h.edits().CheckScripts(false); err != nil || len(windows) != 0 {
		t.Fatalf("check after undo past save: %d windows, %v", len(windows), err)
	}
	if string(modelBytes(h.e)()) != before {
		t.Fatal("check or undo changed the map")
	}

	h = modFieldsMod(t, pagesInstall)
	h.set(t, scope, "new", "")
	save := func() { h.must("save", map[string]any{"at": "mod"}) }
	save()
	h.set(t, "package", "title", "New title")
	path := filepath.Join(h.dir, mod.EntryName)
	const outside = "# outside\n" + scriptExample
	writeFileAll(t, path, []byte(outside))
	const key = "main.star.source"
	note := h.x.word("editor.mod.scripts.disk")
	warned := func(report map[string]any) bool {
		lines, _ := report["lines"].([]any)
		return slices.Contains(lines, any(note))
	}
	check := func() map[string]any {
		return commandReport(t, h.must("check", map[string]any{"at": "mod/scripts"}))
	}
	if r := check(); r["error"] != nil || !warned(r) {
		t.Fatal(r)
	}
	if r, _ := h.set(t, scope, "preview", "")["scripts"].(map[string]any); r["window"] != "hunt" || !warned(r) {
		t.Fatal(r)
	}
	save()
	h.must("undo", map[string]any{})
	if text, _ := h.value(t, scope, key); text != outside {
		t.Fatalf("undo of title restored %q", text)
	}
	save()
	if b, err := os.ReadFile(path); err != nil || string(b) != outside || warned(check()) {
		t.Fatalf("outside edit after undo and save: %q, %v", b, err)
	}
	if copies, err := filepath.Glob(path + ".disk-*"); err != nil || len(copies) != 0 {
		t.Fatalf("unchanged script written: %v, %v", copies, err)
	}
	const newer = "# changed again\n" + scriptExample
	writeFileAll(t, path, []byte(newer))
	save()
	h.must("undo", map[string]any{"redo": true})
	if text, _ := h.value(t, scope, key); text != newer {
		t.Fatalf("redo of title restored %q", text)
	}
	h.set(t, scope, key, "def (\n")
	writeFileAll(t, path, []byte("# later\n"))
	if r := check(); r["error"] == nil || !warned(r) {
		t.Fatal(r)
	}
	save()
	copies, err := filepath.Glob(path + ".disk-*")
	if err != nil || len(copies) != 1 || !strings.Contains(h.edits().SaveNote(), filepath.Base(copies[0])) {
		t.Fatalf("outside copy %v, %v, note %q", copies, err, h.edits().SaveNote())
	}
	if b, err := os.ReadFile(copies[0]); err != nil || string(b) != "# later\n" {
		t.Fatalf("outside copy: %q, %v", b, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "def (\n" {
		t.Fatalf("saved script: %q, %v", b, err)
	}
	// Item words are asked in every window, and errors leave the warnings told.
	for _, place := range []string{"shop", "panel"} {
		h.set(t, scope, key, `def deal(p):
    count_item(p.hero, "Lost")
    give_item(p.hero, "Long Swrod")
def room(v):
    ui.float_text(v.hero, "no")
    return ui.window("W", ui.button("go", "Go", on_press=deal))
ui.entry("`+place+`", "W", room)
`)
		report := check()
		msg, _ := report["error"].(string)
		lines, _ := report["lines"].([]any)
		var told []string
		for _, l := range lines {
			if s, _ := l.(string); strings.Contains(s, "main.star:") {
				told = append(told, s)
			}
		}
		if !strings.Contains(msg, "main.star:3:") || !strings.Contains(msg, `unknown item "Long Swrod"`) || len(told) != 2 ||
			!strings.Contains(told[0], `unknown item "Lost"`) || !strings.HasPrefix(told[1], "warning: ") || !strings.Contains(told[1], "main.star:5:") {
			t.Fatal(place, msg, told)
		}
	}
}
