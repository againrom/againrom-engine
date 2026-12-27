package game

import (
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

func TestTutorModChoosesByTheForecast(t *testing.T) {
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"tutor"})
		if err != nil {
			t.Fatal(err)
		}
		var reports []string
		res, err := modrt.Load(entries, base, nil, modrt.Options{Report: func(s string) { reports = append(reports, s) }})
		if err != nil {
			t.Fatal(err)
		}
		fields := res.Rules.LiveFields()
		live := map[string]int32{}
		offers := []rules.CastAttack{
			{Spell: 1, Target: 5, Cost: 3, Level: 50, HP: 90, Damage: 40},
			{Spell: 2, Target: 3, Cost: 4, Level: 10, HP: 90, Damage: 25},
			{Spell: 2, Target: 4, Cost: 4, Level: 10, HP: 60, Damage: 24},
			{Spell: 2, Target: 4, Cost: 4, Level: 10, HP: 60, Damage: 30, Lead: true},
			{Spell: 3, Target: 4, Cost: 4, Level: 5, HP: 60, Damage: 30, Friends: 1},
			{Spell: 4, Target: 6, Cost: 4, Level: 1, HP: -2},
		}
		event := rules.Event{Hero: rules.Unit{Mana: 20}, HealCost: 9,
			Attacks: func() ([]rules.CastAttack, bool) { return offers, true },
			Read: func(i int32) int32 {
				if v, ok := live[fields[i].Key]; ok {
					return v
				}
				return fields[i].Default
			}}
		decide := res.Rules.Decision(rules.Casting).Decide
		want := func(step string, answer int64) {
			t.Helper()
			if got := decide(event, false); got != answer || len(reports) != 0 {
				t.Fatalf("%s %s: answer %x, want %x, %v", base, step, got, answer, reports)
			}
		}
		// The weaker school within half the best damage, then the weaker victim.
		want("school", rules.LeadAnswer(2, 4))
		live["lead"] = 0
		want("no lead", rules.CastAnswer(2, 4))
		live["risk"] = 1
		want("risk", rules.CastAnswer(3, 4))
		live["risk"], live["loss"] = 0, 0
		want("no loss", rules.CastAnswer(1, 5))
		live["loss"], live["train"] = 50, 0
		want("damage", rules.CastAnswer(2, 4))
		live["train"] = 1
		event.Hero.Mana = 11
		want("heal kept", 0)
		live["heal"], live["reserve"] = 0, 8
		want("own reserve", rules.CastAnswer(1, 5))
		event.Hero.Mana, offers[2].Overlap, live["zones"] = 20, true, 0
		want("zones", rules.CastAnswer(2, 3))
		offers[2].Overlap = false

		// The window has the choices on two tabs.
		page, err := res.Views[0].Fill(modui.View{Snapshot: modui.Snapshot{HasHero: true, Mage: true, Live: make([]int32, len(fields))}})
		if err != nil || len(page.Children) != 2 || page.Children[0].Kind != "tabs" || len(page.Children[0].Children) != 2 ||
			len(page.Children[0].Children[0].Children) != 6 {
			t.Fatalf("%s window %+v, %v", base, page, err)
		}

		// Twenty targets of ten spells, each with a lead and all passing, stay
		// inside the step budget. More passes the whole call, never a part.
		for spell := uint16(1); spell <= 16; spell++ {
			if spell == 1 {
				event.Hero.Mana, offers = 500, nil
			}
			for target := uint32(1); target <= 20; target++ {
				o := rules.CastAttack{Spell: spell, Target: target, Cost: 3, Level: int32(spell), HP: 50, Damage: int64(1000 + target)}
				offers = append(offers, o)
				o.Lead = true
				offers = append(offers, o)
			}
			if spell == 10 {
				want("four hundred entries", rules.CastAnswer(1, 20))
			}
		}
		if got := decide(event, false); got != 0 || len(reports) != 1 || !strings.Contains(reports[0], "too many steps") {
			t.Fatalf("%s past the steps: %x %v", base, got, reports)
		}
		reports = nil

		// A forecast past its allowance passes the whole call.
		event.Attacks = func() ([]rules.CastAttack, bool) { return nil, false }
		if got := decide(event, false); got != 0 || len(reports) != 1 || !strings.Contains(reports[0], "cast visit limit") {
			t.Fatalf("%s oversize: %x %v", base, got, reports)
		}
	}
}
