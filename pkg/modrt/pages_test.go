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

type pageProbe struct {
	noUnits
	calls, comparisons, size int
	pack                     int64
}

func (u *pageProbe) Open() rules.UnitSource { return u }
func (u *pageProbe) Party() []uint32        { u.calls++; return []uint32{7, 9} }
func (u *pageProbe) Unit(id uint32) (rules.Unit, bool) {
	u.calls++
	return rules.Unit{ID: id}, true
}
func (u *pageProbe) Number(id uint32, f rules.UnitField) int64 {
	u.calls++
	switch f {
	case rules.UnitMage:
		return 1
	}
	return 0
}
func (u *pageProbe) Family(uint32) (string, string) { u.calls++; return "human", "" }
func (u *pageProbe) Ratings(uint32) (r rules.Ratings) {
	u.calls++
	r.Known = true
	for i := range r.Skills {
		r.Skills[i] = rules.Rating{ID: string(rune('a' + i)), Name: "Skill", Value: 1, Limit: 100, Price: 100}
	}
	return r
}
func (u *pageProbe) Effects(uint32) []rules.UnitEffect { u.calls++; return nil }
func (u *pageProbe) Items(_ uint32, worn bool) int {
	u.calls++
	if worn {
		return 2
	}
	return u.size
}
func (u *pageProbe) Item(ref rules.ItemRef) rules.ItemFacts {
	u.calls++
	if ref.Worn {
		place := int32(2)
		if ref.At == 1 || ref.Cell == 25 {
			place = 25
		}
		return rules.ItemFacts{Count: 1, Place: place, Price: 1}
	}
	return rules.ItemFacts{Count: u.pack, Cell: int32(ref.At + 2), Price: 7}
}
func (u *pageProbe) ItemName(rules.ItemRef) string         { u.calls++; return "Blue" }
func (u *pageProbe) ItemWord(rules.ItemRef) string         { u.calls++; return "rock" }
func (u *pageProbe) ItemKind(rules.ItemRef) (string, bool) { u.calls++; return "weapon", true }
func (u *pageProbe) ItemEffects(rules.ItemRef) []rules.ItemEffect {
	u.calls++
	return []rules.ItemEffect{{Word: "body", Number: 5}}
}
func (u *pageProbe) CountItem(_ uint32, word string) (int64, bool) {
	u.calls++
	return 2 + int64(u.size)*u.pack, word == "rock"
}
func (u *pageProbe) HasRoom(_ uint32, word string) (fits, known bool) {
	u.calls++
	return u.pack < 2, word == "rock"
}
func (u *pageProbe) Spell(uint32, int) rules.BookSpell {
	u.calls++
	return rules.BookSpell{Word: "bolt", Cost: 1, School: 2, Level: 3, Range: 4}
}
func (u *pageProbe) WatchItems(_ uint32) func(modui.Units) bool {
	u.calls++
	pack, size := u.pack, u.size
	return func(now modui.Units) bool {
		p := now.(*pageProbe)
		p.comparisons++
		return p.pack != pack || p.size != size
	}
}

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

	delete(dir, "settings.toml")
	dir["main.star"] = `def total(v):
    n = 0
    for group in [v.hero.worn, v.hero.pack]:
        for it in group:
            if it.word == "rock":
                n = n + it.count
    if n != 5 or count_item(v.hero, "rock") != n: fail("count")
    return n

def card(v):
    if v.gold == 0:
        return ui.window("W",ui.button("go","Go"),ui.value("HP", v.hero.hp))
    if v.gold == 2:
        return ui.window("W",ui.item(v.party[1].pack[0]))
    if v.gold == 4:
        return ui.window("W",ui.value("Total", count_item(v.party[1],"rock")))
    if v.gold == 3:
        for it in v.hero.pack:
            if it.name != "Blue" or it.word != "rock" or it.price != 7 or it.count != 3: fail("pack")
        return ui.window("W")
    if v.mission != 8 or v.hero.mage != True or v.hero.hired != False: fail("flags")
    if v.party[0].id != 7 or v.party[1].id != 9: fail("party")
    if len(v.items) != 4 or v.items[0].worn != 2 or v.items[1].worn != 25 or v.items[2].count != 17: fail("order")
    it = v.items[3]
    if it.name != "Blue" or it.count != 3 or it.worn != 0 or it.two_handed != True: fail("cell")
    if it.kind != "weapon" or it.price != 7 or it.word != "rock" or it.effects[0].value != 5: fail("fields")
    s = v.book[0]
    if s.name != "Arrow" or s.word != "bolt" or s.cost != 1 or s.school != 2 or s.level != 3 or s.range != 4: fail("book")
    return ui.window("W", ui.row(ui.item(v.items[3]),ui.item(v.hero.worn[1]),ui.item(v.hero.pack[0])),
        ui.value("Total",total(v)),ui.button("go","Go"))

def line(v):
    if v.gold == 0: return ui.value("HP", v.hero.hp)
    return ui.value("Total", total(v))

def on_press(p):
    if p.view.gold == 0: return ui.message("ok")
    if p.mission != 8 or p.party[1].id != 9 or p.view.party[0].id != p.hero.id: fail("press")
    if total(p.view) != count_item(p.hero,"rock"): fail("press count")
    return ui.message("ok")

ui.entry("panel","Card",card,hero="any")
ui.hud(line)
`
	res, err = Load(makeMods(t, map[string]map[string]string{"m": dir}), "rom1-en", nil, Options{})
	if err != nil || len(res.Views) != 2 || len(res.PageErrors) != 0 {
		t.Fatal(err, res.PageErrors)
	}
	page, line := res.Views[0], res.Views[1]
	probe := &pageProbe{pack: 3, size: 1}
	view.Units, view.Mission = probe, 8
	old, err := page.Fill(view)
	if err != nil || old.Read != nil || probe.calls != 0 {
		t.Fatal("unused page fields", err, probe.calls)
	}
	if _, err := line.Fill(view); err != nil || probe.calls != 0 {
		t.Fatal("unused line fields", err, probe.calls)
	}
	if _, err := page.Press(view, old.Children[0], -1, modui.Press{}); err != nil || probe.calls != 0 {
		t.Fatal("unused press fields", err, probe.calls)
	}
	extra, bag := image.NewRGBA(image.Rect(0, 0, 2, 2)), image.NewRGBA(image.Rect(0, 0, 3, 3))
	gear.Items = []modui.Cell{{Slot: 2}, {Slot: 25, Icon: extra}, {Purse: true, Balance: 17}, {Name: "Blue", Pack: 2, Count: 3, Icon: bag}}
	view.Gold = 1
	got, err = page.Fill(view)
	if err != nil {
		t.Fatal(err)
	}
	for i, icon := range []*image.RGBA{bag, extra, bag} {
		if got.Children[0].Children[i].Cells[0].Icon != icon {
			t.Fatal("wrong picture", i)
		}
	}
	if answer, err := page.Press(view, got.Children[2], -1, modui.Press{}); err != nil || strings.Join(answer.Messages, "") != "ok" {
		t.Fatal(answer, err)
	}
	if row, err := line.Fill(view); err != nil || row.Labels[0] != "5" {
		t.Fatal(row, err)
	}
	view.Gold = 2
	if _, err := page.Fill(view); err == nil || !strings.Contains(err.Error(), "another unit") {
		t.Fatal("foreign picture", err)
	}
	view.Gold = 4
	count, err := page.Fill(view)
	if err != nil || count.Read == nil || count.Read.Changed(probe) {
		t.Fatal("count only", err)
	}
	probe.pack++
	if !count.Read.Changed(probe) {
		t.Fatal("stale count")
	}
	probe.pack--
	probe.calls = 0
	view.Gold, probe.size = 3, 60
	full, err := page.Fill(view)
	if err != nil || full.Read == nil || probe.calls != 182 {
		t.Fatal(err, probe.calls)
	}
	probe.calls, probe.comparisons = 0, 0
	if full.Read.Changed(probe) || probe.calls != 0 || probe.comparisons != 1 {
		t.Fatal("60 cells", probe.calls, probe.comparisons)
	}
	probe.pack++
	if !full.Read.Changed(probe) {
		t.Fatal("missed a changed stack")
	}
	v := newView(&view, probe, "game", starlark.None, starlark.None)
	party, _ := v.Attr("party")
	for i, id := range []uint32{7, 9} {
		if unit, ok := unitFromValue(party.(starlark.Tuple)[i]); !ok || unit.ID != id {
			t.Fatal("recipient", unit)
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
		loaded := false
		for _, base := range []string{"rom1-en", "rom2-ru"} {
			if !mod.Applies(mods[0].Manifest.AppliesTo, base) {
				continue
			}
			res, err := Load(mods, base, nil, Options{})
			if err != nil || len(res.PageErrors) > 0 {
				t.Fatal(dir.Name(), base, err, res.PageErrors)
			}
			loaded = true
		}
		if !loaded {
			t.Fatalf("%s admits neither rom1-en nor rom2-ru", dir.Name())
		}
	}
}

