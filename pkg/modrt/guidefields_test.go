package modrt

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.starlark.net/starlark"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

type guideTable struct {
	pageProbe
	people  map[uint32]rules.Unit
	ratings rules.Ratings
	book    rules.BookSpell
}

func (g *guideTable) Open() rules.UnitSource { return g }
func (g *guideTable) Party() []uint32        { return []uint32{7} }
func (g *guideTable) Unit(id uint32) (rules.Unit, bool) {
	u, ok := g.people[id]
	return u, ok
}
func (g *guideTable) Family(id uint32) (string, string) {
	if id == 9 {
		return "orc", "orc_bow"
	}
	return "human", ""
}
func (g *guideTable) Number(id uint32, f rules.UnitField) int64 {
	switch f {
	case rules.UnitMage, rules.UnitExperience:
		if id == 9 {
			return 0
		}
	case rules.UnitHired, rules.UnitFlying, rules.UnitSummoned:
		return 0
	case rules.UnitTier:
		if id == 7 {
			return 0
		}
	}
	return int64(f) + 1
}
func (g *guideTable) Ratings(id uint32) rules.Ratings {
	if id == 7 {
		return g.ratings
	}
	return rules.Ratings{}
}
func (g *guideTable) Items(id uint32, worn bool) int {
	if id == 9 {
		return 0
	}
	return g.pageProbe.Items(id, worn)
}
func (g *guideTable) Effects(uint32) []rules.UnitEffect {
	return []rules.UnitEffect{{Word: "Potion", Seconds: 2}}
}
func (g *guideTable) Spell(uint32, int) rules.BookSpell { return g.book }
func (*guideTable) Cell(rules.CellAsk) (rules.CellState, error) {
	return rules.CellState{Passable: true}, nil
}

func (*guideTable) Players() ([]rules.Player, error) { return []rules.Player{{ID: 3, Units: 2}}, nil }

