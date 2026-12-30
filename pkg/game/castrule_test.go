package game

import (
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestCastRuleFightStaysEqualThroughSaveAndLoad(t *testing.T) {
	load := func(name, base string, options modrt.Options) modrt.Result {
		entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{name})
		if err != nil {
			t.Fatal(err)
		}
		res, err := modrt.Load(entries, base, nil, options)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(ModCheckLines(res), "\n"), "on_cast: "+name+"/main.star:1") {
			t.Fatal("Check omitted", name)
		}
		return res
	}
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		var reports []string
		opt := modrt.Options{Report: func(s string) { reports = append(reports, s) }}
		taught := load("tutor", base, opt).Rules
		tutor, fields := taught.Decision(rules.Casting), taught.LiveFields()
		reserve := load("reserve", base, opt).Rules.Decision(rules.Casting)
		event := rules.Event{Hero: rules.Unit{Mana: 13}, Spells: []rules.CastSpell{
			{ID: 1, Cost: 3, Attack: true, Level: 50, Targets: []rules.Unit{{ID: 5}, {ID: 2, HP: 4}}},
			{ID: 2, Cost: 4, Attack: true, Level: 10, Targets: []rules.Unit{{ID: 3, HP: 9}, {ID: 5, HP: -3}, {ID: 4, HP: 8}}},
		}, Read: func(i int32) int32 { return fields[i].Default }, Attacks: func() ([]rules.CastAttack, bool) {
			return []rules.CastAttack{{Spell: 1, Target: 2, Cost: 3, Level: 50, HP: 4, Damage: 4},
				{Spell: 2, Target: 3, Cost: 4, Level: 10, HP: 9, Damage: 5}, {Spell: 2, Target: 4, Cost: 4, Level: 10, HP: 8, Damage: 5}}, true
		}}
		if tutor.Decide(event, false) != rules.CastAnswer(2, 4) || reserve.Decide(event, false) != rules.CastAnswer(1, 2) {
			t.Fatal(base, "school or reserve", reports)
		}
		event.Hero.Mana--
		if reserve.Decide(event, false) != 0 || len(reports) != 0 {
			t.Fatal(base, "failed to keep ten mana", reports)
		}
		var calls rules.Calls
		for range 3 {
			calls.Ask(rules.Casting, tutor, event)
		}
		if len(reports) != 1 || !strings.Contains(reports[0], "on_cast") || !strings.Contains(reports[0], "call limit") {
			t.Fatal("diagnosis", reports)
		}
	}

	front := func() *FrontEnd {
		f := duelFront(t, 1000, 1, 1)
		f.SetRandomLaunch(42, true, false)
		p := make([]int32, mod.SpellColumns)
		p[1], p[2], p[4], p[6], p[8], p[16], p[17] = 1, 1, 1, 12, 1, 4, 8
		f.Table.Spells = dbCollection{{}, {name: "Dart", params: p}}
		res := load("tutor", "rom1-en", modrt.Options{Report: func(s string) { t.Error(s) }})
		if err := f.SetMods(res.Rules, res.Set, false); err != nil {
			t.Fatal(err)
		}
		return f
	}
	start := func() *FrontEnd {
		f := front()
		party := f.ChargenParty(ui.ChargenResult{Name: "Tutor", Choices: []int{0, 1, 1}, Stats: []int{25, 25, 45, 45}})
		mage := sim.Entity{Book: sim.Spellbook{State: sim.BookPresent}}
		sim.LearnBookSpell(&mage, 1, mapload.SpellRules(f.Table))
		party[0].Book, party[0].KnownSpells, party[0].AutoSpells = mage.Book, mage.KnownSpells, sim.AutoSpells{}
		party[0].SpellbookRestored, party[0].SpellbookPresent = true, true
		if err := f.App("Tutor").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
			t.Fatal(err)
		}
		return f
	}
	a, b := start(), start()
	id := a.live.mission.ids[0]
	enemy := poolEntity(t, a.live.world, 91).ID
	fight := func(cmds []sim.Command) {
		for range 600 {
			events := sim.StepObserved(a.live.world, cmds)
			sim.Step(b.live.world, cmds)
			cmds = nil
			if a.live.world.Hash() != b.live.world.Hash() {
				t.Fatal("players disagree", a.live.world.Tick())
			}
			for _, cast := range events {
				if cast.Caster == id && cast.Target == enemy && cast.Spell == 1 && !cast.Weapon {
					return
				}
			}
		}
		t.Fatal("no book cast")
	}
	// The player's own cast walks into reach and opens the hostilities.
	fight([]sim.Command{sim.Cast(id, enemy, 1)})
	fight([]sim.Command{sim.Attack(id, enemy)})
	raw, _, _ := saveCurrentEffect(t, b)
	b = front()
	open, town, err := b.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if err := b.App("Tutor loaded").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	assertCurrentWorldEqual(t, a.live.world, b.live.world, "tutor")
	fight(nil)
}