func TestTownRoomCalls(t *testing.T) {
	{
		source := `def on_kill(e):
    if e.target.kind == "ogree" or "woolf" != e.target.type:
        return
    for i in e.attacker.worn:
        if i.word == "Missing":
            fail(i.name)
    key = "dynamic"
    count_item(e.attacker, key)
    count_item(e.attacker, "a" + "b")
    count_item(e.attacker, "Lost")
    if e.target.kind == key or e.attacker.effects[0].word == "Potion":
        return
def on_cast(e):
    spell = e.spells[0]
    if "Wrong" == spell.word:
        fail(spell.name)
def panel(v):
    return ui.window("W", ui.text(v.book[0].name if v.book[0].word != "Oops" else v.items[0].name))
def press(p):
    for item in p.view.items:
        if item.word == "Gone" or item.kind == "weaponn":
            return
    if p.hero.kind == "friend":
        count_item(p.hero,"Gift")
def on_training(e):
    names = [s.name for s in e.hero.skills]
    if e.hero.stats[0].name == "Body":
        return 0
def on_damage(e):
    if e.spell == "Fire_Arow" or e.cause == "fall":
        return
def on_spell_hit(e):
    if e.effect == "Blesss" or e.target.kind == "friend":
        return
`
		files := map[string]string{"mod.toml": practiceManifest, "main.star": source}
		run, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
		if err != nil || len(run.PageErrors) != 0 {
			t.Fatal(err, run.PageErrors)
		}
		issues, warnings := run.CheckPageItems(nil, func(field, word string) bool {
			return field == "kind" && word == "friend" || field == "item" && word == "Gift"
		}, nil, nil)
		want := []struct{ line, message string }{
			{"2", "kind \"ogree\""}, {"2", "type \"woolf\""}, {"5", "item \"Missing\""}, {"6", "use word"}, {"10", "item \"Lost\""},
			{"15", "spell \"Wrong\""}, {"16", "use word"}, {"18", "spell \"Oops\""}, {"21", "item \"Gone\""}, {"21", "item kind \"weaponn\""},
			{"26", "use id"}, {"27", "use id"}, {"30", "spell \"Fire_Arow\""}, {"33", "spell \"Blesss\""},
		}
		if len(issues) != 0 || len(warnings) != len(want) {
			t.Fatal(issues, warnings)
		}
		for i, w := range want {
			if !strings.HasPrefix(warnings[i], "practice/main.star:"+w.line+":") || !strings.Contains(warnings[i], w.message) {
				t.Error(warnings[i], w)
			}
		}
	}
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
    take_item(hero, "Axe", 2)
    give_experience(hero, 1)
    refuse("stop")
def on_press(press):
    modify_skill(press.hero, "mist", 1)
    modify_stat(press.hero, stat="wit", amount=1)
    give_experience(press.hero, 1, skill="rain")
    give_item(press.hero, name="Missing")
    take_item(press.hero, "Absent")
`}
		run, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
		if err != nil {
			t.Fatal(err)
		}
		items, warnings := run.CheckPageItems(nil, func(_, name string) bool { return name == "Axe" }, nil, nil)
		if len(warnings) != 0 {
			t.Fatal(warnings)
		}
		issues := append(run.PageErrors, items...)
		want := []string{"mist", "wit", "rain", "pay", "modify_skill", "modify_stat", "modify_hp",
			"modify_mana", "modify_gold", "give_item", "take_item", "give_experience", "refuse", "Missing", "Absent"}
		if len(issues) != len(want) {
			t.Fatal(issues)
		}
		for i, word := range want {
			if !strings.Contains(issues[i], "practice/main.star:") || !strings.Contains(issues[i], word) ||
				i >= 3 && i < 13 && !strings.Contains(issues[i], outsideAction) {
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
    return ui.window("W",ui.value("Lesson",v.hero.skills[0].fee))
ui.entry("town","W",page)`: "unknown field fee",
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
		same, err := starlark.Call(&starlark.Thread{}, eventEnv[opName(syntax.EQL)], starlark.Tuple{unitFields(nil, view.Hero), unitFields(nil, rules.Unit{ID: id, HP: 2})}, nil)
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
	files = map[string]string{"mod.toml": practiceManifest, "main.star": `load("scripts/deal.star", sell="buy")
DEALS = [sell]
def line(id, do):
    return ui.button(id, id, on_press=do)
def page(v):
    return ui.window("W", line("buy", DEALS[0]), line("ask", ask), ui.list("rest", ["One"]))
def ask(p):
    refuse("no")
def on_press(p):
    ui.message("first")
    take = pay
    take(p.index)
ui.entry("game", "W", page)
ui.entry("town", "W", page)
`, "scripts/deal.star": `def buy(p):
    count(p)
    ui.message(p.view.items[0].name)
def count(p):
    modify_gold(p.hero, -1)
`}
	acts, err := Load(makeMods(t, map[string]map[string]string{"practice": files}), "rom1-en", nil, Options{})
	if err != nil || len(acts.PageErrors) != 0 || acts.Set.Mods[0].StateFree {
		t.Fatal(err, acts.PageErrors)
	}
	if _, warnings := acts.CheckPageItems(nil, nil, nil, nil); len(warnings) != 1 || !strings.Contains(warnings[0], "scripts/deal.star:3") {
		t.Fatal(warnings)
	}
	for body, want := range map[string][2]bool{"set_hire(102, open=True)": {false, true}, "set_hire(id=101, level=2)": {true, false}, "set_hire(e.mission, open=True)": {true, true}, "pass": {}} {
		opens, err := Load(makeMods(t, map[string]map[string]string{"practice": {"mod.toml": practiceManifest, "main.star": "def on_between_missions(e):\n    " + body + "\n"}}), "rom1-en", nil, Options{})
		if got := [2]bool{opens.MaySetHire(101), opens.MaySetHire(102)}; err != nil || got != want || opens.HoldsWords() {
			t.Fatalf("%s: hires 101 and 102 are set: %v, want %v, %v", body, got, want, err)
		}
	}
	knows := acts.Rules.Decision(rules.Pressing).Knows
	for fn, want := range map[drawName]bool{{"scripts/deal.star", "buy"}: true, {"main.star", "on_press"}: true, {"main.star", "ask"}: false,
		{"scripts/deal.star", "count"}: false, {"main.star", "page"}: false, {"main.star", "sell"}: false} {
		if order := (rules.PressOrder{Mod: "practice", Page: "page", File: fn.file, Func: fn.name}); knows(order) != want {
			t.Fatal(fn, want)
		}
	}
	for _, e := range acts.Views {
		var order modui.PressOrder
		press := modui.Press{Unavailable: "unavailable"}
		if e.Place == "game" {
			press.Order = &order
		}
		page, err := e.Fill(view)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.Press(view, page.Children[0], -1, press)
		if err != nil || (len(got.Messages) == 0) != (e.Place == "game") || order.Func != map[string]string{"game": "buy"}[e.Place] {
			t.Fatal(e.Place, got, order, err)
		}
	}
	if pair.Rules.Decision(rules.Pressing).Decide != nil || !pair.Set.Mods[0].StateFree {
		t.Fatal("a page that changes nothing takes orders")
	}
	school, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"school"})
	if err != nil {
		t.Fatal(err)
	}
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"trainer"})
	if err != nil {
		t.Fatal(err)
	}
	view.Units = &pageProbe{}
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