func TestScriptFieldsMatchGuide(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "mods", "MODS.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, chapter, found := strings.Cut(strings.ReplaceAll(string(doc), "\r\n", "\n"), "### Fields in scripts\n")
	if !found {
		t.Fatal("missing field guide")
	}
	chapter, _, _ = strings.Cut(chapter, "\n### ")
	_, table, _ := strings.Cut(chapter, "| Object | Fields |\n|---|---|\n")
	table, _, _ = strings.Cut(table, "\n\n")
	guide := map[string][]string{}
	for _, row := range strings.Split(table, "\n") {
		cells := strings.Split(row, "|")
		if len(cells) != 4 {
			t.Fatal(row)
		}
		key := strings.TrimSpace(cells[1])
		names := strings.Split(strings.ReplaceAll(strings.TrimSpace(cells[2]), "`", ""), ", ")
		slices.Sort(names)
		guide[key] = names
	}
	if !slices.Equal(guide["on_cast"], guide["on_walk_cast"]) {
		t.Fatal("casting fields differ at rest and on the move")
	}
	var script string
	for _, part := range strings.Split(chapter, "```python\n")[1:] {
		body, _, _ := strings.Cut(part, "```")
		script += body
	}
	mods := makeMods(t, map[string]map[string]string{"practice": {"mod.toml": practiceManifest, "main.star": script}})
	for _, tc := range []struct {
		base string
		game rules.SpellGame
		r    rules.Rules
	}{
		{"rom1-en", rules.SpellGameFirst, rules.Default()},
		{"rom2-ru", rules.SpellGameSecond, rules.Default().WithUnflooredSkill()},
	} {
		t.Run(tc.base, func(t *testing.T) {
			checked := map[string]bool{}
			read := func(obj starlark.Value, name string) starlark.Value {
				t.Helper()
				value, err := obj.(starlark.HasAttrs).Attr(name)
				if err != nil || value == nil {
					t.Fatalf("%s.%s: %v", obj.Type(), name, err)
				}
				return value
			}
			check := func(key string, obj starlark.Value, event bool) {
				t.Helper()
				checked[key] = true
				names := slices.Clone(obj.(starlark.HasAttrs).AttrNames())
				slices.Sort(names)
				if !slices.Equal(names, guide[key]) {
					t.Fatalf("%s fields %v, guide %v", key, names, guide[key])
				}
				for _, name := range names {
					if event && (name == "name" || name == "lines") {
						hint := "word"
						if key == "stat" || key == "skill" || key == "player" {
							hint = "id"
						}
						if _, err := obj.(starlark.HasAttrs).Attr(name); err == nil || !strings.Contains(err.Error(), "use "+hint) {
							t.Fatal(key, err)
						}
						continue
					}
					read(obj, name)
				}
			}
			var compare func(string, starlark.Value, starlark.Value)
			compare = func(key string, a, b starlark.Value) {
				t.Helper()
				check(key, a, true)
				check(key, b, false)
				for _, name := range guide[key] {
					if name == "name" || name == "lines" {
						continue
					}
					left, right := read(a, name), read(b, name)
					if list, ok := left.(starlark.Tuple); ok {
						other := right.(starlark.Tuple)
						if len(list) != len(other) {
							t.Fatal(key, name, len(list), len(other))
						}
						child := map[string]string{"stats": "stat", "skills": "skill", "worn": "item", "pack": "item", "effects": "unit effect"}[name]
						if key == "item" {
							child = "item effect"
						}
						for i, v := range list {
							compare(child, v, other[i])
						}
						continue
					}
					if flag, ok := right.(starlark.Bool); ok {
						right = flagValue(bool(flag))
					}
					if left.String() != right.String() {
						t.Errorf("%s.%s: %v, window %v", key, name, left, right)
					}
				}
			}
			row, ok := rules.GameSpellOf(tc.game, 7)
			if !ok {
				t.Fatal("missing spell")
			}
			g := &guideTable{
				pageProbe: pageProbe{pack: 3, size: 1},
				people:    map[uint32]rules.Unit{7: {ID: 7, HP: 42, MaxHP: 70, Mana: 1}, 9: {ID: 9, HP: 5, MaxHP: 8}},
				ratings:   tc.r.HeroRatings(true, [4]int32{10, 11, 12, 13}, [4]int32{20, 21, 22, 23}, [6]int32{0, 7, 8, 9, 10, 11}),
				book:      rules.BookSpell{Word: row.Name, Cost: 1, School: 2, Level: 8, Range: 4},
			}
			for i := range g.ratings.Stats {
				g.ratings.Stats[i].Name = "Stat"
			}
			for i := range g.ratings.Skills {
				g.ratings.Skills[i].Name = "Skill"
			}
			hero, enemy := g.people[7], g.people[9]
			e := rules.Event{Hero: hero, Enemy: enemy, Party: []rules.Unit{hero}, Units: g, Mission: 4, Skill: 2, Hit: true, Damage: 9,
				Spells:  []rules.CastSpell{{ID: 7, Word: row.Name, Cost: 1, School: 2, Level: 8, Range: 4, Attack: true, Targets: []rules.Unit{enemy}}},
				Attacks: func() ([]rules.CastAttack, bool) { return []rules.CastAttack{{Spell: 7, Target: 9}}, true }}
			view := modui.View{Snapshot: modui.Snapshot{Hero: hero, HasHero: true, Units: g, Mission: 4, Gold: 6, Kills: 2,
				Gear: &modui.Gear{Items: []modui.Cell{{Slot: 2, Count: 1, Name: "Blue"}}, Book: []modui.Cell{{ID: 7, Name: "Shown"}}}}}
			v := newView(&view, g, "game", record(starlark.StringDict{}), starlark.NewDict(0))
			p := v.press(&action{}, "buy", 2)
			compare("enchantment", &enchantValue{}, &enchantValue{choiceValue: choiceValue{page: g}})
			compare("choice", &choiceValue{choice: rules.ItemChoice{Word: "Iron"}}, &choiceValue{choice: rules.ItemChoice{Word: "Iron"}, page: g})
			thread := &starlark.Thread{}
			thread.SetLocal("items", rules.UnitSource(g))
			thread.SetLocal("budget", &scriptBudget{remaining: 1 << 10, steps: 1 << 10})
			at, err := starlark.Call(thread, eventEnv["cell"], starlark.Tuple{starlark.MakeInt(3), starlark.MakeInt(4), read(v, "hero")}, nil)
			if err != nil {
				t.Fatal(err)
			}
			check("cell", at, false)
			players, err := starlark.Call(thread, eventEnv["get_players"], nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			check("player", players.(starlark.Tuple)[0], false)
			check("player", &playerValue{}, true)
			check("hire", &hireValue{}, true)
			check("view", v, false)
			check("press", p, false)
			first := func(obj starlark.Value, name string) starlark.Value { return read(obj, name).(starlark.Tuple)[0] }
			if read(p, "view") != v || read(p, "hero") != read(v, "hero") || read(p, "mission").String() != "4" || read(v, "mission").String() != "4" || first(p, "party") != first(v, "party") {
				t.Fatal("press input")
			}
			for _, spec := range events {
				fields := spec.input(e, starlark.None)
				var obj starlark.Value = record(fields)
				if lateFields(spec.kind, e) != nil {
					obj = &lateEvent{fields: record(fields), late: lateFields(spec.kind, e)}
				}
				check(spec.name, obj, true)
				if read(obj, "mission").String() != "4" {
					t.Fatal(spec.name)
				}
				switch spec.kind {
				case rules.Kill:
					u := read(obj, "attacker")
					compare("Unit and hero", u, read(v, "hero"))
					compare("Unit and hero", u, first(p, "party"))
					compare("item", first(u, "worn"), first(v, "items"))
					view.Hero = enemy
					monster := newView(&view, g, "game", starlark.None, starlark.None)
					compare("Unit and hero", read(obj, "target"), read(monster, "hero"))
					view.Hero = hero
				case rules.Casting:
					cast, book := first(obj, "spells"), first(v, "book")
					check("spell in on_cast", cast, true)
					check("spell in v.book", book, false)
					for _, name := range guide["spell in v.book"] {
						if name != "name" && read(cast, name).String() != read(book, name).String() {
							t.Error("spell", name)
						}
					}
					if read(cast, "word") != starlark.String(row.Name) || read(first(cast, "targets"), "kind") != starlark.String("orc") {
						t.Fatal("spell inputs")
					}
					check("attack offer", first(obj, "attacks"), true)
				case rules.Weapon:
					check("hand set", read(obj, "first"), true)
				}
			}
			for key := range guide {
				if !checked[key] {
					t.Errorf("unchecked guide row %s", key)
				}
			}
			run, err := Load(mods, tc.base, nil, Options{Report: func(s string) { t.Error(s) }})
			if err != nil {
				t.Fatal(err)
			}
			var lines []rules.UnitText
			e.Texts = &lines
			for _, kind := range []rules.EventKind{rules.AttackStarted, rules.Kill} {
				run.Rules.Decision(kind).Decide(e, false)
			}
			if len(lines) != 2 || lines[0].Text.Words != "Orc" || lines[1].Text.Words != "2H" {
				t.Fatal(lines)
			}
		})
	}
}
