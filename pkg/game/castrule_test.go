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

func loadCastExample(t *testing.T, name, base, event string, options modrt.Options) modrt.Result {
	t.Helper()
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{name})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(entries, base, nil, options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(ModCheckLines(res), "\n"), event+": "+name+"/main.star:1") {
		t.Fatal("Check omitted", name)
	}
	return res
}

func startCastExample(t *testing.T, f *FrontEnd, name string, spell uint16) *FrontEnd {
	t.Helper()
	party := f.ChargenParty(ui.ChargenResult{Name: name, Choices: []int{0, 1, 1}, Stats: []int{25, 25, 45, 45}})
	mage := sim.Entity{Book: sim.Spellbook{State: sim.BookPresent}}
	sim.LearnBookSpell(&mage, spell, mapload.SpellRules(f.Table))
	party[0].Book, party[0].KnownSpells, party[0].AutoSpells = mage.Book, mage.KnownSpells, sim.AutoSpells{}
	party[0].SpellbookRestored, party[0].SpellbookPresent = true, true
	if err := f.App(name).OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestMarchHealsAndResumesAfterLoad(t *testing.T) {
	load := func(base string) modrt.Result {
		return loadCastExample(t, "march", base, "on_walk_cast", modrt.Options{Report: func(s string) { t.Error(s) }})
	}
	var walk int32 = -1
	for _, base := range []string{"rom2-ru", "rom1-en"} {
		res := load(base)
		book := false
		for _, page := range res.Views {
			if page.Place == "book" && page.Hero == "mage" {
				book = true
			}
		}
		if !book || len(res.PageErrors) != 0 {
			t.Fatal(base, "mage page", res.PageErrors)
		}
		fields := res.Rules.LiveFields()
		walk = -1
		for i, field := range fields {
			if field.Hero && field.Key == "walk" && field.Default == 0 {
				walk = int32(i)
			}
		}
		d := res.Rules.Decision(rules.WalkCasting)
		if walk < 0 || d.Calls != 8 || d.Decide == nil {
			t.Fatal(base, fields, d.Calls)
		}
		patient := []rules.Unit{{ID: 9, HP: 59, MaxHP: 100}}
		event := rules.Event{Spells: []rules.CastSpell{
			{ID: 1, Word: "Haste", Targets: []rules.Unit{{ID: 7}}},
			{ID: 2, Word: "Heal", Targets: patient},
		}, Read: func(field int32) int32 { return fields[field].Default }}
		if d.Decide(event, false) != 0 {
			t.Fatal(base, "march started without consent")
		}
		event.Read = func(field int32) int32 {
			if field == walk {
				return 1
			}
			return fields[field].Default
		}
		if d.Decide(event, false) != rules.CastAnswer(2, 9) {
			t.Fatal(base, "missed the patient")
		}
		patient[0].HP++
		if d.Decide(event, false) != rules.CastAnswer(1, 7) {
			t.Fatal(base, "expected Haste at the threshold")
		}
	}

	const heal = 6
	front := func() *FrontEnd {
		f := duelFront(t, 1000, 1, 1)
		f.SetRandomLaunch(42, true, false)
		rows := make(dbCollection, heal+1)
		for i := 1; i <= heal; i++ {
			rows[i].params = make([]int32, mod.SpellColumns)
		}
		rows[heal].name = "Heal"
		p := rows[heal].params
		p[1], p[2], p[4], p[6], p[8], p[16], p[17], p[18] = 1, 5, 1, 6, 1, 4, 8, 1
		f.Table.Spells = rows
		res := load("rom1-en")
		if err := f.SetMods(res.Rules, res.Set, false); err != nil {
			t.Fatal(err)
		}
		return f
	}
	start := func() *FrontEnd { return startCastExample(t, front(), "March", heal) }
	a, b := start(), start()
	id := a.live.mission.ids[0]
	mage := generatedCampaignEntity(t, a, id)
	goal := sim.CellPoint{X: 17, Y: 22}
	if mage.X < 20 {
		goal.X = 22
	}
	cmds := []sim.Command{sim.SetHeroSetting(mage.Owner, id, walk, 1), sim.Autocast(id, heal),
		sim.Damage(id, mage.HP*2/3), sim.MoveTo(id, goal)}
	loaded, released := false, false
	for range 1000 {
		events := sim.StepObserved(a.live.world, cmds)
		sim.Step(b.live.world, cmds)
		cmds = nil
		if a.live.world.Hash() != b.live.world.Hash() {
			t.Fatal("players disagree", a.live.world.Tick())
		}
		m := generatedCampaignEntity(t, a, id)
		if !loaded {
			if cast, _, ok := b.live.world.CastWindUp(id); !ok || cast.Spell != heal {
				continue
			}
			if !m.HasTarget || m.TargetX != goal.X || m.TargetY != goal.Y || m.Transit != 0 || m.X == mage.X && m.Y == mage.Y {
				t.Fatal("heal did not start between steps")
			}
			raw, _, _ := saveCurrentEffect(t, b)
			b = front()
			open, town, err := b.RestoreOriginal(raw)
			if err != nil || town {
				t.Fatal("LOAD", town, err)
			}
			if err := b.App("March loaded").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			assertCurrentWorldEqual(t, a.live.world, b.live.world, "march")
			if cast, _, ok := b.live.world.CastWindUp(id); !ok || cast.Spell != heal || b.live.world.LiveValue(id, walk) != 1 {
				t.Fatal("lost the wind-up or the hero setting")
			}
			loaded = true
			continue
		}
		for _, cast := range events {
			if cast.Caster == id && cast.Target == id && cast.Spell == heal && m.HasTarget && m.Transit == 0 {
				released = true
			}
		}
		if released && !m.HasTarget && m.Transit == 0 && m.X == goal.X && m.Y == goal.Y {
			return
		}
	}
	t.Fatalf("did not finish the walk, loaded %t, released %t", loaded, released)
}

func TestCastRuleFightStaysEqualThroughSaveAndLoad(t *testing.T) {
	load := func(name, base string, options modrt.Options) modrt.Result {
		return loadCastExample(t, name, base, "on_cast", options)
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
	start := func() *FrontEnd { return startCastExample(t, front(), "Tutor", 1) }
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
