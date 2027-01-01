package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

func TestEventCallsReachTheWorld(t *testing.T) {
	things := func(w *sim.World) int64 {
		n, _ := sim.NewScriptUnits(w, nil).CountItem(1, "thing")
		return n
	}
	var stood int32 // the health of the target before the script
	for _, tc := range []struct {
		body, reason, fault string
		ok                  func(*sim.World) bool
	}{
		{"pay(500)", "gold", "", nil},
		{"if pay(499) != 0: fail('left')\n    modify_gold(e.attacker, 1)", "", "", nil},
		{"modify_gold(e.target, 7)", "", "", func(w *sim.World) bool { return w.Balance(3) == 7 }},
		{"modify_gold(e.target, -1)", "gold: unit 9 cannot", "", nil},
		{"modify_hp(e.target, -e.target.hp)", "hp", "", nil},
		{"if modify_hp(e.target, 1 - e.target.hp) != 1 or e.target.hp == 1: fail('health')", "", "",
			func(w *sim.World) bool { e, _ := w.Entity(9); return e.HP == 1 }},
		{"if modify_mana(e.attacker, 1) != 0 or modify_hp(e.attacker, 99) != 100: fail('maximum')", "", "",
			func(w *sim.World) bool { e, _ := w.Entity(1); return e.HP == 100 && e.Mana == 0 }},
		{"modify_mana(e.attacker, -1)", "mana", "", nil},
		{"if has_room(e.attacker, 'thing') != True: fail('room')", "", "", nil},
		{"has_room(e.attacker, 'absent')", "", `has_room: no item is called "absent"`, nil},
		{"modify_skill(e.attacker, 'fire', 1)", "skill", "", nil},
		{"if modify_skill(e.attacker, 'axe', 7) != 7: fail('level')", "", "",
			func(w *sim.World) bool { e, _ := w.Entity(1); return e.Skill[2] == 7 }},
		{"modify_stat(e.target, 'mind', 1)", "stat", "", nil},
		{"modify_stat(e.attacker, 'mind', 1)", "stat", "", nil},
		{"if modify_stat(e.attacker, 'mind', -1) != 23: fail('mind')", "", "",
			func(w *sim.World) bool { e, _ := w.Entity(1); return e.Mind == 23 }},
		{"give_item(e.attacker, 'thing')\n    if count_item(e.attacker, 'thing') != 2: fail('the pack moved')", "", "",
			func(w *sim.World) bool { return things(w) == 3 }},
		{"enchant_item(e.attacker, e.attacker.worn[0], 'body', 3)", "", "", func(w *sim.World) bool {
			worn, _ := w.EquippedItems(1)
			e, _ := w.Entity(1)
			return len(worn[0].Effects) == 1 && worn[0].Effects[0].Operand == 3 && things(w) == 2 && e.HP == 100
		}},
		{"for n in range(2): enchant_item(e.attacker, e.attacker.worn[0], 'body', 3)", "enchant", "", nil},
		{"enchant_item(e.attacker, e.attacker.pack[0], 'body', 3)", "enchant", "", nil},
		{"enchant_item(e.attacker, e.attacker.worn[0], 'body', 10)", "enchant", "", nil},
		{"give_item(e.attacker, 'absent')", "", "unknown item", nil},
		{"u = spawn_unit('orc_sword', 9, 9, 3, 2)\n    if u.kind != 'orc' or u.owner != 3 or u.x != 9 or u.hp != 20: fail('unit')\n    if cell(10, 10).free or not cell(10, 10).passable or cell(8, 8, u).free or not cell(8, 8, 'orc_sword').free: fail('cell')", "", "",
			func(w *sim.World) bool { return len(w.Entities()) == 10 }},
		{"if cell(-1, 9).passable or cell(16, 9).free or cell(9, 99999999999).free: fail('off the map')", "", "", nil},
		{"spawn_unit('orc_sword', 5, 4, owner=e.target.owner)", "cell", "", nil},
		{"spawn_unit('orc_sword', 9, 9, owner=9)", "owner", "", nil},
		// The blow has made the two sides hostile.
		{"if spawn_unit('orc_sword', 9, 9).owner != 3: fail('side')", "", "",
			func(w *sim.World) bool { return len(w.Entities()) == 10 }},
		{"set_relation(1, 3, 'ally'); spawn_unit('orc_sword', 9, 9)", "owner: the map has no computer player hostile to the party; name an owner", "", nil},
		{"for x in range(17): spawn_unit('orc_sword', x, 12, 3)", "limit", "", nil},
		{"spawn_unit('orc_bow', 9, 9)", "", "no unit is called", nil},
		{"spawn_unit('orc_sword', 9, 9, tier=3)", "", "spawn_unit", nil},
		{"cell(9, 9, 'orc_bow')", "", "no unit is called", nil},
		{"p = get_players()\n    if len(p) != 2 or p[0].id != 1 or not p[0].human or p[0].units != 8 or p[1].id != 3 or p[1].human or not p[1].playing or p[1].units != 1: fail('players')\n    set_relation(3, 1, 'ally')\n    if get_relation(3, 1) != 'ally' or get_relation(1, 3) == 'ally': fail('relation')", "", "",
			func(w *sim.World) bool { return w.Relations().Byte(3, 1)&3 == 2 }},
		{"remove_unit(e.target)\n    if [u for u in get_units() if u.id == e.target.id]: fail('stands')", "", "", nil},
		{"for n in range(2): remove_unit(e.target)", "unit", "", nil},
		{"remove_unit(e.attacker)", "hero", "", nil},
		{"if deal_damage(e.target, 5) != 5: fail('taken')", "", "",
			func(w *sim.World) bool { e, _ := w.Entity(9); return e.HP == stood-5 }},
		{"if deal_damage(e.target, 500, source=e.attacker, kind='fire') != 500: fail('taken')\n    if [u for u in get_units() if u.id == e.target.id]: fail('stands')", "", "",
			func(w *sim.World) bool {
				e, _ := w.Entity(9)
				return e.HealthOnly() && e.HasKillCredit && e.KillCreditSource == 1
			}},
		{"for n in range(2): deal_damage(e.target, 500)", "unit", "", nil},
		{"remove_unit(e.target); deal_damage(e.target, 1)", "unit", "", nil},
		{"deal_damage(e.target, pay(0) * 0)", "", "deal_damage: amount takes 1 to 32767", nil},
		{"deal_damage(e.target, 1, source=e.target.hp)", "", "source is a unit or None", nil},
		{"for word in ['frost']: deal_damage(e.target, 1, kind=word)", "", "unknown kind", nil},
		{"cast_spell(e.attacker, 'Fire_Ball', e.target)\n    cast_spell((1, 1), 'Wall_of_Fire', (5, 4), power=7)", "", "", func(w *sim.World) bool {
			c := w.ScriptCasts()
			return len(c) == 2 && c[0].Source == 1 && c[0].HasSource && c[0].AtUnit && c[0].Target == 9 && c[0].Power == 99 &&
				!c[1].HasSource && c[1].FromX == 1 && c[1].ToX == 5 && c[1].Power == 7 && c[0].Script && c[1].Script
		}},
		{"cast_spell(e.attacker, 'Fire_Arrow', (5, 4))", "target", "", nil},
		{"cast_spell(e.attacker, 'Fire_Ball', (16, 4))", "cell", "", nil},
		{"remove_unit(e.target); cast_spell(e.attacker, 'Fire_Arrow', e.target)", "target", "", nil},
		{"for n in range(17): cast_spell(e.attacker, 'Fire_Ball', e.target)", "limit", "", nil},
		{"cast_spell(e.attacker, 'Fire_Ball', e.target, power=256 + pay(0) * 0)", "", "cast_spell: power takes 1 to 255", nil},
		{"cast_spell(e.attacker, 'Fire_Ball', e.target.hp)", "", "target is a unit or a cell (x, y)", nil},
		{"for word in ['Summon']: cast_spell(e.attacker, word, e.target)", "", "spawn_unit puts units on the map", nil},
		{"cast_spell(e.attacker, 'Blizzard', e.target)", "", `this game has no spell "Blizzard"`, nil},
		{"set_relation(3, 9, 'ally')", "owner", "", nil},
		{"set_relation(1, 1, 'ally')", "owner", "", nil},
		{"for word in ['friend']: set_relation(1, 3, word)", "", "unknown relation", nil},
		{"get_relation(1, 9)", "", "no player 9", nil},
		{"get_players()[0].name", "", "use id", nil},
		{"if chance(0) or not chance(100): fail('chance')\n    if chance(50) == None: fail('answer')", "", "", nil},
		{"chance(101)", "", "chance needs a whole percent in 0..100", nil},
		{"chance(-1)", "", "chance needs a whole percent in 0..100", nil},
		{"chance(True)", "", "chance needs a whole percent in 0..100", nil},
		{"refuse(tr('stop', 'стой'))", "stop", "", nil},
		{"for step in range(64): pay(0)", "", "64 acting calls", nil},
		{"for step in range(20): give_experience(e.attacker, 1, 'pike')", "", "",
			func(w *sim.World) bool { e, _ := w.Entity(1); return e.SkillXP[4] == 20 }},
	} {
		t.Run(tc.body, func(t *testing.T) {
			w, blow := unitBlow(t, 2)
			target, _ := w.Entity(9)
			stood = target.HP
			w.SetBalance(sim.SelfSlot, 500)
			var faults, traces []string
			opt := modrt.Options{Report: func(s string) { faults = append(faults, s) }, Trace: func(s string) { traces = append(traces, s) }}
			var lines []rules.UnitText
			blow.Texts = &lines
			unitScripts(t, opt, "def on_kill(e):\n    ui.float_text(e.attacker, 'ok')\n    pay(1)\n    "+tc.body+"\n    pay(0)\n").
				Decision(rules.Kill).Decide(blow, false)
			trace := strings.Join(traces, "\n")
			if tc.fault != "" {
				if len(faults) != 1 || !strings.Contains(faults[0], "main.star:4") || !strings.Contains(faults[0], tc.fault) || len(lines) != 0 {
					t.Fatal(faults, lines)
				}
			} else if len(faults) != 0 || len(lines) != 1 || strings.Contains(trace, "main.star:") != (tc.reason != "") ||
				tc.reason != "" && !strings.Contains(trace, "main.star:4: "+tc.reason) {
				t.Fatal(faults, lines, trace)
			}
			if strings.HasPrefix(tc.body, "if pay") {
				if w.Balance(sim.SelfSlot) != 1 {
					t.Fatal("purse", w.Balance(sim.SelfSlot))
				}
			} else if w.Balance(sim.SelfSlot) != 499 || tc.ok != nil && !tc.ok(w) {
				t.Fatal("the world", w.Balance(sim.SelfSlot), trace)
			}
		})
	}

	const script = `def act(u, sum):
    if u.id != 1: return
    modify_gold(u, sum)
    pay(1)
    if modify_hp(u, -1) < 50: modify_hp(u, 50)
    give_item(u, "thing")
    give_experience(u, 1, "pike")
    if modify_skill(u, "axe", 0) < 50: modify_skill(u, "axe", 1)

def on_attack_started(e): act(e.attacker, 2)
def on_attack_finished(e): act(e.attacker, 2)
def on_experience(e): act(e.hero, 2)
def on_kill(e): act(e.attacker, 100001)
`
	told := map[string]bool{}
	set := unitScripts(t, modrt.Options{Report: func(s string) { t.Error(s) }, Trace: func(s string) {
		if strings.Contains(s, "main.star:") {
			t.Error(s)
		}
		if words := strings.Fields(s); len(words) > 3 {
			told[words[3]] = true
		}
	}}, script)
	peer := func() *sim.World {
		w, _ := unitBlow(t, 2)
		w.SetRules(set)
		return w
	}
	first, second := peer(), peer()
	had := things(first)
	for i := 0; i < 2000 && first.Balance(sim.SelfSlot) < 100000; i++ {
		sim.StepReported(first, nil)
		sim.Step(second, nil)
		if first.Hash() != second.Hash() {
			t.Fatal("peers at tick", first.Tick())
		}
		if i%16 != 5 {
			continue
		}
		raw, err := first.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		joined := peer()
		if err := joined.RestoreSession(raw, first.SessionWords()); err != nil {
			t.Fatal(err)
		}
		joined.SetRules(set)
		joined.SetMainHeroes([]sim.EntityID{1, 2, 3, 4, 5, 6, 7, 8})
		joined.SetScriptWords(unitWordsFake{})
		joined.SetScriptMission(7)
		if second = joined; second.Hash() != first.Hash() {
			t.Fatal("join at tick", first.Tick())
		}
	}
	hero, _ := first.Entity(1)
	for _, name := range []string{"on_attack_started", "on_attack_finished", "on_experience", "on_kill"} {
		if !told[name] {
			t.Fatal("never told", name, told)
		}
	}
	n := first.Balance(sim.SelfSlot) - 100000
	if n < 3 || things(first) != had+n+1 || int64(hero.Skill[2]) != min(n+1, 50) || int64(hero.SkillXP[4]) != n+1 {
		t.Fatal("events", n, things(first)-had, hero.Skill, hero.SkillXP)
	}

	// The example: at the death of an orc a Fire Ball of nobody waits on its cell.
	burster, err := os.ReadFile(filepath.Join("..", "..", "docs", "mods", "examples", "burster", "main.star"))
	if err != nil {
		t.Fatal(err)
	}
	w, blow := unitBlow(t, 2)
	unitScripts(t, modrt.Options{Report: func(s string) { t.Error(s) }}, string(burster)).Decision(rules.Kill).Decide(blow, false)
	if got, want := w.ScriptCasts(), (sim.ScriptCast{FromX: 5, FromY: 4, ToX: 5, ToY: 4, Spell: 2, Power: 99, Script: true}); len(got) != 1 || got[0] != want {
		t.Fatalf("the orc bursts with %+v, want %+v", got, want)
	}
}
