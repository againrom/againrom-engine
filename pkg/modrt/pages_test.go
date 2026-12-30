package modrt

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

func TestTheCardExampleShowsOnlyTheBoundHeroesGear(t *testing.T) {
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"card"})
	if err != nil {
		t.Fatal(err)
	}
	figure := image.NewRGBA(image.Rect(0, 0, 160, 240))
	gear := &modui.Gear{Figure: figure,
		Items: []modui.Cell{{Name: "Sword", Slot: 1}, {Name: "Potion", Count: 3}},
		Book:  []modui.Cell{{ID: 4, Name: "Arrow"}}}
	view := modui.View{Snapshot: modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: 7, HP: 2, MaxHP: 20}, Gear: gear, Live: []int32{35, 0}}}
	kinds := func(r modui.Row) string {
		out := []string{}
		for _, c := range r.Children {
			out = append(out, c.Kind)
		}
		return strings.Join(out, " ")
	}
	for base, show := range map[string]string{"rom1-en": "Show", "rom2-ru": "Показывать"} {
		res, err := Load(mods, base, nil, Options{})
		if err != nil {
			t.Fatalf("%s: %v", base, err)
		}
		var page, line modui.Entry
		for _, e := range res.Views {
			switch e.Name {
			case "card":
				page = e
			case "warning":
				line = e
			}
		}
		got, err := page.Fill(view)
		if err != nil {
			t.Fatal(err)
		}
		top := got.Children[0]
		side := top.Children[len(top.Children)-1]
		if kinds(got) != "row" || kinds(top) != "hero row" || top.Children[0].Picture != figure || kinds(side) != "number row row radio row" ||
			side.Children[3].Labels[0] != show || len(side.Children[1].Children) != 1 || side.Children[1].Children[0].Cells[0].Name != "Sword" ||
			side.Children[2].Children[0].Cells[0].ID != 4 || side.Children[4].Children[0].Cells[0].Count != 3 {
			t.Fatalf("%s: %+v", base, got)
		}
		if row, err := line.Fill(view); err != nil || row.Kind != "value" || row.Labels[0] != "2" {
			t.Fatalf("%s: line %+v, %v", base, row, err)
		}
		none, err := line.Fill(modui.View{Snapshot: modui.Snapshot{Live: []int32{35, 0}}})
		if err != nil || none.Kind != "" {
			t.Fatalf("%s: a line without a hero %+v, %v", base, none, err)
		}
	}

	dir := map[string]string{"mod.toml": "id = \"m\"\ntitle = \"M\"\nversion = \"1\"\napi = 2\n", "settings.toml": "[mode]\nscope = \"mod\"\ntype = \"choice\"\nchoices = [\"a\", \"b\"]\ndefault = \"b\"\n",
		"main.star": `def page(v):
    pick = v.local.get("pick", "")
    if pick == "count":
        return ui.window("w", ui.select("mode", ["A"]))
    if pick == "type":
        return ui.window("w", ui.number("mode"))
    if pick == "unit":
        return ui.window("w", ui.hero(v.hero))
    if pick == "id":
        return ui.window("w", ui.hero(v.hero.id))
    if pick == "tabs":
        return ui.window("w", ui.tabs("t", None))
    if pick == "cell":
        return ui.window("w", ui.item("sword"))
    if pick == "twice":
        return ui.window("w", ui.row(ui.radio("mode", ["A", "B"])), ui.select("mode", ["A", "B"]))
    return ui.window("w", ui.row(ui.field("pick", "Name"), ui.tip(ui.radio("mode", ["A", "B"]), "h")))
ui.entry("panel", "w", page)
`}
	res, err := Load(makeMods(t, map[string]map[string]string{"m": dir}), "rom1-en", nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := res.Views[0].Fill(modui.View{})
	if err != nil {
		t.Fatal(err)
	}
	if c := got.Children[0].Children; c[0].Kind != "field" || c[1].Kind != "radio" || c[1].Hint != "h" || c[1].Value != 1 || strings.Join(c[1].Labels, " ") != "A B" {
		t.Fatalf("%+v", c)
	}
	for pick, want := range map[string]string{
		"count": "list of 2 labels", "type": "wrong type", "unit": "v.hero",
		"id":   "hero: expected v.hero of an entry with hero",
		"cell": "v.items", "tabs": "tab page", "twice": "duplicate control ID",
	} {
		input := modui.View{Texts: map[string]string{"pick": pick}}
		if pick == "id" {
			input.Snapshot = modui.Snapshot{HasHero: true, Hero: view.Hero}
		}
		_, err := res.Views[0].Fill(input)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", pick, err, want)
		}
	}
}

