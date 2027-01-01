package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

type unitWordsFake struct{ rules.ItemCatalogue }

func (unitWordsFake) EffectKind(word string) uint8 { return uint8(strings.Count(word, "body")) }

// Enchant puts one defence on a plain thing, up to 9.
func (unitWordsFake) Enchant(item sim.ItemInstance, wish rules.Enchantment) (sim.ItemInstance, []rules.EnchantChoice) {
	if wish.Effect == 0 || wish.Amount > 9 || len(item.Effects) != 0 {
		return sim.ItemInstance{}, nil
	}
	made := item.Clone()
	made.Effects = []sim.ItemEffect{{Kind: 15, Operand: uint32(wish.Amount)}}
	return made, nil
}

func (unitWordsFake) ItemDetails(*sim.ItemInstance, *rules.ItemFacts) {}

var countedThing = sim.ItemInstance{Code: 0x0e01, Effects: []sim.ItemEffect{{Kind: 15, Operand: 7}}}

func (unitWordsFake) Family(_ int, person bool) (string, string, int32) {
	if person {
		return "human", "", 0
	}
	return "orc", "orc_sword", 2
}

func (unitWordsFake) ItemWord(item *sim.ItemInstance) string {
	if (unitWordsFake{}).Same(item, &countedThing) {
		return "thing"
	}
	return "other"
}

func (unitWordsFake) Same(item, named *sim.ItemInstance) bool {
	return item.Code == named.Code && slices.Equal(item.Effects, named.Effects)
}

func (unitWordsFake) ItemKind(*sim.ItemInstance) (string, bool) { return "other", false }

func (unitWordsFake) Named(word string) (sim.ItemInstance, bool) {
	return countedThing, word == "thing"
}

func (unitWordsFake) StructureSight(uint16) uint8 { return 0 }

// Creature is one orc, of a size its tier gives.
func (unitWordsFake) Creature(name rules.UnitName) (sim.SpellCreature, error) {
	if name.Name != "orc_sword" || name.Tiered && name.Tier > 2 {
		return sim.SpellCreature{}, errors.New("no unit is called " + name.Name)
	}
	orc := sim.Entity{HP: 20, MaxHP: 20, TokenSize: uint8(max(name.Tier, 1)), Reach: 1, DyingTime: 16}
	return sim.SpellCreature{Name: "Orc_Sword", Actor: orc}, nil
}

// askedUnits counts the lists a script asks its source for.
type askedUnits struct {
	rules.UnitSource
	lists *int
}

func (a askedUnits) Open() rules.UnitSource { return askedUnits{a.UnitSource.Open(), a.lists} }

func (a askedUnits) Ratings(id uint32) rules.Ratings {
	*a.lists++
	return a.UnitSource.Ratings(id)
}

func (a askedUnits) Effects(id uint32) []rules.UnitEffect {
	*a.lists++
	return a.UnitSource.Effects(id)
}

func (a askedUnits) Items(id uint32, worn bool) int {
	*a.lists++
	return a.UnitSource.Items(id, worn)
}

