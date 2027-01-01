package sim

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func onUnit(id uint32) spellPlace {
	return spellPlace{Unit: eventTarget{Recipient: RuleRecipient{ID: id}}, OnUnit: true}
}

func onCell(x, y int32) spellPlace { return spellPlace{X: x, Y: y} }

// scriptCastWorld holds units over the spells the scripts of these tests cast.
// With rooted the ground is open under each unit alone, so nobody walks.
func scriptCastWorld(t *testing.T, second, rooted bool, ents ...Entity) *World {
	t.Helper()
	arrow, heal := hlArrow(), hlHeal()
	arrow.Delivery, arrow.EffectSpeed = 2, 16
	ball := SpellRule{ID: 2, School: 1, MaxRange: 10, Area: true, Distribution: distributionDiamond, Delivery: 2, EffectSpeed: 16,
		DamageMin: 50, DamageMax: 50, Damaging: true, TargetsUnit: true}
	poison := SpellRule{ID: 8, School: 2, MaxRange: 10, Area: true, Distribution: distributionDiamond, AreaDuration: 5, TargetsUnit: true,
		EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 300}
	fan := SpellRule{ID: 14, School: 3, MaxRange: 8, DamageMin: 5, DamageMax: 5, Damaging: true, TargetsUnit: true, Delivery: 2, EffectSpeed: 128}
	var s *Script
	if second {
		s = secondGameScript(t, nil, nil, nil)
		poison.ID, heal.ID, fan.ID = 6, 24, 11
	}
	spells := []SpellRule{arrow, ball, wallOfFireRow(false), poison, heal, fan}
	if second {
		AssignSecondGameArms(spells)
	}
	rel := engRel(t, [3]uint32{asSide, SelfSlot, 1}, [3]uint32{SelfSlot, asSide, 1})
	var ground Terrain
	if rooted {
		ground.Block = bytes.Repeat([]byte{blockGround}, 64*64)
		for _, e := range ents {
			ground.Block[e.Y*64+e.X] = 0
		}
	}
	w, err := NewStockedSpelledWorld(1, Bounds{Width: 64, Height: 64}, ModeCanonical, ground, ents, s, rel, nil, nil, spells)
	if err != nil {
		t.Fatal(err)
	}
	w.SetMainHeroes([]EntityID{1})
	return w
}

// weakUnit is a unit whose blows take nothing. Its type makes it one who can
// have a kill.
func weakUnit(id EntityID, owner uint32, x, y, hp int32) Entity {
	e := spEnt(id, x, y)
	e.TypeID, e.Owner, e.HP, e.MaxHP = 1, owner, hp, max(hp, 100)
	return e
}