func TestScriptDefinitionOrder(t *testing.T) {
	for _, c := range []struct{ source, problem string }{
		{`ui.entry("town","W",later)
def later(v):
    return ui.window("W")`, ""},
		{`def title():
    return "W"
ui.entry("town",title(),later)
def later(v):
    return ui.window(title())`, ""},
		{`"Pages"
load("scripts/help.star","word")
ui.entry("town",label(),later)
def label(value=-1, caption="W", ok=True, off=False, empty=None, count=2):
    return caption
def later(v):
    return ui.window(word())`, ""},
		{`ui.entry("town","W",later)
def later(v):
    return ui.window(word())
load("scripts/help.star","word")`, ""},
		{`TEXT="W"
def title(text=TEXT):
    return text
ui.entry("town",title(),later)
def later(v):
    return ui.window(title())`, ""},
		{`ui.entry("town",TEXT,later)
TEXT="W"
def later(v):
    return ui.window(TEXT)`, "main.star:1: global variable TEXT referenced before assignment; define TEXT above this line, or load it from another file"},
		{`TEXT="W"
caption=title()
def title(text=TEXT):
    return text`, "main.star:2: global variable title referenced before assignment; define title above this line, or load it from another file"},
		{`ui.entry("town","W",later)
def later(v):
    fail("broken")`, "main.star:3: broken"},
		{`def later(v):
    return ui.window("W")
ui.entry("town","W",later)
def later(v):
    return ui.window("X")`, "main.star:4: function later already defined at main.star:1"},
	} {
		files := map[string]string{"mod.toml": practiceManifest, "main.star": c.source + "\n", "scripts/help.star": `value=make()
def make():
    return "W"
def word():
    return value
`}
		res, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
		if err == nil {
			if len(res.Views) != 1 || len(res.PageErrors) != 0 {
				t.Fatal(c.source, res.PageErrors)
			}
			var page modui.Row
			page, err = res.Views[0].Fill(modui.View{})
			if err == nil && page.Label != "W" {
				t.Fatal(c.source, page)
			}
		}
		if c.problem == "" {
			if err != nil {
				t.Fatal(c.source, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), c.problem) {
			t.Fatal(c.source, err)
		}
	}
	root := filepath.Join("..", "..", "docs", "mods", "examples")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range entries {
		if !dir.IsDir() {
			continue
		}
		mods, err := mod.Resolve(root, []string{dir.Name()})
		if err != nil {
			t.Fatal(dir.Name(), err)
		}
		for _, base := range []string{"rom1-en", "rom2-ru"} {
			res, err := Load(mods, base, nil, Options{})
			if err != nil || len(res.PageErrors) > 0 {
				t.Fatal(dir.Name(), base, err, res.PageErrors)
			}
		}
	}
}

func TestTownRoomCalls(t *testing.T) {
	{
		files := map[string]string{"mod.toml": practiceManifest, "main.star": `ui.entry("town","W",room)
def room(view):
    draw(view.hero)
    return ui.room()
def draw(hero):
    charge = pay
    charge(1)
    modify_skill(hero, "fire", 1)
    modify_stat(hero, "body", 1)
    modify_hp(hero, 1)
    modify_mana(hero, 1)
    modify_gold(hero, 1)
    give_item(hero, "Axe")
    give_experience(hero, 1)
    refuse("stop")
def on_press(press):
    modify_skill(press.hero, "mist", 1)
    modify_stat(press.hero, stat="wit", amount=1)
    give_experience(press.hero, 1, skill="rain")
    give_item(press.hero, name="Missing")
`}
		run, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
		if err != nil {
			t.Fatal(err)
		}
		issues := append(run.PageErrors, run.CheckPageItems(func(name string) bool { return name == "Axe" })...)
		want := []string{"mist", "wit", "rain", "pay", "modify_skill", "modify_stat", "modify_hp",
			"modify_mana", "modify_gold", "give_item", "give_experience", "refuse", "Missing"}
		if len(issues) != len(want) {
			t.Fatal(issues)
		}
		for i, word := range want {
			if !strings.Contains(issues[i], "practice/main.star:") || !strings.Contains(issues[i], word) ||
				i >= 3 && i < 12 && !strings.Contains(issues[i], outsideAction) {
				t.Fatal(word, issues)
			}
		}
		answer, err := run.Views[0].Press(modui.View{}, modui.Row{ID: "test"}, -1, modui.Press{Unavailable: "unavailable"})
		if err != nil || strings.Join(answer.Messages, "") != "unavailable" {
			t.Fatal(answer, err)
		}
	}
	for _, c := range []struct{ body, want string }{
		{`ui.room(ui.panel((0,0),(108,108),ui.tip(ui.row(ui.text("hi",tip="child")),"row")),pack=True)`, ""},
		{`ui.room(ui.panel((0,0),(107,108)))`, "at least 108x108"},
		{`ui.room(ui.panel((357,0),(108,108)))`, "inside 464x480"},
		{`ui.room([ui.panel((0,0),(108,108)) for i in range(9)])`, "at most 8 panels"},
		{`ui.room(commands=[ui.button("go",1,on_press=ui.close) for i in range(5)])`, "at most 4 commands"},
		{`ui.room(ui.panel((0,0),(200,108),[ui.button("go",1,on_press=ui.close) for i in range(65)]))`, "at most 64 controls"},
		{`ui.room(ui.panel((0,0),(200,108),ui.button("go",1,on_press=ui.close)),commands=[ui.button("go",2,on_press=ui.close)])`, "duplicate control ID"},
		{`ui.window("w",ui.tip(ui.button("go",1,tip="a",on_press=ui.close),"b"))`, "ui.tip and tip= on one element"},
		{`helper()`, outsideAction},
		{`hudHelper()`, outsideAction},
		{`ui.message("no")`, outsideAction},
		{`ui.window("w",ui.list("skills",["A"],on_press=None))`, badPress},
		{`ui.close()`, outsideAction},
		{`ui.open(room)`, outsideAction},
		{`ui.set("show", True)`, outsideAction},
		{`ui.reset()`, outsideAction},
		{`ui.swap()`, outsideAction},
		{`ui.take(1)`, outsideAction},
		{`fail("broken page")`, "broken page"},
	} {
		files := map[string]string{"mod.toml": practiceManifest}
		before := ""
		register := `ui.entry("town","Hello",room,at=(0,0),town="kaarg")`
		switch c.body {
		case "helper()":
			files["scripts/help.star"] = "def helper():\n    ui.message(\"no\")\n"
			before = `load("scripts/help.star","helper")`
		case "hudHelper()":
			files["scripts/help.star"] = "def hudHelper():\n    leave = ui.close\n    leave()\n"
			before = `load("scripts/help.star","hudHelper")`
			register = "ui.hud(room)"
		}
		body := "return " + c.body
		if c.body == "ui.close()" {
			body = `ui.close()
    return ui.window("W")`
		}
		files["main.star"] = before + `
def room(v):
    ` + body + "\n" + register + "\n"
		res, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
		if err != nil {
			t.Fatalf("%s: %v", c.body, err)
		}
		if c.want == outsideAction || c.want == badPress || c.want == "ui.tip and tip= on one element" {
			file := "main.star:3"
			switch c.body {
			case "helper()":
				file = "scripts/help.star:2"
			case "hudHelper()":
				file = "scripts/help.star:3"
			}
			if len(res.PageErrors) != 1 || !strings.Contains(res.PageErrors[0], file) || !strings.Contains(res.PageErrors[0], c.want) {
				t.Fatalf("%s: %v", c.body, res.PageErrors)
			}
		} else if len(res.PageErrors) > 0 {
			t.Fatal(res.PageErrors)
		}
		row, err := res.Views[0].Fill(modui.View{})
		if c.want == "" {
			if err != nil || row.Kind != "room" || !row.Pack {
				t.Fatalf("%s: %+v %v", c.body, row, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v, want %s", c.body, err, c.want)
		}
	}
	for source, want := range map[string]string{
		`def page(v):
    return ui.window("W",ui.value("Lesson",v.hero.skills[0].price))
ui.entry("town","W",page)`: "unknown field price",
		`def page(v):
    return ui.window("W",ui.button("go","Go",style="stone"))
ui.entry("town","W",page)`: "stone",
		`STYLE="broken"
def page(v):
    return ui.window("W",ui.button("go","Go",style=STYLE))
ui.entry("town","W",page)`: "broken",
		`def page(v):
    return ui.room()
ui.entry("town","W",page,style="gold")`: "gold",
		`def page(v):
    return ui.window("W")
ui.entry("shop","W",page,style="plate")`: "style needs a town entry",
		`ui.message("no")`: outsideAction,
		`ui.close()`:       outsideAction,
		"def page(v):\n    return ui.room()\nui.entry(\"town\",\"W\",page,at=(561,0))": "outside 640x480",
	} {
		files := map[string]string{"mod.toml": practiceManifest, "main.star": source + "\n"}
		if _, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", source, err)
		}
	}
	for _, c := range []struct{ arg, want string }{
		{"", noPress}, {",on_press=None", badPress}, {",on_press=True", badPress}, {",on_press=2", badPress},
		{`,on_press="press"`, badPress}, {",on_press=wrong", badPress}, {",on_press=optional", badPress},
		{",on_press=ui.message", badPress}, {",on_press=factory()", badPress},
	} {
		files := map[string]string{"mod.toml": practiceManifest, "main.star": `load("scripts/help.star","make")
def room(v):
    return ui.window("W",make())
ui.entry("town","W",room)
`, "scripts/help.star": `def make():
    button=ui.button
    return button("go","Go"` + c.arg + `)
def wrong(a,b):
    pass
def optional(a=None):
    pass
def factory():
    return ui.close
`}
		res, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
		if err != nil || len(res.PageErrors) != 1 || !strings.Contains(res.PageErrors[0], "practice/scripts/help.star:3") || !strings.Contains(res.PageErrors[0], c.want) {
			t.Fatal(c.arg, err, res.PageErrors)
		}
		row, err := res.Views[0].Fill(modui.View{})
		if err == nil && c.arg == "" {
			_, err = res.Views[0].Press(modui.View{}, row.Children[0], -1, modui.Press{})
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatal(c.arg, err)
		}
	}
	files := map[string]string{"mod.toml": practiceManifest, "main.star": `def room(v):
    return ui.window("W",ui.list("skill",["First",(tr("Sword","Меч"),3)],on_press=pick),ui.button("go","Go",style="frame",on_press=ui.close),ui.button("up",1,line=2,style="plate"),ui.button("ok","OK",style="button",on_press=broken))
def pick(p):
    if p.index == 1 and p.id == "skill" and p.hero == p.view.hero:
        ui.message("picked")
def on_press(p):
    if p.hero == p.view.hero:
        ui.message("ok")
    if p.id == "bare":
        ui.close()
    if p.id == "returned":
        return ui.close()
    if p.id == "chain":
        ui.open(room)
        ui.swap()
        ui.take(2)
        ui.reset()
        return ui.close()
    if p.id == "many":
        for i in range(64):
            ui.close()
    if p.id == "wrong":
        ui.close()
        return ui.window("W")
    if p.id == "bad":
        ui.close()
        fail("after the message")
ui.entry("town","W",room,style="plate")
ui.entry("game","W",room)
load("scripts/action.star","broken")
`, "scripts/action.star": `def broken(p):
    ui.message("lost")
    fail("own error")
`}
	res, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	view := modui.View{Snapshot: modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: 1}}}
	if len(res.PageErrors) != 0 {
		t.Fatal(res.PageErrors)
	}
	if len(res.Views) != 2 || res.Views[0].Place != "town" || res.Views[0].Style != "plate" || res.Views[1].Place != "game" {
		t.Fatal(res.Views)
	}
	for _, e := range res.Views {
		row, err := e.Fill(view)
		if err != nil || len(row.Children) != 4 {
			t.Fatal(row, err)
		}
		list := row.Children[0]
		if got, err := e.Press(view, list, 1, modui.Press{}); err != nil || strings.Join(got.Messages, "") != "picked" {
			t.Fatal(got, err)
		}
		if got, err := e.Press(view, row.Children[1], -1, modui.Press{}); err != nil || len(got.Messages) != 0 || len(got.Children) != 1 || got.Children[0].Kind != "close" {
			t.Fatal(got, err)
		}
		if got, err := e.Press(view, row.Children[2], -1, modui.Press{}); err != nil || strings.Join(got.Messages, "") != "ok" {
			t.Fatal(got, err)
		}
		if got, err := e.Press(view, row.Children[3], -1, modui.Press{}); err == nil || strings.Join(got.Messages, "") != "lost" || !strings.Contains(err.Error(), "scripts/action.star:3: own error") || strings.Contains(err.Error(), "on_press") {
			t.Fatal(got, err)
		}
		if len(list.Labels) != 2 || list.Labels[1] != "Sword" || len(list.Values) != 2 || list.Values[0] != "" || list.Values[1] != "3" || row.Children[1].Style != "frame" || row.Children[2].Style != "plate" || row.Children[3].Style != "button" {
			t.Fatal(row)
		}
	}
	press := func(v modui.View, id string, i int) (modui.Row, error) {
		return res.Views[0].Press(v, modui.Row{ID: id}, i, modui.Press{})
	}
	if row, err := press(view, "yes", -1); err != nil || strings.Join(row.Messages, "") != "ok" {
		t.Fatal(row, err)
	}
	for id, want := range map[string]string{"bare": "close", "returned": "close", "chain": "open swap take reset close"} {
		row, err := press(view, id, -1)
		var calls []string
		for _, c := range row.Children {
			calls = append(calls, c.Kind)
		}
		if err != nil || strings.Join(calls, " ") != want || id == "chain" && row.Children[0].ID != "room" {
			t.Fatal(id, row, err)
		}
	}
	// What stands above the failing line counts.
	for id, want := range map[string]string{"bad": "after the message", "wrong": "expected None", "many": "at most 64 acting calls"} {
		if row, err := press(view, id, -1); err == nil || len(row.Children) == 0 || row.Children[0].Kind != "close" || !strings.Contains(err.Error(), want) {
			t.Fatal(id, row, err)
		}
	}
	for _, id := range []uint32{1, 2} {
		same, err := starlark.Call(&starlark.Thread{}, eventEnv[opName(syntax.EQL)], starlark.Tuple{unitFields(view.Hero), unitFields(rules.Unit{ID: id, HP: 2})}, nil)
		if err != nil || same != starlark.Bool(id == 1) {
			t.Fatal(id, same, err)
		}
	}
	files = map[string]string{"mod.toml": practiceManifest, "main.star": `ui.entry("town","A",first)
ui.entry("town","B",second)
def first(v):
    return ui.window("A",ui.button("go","Go",on_press=ui.close),ui.list("pick",["One"]))
def second(v):
    return ui.window("B",ui.button("go","Go",on_press=answer))
def answer(p):
    ui.message("B")
`}
	pair, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
	if err != nil || len(pair.PageErrors) != 0 || len(pair.Views) != 2 {
		t.Fatal(err, pair.PageErrors)
	}
	first, err := pair.Views[0].Fill(view)
	if err != nil {
		t.Fatal(err)
	}
	second, err := pair.Views[1].Fill(view)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pair.Views[0].Press(view, first.Children[0], -1, modui.Press{}); err != nil || len(got.Children) != 1 || got.Children[0].Kind != "close" {
		t.Fatal(got, err)
	}
	if got, err := pair.Views[0].Press(view, first.Children[1], 0, modui.Press{}); err != nil || len(got.Children)+len(got.Messages) != 0 {
		t.Fatal(got, err)
	}
	if got, err := pair.Views[1].Press(view, second.Children[0], -1, modui.Press{}); err != nil || strings.Join(got.Messages, "") != "B" {
		t.Fatal(got, err)
	}
	school, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"school"})
	if err != nil {
		t.Fatal(err)
	}
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"trainer"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range view.Skills {
		view.Skills[i] = modui.Rating{ID: string(rune('a' + i)), Name: "Skill", Value: 1, Limit: 100, Price: 100}
	}
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		lessons, err := Load(school, base, nil, Options{})
		if err != nil || len(lessons.PageErrors) != 0 || len(lessons.Views) != 2 {
			t.Fatal(base, lessons.PageErrors, err)
		}
		for _, room := range lessons.Views {
			page, err := room.Fill(view)
			if err != nil || page.Kind != "room" || !page.Book {
				t.Fatal(page, err)
			}
			if room.Name == "school_room" && page.Children[0].Children[1].Children[1].Label != "220" {
				t.Fatal(page)
			}
		}
		res, err := Load(mods, base, nil, Options{})
		if err != nil || len(res.PageErrors) != 0 || len(res.Views) != 1 {
			t.Fatal(base, err, res.PageErrors)
		}
		e := res.Views[0]
		row, err := e.Fill(view)
		if err != nil || row.Kind != "room" || !row.Book || !row.Pack || len(row.Children) != 5 {
			t.Fatal(base, err, row.Kind)
		}
		if got, err := e.Press(view, row.Children[2], -1, modui.Press{}); err != nil || len(got.Messages) != 1 {
			t.Fatal(got, err)
		}
		skill := row.Children[0].Children[1].Children[1]
		if skill.Label != "100" {
			t.Fatal(skill)
		}
		if row, err := e.Press(view, skill, -1, modui.Press{}); err != nil || strings.Join(row.Messages, "") != "Skill" {
			t.Fatal(base, err, row)
		}
	}
}
