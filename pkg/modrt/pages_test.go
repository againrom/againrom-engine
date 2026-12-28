package modrt

import (
	"image"
	"path/filepath"
	"strings"
	"testing"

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