// A wall, a poison and a flight of scripts, and a spell that still waits, are
// saved standing. The loaded World plays on as the one that was not saved, step
// by step, and tells the same: its harm is asked about as that of a script, no
// on_damage, on_spell_hit or experience tells of it, and the death it brings is
// told once as the kill of its source. Without such a spell a SAVE has the form
// it had. Cast by nobody, the same four spells take as much at each step as those
// the map itself casts.
func TestASpellOfAScriptOutlivesASave(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		world := func() *World {
			return scriptCastWorld(t, second, true, weakUnit(1, SelfSlot, 20, 20, 5000), weakUnit(2, asSide, 24, 20, 5000),
				weakUnit(3, asSide, 20, 30, 5000), weakUnit(4, asSide, 40, 20, 1), weakUnit(5, asSide, 24, 26, 5000))
		}
		health := func(w *World) (hp [5]int32) {
			for i := range hp {
				hp[i] = entityAt(t, w, EntityID(i+1)).HP
			}
			return hp
		}
		spells := []struct {
			name string
			at   spellPlace
		}{{"Wall_of_Fire", onUnit(2)}, {"Poison_Cloud", onCell(20, 30)}, {"Fire_Arrow", onUnit(4)}, {"Fire_Ball", onUnit(5)}}
		byMap, byScript := world(), world()
		for _, s := range spells {
			rule, err := byMap.scriptSpell(s.name)
			if err != nil {
				t.Fatal(err)
			}
			if s.at.OnUnit {
				byMap.castAtUnit(unitNode(20, 20, rule.ID, scriptCastDefaultPower, EntityID(s.at.Unit.ID)))
			} else {
				byMap.castAtCell(cellNode(20, 20, s.at.X, s.at.Y, rule.ID, scriptCastDefaultPower))
			}
			if why, err := (eventAct{w: byScript, event: &RuleEvent{}}).CastSpell(scriptSpellCast{Spell: s.name, From: onCell(20, 20), At: s.at}); why != "" || err != nil {
				t.Fatal(s.name, why, err)
			}
		}
		start := health(byMap)
		for step := 1; step <= 400; step++ {
			Step(byMap, nil)
			Step(byScript, nil)
			if a, b := health(byMap), health(byScript); a != b {
				t.Fatalf("step %d: the spells of a script leave health %v, those of the map %v", step, b, a)
			}
		}
		for i, hp := range health(byMap) {
			if (hp < start[i]) != (i != 0) {
				t.Errorf("unit %d has %d health of %d", i+1, hp, start[i])
			}
		}

		w := world()
		listen := func(w *World, log *[]string) {
			r := w.Rules()
			for kind, name := range map[ruleEventKind]string{RuleDamage: "damage", RuleSpellHit: "hit", RuleKill: "kill", RuleBeforeDamage: "ask", RuleExperience: "experience"} {
				r = r.WithDecision(kind, RuleDecision{Calls: 200, Decide: func(e RuleEvent, _ bool) int64 {
					*log = append(*log, fmt.Sprintf("%s %q %q of %d at %d: %d", name, e.Cause, e.Spell, e.Hero.ID, e.Enemy.ID, e.Damage))
					return 0
				}})
			}
			w.SetRules(r)
		}
		var told, loaded []string
		listen(w, &told)
		if mustMarshal(t, w)[0] == scriptMarkFormVersion {
			t.Fatal("a World without a spell of a script has its form")
		}
		act := eventAct{w: w, event: &RuleEvent{}}
		cast := func(spell string, at spellPlace) {
			t.Helper()
			if why, err := act.CastSpell(scriptSpellCast{Spell: spell, From: onUnit(1), At: at}); why != "" || err != nil {
				t.Fatal(spell, why, err)
			}
		}
		for _, s := range spells[:3] {
			cast(s.name, s.at)
		}
		for step := 0; len(w.attached) == 0; step++ {
			if step == 100 {
				t.Fatal("nobody is poisoned")
			}
			Step(w, nil)
		}
		cast(spells[3].name, spells[3].at)
		if len(w.deliveries) != 1 || !w.deliveries[0].Script || len(w.casts) != 1 || !w.attached[0].Script ||
			!slices.ContainsFunc(w.effects, func(e cellEffect) bool { return e.Spell == 3 && e.Script }) {
			t.Fatalf("flights %+v, areas %+v, effects %+v, casts %+v", w.deliveries, w.effects, w.attached, w.casts)
		}

		form := mustMarshal(t, w)
		cold := mustUnmarshal(t, form)
		if form[0] != scriptMarkFormVersion || cold.Hash() != w.Hash() || !slices.Equal(cold.casts, w.casts) || !slices.Equal(cold.attached, w.attached) {
			t.Fatalf("form %d; the loaded casts %+v, effects %+v", form[0], cold.casts, cold.attached)
		}
		// The rows beside an original file carry the same marks.
		rows := actionCopy(t, w.Actions())
		bare := mustUnmarshal(t, form)
		bare.casts, bare.attached = nil, slices.Clone(bare.attached)
		for i := range bare.attached {
			bare.attached[i].Script, bare.attached[i].Caster, bare.attached[i].HasCaster = false, 0, false
		}
		if err := bare.RestoreActions(rows, nil); err != nil || !slices.Equal(bare.casts, w.casts) || !slices.Equal(bare.attached, w.attached) {
			t.Fatalf("%v; the casts of the rows %+v, effects %+v", err, bare.casts, bare.attached)
		}

		cold.SetMainHeroes([]EntityID{1})
		listen(cold, &loaded)
		before, saved := len(told), health(w)
		for step := 1; step <= 800; step++ {
			Step(w, nil)
			Step(cold, nil)
			if w.Hash() != cold.Hash() {
				t.Fatal("the loaded World differs at step", step)
			}
		}
		if !slices.Equal(told[before:], loaded) {
			t.Fatalf("told\n%s\nand after the load\n%s", strings.Join(told[before:], "\n"), strings.Join(loaded, "\n"))
		}
		for i, hp := range health(w) {
			if (hp < saved[i]) != (i != 0) {
				t.Errorf("after the SAVE unit %d has %d health of %d", i+1, hp, saved[i])
			}
		}
		kills := 0
		for _, line := range told {
			switch kind, rest, _ := strings.Cut(line, " "); {
			case kind == "ask" && strings.HasPrefix(rest, `"script"`) && strings.Contains(rest, " of 1 at "):
			case kind == "kill" && strings.Contains(rest, "of 1 at 4:"):
				kills++
			case kind == "experience" && strings.HasPrefix(rest, `"kill"`):
			default:
				t.Error("told:", line)
			}
		}
		if kills != 1 {
			t.Errorf("%d kills are told", kills)
		}
		if w.scriptSpells() != 0 || len(w.attached) != 0 || mustMarshal(t, w)[0] == scriptMarkFormVersion {
			t.Errorf("a spell of a script still stands: %+v, %+v", w.effects, w.attached)
		}
	})
}