// unitScripts loads one mod for each script; a later one runs after the
// earlier ones.
func unitScripts(t *testing.T, opt modrt.Options, scripts ...string) rules.Rules {
	t.Helper()
	dir := t.TempDir()
	var ids []string
	for i, script := range scripts {
		id := "m" + strconv.Itoa(i)
		manifest := fmt.Sprintf("id='%s'\ntitle='Units'\nversion='1'\napi=2\n", id)
		if i > 0 {
			manifest += fmt.Sprintf("load-after=['%s']\n", ids[i-1])
		}
		if err := os.MkdirAll(filepath.Join(dir, id), 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{mod.ManifestName: manifest, modrt.EntryName: script} {
			if err := os.WriteFile(filepath.Join(dir, id, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		ids = append(ids, id)
	}
	entries, err := mod.Resolve(dir, ids)
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(entries, "rom1-en", nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	return res.Rules
}

// unitBlow is a World of eight permanent heroes, the first two with things
// items each, and the event of the first one's blow at a monster.
func unitBlow(t *testing.T, things int) (*sim.World, rules.Event) {
	t.Helper()
	var ents []sim.Entity
	var ids []sim.EntityID
	hero := sim.Entity{Owner: sim.SelfSlot, TypeID: sim.HumanTypeID, Humanoid: true, GainsXP: true, HP: 100, MaxHP: 100, X: 4, Y: 4,
		XPSlot: 1, Mind: 24, AttackCharge: 3, AttackRelax: 1, DamageBase: 5, Reach: 1, AlwaysHits: true}
	hero.Skill[1], hero.SkillXP[1] = 10, sim.Rules{}.SkillXP(10)
	for id := sim.EntityID(1); id <= 8; id++ {
		hero.ID = id
		ents, ids = append(ents, hero), append(ids, id)
		hero.X, hero.Y = int32(id), 1
	}
	ents = append(ents, sim.Entity{ID: 9, Owner: 3, TypeID: 70, HP: 100, MaxHP: 100, XPValue: 400, X: 5, Y: 4, DyingTime: 1})
	var stock []sim.Stock
	for _, id := range ids[:2] {
		s := sim.Stock{ID: id}
		s.EquippedItems[0] = sim.ItemInstance{Code: 0x0101, Kind: 2}
		for i := 1; i < things; i++ {
			item := countedThing.Clone()
			item.Effects[0].Operand += uint32(i - 1)
			s.OrderedStacks = append(s.OrderedStacks, sim.ItemStack{ItemInstance: item, Count: 2})
			s.ItemInstances = append(s.ItemInstances, item, item)
		}
		stock = append(stock, s)
	}
	script, err := sim.NewExtendedScript(sim.ScriptROM1, 100, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	spells := []sim.SpellRule{{ID: 1, TargetsUnit: true, Damaging: true, DamageMax: 1}, {ID: 2, Area: true, Damaging: true, DamageMax: 1}, {ID: 3, Area: true, Damaging: true, DamageMax: 1}}
	w, err := sim.NewStockedSpelledWorld(33, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, sim.Terrain{}, ents, script, sim.Relations{}, nil, stock, spells)
	if err != nil {
		t.Fatal(err)
	}
	w.SetMainHeroes(ids)
	w.SetScriptWords(unitWordsFake{})
	w.SetScriptMission(7)
	var blow rules.Event
	w.SetRules(sim.Rules{}.WithDecision(rules.AttackFinished, rules.Decision{Calls: 128, Decide: func(e rules.Event, over bool) int64 {
		if !over && e.Hit {
			blow = e
		}
		return 0
	}}))
	cmds := []sim.Command{sim.Attack(1, 9)}
	for i := 0; i < 256 && blow.Units == nil; i++ {
		sim.Step(w, cmds)
		cmds = nil
	}
	if blow.Units == nil || blow.Mission != 7 || len(blow.Party) != 8 {
		t.Fatalf("no blow with a party of 8: %+v", blow)
	}
	return w, blow
}

func TestScriptUnitsCostNothingUnreadAndShowTheStart(t *testing.T) {
	const small = "def on_attack_finished(e):\n    if e.attacker == None or e.damage < 0:\n        return\n"
	const reads = small + "    if e.target.kind != 'orc' or e.target.hp < 0:\n        fail('target')\n"
	const lists = small + "    n = len(e.attacker.worn) + len(e.attacker.pack) + len(e.target.worn) + len(e.target.pack)\n    if n != 120: fail('lists')\n"
	loud := modrt.Options{Report: func(s string) { t.Error(s) }}
	decide := func(script string) func(rules.Event, bool) int64 {
		return unitScripts(t, loud, script).Decision(rules.AttackFinished).Decide
	}
	allocs := func(script string, e rules.Event) int {
		d := decide(script)
		return int(testing.AllocsPerRun(10, func() { d(e, false) }))
	}
	bare, one := unitBlow(t, 2)
	_, many := unitBlow(t, 257)
	idle, read := allocs(small, one), allocs(reads, one)
	t.Logf("allocations a call: %d, with a kind and a number read %d", idle, read)
	if idle > 130 || read > 140 {
		t.Errorf("a small handler makes %d allocations, want at most 130; with two fields read %d, want at most 140", idle, read)
	}
	if n := allocs(small, many); n != idle {
		t.Errorf("a call that writes nothing makes %d allocations over a full pack and %d over a small one", n, idle)
	}

	const count = small + "    if count_item(e.attacker, 'thing') != 2: fail('count')\n"
	if full, few := allocs(count, many), allocs(count, one); full != few {
		t.Errorf("count_item makes %d allocations over 256 things and %d over one", full, few)
	}
	var steps []string
	d := unitScripts(t, modrt.Options{Report: loud.Report, Trace: func(s string) {
		_, n, _ := strings.Cut(s, "-> ")
		steps = append(steps, n)
	}}, count).Decision(rules.AttackFinished).Decide
	d(one, false)
	d(many, false)
	if len(steps) != 2 || steps[0] != steps[1] {
		t.Errorf("count_item over one thing and over 256: %q", steps)
	}

	for _, tc := range []struct {
		body  string
		asked int
	}{
		{"count_item(e.attacker, 'thing')", 0},
		{"len(e.attacker.pack) + len(e.attacker.pack)", 1},
		{"len(e.attacker.stats) + len(e.attacker.skills) + len(e.attacker.stats)", 1},
		{"len(e.party[0].effects) + len(e.party[0].effects) + len(e.party[1].effects)", 2},
	} {
		asked, e := 0, one
		e.Units = askedUnits{one.Units, &asked}
		decide(small+"    n = "+tc.body+"\n")(e, false)
		if asked != tc.asked {
			t.Errorf("%s: %d lists asked for, want %d", tc.body, asked, tc.asked)
		}
	}

	const pay = "    give_experience(e.attacker, 1, skill=1)\n"
	once, twice := allocs(small+pay, many), allocs(small+pay+pay, many)
	if once < idle+256 || twice-once >= 256 {
		t.Errorf("one payment makes %d allocations, two make %d; want one copy of the unit", once, twice)
	}
	decide(small+`    gains = give_experience(e.attacker, 5, skill=1)
    if gains[0].amount != 5 or gains[0].unit.experience - e.attacker.experience != 5: fail('late')
`)(many, false)

	// The second mod sees what the first one paid.
	hero, _ := bare.Entity(1)
	var lines []rules.UnitText
	e := one
	e.Texts = &lines
	unitScripts(t, loud, "def on_attack_finished(e):\n    give_experience(e.attacker, 3, skill=1)\n",
		"def on_attack_finished(e):\n    ui.float_text(e.attacker, e.attacker.experience)\n").Decision(rules.AttackFinished).Decide(e, false)
	if want := strconv.Itoa(int(hero.SkillExperienceTotal()) + 3); len(lines) != 1 || lines[0].Text.Words != want {
		t.Errorf("after the first mod: %+v, want %s", lines, want)
	}

	_, few := unitBlow(t, 6)
	decide(`def on_attack_finished(e):
    n = 0
    for things in [e.attacker.worn, e.attacker.pack]:
        for thing in things:
            if thing.word == 'thing':
                n = n + thing.count
    if n != 2 or n != count_item(e.attacker, 'thing'): fail('sum')
    if count_item(e.target, 'thing') != 0 or len(e.target.pack) != 0 or e.mission != 7: fail('monster')
    if e.attacker.pack[0].effects[0].word != 'defence' or e.attacker.pack[0].effects[0].value != 7: fail('effect')
`)(few, false)
	for body, want := range map[string]string{
		"count_item(e.attacker, 'no such')": "no such",
		"e.attacker.pack[0].name":           "use word",
	} {
		var faults []string
		unitScripts(t, modrt.Options{Report: func(s string) { faults = append(faults, s) }}, "def on_attack_finished(e):\n    n = "+body+"\n").Decision(rules.AttackFinished).Decide(few, false)
		if len(faults) != 1 || !strings.Contains(faults[0], want) {
			t.Errorf("%s: %q, want %q", body, faults, want)
		}
	}

	// Each function keeps its own start while the one inside it is paid.
	paid := false
	w, _ := unitBlow(t, 6)
	w.SetRules(unitScripts(t, modrt.Options{Report: loud.Report, Trace: func(s string) { paid = paid || strings.Contains(s, "on_experience blow") }}, `def on_experience(e):
    give_experience(e.hero, 2)
    gains = current_action(e)
    if gains[0].unit.experience - e.hero.experience != 2 + gains[0].amount: fail('inner')
`, `def on_experience(e):
    gains = current_action(e)
    if gains[1].unit.experience - e.hero.experience != gains[0].amount + gains[1].amount: fail('outer')
`))
	for i := 0; i < 256 && !paid; i++ {
		sim.Step(w, nil)
	}
	if !paid {
		t.Error("no blow paid under two mods")
	}

	_, pack := unitBlow(t, 60)
	pack.Enemy = rules.Unit{ID: 2}
	for _, tc := range []struct {
		script string
		e      rules.Event
		most   time.Duration
	}{{small, one, 8 * time.Millisecond}, {lists, pack, 31 * time.Millisecond}} {
		d, best := decide(tc.script), time.Hour
		for range 20 {
			start := time.Now()
			for range 240 {
				d(tc.e, false)
			}
			best = min(best, time.Since(start))
		}
		t.Logf("240 calls: %v", best)
		if best > tc.most {
			t.Errorf("240 calls take %v, want at most %v", best, tc.most)
		}
	}
}