// A refused spell leaves the World as it was. What is cast lands by the rules
// of the source and the target of that moment: one who has left the map is
// nobody, one whose body lies there has the kill, and a target that is gone
// takes nothing. The source gives no mana, no turn and no order for it. A poison
// is the script's as long as the script was the last to lay it.
func TestWhatTheSpellOfAScriptReaches(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		const person = asSide + 1
		ents := []Entity{asFighter(1, SelfSlot, 20, 20), asFoe(2, 22, 20), asFoe(3, 50, 50), asFighter(4, person, 21, 21)}
		ents[0].TypeID = 1
		w := scriptCastWorld(t, second, false, ents...)
		w.humanSlots[person] = humanSlotHuman
		event := eventAct{w: w, event: &RuleEvent{Units: &ScriptUnits{w: w}}}
		press := eventAct{w: w, event: &RuleEvent{Units: &ScriptUnits{w: w, player: SelfSlot, viewer: SelfSlot}}, player: SelfSlot}
		foreign := map[bool]string{false: "Ice_Missile", true: "Meteor_Storm"}[second]
		before := w.Hash()
		for _, tc := range []struct {
			act      eventAct
			spell    string
			from, at spellPlace
			why      string
		}{
			{event, "Fire_Arrow", onUnit(99), onUnit(2), "unit"},
			{event, "Fire_Arrow", onUnit(1), onUnit(99), "target"},
			{event, "Fire_Arrow", onUnit(1), onCell(22, 20), "target"},
			{event, "Fire_Ball", onUnit(1), onCell(64, 20), "cell"},
			{event, "Fire_Ball", onCell(-1, 20), onUnit(2), "cell"},
			{press, "Fire_Arrow", onUnit(2), onUnit(1), "unit"},
			{press, "Fire_Arrow", onUnit(1), onUnit(3), "target"},
			{press, "Fire_Arrow", onUnit(1), onUnit(4), "target"},
			{press, "Fire_Ball", onUnit(1), onCell(50, 50), "cell"},
			{event, "Teleport", onUnit(1), onCell(22, 20), "error"},
			{event, "Summon", onUnit(1), onUnit(1), "error"},
			{event, "Control_Spirit", onUnit(1), onUnit(2), "error"},
			{event, "Fire_Sacrifice", onUnit(1), onUnit(1), "error"},
			{event, "Frost", onUnit(1), onUnit(2), "error"},
			{event, foreign, onUnit(1), onUnit(2), "error"},
		} {
			why, err := tc.act.CastSpell(scriptSpellCast{Spell: tc.spell, From: tc.from, At: tc.at})
			if err != nil {
				why = "error"
			}
			if why != tc.why || len(w.casts) != 0 || w.Hash() != before {
				t.Errorf("%s from %+v at %+v: %q, %v, %d casts, want %q and nothing changed", tc.spell, tc.from, tc.at, why, err, len(w.casts), tc.why)
			}
		}
		ball := scriptSpellCast{Spell: "Fire_Ball", From: onCell(20, 20), At: onCell(22, 20)}
		for n := 1; n <= castLimit+1; n++ {
			if why, err := press.CastSpell(ball); err != nil || (why == "limit") != (n > castLimit) || len(w.casts) != min(n, castLimit) {
				t.Fatalf("cast %d of a step: %q, %v", n, why, err)
			}
		}
		w.casts, w.scripted.cast = nil, 0
		w.deliveries = slices.Repeat([]spellDelivery{{Script: true}}, castCrowd)
		if why, _ := event.CastSpell(ball); why != "limit" || len(w.casts) != 0 {
			t.Fatal("a spell beside", castCrowd, "others:", why)
		}

		for _, tc := range []struct {
			name, spell string
			from, at    spellPlace
			gone, falls EntityID
			hurt        map[EntityID]bool // who has less health
			by          EntityID          // whose kill unit 3 is
			left        bool              // unit 3 stays alive
		}{
			{"the source is removed", "Fire_Arrow", onUnit(2), onUnit(3), 2, 0, map[EntityID]bool{3: true}, 0, false},
			{"the source falls", "Fire_Arrow", onUnit(2), onUnit(3), 0, 2, map[EntityID]bool{2: true, 3: true}, 2, false},
			{"the target is removed", "Fire_Arrow", onUnit(1), onUnit(3), 3, 0, nil, 0, true},
			{"one unit is both", "Fire_Arrow", onUnit(1), onUnit(1), 0, 0, map[EntityID]bool{1: true}, 0, true},
			{"a fan", "Prismatic_Spray", onUnit(1), onUnit(3), 0, 0, map[EntityID]bool{3: true}, 1, false},
			{"an area at a unit", "Fire_Ball", onUnit(1), onUnit(3), 0, 0, map[EntityID]bool{3: true}, 1, false},
			{"an area of nobody", "Fire_Ball", onCell(20, 20), onCell(24, 23), 0, 0, map[EntityID]bool{3: true}, 0, false},
			{"a heal at an enemy", "Heal", onUnit(1), onUnit(3), 0, 0, nil, 0, true},
		} {
			hero := weakUnit(1, SelfSlot, 20, 20, 5000)
			hero.Mana, hero.MaxMana = 50, 50
			w := scriptCastWorld(t, second, true, hero, weakUnit(2, asSide, 24, 20, 90), weakUnit(3, asSide, 24, 23, 1))
			start := map[EntityID]int32{}
			for _, e := range w.entities {
				start[e.ID] = e.HP
			}
			facing := w.entities[0].Facing
			inEvent(t, w, func(e RuleEvent) {
				if why, err := e.Act.CastSpell(scriptSpellCast{Spell: tc.spell, From: tc.from, At: tc.at, Power: 1}); why != "" || err != nil {
					t.Fatal(tc.name, why, err)
				}
				if tc.gone != 0 {
					if why, err := e.Act.RemoveUnit(eventTarget{Recipient: RuleRecipient{ID: uint32(tc.gone)}}); why != "" || err != nil {
						t.Fatal(tc.name, why, err)
					}
				}
				if tc.falls != 0 {
					harmUnit(t, e.Act, uint32(tc.falls), harmOf(5000, 0))
				}
			})
			for range 120 {
				Step(w, nil)
			}
			if w.scriptSpells() != 0 {
				t.Errorf("%s: the spell has not landed: %+v %+v", tc.name, w.casts, w.deliveries)
			}
			for _, e := range w.entities {
				if (e.HP < start[e.ID]) != tc.hurt[e.ID] && (tc.name != "a fan" || e.ID != 2) {
					t.Errorf("%s: unit %d has %d health of %d", tc.name, e.ID, e.HP, start[e.ID])
				}
				if e.ID != 3 {
					continue
				}
				if e.Alive() != tc.left || e.HasKillCredit != (tc.by != 0) || tc.by != 0 && e.KillCreditSource != tc.by {
					t.Errorf("%s: unit 3 is alive %t, the kill of %d (%t)", tc.name, e.Alive(), e.KillCreditSource, e.HasKillCredit)
				}
			}
			if e := w.entities[0]; e.ID == 1 && (e.Mana != 50 || e.Facing != facing || e.HasAttackTarget) {
				t.Errorf("%s: the source has %d mana, faces %v, attacks %t", tc.name, e.Mana, e.Facing, e.HasAttackTarget)
			}
		}

		poisoned := scriptCastWorld(t, second, true, weakUnit(1, SelfSlot, 20, 20, 5000), weakUnit(2, asSide, 24, 20, 5000))
		rule, err := poisoned.scriptSpell("Poison_Cloud")
		if err != nil {
			t.Fatal(err)
		}
		for _, script := range []bool{false, true, false} {
			end := poisoned.quietly(script)
			laid := poisoned.attachEffect(2, 1, rule, EffectHealth, -2, 300, EffectContinuous)
			end()
			if e := poisoned.attached; !laid || len(e) != 1 || e[0].Script != script {
				t.Fatalf("laid by a script %t: %+v", script, e)
			}
		}
	})
}
